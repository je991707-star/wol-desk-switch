#Requires -RunAsAdministrator
param(
    [string]$BinaryPath = ""
)

$ErrorActionPreference = "Stop"

$InstallDir = "C:\Program Files\WolAgent"
$TargetExe = Join-Path $InstallDir "wolagent.exe"
$DataDir = Join-Path ($env:PROGRAMDATA) "WolAgent"
$ConfigPath = Join-Path $DataDir "config.json"
$LegacyAppSettingsPath = Join-Path $InstallDir "appsettings.json"

$RunValueName = "WolAgent"
$HklmRunPath = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run"
$HkcuRunPath = "HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run"
$HkcuApprovedPath = "HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"

$FwHttpRuleName = "WolAgent HTTP (TCP 47800)"
$FwIcmpRuleName = "WolAgent Ping (ICMPv4 Echo)"
$Port = 47800

function Resolve-Binary {
    param([string]$ExplicitPath)
    if (-not [string]::IsNullOrWhiteSpace($ExplicitPath)) {
        if (-not (Test-Path $ExplicitPath)) {
            throw "找不到指定的執行檔：$ExplicitPath"
        }
        return (Resolve-Path $ExplicitPath).Path
    }

    $agentRoot = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    $candidates = @(
        (Join-Path $agentRoot "dist\wolagent.exe"),
        (Join-Path $agentRoot "wolagent.exe"),
        (Join-Path $PSScriptRoot "wolagent.exe")
    )
    foreach ($c in $candidates) {
        if (Test-Path $c) {
            return (Resolve-Path $c).Path
        }
    }
    throw "找不到 wolagent.exe。請先於 agent/ 目錄執行：`ngo build -ldflags `"-H=windowsgui -s -w`" -o dist\wolagent.exe ./cmd/wolagent"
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

function Remove-RegistryValueIfPresent {
    param([string]$Path, [string]$Name)
    if (Test-Path $Path) {
        $props = Get-ItemProperty -Path $Path -ErrorAction SilentlyContinue
        if ($null -ne $props -and ($props.PSObject.Properties.Name -contains $Name)) {
            Remove-ItemProperty -Path $Path -Name $Name -Force -ErrorAction SilentlyContinue
        }
    }
}

$sourceExe = Resolve-Binary -ExplicitPath $BinaryPath
Write-Host "[1/6] 使用執行檔：$sourceExe" -ForegroundColor Cyan

# Step 2: Stop & remove legacy .NET service and processes (keep appsettings.json until migrated)
Write-Host "[2/6] 停止舊版服務與執行中程式..." -ForegroundColor Cyan
$legacySvc = Get-Service -Name "WolAgent" -ErrorAction SilentlyContinue
if ($null -ne $legacySvc) {
    if ($legacySvc.Status -ne "Stopped") {
        Stop-Service -Name "WolAgent" -Force -ErrorAction SilentlyContinue
        $legacySvc.WaitForStatus("Stopped", [TimeSpan]::FromSeconds(15))
    }
    & sc.exe delete "WolAgent" | Out-Null
    Write-Host "  已停止並移除舊版 WolAgent Windows 服務。"
}

foreach ($procName in @("wolagent", "WolAgent", "WolAgentGui")) {
    Get-Process -Name $procName -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
}
Start-Sleep -Milliseconds 500

Remove-RegistryValueIfPresent -Path $HklmRunPath -Name $RunValueName
Remove-RegistryValueIfPresent -Path $HkcuRunPath -Name $RunValueName
Remove-RegistryValueIfPresent -Path $HkcuApprovedPath -Name $RunValueName

# Step 3: Create or migrate C:\ProgramData\WolAgent\config.json
Write-Host "[3/6] 準備設定檔：$ConfigPath ..." -ForegroundColor Cyan
New-Item -ItemType Directory -Path $DataDir -Force | Out-Null

$apiKey = ""
$mac = ""
$cfgPort = $Port
$configNote = ""

if (Test-Path $ConfigPath) {
    $existing = Get-Content -Path $ConfigPath -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($existing.PSObject.Properties.Name -contains "apiKey") { $apiKey = [string]$existing.apiKey }
    if ($existing.PSObject.Properties.Name -contains "mac") { $mac = [string]$existing.mac }
    if ($existing.PSObject.Properties.Name -contains "port" -and [int]$existing.port -gt 0) { $cfgPort = [int]$existing.port }
    if ([string]::IsNullOrWhiteSpace($apiKey)) {
        $apiKey = New-RandomApiKey
        $configNote = "沿用設定檔並補產生 API Key"
    } else {
        $configNote = "保留既有 config.json 與 API Key"
    }
} elseif (Test-Path $LegacyAppSettingsPath) {
    $legacy = Get-Content -Path $LegacyAppSettingsPath -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($legacy.PSObject.Properties.Name -contains "ApiKey" -and -not [string]::IsNullOrWhiteSpace($legacy.ApiKey)) {
        $apiKey = [string]$legacy.ApiKey
    } elseif ($legacy.PSObject.Properties.Name -contains "Token" -and -not [string]::IsNullOrWhiteSpace($legacy.Token)) {
        $apiKey = [string]$legacy.Token
    }
    if ($legacy.PSObject.Properties.Name -contains "Mac" -and -not [string]::IsNullOrWhiteSpace($legacy.Mac)) {
        $mac = ([string]$legacy.Mac).Trim().ToUpperInvariant().Replace('-', ':')
    }
    if ($legacy.PSObject.Properties.Name -contains "Port" -and [int]$legacy.Port -gt 0) {
        $cfgPort = [int]$legacy.Port
    }
    if ([string]::IsNullOrWhiteSpace($apiKey)) {
        $apiKey = New-RandomApiKey
    }
    $configNote = "已從舊版 .NET appsettings.json 遷移 API Key 與設定（手機無須重新配對）"
} else {
    $apiKey = New-RandomApiKey
    $configNote = "首次安裝，已隨機產生新的 API Key"
}

$cfgObject = [ordered]@{
    apiKey = $apiKey.Trim()
    mac    = $mac.Trim()
    port   = $cfgPort
}
Write-Utf8NoBom -Path $ConfigPath -Content (($cfgObject | ConvertTo-Json -Depth 5) + "`n")
Write-Host "  $configNote"

# Step 4: Clean old .NET binaries in InstallDir & copy new Go wolagent.exe
Write-Host "[4/6] 安裝 wolagent.exe 至 $InstallDir ..." -ForegroundColor Cyan
New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
foreach ($oldFile in @("WolAgent.exe", "WolAgentGui.exe", "WolAgent.pdb", "web.config", "appsettings.json", "WolAgent.staticwebassets.endpoints.json")) {
    $oldPath = Join-Path $InstallDir $oldFile
    if (Test-Path $oldPath) {
        Remove-Item -Path $oldPath -Force -ErrorAction SilentlyContinue
    }
}
Copy-Item -Path $sourceExe -Destination $TargetExe -Force

# Register HKLM Run (Task Manager / tray menu toggles via HKCU StartupApproved\Run)
Set-ItemProperty -Path $HklmRunPath -Name $RunValueName -Value "`"$TargetExe`""

# Step 5: Configure Private-only Firewall rules (TCP 47800 + ICMPv4 Echo Request type 8)
Write-Host "[5/6] 設定防火牆規則（僅限私人網路，TCP $cfgPort 與 ICMPv4 Ping）..." -ForegroundColor Cyan
Get-NetFirewallRule -DisplayName $FwHttpRuleName -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction SilentlyContinue
New-NetFirewallRule `
    -DisplayName $FwHttpRuleName `
    -Direction Inbound `
    -Protocol TCP `
    -LocalPort $cfgPort `
    -Profile Private `
    -Action Allow `
    -Program $TargetExe | Out-Null

Get-NetFirewallRule -DisplayName $FwIcmpRuleName -ErrorAction SilentlyContinue | Remove-NetFirewallRule -ErrorAction SilentlyContinue
New-NetFirewallRule `
    -DisplayName $FwIcmpRuleName `
    -Direction Inbound `
    -Protocol ICMPv4 `
    -IcmpType 8 `
    -Profile Private `
    -Action Allow | Out-Null

# Step 6: Launch wolagent.exe as current non-elevated desktop user via explorer.exe
Write-Host "[6/6] 以目前使用者身分啟動 wolagent.exe ..." -ForegroundColor Cyan
Start-Process -FilePath "explorer.exe" -ArgumentList "`"$TargetExe`""

$profiles = Get-NetConnectionProfile
Write-Host ""
Write-Host "目前網路設定檔：" -ForegroundColor Cyan
foreach ($p in $profiles) {
    Write-Host ("  - 介面：{0} | 名稱：{1} | 設定檔：{2}" -f $p.InterfaceAlias, $p.Name, $p.NetworkCategory)
}

Write-Host ""
Write-Host "============================================================" -ForegroundColor Green
Write-Host " WolAgent (Go 系統匣版) 安裝完成！" -ForegroundColor Green
Write-Host " 執行檔：$TargetExe"
Write-Host " 設定檔：$ConfigPath"
Write-Host " API Key：$apiKey" -ForegroundColor Yellow
Write-Host " 配對頁面：右鍵系統匣圖示 → 顯示配對 QR Code (http://127.0.0.1:47802/pair)"
Write-Host "============================================================" -ForegroundColor Green
Write-Host ""
Write-Host "[提醒] 防火牆規則只允許「私人 (Private)」網路設定檔。" -ForegroundColor Yellow
Write-Host "       請確認上方網路設定檔為 Private；若為 Public，請改為私人網路。" -ForegroundColor Yellow
