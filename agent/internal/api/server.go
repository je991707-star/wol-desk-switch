package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"wolagent/internal/metrics"
	"wolagent/internal/power"
)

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
	HealthProvider HealthProvider
	Metrics        MetricsProvider
	Power          power.Controller
	Logger         *slog.Logger
}

func NewHandler(deps Dependencies) http.Handler {
	logger := deps.Logger
	if logger == nil {
		logger = slog.Default()
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		resp := deps.HealthProvider(r.Context())
		writeJSON(w, http.StatusOK, resp)
	})

	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		if !isAuthorized(r, deps.APIKey) {
			logger.Warn("rejected unauthorized GET /metrics", "remote", r.RemoteAddr)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		snap := deps.Metrics.GetSnapshot(r.Context())
		writeJSON(w, http.StatusOK, snap)
	})

	mux.HandleFunc("POST /power/shutdown", func(w http.ResponseWriter, r *http.Request) {
		if !isAuthorized(r, deps.APIKey) {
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
		if !isAuthorized(r, deps.APIKey) {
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
