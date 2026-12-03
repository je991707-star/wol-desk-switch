package pairing

import (
	"context"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"time"

	qrcode "github.com/skip2/go-qrcode"
)

const (
	ListenAddr = "127.0.0.1:47802"
	PairURL    = "http://127.0.0.1:47802/pair"
)

type Info struct {
	APIKey   string `json:"apiKey"`
	MAC      string `json:"mac"`
	Hostname string `json:"hostname"`
}

type InfoProvider func() Info

type Server struct {
	srv    *http.Server
	logger *slog.Logger
}

var pairPageTmpl = template.Must(template.New("pair").Parse(`<!DOCTYPE html>
<html lang="zh-Hant">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>WolAgent — 手機配對</title>
  <style>
    * { box-sizing: border-box; }
    body {
      margin: 0;
      padding: 28px 16px;
      background: #f3f2ee;
      color: #1f2328;
      font-family: "Microsoft JhengHei UI", "Segoe UI", sans-serif;
      display: flex;
      justify-content: center;
    }
    .card {
      width: 100%;
      max-width: 420px;
      background: #ffffff;
      border: 1px solid #dfddd6;
      border-radius: 10px;
      padding: 24px;
    }
    h1 {
      margin: 0 0 6px 0;
      font-size: 20px;
      font-weight: 600;
    }
    .sub {
      margin: 0 0 20px 0;
      font-size: 13px;
      color: #646970;
    }
    .qr-wrap {
      background: #ffffff;
      border: 1px solid #e2dfd7;
      border-radius: 8px;
      padding: 16px;
      text-align: center;
      margin-bottom: 18px;
    }
    .qr-wrap img {
      width: 240px;
      height: 240px;
      display: inline-block;
    }
    .row {
      margin-bottom: 12px;
    }
    .label {
      font-size: 12px;
      color: #646970;
      margin-bottom: 4px;
    }
    .value {
      font-family: Consolas, monospace;
      font-size: 14px;
      color: #1f2328;
    }
    .key-row {
      display: flex;
      align-items: center;
    }
    .key-input {
      flex: 1;
      height: 36px;
      padding: 0 10px;
      border: 1px solid #ccc8be;
      border-radius: 6px;
      background: #faf9f6;
      font-family: Consolas, monospace;
      font-size: 13px;
      color: #1f2328;
    }
    .copy-btn {
      height: 36px;
      padding: 0 14px;
      margin-left: 8px;
      border: 1px solid #1f2328;
      border-radius: 6px;
      background: #1f2328;
      color: #ffffff;
      font-size: 13px;
      cursor: pointer;
    }
    .copy-btn:active {
      background: #3a4048;
    }
    .note {
      margin-top: 16px;
      font-size: 12px;
      color: #7c8189;
      line-height: 1.5;
    }
  </style>
</head>
<body>
  <div class="card">
    <h1>WolAgent 手機配對</h1>
    <p class="sub">在手機 App 設定頁點「掃描 QR」即可自動填入 API Key 與 MAC。</p>
    <div class="qr-wrap">
      <img src="/qr.png" alt="Pairing QR Code" />
    </div>
    <div class="row">
      <div class="label">主機名稱</div>
      <div class="value">{{.Hostname}}</div>
    </div>
    <div class="row">
      <div class="label">MAC 位址</div>
      <div class="value">{{if .MAC}}{{.MAC}}{{else}}（尚未偵測）{{end}}</div>
    </div>
    <div class="row">
      <div class="label">API Key</div>
      <div class="key-row">
        <input id="apiKey" class="key-input" type="text" readonly value="{{.APIKey}}" />
        <button id="copyBtn" class="copy-btn" type="button">複製</button>
      </div>
    </div>
    <div class="note">此配對頁面僅監聽本機 127.0.0.1:47802，不對區網開放。</div>
  </div>
  <script>
    document.getElementById("copyBtn").addEventListener("click", function () {
      var input = document.getElementById("apiKey");
      input.select();
      var btn = this;
      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(input.value).then(function () {
          btn.textContent = "已複製";
          setTimeout(function () { btn.textContent = "複製"; }, 1500);
        });
      } else {
        document.execCommand("copy");
        btn.textContent = "已複製";
        setTimeout(function () { btn.textContent = "複製"; }, 1500);
      }
    });
  </script>
</body>
</html>
`))

func NewServer(provider InfoProvider, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/pair", http.StatusFound)
	})
	mux.HandleFunc("GET /pair", func(w http.ResponseWriter, r *http.Request) {
		info := provider()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := pairPageTmpl.Execute(w, info); err != nil {
			logger.Error("render pair page failed", "err", err)
		}
	})
	mux.HandleFunc("GET /qr.png", func(w http.ResponseWriter, r *http.Request) {
		info := provider()
		payload, err := json.Marshal(info)
		if err != nil {
			http.Error(w, "encode error", http.StatusInternalServerError)
			return
		}
		pngBytes, err := qrcode.Encode(string(payload), qrcode.Medium, 256)
		if err != nil {
			http.Error(w, "qrcode error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(pngBytes)
	})

	return &Server{
		srv: &http.Server{
			Addr:              ListenAddr,
			Handler:           mux,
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
