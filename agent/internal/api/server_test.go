package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"rouse-host/internal/config"
	"rouse-host/internal/metrics"
	"rouse-host/internal/power"
	"rouse-host/internal/tlscert"
)

type stubMetrics struct {
	snap metrics.Snapshot
}

func (s stubMetrics) GetSnapshot(_ context.Context) metrics.Snapshot {
	return s.snap
}

type stubPower struct {
	shutdownErr error
	cancelRes   power.CancelResult
	cancelErr   error
}

func (s stubPower) Shutdown() error { return s.shutdownErr }
func (s stubPower) Cancel() (power.CancelResult, error) {
	return s.cancelRes, s.cancelErr
}

func loadGolden(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return strings.TrimSpace(string(b))
}

func ptrF(v float64) *float64 { return &v }
func ptrI(v int64) *int64     { return &v }
func ptrS(v string) *string   { return &v }

func TestHealthMatchesDotNetGolden(t *testing.T) {
	h := NewHandler(Dependencies{
		APIKey: "secret-key",
		HealthProvider: func(_ context.Context) HealthResponse {
			return HealthResponse{
				Hostname:  "DESKTOP-EXAMPLE",
				MAC:       "02:00:00:00:00:01",
				UptimeSec: 6540,
			}
		},
		Metrics: stubMetrics{},
		Power:   stubPower{},
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	got := strings.TrimSpace(rec.Body.String())
	want := loadGolden(t, "health.golden.json")
	if got != want {
		t.Fatalf("GET /health JSON mismatch:\ngot:  %s\nwant: %s", got, want)
	}
}

func TestMetricsMatchesDotNetGoldenFullAndNulls(t *testing.T) {
	fullSnap := metrics.Snapshot{
		Ts:  "2026-12-03T08:00:00Z",
		CPU: &metrics.CPUMetrics{Usage: ptrF(23.5), Name: ptrS("AMD Ryzen 5 3600")},
		Mem: &metrics.MemMetrics{UsedMB: 14200, TotalMB: 32768},
		GPU: &metrics.GPUMetrics{
			Name:        ptrS("NVIDIA GeForce RTX 3060 Ti"),
			Usage:       ptrF(8.0),
			VramUsedMB:  ptrI(1800),
			VramTotalMB: ptrI(8192),
			TempC:       ptrF(41.0),
		},
		Disks:     []metrics.DiskMetrics{{Name: "C:", UsedGB: 410.2, TotalGB: 931.5}},
		Net:       &metrics.NetMetrics{RxKBps: 120.5, TxKBps: 8.1},
		UptimeSec: 3600,
	}

	hFull := NewHandler(Dependencies{
		APIKey:         "test-api-key",
		HealthProvider: func(context.Context) HealthResponse { return HealthResponse{} },
		Metrics:        stubMetrics{snap: fullSnap},
		Power:          stubPower{},
	})

	req := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req.Header.Set("X-API-Key", "test-api-key")
	rec := httptest.NewRecorder()
	hFull.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), loadGolden(t, "metrics_full.golden.json"); got != want {
		t.Fatalf("GET /metrics full JSON mismatch:\ngot:  %s\nwant: %s", got, want)
	}

	nullSnap := metrics.Snapshot{
		Ts:  "2026-12-03T08:00:00Z",
		CPU: &metrics.CPUMetrics{Usage: ptrF(23.5), Name: ptrS("AMD Ryzen 5 3600")},
		Mem: &metrics.MemMetrics{UsedMB: 14200, TotalMB: 32768},
		GPU: &metrics.GPUMetrics{
			Name:        ptrS("Intel UHD Graphics"),
			Usage:       ptrF(8.0),
			VramUsedMB:  nil,
			VramTotalMB: nil,
			TempC:       nil,
		},
		Disks:     []metrics.DiskMetrics{{Name: "C:", UsedGB: 410.2, TotalGB: 931.5}},
		Net:       nil,
		UptimeSec: 3600,
	}

	hNulls := NewHandler(Dependencies{
		APIKey:         "test-api-key",
		HealthProvider: func(context.Context) HealthResponse { return HealthResponse{} },
		Metrics:        stubMetrics{snap: nullSnap},
		Power:          stubPower{},
	})

	// Also verify legacy X-Token header compatibility
	req2 := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	req2.Header.Set("X-Token", "test-api-key")
	rec2 := httptest.NewRecorder()
	hNulls.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusOK {
		t.Fatalf("status=%d with legacy X-Token, want 200", rec2.Code)
	}
	if got, want := strings.TrimSpace(rec2.Body.String()), loadGolden(t, "metrics_nulls.golden.json"); got != want {
		t.Fatalf("GET /metrics nulls JSON mismatch:\ngot:  %s\nwant: %s", got, want)
	}
}

func TestAuthRejectsMissingOrWrongKeyAndAcceptsLegacyXToken(t *testing.T) {
	h := NewHandler(Dependencies{
		APIKey:         "my-secret",
		HealthProvider: func(context.Context) HealthResponse { return HealthResponse{} },
		Metrics:        stubMetrics{},
		Power:          stubPower{cancelRes: power.CancelResult{Cancelled: true}},
	})

	for _, tc := range []struct {
		method string
		path   string
		header string
		value  string
		want   int
	}{
		{http.MethodGet, "/metrics", "", "", http.StatusUnauthorized},
		{http.MethodGet, "/metrics", "X-API-Key", "wrong", http.StatusUnauthorized},
		{http.MethodGet, "/metrics", "X-API-Key", "my-secret", http.StatusOK},
		{http.MethodGet, "/metrics", "X-Token", "my-secret", http.StatusOK},
		{http.MethodPost, "/power/shutdown", "", "", http.StatusUnauthorized},
		{http.MethodPost, "/power/shutdown", "X-API-Key", "wrong", http.StatusUnauthorized},
		{http.MethodPost, "/power/shutdown", "X-API-Key", "my-secret", http.StatusOK},
		{http.MethodPost, "/power/shutdown", "X-Token", "my-secret", http.StatusOK},
		{http.MethodPost, "/power/cancel", "X-API-Key", "my-secret", http.StatusOK},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		if tc.header != "" {
			req.Header.Set(tc.header, tc.value)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s %s (%s=%s): got %d, want %d", tc.method, tc.path, tc.header, tc.value, rec.Code, tc.want)
		}
		if tc.want == http.StatusUnauthorized && rec.Body.Len() != 0 {
			t.Errorf("%s %s 401 should have empty body, got %q", tc.method, tc.path, rec.Body.String())
		}
	}
}

func TestPowerReturns501WhenUnsupported(t *testing.T) {
	h := NewHandler(Dependencies{
		APIKey:         "key",
		HealthProvider: func(context.Context) HealthResponse { return HealthResponse{} },
		Metrics:        stubMetrics{},
		Power:          stubPower{shutdownErr: power.ErrNotSupported, cancelErr: power.ErrNotSupported},
	})

	for _, path := range []string{"/power/shutdown", "/power/cancel"} {
		req := httptest.NewRequest(http.MethodPost, path, nil)
		req.Header.Set("X-API-Key", "key")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotImplemented {
			t.Errorf("POST %s: got %d, want 501", path, rec.Code)
		}
	}
}

func TestPhoneTrackerRecordsNonLoopbackHealthAndMetrics(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	tracker := NewPhoneTracker()
	tracker.nowFunc = func() time.Time { return now }

	h := NewHandler(Dependencies{
		APIKey:         "secret",
		HealthProvider: func(context.Context) HealthResponse { return HealthResponse{Hostname: "PC"} },
		Metrics:        stubMetrics{},
		Power:          stubPower{},
		PhoneTracker:   tracker,
	})

	// 1. Loopback requests must be ignored
	for _, addr := range []string{"127.0.0.1:54321", "[::1]:54321"} {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		req.RemoteAddr = addr
		h.ServeHTTP(httptest.NewRecorder(), req)
	}
	if seen, ip := tracker.Last(); !seen.IsZero() || ip != "" {
		t.Fatalf("loopback should be ignored, got seen=%v ip=%q", seen, ip)
	}

	// 2. Unauthorized /metrics must be ignored
	reqUnauth := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqUnauth.RemoteAddr = "192.168.1.99:55555"
	h.ServeHTTP(httptest.NewRecorder(), reqUnauth)
	if seen, ip := tracker.Last(); !seen.IsZero() || ip != "" {
		t.Fatalf("unauthorized /metrics should be ignored, got seen=%v ip=%q", seen, ip)
	}

	// 3. Non-loopback /health records phone IP & timestamp
	reqHealth := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqHealth.RemoteAddr = "192.168.1.50:49152"
	h.ServeHTTP(httptest.NewRecorder(), reqHealth)
	if seen, ip := tracker.Last(); !seen.Equal(now) || ip != "192.168.1.50" {
		t.Fatalf("got seen=%v ip=%q, want %v 192.168.1.50", seen, ip, now)
	}

	// 4. Authorized /metrics from IPv4-mapped IPv6 updates timestamp & normalizes IP
	now = now.Add(5 * time.Second)
	reqMetrics := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	reqMetrics.RemoteAddr = "[::ffff:192.168.1.51]:49153"
	reqMetrics.Header.Set("X-API-Key", "secret")
	h.ServeHTTP(httptest.NewRecorder(), reqMetrics)
	if seen, ip := tracker.Last(); !seen.Equal(now) || ip != "192.168.1.51" {
		t.Fatalf("got seen=%v ip=%q, want %v 192.168.1.51", seen, ip, now)
	}
}

func TestAPIKeyRotationImmediateAndConcurrentSafe(t *testing.T) {
	oldKey := "11111111111111111111111111111111"
	newKey := "22222222222222222222222222222222"
	ks := config.NewKeyStore(oldKey)

	h := NewHandler(Dependencies{
		APIKeyProvider: ks.Get,
		HealthProvider: func(context.Context) HealthResponse {
			return HealthResponse{Hostname: "DESKTOP-TEST", MAC: "02:00:00:00:00:01", UptimeSec: 100}
		},
		Metrics: stubMetrics{},
		Power:   stubPower{cancelRes: power.CancelResult{Cancelled: true}},
	})

	call := func(method, path, key string) int {
		req := httptest.NewRequest(method, path, nil)
		if key != "" {
			req.Header.Set("X-API-Key", key)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	// Before rotation: old key passes, new key fails, /health passes
	if code := call(http.MethodGet, "/metrics", oldKey); code != http.StatusOK {
		t.Fatalf("before rotation oldKey /metrics=%d, want 200", code)
	}
	if code := call(http.MethodGet, "/metrics", newKey); code != http.StatusUnauthorized {
		t.Fatalf("before rotation newKey /metrics=%d, want 401", code)
	}
	if code := call(http.MethodGet, "/health", ""); code != http.StatusOK {
		t.Fatalf("before rotation /health=%d, want 200", code)
	}

	// Rotate key immediately without restarting server
	ks.Set(newKey)

	// After rotation: old key returns 401 on all authenticated endpoints, new key returns 200, /health unaffected
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/metrics"},
		{http.MethodPost, "/power/shutdown"},
		{http.MethodPost, "/power/cancel"},
	} {
		if code := call(tc.method, tc.path, oldKey); code != http.StatusUnauthorized {
			t.Errorf("after rotation oldKey %s %s=%d, want 401", tc.method, tc.path, code)
		}
		if code := call(tc.method, tc.path, newKey); code != http.StatusOK {
			t.Errorf("after rotation newKey %s %s=%d, want 200", tc.method, tc.path, code)
		}
	}
	if code := call(http.MethodGet, "/health", ""); code != http.StatusOK {
		t.Fatalf("after rotation /health=%d, want 200", code)
	}

	// Concurrent reads + rotations must be race-free
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				k := oldKey
				if i%2 == 0 {
					k = newKey
				}
				code := call(http.MethodGet, "/metrics", k)
				if code != http.StatusOK && code != http.StatusUnauthorized {
					t.Errorf("worker %d unexpected status %d", id, code)
				}
			}
		}(g)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			if i%2 == 0 {
				ks.Set(oldKey)
			} else {
				ks.Set(newKey)
			}
		}
	}()
	wg.Wait()
}

func TestHTTPAndHTTPSReturnIdenticalResponsesAndAllowHTTPFalseDisablesHTTP(t *testing.T) {
	bundle, err := tlscert.GenerateSelfSigned()
	if err != nil {
		t.Fatalf("GenerateSelfSigned: %v", err)
	}
	certStore := tlscert.NewCertStore(bundle)

	handler := NewHandler(Dependencies{
		APIKey: "secret-dual-key",
		HealthProvider: func(context.Context) HealthResponse {
			return HealthResponse{Hostname: "DESKTOP-DUAL", MAC: "02:00:00:00:00:01", UptimeSec: 42}
		},
		Metrics: stubMetrics{snap: metrics.Snapshot{Ts: "2026-12-06T00:00:00Z", UptimeSec: 42}},
		Power:   stubPower{cancelRes: power.CancelResult{Cancelled: true}},
	})

	// 1. allow_http=true -> both HTTP and HTTPS serve identical responses
	dual, err := StartServers(ServerConfig{
		HTTPAddr:       "127.0.0.1:0",
		HTTPSAddr:      "127.0.0.1:0",
		AllowHTTP:      true,
		GetCertificate: certStore.GetCertificate,
		Handler:        handler,
	})
	if err != nil {
		t.Fatalf("StartServers allow_http=true: %v", err)
	}
	defer dual.Shutdown(context.Background())

	httpsClient := &http.Client{
		Timeout: 3 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: true,
				MinVersion:         tls.VersionTLS12,
				VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
					if len(rawCerts) == 0 || tlscert.FingerprintDER(rawCerts[0]) != bundle.Fingerprint {
						return errors.New("cert mismatch")
					}
					return nil
				},
			},
		},
	}
	httpClient := &http.Client{Timeout: 3 * time.Second}

	for _, tc := range []struct {
		method string
		path   string
		key    string
	}{
		{http.MethodGet, "/health", ""},
		{http.MethodGet, "/metrics", "secret-dual-key"},
		{http.MethodGet, "/metrics", "wrong-key"},
	} {
		reqHTTP, _ := http.NewRequest(tc.method, "http://"+dual.HTTPAddr+tc.path, nil)
		reqHTTPS, _ := http.NewRequest(tc.method, "https://"+dual.HTTPSAddr+tc.path, nil)
		if tc.key != "" {
			reqHTTP.Header.Set("X-API-Key", tc.key)
			reqHTTPS.Header.Set("X-API-Key", tc.key)
		}
		resHTTP, err := httpClient.Do(reqHTTP)
		if err != nil {
			t.Fatalf("HTTP %s %s: %v", tc.method, tc.path, err)
		}
		bodyHTTP, _ := io.ReadAll(resHTTP.Body)
		resHTTP.Body.Close()

		resHTTPS, err := httpsClient.Do(reqHTTPS)
		if err != nil {
			t.Fatalf("HTTPS %s %s: %v", tc.method, tc.path, err)
		}
		bodyHTTPS, _ := io.ReadAll(resHTTPS.Body)
		resHTTPS.Body.Close()

		if resHTTP.StatusCode != resHTTPS.StatusCode || string(bodyHTTP) != string(bodyHTTPS) {
			t.Fatalf("%s %s mismatch:\nHTTP:  %d %s\nHTTPS: %d %s",
				tc.method, tc.path, resHTTP.StatusCode, string(bodyHTTP), resHTTPS.StatusCode, string(bodyHTTPS))
		}
	}

	// 2. allow_http=false -> HTTP listener is NOT opened, HTTPS still works
	// Reserve a free port, close it, and pass it as HTTPAddr with AllowHTTP=false.
	probeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	unusedHTTPAddr := probeLn.Addr().String()
	_ = probeLn.Close()

	httpsOnly, err := StartServers(ServerConfig{
		HTTPAddr:       unusedHTTPAddr,
		HTTPSAddr:      "127.0.0.1:0",
		AllowHTTP:      false,
		GetCertificate: certStore.GetCertificate,
		Handler:        handler,
	})
	if err != nil {
		t.Fatalf("StartServers allow_http=false: %v", err)
	}
	defer httpsOnly.Shutdown(context.Background())

	if httpsOnly.HTTPAddr != "" {
		t.Fatalf("expected HTTPAddr to be empty when allow_http=false, got %q", httpsOnly.HTTPAddr)
	}
	if _, err := httpClient.Get("http://" + unusedHTTPAddr + "/health"); err == nil {
		t.Fatalf("expected HTTP port %s to remain closed when allow_http=false", unusedHTTPAddr)
	}
	resp, err := httpsClient.Get("https://" + httpsOnly.HTTPSAddr + "/health")
	if err != nil {
		t.Fatalf("expected HTTPS /health to succeed when allow_http=false: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("HTTPS /health status=%d, want 200", resp.StatusCode)
	}
}
