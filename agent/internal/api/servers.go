package api

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"
)

// ServerConfig configures the dual HTTP (optional legacy) + HTTPS (always on) listeners
// sharing a single http.Handler.
type ServerConfig struct {
	HTTPAddr       string // e.g. "0.0.0.0:47800"
	HTTPSAddr      string // e.g. "0.0.0.0:47801"
	AllowHTTP      bool
	GetCertificate func(*tls.ClientHelloInfo) (*tls.Certificate, error)
	Handler        http.Handler
	OnServerError  func(proto string, err error)
	Logger         *slog.Logger
}

// RunningServers manages the bound listeners and HTTP/HTTPS servers.
type RunningServers struct {
	HTTPAddr  string
	HTTPSAddr string
	httpSrv   *http.Server
	httpsSrv  *http.Server
}

// StartServers binds HTTPS (TLS 1.2+, GetCertificate) and, when cfg.AllowHTTP is true,
// also binds HTTP sharing the exact same http.Handler.
func StartServers(cfg ServerConfig) (*RunningServers, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.GetCertificate == nil {
		return nil, errors.New("GetCertificate provider is required for HTTPS server")
	}

	rawHTTPSLn, err := net.Listen("tcp", cfg.HTTPSAddr)
	if err != nil {
		return nil, fmt.Errorf("listen https %s: %w", cfg.HTTPSAddr, err)
	}
	tlsLn := tls.NewListener(rawHTTPSLn, &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: cfg.GetCertificate,
	})

	var httpLn net.Listener
	if cfg.AllowHTTP {
		httpLn, err = net.Listen("tcp", cfg.HTTPAddr)
		if err != nil {
			_ = tlsLn.Close()
			return nil, fmt.Errorf("listen http %s: %w", cfg.HTTPAddr, err)
		}
	}

	running := &RunningServers{
		HTTPSAddr: rawHTTPSLn.Addr().String(),
		httpsSrv: &http.Server{
			Handler:           cfg.Handler,
			ReadHeaderTimeout: 5 * time.Second,
		},
	}

	go func() {
		logger.Info("Rouse Host HTTPS API listening", "addr", running.HTTPSAddr)
		if sErr := running.httpsSrv.Serve(tlsLn); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
			logger.Error("HTTPS API server error", "err", sErr)
			if cfg.OnServerError != nil {
				cfg.OnServerError("https", sErr)
			}
		}
	}()

	if httpLn != nil {
		running.HTTPAddr = httpLn.Addr().String()
		running.httpSrv = &http.Server{
			Handler:           cfg.Handler,
			ReadHeaderTimeout: 5 * time.Second,
		}
		go func() {
			logger.Info("Rouse Host HTTP API listening", "addr", running.HTTPAddr)
			if sErr := running.httpSrv.Serve(httpLn); sErr != nil && !errors.Is(sErr, http.ErrServerClosed) {
				logger.Error("HTTP API server error", "err", sErr)
				if cfg.OnServerError != nil {
					cfg.OnServerError("http", sErr)
				}
			}
		}()
	} else {
		logger.Info("Rouse Host HTTP API disabled by config (allow_http=false)")
	}

	return running, nil
}

// Shutdown gracefully closes both HTTPS and (if running) HTTP servers.
func (r *RunningServers) Shutdown(ctx context.Context) error {
	if r == nil {
		return nil
	}
	var firstErr error
	if r.httpsSrv != nil {
		if err := r.httpsSrv.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if r.httpSrv != nil {
		if err := r.httpSrv.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
