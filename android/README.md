# Rouse（Android App）

專為閒置 Android 7.x 手機（如 InFocus A3）設計的桌上型 Wake-on-LAN 開關機與即時效能監控 App，支援多台主機管理。

- **應用程式 ID**：`com.wol.rouse`
- **最低系統版本**：Android 7.0（`minSdk = 24`）
- **介面**：暖紙白（`#EFEDE7`）離線直向 HTML + 純 Flexbox CSS + ES5 JS + Inline SVG（WebView 本地載入，相容 Chrome 51，零外部依賴）
- **核心功能**：
  - 首頁一律顯示主機列表（2 欄正方形面板，單台顯示於左上第一格），點擊進入主機詳情；2 台以上可由頁首切換主機
  - 離線／開機中／等待登入／關機中顯示對應電源鍵與進度環，主機在線（`ONLINE`）且前景時顯示 CPU／GPU 20 格分段長條與即時數據，底部為 2 秒長按關機鍵
  - 詳情頁每 2 秒、列表頁每 5 秒對 `ONLINE` 主機抓取 `GET http://<ip>:47800/metrics`（帶 `X-API-Key`）；離開前景或進入設定／新增頁立即停止輪詢
  - 新增主機與主機設定頁內建離線 QR Code 掃描（自動填入 API Key、MAC 與主機名稱；重複 MAC 自動更新既有主機）、固定 IP 與 ARP 解析診斷資訊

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
android/app/build/outputs/apk/debug/rouse-0.0.0-prealpha-debug.apk
```

---

## 2. 使用 adb 安裝到手機

```powershell
adb devices
adb install -r android/app/build/outputs/apk/debug/rouse-0.0.0-prealpha-debug.apk
```

---

## 3. 設定與配對

1. 在 Windows 端啟動 **Rouse Host**，於系統匣右鍵點選 **「顯示配對 QR Code」**（或開啟 `http://127.0.0.1:47802/pair`）。
2. 在手機開啟 **Rouse**，點選右上角 **「＋」**（新增主機）→ 點選 **「掃描 QR Code」**。
3. 對準電腦螢幕上的 QR Code，自動填入 **主機名稱**、**MAC 位址** 與 **API Key** 後按 **「新增」** 即可完成配對。
