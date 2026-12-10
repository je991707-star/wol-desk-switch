# Rouse Host（Go 系統匣單一行程版）

輕量級、跨平台架構的系統匣常駐程式（Go，執行檔 `rouse-host.exe`），以**單一行程**同時提供系統匣選單、本機配對 QR Code 頁面與區網被動 HTTPS／HTTP API，專供手機 Rouse App 偵測開關機、即時效能監控與遠端關機。

- **純被動 API**：不發送任何 UDP 廣播、多播或 mDNS 探索封包。
- **HTTPS API（`0.0.0.0:47801`）**：預設啟用 TLS 1.2+，首次啟動自動產生 10 年期 ECDSA P-256 自簽憑證（`C:\ProgramData\Rouse\server.crt`／`server.key`，私鑰 ACL 僅限 `SYSTEM`、`Administrators` 與執行使用者唯讀），手機端採憑證 DER SHA-256 指紋釘選驗證，不依賴系統 CA。
- **向後相容 HTTP API（`0.0.0.0:47800`）**：與 HTTPS 共用同一組 handler 與 `X-API-Key` 驗證，由 `config.json` 之 `allow_http`（預設 `true`）控制；設為 `false` 時不監聽 port `47800`。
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

## 2. 安裝與解除安裝（Windows 安裝檔）

### 安裝或升級（全新安裝／從舊版升級）
1. 執行 **`dist\RouseHost-Setup-<版本>.exe`**（需系統管理員權限）。
2. 安裝精靈（繁體中文）沿用既有 `AppId`，從舊版原地升級後控制台僅保留單一 **Rouse Host** 項目，並依序自動完成：
   - 若舊版程式或 `rouse-host.exe` 正在執行，先執行 `--quit` 通知優雅結束（逾時 10 秒強制結束）。
   - 安裝 `rouse-host.exe` 至 `C:\Program Files\Rouse\`。
   - 執行 `--init-config` 建立 `C:\ProgramData\Rouse\config.json`（已存在則保留 API Key；若存在舊版設定 `C:\ProgramData\WolAgent\config.json` 或舊 `.NET` `appsettings.json` 則自動遷移 `apiKey`、`mac`、`port`），並確保自簽 HTTPS 憑證與私鑰（`server.crt`／`server.key`，升級時不覆寫既有憑證）。
   - 執行 `--cleanup-legacy` 清除舊版 `.NET` 服務、舊版 Go 行程、舊自動啟動項目、舊防火牆規則、舊開始功能表捷徑與舊安裝檔，並於確認新設定檔存在後刪除舊設定資料夾。
   - 執行 `--firewall add` 先刪除舊名稱規則並建立三條**僅限私人（Private）網路**的防火牆規則：
     - `Rouse Host (TCP 47800)`
     - `Rouse Host (TCP 47801)`
     - `Rouse Host (ICMPv4 Echo)`（ICMPv4 type 8）
   - 寫入 `HKLM\Software\Microsoft\Windows\CurrentVersion\Run\RouseHost` 並建立開始功能表捷徑「Rouse Host」。
3. 完成頁預設勾選「立即啟動 Rouse Host」（以目前非系統管理員使用者身分啟動）；**首次安裝**時會自動在瀏覽器開啟 `http://127.0.0.1:47802/pair` 方便立刻配對。

> **提醒**：防火牆規則僅允許「私人（Private）」網路設定檔；若目前 Wi-Fi／有線網路被 Windows 設為「公用」，請改為「私人網路」。

### 解除安裝
從 Windows「設定 → 應用程式」找到 **Rouse Host** 執行解除安裝，精靈會自動：
1. 執行 `rouse-host.exe --quit` 結束執行中的程式。
2. 執行 `rouse-host.exe --firewall remove` 移除三條防火牆規則。
3. 移除 `Run` 項目、開始功能表捷徑與 `C:\Program Files\Rouse\`。
4. 分別詢問是否同時刪除設定（`C:\ProgramData\Rouse\`，包含 API Key 與 HTTPS 憑證）與日誌（`%LOCALAPPDATA%\Rouse\logs`）。

---

## 3. 建置安裝檔與發佈新版本

### 前置工具
1. **Go**（建議 Go 1.24+，[go.dev/dl](https://go.dev/dl/)）
2. **Inno Setup 6**（提供 `ISCC.exe`）：
   ```powershell
   winget install JRSoftware.InnoSetup
   ```
3. **Node.js**（選用，若修改 `assets/icons/*.svg` 時用以重新產生多尺寸 `.ico`／`.png`）

### 一鍵建置安裝檔
於倉庫或 `agent/` 目錄執行：
```powershell
powershell -ExecutionPolicy Bypass -File ".\agent\installer\build-installer.ps1"
```
腳本會自動：
1. 從 git tag 讀取版本號（無 tag 時使用 `0.0.0-dev`）。
2. 由 `agent/assets/icons/*.svg` 產生多尺寸 `.ico`／`.png` 與安裝程式圖示。
3. 將版本號與電源圖示嵌入 `rouse-host.exe` 資源（`go-winres`）並以 `-ldflags "-X rouse-host/internal/version.Version=..."` 編譯。
4. 執行 `go test -count=1 ./...`。
5. 呼叫 `ISCC.exe` 編譯 `agent/installer/rouse-host.iss`（使用 `agent/installer/languages/ChineseTraditional.isl`，來源為 Inno Setup 官方社群維護庫 [jrsoftware/issrc](https://github.com/jrsoftware/issrc/blob/main/Files/Languages/ChineseTraditional.isl)），輸出至 **`dist/RouseHost-Setup-<版本>.exe`**。

### 發佈新版本流程（打 tag → 建置）
```powershell
git tag v1.2.0
powershell -ExecutionPolicy Bypass -File ".\agent\installer\build-installer.ps1"
# 輸出：dist\RouseHost-Setup-1.2.0.exe（執行檔版本資訊、啟動日誌、配對頁頁尾與安裝檔版本皆為 1.2.0）
```

### 跨平台編譯檢查
```powershell
cd agent
go test ./...
$env:GOOS = "windows"; $env:GOARCH = "amd64"; go build ./...
$env:GOOS = "linux";   $env:GOARCH = "amd64"; go build ./...
```

---

## 4. `rouse-host.exe` 子指令與系統匣操作

### 維護子指令（不啟動系統匣與 HTTP server，以 exit code 回報結果）
- `rouse-host.exe --init-config`（需系統管理員）：建立／保留 `C:\ProgramData\Rouse\config.json` 與自簽憑證 `server.crt`／`server.key`（升級不覆寫），並遷移舊版設定。
- `rouse-host.exe --cleanup-legacy [installDir]`（需系統管理員）：清除舊版 `.NET` 服務與舊版 Go 安裝殘留（行程、自動啟動、舊防火牆規則、舊捷徑與檔案，並於確認新設定存在後刪除舊設定資料夾）。
- `rouse-host.exe --firewall add|remove [exePath]`（需系統管理員）：先移除舊名稱規則並建立或移除三條僅限私人網路之防火牆規則（`TCP 47800`、`TCP 47801`、`ICMPv4 Echo`；固定名稱，不重複建立）。
- `rouse-host.exe --fix <id|all>`（需系統管理員）：修正指定的 Windows WOL 或連線設定（`fast_startup`、`wake_enabled`、`magic_only`、`wol_magic`、`wol_shutdown`、`eee`、`net_profile`、`firewall`、`firewall_https` 或 `all`），修改網卡進階屬性後自動重啟網卡一次以生效。
- `rouse-host.exe --regen-key`：以 `crypto/rand` 重新產生 API Key 並原子寫回 `C:\ProgramData\Rouse\config.json`（日誌僅記錄時間不記錄 Key 本身）；若 Rouse Host 正在執行，透過本機 `POST http://127.0.0.1:47802/reload-key` 通知執行中的行程即時套用新 Key。
- `rouse-host.exe --regen-cert`：重新產生 10 年期 ECDSA P-256 自簽憑證與私鑰並原子寫回 `C:\ProgramData\Rouse\server.crt`／`server.key`（設定嚴格 ACL 限縮私鑰存取）；若 Rouse Host 正在執行，透過本機 `POST http://127.0.0.1:47802/reload-cert` 通知 HTTPS server 不重啟熱切換新憑證。
- `rouse-host.exe --quit`：透過本機 `POST http://127.0.0.1:47802/quit` 通知執行中的程式正常結束，10 秒內未結束則強制終止。
- `rouse-host.exe --version`：印出目前版本號。

### 系統匣操作與日誌位置
- **系統匣圖示**：細線電源符號＋右下角 LED（綠 `#2E9E4F`＝執行中、紅 `#C62828`＝錯誤），每 10 秒輪詢 Windows `HKCU\...\Personalize\SystemUsesLightTheme` 自動適配深色／淺色工作列；啟動時執行單次 WOL 診斷，若有失敗項目則於 Tooltip 附加 `（N 項設定需要檢查）`（不定期輪詢 WMI）。
- **系統匣右鍵選單**：
  - **顯示配對 QR Code**：開啟本機 `http://127.0.0.1:47802/pair`（離線配對頁，含 v2 QR Code、API Key 遮蔽／顯示／複製／手動重新產生、手動重新產生憑證按鈕、API 狀態與每 2 秒輪詢 `/status` 更新之手機連線資訊）。
  - **重新產生 API Key**：開啟本機 `http://127.0.0.1:47802/pair?regen=1` 並自動帶出重新產生確認提示。
  - **WOL 檢查**：開啟本機 `http://127.0.0.1:47802/pair#diagnostics`，顯示 13 項 Windows WOL 與手機連線設定唯讀檢查結果（含 HTTPS port 47801 防火牆規則），並對可修正項目提供一鍵提權（UAC）修正與網卡中斷確認提示。
  - **開啟日誌資料夾**：開啟 `%LOCALAPPDATA%\Rouse\logs\`（以 lumberjack 自動輪替，保留 7 天）。
  - **開機時自動啟動**：切換 `HKCU\...\Explorer\StartupApproved\Run\RouseHost`（與工作管理員「啟動應用程式」同步）。
  - **結束**：跳出確認對話框後先優雅關閉 HTTP server 再退出。
- **重複啟動行為**：若已執行中，再次開啟 `rouse-host.exe` 不會出現第二個系統匣圖示，會直接開啟配對頁面後退出；若 port 47800 被其他程式占用，則跳出警告提示。

---

## 5. Linux x64 版（Debian `.deb` 與跨發行版 `.tar.gz`）

Linux x64 版以 `CGO_ENABLED=0` 靜態編譯（無 glibc 版本相依），同一份執行檔同時支援 **Headless `systemd` 系統服務**（含 Polkit 最小權限關機規則與 `--pair-qr` 終端機 QR Code）與 **桌面系統匣模式**（無桌面／D-Bus 時自動切換 headless），並支援 NVIDIA（`nvidia-smi`）與 AMD（`/sys/class/drm` sysfs）GPU 監控、實體磁碟過濾與 `ethtool` WOL 診斷／持久化修正。

### 一鍵跨平台建置（Windows PowerShell）
```powershell
powershell -ExecutionPolicy Bypass -File ".\agent\installer\linux\build-linux.ps1"
# 輸出：
#   dist\rouse-host_<版本>_amd64.deb              (Debian / Ubuntu / Mint)
#   dist\rouse-host-<版本>-linux-amd64.tar.gz     (通用 x64 Linux：Fedora / Arch / openSUSE / Debian)
```

### 安裝方式（Linux 主機端）
- **Debian / Ubuntu / Mint**：
  ```bash
  sudo apt install ./rouse-host_<版本>_amd64.deb
  sudo rouse-host --pair-qr
  sudo rouse-host --check
  ```
- **其他 x64 Linux 發行版（Fedora / Arch / openSUSE 等）**：
  ```bash
  tar -xzf rouse-host-<版本>-linux-amd64.tar.gz
  cd rouse-host-<版本>-linux-amd64
  sudo ./install.sh                  # 預設：systemd Headless 系統服務（含 Polkit 關機授權）
  # 或桌面使用者模式：./install.sh --mode=desktop
  # 或兩者皆安裝：sudo ./install.sh --mode=both
  ```

---

## 6. 未來移植至 macOS 需補齊的檔案

目前結構已透過檔名後綴與 build tag 隔離平台程式碼（Windows 與 Linux x64 皆已完整實作，macOS 可編譯且不支援功能回傳 `ErrNotSupported`）：

| 功能 | macOS (`darwin`) | Linux (`linux`, 已完成) |
|---|---|---|
| 關機／取消關機 | `internal/power/power_darwin.go` | `internal/power/power_linux.go` + `power_scheduler.go` |
| 開機自動啟動 | `internal/autostart/autostart_darwin.go`（`~/Library/LaunchAgents/`） | `internal/autostart/autostart_linux.go`（`~/.config/autostart/*.desktop`）＋ `systemd` |
| 系統維護子指令 | `internal/admin/admin_other.go`（拆 `admin_darwin.go`） | `internal/admin/admin_linux.go`（`ufw`/`firewalld`/`pkexec`） |
| WOL 設定檢查 | `internal/diagnostics/diagnostics_other.go` | `internal/diagnostics/diagnostics_linux.go` + `fix_linux.go`（`ethtool`＋持久化） |
| GPU 指標（選用） | `internal/metrics/gpu_other.go`（可拆 `gpu_darwin.go`） | `internal/metrics/gpu_linux.go`（NVIDIA `nvidia-smi` + AMD sysfs） |
| 系統確認對話框 | `internal/tray/dialog_other.go`（拆 `dialog_darwin.go`） | Headless 自動偵測 + 桌面 `StatusNotifierItem` |
| 安裝封裝 | `installer/darwin/` | `installer/linux/`（`.deb` + 通用 `.tar.gz` + `install.sh`） |
