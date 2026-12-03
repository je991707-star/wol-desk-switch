package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrInitMigratesLegacyApiKeyAndMac(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "ProgramData", "WolAgent", "config.json")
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
	if cfg2 != cfg {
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
