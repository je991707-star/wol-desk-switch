#Requires -Version 5.1
param(
    [string]$Version = ""
)

$ErrorActionPreference = "Stop"

$LinuxInstallerDir = $PSScriptRoot
$InstallerDir = Split-Path -Parent $LinuxInstallerDir
$AgentDir = Split-Path -Parent $InstallerDir
$RepoDir = Split-Path -Parent $AgentDir
$OutBinDir = Join-Path $AgentDir "dist\linux-amd64"
$OutBinPath = Join-Path $OutBinDir "rouse-host"

# Ensure Go toolchain is reachable
$userGoBin = Join-Path $env:USERPROFILE ".local\go\bin"
if (Test-Path $userGoBin) { $env:PATH = "$userGoBin;$env:PATH" }
$goPathBin = Join-Path $env:USERPROFILE "go\bin"
if (Test-Path $goPathBin) { $env:PATH = "$goPathBin;$env:PATH" }

function Resolve-AppVersion {
    param([string]$Explicit)
    if (-not [string]::IsNullOrWhiteSpace($Explicit)) {
        return $Explicit.Trim().TrimStart('v', 'V')
    }
    Push-Location $RepoDir
    $prevPref = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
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
    } finally {
        $ErrorActionPreference = $prevPref
        Pop-Location
    }
    return "0.0.0-dev"
}

$AppVersion = Resolve-AppVersion -Explicit $Version
Write-Host "============================================================"
Write-Host " Rouse Host Linux (amd64) 套件建置"
Write-Host " 版本號：$AppVersion"
Write-Host "============================================================"

# 1. Run Go unit tests
Write-Host "[1/3] 執行 Go 單元測試..."
Push-Location $AgentDir
try {
    & go test -count=1 ./...
    if ($LASTEXITCODE -ne 0) { throw "go test 失敗（exit code $LASTEXITCODE）" }
} finally {
    Pop-Location
}

# 2. Cross-compile static linux/amd64 binary (CGO_ENABLED=0)
Write-Host "[2/3] 跨平台靜態編譯 linux/amd64（CGO_ENABLED=0）..."
New-Item -ItemType Directory -Force -Path $OutBinDir | Out-Null
Push-Location $AgentDir
$prevCgo = $env:CGO_ENABLED
$prevOs = $env:GOOS
$prevArch = $env:GOARCH
try {
    $env:CGO_ENABLED = "0"
    $env:GOOS = "linux"
    $env:GOARCH = "amd64"
    $ldflags = "-s -w -X rouse-host/internal/version.Version=$AppVersion"
    & go build -trimpath -ldflags $ldflags -o $OutBinPath ./cmd/rouse-host
    if ($LASTEXITCODE -ne 0) { throw "go build linux/amd64 失敗（exit code $LASTEXITCODE）" }
} finally {
    $env:CGO_ENABLED = $prevCgo
    $env:GOOS = $prevOs
    $env:GOARCH = $prevArch
    Pop-Location
}

# 3. Package .deb and universal .tar.gz via Python stdlib packager
Write-Host "[3/3] 封裝 Debian (.deb) 與通用 x64 (.tar.gz)..."
$python = Get-Command "python" -ErrorAction SilentlyContinue
if ($null -eq $python) { $python = Get-Command "python3" -ErrorAction SilentlyContinue }
if ($null -eq $python) { throw "找不到 python / python3，無法執行 build-deb.py" }

$packScript = Join-Path $LinuxInstallerDir "build-deb.py"
& $python.Source $packScript $RepoDir $OutBinPath $AppVersion
if ($LASTEXITCODE -ne 0) { throw "build-deb.py 失敗（exit code $LASTEXITCODE）" }

Write-Host ""
Write-Host "Linux x64 建置完成！"
