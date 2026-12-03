#Requires -RunAsAdministrator
$ErrorActionPreference = "Stop"

$InstallDir = "C:\Program Files\WolAgent"
$DataDir = Join-Path ($env:PROGRAMDATA) "WolAgent"
$RunValueName = "WolAgent"
$HklmRunPath = "HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run"
$HkcuRunPath = "HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run"
$HkcuApprovedPath = "HKCU:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"

$FwHttpRuleName = "WolAgent HTTP (TCP 47800)"
$FwIcmpRuleName = "WolAgent Ping (ICMPv4 Echo)"

function Remove-RegistryValueIfPresent {
    param([string]$Path, [string]$Name)
    if (Test-Path $Path) {
        $props = Get-ItemProperty -Path $Path -ErrorAction SilentlyContinue
        if ($null -ne $props -and ($props.PSObject.Properties.Name -contains $Name)) {
            Remove-ItemProperty -Path $Path -Name $Name -Force -ErrorAction SilentlyContinue
        }
    }
}

Write-Host "[1/4] 結束執行中的 WolAgent 程式與任何舊版服務..." -ForegroundColor Cyan
$legacySvc = Get-Service -Name "WolAgent" -ErrorAction SilentlyContinue
if ($null -ne $legacySvc) {
    if ($legacySvc.Status -ne "Stopped") {
        Stop-Service -Name "WolAgent" -Force -ErrorAction SilentlyContinue
        $legacySvc.WaitForStatus("Stopped", [TimeSpan]::FromSeconds(15))
    }
    & sc.exe delete "WolAgent" | Out-Null
}

foreach ($procName in @("wolagent", "WolAgent", "WolAgentGui")) {
    Get-Process -Name $procName -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
}
Start-Sleep -Milliseconds 500

Write-Host "[2/4] 移除自動啟動登錄檔項目..." -ForegroundColor Cyan
Remove-RegistryValueIfPresent -Path $HklmRunPath -Name $RunValueName
Remove-RegistryValueIfPresent -Path $HkcuRunPath -Name $RunValueName
Remove-RegistryValueIfPresent -Path $HkcuApprovedPath -Name $RunValueName

Write-Host "[3/4] 移除防火牆規則..." -ForegroundColor Cyan
foreach ($ruleName in @($FwHttpRuleName, $FwIcmpRuleName)) {
    $rules = Get-NetFirewallRule -DisplayName $ruleName -ErrorAction SilentlyContinue
    if ($null -ne $rules) {
        $rules | Remove-NetFirewallRule
        Write-Host "  已移除：$ruleName"
    }
}

Write-Host "[4/4] 刪除安裝目錄與 ProgramData 設定..." -ForegroundColor Cyan
foreach ($dir in @($InstallDir, $DataDir)) {
    if (Test-Path $dir) {
        Remove-Item -Path $dir -Recurse -Force
        Write-Host "  已刪除：$dir"
    }
}

Write-Host "WolAgent 解除安裝完成。" -ForegroundColor Green
Write-Host "（各使用者日誌目錄位於 %LOCALAPPDATA%\WolAgent\logs，可視需求手動刪除。）"
