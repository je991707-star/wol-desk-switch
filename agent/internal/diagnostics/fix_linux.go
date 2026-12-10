//go:build linux

package diagnostics

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"rouse-host/internal/admin"
	"rouse-host/internal/netinfo"
)

func RunFix(ctx context.Context, id string, configuredMAC string, logger *slog.Logger) error {
	if !IsValidFixID(id) {
		return fmt.Errorf("%w：%s", ErrInvalidFixID, id)
	}
	if !admin.IsElevated() {
		return fmt.Errorf("修正 Linux 系統設定需要 root 權限（請使用 sudo 或透過 pkexec 授權）")
	}

	switch id {
	case IDWolMagic:
		return fixLinuxWOL(ctx, configuredMAC, logger)
	case IDFirewall:
		return admin.RunFirewall("add", "", logger)
	case IDFirewallHTTPS:
		return admin.RunFirewallHTTPS("add", "", logger)
	case "all":
		if err := fixLinuxWOL(ctx, configuredMAC, logger); err != nil {
			return err
		}
		return admin.RunFirewall("add", "", logger)
	default:
		return fmt.Errorf("%w：%s", ErrInvalidFixID, id)
	}
}

func LaunchElevatedFix(ctx context.Context, id string, logger *slog.Logger) error {
	if !IsValidFixID(id) {
		return fmt.Errorf("%w：%s", ErrInvalidFixID, id)
	}
	if admin.IsElevated() {
		return RunFix(ctx, id, "", logger)
	}
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("無法取得執行檔路徑：%w", err)
	}
	pkexecPath, err := exec.LookPath("pkexec")
	if err != nil {
		return fmt.Errorf("找不到 pkexec，請於終端機執行：sudo %s --fix %s", exePath, id)
	}
	out, err := exec.CommandContext(ctx, pkexecPath, exePath, "--fix", id).CombinedOutput()
	if err != nil {
		if strings.Contains(strings.ToLower(string(out)), "dismissed") {
			return ErrCancelled
		}
		return fmt.Errorf("提權修正失敗：%v（%s）", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func fixLinuxWOL(ctx context.Context, configuredMAC string, logger *slog.Logger) error {
	primary, err := netinfo.ResolvePrimary(configuredMAC)
	if err != nil || primary.Name == "" {
		return fmt.Errorf("找不到主要網路介面：%v", err)
	}
	iface := primary.Name

	// 1. Apply immediately via ethtool
	ethtoolPath, err := exec.LookPath("ethtool")
	if err != nil {
		return fmt.Errorf("找不到 ethtool（Debian/Ubuntu 請先執行 sudo apt install ethtool）")
	}
	if out, runErr := exec.CommandContext(ctx, ethtoolPath, "-s", iface, "wol", "g").CombinedOutput(); runErr != nil {
		return fmt.Errorf("ethtool -s %s wol g 失敗：%v（%s）", iface, runErr, strings.TrimSpace(string(out)))
	}

	// 2. Persist across reboots:
	//    (a) Prefer NetworkManager if active for this interface
	if persistViaNetworkManager(ctx, iface, logger) {
		return nil
	}
	//    (b) Prefer systemd-networkd .link file if /etc/systemd/network exists
	if persistViaSystemdLink(primary.MAC, logger) {
		return nil
	}
	//    (c) Fallback: install lightweight oneshot systemd unit rouse-wol.service
	return persistViaSystemdOneshot(ctx, ethtoolPath, iface, logger)
}

func persistViaNetworkManager(ctx context.Context, iface string, logger *slog.Logger) bool {
	nmcli, err := exec.LookPath("nmcli")
	if err != nil {
		return false
	}
	out, err := exec.CommandContext(ctx, nmcli, "-t", "-f", "NAME,DEVICE", "connection", "show", "--active").Output()
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(out), "\n") {
		parts := strings.SplitN(strings.TrimSpace(line), ":", 2)
		if len(parts) == 2 && parts[1] == iface && parts[0] != "" {
			conName := parts[0]
			if modErr := exec.CommandContext(ctx, nmcli, "connection", "modify", conName, "802-3-ethernet.wake-on-lan", "magic").Run(); modErr == nil {
				if logger != nil {
					logger.Info("persisted WOL via NetworkManager", "connection", conName, "iface", iface)
				}
				return true
			}
		}
	}
	return false
}

func persistViaSystemdLink(mac string, logger *slog.Logger) bool {
	const dir = "/etc/systemd/network"
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() || strings.TrimSpace(mac) == "" {
		return false
	}
	content := fmt.Sprintf("[Match]\nMACAddress=%s\n\n[Link]\nWakeOnLan=magic\n", strings.ToLower(mac))
	linkPath := filepath.Join(dir, "50-rouse-wol.link")
	if err := os.WriteFile(linkPath, []byte(content), 0o644); err != nil {
		return false
	}
	if logger != nil {
		logger.Info("persisted WOL via systemd .link", "path", linkPath)
	}
	return true
}

func persistViaSystemdOneshot(ctx context.Context, ethtoolPath, iface string, logger *slog.Logger) error {
	unitPath := "/etc/systemd/system/rouse-wol.service"
	content := fmt.Sprintf(`[Unit]
Description=Enable Wake-on-LAN for Rouse Host (%s)
After=network.target

[Service]
Type=oneshot
ExecStart=%s -s %s wol g

[Install]
WantedBy=multi-user.target
`, iface, ethtoolPath, iface)

	if err := os.WriteFile(unitPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("寫入 %s 失敗：%w", unitPath, err)
	}
	if systemctl, err := exec.LookPath("systemctl"); err == nil {
		_ = exec.CommandContext(ctx, systemctl, "daemon-reload").Run()
		_ = exec.CommandContext(ctx, systemctl, "enable", "rouse-wol.service").Run()
	}
	if logger != nil {
		logger.Info("persisted WOL via systemd oneshot service", "path", unitPath, "iface", iface)
	}
	return nil
}
