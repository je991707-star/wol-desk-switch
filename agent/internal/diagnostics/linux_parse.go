package diagnostics

import (
	"fmt"
	"strconv"
	"strings"
)

// parseEthtoolWolOutput parses `ethtool <iface>` output for "Supports Wake-on:" and "Wake-on:".
func parseEthtoolWolOutput(output string) (supportsMagic bool, wakeMagic bool, found bool) {
	for _, rawLine := range strings.Split(output, "\n") {
		line := strings.TrimSpace(rawLine)
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "supports wake-on:") {
			val := strings.TrimSpace(line[len("supports wake-on:"):])
			supportsMagic = strings.Contains(strings.ToLower(val), "g")
			found = true
		} else if strings.HasPrefix(lower, "wake-on:") {
			val := strings.TrimSpace(line[len("wake-on:"):])
			wakeMagic = strings.Contains(strings.ToLower(val), "g")
			found = true
		}
	}
	return supportsMagic, wakeMagic, found
}

// parseUfwPortAllowed checks `ufw status` output for whether ufw is active and allows port/tcp.
func parseUfwPortAllowed(output string, port int) (active bool, allowed bool) {
	lower := strings.ToLower(output)
	if !strings.Contains(lower, "status: active") {
		return false, false
	}
	portStr := strconv.Itoa(port)
	for _, rawLine := range strings.Split(lower, "\n") {
		line := strings.TrimSpace(rawLine)
		if !strings.Contains(line, "allow") {
			continue
		}
		if strings.Contains(line, portStr+"/tcp") || strings.HasPrefix(line, portStr+" ") {
			return true, true
		}
	}
	return true, false
}

// parseFirewalldPortAllowed checks `firewall-cmd --list-ports` output for `<port>/tcp`.
func parseFirewalldPortAllowed(output string, port int) bool {
	want := fmt.Sprintf("%d/tcp", port)
	for _, tok := range strings.Fields(strings.ToLower(output)) {
		if tok == want {
			return true
		}
	}
	return false
}

// evaluateLinuxPowerSupply builds the ac_power check item from Linux /sys/class/power_supply scan results.
func evaluateLinuxPowerSupply(hasBattery bool, acOnline bool) CheckItem {
	item := CheckItem{
		ID:          IDACPower,
		Title:       "電源",
		Recommended: "接上電源",
		Fixable:     false,
	}
	if !hasBattery {
		item.Status = StatusOK
		item.Current = "桌機（無電池）"
		item.Detail = "偵測為無電池之桌上型或伺服器主機，直接通過電源檢查。"
		return item
	}
	if acOnline {
		item.Status = StatusOK
		item.Current = "已接上電源"
		item.Detail = "已連接外部電源，關機時網卡可維持待機供電。"
		return item
	}
	item.Status = StatusWarn
	item.Current = "使用電池中"
	item.Detail = "目前僅使用電池供電，多數筆電在未接電源時無法透過 WOL 喚醒，建議插上變壓器。"
	return item
}
