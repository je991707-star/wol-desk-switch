# Changelog

## [v0.0.0-prealpha2] - 2026-12-06

第二個預發布版本，完成產品更名為 **Rouse / Rouse Host**、Android 多主機管理與直向介面改版、手動重新產生 API Key 與 401 失效恢復流程，以及手機與電腦端之間的 **HTTPS（TLS 1.2＋憑證指紋釘選）** 加密連線。

### 產品更名與升級相容
- 產品正式更名為 **Rouse**（Android App：`com.wol.rouse`、`rouse-0.0.0-prealpha2-debug.apk`）與 **Rouse Host**（Windows 執行檔：`rouse-host.exe`、安裝檔：`RouseHost-Setup-0.0.0-prealpha2.exe`）。
- Windows 設定與日誌路徑遷移至 `C:\ProgramData\Rouse\config.json` 與 `%LOCALAPPDATA%\Rouse\logs\`；沿用既有 Inno Setup `AppId` 支援從舊版 WolAgent 原地升級、自動保留 API Key 並清理舊版殘留。
- Android 因變更 `applicationId` 至 `com.wol.rouse`，需重新安裝並重新掃描配對。

### HTTPS 加密連線與憑證指紋釘選
- **Windows（Rouse Host）**：
  - 首次啟動自動產生 10 年期 ECDSA P-256 自簽憑證與私鑰（`C:\ProgramData\Rouse\server.crt`／`server.key`，升級不覆寫），並以 Windows `PROTECTED_DACL` 限縮私鑰 ACL 為 `SYSTEM`、`Administrators` 與執行使用者唯讀。
  - 新增 `0.0.0.0:47801` HTTPS 伺服器（`MinVersion: TLS 1.2`），與 HTTP `47800` 共用同一組 API handler；`config.json` 新增 `allow_http`（預設 `true`，保留舊配對相容性）。
  - 配對 QR Code 升級為 v2（新增 `v: 2` 與 `cert_sha256` 64 碼小寫 hex 指紋）；配對頁新增「重新產生憑證」按鈕與確認流程（不顯示憑證指紋），並新增 `rouse-host.exe --regen-cert` 子指令，換發後透過 `tls.Config.GetCertificate` 不重啟立即生效。
  - 安裝檔與「WOL 檢查」（擴充至 13 項，9 項可一鍵修正）新增僅限私人網路之 `Rouse Host (TCP 47801)` 防火牆規則。
- **Android（Rouse）**：
  - 每台主機獨立使用 `PinnedCertTrustManager`（僅比對憑證 DER SHA-256 指紋、不信任系統 CA、不設為全域預設）＋ `Tls12SocketFactory`（相容 Android 7 / API 24），並快取設定與排空串流以維持 Keep-Alive 重用連線。
  - 有 `cert_sha256` 的主機一律走 `https://<ip>:47801`、絕不退回 HTTP；遇到憑證指紋不符時持續顯示「主機憑證已變更，請重新掃描」錯誤卡片並停止 `/metrics` 與關機請求。
  - 尚未重新掃描的舊主機維持走 HTTP `47800`，並於主機設定頁顯示「建議重新掃描以啟用加密連線」。

### 手動重新產生 API Key 與 401 恢復
- Windows 配對頁與系統匣選單新增「重新產生 API Key」確認流程與 `rouse-host.exe --regen-key` 子指令，寫暫存檔原子取代 `config.json` 並即時生效（日誌不記錄 Key 本身）。
- Android 收到 HTTP `401` 時持續顯示跨兩欄「API Key 已失效，請重新掃描」錯誤卡片、立即停止 `/metrics` 與關機請求（`ping` 與 `/health` 照常），並於主機設定頁 API Key 下方新增「重新掃描 QR Code」；掃描同 MAC 主機自動更新 Key、名稱與憑證指紋而不重複新增。

### Android 多主機與直向介面改版
- 支援多台主機獨立狀態機、獨立 5 秒 ping→`/health` 輪詢、列表 5 秒／詳情 2 秒分流 `/metrics` 輪詢、主機列表 2 欄正方形面板與底部切換主機面板。
- 全面對齊 390×884 暖紙白設計稿並於 360×640（InFocus A3）等比例縮放，加入柔邊捲動淡出效果與相容 Android 7.0 Chrome 51 WebView 之純 Flexbox＋ES5 實作。

## [v0.0.0-prealpha] - 2026-12-03

第一個預發布版本，提供完整桌上型 WOL 開關機、即時效能監控、離線 QR Code 配對與 Windows WOL 設定檢查功能。

### Android App
- 採用 DeskPulse 暖紙白離線 WebView 介面（相容 Android 7.0 / API 24，免捲動直向／橫向版面）。
- 五狀態開關機狀態機：`OFF`、`BOOTING`（16 段進度環）、`WAITING_LOGIN`（ICMPv4 ping 偵測停在 Windows 登入畫面）、`ONLINE`、`SHUTTING_DOWN`。
- `ONLINE` 且前景時每 2 秒即時監控 CPU、GPU、記憶體、顯示記憶體、固定磁碟（已用比例長條與剩餘容量）、網路下載／上傳與開機時間。
- 2 秒長按關機防誤觸機制與底部確認面板。
- 內建離線 ZXing QR Code 配對掃描、API Key 遮蔽顯示／複製與可收合之連線診斷「進階選項」。
- 支援固定 IP、快取 IP 與 `/proc/net/arp` 自動解析（含 60 秒子網掃描節流）。

### Windows Agent（Go）
- 單一行程系統匣常駐程式（無黑窗），同時提供區網純被動 HTTP API（`0.0.0.0:47800`）與本機配對頁（`127.0.0.1:47802`）。
- 監控 API 按需取樣（30 秒無請求自動暫停）與 Windows DXGI／PDH／NVML GPU 監控。
- 系統匣電源圖示隨 Windows 深／淺工作列主題自動切換（綠燈執行中、紅燈錯誤），並於 Tooltip 顯示需檢查之 WOL 設定項數。
- 本機離線配對頁面支援四角角標 QR Code、API Key 遮蔽／顯示／複製、即時手機連線狀態（最後連線時間與 IP）。
- 內建「WOL 檢查」：一般使用者權限唯讀偵測 12 項 Windows WOL 與連線設定（不使用 PowerShell／cmd 子行程），並對 8 項可修正項目提供 UAC 提權一鍵修正（`--fix <id|all>`）。
- 提供 Inno Setup 6 繁體中文安裝檔 `WolAgent-Setup-0.0.0-prealpha.exe`，整合設定初始化、僅限私人網路防火牆規則、開機啟動與完整解除安裝流程。

### 更新（2026-12-04）
- 重做 Windows 本機配對頁面為兩欄式版面（左欄約 40%「配對」、右欄約 60%「手機連線」與「WOL 檢查」，1280×800 全部通過時免捲動；視窗寬度小於 900px 自動轉單欄堆疊）。
- 頁首整合狀態列與右側版本號顯示；「手機連線」精簡為單列狀態顯示。
- 「WOL 檢查」改為大字摘要列（含 5 秒內嵌修正回饋與橘底「全部修正」按鈕）與四組分類（`Windows 電源`、`網路卡`、`網路`、`硬體`，未列 ID 自動歸入 `其他`）：全通過組自動收合、異常組預設展開並支援手動切換，網卡資訊移至「網路卡」組展開首行顯示。
- 更新 `docs/design/compare-windows/` 之 1280×800 與 480×800 比較截圖。
