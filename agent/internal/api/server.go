package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"rouse-host/internal/metrics"
	"rouse-host/internal/power"
)

// PhoneTracker records the last non-loopback phone /health or /metrics request in memory.
type PhoneTracker struct {
	mu       sync.RWMutex
	lastSeen time.Time
	lastIP   string
	nowFunc  func() time.Time
}

func NewPhoneTracker() *PhoneTracker {
	return &PhoneTracker{nowFunc: time.Now}
}

func (p *PhoneTracker) RecordRequest(remoteAddr string) {
	if p == nil {
		return
	}
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		return
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}

	nowFn := p.nowFunc
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn().UTC()

	p.mu.Lock()
	p.lastSeen = now
	p.lastIP = ip.String()
	p.mu.Unlock()
}

func (p *PhoneTracker) Last() (time.Time, string) {
	if p == nil {
		return time.Time{}, ""
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.lastSeen, p.lastIP
}

type HealthResponse struct {
	Hostname  string `json:"hostname"`
	MAC       string `json:"mac"`
	UptimeSec int64  `json:"uptimeSec"`
}

type MetricsProvider interface {
	GetSnapshot(ctx context.Context) metrics.Snapshot
}

type HealthProvider func(ctx context.Context) HealthResponse

type Dependencies struct {
	APIKey         string
	APIKeyProvider func() string
	HealthProvider HealthProvider
	Metrics        MetricsProvider
	Power          power.Controller
	PhoneTracker   *PhoneTracker
	Logger         *slog.Logger
}

func NewHandler(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	currentAPIKey := func() string {
		if deps.APIKeyProvider != nil {
			return deps.APIKeyProvider()
		}
		return deps.APIKey
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		deps.PhoneTracker.RecordRequest(r.RemoteAddr)
		resp := deps.HealthProvider(r.Context())
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		if !isAuthorized(r, currentAPIKey()) {
			logger.Warn("rejected unauthorized GET /metrics", "remote", r.RemoteAddr)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		deps.PhoneTracker.RecordRequest(r.RemoteAddr)
		snap := deps.Metrics.GetSnapshot(r.Context())
		writeJSON(w, http.StatusOK, snap)
	})

	mux.HandleFunc("POST /power/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if !isAuthorized(r, currentAPIKey()) {
			logger.Warn("rejected unauthorized POST /power/shutdown", "remote", r.RemoteAddr)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		logger.Info("authorized POST /power/shutdown", "remote", r.RemoteAddr)
		err := deps.Power.Shutdown()
		if err != nil {
			if errors.Is(err, power.ErrNotSupported) {
				writeJSON(w, http.StatusNotImplemented, map[string]any{
					"status":  "not_supported",
					"message": err.Error(),
				})
				return
			}
			logger.Error("shutdown failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"title":  "Failed to schedule shutdown",
				"detail": err.Error(),
				"status": http.StatusInternalServerError,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":   "shutting_down",
			"delaySec": 10,
		})
	})

	mux.HandleFunc("POST /power/cancel", func(w http.ResponseWriter, r *http.Request) {
		if !isAuthorized(r, currentAPIKey()) {
			logger.Warn("rejected unauthorized POST /power/cancel", "remote", r.RemoteAddr)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		logger.Info("authorized POST /power/cancel", "remote", r.RemoteAddr)
		res, err := deps.Power.Cancel()
		if err != nil {
			if errors.Is(err, power.ErrNotSupported) {
				writeJSON(w, http.StatusNotImplemented, map[string]any{
					"status":  "not_supported",
					"message": err.Error(),
				})
				return
			}
			logger.Error("cancel shutdown failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"title":  "Failed to cancel shutdown",
				"detail": err.Error(),
				"status": http.StatusInternalServerError,
			})
			return
		}
		if !res.Cancelled {
			writeJSON(w, http.StatusOK, map[string]any{
				"status":   "no_pending_shutdown",
				"exitCode": res.ExitCode,
				"message":  res.Message,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "cancelled",
		})
	})

	return mux
}

func isAuthorized(r *http.Request, expectedKey string) bool {
	expected := strings.TrimSpace(expectedKey)
	if expected == "" {
		return false
	}

	provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if provided == "" {
		provided = strings.TrimSpace(r.Header.Get("X-Token"))
	}
	if provided == "" {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(payload)
}
