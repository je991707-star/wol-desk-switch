# WolAgent（Windows 服務）

輕量級被動式 Windows 服務（.NET 10 LTS），專供手機 WOL App 透過區網 HTTP 確認開機狀態與遠端關機。

- **純被動 HTTP**：不發送任何 UDP 廣播、多播或 mDNS 探索封包。
- **監聽位址**：`0.0.0.0:47800`

---

## 1. API 規格

| Method | Path | 驗證 | 說明 |
|---|---|---|---|
| `GET` | `/health` | 無 | 回傳 `{ "hostname": "...", "mac": "AA:BB:CC:DD:EE:FF", "uptimeSec": 123 }` |
| `POST` | `/power/shutdown` | `X-Token` | 執行 `shutdown /s /t 10`（10 秒後關機） |
| `POST` | `/power/cancel` | `X-Token` | 執行 `shutdown /a`（取消已排程關機） |

- `mac` 預設自動選取「有預設閘道、狀態為 Up 的實體乙太網路卡」；若有多張實體網卡或需指定特定網卡，可於 `C:\Program Files\WolAgent\appsettings.json` 設定 `"Mac": "AA:BB:CC:DD:EE:FF"` 後重啟服務。

---

## 2. 建置與發佈單一執行檔

在 `agent/` 目錄下執行：

```powershell
# 建置確認
dotnet build -c Release

# 發佈為 win-x64 self-contained 單一執行檔至 agent/publish/
dotnet publish -c Release -r win-x64 --self-contained true -p:PublishSingleFile=true -o publish
```

發佈完成後的執行檔位於 `agent/publish/WolAgent.exe`。

---

## 3. 安裝為 Windows 服務

以**系統管理員身分**開啟 PowerShell，切到 `agent/` 目錄後執行：

```powershell
.\install.ps1
```

腳本會自動完成：
1. 複製 `WolAgent.exe` 到 `C:\Program Files\WolAgent\`。
2. 首次安裝時隨機產生 Token，寫入 `C:\Program Files\WolAgent\appsettings.json` 並顯示在畫面上（請填入 Android App 的設定頁）。
3. 透過 `sc.exe` 註冊並啟動 `WolAgent` 服務（開機自動啟動、異常崩潰自動重啟）。
4. 新增 Windows 防火牆輸入規則：允許 TCP `47800`，**僅限「私人（Private）」網路設定檔**。

> **重要提醒**：安裝完成後請確認腳本印出的網路設定檔為 `Private`。若目前連線被 Windows 歸類為 `Public`，手機將無法連線至 47800 port；請到「Windows 設定 → 網路和網際網路 → 乙太網路」改為「私人網路」。

### 本機快速驗證

```powershell
# 1. 檢查 /health
Invoke-RestMethod http://127.0.0.1:47800/health

# 2. 測試錯誤 Token（應回傳 401）
try {
    Invoke-WebRequest -Method Post -Uri http://127.0.0.1:47800/power/cancel -Headers @{ "X-Token" = "wrong" }
} catch {
    $_.Exception.Response.StatusCode.value__
}

# 3. 測試正確 Token 呼叫 /power/cancel（不會關機）
$cfg = Get-Content "C:\Program Files\WolAgent\appsettings.json" -Raw | ConvertFrom-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:47800/power/cancel -Headers @{ "X-Token" = $cfg.Token }
```

---

## 4. 查看服務狀態與日誌

### 檢查服務狀態
```powershell
Get-Service WolAgent
```

### 查看 Windows 事件檢視器日誌（Application Log）
```powershell
Get-WinEvent -FilterHashtable @{ LogName = 'Application'; ProviderName = 'WolAgent' } -MaxEvents 30 |
    Format-Table TimeCreated, LevelDisplayName, Message -Wrap
```

也可開啟 Windows「事件檢視器（Event Viewer）→ Windows 記錄 → 應用程式」，篩選來源 `WolAgent`。

---

## 5. 解除安裝

以**系統管理員身分**執行：

```powershell
.\uninstall.ps1
```

會停止並刪除 `WolAgent` 服務、移除 TCP 47800 防火牆規則，並清除 `C:\Program Files\WolAgent\`。
