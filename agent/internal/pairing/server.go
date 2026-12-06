package pairing

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"image/color"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"rouse-host/internal/admin"
	"rouse-host/internal/diagnostics"
	"rouse-host/internal/tlscert"
	"rouse-host/internal/version"
)

const (
	ListenAddr    = "127.0.0.1:47802"
	PairURL       = "http://127.0.0.1:47802/pair"
	RegenURL      = "http://127.0.0.1:47802/pair?regen=1"
	DiagURL       = "http://127.0.0.1:47802/pair#diagnostics"
	QuitURL       = "http://127.0.0.1:47802/quit"
	ReloadKeyURL  = "http://127.0.0.1:47802/reload-key"
	ReloadCertURL = "http://127.0.0.1:47802/reload-cert"
)

//go:embed assets/pair.html assets/pair.css assets/pair.js
var assetFS embed.FS

var (
	pairPageTmpl = template.Must(template.ParseFS(assetFS, "assets/pair.html"))
	qrFgColor    = color.RGBA{R: 0x1A, G: 0x1A, B: 0x18, A: 0xFF}
	qrBgColor    = color.RGBA{R: 0xEF, G: 0xED, B: 0xE7, A: 0xFF}
)

type Info struct {
	V          int    `json:"v"`
	APIKey     string `json:"apiKey"`
	MAC        string `json:"mac"`
	Hostname   string `json:"hostname"`
	CertSHA256 string `json:"cert_sha256,omitempty"`
}

type Status struct {
	APIRunning    bool    `json:"apiRunning"`
	Port          int     `json:"port"`
	Error         string  `json:"error"`
	LastPhoneSeen *string `json:"lastPhoneSeen"`
	LastPhoneIP   string  `json:"lastPhoneIp"`
}

type InfoProvider func() Info
type StatusProvider func() Status
type FixFunc func(ctx context.Context, id string) error

type RegenKeyFunc func(ctx context.Context) (string, error)
type ReloadKeyFunc func() error
type RegenCertFunc func(ctx context.Context) (string, error)
type ReloadCertFunc func() error

type Options struct {
	InfoProvider   InfoProvider
	StatusProvider StatusProvider
	DiagChecker    diagnostics.Checker
	DiagFixer      FixFunc
	OnDiagUpdated  func(report diagnostics.Report)
	OnRegenKey     RegenKeyFunc
	OnReloadKey    ReloadKeyFunc
	OnRegenCert    RegenCertFunc
	OnReloadCert   ReloadCertFunc
	OnQuit         func()
	Logger         *slog.Logger
}

type pageData struct {
	Info
	CertShort  string
	APIRunning bool
	Port       int
	Error      string
	Version    string
}

type fixRequest struct {
	ID string `json:"id"`
}

type fixResponse struct {
	Status  string              `json:"status"`
	Message string              `json:"message,omitempty"`
	Report  *diagnostics.Report `json:"report,omitempty"`
}

type regenKeyResponse struct {
	Status  string `json:"status"`
	APIKey  string `json:"apiKey,omitempty"`
	Message string `json:"message,omitempty"`
}

type regenCertResponse struct {
	Status     string `json:"status"`
	CertSHA256 string `json:"cert_sha256,omitempty"`
	CertShort  string `json:"certShort,omitempty"`
	Message    string `json:"message,omitempty"`
}

type Server struct {
	srv    *http.Server
	logger *slog.Logger
}

func isLoopbackRemote(remoteAddr string) bool {
	host := strings.TrimSpace(remoteAddr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHost(hostHeader string) bool {
	h := strings.TrimSpace(hostHeader)
	if h == "" {
		return false
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func isValidLocalRequest(r *http.Request, requireSameOrigin bool) bool {
	if !isLoopbackRemote(r.RemoteAddr) {
		return false
	}
	if !isLoopbackHost(r.Host) {
		return false
	}
	if sfs := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); sfs != "" {
		if !strings.EqualFold(sfs, "same-origin") && !strings.EqualFold(sfs, "none") {
			return false
		}
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Scheme, "http") || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	} else if requireSameOrigin {
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func NewHandler(opts Options) http.Handler {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	infoProvider := opts.InfoProvider
	if infoProvider == nil {
		infoProvider = func() Info { return Info{} }
	}
	statusProvider := opts.StatusProvider
	if statusProvider == nil {
		statusProvider = func() Status {
			return Status{APIRunning: true, Port: 47800}
		}
	}

	cssBytes, _ := assetFS.ReadFile("assets/pair.css")
	jsBytes, _ := assetFS.ReadFile("assets/pair.js")

	var fixMu sync.Mutex
	var regenMu sync.Mutex
	var certMu sync.Mutex

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/pair", http.StatusFound)
	})
	mux.HandleFunc("GET /pair", func(w http.ResponseWriter, r *http.Request) {
		info := infoProvider()
		st := statusProvider()
		if st.Port == 0 {
			st.Port = 47800
		}
		data := pageData{
			Info:       info,
			CertShort:  tlscert.ShortFingerprint(info.CertSHA256),
			APIRunning: st.APIRunning,
			Port:       st.Port,
			Error:      st.Error,
			Version:    version.Clean(version.Version),
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := pairPageTmpl.Execute(w, data); err != nil {
			logger.Error("render pair page failed", "err", err)
		}
	})
	mux.HandleFunc("GET /pair.css", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(cssBytes)
	})
	mux.HandleFunc("GET /pair.js", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(jsBytes)
	})
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		st := statusProvider()
		if st.Port == 0 {
			st.Port = 47800
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("GET /diagnostics", func(w http.ResponseWriter, r *http.Request) {
		if !isValidLocalRequest(r, false) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if opts.DiagChecker == nil {
			writeJSON(w, http.StatusOK, diagnostics.Report{
				Supported: false,
				Message:   "此平台不支援 Windows WOL 檢查",
				CheckedAt: time.Now().UTC().Format(time.RFC3339),
			})
			return
		}
		rep := opts.DiagChecker.Run(r.Context())
		if opts.OnDiagUpdated != nil && rep.Supported {
			opts.OnDiagUpdated(rep)
		}
		writeJSON(w, http.StatusOK, rep)
	})
	mux.HandleFunc("POST /diagnostics/fix", func(w http.ResponseWriter, r *http.Request) {
		if !isValidLocalRequest(r, true) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		var req fixRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 4096))
		if err := dec.Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, fixResponse{
				Status:  "error",
				Message: "無效的請求格式",
			})
			return
		}
		req.ID = strings.TrimSpace(req.ID)
		if !diagnostics.IsValidFixID(req.ID) {
			writeJSON(w, http.StatusBadRequest, fixResponse{
				Status:  "error",
				Message: "無效的修正項目",
			})
			return
		}
		if opts.DiagFixer == nil {
			writeJSON(w, http.StatusNotImplemented, fixResponse{
				Status:  "error",
				Message: "此平台不支援自動修正",
			})
			return
		}

		if !fixMu.TryLock() {
			writeJSON(w, http.StatusConflict, fixResponse{
				Status:  "busy",
				Message: "正在執行其他修正，請稍候",
			})
			return
		}
		defer fixMu.Unlock()

		logger.Info("invoking elevated WOL diagnostics fix", "id", req.ID)
		err := opts.DiagFixer(r.Context(), req.ID)
		if errors.Is(err, diagnostics.ErrCancelled) {
			writeJSON(w, http.StatusOK, fixResponse{
				Status:  "cancelled",
				Message: "已取消",
			})
			return
		}

		var repPtr *diagnostics.Report
		if opts.DiagChecker != nil {
			rep := opts.DiagChecker.Run(r.Context())
			repPtr = &rep
			if opts.OnDiagUpdated != nil && rep.Supported {
				opts.OnDiagUpdated(rep)
			}
		}

		if err != nil {
			logger.Warn("WOL diagnostics fix failed", "id", req.ID, "err", err)
			writeJSON(w, http.StatusInternalServerError, fixResponse{
				Status:  "error",
				Message: err.Error(),
				Report:  repPtr,
			})
			return
		}

		writeJSON(w, http.StatusOK, fixResponse{
			Status:  "ok",
			Message: "修正完成",
			Report:  repPtr,
		})
	})
	mux.HandleFunc("POST /api-key/regenerate", func(w http.ResponseWriter, r *http.Request) {
		if !isValidLocalRequest(r, true) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if opts.OnRegenKey == nil {
			writeJSON(w, http.StatusNotImplemented, regenKeyResponse{
				Status:  "error",
				Message: "尚未啟用重新產生 API Key 功能",
			})
			return
		}
		if !regenMu.TryLock() {
			writeJSON(w, http.StatusConflict, regenKeyResponse{
				Status:  "busy",
				Message: "正在重新產生 API Key，請稍候",
			})
			return
		}
		defer regenMu.Unlock()

		newKey, err := opts.OnRegenKey(r.Context())
		if errors.Is(err, admin.ErrCancelled) {
			writeJSON(w, http.StatusOK, regenKeyResponse{
				Status:  "cancelled",
				Message: "已取消",
			})
			return
		}
		if err != nil {
			logger.Warn("regenerate API key failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, regenKeyResponse{
				Status:  "error",
				Message: err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, regenKeyResponse{
			Status:  "ok",
			APIKey:  newKey,
			Message: "已重新產生，請用手機重新掃描 QR Code",
		})
	})
	mux.HandleFunc("POST /reload-key", func(w http.ResponseWriter, r *http.Request) {
		if !isValidLocalRequest(r, false) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if opts.OnReloadKey == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{
				"status": "error",
			})
			return
		}
		if err := opts.OnReloadKey(); err != nil {
			logger.Warn("reload API key failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"status":  "error",
				"message": err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ok",
		})
	})
	mux.HandleFunc("POST /cert/regenerate", func(w http.ResponseWriter, r *http.Request) {
		if !isValidLocalRequest(r, true) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if opts.OnRegenCert == nil {
			writeJSON(w, http.StatusNotImplemented, regenCertResponse{
				Status:  "error",
				Message: "尚未啟用重新產生憑證功能",
			})
			return
		}
		if !certMu.TryLock() {
			writeJSON(w, http.StatusConflict, regenCertResponse{
				Status:  "busy",
				Message: "正在重新產生憑證，請稍候",
			})
			return
		}
		defer certMu.Unlock()

		newFP, err := opts.OnRegenCert(r.Context())
		if errors.Is(err, admin.ErrCancelled) {
			writeJSON(w, http.StatusOK, regenCertResponse{
				Status:  "cancelled",
				Message: "已取消",
			})
			return
		}
		if err != nil {
			logger.Warn("regenerate TLS cert failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, regenCertResponse{
				Status:  "error",
				Message: err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, regenCertResponse{
			Status:     "ok",
			CertSHA256: newFP,
			CertShort:  tlscert.ShortFingerprint(newFP),
			Message:    "已重新產生憑證，請用手機重新掃描 QR Code",
		})
	})
	mux.HandleFunc("POST /reload-cert", func(w http.ResponseWriter, r *http.Request) {
		if !isValidLocalRequest(r, false) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if opts.OnReloadCert == nil {
			writeJSON(w, http.StatusNotImplemented, map[string]string{
				"status": "error",
			})
			return
		}
		if err := opts.OnReloadCert(); err != nil {
			logger.Warn("reload TLS cert failed", "err", err)
			writeJSON(w, http.StatusInternalServerError, map[string]string{
				"status":  "error",
				"message": err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status": "ok",
		})
	})
	mux.HandleFunc("POST /quit", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"quitting"}` + "\n"))
		if opts.OnQuit != nil {
			go func() {
				time.Sleep(50 * time.Millisecond)
				opts.OnQuit()
			}()
		}
	})
	mux.HandleFunc("GET /qr.png", func(w http.ResponseWriter, r *http.Request) {
		info := infoProvider()
		if info.V == 0 && info.CertSHA256 != "" {
			info.V = 2
		}
		payload, err := json.Marshal(info)
		if err != nil {
			http.Error(w, "encode error", http.StatusInternalServerError)
			return
		}
		qr, err := qrcode.New(string(payload), qrcode.Medium)
		if err != nil {
			http.Error(w, "qrcode error", http.StatusInternalServerError)
			return
		}
		qr.DisableBorder = true
		qr.ForegroundColor = qrFgColor
		qr.BackgroundColor = qrBgColor
		pngBytes, err := qr.PNG(256)
		if err != nil {
			http.Error(w, "qrcode png error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(pngBytes)
	})

	return mux
}

func NewServer(opts Options) *Server {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		srv: &http.Server{
			Addr:              ListenAddr,
			Handler:           NewHandler(opts),
			ReadHeaderTimeout: 5 * time.Second,
		},
		logger: logger,
	}
}

func (s *Server) Start() error {
	ln, err := net.Listen("tcp", ListenAddr)
	if err != nil {
		return fmt.Errorf("listen pairing %s: %w", ListenAddr, err)
	}
	go func() {
		if err := s.srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.logger.Warn("pairing server exited", "err", err)
		}
	}()
	return nil
}

func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}
