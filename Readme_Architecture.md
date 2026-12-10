# 專案架構文件（Readme_Architecture）

本專案為 **Rouse** 桌上型 Wake-on-LAN 開關機與即時效能監控系統，包含 Android 手機端 App（`Rouse`）與 Go 單一行程系統匣主機端程式（`Rouse Host`）。

---

## 目錄總覽

- `README.md`：專案首頁說明（定位、技術棧徽章、功能特色、預建置與原始碼安裝步驟、配對與 CLI／API 使用範例、環境變數與設定檔說明、貢獻指南、授權與致謝）。
- `CHANGELOG.md`：版本變更紀錄。
- `LICENSE`：MIT 授權條款。
- `docs/architecture.md`：系統整體架構設計文件。
- `android/`：Android 手機 App 專案（Rouse，Kotlin + WebView 本地離線暖紙白介面，minSdk 24，`applicationId = "com.wol.rouse"`）。
- `android/README.md`：Android App 編譯、`adb install -r` 安裝與配對指南。
- `agent/`：Go 主機端單一行程常駐程式（Rouse Host，提供區網被動 HTTPS／HTTP API、按需效能監控與本機／終端 QR Code 配對；完整實作 Windows 系統匣版與 Linux x64 桌面／Headless `systemd` 雙模式，並預留 macOS 跨平台結構）。
- `agent/README.md`：Go 環境、建置、跨平台驗證、Windows 安裝／從舊版升級／解除安裝、日誌與移植指南。

---

## Android App（`android/`，Rouse）

### 建置與設定檔
- `android/settings.gradle.kts`：Gradle 專案模組（`rootProject.name = "Rouse"`）與 repository 設定。
- `android/build.gradle.kts`：Root Gradle plugin 宣告（AGP 與 kotlinx.serialization）。
- `android/gradle.properties`：Gradle JVM、AndroidX 與 R 類別編譯設定。
- `android/gradle/libs.versions.toml`：Version Catalog，鎖定 AGP、Kotlin、Activity/Lifecycle、Coroutines、DataStore、kotlinx.serialization、`zxing-android-embedded`（離線 QR 掃描）與 JUnit 版本（皆支援 `minSdk 24`）。
- `android/app/build.gradle.kts`：`:app` 模組建置腳本（`namespace = "com.wol.rouse"`、`applicationId = "com.wol.rouse"`、`archivesName = "rouse-${versionName}"`、`minSdk 24`、`compileSdk 37`、`targetSdk 37`、`versionName = "0.0.0-prealpha2"`、`versionCode = 2`）。
- `android/app/src/main/AndroidManifest.xml`：宣告網路（`INTERNET`、`ACCESS_NETWORK_STATE`）、Wi-Fi、Multicast、震動與相機權限、`usesCleartextTraffic="true"`、`MainActivity` 鎖定直向（`android:screenOrientation="portrait"`），以及標準 `LAUNCHER` 入口。
- `android/app/src/main/res/`：App 名稱（`Rouse`）、淺紙白無標題列主題（`#EFEDE7`）、與主機端 `app.svg` 一致之暖紙白橘色電源符號 Android 7.x 相容 PNG 圖示（`mdpi`～`xxxhdpi`）與 API 26+ Adaptive Icon。

### 前端介面（`android/app/src/main/assets/ui/`）
- `index.html`：Rouse 暖紙白（`#EFEDE7`）離線直向介面（依 390×884 設計稿比例換算至 360×640，移除橫向版面），包含四個畫面與三個底部面板：
  - **主機列表**：固定頁首（標題「主機」＋右上「重新整理」與「＋」）、未連線 Wi-Fi 時顯示暖石提示卡片（`#list-wifi-warning`「尚未連線至 Wi-Fi，無法偵測主機」）、2 欄正方形面板格狀排列（依狀態顯示右上動作鍵與左下 CPU 圓環／12 段開機進度環／「—」；僅 `ONLINE` 狀態可點擊進入主機詳情，關機狀態僅可透過右上角電源鍵開機）、橫跨兩欄且位於出錯列下方的錯誤卡片（一般錯誤 5 秒自動消失；401 金鑰失效或憑證指紋不符持續顯示「API Key 已失效，請重新掃描」／「主機憑證已變更，請重新掃描」並提供「重新掃描」鍵），以及無主機時的空狀態頁。
  - **主機詳情**：固定頁首（一律顯示返回箭頭，2 台以上於主機名稱旁顯示下拉箭頭供切換主機、僅 1 台時隱藏且不可點擊，右側齒輪進設定）、非在線狀態顯示中央大圓形電源鍵（`BOOTING` 外圈 16 段 SVG 進度環、`WAITING_LOGIN` 灰顯並附提示文字）、`ONLINE`／`SHUTTING_DOWN` 顯示圓角 CPU／GPU 20 格分段面板與細線分隔數據面板（記憶體、顯示記憶體、磁碟、下載／上傳、開機時間，不顯示溫度），固定頁尾為 2 秒橫向填滿「長按關機」膠囊按鈕（`SHUTTING_DOWN`、金鑰失效或憑證不符時停用）與 LED 狀態列（`SHUTTING_DOWN` 紅燈閃爍且面板降透明度）。
  - **主機設定**：固定頁首（返回＋主機名稱＋儲存圖示）、第一張圓角表單面板（主機名稱、MAC、API Key 圓點遮蔽＋末 4 碼膠囊與眼睛／複製按鈕）、緊接 API Key 欄位下方的「重新掃描 QR Code」膠囊按鈕與舊版 HTTP 主機提示卡片（`#settings-https-hint`「建議重新掃描以啟用加密連線」）、第二張圓角表單面板（固定 IP／廣播位址／開機逾時）、預設收合之「進階選項」（即時更新解析 IP／最後 ping／最後 `/health`），以及底部「刪除此主機」。
  - **新增主機**：固定頁首（返回＋「新增主機」）、頂部「掃描 QR Code」膠囊按鈕、手動輸入表單（即時驗證與行內橘色錯誤文字，API Key 填寫後轉遮蔽膠囊），固定頁尾為「新增」按鈕。
  - **底部面板與提示**：以 div 遮罩實作「切換主機」、「關機確認」、「刪除確認」底部面板與一次性 Toast 提示。
- `style.css`：集中於 `:root` 的 CSS 變數（色碼、圓角、間距、元件尺寸、字級皆依 `390×884` 設計稿像素量測定義）與純 Flexbox 直向樣式（零外部依賴、無橫向媒體查詢、不使用 flex `gap`、CSS Grid、`aspect-ratio`、`inset`、`:is()`/`:where()`、`backdrop-filter`），於 `<= 389px`（含 A3 `360×640`）以 `html { zoom: 0.923077; }` 整體等比例縮放；2 欄格狀以 Flexbox＋margin 實作、正方形面板以 `padding-bottom: 100%` 實作，相容 Android 7.0 內建 WebView（Chrome 51 基準）。
- `app.js`：純 ES5 前端邏輯，管理四畫面路由渲染（主機列表與切換主機面板僅允許 `ONLINE` 主機進入詳情，首頁重整按鈕觸發旋轉回饋並呼叫 `onRefreshAll`）、每主機錯誤卡片 5 秒自動關閉（`apiKeyInvalid` 與 `certMismatch` 持續顯示並提供「重新掃描」）、`window.onHostMetrics(...)` 增量 DOM 更新（列表 CPU 圓環與詳細畫面 CPU／GPU／規格表皆不重建 DOM）、2 秒長按關機（提前放開即時取消）、QR v1／v2（含 `certSha256`）掃描自動填入與重複 MAC 更新／跨主機重掃防呆、舊版 HTTP 主機加密連線建議提示、設定頁與新增主機表單驗證，以及多主機 `AndroidBridge` 雙向通訊。

### 應用程式碼（`android/app/src/main/java/com/wol/rouse/`）
- `MainActivity.kt`：應用程式入口，負責直向沉浸式全螢幕、`FLAG_KEEP_SCREEN_ON`、`onStart` / `onStop` 前景生命週期與 Wi-Fi `ConnectivityManager.NetworkCallback` 即時連線監聽、載入本地 WebView、多主機 `AndroidBridge`（`@JavascriptInterface`，支援畫面切換、全部主機手動立即重整 `onRefreshAll`、帶 `hostId` 之開關機／錯誤清除／設定儲存／刪除、新增主機、`mode`/`hostId` QR 掃描與 `certSha256` 傳遞、剪貼簿複製與震動）、以 `window.renderAppState(...)` 推送多主機狀態（含 `wifiConnected`、`certMismatch`、`hasCertPin`）與診斷、以 `window.onHostMetrics(...)` 推送各主機監控快照、ZXing 直向鎖定 QR Code 掃描與系統返回鍵處理。
- `HostViewModel.kt`：單一 ViewModel + `StateFlow`，管理多主機狀態映射（`Map<hostId, HostMachineState>`）、Wi-Fi 連線狀態（`wifiConnected`，由斷線恢復時自動立刻重探全部主機）與四畫面導覽（不論主機數量，首次開啟、新增完成與刪除主機後一律回到主機列表；`selectHost` 依 `HostStateMachine.canOpenDetail` 僅允許 `ONLINE` 主機進入詳情，`refreshAllHosts` 繞過 60 秒 ARP 冷卻立即觸發所有主機健康檢查與指標重整）；冷啟動或初次載入主機清單時由 `shouldStartHealthPollImmediately` 立即執行首次 `/health` 探測（不空等 5 秒），並於背景 IO 執行緒更新區網廣播位址；每台主機獨立執行 IP 解析、每 5 秒 `GET /health` 與 ICMPv4 ping 輪詢、開關機逾時與 WOL／關機操作；`/metrics` 依畫面與前景切換：詳細畫面對目前顯示且 `ONLINE` 且 `!authBlocked` 之主機每 2 秒輪詢、主機列表對所有 `ONLINE` 且 `!authBlocked` 之主機每 5 秒輪詢（供 CPU 圓環）、設定／新增頁與背景狀態全面停止；任一需驗證 API 收到 401 派發 `AuthFailed`，任一 HTTPS 請求發生憑證指紋不符派發 `CertMismatch`（兩者皆立即停止 `/metrics` 與關機請求、不退回 HTTP）；新增主機或重掃 QR Code 時若 MAC 與既有主機相同則更新其 Key、名稱與 `certSha256` 並派發 `AuthRecovered`／`CertRecovered` 自動恢復連線。
- `state/HostStateMachine.kt`：Pure Kotlin 五狀態機 reducer（`OFF` / `BOOTING` / `WAITING_LOGIN` / `ONLINE` / `SHUTTING_DOWN`）與多主機隔離包裝 `MultiHostStateReducer`（`Map<hostId, HostMachineState>`），含 `canOpenDetail`（僅 `ONLINE` 回傳 `true`）、`apiKeyInvalid`、`certMismatch`、`authBlocked` 欄位與 `AuthFailed`／`AuthRecovered`／`CertMismatch`／`CertRecovered`／`ClearError` 事件及主機清單同步，單一主機邏輯由 `/health`、ICMP ping 與開關機操作驅動，處理開關機逾時、登入等待與連續 3 次失敗退回 `OFF`。
- `wol/MacAddress.kt`：Pure Kotlin MAC 位址解析、格式驗證（接受 `:` 或 `-` 分隔與 1–2 位十六進位）與正規化（轉大寫、統一 `:`、補齊前導 0）。
- `wol/MagicPacket.kt`：Pure Kotlin 102-byte Magic Packet payload 建構，以及取得／釋放 `WifiManager.MulticastLock` 並透過 UDP 廣播至 port 9 與 7（各 3 次、間隔 100ms）的傳送實作。
- `wol/PairingQrParser.kt`：Pure Kotlin QR Code 配對內容解析器，支援舊版 v1 JSON（`apiKey`、`mac`、`hostname`，相容舊 `token`）、v2 JSON（`v = 2` 與必填 64 碼 hex `cert_sha256`，缺漏或無效則拒絕）與純文字 API Key。
- `network/PinnedTls.kt`：Pure Kotlin 每主機 HTTPS 憑證指紋釘選與端點解析模組，包含 `CertFingerprint`（SHA-256 正規化、常數時間比對、`CertPinMismatchException` 異常鏈偵測）、`PinnedCertTrustManager`（僅比對 leaf 憑證 DER SHA-256，不信任系統 CA）、`Tls12SocketFactory`（Android 7 / API 24 啟用 TLS 1.2+）、`PinnedTlsConfig`（每指紋獨立設定、絕不覆寫全域預設、允許任意主機名稱以容忍區網 IP 變動）與 `HostEndpointResolver`（有 `certSha256` 一律回傳 `https://<ip>:47801`，絕不退回 HTTP）。
- `network/AgentModels.kt`：`AgentHealthPayload`、`AgentMetricsPayload`（含 CPU／記憶體／GPU／磁碟／網路／開機時間，所有欄位皆可為 `null`，解析忽略未知欄位）、`AgentMetricsParser`、`HealthCheckResult`（含 `CertMismatch`）、`PingResult`、`PingOutputParser`、`MetricsFetchResult`（含 `CertMismatch`）與 `ShutdownResult`（含 `CertMismatch`）。
- `network/NetworkMath.kt`：Pure Kotlin IPv4 驗證、Android little-endian DHCP 整數轉換、CIDR 遮罩與廣播位址計算，以及子網掃描目標位址列舉。
- `network/ArpParser.kt`：Pure Kotlin `/proc/net/arp` 解析器，過濾未完成或無效項目並依正規化 MAC 找出對應 IP（僅供 IP 解析，不作開機判斷）。
- `network/HostDiscovery.kt`：Android 網路層（`HostNetworkClient` / `AndroidHostNetworkClient`），負責即時偵測 Wi-Fi 連線狀態（`isWifiConnected`）、偵測 Wi-Fi 子網與廣播位址（過濾行動網路介面）、以 `Mutex` 序列化多主機 ARP 解析（先讀 `/proc/net/arp`，找不到才做子網 UDP 掃描並讓同時間查詢的他機等待掃描完成再重讀；支援手動重整 `forceSubnetScan` 繞過 60 秒節流）、`/system/bin/ping -c 1 -W 1` ICMPv4 探測（解析 RTT ms），以及透過 `HostEndpointResolver` 與快取之每指紋 `PinnedTlsConfig`（排空回應串流以維持 Keep-Alive 重複使用連線，絕不退回 HTTP）執行 `GET /health`（逾時 2 秒）、`GET /metrics`（帶 `X-API-Key`，逾時 2 秒）與 `POST /power/shutdown`（帶 `X-API-Key`，逾時 3 秒）。
- `data/Settings.kt`：DataStore 偏好設定儲存層（`Host`、`SettingsMigration` 與 `SettingsRepository`），以 `List<Host>` JSON 陣列持久化各主機固定 UUID `id`、名稱、MAC、固定 IP、廣播覆寫、API Key（相容遷移舊 `token` 欄位）、HTTPS 憑證指紋 `certSha256`（更新時不會因舊版 QR 靜默清空既有釘選指紋）、開機逾時（預設 90 秒）與快取 IP；讀取舊資料時自動補齊／去重 UUID、移除空白舊版佔位資料並寫回，提供依 MAC 去重新增／更新、依 `hostId` 修改／刪除／快取 IP 更新。

### JVM 單元測試（`android/app/src/test/java/com/wol/rouse/`）
- `HostViewModelPolicyTest.kt`：冷啟動首次載入立即探測、執行中輪詢不因非強制更新被中斷、以及強制重整立即重新探測策略測試。
- `data/SettingsMigrationTest.kt`：舊版缺 `id`／非 UUID／`token` 欄位遷移、重複 UUID 去重、空白舊佔位主機清理、冪等讀取與 `upsertByMac` 更新 `certSha256`（且不靜默清除既有指紋）測試。
- `wol/MacAddressTest.kt`：MAC 位址解析、格式驗證、補齊前導 0 與正規化測試。
- `wol/MagicPacketTest.kt`：Magic Packet 102-byte payload 結構與異常輸入測試。
- `wol/PairingQrParserTest.kt`：QR Code v1／v2 JSON（含 `cert_sha256` 正規化與缺漏拒絕）、相容舊 `token` 與純文字 API Key 解析測試。
- `network/PinnedTlsTest.kt`：`CertFingerprint` 正規化與比對、`PinnedCertTrustManager` 放行相符憑證與拒絕不符憑證（含 `SSLHandshakeException` 包裝偵測）、`HostEndpointResolver` 絕不退回 HTTP 與 `PinnedTlsConfig` 隔離測試。
- `network/AgentMetricsPayloadTest.kt`：`/metrics` 完整欄位、部分 `null` 與忽略未知欄位解析測試。
- `network/PingOutputParserTest.kt`：Android `/system/bin/ping` RTT 時間解析與無回應測試。
- `network/NetworkMathTest.kt`：IPv4 驗證、DHCP little-endian 廣播位址計算、遮罩驗證與子網掃描範圍測試。
- `network/ArpParserTest.kt`：`/proc/net/arp` 解析、單字元 hex MAC 正規化、不完整項目過濾與介面優先序測試。
- `state/HostStateMachineTest.kt`：五狀態機 reducer 全轉換路徑（含 `WAITING_LOGIN` 與 `PingSucceeded`）、`canOpenDetail` 僅放行 `ONLINE` 檢查、開機／關機逾時、API Key 失效與 `CertMismatch` 狀態阻擋及恢復、手動開機偵測、連續 3 次失敗退回 `OFF`，以及多主機狀態隔離與單機開機失敗不影響他機測試。

---

## Go 主機端系統匣程式（`agent/`，Rouse Host）

### 模組與入口
- `agent/go.mod`、`agent/go.sum`：Go module（`rouse-host`）與依賴鎖定（`fyne.io/systray`、`gopsutil/v4`、`go-qrcode`、`lumberjack.v2`、`golang.org/x/sys`、`github.com/yusufpapurcu/wmi`、`github.com/go-ole/go-ole`）。
- `agent/assets/icons/`：細線電源符號 SVG 原始檔（`app.svg` 無 LED；`tray_dark_ok/err.svg` 與 `tray_light_ok/err.svg` 附右下角綠 `#2E9E4F`／紅 `#C62828` LED），由 `agent/scripts/generate-icons.mjs` 轉換為多尺寸 `.ico`（16／20／24／32／48 px）、非 Windows `.png` 與執行檔圖示。
- `agent/cmd/rouse-host/main.go`：單一行程入口，處理全域 `--config <path>` 與維護子指令（`--init-config`、`--cleanup-legacy`、`--firewall add|remove`、`--quit`、`--regen-key`、`--regen-cert`、`--key-reader-sid`、`--fix <id|all>`、`--pair-qr` 終端機列印 v2 QR Code、`--check`／`--diagnostics`／`--wol-check` 終端機印出設定摘要與完整 WOL 檢查、`--version`），以及啟動參數（`--open-pair` 開啟 `?first=1`、`--headless` 強制無頭服務模式；Linux 無桌面／D-Bus 時自動啟用 headless 並將日誌同步輸出至 stderr 供 `journald` 收集）；正常啟動時設定 lumberjack 7 天輪替日誌、載入／遷移設定、載入或首次自動產生 10 年期 ECDSA P-256 自簽憑證至執行緒安全 `CertStore`、以 `KeyStore` 持有目前 API Key、以本機 `/status` 與 API 綁定實作單一執行個體鎖，協調同時啟動 HTTPS `0.0.0.0:47801`（TLS 1.2+，透過 `GetCertificate` 支援換憑證免重啟）與受 `allow_http` 控制之 HTTP `0.0.0.0:47800`（共用同一組 API handler）、本機配對 server、按需監控取樣器、開機單次 WOL 診斷，並依模式進入系統匣或 `SIGINT`/`SIGTERM` headless 主迴圈，退出時優雅關閉全部 HTTP／HTTPS server。
- `agent/cmd/rouse-host/winres/` 與 `.syso`：透過 `go-winres` 由 `app.svg` 轉換結果嵌入 Windows 執行檔電源圖示、版本號、manifest 與版本資訊（`rouse-host.exe`、`Rouse Host`）。

### 內部套件（`agent/internal/`）
- `internal/version/`：`version.go`、`version_test.go`，集中管理建置注入版本號（預設 `0.0.0-dev`）與 Windows 4 段數字版本換算。
- `internal/tlscert/`：`cert.go`（含 `LoadCertFingerprint` 僅讀公開憑證）、`acl_windows.go`、`acl_other.go`（非 Windows 以 `chmod 0600` 保護私鑰）、`replace_windows.go`、`replace_other.go`、`cert_test.go`，負責首次啟動自動產生與載入 10 年期 ECDSA P-256 自簽憑證／私鑰（PEM 格式、暫存檔原子取代）、計算 64 碼小寫 hex DER SHA-256 指紋、Windows 以 `SetNamedSecurityInfo`＋`PROTECTED_DACL_SECURITY_INFORMATION` 限縮 `server.key` ACL，以及提供執行緒安全 `CertStore` 與 `GetCertificate` 供 HTTPS server 不重啟熱切換憑證。
- `internal/admin/`：`admin.go`、`admin_windows.go`、`admin_linux.go`（實作 Linux `--init-config`、`--quit`、`ufw`/`firewalld` 防火牆管理與 `pkexec` 提權換 Key／憑證）、`admin_other.go`、`admin_test.go`。
- `internal/diagnostics/`：`types.go`、`rules.go`、`format.go`（終端檢查報告格式化）、`diagnostics_windows.go`、`fix_windows.go`、`diagnostics_linux.go`、`fix_linux.go`、`linux_parse.go`、`linux_diagnostics_test.go`、`diagnostics_other.go`、`diagnostics_test.go`，Windows 實作 13 項唯讀檢查與 9 項 UAC 提權修正；Linux 實作 8 項唯讀檢查（有線網卡、MAC 一致、ethtool WOL、ufw/firewalld 47800 與 47801 防火牆、Polkit 遠端關機權限、電源狀態、BIOS 提醒）與持久化修正（`ethtool -s wol g` 搭配 NetworkManager／`systemd-networkd` `.link`／`rouse-wol.service`，支援 `pkexec` 提權）。
- `internal/api/server.go`、`servers.go`、`server_test.go`、`testdata/*.golden.json`：純被動 HTTPS（`0.0.0.0:47801`，`MinVersion: tls.VersionTLS12` 搭配 `CertStore.GetCertificate`）與向後相容 HTTP（`0.0.0.0:47800`，受 `allow_http` 控制）共用同一組 `http.Handler`，提供 `GET /health`、`GET /metrics`、`POST /power/shutdown`、`POST /power/cancel`，透過 `APIKeyProvider` 即時讀取記憶體中目前 Key 並以常數時間驗證 `X-API-Key`（相容舊 `X-Token`），換 Key 或換憑證後均不需重啟立即生效；內建記憶體內 `PhoneTracker` 記錄最後一次非 loopback 的 `/health` 或已驗證 `/metrics` 請求時間與來源 IP，並附 golden file、HTTPS/HTTP 一致性、`allow_http=false`、追蹤與並發測試。
- `internal/metrics/`：
  - `models.go`：`/metrics` JSON 資料模型（顯式保留 `null` 欄位）。
  - `calculators.go`、`metrics_test.go`、`linux_metrics_test.go`：Pure Go CPU 差值、網路速率、GPU `engtype_3D` 加總／上限 100、`null` JSON、Linux 實體磁碟過濾與 NVIDIA／AMD 解析測試。
  - `collector.go`、`disks_windows.go`、`disks_linux.go`、`disks_linux_filter.go`、`disks_other.go`：共用 `gopsutil/v4` 取樣（Windows 以 `GetDriveTypeW` 過濾固定磁碟；Linux 過濾 `squashfs`/`tmpfs`/`overlay`/`/snap` 並依區塊裝置去重 btrfs subvolume；網路速率只算主要網卡），單來源錯誤隔離與 5 分鐘日誌節流。
  - `gpu_windows.go`、`gpu_linux.go`、`gpu_linux_parse.go`、`gpu_other.go`：Windows 使用 DXGI／PDH／NVML；Linux 依序支援 NVIDIA（零 CGO `nvidia-smi`）與 AMD（純 sysfs `/sys/class/drm`），其餘回傳 `nil`。
  - `sampler.go`：每秒背景按需取樣器，30 秒無 `/metrics` 請求自動暫停，喚醒時等待首筆有效取樣（最多 1.5 秒）。
- `internal/power/`：`power.go`、`power_scheduler.go`、`power_scheduler_test.go`、`power_windows.go`（`CREATE_NO_WINDOW` 執行 `shutdown /s /t 10` 與 `shutdown /a`）、`power_linux.go`（10 秒可取消排程搭配 `systemctl poweroff --no-wall`／Polkit 規則與 `shutdown` 備援）、`power_darwin.go`。
- `internal/netinfo/`：`netinfo.go`、`netinfo_test.go`，以 `net.Dial("udp", "8.8.8.8:53")` 找出對外介面並對應 `net.Interfaces()` 取得大寫 `:` 分隔 MAC，支援設定檔手動覆寫。
- `internal/config/`：`config.go`（支援 `SetConfigPathOverride`／`EffectiveConfigPath`）、`keystore.go`、`replace_windows.go`、`replace_other.go`、`paths_windows.go`（`C:\ProgramData\Rouse\config.json`、`%LOCALAPPDATA%\Rouse\logs\`、舊版設定遷移）、`paths_linux.go`（自動區分系統服務 `/etc/rouse-host/config.json`＋`/var/log/rouse-host` 與使用者 `~/.config/rouse-host/config.json`＋`~/.local/share/rouse-host/logs`，支援 `ROUSE_CONFIG_PATH`／`ROUSE_LOG_DIR`）、`paths_darwin.go`、`config_test.go`。
- `internal/pairing/`：`server.go`、`server_test.go` 與 `go:embed` 內嵌之離線暖紙白前端（`assets/pair.html`、`pair.css`、`pair.js`）；僅監聽 `127.0.0.1:47802`（不開防火牆），提供 `/pair`（標題與頁首顯示 `Rouse Host`；全寬頁首含狀態與右側版本號；1280×800 兩欄垂直細線分隔，`< 900px` 轉單欄堆疊；左欄約 40% 為 220px 角標 QR Code／API 錯誤替代畫面與主機資訊表，API Key 旁提供「重新產生」按鈕與內嵌確認提示、HTTPS 憑證列僅提供「重新產生憑證」按鈕與內嵌確認提示（不顯示憑證指紋與懸停提示），換 Key 或換憑證後即時更新 QR Code，並支援 `?regen=1` 自動展開確認；右欄約 60% 上方為精簡「手機連線」列、下方為「WOL 檢查」大字摘要列含 5 秒內嵌修正回饋與「重新檢查／全部修正」、四組固定分類 `Windows 電源`／`網路卡`／`網路`（含 `firewall_https`）／`硬體` 及未定義 ID 歸入 `其他`，全 ok 組自動收合、異常組預設展開並可手動切換，網卡資訊顯示於網路卡組展開首行，支援網卡中斷確認提示與 `#diagnostics` 捲動聚焦）、`/qr.png`（編碼 v2 JSON `{"v":2,"apiKey","mac","hostname","cert_sha256"}`）、`/status`（每 2 秒輪詢）、`GET /diagnostics`、`POST /diagnostics/fix`、`POST /api-key/regenerate`、`POST /cert/regenerate`（強制檢查 loopback `RemoteAddr`、`Host` 與同源 `Origin` 防跨站請求）、`POST /reload-key`、`POST /reload-cert`（供 `--regen-key`／`--regen-cert` 通知即時熱重載）與僅限 loopback 的 `POST /quit`。
- `internal/autostart/`：`autostart.go`、`autostart_windows.go`（搭配 `HKLM Run\RouseHost` 與 `HKCU StartupApproved\Run\RouseHost` 控制目前使用者開機啟動狀態）、`autostart_linux.go`（管理 `~/.config/autostart/rouse-host.desktop`）、`autostart_darwin.go`（stub）。
- `internal/tray/`：`tray.go`、`tray_test.go`、`headless_linux.go`（無 `DISPLAY`/`WAYLAND_DISPLAY` 或 `DBUS_SESSION_BUS_ADDRESS` 自動切 headless）、`headless_other.go`、`theme_windows.go`（每 10 秒輪詢 `HKCU\...\Personalize\SystemUsesLightTheme` 自動切換深／淺工作列圖示）、`theme_other.go`、`icons_windows.go`、`icons_other.go`、`assets/icon_{dark,light}_{ok,err}.ico|png`、`dialog_windows.go`（`MessageBoxW` 退出確認與警告，標題 `Rouse Host`）、`dialog_other.go`、`open_windows.go`、`open_darwin.go`、`open_linux.go`；右鍵選單提供「顯示配對 QR Code」、「重新產生 API Key」（開啟 `/pair?regen=1` 並帶出確認）、「WOL 檢查」（導向 `/pair#diagnostics`）、「開啟日誌資料夾」、「開機時自動啟動」與「結束」，並依啟動時單次診斷結果於 Tooltip 附加需檢查項目數。

### 安裝與套件建置（`agent/installer/`）
- `rouse-host.iss`：Inno Setup 6 全機安裝腳本（沿用既有 `AppId`、`UsePreviousAppDir=no`、安裝至 `C:\Program Files\Rouse\`），呼叫 `rouse-host.exe` 子指令執行 `--quit`、`--init-config`（不覆寫既有設定與憑證）、`--cleanup-legacy`、`--firewall add|remove`（含 TCP 47800／TCP 47801／ICMPv4 Echo），寫入 `HKLM Run\RouseHost` 與開始功能表捷徑、完成頁以目前使用者身分啟動（首次安裝帶 `--open-pair` 自動開配對頁），解除安裝時分別詢問是否保留 `C:\ProgramData\Rouse\` 設定（含 API Key 與 HTTPS 憑證）與 `%LOCALAPPDATA%\Rouse\logs` 日誌。
- `languages/ChineseTraditional.isl`：Inno Setup 官方社群維護之繁體中文語系檔（來源 `jrsoftware/issrc`）。
- `rouse-host-setup.ico`：由 `agent/scripts/generate-icons.mjs` 自 `app.svg` 產生的安裝檔圖示。
- `build-installer.ps1`：讀取 git tag 版本號（預設 `0.0.0-dev`），依序產生圖示、嵌入版本與圖示、執行 `go test` 與建置 `rouse-host.exe`，再呼叫 `ISCC.exe` 輸出 `dist/RouseHost-Setup-<版本>.exe`。
- `linux/`：`rouse-host.service`（低權限 `rouse` 帳號 hardened `systemd` unit）、`50-rouse-host.rules`（Polkit 最小權限規則，僅允許 `rouse` 關機）、`rouse-host.desktop`、`install.sh`（通用 x64 Linux 安裝腳本，支援 `--mode=service|desktop|both`）、`uninstall.sh`、`build-deb.py`（純標準函式庫跨平台建置 Debian `.deb` 與通用 `.tar.gz`，統一轉換 Unix LF 與 POSIX 權限）與 `build-linux.ps1`（執行 `go test`、`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build` 並輸出 `dist/rouse-host_<版本>_amd64.deb` 與 `dist/rouse-host-<版本>-linux-amd64.tar.gz`）。
- `agent/README.md`：Go、Windows 安裝檔與 Linux `.deb`／`.tar.gz` 建置、發佈新版本、安裝／升級／解除安裝、子指令與跨平台移植指南。
