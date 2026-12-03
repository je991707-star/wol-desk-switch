# WOL 開機鍵（Android App）

專為閒置 Android 7.x 手機（如 InFocus A3）設計的桌上型 Wake-on-LAN 開關機與即時效能監控 App。

- **最低系統版本**：Android 7.0（`minSdk = 24`）
- **介面**：淺暖灰白 HTML + 純 Flexbox CSS + ES5 JS + 原生 Canvas 2D（WebView 本地載入，掩蓋老舊 LCD 亮點）
- **核心功能**：
  - 離線／開機中／關機中顯示單一大按鈕：「開機」「開機中…」「關機中…」
  - 主機在線（`ONLINE`）且 App 在前景時，每 2 秒抓取 `GET http://<ip>:47800/metrics`（帶 `X-API-Key`，逾時 2 秒）顯示即時效能監控（CPU／GPU 百分比與 60 筆折線圖、記憶體、顯示記憶體、GPU 溫度、各固定磁碟、網路下載／上傳、開機時間），直向與橫向皆免捲動
  - 頂部保留縮小版「長按關機」（長按 2 秒 + 確認對話框）與「設定」按鈕
  - 離開 `ONLINE` 或 App 切至背景（`onStop`）立即停止抓取 `/metrics`；`/metrics` 失敗不影響開關機狀態機
  - 設定頁內建離線 QR Code 掃描（自動填入 API Key 與 MAC）、固定 IP 與 `/proc/net/arp` 解析除錯資訊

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

```powershell
adb devices
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

---

## 3. 設定與配對

1. 點擊主畫面右上角 **「設定」** 按鈕進入設定頁。
2. 在 Windows 開啟 `WolAgentGui.exe`（位於 `C:\Program Files\WolAgent\WolAgentGui.exe`）。
3. 在手機設定頁點 API Key 旁的 **「掃描 QR」** 對準 QR Code，自動填入 **API Key** 與 **MAC 位址** 後按 **「儲存」**。
4. 主機在線後即自動切換為效能監控畫面；直放與橫放手機皆會自動排版且不需捲動。
