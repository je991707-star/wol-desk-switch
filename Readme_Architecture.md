# 專案架構文件（Readme_Architecture）

本專案為桌上型 Wake-on-LAN 開關機系統，包含 Android 手機端 App 與 Windows 主機端被動 HTTP Agent 服務。

---

## 目錄總覽

- `docs/wol-monitor-architecture.md`：系統整體架構設計文件。
- `android/`：Android 手機 App 專案（Kotlin + Jetpack Compose，minSdk 24）。
- `android/README.md`：Android App 編譯、`adb install -r` 安裝與設定指南。
- `agent/`：Windows 主機 Agent 服務（.NET 10 LTS Worker Service + ASP.NET Core Minimal API）。
- `agent/README.md`：Windows Agent 建置、發佈單一執行檔、安裝／解除安裝與檢視日誌指南。

---

## Android App（`android/`）

### 建置與設定檔
- `android/settings.gradle.kts`：Gradle 專案模組與 repository 設定。
- `android/build.gradle.kts`：Root Gradle plugin 宣告。
- `android/gradle.properties`：Gradle JVM、AndroidX 與 R 類別編譯設定。
- `android/gradle/libs.versions.toml`：Version Catalog，統一鎖定 AGP、Kotlin、Compose BOM、Lifecycle/ViewModel、Coroutines、DataStore、kotlinx.serialization 與 JUnit 版本（皆支援 `minSdk 24`）。
- `android/app/build.gradle.kts`：`:app` 模組建置腳本（`minSdk 24`、`compileSdk 37`、`targetSdk 37`）。
- `android/app/src/main/AndroidManifest.xml`：宣告網路、Wi-Fi、Multicast、震動權限、`usesCleartextTraffic="true"`，以及標準 `LAUNCHER` 入口（不含 HOME launcher）。
- `android/app/src/main/res/`：App 名稱、深色無標題列主題、Android 7.x 相容 PNG 圖示與 API 26+ Adaptive Icon。

### 應用程式碼（`android/app/src/main/java/com/wol/app/`）
- `MainActivity.kt`：應用程式入口，負責沉浸式全螢幕、`FLAG_KEEP_SCREEN_ON`、設定頁返回鍵處理，以及主畫面右上角長按 2 秒進入設定頁的觸控手勢。
- `HostViewModel.kt`：單一 ViewModel + `StateFlow`，串接 DataStore 設定、Magic Packet 發送、固定 IP／快取 IP／ARP 解析優先序、每 5 秒 `GET /health` 輪詢、MAC 不符清除快取重查、`POST /power/shutdown` 關機與 401「Token 錯誤」處理，並輸出「目前解析到的 IP」與「最後一次 `/health` 結果」供設定頁顯示。
- `state/HostStateMachine.kt`：Pure Kotlin 四狀態機 reducer（`OFF` / `BOOTING` / `ONLINE` / `SHUTTING_DOWN`），處理開機逾時（120 秒回 `OFF` 顯示「開機失敗」）、關機逾時（120 秒仍成功回 `ONLINE` 顯示「關機失敗」）、以及 `ONLINE`／`SHUTTING_DOWN` 連續 3 次 `/health` 失敗回到 `OFF`。
- `wol/MacAddress.kt`：Pure Kotlin MAC 位址解析、格式驗證（接受 `:` 或 `-` 分隔與 1–2 位十六進位）與正規化（轉大寫、統一 `:`、補齊前導 0）。
- `wol/MagicPacket.kt`：Pure Kotlin 102-byte Magic Packet payload 建構，以及取得／釋放 `WifiManager.MulticastLock` 並透過 UDP 廣播至 port 9 與 7（各 3 次、間隔 100ms）的傳送實作。
- `network/AgentModels.kt`：`AgentHealthPayload`（kotlinx.serialization JSON 模型）、`HealthCheckResult` 與 `ShutdownResult` 密封介面。
- `network/NetworkMath.kt`：Pure Kotlin IPv4 驗證、Android little-endian DHCP 整數轉換、CIDR 遮罩與廣播位址計算，以及子網掃描目標位址列舉。
- `network/ArpParser.kt`：Pure Kotlin `/proc/net/arp` 解析器，過濾未完成或無效項目並依正規化 MAC 找出對應 IP（僅供 IP 解析，不作開機判斷）。
- `network/HostDiscovery.kt`：Android 網路層（`HostNetworkClient` / `AndroidHostNetworkClient`），負責偵測 Wi-Fi 子網與廣播位址、ARP 解析（先讀 `/proc/net/arp`，找不到才做子網 UDP 掃描再讀一次，且子網掃描最多每 60 秒一次）、`GET http://<ip>:47800/health`（逾時 2 秒）與 `POST http://<ip>:47800/power/shutdown`（帶 `X-Token`，逾時 3 秒）。
- `data/Settings.kt`：DataStore 偏好設定儲存層（`Host` 資料模型與 `SettingsRepository`），以 `List<Host>` JSON 陣列持久化主機名稱、MAC、固定 IP、廣播覆寫、Token、開機逾時與快取 IP。
- `ui/theme/Theme.kt`：深色高對比 Material 3 主題配色。
- `ui/PowerButtonScreen.kt`：單一大按鈕主畫面，依狀態顯示「開機」「開機中…」「已開機（長按關機）」「關機中…」，含震動回饋、`ONLINE` 長按 2 秒進度環與關機確認對話框，以及錯誤訊息／首次設定引導。
- `ui/SettingsScreen.kt`：設定頁，頂端顯示「目前解析到的 IP」與「最後一次 `/health` 結果」除錯卡片，並提供主機名稱、MAC 即時驗證、固定 IP、Agent Token、自動／覆寫廣播位址與開機逾時設定。

### JVM 單元測試（`android/app/src/test/java/com/wol/app/`）
- `wol/MacAddressTest.kt`：MAC 位址解析、格式驗證、補齊前導 0 與正規化測試。
- `wol/MagicPacketTest.kt`：Magic Packet 102-byte payload 結構與異常輸入測試。
- `network/NetworkMathTest.kt`：IPv4 驗證、DHCP little-endian 廣播位址計算、遮罩驗證與子網掃描範圍測試。
- `network/ArpParserTest.kt`：`/proc/net/arp` 解析、單字元 hex MAC 正規化、不完整項目過濾與介面優先序測試。
- `state/HostStateMachineTest.kt`：四狀態機 reducer 全轉換路徑、開機／關機逾時、Token／連線錯誤維持 `ONLINE`、手動開機偵測與連續 3 次失敗退回 `OFF` 測試。

---

## Windows Agent（`agent/`）

### 專案與程式碼
- `agent/WolAgent.csproj`：.NET 10 LTS Web／Worker Service 專案檔，整合 `Microsoft.Extensions.Hosting.WindowsServices` 與 `win-x64` self-contained 單一執行檔發佈設定。
- `agent/Program.cs`：Windows Service 與 Kestrel HTTP 伺服器入口，監聽 `0.0.0.0:47800`（純被動 HTTP，不發送任何廣播或多播），實作 `GET /health`（免驗證）、`POST /power/shutdown`（`X-Token` 驗證）與 `POST /power/cancel`（`X-Token` 驗證）。
- `agent/NetworkMacResolver.cs`：解析實體乙太網路卡 MAC（優先篩選狀態為 Up、有 IPv4 預設閘道且排除虛擬介面者），並支援由 `appsettings.json` 的 `Mac` 手動覆寫與正規化。
- `agent/PowerCommandRunner.cs`：封裝呼叫系統 `shutdown.exe /s /t 10`（延遲 10 秒關機）與 `shutdown.exe /a`（取消關機）。
- `agent/appsettings.json`：服務設定檔（`Port`、`Token`、`Mac` 與 EventLog 日誌設定）。

### 安裝與維運腳本
- `agent/install.ps1`：需系統管理員權限，將發佈後的 `WolAgent.exe` 複製至 `C:\Program Files\WolAgent\`、首次安裝自動產生隨機 Token 寫入 `appsettings.json` 並顯示、透過 `sc.exe` 註冊開機自動啟動與失敗自動重啟的服務、新增僅限私人網路（Private）的 TCP 47800 防火牆規則並提醒檢查網路設定檔。
- `agent/uninstall.ps1`：需系統管理員權限，停止並移除 `WolAgent` 服務、防火牆規則與安裝目錄。
- `agent/README.md`：建置、發佈、安裝、解除安裝與查看事件日誌操作說明。
