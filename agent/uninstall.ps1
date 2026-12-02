#Requires -RunAsAdministrator
$ErrorActionPreference = "Stop"

$ServiceName = "WolAgent"
$InstallDir = "C:\Program Files\WolAgent"
$FirewallRuleName = "WolAgent HTTP (TCP 47800)"

Write-Host "[1/3] 停止並移除 Windows 服務 ($ServiceName)..." -ForegroundColor Cyan
$svc = Get-Service -Name $ServiceName -ErrorAction SilentlyContinue
if ($null -ne $svc) {
    if ($svc.Status -ne "Stopped") {
        Stop-Service -Name $ServiceName -Force -ErrorAction SilentlyContinue
        $svc.WaitForStatus("Stopped", [TimeSpan]::FromSeconds(15))
    }
    & sc.exe delete $ServiceName | Out-Null
    Write-Host "已移除服務 $ServiceName。"
} else {
    Write-Host "找不到服務 $ServiceName，略過。"
}

Write-Host "[2/3] 移除防火牆規則 ($FirewallRuleName)..." -ForegroundColor Cyan
$rules = Get-NetFirewallRule -DisplayName $FirewallRuleName -ErrorAction SilentlyContinue
if ($null -ne $rules) {
    $rules | Remove-NetFirewallRule
    Write-Host "已移除防火牆規則。"
} else {
    Write-Host "找不到防火牆規則，略過。"
}

Write-Host "[3/3] 移除安裝目錄 ($InstallDir)..." -ForegroundColor Cyan
if (Test-Path $InstallDir) {
    Start-Sleep -Milliseconds 500
    Remove-Item -Path $InstallDir -Recurse -Force
    Write-Host "已刪除 $InstallDir。"
} else {
    Write-Host "目錄 $InstallDir 不存在，略過。"
}

Write-Host "WolAgent 解除安裝完成。" -ForegroundColor Green
