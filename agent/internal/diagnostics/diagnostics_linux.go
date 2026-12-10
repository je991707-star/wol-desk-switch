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
	"time"

	"rouse-host/internal/config"
	"rouse-host/internal/netinfo"
)

type linuxChecker struct {
	configuredMAC string
	logger        *slog.Logger
}

func NewChecker(configuredMAC string, logger *slog.Logger) Checker {
	if logger == nil {
		logger = slog.Default()
	}
	return &linuxChecker{
		configuredMAC: configuredMAC,
		logger:        logger,
	}
}

func (c *linuxChecker) Run(ctx context.Context) Report {
	primary, err := netinfo.ResolvePrimary(c.configuredMAC)
	ifaceName := ""
	adapterMAC := ""
	if err == nil {
		ifaceName = primary.Name
		adapterMAC = primary.MAC
	}

	items := []CheckItem{
		checkLinuxWired(ifaceName),
		checkLinuxMACMatch(c.configuredMAC, adapterMAC),
		checkLinuxEthtoolWOL(ctx, ifaceName),
		checkLinuxFirewallPort(ctx, IDFirewall, "防火牆規則（HTTP 47800）", config.DefaultPort),
		checkLinuxFirewallPort(ctx, IDFirewallHTTPS, "HTTPS port 47801 防火牆規則", config.DefaultHTTPSPort),
		checkLinuxShutdownPermission(),
		checkLinuxPowerSupply(),
		{
			ID:          IDBIOS,
			Title:       "BIOS 設定",
			Status:      StatusWarn,
			Current:     "需手動確認",
			Recommended: "開啟 WOL、關閉 ErP",
			Detail:      "請確認主機板 BIOS 已開啟 Wake on LAN（Power On By PCI-E），並關閉 ErP／Deep Sleep。",
			Fixable:     false,
		},
	}

	return Report{
		Supported:   true,
		AdapterName: ifaceName,
		AdapterMAC:  adapterMAC,
		FailCount:   CountFailures(items),
		CheckedAt:   time.Now().UTC().Format(time.RFC3339),
		Items:       items,
	}
}

func checkLinuxWired(iface string) CheckItem {
	item := CheckItem{
		ID:          IDWired,
		Title:       "連線方式",
		Recommended: "有線",
	}
	if iface == "" {
		item.Status = StatusUnknown
		item.Current = "尚未偵測"
		item.Detail = "無法判定主要對外網路介面。"
		return item
	}
	// If /sys/class/net/<iface>/wireless exists, it's Wi-Fi.
	if _, err := os.Stat(filepath.Join("/sys/class/net", iface, "wireless")); err == nil {
		item.Status = StatusFail
		item.Current = fmt.Sprintf("無線（%s）", iface)
		item.Detail = "目前透過 Wi-Fi 連線，大多數無線網卡不支援從關機狀態（S5）透過 WOL 喚醒，建議改接有線乙太網路。"
		return item
	}
	item.Status = StatusOK
	item.Current = fmt.Sprintf("有線（%s）", iface)
	item.Detail = "目前透過有線乙太網路連線，符合 Wake-on-LAN 需求。"
	return item
}

func checkLinuxMACMatch(configuredMAC, actualMAC string) CheckItem {
	item := CheckItem{
		ID:          IDMacMatch,
		Title:       "配對 MAC",
		Recommended: actualMAC,
	}
	if actualMAC == "" {
		item.Status = StatusUnknown
		item.Current = "無法偵測"
		item.Detail = "無法讀取主要網卡 MAC 位址。"
		return item
	}
	cfg := strings.TrimSpace(configuredMAC)
	if cfg == "" {
		item.Status = StatusOK
		item.Current = fmt.Sprintf("自動偵測（%s）", actualMAC)
		item.Detail = "未手動指定 MAC，將自動使用目前有線網卡的 MAC 位址。"
		return item
	}
	normCfg := strings.ToUpper(strings.ReplaceAll(cfg, "-", ":"))
	if normCfg == actualMAC {
		item.Status = StatusOK
		item.Current = fmt.Sprintf("一致（%s）", actualMAC)
		item.Detail = "設定檔 MAC 位址與主要網路介面一致。"
		return item
	}
	item.Status = StatusWarn
	item.Current = fmt.Sprintf("設定 %s / 偵測 %s", normCfg, actualMAC)
	item.Detail = "設定檔手動指定的 MAC 與目前自動偵測的網路介面不同，請確認是否為預期喚醒的網卡。"
	return item
}

func checkLinuxEthtoolWOL(ctx context.Context, iface string) CheckItem {
	item := CheckItem{
		ID:          IDWolMagic,
		Title:       "Wake on Magic Packet",
		Recommended: "開啟（g）",
	}
	if iface == "" {
		item.Status = StatusUnknown
		item.Current = "未知"
		item.Detail = "無法判定主要網卡介面，略過 ethtool 檢查。"
		return item
	}

	ethtoolPath, err := exec.LookPath("ethtool")
	if err != nil {
		item.Status = StatusUnknown
		item.Current = "未安裝 ethtool"
		item.Detail = "系統未安裝 ethtool 工具，無法檢查網卡 WOL 狀態（Debian/Ubuntu 可執行 sudo apt install ethtool）。"
		return item
	}

	runCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, runErr := exec.CommandContext(runCtx, ethtoolPath, iface).CombinedOutput()
	supportsMagic, wakeMagic, found := parseEthtoolWolOutput(string(out))
	if !found {
		if runErr != nil {
			item.Status = StatusUnknown
			item.Current = "權限不足或無法讀取"
			item.Detail = fmt.Sprintf("執行 ethtool %s 需要 root 權限或網卡驅動未回報 WOL 資訊。", iface)
			return item
		}
		item.Status = StatusUnknown
		item.Current = "無回報"
		item.Detail = fmt.Sprintf("網卡 %s 未回報 Wake-on 狀態。", iface)
		return item
	}

	if !supportsMagic {
		item.Status = StatusFail
		item.Current = "網卡不支援"
		item.Detail = fmt.Sprintf("網卡 %s 回報不支援 Magic Packet 喚醒（Supports Wake-on 未包含 g）。", iface)
		item.Fixable = false
		return item
	}

	if wakeMagic {
		item.Status = StatusOK
		item.Current = "開啟（g）"
		item.Detail = fmt.Sprintf("網卡 %s 已啟用 Magic Packet 喚醒（Wake-on: g）。", iface)
		item.Fixable = false
		return item
	}

	item.Status = StatusFail
	item.Current = "關閉"
	item.Detail = fmt.Sprintf("網卡 %s 支援 Magic Packet 但目前未啟用，建議透過修正功能啟用並寫入重開機持久化設定。", iface)
	item.Fixable = true
	return item
}

func checkLinuxFirewallPort(ctx context.Context, id, title string, port int) CheckItem {
	item := CheckItem{
		ID:          id,
		Title:       title,
		Recommended: fmt.Sprintf("允許 TCP %d", port),
	}

	// 1. ufw
	if ufwPath, err := exec.LookPath("ufw"); err == nil {
		runCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		out, runErr := exec.CommandContext(runCtx, ufwPath, "status").CombinedOutput()
		cancel()
		if runErr == nil {
			active, allowed := parseUfwPortAllowed(string(out), port)
			if !active {
				item.Status = StatusOK
				item.Current = "ufw 未啟用"
				item.Detail = "系統未啟用 ufw 防火牆，不會阻擋此連接埠。"
				return item
			}
			if allowed {
				item.Status = StatusOK
				item.Current = fmt.Sprintf("ufw 已放行 %d/tcp", port)
				item.Detail = fmt.Sprintf("ufw 已設定允許 TCP %d 連線。", port)
				return item
			}
			item.Status = StatusFail
			item.Current = fmt.Sprintf("ufw 未放行 %d/tcp", port)
			item.Detail = fmt.Sprintf("ufw 防火牆目前啟用中且未開放 TCP %d，手機可能無法連線。", port)
			item.Fixable = true
			return item
		}
		item.Status = StatusUnknown
		item.Current = "需要 root 權限檢查 ufw"
		item.Detail = fmt.Sprintf("無法以目前身分讀取 ufw 規則；可執行 sudo ufw allow %d/tcp 確認。", port)
		item.Fixable = true
		return item
	}

	// 2. firewalld
	if fwPath, err := exec.LookPath("firewall-cmd"); err == nil {
		runCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		stateErr := exec.CommandContext(runCtx, fwPath, "--state").Run()
		cancel()
		if stateErr != nil {
			item.Status = StatusOK
			item.Current = "firewalld 未啟用"
			item.Detail = "系統未啟用 firewalld，不會阻擋此連接埠。"
			return item
		}
		runCtx2, cancel2 := context.WithTimeout(ctx, 2*time.Second)
		out, listErr := exec.CommandContext(runCtx2, fwPath, "--list-ports").CombinedOutput()
		cancel2()
		if listErr == nil {
			if parseFirewalldPortAllowed(string(out), port) {
				item.Status = StatusOK
				item.Current = fmt.Sprintf("firewalld 已放行 %d/tcp", port)
				item.Detail = fmt.Sprintf("firewalld 已設定允許 TCP %d 連線。", port)
				return item
			}
			item.Status = StatusFail
			item.Current = fmt.Sprintf("firewalld 未放行 %d/tcp", port)
			item.Detail = fmt.Sprintf("firewalld 目前未開放 TCP %d，手機可能無法連線。", port)
			item.Fixable = true
			return item
		}
		item.Status = StatusUnknown
		item.Current = "需要 root 權限檢查 firewalld"
		item.Detail = fmt.Sprintf("無法以目前身分讀取 firewalld 規則；可執行 sudo firewall-cmd --permanent --add-port=%d/tcp && sudo firewall-cmd --reload。", port)
		item.Fixable = true
		return item
	}

	item.Status = StatusOK
	item.Current = "未偵測到 ufw / firewalld"
	item.Detail = "未偵測到常見防火牆管理工具；若您自行設定了 iptables／nftables，請確認已放行此連接埠。"
	return item
}

func checkLinuxShutdownPermission() CheckItem {
	item := CheckItem{
		ID:          IDShutdownPerm,
		Title:       "遠端關機權限",
		Recommended: "已設定 Polkit 規則或具備關機權限",
		Fixable:     false,
	}
	const polkitRule = "/etc/polkit-1/rules.d/50-rouse-host.rules"
	if _, err := os.Stat(polkitRule); err == nil {
		item.Status = StatusOK
		item.Current = "Polkit 規則已就緒"
		item.Detail = "已安裝 /etc/polkit-1/rules.d/50-rouse-host.rules，rouse 服務帳號可免密碼透過 systemd-logind 執行關機。"
		return item
	}
	if _, err := exec.LookPath("systemctl"); err == nil {
		item.Status = StatusWarn
		item.Current = "未偵測到 Polkit 規則"
		item.Detail = "桌面單一登入使用者通常可直接關機；若以 systemd 系統服務（rouse 帳號）執行，請安裝 50-rouse-host.rules 以允許免密碼關機。"
		return item
	}
	item.Status = StatusUnknown
	item.Current = "未偵測到 systemd / Polkit"
	item.Detail = "請確認執行 Rouse Host 的帳號具備 shutdown / poweroff 執行權限。"
	return item
}

func checkLinuxPowerSupply() CheckItem {
	const root = "/sys/class/power_supply"
	entries, err := os.ReadDir(root)
	if err != nil {
		return evaluateLinuxPowerSupply(false, true)
	}
	hasBattery := false
	acOnline := false
	for _, e := range entries {
		dir := filepath.Join(root, e.Name())
		typBytes, _ := os.ReadFile(filepath.Join(dir, "type"))
		typ := strings.TrimSpace(strings.ToLower(string(typBytes)))
		switch typ {
		case "battery":
			hasBattery = true
		case "mains", "usb", "usb_pd":
			onlineBytes, _ := os.ReadFile(filepath.Join(dir, "online"))
			if strings.TrimSpace(string(onlineBytes)) == "1" {
				acOnline = true
			}
		}
	}
	return evaluateLinuxPowerSupply(hasBattery, acOnline)
}
