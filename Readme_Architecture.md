# 專案架構文件（Readme_Architecture）

本專案為桌上型 Wake-on-LAN 開關機與即時效能監控系統，包含 Android 手機端 App 與 Go 單一行程系統匣主機端 Agent。

---

## 目錄總覽

- `docs/wol-monitor-architecture.md`：系統整體架構設計文件。
- `android/`：Android 手機 App 專案（Kotlin + WebView 本地淺色 HTML/CSS + Canvas 2D，minSdk 24）。
- `android/README.md`：Android App 編譯、`adb install -r` 安裝與配對指南。
- `agent/`：Go 主機端單一行程系統匣程式（提供區網被動 HTTP API、按需效能監控與本機 QR Code 配對頁面；完整實作 Windows，並預留 macOS／Linux 跨平台結構）。
- `agent/README.md`：Go 環境、建置、跨平台驗證、Windows 安裝／從舊版升級／解除安裝、日誌與移植指南。

---

## Android App（`android/`）

### 建置與設定檔
- `android/settings.gradle.kts`：Gradle 專案模組與 repository 設定。
- `android/build.gradle.kts`：Root Gradle plugin 宣告（AGP 與 kotlinx.serialization）。
- `android/gradle.properties`：Gradle JVM、AndroidX 與 R 類別編譯設定。
- `android/gradle/libs.versions.toml`：Version Catalog，鎖定 AGP、Kotlin、Activity/Lifecycle、Coroutines、DataStore、kotlinx.serialization、`zxing-android-embedded`（離線 QR 掃描）與 JUnit 版本（皆支援 `minSdk 24`）。
- `android/app/build.gradle.kts`：`:app` 模組建置腳本（`minSdk 24`、`compileSdk 37`、`targetSdk 37`）。
- `android/app/src/main/AndroidManifest.xml`：宣告網路、Wi-Fi、Multicast、震動與相機權限、`usesCleartextTraffic="true"`，以及標準 `LAUNCHER` 入口。
- `android/app/src/main/res/`：App 名稱、淺色無標題列主題（`#F3F2EE`）、Android 7.x 相容 PNG 圖示與 API 26+ Adaptive Icon。

### 前端介面（`android/app/src/main/assets/ui/`）
- `index.html`：淺暖灰白主畫面（非 `ONLINE` 顯示單一大按鈕；`ONLINE` 顯示監控儀表板與頂部縮小版「長按關機」按鈕、右上角「設定」按鈕）、設定頁（含連線診斷資訊與「掃描 QR」按鈕）及關機確認對話框。
- `style.css`：樸實低飽和淺色純 Flexbox 樣式（不含 CSS Grid、CSS 變數與外部函式庫），支援直向與橫向（`@media (orientation: landscape)`）免捲動版面，相容 Android 7.0 內建 WebView。
- `app.js`：ES5 相容前端邏輯，負責狀態渲染、`window.onMetrics(...)` 增量 DOM 更新（不重建既有 DOM）、原生 Canvas 2D 60 筆 CPU／GPU 折線圖（離開 `ONLINE` 清空歷史）、null 欄位隱藏、2 秒長按關機確認流程、表單驗證與 `AndroidBridge` 雙向通訊。

### 應用程式碼（`android/app/src/main/java/com/wol/app/`）
- `MainActivity.kt`：應用程式入口，負責沉浸式全螢幕、`FLAG_KEEP_SCREEN_ON`、`onStart` / `onStop` 前景生命週期通知、載入本地 HTML/CSS WebView、`AndroidBridge`（`@JavascriptInterface`）、以 `window.onMetrics(...)` 推送監控 JSON、ZXing QR Code 掃描（`ScanContract`）、震動回饋與設定頁返回鍵處理。
- `HostViewModel.kt`：單一 ViewModel + `StateFlow`，串接 DataStore 設定、Magic Packet 發送、固定 IP／快取 IP／ARP 解析優先序、每 5 秒 `GET /health` 輪詢、MAC 不符清除快取重查、`ONLINE` 且前景時每 2 秒 `GET /metrics` 輪詢（不影響狀態機，401 顯示「API Key 錯誤」，其他失敗顯示「暫無資料」）、`POST /power/shutdown` 關機，並輸出診斷資訊供設定頁顯示。
- `state/HostStateMachine.kt`：Pure Kotlin 四狀態機 reducer（`OFF` / `BOOTING` / `ONLINE` / `SHUTTING_DOWN`），僅由 `/health` 與開關機操作驅動，處理開機／關機 120 秒逾時與連續 3 次 `/health` 失敗回到 `OFF`。
- `wol/MacAddress.kt`：Pure Kotlin MAC 位址解析、格式驗證（接受 `:` 或 `-` 分隔與 1–2 位十六進位）與正規化（轉大寫、統一 `:`、補齊前導 0）。
- `wol/MagicPacket.kt`：Pure Kotlin 102-byte Magic Packet payload 建構，以及取得／釋放 `WifiManager.MulticastLock` 並透過 UDP 廣播至 port 9 與 7（各 3 次、間隔 100ms）的傳送實作。
- `wol/PairingQrParser.kt`：Pure Kotlin QR Code 配對內容解析器，支援 JSON（`apiKey`、`mac`、`hostname`，相容舊 `token` 欄位）與純文字 API Key。
- `network/AgentModels.kt`：`AgentHealthPayload`、`AgentMetricsPayload`（含 CPU／記憶體／GPU／磁碟／網路／開機時間，所有欄位皆可為 `null`，解析忽略未知欄位）、`AgentMetricsParser`、`HealthCheckResult`、`MetricsFetchResult` 與 `ShutdownResult`。
- `network/NetworkMath.kt`：Pure Kotlin IPv4 驗證、Android little-endian DHCP 整數轉換、CIDR 遮罩與廣播位址計算，以及子網掃描目標位址列舉。
- `network/ArpParser.kt`：Pure Kotlin `/proc/net/arp` 解析器，過濾未完成或無效項目並依正規化 MAC 找出對應 IP（僅供 IP 解析，不作開機判斷）。
- `network/HostDiscovery.kt`：Android 網路層（`HostNetworkClient` / `AndroidHostNetworkClient`），負責偵測 Wi-Fi 子網與廣播位址、ARP 解析（先讀 `/proc/net/arp`，找不到才做子網 UDP 掃描再讀一次，且子網掃描最多每 60 秒一次）、`GET /health`（逾時 2 秒）、`GET /metrics`（帶 `X-API-Key`，逾時 2 秒）與 `POST /power/shutdown`（帶 `X-API-Key`，逾時 3 秒）。
- `data/Settings.kt`：DataStore 偏好設定儲存層（`Host` 資料模型與 `SettingsRepository`），以 `List<Host>` JSON 陣列持久化主機名稱、MAC、固定 IP、廣播覆寫、API Key（自動相容遷移舊 `token` 欄位）、開機逾時與快取 IP。

### JVM 單元測試（`android/app/src/test/java/com/wol/app/`）
- `wol/MacAddressTest.kt`：MAC 位址解析、格式驗證、補齊前導 0 與正規化測試。
- `wol/MagicPacketTest.kt`：Magic Packet 102-byte payload 結構與異常輸入測試。
- `wol/PairingQrParserTest.kt`：QR Code JSON、相容舊 `token` 與純文字 API Key 解析測試。
- `network/AgentMetricsPayloadTest.kt`：`/metrics` 完整欄位、部分 `null` 與忽略未知欄位解析測試。
- `network/NetworkMathTest.kt`：IPv4 驗證、DHCP little-endian 廣播位址計算、遮罩驗證與子網掃描範圍測試。
- `network/ArpParserTest.kt`：`/proc/net/arp` 解析、單字元 hex MAC 正規化、不完整項目過濾與介面優先序測試。
- `state/HostStateMachineTest.kt`：四狀態機 reducer 全轉換路徑、開機／關機逾時、API Key／連線錯誤維持 `ONLINE`、手動開機偵測與連續 3 次失敗退回 `OFF` 測試。

---

## Go 主機端系統匣 Agent（`agent/`）

### 模組與入口
- `agent/go.mod`、`agent/go.sum`：Go module 與依賴鎖定（`fyne.io/systray`、`gopsutil/v4`、`go-qrcode`、`lumberjack.v2`、`golang.org/x/sys`）。
- `agent/cmd/wolagent/main.go`：單一行程入口，設定 lumberjack 7 天輪替日誌（`%LOCALAPPDATA%\WolAgent\logs\wolagent.log`）、載入／遷移設定、以 port `47800` 實作單一執行個體鎖（重複啟動時檢測 `/health` 決定開啟配對頁或顯示占用警告），協調啟動 API server、本機配對 server、按需監控取樣器與系統匣，並於退出時優雅關閉 HTTP server。
- `agent/cmd/wolagent/winres/` 與 `.syso`：透過 `go-winres` 嵌入 Windows 執行檔圖示、manifest 與版本資訊。

### 內部套件（`agent/internal/`）
- `internal/api/server.go`、`server_test.go`、`testdata/*.golden.json`：純被動 HTTP API（監聽 `0.0.0.0:47800`），提供 `GET /health`、`GET /metrics`、`POST /power/shutdown`、`POST /power/cancel`，以常數時間驗證 `X-API-Key`（相容舊 `X-Token`），並附 golden file 相容性測試。
- `internal/metrics/`：
  - `models.go`：`/metrics` JSON 資料模型（顯式保留 `null` 欄位）。
  - `calculators.go`、`metrics_test.go`：Pure Go CPU 差值、網路速率、GPU `engtype_3D` 加總／上限 100 與 `null` JSON 測試。
  - `collector.go`、`disks_windows.go`、`disks_other.go`：共用 `gopsutil/v4` 取樣（Windows 固定磁碟以 `GetDriveTypeW` 過濾、網路速率只算主要網卡），單來源錯誤隔離與 5 分鐘日誌節流。
  - `gpu_windows.go`、`gpu_other.go`：Windows DXGI 64-bit（Registry 備援）顯卡名稱與 VRAM 總量、PDH `PdhAddEnglishCounterW` 讀取 `GPU Engine`（`engtype_3D`）與 `GPU Adapter Memory`（`Dedicated Usage`）、以及 `NewLazySystemDLL("nvml.dll")` 動態讀取 NVIDIA GPU 溫度；非 Windows 回傳 `nil`。
  - `sampler.go`：每秒背景按需取樣器，30 秒無 `/metrics` 請求自動暫停，喚醒時等待首筆有效取樣（最多 1.5 秒）。
- `internal/power/`：`power.go`、`power_windows.go`（`CREATE_NO_WINDOW` 執行 `shutdown /s /t 10` 與 `shutdown /a`）、`power_darwin.go`、`power_linux.go`（回傳 `ErrNotSupported`，API 回 `501`）。
- `internal/netinfo/`：`netinfo.go`、`netinfo_test.go`，以 `net.Dial("udp", "8.8.8.8:53")` 找出對外介面並對應 `net.Interfaces()` 取得大寫 `:` 分隔 MAC，支援設定檔手動覆寫。
- `internal/config/`：`config.go`、`paths_windows.go`（`C:\ProgramData\WolAgent\config.json` 與舊版 `C:\Program Files\WolAgent\appsettings.json` 遷移）、`paths_darwin.go`、`paths_linux.go`、`config_test.go`。
- `internal/pairing/server.go`：僅監聽 `127.0.0.1:47802`（不開防火牆），提供 `/pair` 配對頁面與 `/qr.png` QR Code 圖片（編碼 `{"apiKey","mac","hostname"}`）。
- `internal/autostart/`：`autostart.go`、`autostart_windows.go`（搭配 `HKLM Run` 與 `HKCU StartupApproved\Run` 控制目前使用者開機啟動狀態）、`autostart_darwin.go`、`autostart_linux.go`（stub）。
- `internal/tray/`：`tray.go`、`icons_windows.go`、`icons_other.go`、`assets/icon_*.ico|png`、`dialog_windows.go`（`MessageBoxW` 退出確認與警告）、`dialog_other.go`、`open_windows.go`、`open_darwin.go`、`open_linux.go`。

### Windows 安裝與維運腳本（`agent/scripts/windows/`）
- `install.ps1`：需系統管理員權限，移除舊版 `.NET` 服務／執行檔、遷移設定至 `C:\ProgramData\WolAgent\config.json`、安裝 `wolagent.exe` 至 `C:\Program Files\WolAgent\`、寫入 `HKLM Run`、建立私人網路專用 TCP 47800 與 ICMPv4 Echo（type 8）兩條防火牆規則，並透過 `explorer.exe` 以目前使用者身分（非系統管理員）啟動程式。
- `uninstall.ps1`：需系統管理員權限，結束程式並移除 Run 項目、兩條防火牆規則、安裝目錄與 `ProgramData` 設定。
- `agent/README.md`：Go 安裝、建置、測試、安裝／升級／解除安裝、日誌與跨平台移植指南。
