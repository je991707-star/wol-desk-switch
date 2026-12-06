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

func TestRemoveLegacyFilesKeepsRouseHostAndAppSettings(t *testing.T) {
	dir := t.TempDir()
	keepFiles := []string{"rouse-host.exe", "appsettings.json"}
	removeFiles := []string{"wolagent.exe", "WolAgentGui.exe", "WolAgent.pdb", "web.config"}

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

func TestRemoveLegacyGoConfigDirOnlyWhenNewConfigExists(t *testing.T) {
	dir := t.TempDir()
	newCfg := filepath.Join(dir, "Rouse", "config.json")
	legacyDir := filepath.Join(dir, "WolAgent")
	if err := os.MkdirAll(legacyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyDir, "config.json"), []byte(`{"apiKey":"abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Without new config, legacy dir must NOT be deleted
	removed, err := RemoveLegacyGoConfigDir(newCfg, legacyDir, nil)
	if err != nil {
		t.Fatalf("RemoveLegacyGoConfigDir without new config: %v", err)
	}
	if removed {
		t.Fatalf("expected removed=false when new config is missing")
	}
	if _, err := os.Stat(legacyDir); err != nil {
		t.Fatalf("expected legacy dir to remain when new config is missing")
	}

	// Once new config exists, legacy dir should be deleted
	if err := os.MkdirAll(filepath.Dir(newCfg), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newCfg, []byte(`{"apiKey":"abc"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	removed, err = RemoveLegacyGoConfigDir(newCfg, legacyDir, nil)
	if err != nil {
		t.Fatalf("RemoveLegacyGoConfigDir with new config: %v", err)
	}
	if !removed {
		t.Fatalf("expected removed=true when new config exists")
	}
	if _, err := os.Stat(legacyDir); !os.IsNotExist(err) {
		t.Fatalf("expected legacy dir to be deleted")
	}
}

func TestBuildFirewallRuleSpecs(t *testing.T) {
	specs := BuildFirewallRuleSpecs(47800, `C:\Program Files\Rouse\rouse-host.exe`)
	if len(specs) != 3 {
		t.Fatalf("expected 3 firewall rules, got %d", len(specs))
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
		`program=C:\Program Files\Rouse\rouse-host.exe`,
	} {
		if !strings.Contains(httpAddJoined, want) {
			t.Errorf("HTTP rule args missing %q: %s", want, httpAddJoined)
		}
	}

	httpsSpec := specs[1]
	if httpsSpec.Name != FirewallHTTPSRuleName {
		t.Errorf("rule 1 name=%q, want %q", httpsSpec.Name, FirewallHTTPSRuleName)
	}
	httpsAddJoined := strings.Join(httpsSpec.AddArgs, " ")
	for _, want := range []string{
		"name=" + FirewallHTTPSRuleName,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		"localport=47801",
		"profile=private",
		`program=C:\Program Files\Rouse\rouse-host.exe`,
	} {
		if !strings.Contains(httpsAddJoined, want) {
			t.Errorf("HTTPS rule args missing %q: %s", want, httpsAddJoined)
		}
	}

	icmpSpec := specs[2]
	if icmpSpec.Name != FirewallICMPRuleName {
		t.Errorf("rule 2 name=%q, want %q", icmpSpec.Name, FirewallICMPRuleName)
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
