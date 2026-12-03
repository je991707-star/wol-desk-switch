package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"wolagent/internal/config"
)

const (
	FirewallHTTPRuleName = "WolAgent HTTP (TCP 47800)"
	FirewallICMPRuleName = "WolAgent Ping (ICMPv4 Echo)"
	LegacyServiceName    = "WolAgent"
	RunValueName         = "WolAgent"
	LegacyGuiRunName     = "WolAgentGui"
)

var (
	ErrNotSupported    = errors.New("not supported on this platform")
	ErrAdminRequired   = errors.New("需要系統管理員權限才能執行此操作")
	legacyInstallFiles = []string{
		"WolAgentGui.exe",
		"WolAgent.pdb",
		"WolAgentGui.pdb",
		"web.config",
		"WolAgent.staticwebassets.endpoints.json",
		"WolAgent.deps.json",
		"WolAgent.runtimeconfig.json",
		"WolAgentGui.deps.json",
		"WolAgentGui.runtimeconfig.json",
	}
)

// FirewallRuleSpec describes a single Windows Firewall rule created via netsh.
type FirewallRuleSpec struct {
	Name       string
	DeleteArgs []string
	AddArgs    []string
}

// BuildFirewallRuleSpecs returns the deterministic netsh arguments for both
// Private-profile-only inbound firewall rules.
func BuildFirewallRuleSpecs(port int, programPath string) []FirewallRuleSpec {
	if port <= 0 || port > 65535 {
		port = config.DefaultPort
	}

	httpAdd := []string{
		"advfirewall", "firewall", "add", "rule",
		"name=" + FirewallHTTPRuleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport=" + strconv.Itoa(port),
		"profile=private",
		"enable=yes",
	}
	if programPath != "" {
		httpAdd = append(httpAdd, "program="+programPath)
	}

	icmpAdd := []string{
		"advfirewall", "firewall", "add", "rule",
		"name=" + FirewallICMPRuleName,
		"dir=in",
		"action=allow",
		"protocol=icmpv4:8,any",
		"profile=private",
		"enable=yes",
	}

	return []FirewallRuleSpec{
		{
			Name: FirewallHTTPRuleName,
			DeleteArgs: []string{
				"advfirewall", "firewall", "delete", "rule",
				"name=" + FirewallHTTPRuleName,
			},
			AddArgs: httpAdd,
		},
		{
			Name: FirewallICMPRuleName,
			DeleteArgs: []string{
				"advfirewall", "firewall", "delete", "rule",
				"name=" + FirewallICMPRuleName,
			},
			AddArgs: icmpAdd,
		},
	}
}

// InitConfig creates or preserves configPath, migrates legacyPath if configPath does not exist,
// and deletes legacyPath once configPath is safely written.
func InitConfig(configPath, legacyPath string, logger *slog.Logger) (config.Config, bool, error) {
	if logger == nil {
		logger = slog.Default()
	}

	cfg, migrated, err := config.LoadOrInit(configPath, legacyPath)
	if err != nil {
		return config.Config{}, false, fmt.Errorf("init config: %w", err)
	}

	if legacyPath != "" {
		if _, statErr := os.Stat(legacyPath); statErr == nil {
			if rmErr := os.Remove(legacyPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				logger.Warn("failed to remove migrated legacy appsettings.json", "path", legacyPath, "err", rmErr)
			} else {
				logger.Info("removed legacy appsettings.json after config init", "path", legacyPath)
			}
		}
	}

	return cfg, migrated, nil
}

// RemoveLegacyFiles removes legacy .NET artifacts inside installDir while keeping
// wolagent.exe and appsettings.json (appsettings.json is removed by InitConfig after migration).
func RemoveLegacyFiles(installDir string, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.Default()
	}
	if installDir == "" {
		return nil
	}
	for _, name := range legacyInstallFiles {
		p := filepath.Join(installDir, name)
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove legacy file %s: %w", p, err)
		}
		logger.Info("removed legacy file", "path", p)
	}
	return nil
}
