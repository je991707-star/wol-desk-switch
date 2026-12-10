# Rouse

將閒置的 Android 手機（Android 7.0 以上）作為 Windows 與 Linux（x64）主機的桌上型 Wake-on-LAN 開關機按鈕與即時效能監控終端，僅在區網內運作。

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26.0-00ADD8.svg)](agent/go.mod)
[![Kotlin](https://img.shields.io/badge/Kotlin-2.4.21-7F52FF.svg)](android/gradle/libs.versions.toml)
[![Android](https://img.shields.io/badge/Android-API%2024%2B-3DDC84.svg)](android/app/build.gradle.kts)
[![Platform](https://img.shields.io/badge/Host-Windows%20%7C%20Linux%20x64-555555.svg)](agent/README.md)
<!-- TODO: 請補充 CI Build Status / GitHub Release / Code Coverage 等徽章 -->

> 目前版本處於 Pre-alpha 階段（`v0.0.0-prealpha2`），架構與介面仍可能調整。

---

## 功能特色

### Android App（Rouse）
- **多主機管理**：支援同時管理多台 Windows 與 Linux 主機，每台主機具備獨立狀態機與輪詢週期；首頁以兩欄面板呈現各主機狀態與 CPU 使用率，僅已開機（`ONLINE`）主機可點擊進入詳情，關機主機可直接點右上電源鍵喚醒。
- **冷啟動立即連線與 Wi-Fi 狀態偵測**：開啟 App 時立即探測所有主機（無 5 秒等待），支援首頁手動重新整理（繞過 60 秒 ARP 冷卻）與多主機序列化 ARP 掃描；未連線 Wi-Fi 時顯示提示卡片，連回 Wi-Fi 後自動立即重探。
- **五狀態電源控制**：依 `/health` 與 ICMPv4 ping 判斷 `OFF`、`BOOTING`、`WAITING_LOGIN`（Windows 登入畫面）、`ONLINE`、`SHUTTING_DOWN`，開機發送 UDP port 9 / 7 Magic Packet，關機採 2 秒長按加底部確認防誤觸。
- **前景即時效能監控**：主機在線且 App 在前景時，詳情頁每 2 秒（列表頁每 5 秒）輪詢 `/metrics`，顯示 CPU、GPU、記憶體、顯示記憶體、固定磁碟、網路下載／上傳速率與開機時間；離開前景立即停止輪詢。
- **HTTPS 憑證指紋釘選**：每台主機獨立以 `PinnedCertTrustManager` 驗證憑證 DER SHA-256 指紋與 TLS 1.2+，不信任系統 CA、不退回 HTTP；憑證變更或 API Key 失效（HTTP 401）時持續提示並停止認證請求，須重新掃描 QR Code 恢復。
- **低階舊機相容**：採全離線本地 WebView（純 Flexbox CSS + ES5 JS + Inline SVG，相容 Android 7.0 Chrome 51，零外部 CDN），內建離線 ZXing QR Code 掃描與固定 IP／`/proc/net/arp` IP 解析。

### 主機端程式（Rouse Host，Windows & Linux x64）
- **純被動 HTTPS / HTTP API**：以 Go 編譯為單一執行檔，不發送任何 UDP 廣播、多播或 mDNS 探索封包、不安裝核心驅動。首次啟動自動產生 10 年期 ECDSA P-256 自簽憑證並開啟 HTTPS `0.0.0.0:47801`（TLS 1.2+）；向後相容 HTTP `0.0.0.0:47800` 可透過 `allow_http` 關閉。
- **金鑰與憑證熱輪換**：本機配對頁僅監聽 `127.0.0.1:47802`（不開防火牆），提供 v2 QR Code（含 `cert_sha256`）、API Key 與 HTTPS 憑證手動重新產生（暫存檔原子取代並透過 `KeyStore`／`tls.Config.GetCertificate` 不重啟即時生效）。
- **Windows 版特色**：單一行程系統匣常駐、`PROTECTED_DACL` 保護私鑰、DXGI／PDH／NVML GPU 監控、13 項 WOL 與防火牆檢查（9 項支援 UAC 一鍵修正），以及 Inno Setup 6 繁體中文安裝檔（含舊版原地升級與僅限私人網路防火牆規則）。
- **Linux x64 版特色**：`CGO_ENABLED=0` 零相依靜態執行檔，跨 Debian／Ubuntu／Fedora／Arch／openSUSE 通用；自動偵測 **Headless `systemd` 系統服務**（專屬低權限 `rouse` 帳號＋Polkit 最小權限關機規則）與 **桌面系統匣模式**（`~/.config/autostart/rouse-host.desktop`）；支援終端機配對（`--pair-qr`）、終端設定檢查（`--check`）、`ethtool` WOL 跨重開機持久化修正、實體磁碟過濾（排除 Snap／Docker／tmpfs），以及 **NVIDIA**（`nvidia-smi`）與 **AMD**（`/sys/class/drm` sysfs）GPU 監控。

---

## 安裝步驟

### 方式一：下載預建置檔案（建議）

前往 [GitHub Releases](https://github.com/je991707-star/wol-desk-switch/releases) 下載最新版本與 `SHA256SUMS.txt`：

1. **Windows 主機端（Windows 10 / 11 64-bit，需有線乙太網路）**
   - 執行 `RouseHost-Setup-0.0.0-prealpha2.exe`（需系統管理員權限）。
   - 安裝程式會部署至 `C:\Program Files\Rouse\`、初始化設定與自簽憑證，並建立僅限「私人網路」的防火牆規則（`Rouse Host (TCP 47800)`、`Rouse Host (TCP 47801)`、`Rouse Host (ICMPv4 Echo)`）。

2. **Linux x64 主機端（Headless 伺服器或桌面皆支援，需有線乙太網路）**
   - **Debian / Ubuntu / Mint（`.deb`，下載 → 安裝並啟動 systemd 服務 → 印出配對 QR Code）**：
     ```bash
     curl -fLO https://github.com/je991707-star/wol-desk-switch/releases/download/v0.0.0-prealpha2/rouse-host_0.0.0-prealpha2_amd64.deb && sudo apt install -y ./rouse-host_0.0.0-prealpha2_amd64.deb && sudo rouse-host --pair-qr
     ```
   - **其他 x64 發行版（Fedora / Arch / openSUSE 等，`.tar.gz`）**：
     ```bash
     curl -fLO https://github.com/je991707-star/wol-desk-switch/releases/download/v0.0.0-prealpha2/rouse-host-0.0.0-prealpha2-linux-amd64.tar.gz && tar -xzf rouse-host-0.0.0-prealpha2-linux-amd64.tar.gz && sudo ./rouse-host-0.0.0-prealpha2-linux-amd64/install.sh
     ```
     （預設為 `systemd` 系統服務；桌面使用者模式可改執行 `./install.sh --mode=desktop`，兩者皆安裝可加 `--mode=both`。）

3. **Android 手機端（Android 7.0 / API 24 以上）**
   - 直接於手機安裝 `rouse-0.0.0-prealpha2-debug.apk`，或透過 ADB 安裝：
     ```powershell
     adb devices
     adb install -r rouse-0.0.0-prealpha2-debug.apk
     ```

### 方式二：從原始碼建置

前置需求：Go 1.26+、Python 3（Linux `.deb`／`.tar.gz` 打包）、Inno Setup 6（Windows 安裝檔）、JDK 17 / Android SDK（Android App）。

**執行 Go 單元測試與建置主機端套件（Windows PowerShell）：**

```powershell
# Go 單元測試
cd agent
go test -count=1 ./...
cd ..

# 建置 Windows 安裝檔：dist/RouseHost-Setup-<版本>.exe
powershell -ExecutionPolicy Bypass -File ".\agent\installer\build-installer.ps1"

# 跨平台靜態建置 Linux x64 套件：dist/rouse-host_<版本>_amd64.deb 與 .tar.gz
powershell -ExecutionPolicy Bypass -File ".\agent\installer\linux\build-linux.ps1"
```

**建置 Android Debug APK：**

```powershell
cd android
.\gradlew.bat testDebugUnitTest
.\gradlew.bat assembleDebug
```

建置產物位於 `dist/` 與 `android/app/build/outputs/apk/debug/rouse-<版本>-debug.apk`。

---

## 使用範例

### 1. 初次配對與設定檢查

- **Windows 主機**：於系統匣圖示按右鍵選擇「顯示配對 QR Code」開啟 `http://127.0.0.1:47802/pair`，右側「WOL 檢查」可一鍵修正 Windows 與網卡設定。
- **Linux 無頭主機（SSH）**：
  ```bash
  # 在終端機顯示配對 QR Code（手機直接掃描螢幕即可）
  sudo rouse-host --pair-qr

  # 在終端機檢查設定、服務狀態、ethtool WOL、防火牆與 Polkit 關機權限
  sudo rouse-host --check

  # 一鍵啟用並跨重開機持久化網卡 WOL（需已安裝 ethtool）
  sudo rouse-host --fix wol_magic
  ```
- **Android 手機**：開啟 **Rouse** → 點選右上角 `+` →「掃描 QR Code」，掃描主機端 QR Code 後按「新增」即啟用 HTTPS 憑證指紋釘選連線。

### 2. 驗證主機端 CLI 子指令與 API

```powershell
# Windows 查看版本、手動換 API Key 或換 HTTPS 憑證
& "C:\Program Files\Rouse\rouse-host.exe" --version
& "C:\Program Files\Rouse\rouse-host.exe" --regen-key
& "C:\Program Files\Rouse\rouse-host.exe" --regen-cert
```

```bash
# Linux 查看版本、服務狀態、手動換 API Key 或換 HTTPS 憑證
rouse-host --version
systemctl status rouse-host
sudo rouse-host --regen-key
sudo rouse-host --regen-cert

# 本機測試健康檢查與監控 API（HTTPS 為自簽憑證，測試以 -k 跳過系統 CA 驗證）
curl -k https://127.0.0.1:47801/health
curl -k -H "X-API-Key: <your-api-key>" https://127.0.0.1:47801/metrics
```

---

## 環境變數設定

執行期**不需要**設定任何環境變數；以下皆為可選覆寫項目：

| 變數名稱 | 適用階段／平台 | 說明 |
|---|---|---|
| `JAVA_HOME` | Android Gradle 建置 | 若系統 PATH 未包含 JDK 17，可指向 Android Studio 內建 JBR（例如 `C:\Program Files\Android\Android Studio\jbr`） |
| `ROUSE_CONFIG_PATH` | Linux 執行期（選填） | 覆寫 `config.json` 路徑（亦可透過 `--config <path>` 指定） |
| `ROUSE_LOG_DIR` | Linux 執行期（選填） | 覆寫日誌輸出目錄 |

### 主機端設定檔與檔案路徑

`config.json` 首次啟動或安裝時自動建立：

```json
{
  "apiKey": "<auto-generated>",
  "mac": "",
  "port": 47800,
  "allow_http": true
}
```

| 欄位 | 說明 |
|---|---|
| `apiKey` | 供 `X-API-Key` 標頭驗證使用的金鑰，由 `crypto/rand` 自動產生 |
| `mac` | 選填；留空時自動偵測對外有線網卡 MAC，填入則手動覆寫 |
| `port` | 向後相容 HTTP 監聽埠，預設 `47800`（HTTPS 固定使用 `47801`，本機配對頁固定使用 `127.0.0.1:47802`） |
| `allow_http` | 是否開啟向後相容 HTTP `47800`，預設 `true`；改為 `false` 後僅開啟 HTTPS `47801` |

| 平台／模式 | 設定與憑證路徑（`config.json`、`server.crt`、`server.key`） | 日誌路徑 |
|---|---|---|
| Windows | `C:\ProgramData\Rouse\` | `%LOCALAPPDATA%\Rouse\logs\rouse-host.log` |
| Linux 系統服務（`systemd`） | `/etc/rouse-host/`（私鑰 `0600`，owner `rouse:rouse`） | `/var/log/rouse-host/rouse-host.log`（同步輸出 `journald`） |
| Linux 桌面使用者模式 | `~/.config/rouse-host/` | `~/.local/share/rouse-host/logs/rouse-host.log` |

<!-- TODO: 請補充 macOS 實際支援後的設定檔與日誌路徑驗證說明 -->

---

## 貢獻指南

歡迎透過 Issue 回報問題或提交 Pull Request。提交變更前請確認以下項目：

1. 先閱讀 [Readme_Architecture.md](Readme_Architecture.md) 與 [docs/architecture.md](docs/architecture.md) 了解專案結構與通訊規範。
2. 遵守安全與相容性邊界：
   - Rouse 主機連線一律使用憑證 SHA-256 指紋釘選，不可信任系統 CA、不可退回 HTTP。
   - Rouse Host 維持純被動架構，不主動發送區網探索或廣播封包。
   - Android WebView 介面維持純 Flexbox CSS 與 ES5 語法，確保相容 Android 7.0（Chrome 51）且無外部資源依賴。
3. 變更後請確認測試與建置全數通過：
   - Go：`cd agent && go test -count=1 ./...`
   - Android：`cd android && .\gradlew.bat testDebugUnitTest assembleDebug`
4. 請勿在 commit 中提交真實 MAC 位址、區網 IP、主機名稱、API Key 或 `.crt`／`.key`／`.pem` 檔案。

<!-- TODO: 請補充 Issue 範本、PR 審查流程或分支命名規範 -->

---

## 授權

本專案採用 [MIT License](LICENSE) 授權。

---

## 致謝

本專案使用以下開源套件與資源：

- [fyne.io/systray](https://github.com/fyne-io/systray) — 跨平台系統匣支援
- [gopsutil](https://github.com/shirou/gopsutil) — 系統效能指標擷取
- [go-qrcode](https://github.com/skip2/go-qrcode) — 離線 QR Code 產生
- [lumberjack](https://github.com/natefinch/lumberjack) — 日誌輪替管理
- [zxing-android-embedded](https://github.com/journeyapps/zxing-android-embedded) — Android 離線 QR Code 掃描
- [Inno Setup](https://jrsoftware.org/isinfo.php) 與 [jrsoftware/issrc](https://github.com/jrsoftware/issrc) — Windows 安裝封裝與繁體中文語系檔

<!-- TODO: 請補充其他欲致謝的個人、專案或參考資料 -->
