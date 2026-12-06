package tlscert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadOrGenerateCreatesP256CertAndDoesNotOverwriteExisting(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, CertFileName)
	keyPath := filepath.Join(dir, KeyFileName)

	b1, created1, err := LoadOrGenerate(certPath, keyPath, "")
	if err != nil {
		t.Fatalf("LoadOrGenerate first: %v", err)
	}
	if !created1 {
		t.Fatalf("expected created=true on first run")
	}
	if len(b1.Fingerprint) != 64 || strings.ToLower(b1.Fingerprint) != b1.Fingerprint {
		t.Fatalf("expected 64-char lowercase hex fingerprint, got %q", b1.Fingerprint)
	}
	if b1.TLSCert.Leaf == nil {
		t.Fatalf("expected parsed leaf cert")
	}
	ecPub, ok := b1.TLSCert.Leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || ecPub.Curve != elliptic.P256() {
		t.Fatalf("expected ECDSA P-256 public key, got %T", b1.TLSCert.Leaf.PublicKey)
	}
	if dur := b1.TLSCert.Leaf.NotAfter.Sub(b1.TLSCert.Leaf.NotBefore); dur < 9*365*24*time.Hour {
		t.Fatalf("expected ~10-year validity, got %v", dur)
	}

	// Second call must preserve existing cert without overwriting
	b2, created2, err := LoadOrGenerate(certPath, keyPath, "")
	if err != nil {
		t.Fatalf("LoadOrGenerate second: %v", err)
	}
	if created2 {
		t.Fatalf("expected created=false when cert already exists")
	}
	if b2.Fingerprint != b1.Fingerprint {
		t.Fatalf("existing cert was overwritten: got %s want %s", b2.Fingerprint, b1.Fingerprint)
	}

	// Regenerate produces a new cert and ReloadFromFiles updates CertStore live
	store := NewCertStore(b1)
	b3, err := Regenerate(certPath, keyPath, "")
	if err != nil {
		t.Fatalf("Regenerate: %v", err)
	}
	if b3.Fingerprint == b1.Fingerprint {
		t.Fatalf("expected regenerated cert to have a different fingerprint")
	}
	changed, err := store.ReloadFromFiles(certPath, keyPath)
	if err != nil || !changed || store.Fingerprint() != b3.Fingerprint {
		t.Fatalf("ReloadFromFiles: changed=%v err=%v fp=%s want=%s", changed, err, store.Fingerprint(), b3.Fingerprint)
	}

	// Verify no leftover temp files
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected only server.crt and server.key, got %d files", len(entries))
	}
}

func TestPinnedTLSConnectionAndTLS11Rejected(t *testing.T) {
	b1, err := GenerateSelfSigned()
	if err != nil {
		t.Fatalf("GenerateSelfSigned: %v", err)
	}
	store := NewCertStore(b1)

	rawLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	tlsLn := tls.NewListener(rawLn, &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: store.GetCertificate,
	})
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}),
	}
	go func() { _ = srv.Serve(tlsLn) }()
	defer srv.Close()
	serverURL := "https://" + rawLn.Addr().String()

	makePinnedClient := func(expectedFP string, maxVersion uint16) *http.Client {
		return &http.Client{
			Timeout: 3 * time.Second,
			Transport: &http.Transport{
				TLSClientConfig: &tls.Config{
					InsecureSkipVerify: true, // Pinning verified explicitly in VerifyPeerCertificate
					MinVersion:         tls.VersionTLS10,
					MaxVersion:         maxVersion,
					VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
						if len(rawCerts) == 0 {
							return errors.New("no peer cert")
						}
						got := FingerprintDER(rawCerts[0])
						if got != expectedFP {
							return errors.New("fingerprint mismatch")
						}
						return nil
					},
				},
			},
		}
	}

	// 1. Correct fingerprint + TLS 1.2 succeeds
	resp, err := makePinnedClient(b1.Fingerprint, tls.VersionTLS12).Get(serverURL)
	if err != nil {
		t.Fatalf("expected pinned TLS 1.2 request to succeed: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("unexpected response: %d %q", resp.StatusCode, string(body))
	}

	// 2. Wrong fingerprint is rejected
	wrongFP := strings.Repeat("0", 64)
	if _, err := makePinnedClient(wrongFP, tls.VersionTLS12).Get(serverURL); err == nil {
		t.Fatalf("expected wrong fingerprint to be rejected")
	}

	// 3. TLS 1.1 client is rejected by server MinVersion TLS 1.2
	if _, err := makePinnedClient(b1.Fingerprint, tls.VersionTLS11).Get(serverURL); err == nil {
		t.Fatalf("expected TLS 1.1 connection to be rejected")
	}

	// 4. Hot-rotate certificate via CertStore.Set without restarting server:
	//    old fingerprint is rejected, new fingerprint succeeds!
	b2, err := GenerateSelfSigned()
	if err != nil {
		t.Fatalf("GenerateSelfSigned b2: %v", err)
	}
	store.Set(b2)

	if _, err := makePinnedClient(b1.Fingerprint, tls.VersionTLS12).Get(serverURL); err == nil {
		t.Fatalf("expected old fingerprint to be rejected after hot cert rotation")
	}
	resp2, err := makePinnedClient(b2.Fingerprint, tls.VersionTLS12).Get(serverURL)
	if err != nil {
		t.Fatalf("expected new fingerprint to succeed after hot cert rotation: %v", err)
	}
	resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("unexpected status after rotation: %d", resp2.StatusCode)
	}
}
