package pairing

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"image/color"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"wolagent/internal/version"
)

const (
	ListenAddr = "127.0.0.1:47802"
	PairURL    = "http://127.0.0.1:47802/pair"
	QuitURL    = "http://127.0.0.1:47802/quit"
)

//go:embed assets/pair.html assets/pair.css assets/pair.js
var assetFS embed.FS

var (
	pairPageTmpl = template.Must(template.ParseFS(assetFS, "assets/pair.html"))
	qrFgColor    = color.RGBA{R: 0x1A, G: 0x1A, B: 0x18, A: 0xFF}
	qrBgColor    = color.RGBA{R: 0xEF, G: 0xED, B: 0xE7, A: 0xFF}
)

type Info struct {
	APIKey   string `json:"apiKey"`
	MAC      string `json:"mac"`
	Hostname string `json:"hostname"`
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

type pageData struct {
	Info
	APIRunning bool
	Port       int
	Error      string
	Version    string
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

func NewHandler(infoProvider InfoProvider, statusProvider StatusProvider, onQuit func(), logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	if statusProvider == nil {
		statusProvider = func() Status {
			return Status{APIRunning: true, Port: 47800}
		}
	}

	cssBytes, _ := assetFS.ReadFile("assets/pair.css")
	jsBytes, _ := assetFS.ReadFile("assets/pair.js")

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
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(st)
	})
	mux.HandleFunc("POST /quit", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackRemote(r.RemoteAddr) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"quitting"}` + "\n"))
		if onQuit != nil {
			go func() {
				time.Sleep(50 * time.Millisecond)
				onQuit()
			}()
		}
	})
	mux.HandleFunc("GET /qr.png", func(w http.ResponseWriter, r *http.Request) {
		info := infoProvider()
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

func NewServer(infoProvider InfoProvider, statusProvider StatusProvider, onQuit func(), logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	return &Server{
		srv: &http.Server{
			Addr:              ListenAddr,
			Handler:           NewHandler(infoProvider, statusProvider, onQuit, logger),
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
