# WolAgent（Go 系統匣單一行程版）

輕量級、跨平台架構的系統匣常駐程式（Go），以**單一行程**同時提供系統匣選單、本機配對 QR Code 頁面與區網被動 HTTP API，專供手機 WOL App 偵測開關機、即時效能監控與遠端關機。

- **純被動 HTTP**：不發送任何 UDP 廣播、多播或 mDNS 探索封包。
- **對外 API（`0.0.0.0:47800`）**：完全相容既有 Android App，無需修改手機端。
- **本機配對頁（`127.0.0.1:47802/pair`）**：僅限本機存取，絕不開防火牆。

---

## 1. API 規格

| Method | Path | 驗證 | 說明 |
|---|---|---|---|
| `GET` | `/health` | 無 | 回傳 `{ "hostname", "mac", "uptimeSec" }` |
| `GET` | `/metrics` | `X-API-Key`（相容 `X-Token`） | 回傳最新一筆效能快照（拿不到的欄位顯式回 `null`） |
| `POST` | `/power/shutdown` | `X-API-Key`（相容 `X-Token`） | Windows 執行 `shutdown /s /t 10`（無黑窗）；他平台回 `501` |
| `POST` | `/power/cancel` | `X-API-Key`（相容 `X-Token`） | Windows 執行 `shutdown /a`；他平台回 `501` |

### `/metrics` 按需取樣策略
- 背景每秒取樣一次；若超過 **30 秒**未收到 `/metrics` 請求即暫停取樣。
- 暫停後收到首筆 `/metrics` 請求時立即喚醒，並**等待第一筆有效取樣完成（最多 1.5 秒）**後回傳。
- 各資料來源獨立處理錯誤，同一錯誤寫入日誌時每 5 分鐘節流一次。

---

## 2. 安裝 Go 與建置

1. 安裝目前穩定版 Go（建議 Go 1.24+，可從 [go.dev/dl](https://go.dev/dl/) 下載）。
2. （選用）若修改了 `assets/icons/*.svg`，先執行轉換腳本產生多尺寸系統匣 `.ico`／`.png` 與執行檔圖示，再執行 `go-winres` 重新產生 `.syso`：
   ```powershell
   node .\scripts\generate-icons.mjs
   go run github.com/tc-hib/go-winres@latest make --in cmd/wolagent/winres/winres.json --out cmd/wolagent/rsrc
   ```
3. 執行單元測試與建置 Windows 無主控台單一執行檔：
   ```powershell
   cd agent
   go test ./...
   $env:GOOS = "windows"; $env:GOARCH = "amd64"
   go build -ldflags "-H=windowsgui -s -w" -o dist\wolagent.exe ./cmd/wolagent
   ```
4. 跨平台編譯檢查：
   ```powershell
   $env:GOOS = "linux"; $env:GOARCH = "amd64"; go build ./...
   $env:GOOS = "darwin"; $env:GOARCH = "arm64"; go vet ./internal/api ./internal/metrics ./internal/power ./internal/netinfo ./internal/config ./internal/pairing ./internal/autostart
   ```

---

## 3. Windows 安裝、從 .NET 版升級與解除安裝

### 安裝或從舊版 .NET 升級
以**系統管理員身分**開啟 PowerShell，切到 `agent/` 目錄執行：

```powershell
powershell -ExecutionPolicy Bypass -File ".\scripts\windows\install.ps1"
```

腳本會自動完成：
1. 停止並刪除舊版 `.NET` `WolAgent` Windows 服務與 `WolAgent.exe`／`WolAgentGui.exe`、清理舊開機啟動項。
2. 將舊版 `C:\Program Files\WolAgent\appsettings.json` 的 `ApiKey`（或舊 `Token`）與 `Mac` 自動遷移至 **`C:\ProgramData\WolAgent\config.json`**（手機無須重新配對！）；若為首次安裝則隨機產生新 API Key。
3. 複製 `wolagent.exe` 到 `C:\Program Files\WolAgent\wolagent.exe`，並寫入 `HKLM\...\Run`。
4. 建立兩條**僅限私人（Private）網路**的自訂防火牆規則：
   - `WolAgent HTTP (TCP 47800)`
   - `WolAgent Ping (ICMPv4 Echo)`（ICMPv4 type 8，讓主機停在登入畫面時手機仍可 ping 通）
5. 以**目前使用者身分（非系統管理員）** 啟動 `wolagent.exe` 至系統匣。

### 解除安裝
以**系統管理員身分**執行：

```powershell
powershell -ExecutionPolicy Bypass -File ".\scripts\windows\uninstall.ps1"
```

會結束程式並清除 Run 項目、兩條防火牆規則、`C:\Program Files\WolAgent\` 與 `C:\ProgramData\WolAgent\`。

---

## 4. 系統匣操作與日誌位置

- **系統匣圖示**：細線電源符號＋右下角 LED（綠 `#2E9E4F`＝執行中、紅 `#C62828`＝錯誤），並每 10 秒輪詢 Windows `HKCU\...\Personalize\SystemUsesLightTheme` 自動適配深色／淺色工作列。
- **系統匣右鍵選單**：
  - **顯示配對 QR Code**：開啟本機 `http://127.0.0.1:47802/pair`（DeskPulse 離線配對頁，含 QR Code、API Key 遮蔽／顯示／複製、API 狀態與每 2 秒輪詢 `/status` 更新之手機連線資訊）。
  - **開啟日誌資料夾**：開啟 `%LOCALAPPDATA%\WolAgent\logs\`（以 lumberjack 自動輪替，保留 7 天）。
  - **開機時自動啟動**：切換 `HKCU\...\Explorer\StartupApproved\Run`（與工作管理員「啟動應用程式」同步）。
  - **結束**：跳出確認對話框後先優雅關閉 HTTP server 再退出。
- **重複啟動行為**：若已執行中，再次雙擊 `wolagent.exe` 不會出現第二個系統匣圖示，會直接開啟配對頁面後退出；若 port 47800 被其他程式占用，則會彈出警告提示。

---

## 5. 未來移植至 macOS / Linux 需補齊的檔案

目前結構已透過檔名後綴與 build tag 隔離平台程式碼，非 Windows 平台皆可編譯且不支援功能回傳 `ErrNotSupported`（不 panic）。未來要完整支援 macOS／Linux 時，只需補齊以下檔案：

| 功能 | macOS (`darwin`) | Linux (`linux`) |
|---|---|---|
| 關機／取消關機 | `internal/power/power_darwin.go` | `internal/power/power_linux.go` |
| 開機自動啟動 | `internal/autostart/autostart_darwin.go`（`~/Library/LaunchAgents/`） | `internal/autostart/autostart_linux.go`（`~/.config/autostart/*.desktop`） |
| GPU 指標（選用） | `internal/metrics/gpu_other.go`（可拆 `gpu_darwin.go`） | `internal/metrics/gpu_other.go`（可拆 `gpu_linux.go`，支援 NVML / sysfs） |
| 系統確認對話框 | `internal/tray/dialog_other.go`（拆 `dialog_darwin.go`） | `internal/tray/dialog_other.go`（拆 `dialog_linux.go`） |
| 安裝腳本 | `scripts/darwin/` | `scripts/linux/` |
