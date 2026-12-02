# WOL 開機鍵（Android App — Phase 1）

專為閒置 Android 7.x 手機（如 InFocus A3）設計的桌上型 Wake-on-LAN 開機鍵 App。

- **最低系統版本**：Android 7.0（`minSdk = 24`）
- **架構**：Kotlin + Jetpack Compose + Lifecycle/ViewModel + Coroutines + DataStore + kotlinx.serialization
- **核心功能**：Magic Packet 廣播（UDP 9 / 7 + `MulticastLock`）、子網掃描 + `/proc/net/arp` MAC 反查 IP、TCP 探測狀態機（`OFF` / `BOOTING` / `ONLINE`）、全螢幕常亮與亮度自動控制、HOME 桌面模式。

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
2. 用 USB 線連接電腦，確認手機已辨識（手機彈出授權提示時點「確定」）：

```powershell
adb devices
```

3. 安裝（或覆蓋更新）APK：

```powershell
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

> 若電腦未將 `adb` 加入 PATH，完整路徑通常位於 `%LOCALAPPDATA%\Android\Sdk\platform-tools\adb.exe`。

---

## 3. 設為預設桌面（開機自動進入 App）

本 App 已在 `AndroidManifest.xml` 宣告為 `HOME` 啟動器。

### 方法 A：直接在手機上設定（推薦）
1. 安裝完成後按下手機的 **Home 鍵**。
2. 系統彈出「選取主畫面應用程式」視窗時，點選 **「WOL 開機鍵」**，再按 **「一律」**。
3. 若未彈出視窗，請進入：
   **設定 → 應用程式 → 右上角齒輪（設定應用程式）→ 主畫面應用程式 → 選擇「WOL 開機鍵」**。

### 方法 B：透過 adb 叫出桌面選擇器
```powershell
adb shell am start -a android.intent.action.MAIN -c android.intent.category.HOME
```
接著在手機畫面上選擇「WOL 開機鍵」→「一律」。

---

## 4. 如何退出並改回原本的桌面

設為預設桌面且啟用全螢幕沉浸模式後，返回鍵與 Home 鍵會留在 App 內避免誤觸。要改回原本的系統桌面，可用以下任一方式：

### 方法 A：在手機上改回（不需要接電腦）
1. **從螢幕最頂端往下滑**（沉浸模式下拉一次會顯示狀態列，再下拉展開通知列）。
2. 點選通知列右上角的 **齒輪（設定）** 圖示進入系統設定。
3. 進入 **應用程式 → 右上角齒輪（預設應用程式）→ 主畫面應用程式**（InLife UI 可能位於「設定 → 主螢幕」或「設定 → 應用程式 → 預設應用程式」）。
4. 選回原本的系統桌面（例如 **InLife UI / Launcher3**），再按 Home 鍵即可回到原本桌面。

### 方法 B：接上電腦用 adb 改回
- **直接開啟手機的「預設主畫面」設定頁**（最安全，不清除設定資料）：
  ```powershell
  adb shell am start -a android.settings.HOME_SETTINGS
  ```
  在手機上選回原本的系統桌面即可。

- **或是直接移除 App**（系統會自動切回原本桌面）：
  ```powershell
  adb uninstall com.wol.app
  ```

---

## 5. 初次設定與建議

1. **進入設定頁**：長按畫面右上角 **2 秒**（按住時會出現圓形進度圈，滿 2 秒震動後進入設定頁）。
   - 若尚未設定 MAC，主畫面也會顯示「前往設定」按鈕。
2. 填入主機名稱與 Windows 網卡 MAC（可用 `:` 或 `-` 分隔）。
3. 廣播位址預設由目前 Wi-Fi DHCP 自動推算，無特殊子網需求時留空即可。
4. 建議在 InFocus A3 上同時調整：
   - **開發人員選項 → 充電時保持螢幕開啟**：開啟
   - **Wi-Fi 進階設定 → 休眠時保持 Wi-Fi 連線**：永遠
   - **省電／自動啟動管理**：將「WOL 開機鍵」加入白名單
