package admin

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"rouse-host/internal/config"
)

const (
	FirewallHTTPRuleName  = "Rouse Host (TCP 47800)"
	FirewallHTTPSRuleName = "Rouse Host (TCP 47801)"
	FirewallICMPRuleName  = "Rouse Host (ICMPv4 Echo)"
	LegacyServiceName     = "WolAgent"
	RunValueName          = "RouseHost"
	LegacyRunValueName    = "WolAgent"
	LegacyGuiRunName      = "WolAgentGui"
)

var (
	ErrNotSupported         = errors.New("not supported on this platform")
	ErrAdminRequired        = errors.New("需要系統管理員權限才能執行此操作")
	ErrCancelled            = errors.New("已取消")
	LegacyFirewallRuleNames = []string{
		"WolAgent HTTP (TCP 47800)",
		"WolAgent Ping (ICMPv4 Echo)",
	}
	legacyInstallFiles = []string{
		"wolagent.exe",
		"WolAgent.exe",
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

// BuildHTTPSFirewallRuleSpec returns the netsh spec for the Private-profile inbound TCP 47801 rule.
func BuildHTTPSFirewallRuleSpec(httpsPort int, programPath string) FirewallRuleSpec {
	if httpsPort <= 0 || httpsPort > 65535 {
		httpsPort = config.DefaultHTTPSPort
	}
	httpsAdd := []string{
		"advfirewall", "firewall", "add", "rule",
		"name=" + FirewallHTTPSRuleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport=" + strconv.Itoa(httpsPort),
		"profile=private",
		"enable=yes",
	}
	if programPath != "" {
		httpsAdd = append(httpsAdd, "program="+programPath)
	}
	return FirewallRuleSpec{
		Name: FirewallHTTPSRuleName,
		DeleteArgs: []string{
			"advfirewall", "firewall", "delete", "rule",
			"name=" + FirewallHTTPSRuleName,
		},
		AddArgs: httpsAdd,
	}
}

// BuildFirewallRuleSpecs returns the deterministic netsh arguments for all
// Private-profile-only inbound firewall rules (HTTP 47800, HTTPS 47801, ICMPv4 Echo).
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
		BuildHTTPSFirewallRuleSpec(config.DefaultHTTPSPort, programPath),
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

// InitConfig creates or preserves configPath, migrates legacyDotNetPath if configPath does not exist,
// and deletes legacyDotNetPath once configPath is safely written.
func InitConfig(configPath, legacyDotNetPath string, logger *slog.Logger) (config.Config, bool, error) {
	cfg, source, err := InitConfigWithLegacyGo(configPath, "", legacyDotNetPath, logger)
	return cfg, source != config.MigrationNone, err
}

// InitConfigWithLegacyGo creates or preserves configPath, trying legacyGoPath first
// (preserving the old file for --cleanup-legacy) and then legacyDotNetPath (deleting appsettings.json afterwards).
func InitConfigWithLegacyGo(configPath, legacyGoPath, legacyDotNetPath string, logger *slog.Logger) (config.Config, string, error) {
	if logger == nil {
		logger = slog.Default()
	}

	cfg, source, err := config.LoadOrInitWithLegacyGo(configPath, legacyGoPath, legacyDotNetPath)
	if err != nil {
		return config.Config{}, config.MigrationNone, fmt.Errorf("init config: %w", err)
	}

	if source == config.MigrationLegacyGo {
		logger.Info("copied legacy WolAgent config to Rouse config", "from", legacyGoPath, "to", configPath)
	}

	if legacyDotNetPath != "" {
		if _, statErr := os.Stat(legacyDotNetPath); statErr == nil {
			if rmErr := os.Remove(legacyDotNetPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				logger.Warn("failed to remove migrated legacy appsettings.json", "path", legacyDotNetPath, "err", rmErr)
			} else {
				logger.Info("removed legacy appsettings.json after config init", "path", legacyDotNetPath)
			}
		}
	}

	return cfg, source, nil
}

// RemoveLegacyFiles removes legacy .NET and Go WolAgent binaries/artifacts inside installDir.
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

// RemoveLegacyGoConfigDir removes legacyGoDir (e.g. C:\ProgramData\WolAgent) ONLY when
// newConfigPath (C:\ProgramData\Rouse\config.json) already exists and is readable.
func RemoveLegacyGoConfigDir(newConfigPath, legacyGoDir string, logger *slog.Logger) (bool, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if newConfigPath == "" || legacyGoDir == "" {
		return false, nil
	}
	if _, err := os.Stat(legacyGoDir); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	info, err := os.Stat(newConfigPath)
	if err != nil || info.IsDir() || info.Size() == 0 {
		logger.Warn("skipping removal of legacy WolAgent config dir because new Rouse config does not exist",
			"newConfig", newConfigPath, "legacyDir", legacyGoDir)
		return false, nil
	}
	if err := os.RemoveAll(legacyGoDir); err != nil {
		return false, fmt.Errorf("remove legacy config dir %s: %w", legacyGoDir, err)
	}
	logger.Info("removed legacy WolAgent config dir", "path", legacyGoDir)
	return true, nil
}

// NotifyReloadKey notifies a running Rouse Host instance via loopback POST /reload-key
// so it immediately adopts the newly persisted API key without restarting.
// Returns true if the running instance acknowledged with HTTP 200.
func NotifyReloadKey(reloadURL string, logger *slog.Logger) bool {
	if reloadURL == "" {
		return false
	}
	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest(http.MethodPost, reloadURL, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		if logger != nil {
			logger.Info("no running Rouse Host acknowledged reload-key (offline or unreachable)", "err", err)
		}
		return false
	}
	defer resp.Body.Close()
	ok := resp.StatusCode == http.StatusOK
	if logger != nil {
		logger.Info("notified running Rouse Host to reload API key", "status", resp.StatusCode)
	}
	return ok
}

// NotifyReloadCert notifies a running Rouse Host instance via loopback POST /reload-cert
// so the HTTPS server immediately adopts the newly persisted TLS certificate without restarting.
func NotifyReloadCert(reloadURL string, logger *slog.Logger) bool {
	if reloadURL == "" {
		return false
	}
	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest(http.MethodPost, reloadURL, nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		if logger != nil {
			logger.Info("no running Rouse Host acknowledged reload-cert (offline or unreachable)", "err", err)
		}
		return false
	}
	defer resp.Body.Close()
	ok := resp.StatusCode == http.StatusOK
	if logger != nil {
		logger.Info("notified running Rouse Host to reload TLS certificate", "status", resp.StatusCode)
	}
	return ok
}
