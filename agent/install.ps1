#Requires -RunAsAdministrator
param(
    [string]$BinaryPath = "",
    [string]$GuiBinaryPath = ""
)

$ErrorActionPreference = "Stop"

$ServiceName = "WolAgent"
$InstallDir = "C:\Program Files\WolAgent"
$FirewallRuleName = "WolAgent HTTP (TCP 47800)"
$Port = 47800

function Resolve-AgentBinary {
    param([string]$ExplicitPath)

    if (-not [string]::IsNullOrWhiteSpace($ExplicitPath)) {
        if (-not (Test-Path $ExplicitPath)) {
            throw "找不到指定的執行檔：$ExplicitPath"
        }
        return (Resolve-Path $ExplicitPath).Path
    }

    $candidates = @(
        (Join-Path $PSScriptRoot "publish\WolAgent.exe"),
        (Join-Path $PSScriptRoot "bin\Release\net10.0\win-x64\publish\WolAgent.exe"),
        (Join-Path $PSScriptRoot "WolAgent.exe")
    )
    foreach ($candidate in $candidates) {
        if (Test-Path $candidate) {
            return (Resolve-Path $candidate).Path
        }
    }

    throw "找不到發佈後的 WolAgent.exe。請先在 agent/ 目錄執行：`ndotnet publish -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -o publish"
}

function Resolve-GuiBinaryOptional {
    param([string]$ExplicitPath)

    if (-not [string]::IsNullOrWhiteSpace($ExplicitPath) -and (Test-Path $ExplicitPath)) {
        return (Resolve-Path $ExplicitPath).Path
    }

    $repoRoot = Split-Path -Parent $PSScriptRoot
    $candidates = @(
        (Join-Path $repoRoot "agent-gui\publish\WolAgentGui.exe"),
        (Join-Path $repoRoot "agent-gui\bin\Release\net10.0-windows\win-x64\publish\WolAgentGui.exe"),
        (Join-Path $PSScriptRoot "WolAgentGui.exe")
    )
    foreach ($candidate in $candidates) {
        if (Test-Path $candidate) {
            return (Resolve-Path $candidate).Path
        }
    }
    return $null
}

function New-RandomApiKey {
    $bytes = New-Object byte[] 16
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        $rng.GetBytes($bytes)
    } finally {
        $rng.Dispose()
    }
    return ([System.BitConverter]::ToString($bytes) -replace '-', '').ToLowerInvariant()
}

function Write-Utf8NoBom {
    param([string]$Path, [string]$Content)
    $encoding = New-Object System.Text.UTF8Encoding($false)
    [System.IO.File]::WriteAllText($Path, $Content, $encoding)
}

$sourceExe = Resolve-AgentBinary -ExplicitPath $BinaryPath
$sourceGuiExe = Resolve-GuiBinaryOptional -ExplicitPath $GuiBinaryPath
Write-Host "[1/5] 使用服務執行檔：$sourceExe" -ForegroundColor Cyan

# Stop existing service before replacing executable
$existingService = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
if ($null -ne $existingService) {
    if ($existingService.Status -ne "Stopped") {
        Write-Host "停止既有的 $ServiceName 服務..."
        Stop-Service -Name $ServiceName -Force -ErrorAction SilentlyContinue
        $existingService.WaitForStatus("Stopped", [TimeSpan]::FromSeconds(15))
    }
}

Write-Host "[2/5] 複製檔案至 $InstallDir ..." -ForegroundColor Cyan
New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
$targetExe = Join-Path $InstallDir "WolAgent.exe"
Copy-Item -Path $sourceExe -Destination $targetExe -Force

$targetGuiExe = $null
if ($null -ne $sourceGuiExe) {
    $targetGuiExe = Join-Path $InstallDir "WolAgentGui.exe"
    Copy-Item -Path $sourceGuiExe -Destination $targetGuiExe -Force
    Write-Host "已一併複製 QR Code GUI：$targetGuiExe"
}

# Prepare appsettings.json & ApiKey (auto-migrates legacy Token -> ApiKey if present)
$settingsPath = Join-Path $InstallDir "appsettings.json"
$apiKey = ""
$generatedNewKey = $false

if (Test-Path $settingsPath) {
    $existingConfig = Get-Content -Path $settingsPath -Raw -Encoding UTF8 | ConvertFrom-Json
    $currentKey = ""
    if ($existingConfig.PSObject.Properties.Name -contains "ApiKey" -and -not [string]::IsNullOrWhiteSpace($existingConfig.ApiKey)) {
        $currentKey = $existingConfig.ApiKey
    } elseif ($existingConfig.PSObject.Properties.Name -contains "Token" -and -not [string]::IsNullOrWhiteSpace($existingConfig.Token)) {
        $currentKey = $existingConfig.Token
    }

    if (-not [string]::IsNullOrWhiteSpace($currentKey)) {
        $apiKey = $currentKey
    } else {
        $apiKey = New-RandomApiKey
        $generatedNewKey = $true
    }

    $existingConfig | Add-Member -MemberType NoteProperty -Name "ApiKey" -Value $apiKey -Force
    if ($existingConfig.PSObject.Properties.Name -contains "Token") {
        $existingConfig.PSObject.Properties.Remove("Token")
    }
    Write-Utf8NoBom -Path $settingsPath -Content ($existingConfig | ConvertTo-Json -Depth 10)
} else {
    $apiKey = New-RandomApiKey
    $templatePath = Join-Path $PSScriptRoot "appsettings.json"
    if (Test-Path $templatePath) {
        $config = Get-Content -Path $templatePath -Raw -Encoding UTF8 | ConvertFrom-Json
        $config | Add-Member -MemberType NoteProperty -Name "ApiKey" -Value $apiKey -Force
        Write-Utf8NoBom -Path $settingsPath -Content ($config | ConvertTo-Json -Depth 10)
    } else {
        Write-Utf8NoBom -Path $settingsPath -Content (@{
            Port   = $Port
            ApiKey = $apiKey
            Mac    = ""
        } | ConvertTo-Json -Depth 5)
    }
    $generatedNewKey = $true
}

Write-Host "[3/5] 註冊並啟動 Windows 服務 ($ServiceName)..." -ForegroundColor Cyan
if ($null -eq $existingService) {
    & sc.exe create $ServiceName binPath= "`"$targetExe`"" start= auto DisplayName= "WOL Power Agent" | Out-Null
    if ($LASTEXITCODE -ne 0) {
        throw "sc.exe create 失敗，ExitCode=$LASTEXITCODE"
    }
} else {
    & sc.exe config $ServiceName binPath= "`"$targetExe`"" start= auto DisplayName= "WOL Power Agent" | Out-Null
}

& sc.exe description $ServiceName "Passive HTTP health and power control agent for WOL mobile app (TCP 47800)." | Out-Null
& sc.exe failure $ServiceName reset= 86400 actions= restart/5000/restart/15000/restart/60000 | Out-Null
& sc.exe failureflag $ServiceName 1 | Out-Null

Start-Service -Name $ServiceName

Write-Host "[4/5] 設定 Windows 防火牆規則（僅限私人網路，TCP $Port）..." -ForegroundColor Cyan
Get-NetFirewallRule -DisplayName $FirewallRuleName -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction SilentlyContinue
New-NetFirewallRule `
    -DisplayName $FirewallRuleName `
    -Direction Inbound `
    -Protocol TCP `
    -LocalPort $Port `
    -Profile Private `
    -Action Allow `
    -Program $targetExe | Out-Null

Write-Host "[5/5] 檢查目前網路設定檔..." -ForegroundColor Cyan
$profiles = Get-NetConnectionProfile
foreach ($p in $profiles) {
    Write-Host ("  - 介面：{0} | 名稱：{1} | 設定檔：{2}" -f $p.InterfaceAlias, $p.Name, $p.NetworkCategory)
}

Write-Host ""
Write-Host "============================================================" -ForegroundColor Green
Write-Host " WolAgent 安裝並啟動完成！" -ForegroundColor Green
Write-Host " 監聽位址：http://0.0.0.0:$Port"
Write-Host " 設定檔路徑：$settingsPath"
if ($generatedNewKey) {
    Write-Host " 新產生的 API Key：$apiKey" -ForegroundColor Yellow
} else {
    Write-Host " 沿用既有的 API Key：$apiKey" -ForegroundColor Yellow
}
if ($null -ne $targetGuiExe) {
    Write-Host " QR Code 工具：$targetGuiExe"
}
Write-Host "============================================================" -ForegroundColor Green
Write-Host ""
Write-Host "[提醒] 防火牆規則只允許「私人 (Private)」網路設定檔連線。" -ForegroundColor Yellow
Write-Host "       請確認上方主機連線的網路設定檔為 Private；若為 Public，" -ForegroundColor Yellow
Write-Host "       請至「Windows 設定 → 網路和網際網路 → 乙太網路」改為「私人網路」。" -ForegroundColor Yellow
