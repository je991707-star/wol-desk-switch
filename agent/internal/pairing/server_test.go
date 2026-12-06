package pairing

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"rouse-host/internal/diagnostics"
)

type stubChecker struct {
	report diagnostics.Report
}

func (s *stubChecker) Run(_ context.Context) diagnostics.Report {
	return s.report
}

func mockAllPassReport() diagnostics.Report {
	items := []diagnostics.CheckItem{
		{ID: diagnostics.IDFastStartup, Title: "快速啟動", Status: diagnostics.StatusOK, Current: "關閉", Recommended: "關閉", Detail: "快速啟動已關閉，關機時將進入完整關機（S5）並支援 WOL。"},
		{ID: diagnostics.IDWired, Title: "連線方式", Status: diagnostics.StatusOK, Current: "有線（乙太網路）", Recommended: "有線", Detail: "目前透過有線乙太網路連線，符合 Wake-on-LAN 需求。"},
		{ID: diagnostics.IDMacMatch, Title: "配對 MAC", Status: diagnostics.StatusOK, Current: "一致（AA:BB:CC:DD:EE:FF）", Recommended: "AA:BB:CC:DD:EE:FF", Detail: "配對使用的 MAC 位址與實體有線網卡一致。"},
		{ID: diagnostics.IDWakeEnabled, Title: "允許此裝置喚醒電腦", Status: diagnostics.StatusOK, Current: "開啟", Recommended: "開啟", Detail: "網卡「乙太網路」已開啟「允許此裝置喚醒電腦」。"},
		{ID: diagnostics.IDMagicOnly, Title: "只允許 Magic 封包喚醒", Status: diagnostics.StatusOK, Current: "開啟", Recommended: "開啟", Detail: "網卡「乙太網路」已開啟「只允許 Magic 封包喚醒」。"},
		{ID: diagnostics.IDWolMagic, Title: "Wake on Magic Packet", Status: diagnostics.StatusOK, Current: "開啟", Recommended: "開啟", Detail: "屬性 *WakeOnMagicPacket 已符合建議設定（開啟）。", Disruptive: true},
		{ID: diagnostics.IDWolShutdown, Title: "關機後 WOL", Status: diagnostics.StatusOK, Current: "開啟", Recommended: "開啟", Detail: "屬性 S5WakeOnLan 已符合建議設定（開啟）。", Disruptive: true},
		{ID: diagnostics.IDEEE, Title: "節能乙太網路", Status: diagnostics.StatusOK, Current: "關閉", Recommended: "關閉", Detail: "屬性 *EEE 已符合建議設定（關閉）。", Disruptive: true},
		{ID: diagnostics.IDNetProfile, Title: "網路設定檔", Status: diagnostics.StatusOK, Current: "私人（HomeLAN）", Recommended: "私人", Detail: "目前網路設定檔為「私人」，Rouse Host 的區網防火牆規則可正常生效。"},
		{ID: diagnostics.IDFirewall, Title: "防火牆規則", Status: diagnostics.StatusOK, Current: "兩條規則皆已啟用", Recommended: "兩條都存在且啟用", Detail: "已確認「Rouse Host (TCP 47800)」與「Rouse Host (ICMPv4 Echo)」兩條防火牆規則存在且已啟用。"},
		{ID: diagnostics.IDACPower, Title: "電源", Status: diagnostics.StatusOK, Current: "桌機（無電池）", Recommended: "接上電源", Detail: "偵測為無電池之桌上型主機，直接通過電源檢查。"},
		{ID: diagnostics.IDBIOS, Title: "BIOS 設定", Status: diagnostics.StatusWarn, Current: "需手動確認", Recommended: "開啟 WOL、關閉 ErP", Detail: "請確認 BIOS 已開啟 Wake on LAN，並關閉 ErP／Deep Sleep"},
	}
	return diagnostics.Report{
		Supported:   true,
		AdapterName: "Realtek PCIe GbE Family Controller",
		AdapterMAC:  "AA:BB:CC:DD:EE:FF",
		FailCount:   diagnostics.CountFailures(items),
		CheckedAt:   time.Now().UTC().Format(time.RFC3339),
		Items:       items,
	}
}

func mockFailReport() diagnostics.Report {
	items := []diagnostics.CheckItem{
		{ID: diagnostics.IDFastStartup, Title: "快速啟動", Status: diagnostics.StatusFail, Current: "已開啟", Recommended: "關閉", Detail: "開啟快速啟動會使關機進入混合休眠（S4），許多主機板在此狀態下無法透過 Magic Packet 喚醒，建議關閉。", Fixable: true},
		{ID: diagnostics.IDWired, Title: "連線方式", Status: diagnostics.StatusOK, Current: "有線（乙太網路）", Recommended: "有線", Detail: "目前透過有線乙太網路連線，符合 Wake-on-LAN 需求。"},
		{ID: diagnostics.IDMacMatch, Title: "配對 MAC", Status: diagnostics.StatusOK, Current: "一致（AA:BB:CC:DD:EE:FF）", Recommended: "AA:BB:CC:DD:EE:FF", Detail: "配對使用的 MAC 位址與實體有線網卡一致。"},
		{ID: diagnostics.IDWakeEnabled, Title: "允許此裝置喚醒電腦", Status: diagnostics.StatusOK, Current: "開啟", Recommended: "開啟", Detail: "網卡「乙太網路」已開啟「允許此裝置喚醒電腦」。"},
		{ID: diagnostics.IDMagicOnly, Title: "只允許 Magic 封包喚醒", Status: diagnostics.StatusOK, Current: "開啟", Recommended: "開啟", Detail: "網卡「乙太網路」已開啟「只允許 Magic 封包喚醒」。"},
		{ID: diagnostics.IDWolMagic, Title: "Wake on Magic Packet", Status: diagnostics.StatusFail, Current: "關閉", Recommended: "開啟", Detail: "屬性 *WakeOnMagicPacket 目前為「關閉」，建議改為「開啟」。", Fixable: true, Disruptive: true},
		{ID: diagnostics.IDWolShutdown, Title: "關機後 WOL", Status: diagnostics.StatusOK, Current: "此網卡無此選項", Recommended: "開啟", Detail: "此網卡無關機後 WOL 進階選項，無須額外設定。"},
		{ID: diagnostics.IDEEE, Title: "節能乙太網路", Status: diagnostics.StatusFail, Current: "已開啟", Recommended: "關閉", Detail: "節能乙太網路（*EEE）可能導致關機後網卡進入低功耗而漏接喚醒封包，建議關閉。", Fixable: true, Disruptive: true},
		{ID: diagnostics.IDNetProfile, Title: "網路設定檔", Status: diagnostics.StatusOK, Current: "私人（HomeLAN）", Recommended: "私人", Detail: "目前網路設定檔為「私人」，Rouse Host 的區網防火牆規則可正常生效。"},
		{ID: diagnostics.IDFirewall, Title: "防火牆規則", Status: diagnostics.StatusOK, Current: "兩條規則皆已啟用", Recommended: "兩條都存在且啟用", Detail: "已確認兩條防火牆規則存在且已啟用。"},
		{ID: diagnostics.IDACPower, Title: "電源", Status: diagnostics.StatusOK, Current: "桌機（無電池）", Recommended: "接上電源", Detail: "偵測為無電池之桌上型主機，直接通過電源檢查。"},
		{ID: diagnostics.IDBIOS, Title: "BIOS 設定", Status: diagnostics.StatusWarn, Current: "需手動確認", Recommended: "開啟 WOL、關閉 ErP", Detail: "請確認 BIOS 已開啟 Wake on LAN，並關閉 ErP／Deep Sleep"},
	}
	return diagnostics.Report{
		Supported:   true,
		AdapterName: "Realtek PCIe GbE Family Controller",
		AdapterMAC:  "AA:BB:CC:DD:EE:FF",
		FailCount:   diagnostics.CountFailures(items),
		CheckedAt:   time.Now().UTC().Format(time.RFC3339),
		Items:       items,
	}
}

func TestPairingEndpointsAndStatusJSON(t *testing.T) {
	seen := "2026-12-03T11:30:00Z"
	h := NewHandler(Options{
		InfoProvider: func() Info {
			return Info{
				APIKey:   "test-secret-key-1234",
				MAC:      "AA:BB:CC:DD:EE:FF",
				Hostname: "DESKTOP-TEST",
			}
		},
		StatusProvider: func() Status {
			return Status{
				APIRunning:    true,
				Port:          47800,
				Error:         "",
				LastPhoneSeen: &seen,
				LastPhoneIP:   "192.168.1.50",
			}
		},
	})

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
	if !strings.Contains(body, "btn-regen-cert") {
		t.Fatalf("GET /pair missing regenerate cert button")
	}
	if strings.Contains(body, "cert-fp-display") {
		t.Fatalf("GET /pair should not display certificate fingerprint text or hover tooltip")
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
	h := NewHandler(Options{
		InfoProvider: func() Info { return Info{APIKey: "k", Hostname: "PC"} },
		StatusProvider: func() Status {
			return Status{
				APIRunning:    false,
				Port:          47800,
				Error:         "port 47800 被占用",
				LastPhoneSeen: nil,
				LastPhoneIP:   "",
			}
		},
	})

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
	h := NewHandler(Options{
		InfoProvider: func() Info { return Info{} },
		OnQuit:       func() { called <- struct{}{} },
	})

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

func TestDiagnosticsEndpointsAndSecurity(t *testing.T) {
	checker := &stubChecker{report: mockFailReport()}
	var lastFixedID string
	var fixErr error
	updatedCount := -1

	h := NewHandler(Options{
		InfoProvider: func() Info { return Info{Hostname: "PC"} },
		DiagChecker:  checker,
		DiagFixer: func(_ context.Context, id string) error {
			lastFixedID = id
			if fixErr == nil {
				checker.report = mockAllPassReport()
			}
			return fixErr
		},
		OnDiagUpdated: func(rep diagnostics.Report) {
			updatedCount = rep.FailCount
		},
	})

	// 1. GET /diagnostics with valid loopback & Host succeeds
	reqGet := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:47802/diagnostics", nil)
	reqGet.RemoteAddr = "127.0.0.1:55555"
	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("GET /diagnostics code=%d, want 200", recGet.Code)
	}
	var gotRep diagnostics.Report
	if err := json.Unmarshal(recGet.Body.Bytes(), &gotRep); err != nil {
		t.Fatalf("unmarshal /diagnostics: %v", err)
	}
	if !gotRep.Supported || gotRep.FailCount != 3 || updatedCount != 3 {
		t.Fatalf("unexpected report: supported=%v failCount=%d updated=%d", gotRep.Supported, gotRep.FailCount, updatedCount)
	}

	// 2. GET /diagnostics with non-loopback Host (DNS rebinding) -> 403
	reqBadHost := httptest.NewRequest(http.MethodGet, "http://evil.example:47802/diagnostics", nil)
	reqBadHost.RemoteAddr = "127.0.0.1:55555"
	recBadHost := httptest.NewRecorder()
	h.ServeHTTP(recBadHost, reqBadHost)
	if recBadHost.Code != http.StatusForbidden {
		t.Fatalf("bad Host GET /diagnostics code=%d, want 403", recBadHost.Code)
	}

	// 3. POST /diagnostics/fix from cross-site Origin -> 403
	reqCSRF := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/diagnostics/fix", bytes.NewBufferString(`{"id":"fast_startup"}`))
	reqCSRF.RemoteAddr = "127.0.0.1:55555"
	reqCSRF.Header.Set("Origin", "https://evil.example")
	recCSRF := httptest.NewRecorder()
	h.ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST /diagnostics/fix code=%d, want 403", recCSRF.Code)
	}

	// 4. POST /diagnostics/fix with missing Origin -> 403
	reqNoOrig := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/diagnostics/fix", bytes.NewBufferString(`{"id":"fast_startup"}`))
	reqNoOrig.RemoteAddr = "127.0.0.1:55555"
	recNoOrig := httptest.NewRecorder()
	h.ServeHTTP(recNoOrig, reqNoOrig)
	if recNoOrig.Code != http.StatusForbidden {
		t.Fatalf("missing Origin POST /diagnostics/fix code=%d, want 403", recNoOrig.Code)
	}

	// 5. POST /diagnostics/fix with invalid ID -> 400
	reqBadID := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/diagnostics/fix", bytes.NewBufferString(`{"id":"bios"}`))
	reqBadID.RemoteAddr = "127.0.0.1:55555"
	reqBadID.Header.Set("Origin", "http://127.0.0.1:47802")
	recBadID := httptest.NewRecorder()
	h.ServeHTTP(recBadID, reqBadID)
	if recBadID.Code != http.StatusBadRequest {
		t.Fatalf("invalid fix ID code=%d, want 400", recBadID.Code)
	}

	// 6. POST /diagnostics/fix cancelled via UAC -> 200 with status="cancelled"
	fixErr = diagnostics.ErrCancelled
	reqCancel := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/diagnostics/fix", bytes.NewBufferString(`{"id":"fast_startup"}`))
	reqCancel.RemoteAddr = "127.0.0.1:55555"
	reqCancel.Header.Set("Origin", "http://127.0.0.1:47802")
	recCancel := httptest.NewRecorder()
	h.ServeHTTP(recCancel, reqCancel)
	if recCancel.Code != http.StatusOK || !strings.Contains(recCancel.Body.String(), `"cancelled"`) || !strings.Contains(recCancel.Body.String(), "已取消") {
		t.Fatalf("cancelled fix response=%d body=%s", recCancel.Code, recCancel.Body.String())
	}

	// 7. POST /diagnostics/fix succeeds and returns refreshed report
	fixErr = nil
	reqOK := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/diagnostics/fix", bytes.NewBufferString(`{"id":"all"}`))
	reqOK.RemoteAddr = "127.0.0.1:55555"
	reqOK.Header.Set("Origin", "http://127.0.0.1:47802")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || lastFixedID != "all" || updatedCount != 0 {
		t.Fatalf("POST /diagnostics/fix ok failed: code=%d fixed=%q updated=%d body=%s", recOK.Code, lastFixedID, updatedCount, recOK.Body.String())
	}
}

func TestRegenerateAndReloadKeyEndpoints(t *testing.T) {
	currentKey := "11111111111111111111111111111111"
	reloaded := false

	h := NewHandler(Options{
		InfoProvider: func() Info {
			return Info{APIKey: currentKey, MAC: "02:00:00:00:00:01", Hostname: "PC"}
		},
		OnRegenKey: func(_ context.Context) (string, error) {
			currentKey = "22222222222222222222222222222222"
			return currentKey, nil
		},
		OnReloadKey: func() error {
			reloaded = true
			return nil
		},
	})

	// 1. Cross-site Origin on /api-key/regenerate -> 403
	reqCSRF := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/api-key/regenerate", nil)
	reqCSRF.RemoteAddr = "127.0.0.1:50000"
	reqCSRF.Header.Set("Origin", "https://evil.example")
	recCSRF := httptest.NewRecorder()
	h.ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST /api-key/regenerate code=%d, want 403", recCSRF.Code)
	}

	// 2. Missing Origin on /api-key/regenerate -> 403
	reqNoOrigin := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/api-key/regenerate", nil)
	reqNoOrigin.RemoteAddr = "127.0.0.1:50000"
	recNoOrigin := httptest.NewRecorder()
	h.ServeHTTP(recNoOrigin, reqNoOrigin)
	if recNoOrigin.Code != http.StatusForbidden {
		t.Fatalf("missing Origin POST /api-key/regenerate code=%d, want 403", recNoOrigin.Code)
	}

	// 3. Valid same-origin POST /api-key/regenerate -> 200 with new key & QR reflects new key
	reqOK := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/api-key/regenerate", nil)
	reqOK.RemoteAddr = "127.0.0.1:50000"
	reqOK.Header.Set("Origin", "http://127.0.0.1:47802")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid POST /api-key/regenerate code=%d, want 200 body=%s", recOK.Code, recOK.Body.String())
	}
	var resp regenKeyResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode regen response: %v", err)
	}
	if resp.Status != "ok" || resp.APIKey != "22222222222222222222222222222222" {
		t.Fatalf("unexpected regen response: %+v", resp)
	}

	// 4. Non-loopback POST /reload-key -> 403
	reqExtReload := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/reload-key", nil)
	reqExtReload.RemoteAddr = "192.168.1.50:50000"
	recExtReload := httptest.NewRecorder()
	h.ServeHTTP(recExtReload, reqExtReload)
	if recExtReload.Code != http.StatusForbidden {
		t.Fatalf("non-loopback POST /reload-key code=%d, want 403", recExtReload.Code)
	}

	// 5. Loopback POST /reload-key (from CLI without Origin) -> 200
	reqLocalReload := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/reload-key", nil)
	reqLocalReload.RemoteAddr = "127.0.0.1:50001"
	recLocalReload := httptest.NewRecorder()
	h.ServeHTTP(recLocalReload, reqLocalReload)
	if recLocalReload.Code != http.StatusOK || !reloaded {
		t.Fatalf("loopback POST /reload-key failed: code=%d reloaded=%v", recLocalReload.Code, reloaded)
	}
}

func TestRegenerateAndReloadCertEndpoints(t *testing.T) {
	currentFP := strings.Repeat("a", 64)
	reloaded := false

	h := NewHandler(Options{
		InfoProvider: func() Info {
			return Info{V: 2, APIKey: "k", MAC: "02:00:00:00:00:01", Hostname: "PC", CertSHA256: currentFP}
		},
		OnRegenCert: func(_ context.Context) (string, error) {
			currentFP = strings.Repeat("b", 64)
			return currentFP, nil
		},
		OnReloadCert: func() error {
			reloaded = true
			return nil
		},
	})

	// 1. Cross-site Origin on /cert/regenerate -> 403
	reqCSRF := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/cert/regenerate", nil)
	reqCSRF.RemoteAddr = "127.0.0.1:50000"
	reqCSRF.Header.Set("Origin", "https://evil.example")
	recCSRF := httptest.NewRecorder()
	h.ServeHTTP(recCSRF, reqCSRF)
	if recCSRF.Code != http.StatusForbidden {
		t.Fatalf("cross-site POST /cert/regenerate code=%d, want 403", recCSRF.Code)
	}

	// 2. Same-origin POST /cert/regenerate -> 200 with new cert_sha256
	reqOK := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/cert/regenerate", nil)
	reqOK.RemoteAddr = "127.0.0.1:50000"
	reqOK.Header.Set("Origin", "http://127.0.0.1:47802")
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("valid POST /cert/regenerate code=%d, want 200 body=%s", recOK.Code, recOK.Body.String())
	}
	var resp regenCertResponse
	if err := json.Unmarshal(recOK.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode regen cert response: %v", err)
	}
	if resp.Status != "ok" || resp.CertSHA256 != strings.Repeat("b", 64) || resp.CertShort == "" {
		t.Fatalf("unexpected regen cert response: %+v", resp)
	}

	// 3. Non-loopback POST /reload-cert -> 403
	reqExt := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/reload-cert", nil)
	reqExt.RemoteAddr = "192.168.1.50:50000"
	recExt := httptest.NewRecorder()
	h.ServeHTTP(recExt, reqExt)
	if recExt.Code != http.StatusForbidden {
		t.Fatalf("non-loopback POST /reload-cert code=%d, want 403", recExt.Code)
	}

	// 4. Loopback POST /reload-cert -> 200
	reqLocal := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:47802/reload-cert", nil)
	reqLocal.RemoteAddr = "127.0.0.1:50001"
	recLocal := httptest.NewRecorder()
	h.ServeHTTP(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK || !reloaded {
		t.Fatalf("loopback POST /reload-cert failed: code=%d reloaded=%v", recLocal.Code, reloaded)
	}
}

// TestPairingPreviewServer is skipped during normal `go test ./...` runs.
// Set WOL_PAIR_PREVIEW_ADDR (e.g. 127.0.0.1:47899) to serve mock states for screenshot comparison.
func TestPairingPreviewServer(t *testing.T) {
	addr := os.Getenv("WOL_PAIR_PREVIEW_ADDR")
	if addr == "" {
		t.Skip("set WOL_PAIR_PREVIEW_ADDR to run preview server")
	}

	mode := os.Getenv("WOL_PAIR_PREVIEW_MODE") // "running" (default) | "stopped" | "diag_ok" | "diag_fail"
	checker := &stubChecker{report: mockAllPassReport()}
	if mode == "diag_fail" {
		checker.report = mockFailReport()
	}

	h := NewHandler(Options{
		InfoProvider: func() Info {
			return Info{
				APIKey:   "dp_live_9481a72c8a4f_demo_key_0123456789",
				MAC:      "AA:BB:CC:DD:EE:FF",
				Hostname: "DESKTOP-XXXX",
			}
		},
		StatusProvider: func() Status {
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
		DiagChecker: checker,
		DiagFixer: func(_ context.Context, _ string) error {
			checker.report = mockAllPassReport()
			return nil
		},
	})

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
