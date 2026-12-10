package tlscert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"rouse-host/internal/config"
)

const (
	CertFileName = "server.crt"
	KeyFileName  = "server.key"
)

// DefaultCertPath returns the default PEM certificate path (same directory as config.json).
func DefaultCertPath() string {
	return filepath.Join(filepath.Dir(config.EffectiveConfigPath()), CertFileName)
}

// DefaultKeyPath returns the default PEM private key path (same directory as config.json).
func DefaultKeyPath() string {
	return filepath.Join(filepath.Dir(config.EffectiveConfigPath()), KeyFileName)
}

// CertBundle holds an in-memory TLS certificate along with its lowercase hex SHA-256 DER fingerprint.
type CertBundle struct {
	TLSCert     tls.Certificate
	CertPEM     []byte
	KeyPEM      []byte
	Fingerprint string // 64-char lowercase hex SHA-256 of leaf DER bytes (no colons)
}

// ShortFingerprint returns a human-readable shortened fingerprint for UI display.
func ShortFingerprint(fp string) string {
	f := strings.ToLower(strings.TrimSpace(fp))
	if len(f) <= 16 {
		return f
	}
	return f[:8] + "…" + f[len(f)-8:]
}

// FingerprintDER computes the lowercase hex SHA-256 of raw DER certificate bytes.
func FingerprintDER(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// GenerateSelfSigned creates a new ECDSA P-256 self-signed X.509 certificate valid for 10 years.
func GenerateSelfSigned() (*CertBundle, error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ECDSA P-256 key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return nil, fmt.Errorf("generate cert serial: %w", err)
	}

	now := time.Now().UTC()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "Rouse Host",
			Organization: []string{"Rouse"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	derBytes, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return nil, fmt.Errorf("create self-signed certificate: %w", err)
	}

	keyDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, fmt.Errorf("marshal private key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: derBytes})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})

	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("load generated key pair: %w", err)
	}
	if len(tlsCert.Certificate) > 0 {
		if leaf, parseErr := x509.ParseCertificate(tlsCert.Certificate[0]); parseErr == nil {
			tlsCert.Leaf = leaf
		}
	}

	return &CertBundle{
		TLSCert:     tlsCert,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Fingerprint: FingerprintDER(derBytes),
	}, nil
}

// LoadFromFiles reads an existing PEM certificate and private key pair from disk.
func LoadFromFiles(certPath, keyPath string) (*CertBundle, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("read cert %s: %w", certPath, err)
	}
	keyPEM, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("read key %s: %w", keyPath, err)
	}

	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, fmt.Errorf("parse key pair (%s, %s): %w", certPath, keyPath, err)
	}
	if len(tlsCert.Certificate) == 0 {
		return nil, errors.New("certificate chain is empty")
	}
	if leaf, parseErr := x509.ParseCertificate(tlsCert.Certificate[0]); parseErr == nil {
		tlsCert.Leaf = leaf
	}

	return &CertBundle{
		TLSCert:     tlsCert,
		CertPEM:     certPEM,
		KeyPEM:      keyPEM,
		Fingerprint: FingerprintDER(tlsCert.Certificate[0]),
	}, nil
}

// LoadCertFingerprint reads only the public PEM certificate and returns its lowercase hex SHA-256 DER fingerprint.
func LoadCertFingerprint(certPath string) (string, error) {
	certPEM, err := os.ReadFile(certPath)
	if err != nil {
		return "", fmt.Errorf("read cert %s: %w", certPath, err)
	}
	block, _ := pem.Decode(certPEM)
	if block == nil || len(block.Bytes) == 0 {
		return "", fmt.Errorf("invalid PEM certificate in %s", certPath)
	}
	return FingerprintDER(block.Bytes), nil
}

// LoadOrGenerate loads existing certPath/keyPath without overwriting them.
// If either file does not exist, generates a new self-signed ECDSA P-256 pair and persists it atomically.
func LoadOrGenerate(certPath, keyPath, keyReaderSID string) (*CertBundle, bool, error) {
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	if certErr == nil && keyErr == nil {
		bundle, err := LoadFromFiles(certPath, keyPath)
		if err != nil {
			return nil, false, err
		}
		return bundle, false, nil
	}
	if certErr != nil && !errors.Is(certErr, os.ErrNotExist) {
		return nil, false, fmt.Errorf("stat cert %s: %w", certPath, certErr)
	}
	if keyErr != nil && !errors.Is(keyErr, os.ErrNotExist) {
		return nil, false, fmt.Errorf("stat key %s: %w", keyPath, keyErr)
	}

	bundle, err := Regenerate(certPath, keyPath, keyReaderSID)
	if err != nil {
		return nil, false, err
	}
	return bundle, true, nil
}

// Regenerate generates a brand-new ECDSA P-256 certificate & private key and atomically writes both files.
func Regenerate(certPath, keyPath, keyReaderSID string) (*CertBundle, error) {
	bundle, err := GenerateSelfSigned()
	if err != nil {
		return nil, err
	}
	if err := savePairAtomic(certPath, keyPath, bundle.CertPEM, bundle.KeyPEM, keyReaderSID); err != nil {
		return nil, err
	}
	return bundle, nil
}

func savePairAtomic(certPath, keyPath string, certPEM, keyPEM []byte, keyReaderSID string) error {
	if err := writeFileAtomic(keyPath, keyPEM, 0o600, true, keyReaderSID); err != nil {
		return fmt.Errorf("save private key %s: %w", keyPath, err)
	}
	if err := writeFileAtomic(certPath, certPEM, 0o644, false, ""); err != nil {
		return fmt.Errorf("save certificate %s: %w", certPath, err)
	}
	return nil
}

func writeFileAtomic(targetPath string, content []byte, mode os.FileMode, restrictACL bool, keyReaderSID string) error {
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(dir, ".tls-*.tmp")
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

	_ = tmpFile.Chmod(mode)
	if _, err := tmpFile.Write(content); err != nil {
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

	if restrictACL {
		if err := applyPrivateKeyACL(tmpPath, keyReaderSID); err != nil {
			return fmt.Errorf("apply private key ACL: %w", err)
		}
	}

	if err := replaceFileAtomic(tmpPath, targetPath); err != nil {
		return err
	}
	cleanup = false

	// Re-apply restricted ACL after move as a defense-in-depth guarantee on Windows.
	if restrictACL {
		if err := applyPrivateKeyACL(targetPath, keyReaderSID); err != nil {
			return fmt.Errorf("verify private key ACL: %w", err)
		}
	}
	return nil
}

// CertStore holds the active TLS certificate in memory with concurrent read/write safety,
// enabling live certificate rotation via tls.Config.GetCertificate without restarting the server.
type CertStore struct {
	mu          sync.RWMutex
	cert        *tls.Certificate
	fingerprint string
}

// NewCertStore creates a CertStore initialized with bundle.
func NewCertStore(bundle *CertBundle) *CertStore {
	s := &CertStore{}
	if bundle != nil {
		c := bundle.TLSCert
		s.cert = &c
		s.fingerprint = bundle.Fingerprint
	}
	return s
}

// GetCertificate implements tls.Config.GetCertificate.
func (s *CertStore) GetCertificate(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	if s == nil {
		return nil, errors.New("cert store not initialized")
	}
	s.mu.RLock()
	cert := s.cert
	s.mu.RUnlock()
	if cert == nil {
		return nil, errors.New("no active TLS certificate")
	}
	return cert, nil
}

// Fingerprint returns the current certificate's 64-char lowercase hex SHA-256 fingerprint.
func (s *CertStore) Fingerprint() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.fingerprint
}

// Set swaps the active certificate and fingerprint immediately.
func (s *CertStore) Set(bundle *CertBundle) {
	if s == nil || bundle == nil {
		return
	}
	c := bundle.TLSCert
	s.mu.Lock()
	s.cert = &c
	s.fingerprint = bundle.Fingerprint
	s.mu.Unlock()
}

// ReloadFromFiles reloads certPath and keyPath from disk and updates the in-memory certificate.
// Returns true if the fingerprint changed.
func (s *CertStore) ReloadFromFiles(certPath, keyPath string) (bool, error) {
	bundle, err := LoadFromFiles(certPath, keyPath)
	if err != nil {
		return false, err
	}
	c := bundle.TLSCert
	s.mu.Lock()
	changed := s.fingerprint != bundle.Fingerprint
	s.cert = &c
	s.fingerprint = bundle.Fingerprint
	s.mu.Unlock()
	return changed, nil
}
