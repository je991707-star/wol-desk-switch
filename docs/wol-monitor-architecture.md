# 桌面開機鍵 + 資源監控 App：架構規劃

> 用途：把一台閒置 Android 手機（Android 7.1）放在桌上，**當作主機的開機鍵**（WOL）。主機開著時，手機畫面順便顯示資源監控。
> 範圍：先支援主力 Windows 主機，之後再加入多台機器。只在家用區網內使用。

---

## 1. 運作方式

```
┌──────────────────────┐   主機關機中：按鈕 → UDP 廣播 Magic Packet     ┌────────────────────┐
│ 閒置手機（桌上）      │ ─────────────────────────────────────────────▶ │ Windows 主機        │
│ Android 7.1          │                                                │                    │
│                      │   主機開機後：每 1–2 秒 HTTP 輪詢               │ 監控小程式 (Agent)  │
│ [關機中] 大開機鍵     │ ◀──────────────────────────────────────────▶ │ /metrics /power    │
│ [開機中] 等待動畫     │                                                └────────────────────┘
│ [已開機] 監控儀表板   │
└──────────────────────┘
```

只有兩個元件：

1. **手機 App**：開機鍵 + 監控畫面。手機只是 Client，不跑任何伺服器。
2. **主機 Agent**：一支小程式，提供監控數據與關機指令。**開機功能完全不需要它**，所以 Phase 1 可以先不做。

---

## 2. 手機畫面（三種狀態自動切換）

| 主機狀態 | 判斷方式 | 畫面 |
|---|---|---|
| **關機** | Agent 與主機都連不到 | 一顆大開機鍵，螢幕調到最低亮度 |
| **開機中** | 按下開機後 120 秒內，Agent 還沒回應 | 等待動畫 + 經過秒數；逾時顯示「開機失敗，再按一次」 |
| **已開機** | Agent 有回應 | 監控儀表板：CPU、RAM、GPU、溫度、網路、運作時間；角落有小小的關機／重啟按鈕（**長按 2 秒**才觸發，避免誤觸） |

Agent 還沒做之前（Phase 1），用 TCP 連 Windows 的 3389 或 445 port 判斷有沒有開機。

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
- 記下主機 MAC（`ipconfig /all` 的「實體位址」）。**不需要設定固定 IP**，App 會用 MAC 自動找出主機目前的 IP（見 §4.4）。
- InFocus A3 **只支援 2.4GHz Wi-Fi**，確認 2.4GHz 有開。
- 手機不要連訪客網路，並關閉「AP 隔離／無線用戶端隔離」，否則 Wi-Fi 上的廣播送不到有線的主機。

### 3.4 InFocus A3
- **先檢查電池有沒有膨脹**：手機是 2017 年的機種，電池不可拆。看背蓋是否鼓起、螢幕邊緣是否翹起。有膨脹就不要拿來長期插電使用。
- 到「設定 → 關於手機」確認實際的 Android 版本（出廠是 7.0，之後有更新到 7.1 的版本）。
- 恢復原廠設定，停用或移除用不到的 App，關閉系統自動更新。
- 開啟開發者選項：「USB 偵錯」（用 Android Studio 安裝 App）、「充電時保持螢幕開啟」。
- Wi-Fi 進階設定：「休眠時保持 Wi-Fi 連線」設為「永遠」；關閉自動切換到行動網路的功能。
- 系統的省電／自動啟動管理（InLife UI）中，把自己的 App 加入白名單（若有此選項）。
- 準備 micro-USB 充電器與手機支架。

### 3.5 驗收：用 A3 實測
在 A3 上安裝現成的 WOL App，輸入主機 MAC，實際測試：
1. 主機從 Windows 正常關機。
2. 用 A3 送出 WOL → 主機開機。

這一步同時驗證了主機設定和「Wi-Fi → 有線」的廣播路徑。通過之後再開始寫程式。

---

## 4. 手機 App

### 4.1 技術選型（minSdk 24，涵蓋 Android 7.0 / 7.1）

| 項目 | 選擇 |
|---|---|
| 語言／UI | Kotlin + Jetpack Compose |
| 網路 | OkHttp（或 Ktor Client） |
| JSON | kotlinx.serialization |
| 設定儲存 | DataStore（主機名稱、MAC、Token；IP 只當快取，自動更新） |
| 架構 | 一個 ViewModel + StateFlow 就夠，不需要 Room、Hilt |

### 4.2 檔案結構

```
app/
├── MainActivity.kt          # 全螢幕、保持螢幕常亮
├── HostViewModel.kt         # 狀態機：OFF / BOOTING / ONLINE
├── wol/MagicPacket.kt       # 送 WOL
├── agent/AgentClient.kt     # 呼叫 /metrics、/power
├── ui/
│   ├── PowerButtonScreen.kt
│   ├── BootingScreen.kt
│   ├── DashboardScreen.kt
│   └── SettingsScreen.kt    # 長按角落進入，避免誤觸
└── data/Settings.kt         # DataStore
```

### 4.3 送出 WOL

Magic Packet = `6 bytes 0xFF` + `MAC 重複 16 次`，以 UDP 廣播送出。

```kotlin
suspend fun sendMagicPacket(mac: String, broadcast: String = "192.168.1.255") =
    withContext(Dispatchers.IO) {
        val macBytes = mac.split(":", "-").map { it.toInt(16).toByte() }.toByteArray()
        val payload = ByteArray(6) { 0xFF.toByte() } + ByteArray(96) { macBytes[it % 6] }
        DatagramSocket().use { s ->
            s.broadcast = true
            for (port in listOf(9, 7)) {
                val p = DatagramPacket(payload, payload.size, InetAddress.getByName(broadcast), port)
                repeat(3) { s.send(p); delay(100) }
            }
        }
    }
```

### 4.4 用 MAC 找出主機 IP（不需要固定 IP）

- **開機（WOL）本來就只用 MAC**，是廣播封包，完全不需要 IP。
- **監控和判斷是否開機才需要 IP**，App 用以下方式由 MAC 自動找出：

| 階段 | 方式 | 說明 |
|---|---|---|
| Phase 1（還沒有 Agent） | **讀 ARP 表** | 對整個子網（例如 `192.168.1.1–254`）各送一個小 UDP 封包，讓手機的 ARP 表填滿，再讀 `/proc/net/arp` 找出對應 MAC 的 IP。Android 7.x 允許一般 App 讀這個檔；**Android 10 以後就被擋了**，所以這招只適用 A3 這類舊手機 |
| Phase 2（有 Agent 之後） | **Agent 廣播公告** | Agent 每 5 秒在區網廣播自己的 MAC、IP、port，App 收到後比對 MAC。不受 Android 版本限制，之後換新手機也能用，是最終做法 |

流程：

```
有快取的 IP → 直接連
  連不上 → 重新解析（等 Agent 公告，或掃描 + 讀 ARP）→ 更新快取
```

注意：ARP 表裡的資料在主機關機後還會殘留一段時間，所以 **ARP 只用來找 IP，不用來判斷主機是否開機**。開機狀態一律以 TCP 連線或 Agent 回應為準。

### 4.5 狀態機

```
OFF ──按下開機鍵──▶ BOOTING ──Agent 有回應──▶ ONLINE
 ▲                    │ 120 秒逾時                │ 連續 3 次輪詢失敗
 └────────────────────┴───────────────────────────┘
```

- `OFF`：每 5 秒檢查一次主機（偵測手動開機的情況）。
- `ONLINE`：每 1–2 秒抓一次 `/metrics`。
- 按下關機後先標記「關機中」，就不會被判斷成異常離線。

### 4.6 讓手機像一顆固定的按鈕

| 需求 | 做法 |
|---|---|
| 螢幕常亮 | `FLAG_KEEP_SCREEN_ON`；開發者選項「充電時保持螢幕開啟」 |
| 亮度 | A3 是 IPS LCD，黑底不會比較省電（背光一樣亮），也不太有烙印問題。主機關機時，由 App 把亮度調到最低；已開機時恢復正常亮度；可設定夜間時段自動調暗 |
| 開機自動開啟 App | 把 App 宣告成**桌面啟動器（HOME）**，設為預設桌面，手機重開後直接進入 App |
| 防止誤跳出 | Android 內建的「螢幕固定」（App pinning） |
| 擺放 | 手機支架，接充電器 |

**電池注意**：手機長期插電、電量維持 100%，電池容易老化甚至膨脹，舊手機尤其要注意。可以用定時智慧插座讓它充放電循環，並定期檢查有沒有鼓起來。

---

## 5. 主機 Agent（Phase 2）

### 5.1 選項

| 方案 | 優點 | 缺點 |
|---|---|---|
| **A. 自己寫小程式（推薦）** | 監控 + 關機一次搞定，格式自己決定 | 要寫一點 C# |
| B. 直接用 LibreHardwareMonitor 的內建網頁伺服器 | 零程式碼就有完整感測器數據（JSON） | 不能關機；JSON 結構很深、比較難解析 |

方案 B 適合想先看到監控畫面的時候。方案 A 是最後的形態。

### 5.2 方案 A：.NET 小程式

- .NET Worker Service，註冊成 Windows 服務（開機自動執行、不需要登入）。
- 指標來源：Performance Counters（CPU、RAM、硬碟、網路）、NVML（NVIDIA GPU）、LibreHardwareMonitorLib（溫度，需要系統管理員權限，可以之後再加）。
- 發佈成單一執行檔，用一支 PowerShell 腳本安裝服務並開防火牆（只允許區網連線，設定檔選「私人」）。
- 每 5 秒對區網廣播一個 UDP 公告封包 `{ "mac": "...", "port": 47800, "hostname": "..." }`，讓手機用 MAC 認出主機（見 §4.4）。

**API（只有四個）**

| Method | Path | 說明 |
|---|---|---|
| GET | `/health` | 有回應就代表已開機 |
| GET | `/metrics` | 監控快照 |
| POST | `/power/shutdown` | 10 秒後關機 |
| POST | `/power/restart` | 10 秒後重啟 |

請求帶一個固定的 Token（`X-Token` header），在手機設定頁輸入一次即可。只在區網內使用，用 HTTP 就可以。

**`/metrics` 範例**

```json
{
  "cpu":  { "usage": 23.5, "tempC": 52.0 },
  "mem":  { "usedMB": 14200, "totalMB": 32768 },
  "gpu":  { "name": "RTX 4070", "usage": 8.0, "tempC": 41.0 },
  "disk": [{ "name": "C:", "usedGB": 410, "totalGB": 1000 }],
  "net":  { "rxKBps": 120, "txKBps": 8 },
  "uptimeSec": 3600
}
```

拿不到的欄位回 `null`，手機端就不顯示那一格。日後的 Linux 版 Agent 也用同一份格式。

---

## 6. 多台機器（Phase 3）

- 設定頁可以新增多台主機（名稱、MAC、Token），IP 一樣由 MAC 自動找出。
- 主畫面左右滑動切換主機，或做成格狀：每格一顆開機鍵 + 狀態燈，點進去看監控。
- Linux 主機的 Agent：讀 `/proc`、`/sys`，關機用 `systemctl poweroff`。
- 設定資料從 Phase 1 就存成清單（`List<Host>`），之後不用改格式。

---

## 7. 開發階段

| 階段 | 內容 | 預估 |
|---|---|---|
| **Phase 0** | 主機 WOL 設定，用現成 App 驗證 | 半天 |
| **Phase 1** | 手機 App：設定頁、大開機鍵、TCP 判斷開機、全螢幕常亮、設為桌面 | 2–3 天 |
| **Phase 2** | Windows Agent + 監控儀表板 + 長按關機／重啟 | 3–5 天 |
| **Phase 3** | 多台機器、Linux Agent | 視需求 |

**Phase 1 完成條件**
- 手機重開後自動進入 App。
- 主機關機時按下按鈕，10 秒內通電，畫面自動從「開機中」變成「已開機」。

**Phase 2 完成條件**
- 儀表板每 1–2 秒更新。
- 長按關機，主機 10 秒後關機，手機畫面回到開機鍵。

---

## 8. 附註：停電之後

很多主機板在**斷電後**，網卡不會進入可喚醒狀態，要先手動開機一次 WOL 才會恢復。可以在 BIOS 開啟 `Restore on AC Power Loss`，讓主機復電後自己開機。

如果之後想要不受 WOL 限制的實體備援，可以用 ESP32 接主機板的前面板開機針腳，跟原本的按鈕並聯，不用拆機換開關。手機 App 改成呼叫 ESP32 就行。
