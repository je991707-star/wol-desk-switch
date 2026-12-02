# WOL 開機鍵（Android App）

專為閒置 Android 7.x 手機（如 InFocus A3）設計的桌上型 Wake-on-LAN 開關機 App。

- **最低系統版本**：Android 7.0（`minSdk = 24`）
- **介面**：淺暖灰白 HTML + CSS（WebView 本地載入，掩蓋老舊 LCD 亮點）
- **核心功能**：
  - 單一大按鈕操作：「開機」「開機中…」「已開機（長按關機）」「關機中…」
  - 主畫面右上角直接點擊「設定」進入設定頁
  - 設定頁內建離線 QR Code 掃描（掃描 Windows GUI 畫面自動填入 API Key 與 MAC）
  - WOL Magic Packet 廣播（UDP port 9 / 7 + `WifiManager.MulticastLock`）
  - 主動輪詢 Windows Agent `GET http://<ip>:47800/health`（每 5 秒、逾時 2 秒）
  - 長按 2 秒 + 確認對話框送出 `POST http://<ip>:47800/power/shutdown`（帶 `X-API-Key`、逾時 3 秒）
  - 支援「固定 IP」或自動查 `/proc/net/arp`（先讀表、找不到才掃描、60 秒節流）
  - 全螢幕沉浸模式與 `FLAG_KEEP_SCREEN_ON`

---

## 1. 編譯與執行單元測試

在 `android/` 目錄下執行：

```powershell
# 若系統尚未將 Java 加入 PATH，可指定 Android Studio 內建 JBR
$env:JAVA_HOME = "C:\Program Files\Android\Android Studio\jbr"

# 執行 JVM 單元測試
.\gradlew.bat testDebugUnitTest

# 編譯 Debug APK
.\gradlew.bat assembleDebug
```

編譯完成後 APK 位於：

```text
android/app/build/outputs/apk/debug/app-debug.apk
```

---

## 2. 使用 adb 安裝到手機

1. 在 InFocus A3 開啟「設定 → 開發人員選項 → USB 偵錯」。
2. 用 USB 線連接電腦，確認裝置已連線：

```powershell
adb devices
```

3. 安裝（或覆蓋更新）APK：

```powershell
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

---

## 3. 設定方式與配對

1. 點擊主畫面右上角 **「設定」** 按鈕進入設定頁。
2. 在 Windows 開啟 `WolAgentGui.exe`（位於 `C:\Program Files\WolAgent\WolAgentGui.exe` 或 `agent-gui\publish\WolAgentGui.exe`）。
3. 在手機設定頁點擊 API Key 旁的 **「掃描 QR」**（首次使用請允許相機權限），對準 Windows 視窗上的 QR Code，即可自動填入 **API Key** 與 **MAC 位址**，最後按下 **「儲存」**。
4. 其餘欄位說明：
   - **固定 IP（選填）**：若有填寫將直接連向此 IP，不做 ARP 掃描；留空則由快取 IP 與 `/proc/net/arp` 自動解析。
   - **廣播位址（選填）**：留空會從目前 Wi-Fi DHCP 自動推算。
   - **開機逾時（秒）**：預設 120 秒。
5. 設定頁頂端即時顯示「目前解析 IP」與「最後 `/health` 結果」，方便在實機上除錯。
