package admin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInitConfigCreatesFreshAndPreservesExisting(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	// First run creates config with generated 32-char API key
	cfg1, migrated1, err := InitConfig(cfgPath, "", nil)
	if err != nil {
		t.Fatalf("InitConfig fresh: %v", err)
	}
	if migrated1 {
		t.Fatalf("expected migrated=false on fresh install")
	}
	if len(cfg1.APIKey) != 32 {
		t.Fatalf("expected 32-char generated API key, got %q", cfg1.APIKey)
	}

	// Second run preserves existing API key unchanged
	cfg2, migrated2, err := InitConfig(cfgPath, "", nil)
	if err != nil {
		t.Fatalf("InitConfig preserve: %v", err)
	}
	if migrated2 {
		t.Fatalf("expected migrated=false on second run")
	}
	if cfg2.APIKey != cfg1.APIKey {
		t.Fatalf("API key changed on re-init: got %q, want %q", cfg2.APIKey, cfg1.APIKey)
	}
}

func TestInitConfigMigratesLegacyAndDeletesAppSettings(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "programdata", "config.json")
	legacyPath := filepath.Join(dir, "progfiles", "appsettings.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatal(err)
	}

	legacyJSON := `{"Port": 47800, "Token": "legacy-token-abc", "Mac": "aa-bb-cc-dd-ee-ff"}`
	if err := os.WriteFile(legacyPath, []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, migrated, err := InitConfig(cfgPath, legacyPath, nil)
	if err != nil {
		t.Fatalf("InitConfig migrate: %v", err)
	}
	if !migrated {
		t.Fatalf("expected migrated=true")
	}
	if cfg.APIKey != "legacy-token-abc" || cfg.MAC != "AA:BB:CC:DD:EE:FF" || cfg.Port != 47800 {
		t.Fatalf("unexpected migrated config: %+v", cfg)
	}

	// Legacy appsettings.json must be removed after migration
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("expected legacy appsettings.json to be deleted after migration, err=%v", err)
	}
}

func TestRemoveLegacyFilesKeepsWolAgentAndAppSettings(t *testing.T) {
	dir := t.TempDir()
	keepFiles := []string{"wolagent.exe", "appsettings.json"}
	removeFiles := []string{"WolAgentGui.exe", "WolAgent.pdb", "web.config"}

	for _, name := range append(keepFiles, removeFiles...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := RemoveLegacyFiles(dir, nil); err != nil {
		t.Fatalf("RemoveLegacyFiles: %v", err)
	}

	for _, name := range keepFiles {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("expected %s to be preserved, err=%v", name, err)
		}
	}
	for _, name := range removeFiles {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Errorf("expected legacy file %s to be deleted", name)
		}
	}
}

func TestBuildFirewallRuleSpecs(t *testing.T) {
	specs := BuildFirewallRuleSpecs(47800, `C:\Program Files\WolAgent\wolagent.exe`)
	if len(specs) != 2 {
		t.Fatalf("expected 2 firewall rules, got %d", len(specs))
	}

	httpSpec := specs[0]
	if httpSpec.Name != FirewallHTTPRuleName {
		t.Errorf("rule 0 name=%q, want %q", httpSpec.Name, FirewallHTTPRuleName)
	}
	httpAddJoined := strings.Join(httpSpec.AddArgs, " ")
	for _, want := range []string{
		"name=" + FirewallHTTPRuleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport=47800",
		"profile=private",
		`program=C:\Program Files\WolAgent\wolagent.exe`,
	} {
		if !strings.Contains(httpAddJoined, want) {
			t.Errorf("HTTP rule args missing %q: %s", want, httpAddJoined)
		}
	}

	icmpSpec := specs[1]
	if icmpSpec.Name != FirewallICMPRuleName {
		t.Errorf("rule 1 name=%q, want %q", icmpSpec.Name, FirewallICMPRuleName)
	}
	icmpAddJoined := strings.Join(icmpSpec.AddArgs, " ")
	for _, want := range []string{
		"name=" + FirewallICMPRuleName,
		"dir=in",
		"action=allow",
		"protocol=icmpv4:8,any",
		"profile=private",
	} {
		if !strings.Contains(icmpAddJoined, want) {
			t.Errorf("ICMP rule args missing %q: %s", want, icmpAddJoined)
		}
	}
}
