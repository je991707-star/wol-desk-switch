package diagnostics

import (
	"context"
	"errors"
)

const (
	StatusOK      = "ok"
	StatusWarn    = "warn"
	StatusFail    = "fail"
	StatusUnknown = "unknown"
)

const (
	IDFastStartup = "fast_startup"
	IDWired       = "wired"
	IDMacMatch    = "mac_match"
	IDWakeEnabled = "wake_enabled"
	IDMagicOnly   = "magic_only"
	IDWolMagic    = "wol_magic"
	IDWolShutdown = "wol_shutdown"
	IDEEE         = "eee"
	IDNetProfile    = "net_profile"
	IDFirewall      = "firewall"
	IDFirewallHTTPS = "firewall_https"
	IDShutdownPerm  = "shutdown_perm"
	IDACPower       = "ac_power"
	IDBIOS          = "bios"
)

var (
	ErrNotSupported = errors.New("diagnostics not supported on this platform")
	ErrCancelled    = errors.New("已取消")
	ErrInvalidFixID = errors.New("不支援或不可修正的項目")
)

type CheckItem struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Status      string `json:"status"` // ok | warn | fail | unknown
	Current     string `json:"current"`
	Recommended string `json:"recommended"`
	Detail      string `json:"detail"`
	Fixable     bool   `json:"fixable"`
	Disruptive  bool   `json:"disruptive,omitempty"`
}

type Report struct {
	Supported   bool        `json:"supported"`
	Message     string      `json:"message,omitempty"`
	AdapterName string      `json:"adapterName,omitempty"`
	AdapterMAC  string      `json:"adapterMac,omitempty"`
	FailCount   int         `json:"failCount"`
	CheckedAt   string      `json:"checkedAt"`
	Items       []CheckItem `json:"items"`
}

// Checker runs read-only WOL diagnostics without modifying system state.
type Checker interface {
	Run(ctx context.Context) Report
}

// Fixer applies one or all fixable items (elevated).
type Fixer interface {
	Fix(ctx context.Context, id string) error
}

// CountFailures returns how many items have Status == "fail".
func CountFailures(items []CheckItem) int {
	n := 0
	for _, it := range items {
		if it.Status == StatusFail {
			n++
		}
	}
	return n
}
