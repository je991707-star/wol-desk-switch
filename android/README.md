# WOL 開機鍵（Android App）

專為閒置 Android 7.x 手機（如 InFocus A3）設計的桌上型 Wake-on-LAN 開關機 App。

- **最低系統版本**：Android 7.0（`minSdk = 24`）
- **架構**：Kotlin + Jetpack Compose + Lifecycle/ViewModel + Coroutines + DataStore + kotlinx.serialization
- **核心功能**：
  - 單一大按鈕操作：「開機」「開機中…」「已開機（長按關機）」「關機中…」
  - WOL Magic Packet 廣播（UDP port 9 / 7 + `WifiManager.MulticastLock`）
  - 主動輪詢 Windows Agent `GET http://<ip>:47800/health`（每 5 秒、逾時 2 秒）
  - 長按 2 秒 + 確認對話框送出 `POST http://<ip>:47800/power/shutdown`（帶 `X-Token`、逾時 3 秒）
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

## 3. 設定方式與除錯

1. **進入設定頁**：長按主畫面右上角 **2 秒**（未設定 MAC 時主畫面也會顯示「前往設定」按鈕）。
2. 設定欄位說明：
   - **主機名稱**：顯示於主畫面與關機確認對話框。
   - **MAC 位址**：Windows 實體乙太網卡 MAC（支援 `:` 或 `-`，自動補齊前導 0 並轉大寫）。
   - **固定 IP（選填）**：若有填寫將直接連向此 IP，不做 ARP 掃描；留空則由快取 IP 與 `/proc/net/arp` 自動解析。
   - **Agent Token**：填入 `agent/install.ps1` 安裝 Windows 服務時顯示的 Token（用於關機驗證）。
   - **廣播位址（選填）**：留空會從目前 Wi-Fi DHCP 自動推算。
   - **開機逾時（秒）**：預設 120 秒。
3. **連線診斷資訊**：設定頁頂端即時顯示「目前解析到的 IP」與「最後一次 `/health` 結果」，方便在實機上確認 ARP 解析、防火牆與 MAC 比對狀況。
4. 建議在 InFocus A3 同時設定：
   - **開發人員選項 → 充電時保持螢幕開啟**：開啟
   - **Wi-Fi 進階設定 → 休眠時保持 Wi-Fi 連線**：永遠
   - **省電／自動啟動管理**：將「WOL 開機鍵」加入白名單
