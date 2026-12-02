# 專案架構文件（Readme_Architecture）

本專案為桌上型 Wake-on-LAN 開機鍵與主機狀態監控系統，目前包含設計文件與 Android 端應用程式。

---

## 目錄總覽

- `docs/wol-monitor-architecture.md`：系統整體架構設計文件。
- `android/`：Android 手機 App 專案（Kotlin + Jetpack Compose，minSdk 24）。
- `android/README.md`：Android App 編譯、`adb install -r` 安裝、設為預設桌面與退出還原指南。

---

## Android App（`android/`）

### 建置與設定檔
- `android/settings.gradle.kts`：Gradle 專案模組與 repository 設定。
- `android/build.gradle.kts`：Root Gradle plugin 宣告。
- `android/gradle.properties`：Gradle JVM、AndroidX 與 R 類別編譯設定。
- `android/gradle/libs.versions.toml`：Version Catalog，統一鎖定 AGP、Kotlin、Compose BOM、Lifecycle/ViewModel、Coroutines、DataStore、kotlinx.serialization 與 JUnit 版本（皆支援 `minSdk 24`）。
- `android/app/build.gradle.kts`：`:app` 模組建置腳本（`minSdk 24`、`compileSdk 37`、`targetSdk 37`）。
- `android/app/src/main/AndroidManifest.xml`：宣告網路、Wi-Fi、Multicast、震動權限，以及 `MainActivity` 的 `LAUNCHER`、`HOME`、`DEFAULT` 啟動器設定。
- `android/app/src/main/res/`：App 名稱、深色無標題列主題、Android 7.x 相容 PNG 圖示與 API 26+ Adaptive Icon。

### 應用程式碼（`android/app/src/main/java/com/wol/app/`）
- `MainActivity.kt`：應用程式入口，負責沉浸式全螢幕、`FLAG_KEEP_SCREEN_ON`、依主機狀態調整 `window.attributes.screenBrightness`（`OFF` 時最低亮度，`BOOTING` / `ONLINE` / 設定頁時恢復系統亮度）、HOME 模式攔截返回鍵，以及主畫面右上角長按 2 秒進入設定頁的觸控手勢。
- `HostViewModel.kt`：單一 ViewModel + `StateFlow`，串接 DataStore 設定、Magic Packet 發送、IP 快取優先 + ARP 重新解析流程、依狀態切換輪詢間隔（`OFF` 5 秒、`BOOTING` 2 秒、`ONLINE` 5 秒）與 `BOOTING` 秒數計時。
- `state/HostStateMachine.kt`：Pure Kotlin 狀態機 reducer（`HostStatus`、`HostMachineState`、`HostEvent`、`HostStateMachine.reduce`），處理 `OFF` / `BOOTING` / `ONLINE` 狀態轉換、開機逾時錯誤訊息（「開機失敗，再按一次」）與 `ONLINE` 連續 3 次探測失敗回到 `OFF`。
- `wol/MacAddress.kt`：Pure Kotlin MAC 位址解析、格式驗證（接受 `:` 或 `-` 分隔）與正規化。
- `wol/MagicPacket.kt`：Pure Kotlin 102-byte Magic Packet payload 建構，以及取得/釋放 `WifiManager.MulticastLock` 並透過 UDP 廣播至 port 9 與 7（各 3 次、間隔 100ms）的傳送實作。
- `network/NetworkMath.kt`：Pure Kotlin IPv4 驗證、Android little-endian DHCP 整數轉換、CIDR 遮罩與廣播位址計算，以及子網掃描目標位址列舉。
- `network/ArpParser.kt`：Pure Kotlin `/proc/net/arp` 解析器，過濾未完成或無效項目並依正規化 MAC 找出對應 IP（僅供 IP 解析，不作開機判斷）。
- `network/HostDiscovery.kt`：Android 網路層（`HostNetworkClient` / `AndroidHostNetworkClient`），從 `WifiManager.dhcpInfo` 與 `NetworkInterface` 推算廣播位址與子網、對子網主機發送小 UDP 封包後讀取 `/proc/net/arp`，並對指定 port 執行 1 秒逾時的 TCP 探測。
- `data/Settings.kt`：DataStore 偏好設定儲存層（`Host` 資料模型與 `SettingsRepository`），以 `List<Host>` JSON 陣列格式持久化主機設定與快取 IP。
- `ui/theme/Theme.kt`：深色高對比 Material 3 主題配色。
- `ui/PowerButtonScreen.kt`：`OFF` 狀態畫面，顯示中央大開機鍵、震動回饋（相容 API 24+）、開機失敗提示與未設定 MAC 時的設定引導。
- `ui/BootingScreen.kt`：`BOOTING` 狀態畫面，顯示等待進度環、經過秒數、逾時秒數與 TCP 探測 port。
- `ui/DashboardScreen.kt`：`ONLINE` 狀態畫面，顯示「已開機」、主機名稱、目前 IP、開機時間與已運作時間，並預留後續監控儀表板區塊。
- `ui/SettingsScreen.kt`：設定頁，提供主機名稱、MAC 位址即時驗證、自動推算／手動覆寫廣播位址、TCP 探測 port 與開機逾時秒數設定。

### JVM 單元測試（`android/app/src/test/java/com/wol/app/`）
- `wol/MacAddressTest.kt`：MAC 位址解析、格式驗證與正規化測試。
- `wol/MagicPacketTest.kt`：Magic Packet 102-byte payload 結構與異常輸入測試。
- `network/NetworkMathTest.kt`：IPv4 驗證、DHCP little-endian 廣播位址計算、遮罩驗證與子網掃描範圍測試。
- `network/ArpParserTest.kt`：`/proc/net/arp` 解析、不完整項目過濾與介面優先序測試。
- `state/HostStateMachineTest.kt`：狀態機 reducer 全轉換路徑、開機逾時、手動開機偵測與連續 3 次失敗退回 `OFF` 測試。
