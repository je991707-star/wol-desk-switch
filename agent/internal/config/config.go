package config

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"rouse-host/internal/netinfo"
)

var (
	configPathOverrideMu sync.RWMutex
	configPathOverride   string
)

// SetConfigPathOverride overrides the config file path for the current process (e.g. --config).
func SetConfigPathOverride(path string) {
	configPathOverrideMu.Lock()
	configPathOverride = strings.TrimSpace(path)
	configPathOverrideMu.Unlock()
}

// EffectiveConfigPath returns the overridden config path if set, otherwise DefaultConfigPath().
func EffectiveConfigPath() string {
	configPathOverrideMu.RLock()
	p := configPathOverride
	configPathOverrideMu.RUnlock()
	if p != "" {
		return p
	}
	return DefaultConfigPath()
}

const (
	DefaultPort      = 47800
	DefaultHTTPSPort = 47801

	MigrationNone         = ""
	MigrationLegacyGo     = "wolagent-config"
	MigrationLegacyDotNet = "legacy-appsettings"
)

type Config struct {
	APIKey    string `json:"apiKey"`
	MAC       string `json:"mac"`
	Port      int    `json:"port"`
	AllowHTTP *bool  `json:"allow_http,omitempty"`
}

// IsHTTPAllowed reports whether the legacy HTTP 47800 listener should be enabled.
// Defaults to true when allow_http is omitted (e.g. upgrading from an older config.json).
func (c Config) IsHTTPAllowed() bool {
	if c.AllowHTTP == nil {
		return true
	}
	return *c.AllowHTTP
}

func BoolPtr(v bool) *bool { return &v }

type legacyAppSettings struct {
	Port   int    `json:"Port"`
	APIKey string `json:"ApiKey"`
	Token  string `json:"Token"`
	MAC    string `json:"Mac"`
}

// GenerateAPIKey creates a 32-character lowercase hex API key.
func GenerateAPIKey() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate api key: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// LoadReadOnly reads configPath without creating or modifying files.
func LoadReadOnly(configPath string) (Config, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := json.Unmarshal(stripUTF8BOM(data), &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadOrInit loads configPath if present; otherwise migrates legacyDotNetPath if it exists,
// or creates a fresh configuration with a generated API key.
func LoadOrInit(configPath, legacyDotNetPath string) (cfg Config, migrated bool, err error) {
	cfg, source, err := LoadOrInitWithLegacyGo(configPath, "", legacyDotNetPath)
	return cfg, source != MigrationNone, err
}

// LoadOrInitWithLegacyGo loads configPath if present; otherwise tries copying from
// legacyGoPath (C:\ProgramData\WolAgent\config.json, preserving APIKey/MAC/Port without
// deleting the old file), then falls back to legacyDotNetPath (appsettings.json),
// or initializes a new configuration with a generated API key.
func LoadOrInitWithLegacyGo(configPath, legacyGoPath, legacyDotNetPath string) (cfg Config, migrationSource string, err error) {
	data, readErr := os.ReadFile(configPath)
	if readErr == nil {
		if err := json.Unmarshal(stripUTF8BOM(data), &cfg); err != nil {
			return Config{}, MigrationNone, fmt.Errorf("parse config %s: %w", configPath, err)
		}
		changed := false
		if cfg.Port <= 0 || cfg.Port > 65535 {
			cfg.Port = DefaultPort
			changed = true
		}
		cfg.APIKey = strings.TrimSpace(cfg.APIKey)
		if cfg.APIKey == "" {
			key, err := GenerateAPIKey()
			if err != nil {
				return Config{}, MigrationNone, err
			}
			cfg.APIKey = key
			changed = true
		}
		if m := strings.TrimSpace(cfg.MAC); m != "" {
			if norm, err := netinfo.NormalizeMAC(m); err == nil && norm != cfg.MAC {
				cfg.MAC = norm
				changed = true
			}
		}
		if cfg.AllowHTTP == nil {
			cfg.AllowHTTP = BoolPtr(true)
			changed = true
		}
		if changed {
			_ = Save(configPath, cfg)
		}
		return cfg, MigrationNone, nil
	}

	if !errors.Is(readErr, os.ErrNotExist) {
		return Config{}, MigrationNone, fmt.Errorf("read config %s: %w", configPath, readErr)
	}

	cfg = Config{Port: DefaultPort, AllowHTTP: BoolPtr(true)}

	// 1. Try copying legacy Go WolAgent config.json (do NOT delete old file here).
	if legacyGoPath != "" {
		if legacyData, lErr := os.ReadFile(legacyGoPath); lErr == nil {
			var oldCfg Config
			if jErr := json.Unmarshal(stripUTF8BOM(legacyData), &oldCfg); jErr == nil {
				if oldCfg.Port > 0 && oldCfg.Port <= 65535 {
					cfg.Port = oldCfg.Port
				}
				cfg.APIKey = strings.TrimSpace(oldCfg.APIKey)
				if oldCfg.AllowHTTP != nil {
					cfg.AllowHTTP = BoolPtr(*oldCfg.AllowHTTP)
				}
				if m := strings.TrimSpace(oldCfg.MAC); m != "" {
					if norm, nErr := netinfo.NormalizeMAC(m); nErr == nil {
						cfg.MAC = norm
					} else {
						cfg.MAC = m
					}
				}
				migrationSource = MigrationLegacyGo
			}
		}
	}

	// 2. Fall back to legacy .NET appsettings.json.
	if migrationSource == MigrationNone && legacyDotNetPath != "" {
		if legacyData, lErr := os.ReadFile(legacyDotNetPath); lErr == nil {
			var legacy legacyAppSettings
			if jErr := json.Unmarshal(stripUTF8BOM(legacyData), &legacy); jErr == nil {
				if legacy.Port > 0 && legacy.Port <= 65535 {
					cfg.Port = legacy.Port
				}
				cfg.APIKey = strings.TrimSpace(legacy.APIKey)
				if cfg.APIKey == "" {
					cfg.APIKey = strings.TrimSpace(legacy.Token)
				}
				if m := strings.TrimSpace(legacy.MAC); m != "" {
					if norm, nErr := netinfo.NormalizeMAC(m); nErr == nil {
						cfg.MAC = norm
					} else {
						cfg.MAC = m
					}
				}
				migrationSource = MigrationLegacyDotNet
			}
		}
	}

	if cfg.APIKey == "" {
		key, err := GenerateAPIKey()
		if err != nil {
			return Config{}, migrationSource, err
		}
		cfg.APIKey = key
	}

	if err := Save(configPath, cfg); err != nil {
		return cfg, migrationSource, fmt.Errorf("save initial config %s: %w", configPath, err)
	}
	return cfg, migrationSource, nil
}

// Save writes cfg to configPath atomically via a temporary file in the same directory.
func Save(configPath string, cfg Config) error {
	return SaveAtomic(configPath, cfg)
}

// SaveAtomic writes cfg to a temporary file in configPath's directory, syncs it to disk,
// and atomically replaces configPath so partial writes cannot corrupt the file.
func SaveAtomic(configPath string, cfg Config) error {
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')

	tmpFile, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	_ = tmpFile.Chmod(0o600)
	if _, err := tmpFile.Write(encoded); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}
	if err := replaceFileAtomic(tmpPath, configPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// RegenerateAPIKey generates a new cryptographically random API key, preserves the existing
// MAC and Port in configPath, and persists the updated configuration atomically.
func RegenerateAPIKey(configPath string) (Config, error) {
	cfg := Config{Port: DefaultPort}
	if existing, err := LoadReadOnly(configPath); err == nil {
		cfg = existing
	} else if !errors.Is(err, os.ErrNotExist) {
		return Config{}, fmt.Errorf("read config %s: %w", configPath, err)
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = DefaultPort
	}
	if cfg.AllowHTTP == nil {
		cfg.AllowHTTP = BoolPtr(true)
	}
	newKey, err := GenerateAPIKey()
	if err != nil {
		return Config{}, err
	}
	cfg.APIKey = newKey
	if err := SaveAtomic(configPath, cfg); err != nil {
		return Config{}, fmt.Errorf("save config %s: %w", configPath, err)
	}
	return cfg, nil
}

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}
