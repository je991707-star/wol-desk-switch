# WolAgent（Windows 服務）與 QR Code GUI

輕量級被動式 Windows 服務（.NET 10 LTS），專供手機 WOL App 透過區網 HTTP 確認開機狀態與遠端關機；搭配極簡 WinForms 工具 `WolAgentGui.exe` 顯示配對用 QR Code。

- **純被動 HTTP**：不發送任何 UDP 廣播、多播或 mDNS 探索封包。
- **監聽位址**：`0.0.0.0:47800`

---

## 1. API 規格

| Method | Path | 驗證 | 說明 |
|---|---|---|---|
| `GET` | `/health` | 無 | 回傳 `{ "hostname": "...", "mac": "AA:BB:CC:DD:EE:FF", "uptimeSec": 123 }` |
| `POST` | `/power/shutdown` | `X-API-Key` | 執行 `shutdown /s /t 10`（10 秒後關機） |
| `POST` | `/power/cancel` | `X-API-Key` | 執行 `shutdown /a`（取消已排程關機） |

- `mac` 預設自動選取「有預設閘道、狀態為 Up 的實體乙太網路卡」；若有多張實體網卡或需指定特定網卡，可於 `C:\Program Files\WolAgent\appsettings.json` 設定 `"Mac": "AA:BB:CC:DD:EE:FF"` 後重啟服務。

---

## 2. 建置與發佈單一執行檔

### 背景服務（`agent/`）
```powershell
cd agent
dotnet build -c Release
dotnet publish -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -o publish
```

### QR Code 顯示視窗（`agent-gui/`）
```powershell
cd agent-gui
dotnet build -c Release
dotnet publish -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -o publish
```

---

## 3. 安裝為 Windows 服務

以**系統管理員身分**開啟 PowerShell，切到 `agent/` 目錄後執行：

```powershell
powershell -ExecutionPolicy Bypass -File ".\install.ps1"
```

腳本會自動完成：
1. 複製 `WolAgent.exe`（以及已發佈的 `WolAgentGui.exe`）到 `C:\Program Files\WolAgent\`。
2. 首次安裝時隨機產生 API Key 寫入 `C:\Program Files\WolAgent\appsettings.json` 並顯示在畫面上（若升級自舊版 `Token`，會自動保留並遷移至 `ApiKey`）。
3. 透過 `sc.exe` 註冊並啟動 `WolAgent` 服務（開機自動啟動、異常崩潰自動重啟）。
4. 新增 Windows 防火牆輸入規則：允許 TCP `47800`，**僅限「私人（Private）」網路設定檔**。

安裝完成後可直接執行 `C:\Program Files\WolAgent\WolAgentGui.exe`（或 `agent-gui\publish\WolAgentGui.exe`）顯示 QR Code，用手機 App 設定頁的「掃描 QR」即可完成配對。

> **重要提醒**：請確認安裝腳本印出的網路設定檔為 `Private`。若目前連線為 `Public`，手機將無法連線至 47800 port；請至「Windows 設定 → 網路和網際網路 → 乙太網路」改為「私人網路」。

### 本機快速驗證

```powershell
# 1. 檢查 /health
Invoke-RestMethod http://127.0.0.1:47800/health

# 2. 測試錯誤 API Key（應回傳 401）
try {
    Invoke-WebRequest -Method Post -Uri http://127.0.0.1:47800/power/cancel -Headers @{ "X-API-Key" = "wrong" }
} catch {
    $_.Exception.Response.StatusCode.value__
}

# 3. 測試正確 API Key 呼叫 /power/cancel（不會關機）
$cfg = Get-Content "C:\Program Files\WolAgent\appsettings.json" -Raw | ConvertFrom-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:47800/power/cancel -Headers @{ "X-API-Key" = $cfg.ApiKey }
```

---

## 4. 查看服務狀態與日誌

```powershell
Get-Service WolAgent
Get-WinEvent -FilterHashtable @{ LogName = 'Application'; ProviderName = 'WolAgent' } -MaxEvents 30 |
    Format-Table TimeCreated, LevelDisplayName, Message -Wrap
```

也可開啟 Windows「事件檢視器 → Windows 記錄 → 應用程式」，篩選來源 `WolAgent`。

---

## 5. 解除安裝

以**系統管理員身分**執行：

```powershell
powershell -ExecutionPolicy Bypass -File ".\uninstall.ps1"
```
