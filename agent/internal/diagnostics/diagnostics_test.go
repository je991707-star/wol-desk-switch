package diagnostics

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"testing"
)

func TestEvaluateFastStartup(t *testing.T) {
	// Hibernation disabled => Fast Startup effectively disabled even if HiberbootEnabled=1
	it1 := EvaluateFastStartup(1, false)
	if it1.Status != StatusOK || it1.Fixable {
		t.Fatalf("hibernate disabled should be OK & non-fixable, got %+v", it1)
	}

	// Hibernation enabled & HiberbootEnabled=0 => OK
	it2 := EvaluateFastStartup(0, true)
	if it2.Status != StatusOK || it2.Fixable {
		t.Fatalf("hiberboot=0 should be OK & non-fixable, got %+v", it2)
	}

	// Hibernation enabled & HiberbootEnabled=1 => FAIL & fixable
	it3 := EvaluateFastStartup(1, true)
	if it3.Status != StatusFail || !it3.Fixable {
		t.Fatalf("hiberboot=1 with hibernate enabled should be FAIL & fixable, got %+v", it3)
	}
}

func TestEvaluateAdvancedPropertiesBeforeAndAfterFix(t *testing.T) {
	// 1. Wake on Magic Packet: 0 -> fail/fixable; 1 -> ok
	propsOff := []AdapterProp{{Keyword: "*WakeOnMagicPacket", Value: "0"}}
	resOff := EvaluateAdvancedProperty(IDWolMagic, propsOff)
	if resOff.Status != StatusFail || !resOff.Fixable || !resOff.Disruptive {
		t.Fatalf("wol_magic=0: got %+v", resOff)
	}
	propsOn := []AdapterProp{{Keyword: "*WakeOnMagicPacket", Value: AdvancedPropertyRules[IDWolMagic].DesiredValue}}
	resOn := EvaluateAdvancedProperty(IDWolMagic, propsOn)
	if resOn.Status != StatusOK || resOn.Fixable {
		t.Fatalf("wol_magic after fix: got %+v", resOn)
	}

	// 2. Shutdown WOL: Realtek S5WakeOnLan 0 -> fail; 1 -> ok; missing -> ok ("此網卡無此選項")
	s5Off := EvaluateAdvancedProperty(IDWolShutdown, []AdapterProp{{Keyword: "S5WakeOnLan", Value: "0"}})
	if s5Off.Status != StatusFail || !s5Off.Fixable {
		t.Fatalf("S5WakeOnLan=0: got %+v", s5Off)
	}
	s5On := EvaluateAdvancedProperty(IDWolShutdown, []AdapterProp{{Keyword: "S5WakeOnLan", Value: AdvancedPropertyRules[IDWolShutdown].DesiredValue}})
	if s5On.Status != StatusOK {
		t.Fatalf("S5WakeOnLan=1: got %+v", s5On)
	}
	intelPme := EvaluateAdvancedProperty(IDWolShutdown, []AdapterProp{{Keyword: "EnablePME", Value: "1"}})
	if intelPme.Status != StatusOK {
		t.Fatalf("Intel EnablePME=1: got %+v", intelPme)
	}
	noS5 := EvaluateAdvancedProperty(IDWolShutdown, []AdapterProp{{Keyword: "*WakeOnMagicPacket", Value: "1"}})
	if noS5.Status != StatusOK || noS5.Current != "此網卡無此選項" || noS5.Fixable {
		t.Fatalf("missing wol_shutdown should be OK/no option: got %+v", noS5)
	}

	// 3. EEE: multiple matching properties (*EEE + EnableGreenEthernet)
	eeeMixed := EvaluateAdvancedProperty(IDEEE, []AdapterProp{
		{Keyword: "*EEE", Value: "0"},
		{Keyword: "EnableGreenEthernet", Value: "1"},
	})
	if eeeMixed.Status != StatusFail || !eeeMixed.Fixable {
		t.Fatalf("mixed EEE should fail: got %+v", eeeMixed)
	}
	eeeFixed := EvaluateAdvancedProperty(IDEEE, []AdapterProp{
		{Keyword: "*EEE", Value: AdvancedPropertyRules[IDEEE].DesiredValue},
		{Keyword: "EnableGreenEthernet", Value: AdvancedPropertyRules[IDEEE].DesiredValue},
	})
	if eeeFixed.Status != StatusOK || eeeFixed.Fixable {
		t.Fatalf("fixed EEE should pass: got %+v", eeeFixed)
	}
	eeeMissing := EvaluateAdvancedProperty(IDEEE, nil)
	if eeeMissing.Status != StatusOK || eeeMissing.Current != "此網卡無此選項" {
		t.Fatalf("missing EEE should be skipped as OK: got %+v", eeeMissing)
	}
}

func TestEvaluateNetProfileAndACPower(t *testing.T) {
	pub := EvaluateNetProfileCategory(0, "HomeWiFi")
	if pub.Status != StatusFail || !pub.Fixable {
		t.Fatalf("public profile should fail & be fixable: %+v", pub)
	}
	priv := EvaluateNetProfileCategory(1, "HomeLAN")
	if priv.Status != StatusOK || priv.Fixable {
		t.Fatalf("private profile should be OK: %+v", priv)
	}

	desktop := EvaluateACPower(1, 128)
	if desktop.Status != StatusOK || desktop.Current != "桌機（無電池）" {
		t.Fatalf("desktop AC check failed: %+v", desktop)
	}
	laptopBattery := EvaluateACPower(0, 1)
	if laptopBattery.Status != StatusWarn {
		t.Fatalf("laptop on battery should warn: %+v", laptopBattery)
	}
	laptopPlugged := EvaluateACPower(1, 1)
	if laptopPlugged.Status != StatusOK {
		t.Fatalf("laptop on AC should be OK: %+v", laptopPlugged)
	}
}

func TestIsValidFixIDWhitelist(t *testing.T) {
	for _, id := range []string{IDFastStartup, IDWakeEnabled, IDMagicOnly, IDWolMagic, IDWolShutdown, IDEEE, IDNetProfile, IDFirewall, "all"} {
		if !IsValidFixID(id) {
			t.Errorf("expected %q to be valid fix ID", id)
		}
	}
	for _, id := range []string{IDWired, IDMacMatch, IDACPower, IDBIOS, "", "../etc"} {
		if IsValidFixID(id) {
			t.Errorf("expected %q to NOT be fixable", id)
		}
	}
}

func TestLiveDiagnosticsReport(t *testing.T) {
	if os.Getenv("WOL_DIAG_LIVE") != "1" {
		t.Skip("set WOL_DIAG_LIVE=1 to inspect live Windows diagnostics")
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	rep := NewChecker("", logger).Run(context.Background())
	b, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	t.Logf("\n%s", string(b))
}
