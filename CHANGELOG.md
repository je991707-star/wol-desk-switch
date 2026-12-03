# Changelog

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
