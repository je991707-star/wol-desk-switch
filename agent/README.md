# WolAgent（Windows 服務）與 QR Code GUI

輕量級被動式 Windows 服務（.NET 10 LTS），專供手機 WOL App 透過區網 HTTP 確認開機狀態、抓取即時系統效能監控與遠端關機；搭配極簡 WinForms 工具 `WolAgentGui.exe` 顯示配對用 QR Code。

- **純被動 HTTP**：不發送任何 UDP 廣播、多播或 mDNS 探索封包。
- **監聽位址**：`0.0.0.0:47800`
- **零核心驅動**：效能指標全數使用 Windows 內建 API、DXGI、PDH 效能計數器與選用 `nvml.dll`，不使用 LibreHardwareMonitor。

---

## 1. API 規格

| Method | Path | 驗證 | 說明 |
|---|---|---|---|
| `GET` | `/health` | 無 | 回傳 `{ "hostname": "...", "mac": "AA:BB:CC:DD:EE:FF", "uptimeSec": 123 }` |
| `GET` | `/metrics` | `X-API-Key` | 回傳最新一筆效能監控快照（拿不到的欄位顯式回傳 `null`） |
| `POST` | `/power/shutdown` | `X-API-Key` | 執行 `shutdown /s /t 10`（10 秒後關機） |
| `POST` | `/power/cancel` | `X-API-Key` | 執行 `shutdown /a`（取消已排程關機） |

### `/metrics` 按需取樣行為說明
- 背景服務（`MetricsSamplerService`）在有監控需求時每 **1 秒**取樣一次並保存在記憶體中，`GET /metrics` 直接回傳快照，不在請求執行緒中即時計算。
- 若超過 **30 秒**未收到任何 `/metrics` 請求，背景服務會自動暫停取樣以節省 CPU 與計數器開銷。
- 暫停後收到第一筆 `/metrics` 請求時，會立即喚醒取樣並**等待第一筆有效快照完成（最多等待 1.5 秒）**；若超過 1.5 秒仍未完成，則回傳當下可用欄位（其餘為 `null`）。
- 各項感測來源各自獨立 `try/catch`，同一來源的錯誤每 5 分鐘最多寫入一次 Windows 事件檢視器（EventLog），避免洗版。

---

## 2. 建置、測試與發佈單一執行檔

### 背景服務（`agent/`）與單元測試（`agent.Tests/`）
```powershell
dotnet build agent/WolAgent.csproj -c Release
dotnet test agent.Tests/WolAgent.Tests.csproj -c Release
dotnet publish agent/WolAgent.csproj -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -o agent/publish
```

### QR Code 顯示視窗（`agent-gui/`）
```powershell
dotnet build agent-gui/WolAgentGui.csproj -c Release
dotnet publish agent-gui/WolAgentGui.csproj -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -o agent-gui/publish
```

---

## 3. 安裝與更新 Windows 服務

以**系統管理員身分**開啟 PowerShell，切到 `agent/` 目錄後執行：

```powershell
powershell -ExecutionPolicy Bypass -File ".\install.ps1"
```

腳本會自動停止既有服務、複製最新 `WolAgent.exe` 與 `WolAgentGui.exe` 到 `C:\Program Files\WolAgent\`、保留既有 `ApiKey`（首次安裝自動產生）、設定自動啟動／失敗重啟，並維護僅限私人網路（Private）的 TCP 47800 防火牆規則（`GET /metrics` 沿用同一 port，無需額外防火牆規則）。

### 本機快速驗證

```powershell
# 1. 檢查 /health
Invoke-RestMethod http://127.0.0.1:47800/health

# 2. 檢查 /metrics（需帶 X-API-Key）
$cfg = Get-Content "C:\Program Files\WolAgent\appsettings.json" -Raw | ConvertFrom-Json
Invoke-RestMethod -Uri http://127.0.0.1:47800/metrics -Headers @{ "X-API-Key" = $cfg.ApiKey } | ConvertTo-Json -Depth 5

# 3. 測試錯誤 API Key（應回傳 401）
try {
    Invoke-WebRequest -Uri http://127.0.0.1:47800/metrics -Headers @{ "X-API-Key" = "wrong" }
} catch {
    $_.Exception.Response.StatusCode.value__
}
```

---

## 4. 查看服務狀態與日誌

```powershell
Get-Service WolAgent
Get-WinEvent -FilterHashtable @{ LogName = 'Application'; ProviderName = 'WolAgent' } -MaxEvents 30 |
    Format-Table TimeCreated, LevelDisplayName, Message -Wrap
```

---

## 5. 解除安裝

以**系統管理員身分**執行：

```powershell
powershell -ExecutionPolicy Bypass -File ".\uninstall.ps1"
```
