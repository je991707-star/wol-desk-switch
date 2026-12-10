#!/usr/bin/env bash
set -euo pipefail

# Universal x64 Linux installer for Rouse Host (Debian / Ubuntu / Fedora / Arch / openSUSE)
# Usage:
#   sudo ./install.sh                  # Default: headless systemd service (recommended for servers & desktops)
#   ./install.sh --mode=desktop        # User-level desktop tray mode (~/.local/bin + autostart)
#   sudo ./install.sh --mode=both      # Install binary & desktop menu + enable systemd headless service

MODE="service"
for arg in "$@"; do
  case "$arg" in
    --mode=service|--mode=desktop|--mode=both)
      MODE="${arg#--mode=}"
      ;;
    -h|--help)
      echo "用法：sudo ./install.sh [--mode=service|desktop|both]"
      exit 0
      ;;
    *)
      echo "未知參數：$arg" >&2
      exit 1
      ;;
  esac
done

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_SRC="$SCRIPT_DIR/rouse-host"

if [[ ! -f "$BIN_SRC" ]]; then
  echo "找不到 $BIN_SRC，請在解壓縮後的目錄中執行 install.sh" >&2
  exit 1
fi

install_desktop_user() {
  local bin_dir="$HOME/.local/bin"
  local app_dir="$HOME/.local/share/applications"
  local auto_dir="$HOME/.config/autostart"

  mkdir -p "$bin_dir" "$app_dir" "$auto_dir"
  install -m 0755 "$BIN_SRC" "$bin_dir/rouse-host"
  "$bin_dir/rouse-host" --init-config

  sed "s|^Exec=.*|Exec=$bin_dir/rouse-host|" "$SCRIPT_DIR/rouse-host.desktop" > "$app_dir/rouse-host.desktop"
  cp "$app_dir/rouse-host.desktop" "$auto_dir/rouse-host.desktop"

  echo "========================================"
  echo "  Rouse Host（桌面使用者模式）安裝完成"
  echo "========================================"
  echo "執行檔：$bin_dir/rouse-host"
  echo "啟動後可於系統匣右鍵開啟配對頁：http://127.0.0.1:47802/pair"
  echo ""
  "$bin_dir/rouse-host" --pair-qr || true
}

if [[ "$MODE" == "desktop" ]]; then
  install_desktop_user
  exit 0
fi

if [[ "$EUID" -ne 0 ]]; then
  echo "系統服務模式需要 root 權限，請使用：sudo ./install.sh --mode=$MODE" >&2
  exit 1
fi

# 1. Create dedicated unprivileged system user "rouse" if missing
if ! id -u rouse >/dev/null 2>&1; then
  useradd --system --no-create-home --shell /usr/sbin/nologin rouse 2>/dev/null \
    || useradd --system --no-create-home --shell /sbin/nologin rouse
fi

# Add rouse to video/render groups if present (for AMD sysfs / NVIDIA access)
for grp in video render; do
  if getent group "$grp" >/dev/null 2>&1; then
    usermod -aG "$grp" rouse 2>/dev/null || true
  fi
done

# 2. Stop existing service if upgrading
if command -v systemctl >/dev/null 2>&1 && systemctl is-active --quiet rouse-host.service 2>/dev/null; then
  systemctl stop rouse-host.service || true
fi

# 3. Install binary, desktop launcher, Polkit rule, and systemd service
install -m 0755 "$BIN_SRC" /usr/local/bin/rouse-host

mkdir -p /etc/rouse-host /var/log/rouse-host
chown -R rouse:rouse /etc/rouse-host /var/log/rouse-host
chmod 0750 /etc/rouse-host /var/log/rouse-host

# Initialize config.json & self-signed cert without overwriting existing ones
/usr/local/bin/rouse-host --init-config --config /etc/rouse-host/config.json
chown -R rouse:rouse /etc/rouse-host
chmod 0640 /etc/rouse-host/config.json
chmod 0644 /etc/rouse-host/server.crt
chmod 0600 /etc/rouse-host/server.key

if [[ -d /etc/polkit-1/rules.d ]]; then
  install -m 0644 "$SCRIPT_DIR/50-rouse-host.rules" /etc/polkit-1/rules.d/50-rouse-host.rules
fi

if [[ "$MODE" == "both" ]] && [[ -d /usr/share/applications ]]; then
  sed "s|^Exec=.*|Exec=/usr/local/bin/rouse-host|" "$SCRIPT_DIR/rouse-host.desktop" > /usr/share/applications/rouse-host.desktop
  chmod 0644 /usr/share/applications/rouse-host.desktop
fi

if command -v systemctl >/dev/null 2>&1; then
  sed "s|^ExecStart=.*|ExecStart=/usr/local/bin/rouse-host --headless --config /etc/rouse-host/config.json|" \
    "$SCRIPT_DIR/rouse-host.service" > /etc/systemd/system/rouse-host.service
  chmod 0644 /etc/systemd/system/rouse-host.service
  systemctl daemon-reload
  systemctl enable --now rouse-host.service
fi

# 4. Configure firewall if ufw or firewalld is active
/usr/local/bin/rouse-host --firewall add || true

echo "========================================"
echo "  Rouse Host（Linux 系統服務）安裝完成"
echo "========================================"
echo "服務狀態：systemctl status rouse-host"
echo "配對頁面：http://127.0.0.1:47802/pair（本機瀏覽器或 SSH 埠轉發）"
echo "終端配對：sudo rouse-host --pair-qr"
echo ""
/usr/local/bin/rouse-host --pair-qr --config /etc/rouse-host/config.json || true
