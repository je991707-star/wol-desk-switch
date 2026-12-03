# 專案架構文件（Readme_Architecture）

本專案為桌上型 Wake-on-LAN 開關機與即時效能監控系統，包含 Android 手機端 App 與 Go 單一行程系統匣主機端 Agent。

---

## 目錄總覽

- `README.md`：專案首頁說明（系統組成、需求、安裝、WOL 前置設定、已知限制與建置連結）。
- `CHANGELOG.md`：版本變更紀錄。
- `LICENSE`：MIT 授權條款。
- `docs/wol-monitor-architecture.md`：系統整體架構設計文件。
- `android/`：Android 手機 App 專案（Kotlin + WebView 本地離線 DeskPulse 淺紙白介面，minSdk 24）。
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
- `android/app/build.gradle.kts`：`:app` 模組建置腳本（`minSdk 24`、`compileSdk 37`、`targetSdk 37`、`versionName = "0.0.0-prealpha"`、`versionCode = 1`）。
- `android/app/src/main/AndroidManifest.xml`：宣告網路、Wi-Fi、Multicast、震動與相機權限、`usesCleartextTraffic="true"`，以及標準 `LAUNCHER` 入口。
- `android/app/src/main/res/`：App 名稱、淺紙白無標題列主題（`#EFEDE7`）、與主機端 `app.svg` 一致之暖紙白橘色電源符號 Android 7.x 相容 PNG 圖示（`mdpi`～`xxxhdpi`）與 API 26+ Adaptive Icon。

### 前端介面（`android/app/src/main/assets/ui/`）
- `index.html`：DeskPulse 暖紙白（`#EFEDE7`）離線介面，依 Stitch 設計稿以 `360×640`（直向）與 `640×360`（橫向）等比例換算排版：頂部含主機名稱／目前 IP（橫向時右側並排狀態 LED 與 IP）與無框齒輪圖示「設定」按鈕；非 `ONLINE`（`OFF`／`BOOTING`／`WAITING_LOGIN`）顯示中央圓形電源鍵（開機中沿外圈繪製 16 段圓形 SVG 進度環）；`ONLINE`／`SHUTTING_DOWN` 顯示 CPU／GPU 20 格分段式長條、細線分隔規格表（記憶體、顯示記憶體、磁碟、下載／上傳、開機時間，不顯示溫度）與 2 秒橫向橘色填滿「長按關機」按鈕；底部為 LED 狀態列與暫態錯誤行；另含 div 遮罩底部面板式關機確認對話框，以及採圖示返回／儲存、常駐表單欄位（API Key 預設顯示圓點遮罩＋末 4 碼膠囊，附顯示切換與複製按鈕）、淺色外框「掃描 QR Code 配對」按鈕與預設收合「進階選項」（展開顯示縮排連線診斷：解析到的 IP、最後一次 ping、最後一次 `/health`）之設定頁。
- `style.css`：集中於 `:root` 的 DeskPulse 色彩 CSS 變數與純 Flexbox 樣式（零外部依賴、不含 flex `gap`、CSS Grid、`aspect-ratio`、`inset`、`:is()`/`:where()`、`backdrop-filter`），依比例換算直向（`390 → 360`）與橫向（`720×405 → 640×360`）免捲動版面與 1.2s LED 閃爍動畫，相容 Android 7.0 內建 WebView（Chrome 51 基準）。
- `app.js`：純 ES5 前端邏輯，負責五狀態渲染（`OFF`／`BOOTING`／`WAITING_LOGIN`／`ONLINE`／`SHUTTING_DOWN`）、`window.onMetrics(...)` 增量 DOM 更新（原地更新文字／寬度／20 格分段 class，不重建 DOM；依設計稿記憶體／VRAM 標示 `GB`、磁碟顯示 `剩餘 … / … GiB` 並以深色長條代表已用空間比例，忽略 `tempC`）、null 欄位隱藏、2 秒長按關機（提前放開即時取消）、錯誤訊息 5 秒淡出、設定頁常駐表單即時驗證與 `AndroidBridge` 雙向通訊。

### 應用程式碼（`android/app/src/main/java/com/wol/app/`）
- `MainActivity.kt`：應用程式入口，負責沉浸式全螢幕、`FLAG_KEEP_SCREEN_ON`、`onStart` / `onStop` 前景生命週期通知、載入本地 HTML/CSS WebView、`AndroidBridge`（`@JavascriptInterface`）、推送狀態與 `lastPingText`／`lastHealthResultText`、以 `window.onMetrics(...)` 推送監控 JSON、ZXing QR Code 掃描（`ScanContract`）、震動回饋與設定頁返回鍵處理。
- `HostViewModel.kt`：單一 ViewModel + `StateFlow`，串接 DataStore 設定、Magic Packet 發送、固定 IP／快取 IP／ARP 解析優先序、每 5 秒 `GET /health` 輪詢（失敗時對目標 IP 執行 ICMPv4 ping 判斷是否停在 Windows 登入畫面並回報 `WAITING_LOGIN` 與 `lastPingText`）、MAC 不符清除快取重查、`ONLINE` 且前景時每 2 秒 `GET /metrics` 輪詢（不影響狀態機，401 顯示「API Key 錯誤」，其他失敗顯示「暫無資料」）、`POST /power/shutdown` 關機，並輸出診斷資訊供設定頁顯示。
- `state/HostStateMachine.kt`：Pure Kotlin 五狀態機 reducer（`OFF` / `BOOTING` / `WAITING_LOGIN` / `ONLINE` / `SHUTTING_DOWN`），由 `/health`、ICMP ping 與開關機操作驅動，處理開機／關機 120 秒逾時、`BOOTING`／`OFF` 收到 ping 切至 `WAITING_LOGIN`、`ONLINE` 連續 3 次僅 ping 通切回 `WAITING_LOGIN` 與連續 3 次全失敗回到 `OFF`。
- `wol/MacAddress.kt`：Pure Kotlin MAC 位址解析、格式驗證（接受 `:` 或 `-` 分隔與 1–2 位十六進位）與正規化（轉大寫、統一 `:`、補齊前導 0）。
- `wol/MagicPacket.kt`：Pure Kotlin 102-byte Magic Packet payload 建構，以及取得／釋放 `WifiManager.MulticastLock` 並透過 UDP 廣播至 port 9 與 7（各 3 次、間隔 100ms）的傳送實作。
- `wol/PairingQrParser.kt`：Pure Kotlin QR Code 配對內容解析器，支援 JSON（`apiKey`、`mac`、`hostname`，相容舊 `token` 欄位）與純文字 API Key。
- `network/AgentModels.kt`：`AgentHealthPayload`、`AgentMetricsPayload`（含 CPU／記憶體／GPU／磁碟／網路／開機時間，所有欄位皆可為 `null`，解析忽略未知欄位）、`AgentMetricsParser`、`HealthCheckResult`、`PingResult`、`PingOutputParser`、`MetricsFetchResult` 與 `ShutdownResult`。
- `network/NetworkMath.kt`：Pure Kotlin IPv4 驗證、Android little-endian DHCP 整數轉換、CIDR 遮罩與廣播位址計算，以及子網掃描目標位址列舉。
- `network/ArpParser.kt`：Pure Kotlin `/proc/net/arp` 解析器，過濾未完成或無效項目並依正規化 MAC 找出對應 IP（僅供 IP 解析，不作開機判斷）。
- `network/HostDiscovery.kt`：Android 網路層（`HostNetworkClient` / `AndroidHostNetworkClient`），負責偵測 Wi-Fi 子網與廣播位址、ARP 解析（先讀 `/proc/net/arp`，找不到才做子網 UDP 掃描再讀一次，且子網掃描最多每 60 秒一次）、`GET /health`（逾時 2 秒）、`/system/bin/ping -c 1 -W 1` ICMPv4 探測（解析 RTT ms）、`GET /metrics`（帶 `X-API-Key`，逾時 2 秒）與 `POST /power/shutdown`（帶 `X-API-Key`，逾時 3 秒）。
- `data/Settings.kt`：DataStore 偏好設定儲存層（`Host` 資料模型與 `SettingsRepository`），以 `List<Host>` JSON 陣列持久化主機名稱、MAC、固定 IP、廣播覆寫、API Key（自動相容遷移舊 `token` 欄位）、開機逾時與快取 IP。

### JVM 單元測試（`android/app/src/test/java/com/wol/app/`）
- `wol/MacAddressTest.kt`：MAC 位址解析、格式驗證、補齊前導 0 與正規化測試。
- `wol/MagicPacketTest.kt`：Magic Packet 102-byte payload 結構與異常輸入測試。
- `wol/PairingQrParserTest.kt`：QR Code JSON、相容舊 `token` 與純文字 API Key 解析測試。
- `network/AgentMetricsPayloadTest.kt`：`/metrics` 完整欄位、部分 `null` 與忽略未知欄位解析測試。
- `network/PingOutputParserTest.kt`：Android `/system/bin/ping` RTT 時間解析與無回應測試。
- `network/NetworkMathTest.kt`：IPv4 驗證、DHCP little-endian 廣播位址計算、遮罩驗證與子網掃描範圍測試。
- `network/ArpParserTest.kt`：`/proc/net/arp` 解析、單字元 hex MAC 正規化、不完整項目過濾與介面優先序測試。
- `state/HostStateMachineTest.kt`：五狀態機 reducer 全轉換路徑（含 `WAITING_LOGIN` 與 `PingSucceeded`）、開機／關機逾時、API Key／連線錯誤維持 `ONLINE`、手動開機偵測與連續 3 次失敗退回 `OFF` 測試。

---

## Go 主機端系統匣 Agent（`agent/`）

### 模組與入口
- `agent/go.mod`、`agent/go.sum`：Go module 與依賴鎖定（`fyne.io/systray`、`gopsutil/v4`、`go-qrcode`、`lumberjack.v2`、`golang.org/x/sys`、`github.com/yusufpapurcu/wmi`、`github.com/go-ole/go-ole`）。
- `agent/assets/icons/`：細線電源符號 SVG 原始檔（`app.svg` 無 LED；`tray_dark_ok/err.svg` 與 `tray_light_ok/err.svg` 附右下角綠 `#2E9E4F`／紅 `#C62828` LED），由 `agent/scripts/generate-icons.mjs` 轉換為多尺寸 `.ico`（16／20／24／32／48 px）、非 Windows `.png` 與執行檔圖示。
- `agent/cmd/wolagent/main.go`：單一行程入口，處理維護子指令（`--init-config`、`--cleanup-legacy`、`--firewall add|remove`、`--quit`、`--fix <id|all>`、`--version`）與首次啟動自動開配對頁參數（`--open-pair`，開啟 `?first=1`）；正常啟動時設定 lumberjack 7 天輪替日誌（記錄版本號）、載入／遷移設定、以 port `47800` 實作單一執行個體鎖（重複啟動時檢測 `/health` 決定開啟配對頁或顯示占用警告），協調啟動 API server（掛載 `PhoneTracker`）、本機配對 server（提供 API 狀態、手機連線資訊、WOL 檢查與一鍵提權修正、本機 `/quit`）、按需監控取樣器、開機單次 WOL 診斷（更新系統匣提示文字）與系統匣，並於退出時優雅關閉 HTTP server。
- `agent/cmd/wolagent/winres/` 與 `.syso`：透過 `go-winres` 由 `app.svg` 轉換結果嵌入 Windows 執行檔電源圖示、版本號、manifest 與版本資訊。

### 內部套件（`agent/internal/`）
- `internal/version/`：`version.go`、`version_test.go`，集中管理建置注入版本號（預設 `0.0.0-dev`）與 Windows 4 段數字版本換算。
- `internal/admin/`：`admin.go`、`admin_windows.go`、`admin_other.go`、`admin_test.go`，實作 `--init-config`（保留既有設定或從舊版 `appsettings.json` 遷移後刪除舊檔）、`--cleanup-legacy`（停刪舊 `.NET` 服務與舊行程／登錄檔／舊檔案）、`--firewall add|remove`（以 `netsh` 建立／移除僅限私人網路的固定名稱 TCP 47800 與 ICMPv4 type 8 規則，先刪後加防重複）與 `--quit`（呼叫本機 `/quit` 並於 10 秒逾時後強制結束）；需管理員權限的子指令於權限不足時直接回報錯誤不觸發 UAC。
- `internal/diagnostics/`：`types.go`、`rules.go`、`diagnostics_windows.go`、`fix_windows.go`、`diagnostics_other.go`、`diagnostics_test.go`，以平台介面隔離實作 12 項 Windows WOL 與手機連線設定唯讀檢查（快速啟動、連線方式、配對 MAC、允許此裝置喚醒電腦、只允許 Magic 封包喚醒、Wake on Magic Packet、關機後 WOL、節能乙太網路、網路設定檔、防火牆規則、電源、BIOS 提醒；全程以一般使用者權限直接存取登錄檔、WMI、COM `HNetCfg.FwPolicy2` 與 Win32 `GetSystemPowerStatus`，不呼叫 PowerShell／cmd 子行程），並以集中關鍵字表提供 8 項可修正項目之 `--fix <id|all>` 實作與 `ShellExecuteExW("runas")` UAC 提權呼叫（取消 UAC 回傳 `ErrCancelled`）；非 Windows 平台回傳「不支援」但可正常編譯。
- `internal/api/server.go`、`server_test.go`、`testdata/*.golden.json`：純被動 HTTP API（監聽 `0.0.0.0:47800`），提供 `GET /health`、`GET /metrics`、`POST /power/shutdown`、`POST /power/cancel`，以常數時間驗證 `X-API-Key`（相容舊 `X-Token`），內建記憶體內 `PhoneTracker` 記錄最後一次非 loopback 的 `/health` 或已驗證 `/metrics` 請求時間與來源 IP（不影響對外 API 行為），並附 golden file 與追蹤測試。
- `internal/metrics/`：
  - `models.go`：`/metrics` JSON 資料模型（顯式保留 `null` 欄位）。
  - `calculators.go`、`metrics_test.go`：Pure Go CPU 差值、網路速率、GPU `engtype_3D` 加總／上限 100 與 `null` JSON 測試。
  - `collector.go`、`disks_windows.go`、`disks_other.go`：共用 `gopsutil/v4` 取樣（Windows 固定磁碟以 `GetDriveTypeW` 過濾、網路速率只算主要網卡），單來源錯誤隔離與 5 分鐘日誌節流。
  - `gpu_windows.go`、`gpu_other.go`：Windows DXGI 64-bit（Registry 備援）顯卡名稱與 VRAM 總量、PDH `PdhAddEnglishCounterW` 讀取 `GPU Engine`（`engtype_3D`）與 `GPU Adapter Memory`（`Dedicated Usage`）、以及 `NewLazySystemDLL("nvml.dll")` 動態讀取 NVIDIA GPU 溫度；非 Windows 回傳 `nil`。
  - `sampler.go`：每秒背景按需取樣器，30 秒無 `/metrics` 請求自動暫停，喚醒時等待首筆有效取樣（最多 1.5 秒）。
- `internal/power/`：`power.go`、`power_windows.go`（`CREATE_NO_WINDOW` 執行 `shutdown /s /t 10` 與 `shutdown /a`）、`power_darwin.go`、`power_linux.go`（回傳 `ErrNotSupported`，API 回 `501`）。
- `internal/netinfo/`：`netinfo.go`、`netinfo_test.go`，以 `net.Dial("udp", "8.8.8.8:53")` 找出對外介面並對應 `net.Interfaces()` 取得大寫 `:` 分隔 MAC，支援設定檔手動覆寫。
- `internal/config/`：`config.go`、`paths_windows.go`（`C:\ProgramData\WolAgent\config.json` 與舊版 `C:\Program Files\WolAgent\appsettings.json` 遷移，並提供唯讀 `LoadReadOnly`）、`paths_darwin.go`、`paths_linux.go`、`config_test.go`。
- `internal/pairing/`：`server.go`、`server_test.go` 與 `go:embed` 內嵌之離線 DeskPulse 暖紙白前端（`assets/pair.html`、`pair.css`、`pair.js`）；僅監聽 `127.0.0.1:47802`（不開防火牆），提供 `/pair`（全寬頁首含狀態與右側版本號；1280×800 兩欄垂直細線分隔，`< 900px` 轉單欄堆疊；左欄約 40% 為 220px 角標 QR Code／API 錯誤替代畫面與主機資訊表；右欄約 60% 上方為精簡「手機連線」列、下方為「WOL 檢查」大字摘要列含 5 秒內嵌修正回饋與「重新檢查／全部修正」、四組固定分類 `Windows 電源`／`網路卡`／`網路`／`硬體` 及未定義 ID 歸入 `其他`，全 ok 組自動收合、異常組預設展開並可手動切換，網卡資訊顯示於網路卡組展開首行，支援網卡中斷確認提示與 `#diagnostics` 捲動聚焦）、`/qr.png`（編碼 `{"apiKey","mac","hostname"}`）、`/status`（每 2 秒輪詢）、`GET /diagnostics`、`POST /diagnostics/fix`（強制檢查 loopback `RemoteAddr`、`Host` 與同源 `Origin` 防跨站請求）與僅限 loopback 的 `POST /quit`。
- `internal/autostart/`：`autostart.go`、`autostart_windows.go`（搭配 `HKLM Run` 與 `HKCU StartupApproved\Run` 控制目前使用者開機啟動狀態）、`autostart_darwin.go`、`autostart_linux.go`（stub）。
- `internal/tray/`：`tray.go`、`tray_test.go`、`theme_windows.go`（每 10 秒輪詢 `HKCU\...\Personalize\SystemUsesLightTheme` 自動切換深／淺工作列圖示）、`theme_other.go`、`icons_windows.go`、`icons_other.go`、`assets/icon_{dark,light}_{ok,err}.ico|png`、`dialog_windows.go`（`MessageBoxW` 退出確認與警告）、`dialog_other.go`、`open_windows.go`、`open_darwin.go`、`open_linux.go`；右鍵選單提供「顯示配對 QR Code」、「WOL 檢查」（導向 `/pair#diagnostics`）、「開啟日誌資料夾」、「開機時自動啟動」與「結束」，並依啟動時單次診斷結果於 Tooltip 附加需檢查項目數。

### Windows 安裝檔建置（`agent/installer/`）
- `wolagent.iss`：Inno Setup 6 全機安裝腳本（固定 `AppId`、安裝至 `C:\Program Files\WolAgent\`），呼叫 `wolagent.exe` 子指令執行 `--quit`、`--cleanup-legacy`、`--init-config`、`--firewall add|remove`，寫入 `HKLM Run` 與開始功能表捷徑、完成頁以目前使用者身分啟動（首次安裝帶 `--open-pair` 自動開配對頁），解除安裝時分別詢問是否保留設定與日誌。
- `languages/ChineseTraditional.isl`：Inno Setup 官方社群維護之繁體中文語系檔（來源 `jrsoftware/issrc`）。
- `wolagent-setup.ico`：由 `agent/scripts/generate-icons.mjs` 自 `app.svg` 產生的安裝檔圖示。
- `build-installer.ps1`：讀取 git tag 版本號（預設 `0.0.0-dev`），依序產生圖示、嵌入版本與圖示、執行 `go test` 與建置 `wolagent.exe`，再呼叫 `ISCC.exe` 輸出 `dist/WolAgent-Setup-<版本>.exe`。
- `agent/README.md`：Go 與 Inno Setup 6 建置安裝檔、發佈新版本（打 tag → 建置）、安裝／升級／解除安裝、子指令與跨平台移植指南。
