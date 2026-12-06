# Rouse（桌上開機鍵＋即時效能監控）

把一台閒置的 Android 手機放在桌上，作為 Windows 桌機的專用 Wake-on-LAN 開關機按鈕與即時效能監控儀表板。

> **⚠️ Pre-alpha：功能尚未穩定，可能隨時變更**

---

## 介面預覽（範例假資料）

| Android 監控儀表板（直向） | Windows 本機配對與 WOL 檢查頁 |
|---|---|
| ![Android 監控儀表板](docs/design/compare/主畫面（直向%20—%20監控儀表板）.png) | ![Windows 配對與 WOL 檢查頁](docs/design/compare-windows/WolAgent（1280×800%20—%20全部通過）.png) |

---

## 系統組成與運作方式

```text
┌──────────────────────────┐  關機中：按鈕 → UDP 廣播 Magic Packet (9 / 7)  ┌─────────────────────────────┐
│ Android 手機 App         │ ──────────────────────────────────────────────▶ │ Windows 主機 (Rouse Host)    │
│ Rouse 離線 WebView       │                                                 │ Go 單一行程系統匣常駐程式     │
│                          │  每 5 秒 GET /health (HTTPS 47801 / HTTP 47800) │ 0.0.0.0:47801（HTTPS TLS1.2） │
│  OFF / BOOTING /         │ ◀─────────────────────────────────────────────▶ │ 0.0.0.0:47800（HTTP 相容）    │
│  WAITING_LOGIN / ONLINE /│  ONLINE 前景每 2 秒 GET /metrics (X-API-Key)    │   /health /metrics /power/*  │
│  SHUTTING_DOWN           │  長按關機 → POST /power/shutdown                │ 127.0.0.1:47802（僅限本機）   │
└──────────────────────────┘                                                 │   /pair /qr.png /diagnostics │
                                                                             └─────────────────────────────┘
```

- **Android App（`android/`）**：Rouse 全螢幕常亮離線 WebView 介面（相容 Android 7.0 內建 WebView），支援多台主機管理、每主機獨立 HTTPS 憑證 SHA-256 指紋釘選（不信任系統 CA、不退回 HTTP）、關機與等待登入時為圓形電源鍵，開機且前景時切換為 CPU／GPU／記憶體／顯示記憶體／磁碟／網路即時儀表板與 2 秒長按關機鍵，並支援離線掃描 v2 QR Code 配對。
- **Windows 主機端（`agent/`，Rouse Host）**：以 Go 撰寫的單一行程系統匣常駐程式（純被動 HTTPS／HTTP API，不發送任何 UDP 廣播或 mDNS 探索封包、不安裝核心驅動），首次啟動自動產生 10 年期 ECDSA P-256 自簽憑證並保護私鑰 ACL，提供區網監控與關機 API、本機配對 QR Code 頁面（支援手動重新產生 API Key 與憑證）與 Windows WOL 設定檢查工具。

---

## 系統需求

- **手機端**：Android 7.0（API 24）以上，連線至與主機相同的區網 Wi-Fi（路由器勿開啟 AP／用戶端隔離）。
- **主機端**：Windows 10 / 11（64-bit）。
- **網路**：主機需使用**有線乙太網路**連線。
- **主機板**：BIOS 需支援並開啟 Wake-on-LAN。

---

## 安裝方式

請至本專案的 [GitHub Releases](https://github.com/je991707-star/wol-desk-switch/releases) 下載最新版本檔案（建議下載 `SHA256SUMS.txt` 核對雜湊值）：

1. **Windows 主機端（Rouse Host）**：
   - 下載並執行 **`RouseHost-Setup-<版本>.exe`**（繁體中文安裝精靈，需系統管理員權限）。
   - 安裝程式會自動安裝至 `C:\Program Files\Rouse\`、產生或從舊版遷移 `C:\ProgramData\Rouse\config.json`（保留 API Key）與自簽 HTTPS 憑證（升級不覆寫）、建立僅限「私人網路」的 `Rouse Host (TCP 47800)`、`Rouse Host (TCP 47801)` 與 `Rouse Host (ICMPv4 Echo)` 防火牆規則、設定開機自動啟動，並於首次安裝完成後自動開啟本機配對頁面 `http://127.0.0.1:47802/pair`。
2. **Android 手機端（Rouse）**：
   - 下載 **`rouse-<版本>-debug.apk`** 並安裝至手機（需允許安裝未知來源應用程式）。
   - 開啟 App → 點選右上角「＋」→ 點選「掃描 QR Code」，掃描 Windows 瀏覽器上的配對 QR Code 後按「新增」即可啟用 HTTPS 指紋釘選連線。

---

## WOL 前置設定重點

Wake-on-LAN 需要主機板 BIOS 與 Windows 網卡設定同時就緒：

1. **主機板 BIOS（需手動進入設定）**：
   - 開啟 Wake on LAN / `Power On By PCI-E`（各廠牌名稱略有不同）。
   - 關閉 `ErP` / `ErP Ready` / `Deep Sleep`（避免關機後切斷網卡待機供電）。
2. **Windows 與有線網卡設定**：
   - 關閉 Windows「快速啟動」（Fast Startup）。
   - 網卡電源管理勾選「允許此裝置喚醒電腦」與「只允許 Magic 封包喚醒電腦」。
   - 網卡進階屬性啟用 `Wake on Magic Packet`（與關機喚醒選項如 `Shutdown Wake-On-Lan`／`PME`）、停用節能乙太網路（EEE／Green Ethernet）。
   - Windows 目前網路設定檔設為「私人網路」，以讓 Rouse Host 防火牆規則生效。
3. **內建「WOL 檢查」工具**：
   - Windows 版 Rouse Host 已於本機兩欄式配對頁面右側（`http://127.0.0.1:47802/pair#diagnostics`，亦可從系統匣右鍵點選「WOL 檢查」）內建 13 項唯讀分組診斷（Windows 電源／網路卡／網路〔含 HTTPS port 47801 防火牆規則〕／硬體），全通過組自動收合、異常組自動展開，啟動時會檢查一次並在系統匣提示異常項數。
   - 針對可自動調整的 Windows／網卡／網路設定檔／防火牆項目（共 9 項），頁面提供「修正」與「全部修正」按鈕，點擊後會透過 Windows UAC 單次提權完成修正。

---

## 已知限制

- **筆電喚醒限制**：多數筆記型電腦因硬體與電源設計，可能僅支援從睡眠（S3）喚醒，無法從完全關機（S5）透過 WOL 開機。
- **登入畫面狀態**：Rouse Host 為登入後執行的系統匣程式；主機開機後停留在 Windows 登入畫面時，手機會透過 ICMPv4 ping 顯示「等待登入」，登入 Windows 後才可進行效能監控與遠端關機。
- **作業系統支援**：目前僅完整支援 Windows 10 / 11（Go 專案已預留 macOS／Linux 跨平台介面與編譯結構）。
- **Android Debug 簽章**：預發布版 APK 為 debug 簽章，僅供測試安裝使用。
- **Windows SmartScreen 警告**：安裝檔尚未進行商業程式碼簽章，下載執行時 Windows Defender SmartScreen 可能會出現未辨識發行者警告。

---

## 從原始碼建置

- Android App 建置、單元測試與 ADB 安裝說明：請參閱 [android/README.md](android/README.md)
- Windows 主機端（Go，Rouse Host）編譯、跨平台驗證與 Inno Setup 安裝檔建置說明：請參閱 [agent/README.md](agent/README.md)

---

## 授權條款

本專案採用 [MIT License](LICENSE) 授權。
