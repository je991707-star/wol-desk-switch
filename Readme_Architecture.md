# 專案架構文件（Readme_Architecture）

本專案為桌上型 Wake-on-LAN 開關機系統，包含 Android 手機端 App、Windows 主機端被動 HTTP Agent 服務，以及 Windows QR Code 配對 GUI 工具。

---

## 目錄總覽

- `docs/wol-monitor-architecture.md`：系統整體架構設計文件。
- `android/`：Android 手機 App 專案（Kotlin + WebView 本地淺色 HTML/CSS，minSdk 24）。
- `android/README.md`：Android App 編譯、`adb install -r` 安裝與 QR Code 配對指南。
- `agent/`：Windows 主機 Agent 服務（.NET 10 LTS Worker Service + ASP.NET Core Minimal API）。
- `agent/README.md`：Windows Agent 與 GUI 建置、發佈、安裝／解除安裝與日誌檢視指南。
- `agent-gui/`：Windows 原生淺色 WinForms GUI 工具（顯示 API Key 與 MAC 配對 QR Code）。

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
- `index.html`：淺暖灰白單一大按鈕主畫面（右上角直接提供「設定」按鈕）、設定頁（含連線診斷資訊與「掃描 QR」按鈕）及關機確認對話框。
- `style.css`：樸實低飽和淺色樣式（相容 Android 7.0 內建 WebView，避免老化 LCD 亮點與現代不支援語法）。
- `app.js`：ES5 相容前端邏輯，負責狀態渲染、2 秒長按關機進度環、表單即時驗證、掃描結果回填與 `AndroidBridge` 雙向通訊。

### 應用程式碼（`android/app/src/main/java/com/wol/app/`）
- `MainActivity.kt`：應用程式入口，負責沉浸式全螢幕、`FLAG_KEEP_SCREEN_ON`、載入本地 HTML/CSS WebView、`AndroidBridge`（`@JavascriptInterface`）、ZXing QR Code 掃描（`ScanContract`）、震動回饋與設定頁返回鍵處理。
- `HostViewModel.kt`：單一 ViewModel + `StateFlow`，串接 DataStore 設定、Magic Packet 發送、固定 IP／快取 IP／ARP 解析優先序、每 5 秒 `GET /health` 輪詢、MAC 不符清除快取重查、`POST /power/shutdown` 關機與 401「API Key 錯誤」處理，並輸出「目前解析到的 IP」與「最後一次 `/health` 結果」供設定頁顯示。
- `state/HostStateMachine.kt`：Pure Kotlin 四狀態機 reducer（`OFF` / `BOOTING` / `ONLINE` / `SHUTTING_DOWN`），處理開機逾時（120 秒回 `OFF` 顯示「開機失敗」）、關機逾時（120 秒仍成功回 `ONLINE` 顯示「關機失敗」）、以及 `ONLINE`／`SHUTTING_DOWN` 連續 3 次 `/health` 失敗回到 `OFF`。
- `wol/MacAddress.kt`：Pure Kotlin MAC 位址解析、格式驗證（接受 `:` 或 `-` 分隔與 1–2 位十六進位）與正規化（轉大寫、統一 `:`、補齊前導 0）。
- `wol/MagicPacket.kt`：Pure Kotlin 102-byte Magic Packet payload 建構，以及取得／釋放 `WifiManager.MulticastLock` 並透過 UDP 廣播至 port 9 與 7（各 3 次、間隔 100ms）的傳送實作。
- `wol/PairingQrParser.kt`：Pure Kotlin QR Code 配對內容解析器，支援 JSON（`apiKey`、`mac`、`hostname`，相容舊 `token` 欄位）與純文字 API Key。
- `network/AgentModels.kt`：`AgentHealthPayload`（kotlinx.serialization JSON 模型）、`HealthCheckResult` 與 `ShutdownResult` 密封介面。
- `network/NetworkMath.kt`：Pure Kotlin IPv4 驗證、Android little-endian DHCP 整數轉換、CIDR 遮罩與廣播位址計算，以及子網掃描目標位址列舉。
- `network/ArpParser.kt`：Pure Kotlin `/proc/net/arp` 解析器，過濾未完成或無效項目並依正規化 MAC 找出對應 IP（僅供 IP 解析，不作開機判斷）。
- `network/HostDiscovery.kt`：Android 網路層（`HostNetworkClient` / `AndroidHostNetworkClient`），負責偵測 Wi-Fi 子網與廣播位址、ARP 解析（先讀 `/proc/net/arp`，找不到才做子網 UDP 掃描再讀一次，且子網掃描最多每 60 秒一次）、`GET http://<ip>:47800/health`（逾時 2 秒）與 `POST http://<ip>:47800/power/shutdown`（帶 `X-API-Key`，逾時 3 秒）。
- `data/Settings.kt`：DataStore 偏好設定儲存層（`Host` 資料模型與 `SettingsRepository`），以 `List<Host>` JSON 陣列持久化主機名稱、MAC、固定 IP、廣播覆寫、API Key（自動相容遷移舊 `token` 欄位）、開機逾時與快取 IP。

### JVM 單元測試（`android/app/src/test/java/com/wol/app/`）
- `wol/MacAddressTest.kt`：MAC 位址解析、格式驗證、補齊前導 0 與正規化測試。
- `wol/MagicPacketTest.kt`：Magic Packet 102-byte payload 結構與異常輸入測試。
- `wol/PairingQrParserTest.kt`：QR Code JSON、相容舊 `token` 與純文字 API Key 解析測試。
- `network/NetworkMathTest.kt`：IPv4 驗證、DHCP little-endian 廣播位址計算、遮罩驗證與子網掃描範圍測試。
- `network/ArpParserTest.kt`：`/proc/net/arp` 解析、單字元 hex MAC 正規化、不完整項目過濾與介面優先序測試。
- `state/HostStateMachineTest.kt`：四狀態機 reducer 全轉換路徑、開機／關機逾時、API Key／連線錯誤維持 `ONLINE`、手動開機偵測與連續 3 次失敗退回 `OFF` 測試。

---

## Windows Agent（`agent/`）與配對 GUI（`agent-gui/`）

### 背景服務（`agent/`）
- `agent/WolAgent.csproj`：.NET 10 LTS Web／Worker Service 專案檔，整合 `Microsoft.Extensions.Hosting.WindowsServices` 與 `win-x64` self-contained 單一執行檔發佈設定。
- `agent/Program.cs`：Windows Service 與 Kestrel HTTP 伺服器入口，監聽 `0.0.0.0:47800`（純被動 HTTP，不發送任何廣播或多播），實作 `GET /health`（免驗證）、`POST /power/shutdown`（`X-API-Key` 驗證，相容舊 `X-Token`）與 `POST /power/cancel`（`X-API-Key` 驗證）。
- `agent/NetworkMacResolver.cs`：解析實體乙太網路卡 MAC（優先篩選狀態為 Up、有 IPv4 預設閘道且排除虛擬介面者），並支援由 `appsettings.json` 的 `Mac` 手動覆寫與正規化。
- `agent/PowerCommandRunner.cs`：封裝呼叫系統 `shutdown.exe /s /t 10`（延遲 10 秒關機）與 `shutdown.exe /a`（取消關機）。
- `agent/appsettings.json`：服務設定檔（`Port`、`ApiKey`、`Mac` 與 EventLog 日誌設定）。

### 配對 QR Code GUI（`agent-gui/`）
- `agent-gui/WolAgentGui.csproj`：.NET 10 WinForms 專案檔，引用 `QRCoder` 與 `System.ServiceProcess.ServiceController`，連結共用 `agent/NetworkMacResolver.cs`，支援 `win-x64` self-contained 單一執行檔發佈。
- `agent-gui/Program.cs`：WinForms 入口。
- `agent-gui/MainForm.cs`：原生淺色簡潔視窗，讀取 `C:\Program Files\WolAgent\appsettings.json`（或本機目錄設定檔）之 `ApiKey`、偵測主機 MAC 與 `WolAgent` 服務狀態，即時生成配對 QR Code（`{"apiKey","mac","hostname"}`），並提供 API Key 複製與重新整理按鈕。

### 安裝與維運腳本
- `agent/install.ps1`：需系統管理員權限（相容 Windows PowerShell 5.1 與 7），將 `WolAgent.exe` 與 `WolAgentGui.exe` 複製至 `C:\Program Files\WolAgent\`、首次安裝自動產生隨機 API Key（升級時自動將舊 `Token` 遷移至 `ApiKey`）寫入無 BOM UTF-8 `appsettings.json` 並顯示、透過 `sc.exe` 註冊開機自動啟動與失敗自動重啟的服務、新增僅限私人網路（Private）的 TCP 47800 防火牆規則並提醒檢查網路設定檔。
- `agent/uninstall.ps1`：需系統管理員權限，停止並移除 `WolAgent` 服務、防火牆規則與安裝目錄。
- `agent/README.md`：服務與 GUI 建置、發佈、安裝、解除安裝與查看事件日誌操作說明。
