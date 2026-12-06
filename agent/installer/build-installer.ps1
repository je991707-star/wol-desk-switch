#Requires -Version 5.1
param(
    [string]$Version = ""
)

$ErrorActionPreference = "Stop"

$InstallerDir = $PSScriptRoot
$AgentDir = Split-Path -Parent $InstallerDir
$RepoDir = Split-Path -Parent $AgentDir
$OutDistDir = Join-Path $RepoDir "dist"
$AgentDistDir = Join-Path $AgentDir "dist"
$WinresJsonPath = Join-Path $AgentDir "cmd\rouse-host\winres\winres.json"
$IssPath = Join-Path $InstallerDir "rouse-host.iss"

# Ensure Go toolchain is reachable if installed in default user directory
$userGoBin = Join-Path $env:USERPROFILE ".local\go\bin"
if (Test-Path $userGoBin) {
    $env:PATH = "$userGoBin;$env:PATH"
}
$goPathBin = Join-Path $env:USERPROFILE "go\bin"
if (Test-Path $goPathBin) {
    $env:PATH = "$goPathBin;$env:PATH"
}

function Find-Iscc {
    $inPath = Get-Command "ISCC.exe" -ErrorAction SilentlyContinue
    if ($null -ne $inPath) {
        return $inPath.Source
    }
    $candidates = @(
        "C:\Program Files (x86)\Inno Setup 6\ISCC.exe",
        "C:\Program Files\Inno Setup 6\ISCC.exe",
        (Join-Path $env:LOCALAPPDATA "Programs\Inno Setup 6\ISCC.exe")
    )
    foreach ($c in $candidates) {
        if (Test-Path $c) {
            return $c
        }
    }
    return $null
}

function Resolve-AppVersion {
    param([string]$Explicit)
    if (-not [string]::IsNullOrWhiteSpace($Explicit)) {
        return $Explicit.Trim().TrimStart('v', 'V')
    }

    Push-Location $RepoDir
    try {
        $tagLines = @(& git describe --tags --exact-match 2>$null)
        $tagExit = $LASTEXITCODE
        if ($tagExit -ne 0 -or $tagLines.Count -eq 0 -or [string]::IsNullOrWhiteSpace($tagLines[0])) {
            $tagLines = @(& git describe --tags --abbrev=0 2>$null)
            $tagExit = $LASTEXITCODE
        }
        if ($tagExit -eq 0 -and $tagLines.Count -gt 0 -and -not [string]::IsNullOrWhiteSpace($tagLines[0])) {
            return $tagLines[0].Trim().TrimStart('v', 'V')
        }
    } catch {
        # Fallback to dev version if git tag is unavailable
    } finally {
        Pop-Location
    }
    return "0.0.0-dev"
}

function Convert-ToNumericVersion {
    param([string]$Ver)
    $core = ($Ver -split '[-+]')[0]
    $parts = $core -split '\.'
    $nums = @(0, 0, 0, 0)
    for ($i = 0; $i -lt [Math]::Min($parts.Length, 4); $i++) {
        $n = 0
        if ([int]::TryParse($parts[$i], [ref]$n) -and $n -ge 0) {
            $nums[$i] = $n
        }
    }
    return ($nums -join '.')
}

function Write-Utf8NoBom {
    param([string]$Path, [string]$Content)
    $enc = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($Path, $Content, $enc)
}

# 1. Verify required tools before building
$isccExe = Find-Iscc
if ([string]::IsNullOrEmpty($isccExe)) {
    Write-Host "錯誤：找不到 Inno Setup 6 編譯器（ISCC.exe）。" -ForegroundColor Red
    Write-Host "請先手動安裝 Inno Setup 6 後再重新執行此腳本，例如：" -ForegroundColor Yellow
    Write-Host "  winget install JRSoftware.InnoSetup" -ForegroundColor Cyan
    exit 1
}

if ($null -eq (Get-Command "go" -ErrorAction SilentlyContinue)) {
    Write-Host "錯誤：找不到 Go 編譯器（go.exe），請先安裝 Go 並加入 PATH。" -ForegroundColor Red
    exit 1
}

$appVersion = Resolve-AppVersion -Explicit $Version
$numericVersion = Convert-ToNumericVersion -Ver $appVersion

Write-Host "============================================================" -ForegroundColor Cyan
Write-Host " Rouse Host Windows 安裝檔建置" -ForegroundColor Cyan
Write-Host " 版本號：$appVersion (Windows 數字版本：$numericVersion)"
Write-Host " ISCC  ：$isccExe"
Write-Host "============================================================" -ForegroundColor Cyan

# 2. Generate SVG -> multi-size ICO/PNG icons (tray + exe + setup icon)
$iconGenScript = Join-Path $AgentDir "scripts\generate-icons.mjs"
if ($null -ne (Get-Command "node" -ErrorAction SilentlyContinue) -and (Test-Path $iconGenScript)) {
    Write-Host "[1/5] 產生系統匣與安裝程式圖示..." -ForegroundColor Cyan
    & node $iconGenScript
    if ($LASTEXITCODE -ne 0) {
        throw "產生圖示失敗（exit code $LASTEXITCODE）"
    }
} else {
    Write-Host "[1/5] 略過重新產生圖示（未找到 node，沿用現有 .ico/.png）。" -ForegroundColor Yellow
}

# 3. Embed version & icon into Windows resource (.syso)
Write-Host "[2/5] 嵌入版本資訊與執行檔圖示（go-winres）..." -ForegroundColor Cyan
$origWinres = Get-Content -Path $WinresJsonPath -Raw -Encoding UTF8
try {
    $winresObj = $origWinres | ConvertFrom-Json
    $winresObj.RT_VERSION.'#1'.'0000'.fixed.file_version = $numericVersion
    $winresObj.RT_VERSION.'#1'.'0000'.fixed.product_version = $numericVersion
    $winresObj.RT_VERSION.'#1'.'0000'.info.'0409'.FileVersion = $appVersion
    $winresObj.RT_VERSION.'#1'.'0000'.info.'0409'.ProductVersion = $appVersion
    Write-Utf8NoBom -Path $WinresJsonPath -Content (($winresObj | ConvertTo-Json -Depth 10) + "`n")

    Push-Location $AgentDir
    try {
        & go run github.com/tc-hib/go-winres@latest make --in cmd/rouse-host/winres/winres.json --out cmd/rouse-host/rsrc
        if ($LASTEXITCODE -ne 0) {
            throw "go-winres 執行失敗（exit code $LASTEXITCODE）"
        }
        Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $AgentDir "cmd\rouse-host\rsrc_windows_386.syso")
    } finally {
        Pop-Location
    }
} finally {
    # Restore winres.json to avoid dirtying git working tree on dev builds
    Write-Utf8NoBom -Path $WinresJsonPath -Content $origWinres
}

# 4. Run Go unit tests and build rouse-host.exe
Write-Host "[3/5] 執行 Go 單元測試..." -ForegroundColor Cyan
Push-Location $AgentDir
try {
    & go test -count=1 ./...
    if ($LASTEXITCODE -ne 0) {
        throw "go test 失敗（exit code $LASTEXITCODE）"
    }

    Write-Host "[4/5] 建置 agent/dist/rouse-host.exe（v$appVersion）..." -ForegroundColor Cyan
    New-Item -ItemType Directory -Path $AgentDistDir -Force | Out-Null
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $ldflags = "-H=windowsgui -s -w -X rouse-host/internal/version.Version=$appVersion"
    & go build -ldflags $ldflags -o (Join-Path $AgentDistDir "rouse-host.exe") ./cmd/rouse-host
    if ($LASTEXITCODE -ne 0) {
        throw "go build 失敗（exit code $LASTEXITCODE）"
    }
} finally {
    Pop-Location
}

# 5. Compile Inno Setup installer -> dist/RouseHost-Setup-<version>.exe
Write-Host "[5/5] 使用 Inno Setup 編譯安裝檔..." -ForegroundColor Cyan
New-Item -ItemType Directory -Path $OutDistDir -Force | Out-Null

& $isccExe `
    "/DMyAppVersion=$appVersion" `
    "/DMyNumericVersion=$numericVersion" `
    "/O$OutDistDir" `
    $IssPath
if ($LASTEXITCODE -ne 0) {
    throw "ISCC.exe 編譯失敗（exit code $LASTEXITCODE）"
}

$outputExe = Join-Path $OutDistDir "RouseHost-Setup-$appVersion.exe"
if (-not (Test-Path $outputExe)) {
    throw "找不到預期的安裝檔輸出：$outputExe"
}

$sizeBytes = (Get-Item $outputExe).Length
$sizeMB = [Math]::Round($sizeBytes / 1MB, 2)
Write-Host ""
Write-Host "建置成功：$outputExe ($sizeMB MB, $sizeBytes bytes)" -ForegroundColor Green
