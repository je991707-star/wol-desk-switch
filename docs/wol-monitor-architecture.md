# 桌面開機鍵 + 遠端關機 App：架構規劃

> 用途：把一台閒置 Android 手機（Android 7.0 / 7.1）放在桌上，**當作主機的開關機按鈕**（WOL 開機 + Agent HTTP 關機）。
> 範圍：先支援主力 Windows 主機，之後再擴充多台機器。只在家用區網內使用。

---

## 1. 運作方式

```
┌──────────────────────┐   主機關機中：按鈕 → UDP 廣播 Magic Packet         ┌────────────────────┐
│ 閒置手機（桌上）      │ ─────────────────────────────────────────────────▶ │ Windows 主機        │
│ Android 7.0 / 7.1    │                                                    │                    │
│                      │   手機主動輪詢：每 5 秒 GET /health (TCP 47800)      │ 輕量 Agent 服務     │
│ [關機] 開機          │ ◀────────────────────────────────────────────────▶ │ (純被動 HTTP)      │
│ [開機中] 開機中…      │   長按 2 秒確認：POST /power/shutdown (X-API-Key)  │ /health            │
│ [已開機] 長按關機     │                                                    │ /power/shutdown    │
│ [關機中] 關機中…      │   配對：Windows GUI 顯示 QR Code → 手機掃描填入     │ /power/cancel      │
└──────────────────────┘                                                    └────────────────────┘
```

元件組成：

1. **手機 App（`android/`）**：淺色 HTML + CSS（WebView）全螢幕常亮單一大按鈕介面，支援掃描 QR Code 填入 API Key 與 MAC。
2. **主機 Agent 服務（`agent/`）**：以 Windows 服務執行的輕量純被動 HTTP 程式，**不主動發送任何廣播、多播或 mDNS 封包**，僅回應 `/health` 與電源控制請求。
3. **主機 QR Code 小工具（`agent-gui/`）**：原生淺色 Windows GUI，讀取設定檔並顯示包含 API Key、MAC 與主機名稱的配對 QR Code。

---

## 2. 手機畫面（淺色單一大按鈕，四種狀態自動切換）

整體採淺暖灰白配色（避免舊 LCD 螢幕在深色背景出現老化亮點），主畫面右上角直接提供「設定」按鈕，中央僅保留一顆大按鈕：

| 主機狀態 | 判斷方式 | 按鈕文字與行為 |
|---|---|---|
| **關機（OFF）** | 連續 3 次 `GET /health` 失敗（或初始尚未連線） | **「開機」**；單擊震動並送出 WOL Magic Packet |
| **開機中（BOOTING）** | 按下開機後 120 秒內，`/health` 尚未回應 200 且 MAC 相符 | **「開機中…」** + 經過秒數；超過 120 秒回到 OFF 並顯示「開機失敗」 |
| **已開機（ONLINE）** | `GET /health` 回傳 200 且 `mac` 與設定相符 | **「已開機／長按關機」**；長按 2 秒並於確認對話框按「確定」才送出關機指令 |
| **關機中（SHUTTING_DOWN）** | `POST /power/shutdown` 成功回應 200 | **「關機中…」** + 經過秒數；連續 3 次 `/health` 失敗回到 OFF；超過 120 秒仍成功回到 ONLINE 並顯示「關機失敗」 |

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

### 3.5 驗收：用 A3 實測
在 A3 上安裝 App，掃描 Windows GUI 的 QR Code 或輸入 MAC 與 API Key，實際測試：
1. 主機從 Windows 正常關機。
2. 用 A3 送出 WOL → 主機開機並自動偵測為已開機。
3. 長按關機並確認 → 主機 10 秒後關機。

---

## 4. 手機 App

### 4.1 技術選型（minSdk 24，涵蓋 Android 7.0 / 7.1）

| 項目 | 選擇 |
|---|---|
| 語言／UI | Kotlin + WebView（本地淺色 HTML + CSS + ES5 JS） |
| QR Code 掃描 | `zxing-android-embedded`（純離線，不依賴 Google Play Services） |
| 網路 | 標準函式庫 `DatagramSocket`（WOL／ARP 掃描）與 `HttpURLConnection`（`/health`、`/power/shutdown`） |
| JSON | kotlinx.serialization |
| 設定儲存 | DataStore（`List<Host>`：主機名稱、MAC、固定 IP、廣播覆寫、API Key、開機逾時、快取 IP） |
| 架構 | 單一 ViewModel + StateFlow + Pure Kotlin 狀態機 reducer，不使用 Room、Hilt、Retrofit |

### 4.2 檔案結構

```
android/app/src/main/
├── assets/ui/
│   ├── index.html               # 淺色主畫面（單一大按鈕 + 設定按鈕）與設定頁
│   ├── style.css                # 淺暖灰白樣式（相容 Android 7.0 WebView）
│   └── app.js                   # ES5 互動、長按 2 秒關機與 AndroidBridge 橋接
└── java/com/wol/app/
    ├── MainActivity.kt          # 全螢幕沉浸、FLAG_KEEP_SCREEN_ON、WebView 橋接與 QR 掃描啟動
    ├── HostViewModel.kt         # 輪詢協調、IP 解析、WOL 與關機呼叫
    ├── state/HostStateMachine.kt# Pure Kotlin 四狀態機 reducer
    ├── wol/
    │   ├── MacAddress.kt        # MAC 格式驗證與正規化（大寫、: 分隔、補齊前導 0）
    │   ├── MagicPacket.kt       # 送 WOL（UDP 9 / 7 + MulticastLock）
    │   └── PairingQrParser.kt   # 配對 QR Code（JSON 或純文字 API Key）解析
    ├── network/
    │   ├── AgentModels.kt       # /health 與關機結果資料模型
    │   ├── NetworkMath.kt       # DHCP little-endian 與廣播位址／子網計算
    │   ├── ArpParser.kt         # /proc/net/arp 解析
    │   └── HostDiscovery.kt     # ARP 解析（60 秒掃描節流）、GET /health、POST /power/shutdown
    └── data/Settings.kt         # DataStore（List<Host>）
```

### 4.3 送出 WOL

Magic Packet = `6 bytes 0xFF` + `MAC 重複 16 次`，以 UDP 廣播送出至 port 9 與 port 7，各送 3 次、間隔 100ms，送出期間取得 `WifiManager.MulticastLock` 並於結束後釋放。

### 4.4 找出主機 IP（固定 IP 或 MAC 查 ARP）

- **開機（WOL）本來就只用 MAC**，是廣播封包，完全不需要 IP。
- **詢問 `/health` 與送出關機指令才需要 IP**，解析優先序如下：
  1. **固定 IP（選填）**：若設定頁有填寫固定 IP，直接使用該 IP，**完全不做 ARP 掃描**。
  2. **快取 IP**：未填固定 IP 時，優先使用 DataStore 中的 `cachedIp`。
  3. **重新解析 ARP**：僅在快取 IP 連不上，或 `/health` 回傳的 `mac` 與設定不符（清除快取）時觸發：
     - 先直接讀 `/proc/net/arp`，有找到就不做子網掃描；
     - 找不到時才對子網送出小 UDP 封包再讀一次 `/proc/net/arp`；
     - 子網掃描最多 **每 60 秒執行一次**。
- 注意：**ARP 表只用來找 IP，不用來判斷主機是否開機**。是否開機一律以 `GET http://<ip>:47800/health` 回應 200 且 `mac` 正規化後相符為準。

### 4.5 狀態機與開關機偵測

```
OFF ──按下開機──▶ BOOTING ──/health 200 & MAC 相符──▶ ONLINE
 ▲                   │ 120 秒逾時（顯示「開機失敗」）   │  ▲
 │                   └─────────────────────────────┘  │  │ 超過 120 秒仍成功
 │                                                    │  │ （顯示「關機失敗」）
 │ 連續 3 次 /health 失敗                              │  │
 ├────────────────────── ONLINE ──────────────────────┘  │
 │                                                       │
 │ 連續 3 次 /health 失敗      長按 2 秒 + 確認對話框「確定」│
 └─────────────────── SHUTTING_DOWN ◀────────────────────┘
```

- **輪詢**：每 5 秒送一次 `GET http://<ip>:47800/health`（逾時 2 秒）。
- **關機**：在 `ONLINE` 長按大按鈕 2 秒並點「確定」後，送出 `POST http://<ip>:47800/power/shutdown`（Header 帶 `X-API-Key`，逾時 3 秒）。
  - 回應 `401`：顯示「API Key 錯誤」，維持 `ONLINE`。
  - 連線失敗：顯示錯誤訊息，維持 `ONLINE`。

### 4.6 螢幕保持與使用方式

| 需求 | 做法 |
|---|---|
| 螢幕常亮 | `FLAG_KEEP_SCREEN_ON`；搭配開發者選項「充電時保持螢幕開啟」 |
| 全螢幕 | 沉浸式隱藏狀態列與導覽列 |
| 配色與亮度 | 淺暖灰白介面（遮蔽 LCD 老化亮點）；由系統自行控制亮度 |
| 進入設定 | 主畫面右上角直接點擊「設定」按鈕 |
| 擺放 | 手機支架，接充電器 |

**電池注意**：手機長期插電、電量維持 100%，電池容易老化甚至膨脹，舊手機尤其要注意。可以用定時智慧插座讓它充放電循環，並定期檢查有沒有鼓起來。

---

## 5. 主機 Agent（`agent/`）與配對 GUI（`agent-gui/`）

### 5.1 技術架構

- **背景服務（`agent/`）**：.NET 10 LTS Worker Service + ASP.NET Core Minimal API，以 Windows 服務執行（`UseWindowsService`），發佈為 `win-x64` self-contained 單一執行檔（`WolAgent.exe`）。**純被動模式**：不發送任何 UDP 廣播、多播或 mDNS 封包。
- **配對 GUI（`agent-gui/`）**：.NET 10 WinForms 原生淺色桌面小工具（`WolAgentGui.exe`），讀取 `C:\Program Files\WolAgent\appsettings.json` 的 `ApiKey` 與主機實體乙太網卡 MAC，產生配對 QR Code（`{"apiKey":"...","mac":"...","hostname":"..."}`）供手機直接掃描。

### 5.2 API（監聽 `0.0.0.0:47800`）

| Method | Path | 驗證 | 說明 |
|---|---|---|---|
| `GET` | `/health` | 無 | 回傳 `{ "hostname": "...", "mac": "AA:BB:CC:DD:EE:FF", "uptimeSec": 123 }` |
| `POST` | `/power/shutdown` | `X-API-Key` | 執行 `shutdown /s /t 10`（10 秒後關機） |
| `POST` | `/power/cancel` | `X-API-Key` | 執行 `shutdown /a`（取消已排程的關機） |

- `mac` 自動取自「有預設閘道、狀態為 Up 的實體乙太網路卡」；亦可在 `appsettings.json` 的 `Mac` 欄位手動指定。
- `install.ps1` 以系統管理員權限將 `WolAgent.exe`（與已發佈的 `WolAgentGui.exe`）安裝至 `C:\Program Files\WolAgent\`、首次安裝自動產生隨機 API Key 寫入 `appsettings.json` 並顯示於畫面、以 `sc.exe` 註冊自動啟動且異常自動重啟的服務、並建立僅限「私人（Private）」網路設定檔的 TCP 47800 防火牆規則。
- `uninstall.ps1` 停止並移除服務、防火牆規則與安裝目錄。

---

## 6. 多台機器（後續擴充）

- 設定資料已存成清單（`List<Host>`），未來新增多台主機 UI 時無須更改 DataStore 結構。

---

## 7. 開發階段

| 階段 | 內容 |
|---|---|
| **Phase 0** | 主機 BIOS / Realtek 網卡 WOL 設定與區網廣播驗證 |
| **Phase 1（目前範圍）** | 淺色 HTML+CSS 手機 App（WOL 開機、`/health` 偵測、長按關機、QR Code 掃描 API Key、固定 IP／ARP 解析與除錯顯示）+ Windows Agent 服務 + Windows QR Code GUI |
| **後續擴充** | 多台主機切換 UI 或其他依需求新增的功能 |

---

## 8. 附註：停電之後

很多主機板在**斷電後**，網卡不會進入可喚醒狀態，要先手動開機一次 WOL 才會恢復。可以在 BIOS 開啟 `Restore on AC Power Loss`，讓主機復電後自己開機。

如果之後想要不受 WOL 限制的實體備援，可以用 ESP32 接主機板的前面板開機針腳，跟原本的按鈕並聯，不用拆機換開關。手機 App 改成呼叫 ESP32 就行。
