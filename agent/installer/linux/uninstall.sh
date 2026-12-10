#!/usr/bin/env bash
set -euo pipefail

if [[ "$EUID" -ne 0 ]]; then
  echo "解除安裝系統服務需要 root 權限，請使用：sudo ./uninstall.sh" >&2
  exit 1
fi

if command -v systemctl >/dev/null 2>&1; then
  systemctl disable --now rouse-host.service 2>/dev/null || true
  systemctl disable --now rouse-wol.service 2>/dev/null || true
fi

if [[ -x /usr/local/bin/rouse-host ]]; then
  /usr/local/bin/rouse-host --firewall remove || true
fi

rm -f /etc/systemd/system/rouse-host.service
rm -f /etc/systemd/system/rouse-wol.service
rm -f /etc/polkit-1/rules.d/50-rouse-host.rules
rm -f /usr/share/applications/rouse-host.desktop
rm -f /usr/local/bin/rouse-host

if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
fi

if [[ -d /etc/rouse-host ]]; then
  read -r -p "是否同時刪除 /etc/rouse-host（包含 API Key 與 HTTPS 憑證）？[y/N] " ans
  if [[ "$ans" =~ ^[Yy]$ ]]; then
    rm -rf /etc/rouse-host
  else
    echo "已保留 /etc/rouse-host（重新安裝時手機不需重新配對）。"
  fi
fi

if [[ -d /var/log/rouse-host ]]; then
  read -r -p "是否同時刪除日誌 /var/log/rouse-host？[y/N] " ans_log
  if [[ "$ans_log" =~ ^[Yy]$ ]]; then
    rm -rf /var/log/rouse-host
  fi
fi

echo "Rouse Host 已解除安裝。"
