package pairing

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPairingEndpointsAndStatusJSON(t *testing.T) {
	seen := "2026-12-03T11:30:00Z"
	h := NewHandler(
		func() Info {
			return Info{
				APIKey:   "test-secret-key-1234",
				MAC:      "AA:BB:CC:DD:EE:FF",
				Hostname: "DESKTOP-TEST",
			}
		},
		func() Status {
			return Status{
				APIRunning:    true,
				Port:          47800,
				Error:         "",
				LastPhoneSeen: &seen,
				LastPhoneIP:   "192.168.1.50",
			}
		},
		nil,
		nil,
	)

	// GET /pair returns offline HTML without external URLs
	recPair := httptest.NewRecorder()
	h.ServeHTTP(recPair, httptest.NewRequest(http.MethodGet, "/pair", nil))
	if recPair.Code != http.StatusOK {
		t.Fatalf("GET /pair status=%d, want 200", recPair.Code)
	}
	body := recPair.Body.String()
	if strings.Contains(body, "http://") || strings.Contains(body, "https://") {
		t.Fatalf("GET /pair must be completely offline, found external URL")
	}
	if !strings.Contains(body, "DESKTOP-TEST") || !strings.Contains(body, "AA:BB:CC:DD:EE:FF") {
		t.Fatalf("GET /pair missing host info")
	}

	// GET /pair.css and /pair.js served from embed
	for _, tc := range []struct {
		path string
		ct   string
	}{
		{"/pair.css", "text/css"},
		{"/pair.js", "application/javascript"},
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Header().Get("Content-Type"), tc.ct) || rec.Body.Len() == 0 {
			t.Fatalf("GET %s failed: code=%d ct=%q len=%d", tc.path, rec.Code, rec.Header().Get("Content-Type"), rec.Body.Len())
		}
	}

	// GET /qr.png returns valid PNG header
	recQR := httptest.NewRecorder()
	h.ServeHTTP(recQR, httptest.NewRequest(http.MethodGet, "/qr.png", nil))
	if recQR.Code != http.StatusOK || recQR.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("GET /qr.png failed: code=%d ct=%q", recQR.Code, recQR.Header().Get("Content-Type"))
	}
	if recQR.Body.Len() < 8 || string(recQR.Body.Bytes()[:4]) != "\x89PNG" {
		t.Fatalf("GET /qr.png did not return PNG bytes")
	}

	// GET /status returns expected JSON shape
	recSt := httptest.NewRecorder()
	h.ServeHTTP(recSt, httptest.NewRequest(http.MethodGet, "/status", nil))
	if recSt.Code != http.StatusOK {
		t.Fatalf("GET /status code=%d, want 200", recSt.Code)
	}
	var got Status
	if err := json.Unmarshal(recSt.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode /status: %v", err)
	}
	if !got.APIRunning || got.Port != 47800 || got.Error != "" || got.LastPhoneIP != "192.168.1.50" || got.LastPhoneSeen == nil || *got.LastPhoneSeen != seen {
		t.Fatalf("unexpected /status payload: %+v", got)
	}
}

func TestPairingStatusNullWhenNoPhoneSeen(t *testing.T) {
	h := NewHandler(
		func() Info { return Info{APIKey: "k", Hostname: "PC"} },
		func() Status {
			return Status{
				APIRunning:    false,
				Port:          47800,
				Error:         "port 47800 被占用",
				LastPhoneSeen: nil,
				LastPhoneIP:   "",
			}
		},
		nil,
		nil,
	)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"lastPhoneSeen":null`) {
		t.Fatalf("expected explicit null lastPhoneSeen, got %s", rec.Body.String())
	}
}

func TestPairingQuitEndpointLoopbackOnly(t *testing.T) {
	called := make(chan struct{}, 1)
	h := NewHandler(
		func() Info { return Info{} },
		nil,
		func() { called <- struct{}{} },
		nil,
	)

	// Non-loopback must be rejected with 403
	reqExt := httptest.NewRequest(http.MethodPost, "/quit", nil)
	reqExt.RemoteAddr = "192.168.1.50:50000"
	recExt := httptest.NewRecorder()
	h.ServeHTTP(recExt, reqExt)
	if recExt.Code != http.StatusForbidden {
		t.Fatalf("non-loopback POST /quit code=%d, want 403", recExt.Code)
	}

	// Loopback must return 200 and invoke onQuit
	reqLocal := httptest.NewRequest(http.MethodPost, "/quit", nil)
	reqLocal.RemoteAddr = "127.0.0.1:50001"
	recLocal := httptest.NewRecorder()
	h.ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK {
		t.Fatalf("loopback POST /quit code=%d, want 200", recLocal.Code)
	}
	select {
	case <-called:
	case <-time.After(1 * time.Second):
		t.Fatalf("expected onQuit callback to be invoked")
	}
}

// TestPairingPreviewServer is skipped during normal `go test ./...` runs.
// Set WOL_PAIR_PREVIEW_ADDR (e.g. 127.0.0.1:47899) to serve mock states for screenshot comparison.
func TestPairingPreviewServer(t *testing.T) {
	addr := os.Getenv("WOL_PAIR_PREVIEW_ADDR")
	if addr == "" {
		t.Skip("set WOL_PAIR_PREVIEW_ADDR to run preview server")
	}

	mode := os.Getenv("WOL_PAIR_PREVIEW_MODE") // "running" (default) | "stopped"
	h := NewHandler(
		func() Info {
			return Info{
				APIKey:   "dp_live_9481a72c8a4f_demo_key_0123456789",
				MAC:      "AA:BB:CC:DD:EE:FF",
				Hostname: "DESKTOP-XXXX",
			}
		},
		func() Status {
			if mode == "stopped" {
				return Status{
					APIRunning:    false,
					Port:          47800,
					Error:         "port 47800 被占用",
					LastPhoneSeen: nil,
					LastPhoneIP:   "",
				}
			}
			seen := time.Now().Add(-3 * time.Second).UTC().Format(time.RFC3339)
			return Status{
				APIRunning:    true,
				Port:          47800,
				Error:         "",
				LastPhoneSeen: &seen,
				LastPhoneIP:   "192.168.1.50",
			}
		},
		nil,
		nil,
	)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listen %s: %v", addr, err)
	}
	defer ln.Close()
	srv := &http.Server{Handler: h}
	go func() {
		time.Sleep(25 * time.Second)
		_ = srv.Close()
	}()
	_ = srv.Serve(ln)
}
