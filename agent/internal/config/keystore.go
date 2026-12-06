package config

import (
	"fmt"
	"strings"
	"sync"
)

// KeyStore holds the active API key in memory with concurrent read/write safety.
type KeyStore struct {
	mu  sync.RWMutex
	key string
}

// NewKeyStore creates a KeyStore initialized with initialKey.
func NewKeyStore(initialKey string) *KeyStore {
	return &KeyStore{key: strings.TrimSpace(initialKey)}
}

// Get returns the current active API key.
func (k *KeyStore) Get() string {
	if k == nil {
		return ""
	}
	k.mu.RLock()
	defer k.mu.RUnlock()
	return k.key
}

// Set replaces the active API key immediately.
func (k *KeyStore) Set(newKey string) {
	if k == nil {
		return
	}
	k.mu.Lock()
	k.key = strings.TrimSpace(newKey)
	k.mu.Unlock()
}

// ReloadFromFile reads configPath and updates the active key if a non-empty key is present.
// Returns true if the active key changed.
func (k *KeyStore) ReloadFromFile(configPath string) (bool, error) {
	cfg, err := LoadReadOnly(configPath)
	if err != nil {
		return false, err
	}
	nextKey := strings.TrimSpace(cfg.APIKey)
	if nextKey == "" {
		return false, fmt.Errorf("config %s contains empty apiKey", configPath)
	}
	k.mu.Lock()
	changed := k.key != nextKey
	k.key = nextKey
	k.mu.Unlock()
	return changed, nil
}
