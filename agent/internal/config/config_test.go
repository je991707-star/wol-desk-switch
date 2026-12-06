package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrInitMigratesLegacyApiKeyAndMac(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ProgramData", "Rouse", "config.json")
	legacyPath := filepath.Join(dir, "ProgramFiles", "WolAgent", "appsettings.json")
	if err := os.MkdirAll(filepath.Dir(legacyPath), 0o755); err != nil {
		t.Fatal(err)
	}

	// Include UTF-8 BOM to verify BOM resilience
	legacyJSON := append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{
		"Port": 47800,
		"ApiKey": "deadbeef0123456789abcdef01234567",
		"Mac": "02-00-00-00-00-01"
	}`)...)
	if err := os.WriteFile(legacyPath, legacyJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, migrated, err := LoadOrInit(cfgPath, legacyPath)
	if err != nil {
		t.Fatalf("LoadOrInit error: %v", err)
	}
	if !migrated {
		t.Fatalf("expected migrated=true")
	}
	if cfg.APIKey != "deadbeef0123456789abcdef01234567" {
		t.Fatalf("unexpected apiKey: %q", cfg.APIKey)
	}
	if cfg.MAC != "02:00:00:00:00:01" {
		t.Fatalf("unexpected mac: %q", cfg.MAC)
	}
	if cfg.Port != 47800 {
		t.Fatalf("unexpected port: %d", cfg.Port)
	}

	// Reloading from migrated config.json should not mark migrated again
	cfg2, migrated2, err := LoadOrInit(cfgPath, legacyPath)
	if err != nil {
		t.Fatalf("second LoadOrInit error: %v", err)
	}
	if migrated2 {
		t.Fatalf("expected migrated=false on second load")
	}
	if cfg2.APIKey != cfg.APIKey || cfg2.MAC != cfg.MAC || cfg2.Port != cfg.Port || cfg2.IsHTTPAllowed() != cfg.IsHTTPAllowed() {
		t.Fatalf("config mismatch: got %+v want %+v", cfg2, cfg)
	}
}

func TestLoadOrInitMigratesLegacyTokenField(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	legacyPath := filepath.Join(dir, "appsettings.json")

	if err := os.WriteFile(legacyPath, []byte(`{"Port": 47800, "Token": "legacytoken123456"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, migrated, err := LoadOrInit(cfgPath, legacyPath)
	if err != nil {
		t.Fatalf("LoadOrInit error: %v", err)
	}
	if !migrated {
		t.Fatalf("expected migrated=true")
	}
	if cfg.APIKey != "legacytoken123456" {
		t.Fatalf("expected legacy Token to migrate into APIKey, got %q", cfg.APIKey)
	}
}

func TestLoadOrInitGeneratesFreshApiKeyWhenNoConfigExists(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	cfg, migrated, err := LoadOrInit(cfgPath, filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatalf("LoadOrInit error: %v", err)
	}
	if migrated {
		t.Fatalf("expected migrated=false")
	}
	if len(cfg.APIKey) != 32 {
		t.Fatalf("expected 32-char hex apiKey, got len=%d (%q)", len(cfg.APIKey), cfg.APIKey)
	}
	if cfg.Port != DefaultPort {
		t.Fatalf("expected default port %d, got %d", DefaultPort, cfg.Port)
	}
}

func TestLoadOrInitWithLegacyGoCopiesWithoutDeletingOldFile(t *testing.T) {
	dir := t.TempDir()
	newPath := filepath.Join(dir, "ProgramData", "Rouse", "config.json")
	legacyGoPath := filepath.Join(dir, "ProgramData", "WolAgent", "config.json")
	if err := os.MkdirAll(filepath.Dir(legacyGoPath), 0o755); err != nil {
		t.Fatal(err)
	}
	legacyJSON := `{"apiKey":"0123456789abcdef0123456789abcdef","mac":"02-00-00-00-00-02","port":47800}`
	if err := os.WriteFile(legacyGoPath, []byte(legacyJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, source, err := LoadOrInitWithLegacyGo(newPath, legacyGoPath, filepath.Join(dir, "missing.json"))
	if err != nil {
		t.Fatalf("LoadOrInitWithLegacyGo error: %v", err)
	}
	if source != MigrationLegacyGo {
		t.Fatalf("expected source=%q, got %q", MigrationLegacyGo, source)
	}
	if cfg.APIKey != "0123456789abcdef0123456789abcdef" || cfg.MAC != "02:00:00:00:00:02" || cfg.Port != 47800 {
		t.Fatalf("unexpected migrated config: %+v", cfg)
	}

	// Must NOT delete legacy Go config.json (handled by --cleanup-legacy)
	if _, err := os.Stat(legacyGoPath); err != nil {
		t.Fatalf("expected legacy Go config to remain intact, err=%v", err)
	}

	// Second load reads newPath and reports no migration
	cfg2, source2, err := LoadOrInitWithLegacyGo(newPath, legacyGoPath, "")
	if err != nil {
		t.Fatalf("second LoadOrInitWithLegacyGo error: %v", err)
	}
	if source2 != MigrationNone {
		t.Fatalf("expected source=%q on second load, got %q", MigrationNone, source2)
	}
	if cfg2.APIKey != cfg.APIKey || cfg2.MAC != cfg.MAC || cfg2.Port != cfg.Port || cfg2.IsHTTPAllowed() != cfg.IsHTTPAllowed() {
		t.Fatalf("config mismatch: got %+v want %+v", cfg2, cfg)
	}
}

func TestRegenerateAPIKeyPreservesMacPortAndWritesAtomically(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")
	orig := Config{
		APIKey: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
		MAC:    "02:00:00:00:00:09",
		Port:   47800,
	}
	if err := SaveAtomic(cfgPath, orig); err != nil {
		t.Fatalf("SaveAtomic: %v", err)
	}

	next, err := RegenerateAPIKey(cfgPath)
	if err != nil {
		t.Fatalf("RegenerateAPIKey: %v", err)
	}
	if len(next.APIKey) != 32 {
		t.Fatalf("expected 32-char hex key, got len=%d (%q)", len(next.APIKey), next.APIKey)
	}
	if next.APIKey == orig.APIKey {
		t.Fatalf("expected regenerated key to differ from original")
	}
	if next.MAC != orig.MAC || next.Port != orig.Port {
		t.Fatalf("expected MAC/Port preserved: got %+v want MAC=%s Port=%d", next, orig.MAC, orig.Port)
	}

	// Reload from disk and verify no leftover temp files exist
	loaded, err := LoadReadOnly(cfgPath)
	if err != nil {
		t.Fatalf("LoadReadOnly: %v", err)
	}
	if loaded.APIKey != next.APIKey || loaded.MAC != next.MAC || loaded.Port != next.Port || loaded.IsHTTPAllowed() != next.IsHTTPAllowed() {
		t.Fatalf("reloaded config mismatch: got %+v want %+v", loaded, next)
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "config.json" {
		t.Fatalf("unexpected files left in dir after atomic save: %v", entries)
	}

	// Verify KeyStore reload picks up new key
	ks := NewKeyStore(orig.APIKey)
	changed, err := ks.ReloadFromFile(cfgPath)
	if err != nil || !changed || ks.Get() != next.APIKey {
		t.Fatalf("KeyStore.ReloadFromFile: changed=%v err=%v key=%q want=%q", changed, err, ks.Get(), next.APIKey)
	}
}

func TestAllowHTTPDefaultsTrueAndRespectsExplicitFalse(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.json")

	// Existing config without allow_http field must default to true
	if err := os.WriteFile(cfgPath, []byte(`{"apiKey":"0123456789abcdef0123456789abcdef","mac":"","port":47800}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _, err := LoadOrInitWithLegacyGo(cfgPath, "", "")
	if err != nil {
		t.Fatalf("LoadOrInitWithLegacyGo: %v", err)
	}
	if !cfg.IsHTTPAllowed() {
		t.Fatalf("expected allow_http to default to true")
	}

	// Explicit allow_http=false must be preserved
	if err := os.WriteFile(cfgPath, []byte(`{"apiKey":"0123456789abcdef0123456789abcdef","mac":"","port":47800,"allow_http":false}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgFalse, _, err := LoadOrInitWithLegacyGo(cfgPath, "", "")
	if err != nil {
		t.Fatalf("LoadOrInitWithLegacyGo allow_http=false: %v", err)
	}
	if cfgFalse.IsHTTPAllowed() {
		t.Fatalf("expected allow_http=false to be preserved")
	}
}
