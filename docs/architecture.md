# Rouse：系統架構規劃

> 用途：把一台閒置 Android 手機（Android 7.0 / 7.1）放在桌上，**當作主機的開關機按鈕**（WOL 開機 + Rouse Host HTTPS/HTTP 關機），並在主機開機且 App 在前景時顯示即時效能監控。
> 範圍：目前完整實作 Windows 主機（Rouse Host），並於 Go 專案預留 macOS 與 Linux 的跨平台結構。只在家用區網內使用。

---

## 1. 運作方式

```
┌─────────────────────────┐   主機關機中：按鈕 → UDP 廣播 Magic Packet         ┌─────────────────────────────┐
│ 閒置手機（桌上）         │ ─────────────────────────────────────────────────▶ │ Windows 主機                 │
│ Rouse (Android 7.0+)    │                                                    │                             │
│                         │   狀態輪詢：每 5 秒 GET /health                    │ Go 系統匣單一行程(Rouse Host)│
│ [關機] 開機             │     (HTTPS 47801 指紋釘選；舊主機相容 HTTP 47800)   │ (純被動 API，無廣播)         │
│ [開機中] 開機中…         │ ◀────────────────────────────────────────────────▶ │ 0.0.0.0:47801 (HTTPS TLS1.2+)│
│ [已開機] 監控儀表板      │   前景監控：ONLINE 時每 2 秒 GET /metrics          │ 0.0.0.0:47800 (HTTP, 可停用) │
│          + 長按關機      │   關機指令：POST /power/shutdown (X-API-Key)       │   /health /metrics /power/* │
│ [關機中] 關機中…         │   配對：本機瀏覽器開啟 /pair QR Code (v2) → 掃描   │ 127.0.0.1:47802 (僅本機)     │
└─────────────────────────┘                                                    │   /pair /qr.png             │
                                                                               └─────────────────────────────┘
```

元件組成：

1. **手機 App（`android/`，Rouse）**：淺色 HTML + CSS（WebView）全螢幕常亮介面；支援多台主機，離線時為圓形電源鍵，在線且前景時切換為效能監控儀表板與長按關機鍵，並支援掃描 QR Code 填入 API Key、MAC 與 HTTPS 憑證 SHA-256 指紋。
2. **主機端程式（`agent/`，Rouse Host）**：以 Go 撰寫的**單一行程系統匣常駐程式**（不使用 Windows 服務），執行檔為 `rouse-host.exe`，同時提供區網純被動 HTTPS（`0.0.0.0:47801`，TLS 1.2+ 自簽 ECDSA P-256 憑證）與向後相容 HTTP（`0.0.0.0:47800`，受 `allow_http` 控制，預設開啟）API、系統匣圖示選單與本機配對 QR Code 網頁（`127.0.0.1:47802/pair`）。不發送任何廣播、多播或 mDNS 封包，不安裝核心驅動。

---

## 2. 手機畫面（直向淺色介面，支援多台主機與五種狀態）

整體鎖定直向（`portrait`）並採淺暖紙白（`#EFEDE7`）與暖石圓角面板（`#E4E2DB`）設計（避免舊 LCD 螢幕在深色背景出現老化亮點）：

- **主機列表（首頁）**：不論主機數量，首頁一律顯示主機列表。0 台主機顯示空狀態與「新增主機」按鈕；1 台以上以 2 欄正方形面板呈現每台主機狀態（僅 1 台時顯示於左上第一格、右側留空；右上依狀態顯示進入箭頭／橘色電源鍵／停用按鈕，左下顯示 CPU 圓環／開機分段環／「—」），錯誤卡片跨兩欄顯示於出錯列下方並於 5 秒後自動消失。
- **主機詳細畫面**：頁首一律顯示返回箭頭；2 台以上於主機名稱後方顯示向下箭頭供開啟「切換主機」底部面板（僅 1 台時隱藏且不可點擊）；右上齒輪進入該主機設定頁。頁首與底部固定、中間可捲動。

| 主機狀態 | 判斷方式（由 `/health` 與 ICMPv4 ping 驅動） | 畫面與行為 |
|---|---|---|
| **關機（OFF）** | 連續 3 次 `/health` 與 ping 皆失敗（或初始尚未連線） | 中央圓形橘框電源鍵；單擊震動並送出 WOL Magic Packet |
| **開機中（BOOTING）** | 按下開機後於開機逾時（預設 90 秒）內，`/health` 與 ping 皆尚未成功 | 中央灰色電源鍵＋16 段進度環，底部狀態列綠燈閃爍並顯示經過時間；逾時回到 OFF 並顯示「開機失敗」 |
| **等待登入（WAITING_LOGIN）** | `/health` 失敗但 ICMPv4 ping 成功（Windows 已開機停在登入畫面，系統匣程式尚未啟動） | 中央灰色停用電源鍵與「登入 Windows 後可監控與關機」提示；登入啟動 Rouse Host 後自動切換至 ONLINE |
| **已開機（ONLINE）** | `GET /health` 回傳 200 且 `mac` 與設定相符 | **效能監控面板**（CPU／GPU 百分比與 20 格分段式長條、記憶體、顯示記憶體、各固定磁碟、網路下載／上傳、開機時間），底部固定 **「長按關機」**（長按 2 秒填滿進度＋底部確認面板） |
| **關機中（SHUTTING_DOWN）** | `POST /power/shutdown` 成功回應 200 | 監控面板降透明度、按鈕停用顯示「關機中…」且紅燈閃爍；連續 3 次 `/health` 與 ping 皆失敗回到 OFF；逾時仍回應則回到 ONLINE／WAITING_LOGIN 並顯示「關機失敗」 |

- `/metrics` 採分流輪詢：詳細畫面時僅對目前顯示且 `ONLINE` 且金鑰與憑證皆有效的主機每 2 秒抓取一次；主機列表時對所有 `ONLINE` 且金鑰與憑證皆有效的主機每 5 秒抓取一次（僅供面板 CPU 圓環）；設定／新增頁與 App 進入背景（`onStop`）時全部停止。
- **401 API Key 失效與恢復**：呼叫需驗證的 API（`/metrics` 或 `/power/shutdown`）收到 HTTP `401` 時，該主機狀態機標記 `apiKeyInvalid = true`（不影響開關機狀態 `status`），立即停止對該主機的 `/metrics` 輪詢並停用關機鍵，同時於主機列表該列下方與詳情畫面持續顯示跨兩欄錯誤卡片「API Key 已失效，請重新掃描」；免驗證的 `ping` 與 `/health` 照常運作。使用者於錯誤卡片、主機設定頁（API Key 下方「重新掃描 QR Code」）或新增主機頁掃描同 MAC 主機的新 QR Code 後，更新既有主機的 Key、名稱與憑證指紋（不重複新增），並自動清除 `apiKeyInvalid` 恢復連線與輪詢。
- **HTTPS 憑證指紋釘選與憑證不符處理**：主機設定帶有 `cert_sha256`（64 碼小寫十六進位 DER SHA-256 指紋）時，`/health`、`/metrics`、`/power/*` 一律走 `https://<ip>:47801`（TLS 1.2+，由 Kotlin 原生 `HttpsURLConnection` 搭配每主機獨立之 `PinnedCertTrustManager` 與 `Tls12SocketFactory` 執行，不信任系統 CA、不設為全域預設、不檢查主機名稱，並透過快取 `PinnedTlsConfig` 與排空串流維持 Keep-Alive 重複使用連線）。若主機端重新產生憑證或出現假冒憑證導致指紋不符，狀態機標記 `certMismatch = true`，持續顯示跨兩欄錯誤卡片「主機憑證已變更，請重新掃描」（附「重新掃描」按鈕），立即停止 `/metrics` 與關機請求、**絕不自動接受新憑證、絕不退回 HTTP**，須重新掃描 QR Code 後才更新指紋並恢復。尚未含 `cert_sha256` 的舊主機維持走 HTTP `47800`，並於主機設定頁顯示「建議重新掃描以啟用加密連線」。

---

## 3. Phase 0：前置處理（ASUS TUF B450-PRO GAMING + InFocus A3）

### 3.1 主機板 BIOS
開機按 `Del` 進 BIOS → `F7` 切到 Advanced Mode → `Advanced` → `APM Configuration`：
- `ErP Ready` → **Disabled**
- `Power On By PCI-E` → **Enabled**
- `Restore AC Power Loss` → **Power On** 或 **Last State**（停電後的備援，見 §8）
- `F10` 儲存重開

### 3.2 Windows（主機板內建 Realtek 網卡）
- 從 ASUS 官網該主機板的支援頁面安裝 Realtek LAN 驅動。Windows 內建的通用驅動，有時沒有 `Shutdown Wake-On-Lan` 選項。
- 裝置管理員 → Realtek 網路卡 → 內容：
  - 「電源管理」：勾選「允許此裝置喚醒電腦」、「只允許 Magic Packet 喚醒電腦」。
  - 「進階」：`Wake on Magic Packet`、`Shutdown Wake-On-Lan` → 啟用；`Energy-Efficient Ethernet`、`Green Ethernet`、`Power Saving Mode` → 停用。
- 關閉「快速啟動」：控制台 → 電源選項 → 選擇按下電源按鈕時的行為 → 變更目前無法使用的設定 → 取消勾選。
- Windows 大更新後可能會重灌網卡驅動、重設上述選項，WOL 突然失效時先回來檢查這裡。

### 3.3 路由器
- 記下主機 MAC（`ipconfig /all` 的「實體位址」，或透過 QR Code 掃描自動填入）。**可選擇設定固定 IP，或留空讓 App 用 MAC 查 ARP 自動找出主機 IP**（見 §4.4）。
- InFocus A3 **只支援 2.4GHz Wi-Fi**，確認 2.4GHz 有開。
- 手機不要連訪客網路，並關閉「AP 隔離／無線用戶端隔離」，否則 Wi-Fi 上的廣播送不到有線的主機。

### 3.4 InFocus A3
- **先檢查電池有沒有膨脹**：手機是 2017 年的機種，電池不可拆。看背蓋是否鼓起、螢幕邊緣是否翹起。有膨脹就不要拿來長期插電使用。
- 到「設定 → 關於手機」確認實際的 Android 版本（出廠是 7.0，之後有更新到 7.1 的版本）。
- 恢復原廠設定，停用或移除用不到的 App，關閉系統自動更新。
- 開啟開發者選項：「USB 偵錯」（用 adb 安裝 App）、「充電時保持螢幕開啟」。
- Wi-Fi 進階設定：「休眠時保持 Wi-Fi 連線」設為「永遠」；關閉自動切換到行動網路的功能。
- 系統的省電／自動啟動管理（InLife UI）中，把自己的 App 加入白名單（若有此選項）。
- 準備 micro-USB 充電器與手機支架。

---

## 4. 手機 App（Rouse）

### 4.1 技術選型（minSdk 24，涵蓋 Android 7.0 / 7.1）

| 項目 | 選擇 |
|---|---|
| 應用程式 ID | `com.wol.rouse`（Debug APK 檔名 `rouse-<版本>-debug.apk`） |
| 語言／UI | Kotlin + WebView（直向鎖定、本地暖紙白 HTML + 純 Flexbox CSS + ES5 JS + Inline SVG，不使用 CSS Grid／flex `gap`／`aspect-ratio`／外部 CDN） |
| QR Code 掃描 | `zxing-android-embedded`（純離線，不依賴 Google Play Services） |
| 網路 | 標準函式庫 `DatagramSocket`（WOL／ARP 掃描）與 `HttpsURLConnection`／`HttpURLConnection`（`/health`、`/metrics`、`/power/shutdown`；釘選主機一律走 HTTPS 47801 + 每主機獨立 `PinnedCertTrustManager` 與 `Tls12SocketFactory`，絕不信任系統 CA、絕不退回 HTTP） |
| JSON | kotlinx.serialization |
| 設定儲存 | DataStore（`List<Host>`：固定 UUID `id`、主機名稱、MAC、固定 IP、廣播覆寫、API Key、憑證指紋 `certSha256`、開機逾時、快取 IP；舊資料自動補齊 UUID 並寫回） |
| 架構 | 單一 ViewModel + StateFlow + 每主機獨立狀態機（`Map<hostId, HostMachineState>`，Pure Kotlin reducer），不使用 Room、Hilt、Retrofit |

### 4.2 檔案結構

```
android/app/src/main/
├── assets/ui/
│   ├── index.html               # 直向四畫面（主機列表／主機詳情／主機設定／新增主機）與三個底部面板
│   ├── style.css                # 暖紙白純 Flexbox 直向樣式（相容 Android 7.0 Chrome 51 WebView）
│   └── app.js                   # ES5 互動、SVG 圓環／進度環、增量 DOM 更新與多主機 AndroidBridge 橋接
└── java/com/wol/rouse/
    ├── MainActivity.kt          # 直向沉浸全螢幕、FLAG_KEEP_SCREEN_ON、前景生命週期、多主機 WebView 橋接與 QR 掃描
    ├── HostViewModel.kt         # 多主機獨立 5 秒 ping→/health 輪詢、詳情 2 秒／列表 5 秒 /metrics 輪詢、WOL 與關機
    ├── state/HostStateMachine.kt# Pure Kotlin 五狀態機 reducer 與 MultiHostStateReducer（Map<hostId, HostMachineState>）
    ├── wol/
    │   ├── MacAddress.kt        # MAC 格式驗證與正規化（大寫、: 分隔、補齊前導 0）
    │   ├── MagicPacket.kt       # 送 WOL（UDP 9 / 7 + MulticastLock）
    │   └── PairingQrParser.kt   # 配對 QR Code（v1／v2 含 cert_sha256 或純文字 API Key）解析
    ├── network/
    │   ├── PinnedTls.kt         # 每主機獨立 SHA-256 指紋釘選 TrustManager、TLS 1.2 SocketFactory 與 HTTPS 端點解析
    │   ├── AgentModels.kt       # /health、/metrics（全欄位可為 null）與關機結果資料模型
    │   ├── NetworkMath.kt       # DHCP little-endian 與廣播位址／子網計算
    │   ├── ArpParser.kt         # /proc/net/arp 解析
    │   └── HostDiscovery.kt     # ARP 解析（60 秒掃描節流）、HTTPS 47801 / HTTP 47800 請求（Keep-Alive 重用）
    └── data/Settings.kt         # DataStore（List<Host>、certSha256、UUID 遷移、依 MAC 去重新增／更新）
```

### 4.3 送出 WOL

Magic Packet = `6 bytes 0xFF` + `MAC 重複 16 次`，以 UDP 廣播送出至 port 9 與 port 7，各送 3 次、間隔 100ms，送出期間取得 `WifiManager.MulticastLock` 並於結束後釋放。

### 4.4 找出主機 IP（固定 IP 或 MAC 查 ARP）

- **開機（WOL）只用 MAC**，完全不需要 IP。
- **詢問 `/health`、`/metrics` 與送出關機指令**之 IP 解析優先序：
  1. **固定 IP（選填）**：若設定頁有填寫固定 IP，直接使用該 IP，**完全不做 ARP 掃描**。
  2. **快取 IP**：未填固定 IP 時，優先使用 DataStore 中的 `cachedIp`。
  3. **重新解析 ARP**：僅在快取 IP 連不上，或 `/health` 回傳的 `mac` 與設定不符（清除快取）時觸發：
     - 先直接讀 `/proc/net/arp`，有找到就不做子網掃描；
     - 找不到時才對子網送出小 UDP 封包再讀一次 `/proc/net/arp`；
     - 子網掃描最多 **每 60 秒執行一次**。
- 注意：**ARP 表只用來找 IP，不用來判斷主機是否開機**。是否開機一律以 `GET /health`（有 `cert_sha256` 走 `https://<ip>:47801/health`，舊主機走 `http://<ip>:47800/health`）回應 200 且 `mac` 正規化後相符為準。

### 4.5 狀態機與監控輪詢

```
OFF ──按下開機──▶ BOOTING ──/health 200 & MAC 相符──▶ ONLINE
 ▲                   │ 90 秒逾時（顯示「開機失敗」）     │  ▲
 │                   └─────────────────────────────┘  │  │ 超過 120 秒仍成功
 │                                                    │  │ （顯示「關機失敗」）
 │ 連續 3 次 /health 與 ping 失敗                       │  │
 ├────────────────────── ONLINE ──────────────────────┘  │
 │                                                       │
 │ 連續 3 次 /health 與 ping 失敗   長按 2 秒 + 底部確認   │
 └─────────────────── SHUTTING_DOWN ◀────────────────────┘
```

---

## 5. 主機端程式（Rouse Host，Go 系統匣單一行程：`agent/`）

### 5.1 技術架構

- **語言與套件**：Go（Go module `rouse-host`）、`fyne.io/systray`、`github.com/shirou/gopsutil/v4`、`github.com/skip2/go-qrcode`、`gopkg.in/natefinch/lumberjack.v2`、`golang.org/x/sys/windows`、`github.com/yusufpapurcu/wmi`、`github.com/go-ole/go-ole`。
- **單一行程架構**：以 `-ldflags "-H=windowsgui -s -w"` 編譯為單一 Windows GUI 執行檔 `rouse-host.exe`（內嵌 `.ico`/`.png` 與版本資源，不閃出主控台視窗），同時負責系統匣、區網 HTTPS／HTTP API 與本機配對網頁。
- **單一執行個體鎖**：啟動時先檢查 `127.0.0.1:47802/status` 與 API 連接埠（`47801` 與 `allow_http=true` 時之 `47800`）是否已被 Rouse Host 使用；若已執行中則直接開啟本機配對頁後結束，若被其他程式占用則跳出警告並結束。
- **設定與升級遷移**：Windows 設定存於 `C:\ProgramData\Rouse\config.json`（含 `allow_http` 欄位，預設 `true`；設為 `false` 時僅開啟 HTTPS `47801` 而不監聽 HTTP `47800`）。啟動或執行 `--init-config` 時，若 `C:\ProgramData\Rouse\config.json` 不存在但舊版 `C:\ProgramData\WolAgent\config.json` 存在，會自動複製並保留 `apiKey`、`mac`、`port`（不刪除舊檔，交由 `--cleanup-legacy` 處理）並於日誌記錄一次；若僅有更舊的 `.NET` `C:\Program Files\WolAgent\appsettings.json` 亦會自動遷移。macOS 預留 `~/Library/Application Support/Rouse/`、Linux 預留 `~/.config/rouse/`。
- **自簽憑證與私鑰 ACL**：首次啟動或執行 `--init-config` 時，若 `C:\ProgramData\Rouse\server.crt` 或 `server.key` 不存在，則產生 10 年期 ECDSA P-256 自簽憑證與私鑰（PEM 格式、暫存檔原子取代），升級時絕不覆寫既有憑證。Windows 端透過 `SetNamedSecurityInfo`＋`PROTECTED_DACL_SECURITY_INFORMATION` 將 `server.key` ACL 限縮為 `SYSTEM` 完全控制、`Administrators` 完全控制，以及執行 Rouse Host 的目前使用者（UAC 提權時由 `--key-reader-sid` 帶入）唯讀，兼顧安全性與系統匣一般使用者權限啟動。
- **開機自動啟動**：Windows 由安裝檔寫入 `HKLM\...\Run\RouseHost`，系統匣選單勾選以 `HKCU\...\Explorer\StartupApproved\Run\RouseHost` 控制目前使用者啟用狀態（與工作管理員「啟動應用程式」同步）；macOS／Linux 先以 stub 預留。
- **日誌**：`%LOCALAPPDATA%\Rouse\logs\rouse-host.log`，由 `lumberjack` 自動輪替保留 7 天。

### 5.2 API 與本機配對頁

| 監聽位址 | Method & Path | 驗證 | 說明 |
|---|---|---|---|
| `0.0.0.0:47801` (HTTPS TLS 1.2+)／`0.0.0.0:47800` (HTTP, `allow_http`) | `GET /health` | 無 | 回傳 `{ "hostname", "mac", "uptimeSec" }`（HTTPS 與 HTTP 共用同一組 handler） |
| `0.0.0.0:47801`／`0.0.0.0:47800` | `GET /metrics` | `X-API-Key`（相容 `X-Token`） | 回傳最新一筆效能監控快照（顯式輸出 `null`） |
| `0.0.0.0:47801`／`0.0.0.0:47800` | `POST /power/shutdown` | `X-API-Key`（相容 `X-Token`） | Windows 執行 `shutdown /s /t 10`（`CREATE_NO_WINDOW`）；他平台回 `501` |
| `0.0.0.0:47801`／`0.0.0.0:47800` | `POST /power/cancel` | `X-API-Key`（相容 `X-Token`） | Windows 執行 `shutdown /a`；他平台回 `501` |
| `127.0.0.1:47802` | `GET /pair`、`GET /qr.png`、`GET /status`、`GET /diagnostics`、`POST /diagnostics/fix`、`POST /api-key/regenerate`、`POST /cert/regenerate`、`POST /reload-key`、`POST /reload-cert`、`POST /quit` | 僅限本機（`/diagnostics*`、`/api-key/regenerate` 與 `/cert/regenerate` 另驗證 `Host` 與同源 `Origin`） | `go:embed` 內嵌離線 Rouse Host 配對頁面，顯示四角角標 v2 QR Code（`{"v":2,"apiKey","mac","hostname","cert_sha256"}`）、API Key 遮蔽／顯示／複製／手動重新產生、憑證 SHA-256 指紋縮短顯示／手動重新產生憑證（先確認再執行，寫暫存檔原子取代後透過記憶體 `KeyStore`／`CertStore`＋`tls.Config.GetCertificate` 不重啟即時生效並更新 QR Code，無權限時自動 UAC 執行 `--regen-key`／`--regen-cert`）、API 狀態與未執行替代畫面、每 2 秒輪詢 `/status` 更新最近手機連線時間與 IP，以及「WOL 檢查」區塊（13 項唯讀 Windows WOL 與連線設定檢測，含 HTTPS port 47801 防火牆規則＋可修正項目一鍵提權 `--fix`）；首次安裝以 `?first=1` 開啟、系統匣選單「重新產生 API Key」以 `?regen=1` 開啟並帶出確認；`POST /reload-key` 與 `POST /reload-cert` 供 CLI 子指令通知執行中行程即時重載；`POST /quit` 僅限 loopback 供安裝／解除安裝優雅結束行程；**不開防火牆** |

### 5.3 監控資料來源與按需取樣

| 指標 | 資料來源 |
|---|---|
| CPU 使用率／名稱、記憶體、開機時間 | `gopsutil/v4`（CPU 以兩次取樣差值計算；不做 CPU 溫度） |
| 磁碟 | Windows 以 `GetDriveTypeW` 過濾固定磁碟後取 `gopsutil/v4/disk` |
| 主要網卡與網路速率 | `net.Dial("udp", "8.8.8.8:53")` 找對外 IP 再對應 `net.Interfaces()`（支援 `config.json` `mac` 手動覆寫），僅計算該網卡 `gopsutil/v4/net` 速率 |
| GPU（Windows） | DXGI 64-bit（Registry 備援）取名稱與 VRAM 總量；PDH `PdhAddEnglishCounterW` 讀 `\GPU Engine(*engtype_3D)\Utilization Percentage`（加總上限 100）與 `\GPU Adapter Memory(*)\Dedicated Usage`；NVIDIA 存在時以 `NewLazySystemDLL("nvml.dll")` 動態讀取溫度 |

- **按需取樣**：每秒取樣一次、30 秒無 `/metrics` 請求即暫停；喚醒後等待首筆有效取樣（最多 1.5 秒）；各來源獨立處理錯誤並以 5 分鐘節流記錄至日誌。

### 5.4 Windows 安裝檔與防火牆（`agent/installer/`）

- 透過 Inno Setup 6（`agent/installer/rouse-host.iss`＋繁體中文語系檔 `ChineseTraditional.isl`）與 `agent/installer/build-installer.ps1` 建置全機安裝檔 `dist/RouseHost-Setup-<版本>.exe`（版本號來自 git tag，無 tag 時為 `0.0.0-dev`）。
- 沿用既有 `AppId`（`{8F6C2B9A-4D3E-4C1A-9E7B-5A2F1C8D3E4B}`）並設 `UsePreviousAppDir=no` 安裝至 `C:\Program Files\Rouse\`，讓舊版安裝原地升級且控制台僅保留單一「Rouse Host」項目。
- 所有安裝／升級／防火牆／結束行程／WOL 修正邏輯內建於 `rouse-host.exe` 子指令（`--quit`、`--init-config`、`--cleanup-legacy`、`--firewall add|remove`、`--regen-key`、`--regen-cert`、`--fix <id|all>`）：安裝時依序停止執行中程式、建立或遷移 `C:\ProgramData\Rouse\config.json` 並確保憑證存在（升級不覆寫既有憑證）、清除舊版 `.NET` 與 Go 殘留（行程、自動啟動、舊防火牆規則、舊捷徑／檔案，並於確認新設定存在後刪除舊設定資料夾 `C:\ProgramData\WolAgent\`）、建立僅限私人網路（Private）之 `Rouse Host (TCP 47800)`、`Rouse Host (TCP 47801)` 與 `Rouse Host (ICMPv4 Echo)` 防火牆規則、寫入 `HKLM Run\RouseHost` 與開始功能表捷徑，並以目前非系統管理員使用者身分啟動（首次安裝自動開啟配對頁 `?first=1`）。
- 啟動時執行單次 Windows WOL 唯讀檢查（不呼叫 PowerShell／cmd、不定期輪詢 WMI），若有失敗項則於系統匣 Tooltip 提示項數；使用者於配對頁按下「修正」或「全部修正」時，由 `ShellExecuteExW("runas")` 單次提權呼叫 `rouse-host.exe --fix <id|all>` 完成設定更新。
- 解除安裝時先執行 `--quit` 與 `--firewall remove`，移除 `Run` 項目、開始功能表捷徑與安裝目錄，並分別詢問是否刪除 `C:\ProgramData\Rouse\` 設定（含 API Key 與 HTTPS 憑證）與 `%LOCALAPPDATA%\Rouse\logs` 日誌。

---

## 6. 多台機器

- Android 端已完整支援多台主機：每台主機擁有獨立 UUID `id`（舊資料讀取時自動補齊並寫回）、各自獨立的 `HostMachineState` 與 5 秒 ping→`/health` 輪詢、列表／詳情分流 `/metrics` 輪詢、主機列表 2 欄面板與底部切換面板，以及掃描重複 MAC 自動更新既有主機而不重複新增。

---

## 7. 開發進度

| 階段 | 內容 |
|---|---|
| **Phase 0** | 主機 BIOS / Realtek 網卡 WOL 設定與區網廣播驗證 |
| **Phase 1（已完成）** | 淺色 HTML+CSS 手機 App（WOL 開機、`/health` 偵測、長按關機、QR Code 配對、固定 IP／ARP 解析與除錯） |
| **Phase 2（已完成）** | 效能監控（`GET /metrics` 按需背景取樣 + Android ONLINE 前景監控面板） |
| **Phase 3（已完成）** | 主機端改寫為 Go 單一行程系統匣程式（取代 `.NET` 服務與獨立 GUI），保持 API 100% 相容並預留 macOS／Linux 跨平台結構 |
| **Phase 4（已完成）** | Android 多台主機支援（UUID 遷移、每主機獨立狀態與輪詢、重複 MAC 更新）、直向暖石面板介面改版，以及產品更名為 Rouse／Rouse Host 與原地升級相容 |

---

## 8. 附註：停電之後

很多主機板在**斷電後**，網卡不會進入可喚醒狀態，要先手動開機一次 WOL 才會恢復。可以在 BIOS 開啟 `Restore on AC Power Loss`，讓主機復電後自己開機。

如果之後想要不受 WOL 限制的實體備援，可以用 ESP32 接主機板的前面板開機針腳，跟原本的按鈕並聯，不用拆機換開關。手機 App 改成呼叫 ESP32 就行。
