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

	"wolagent/internal/netinfo"
)

const DefaultPort = 47800

type Config struct {
	APIKey string `json:"apiKey"`
	MAC    string `json:"mac"`
	Port   int    `json:"port"`
}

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

// LoadOrInit loads configPath if present; otherwise migrates legacyPath if it exists,
// or creates a fresh configuration with a generated API key.
func LoadOrInit(configPath, legacyPath string) (cfg Config, migrated bool, err error) {
	data, readErr := os.ReadFile(configPath)
	if readErr == nil {
		if err := json.Unmarshal(stripUTF8BOM(data), &cfg); err != nil {
			return Config{}, false, fmt.Errorf("parse config %s: %w", configPath, err)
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
				return Config{}, false, err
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
		if changed {
			_ = Save(configPath, cfg)
		}
		return cfg, false, nil
	}

	if !errors.Is(readErr, os.ErrNotExist) {
		return Config{}, false, fmt.Errorf("read config %s: %w", configPath, readErr)
	}

	// Config does not exist yet: try migrating legacy .NET appsettings.json first.
	cfg = Config{Port: DefaultPort}
	if legacyPath != "" {
		if legacyData, lErr := os.ReadFile(legacyPath); lErr == nil {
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
				migrated = true
			}
		}
	}

	if cfg.APIKey == "" {
		key, err := GenerateAPIKey()
		if err != nil {
			return Config{}, false, err
		}
		cfg.APIKey = key
	}

	if err := Save(configPath, cfg); err != nil {
		return cfg, migrated, fmt.Errorf("save initial config %s: %w", configPath, err)
	}
	return cfg, migrated, nil
}

func Save(configPath string, cfg Config) error {
	dir := filepath.Dir(configPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	return os.WriteFile(configPath, encoded, 0o600)
}

func stripUTF8BOM(b []byte) []byte {
	return bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})
}
