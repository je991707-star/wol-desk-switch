package diagnostics

import "testing"

func TestParseEthtoolWolOutput(t *testing.T) {
	enabled := `Settings for enp3s0:
	Supported ports: [ TP MII ]
	Supports Wake-on: pumbg
	Wake-on: g
	Link detected: yes
`
	sup, wake, found := parseEthtoolWolOutput(enabled)
	if !found || !sup || !wake {
		t.Fatalf("expected found=true sup=true wake=true, got %v %v %v", found, sup, wake)
	}

	disabled := `Settings for eth0:
	Supports Wake-on: pumbg
	Wake-on: d
`
	sup2, wake2, found2 := parseEthtoolWolOutput(disabled)
	if !found2 || !sup2 || wake2 {
		t.Fatalf("expected found=true sup=true wake=false, got %v %v %v", found2, sup2, wake2)
	}
}

func TestParseUfwAndFirewalldPortAllowed(t *testing.T) {
	ufwOut := `Status: active

To                         Action      From
--                         ------      ----
22/tcp                     ALLOW       Anywhere
47801/tcp                  ALLOW       Anywhere                   # Rouse Host
`
	active, allow47801 := parseUfwPortAllowed(ufwOut, 47801)
	_, allow47800 := parseUfwPortAllowed(ufwOut, 47800)
	if !active || !allow47801 || allow47800 {
		t.Fatalf("unexpected ufw parse: active=%v 47801=%v 47800=%v", active, allow47801, allow47800)
	}

	inactive, _ := parseUfwPortAllowed("Status: inactive\n", 47801)
	if inactive {
		t.Fatalf("expected inactive=false")
	}

	if !parseFirewalldPortAllowed("22/tcp 47801/tcp 47800/tcp\n", 47801) {
		t.Fatalf("expected 47801/tcp allowed in firewalld")
	}
	if parseFirewalldPortAllowed("22/tcp\n", 47801) {
		t.Fatalf("expected 47801/tcp not allowed in firewalld")
	}
}

func TestEvaluateLinuxPowerSupply(t *testing.T) {
	desktop := evaluateLinuxPowerSupply(false, false)
	if desktop.Status != StatusOK {
		t.Fatalf("expected desktop OK, got %+v", desktop)
	}
	laptopAC := evaluateLinuxPowerSupply(true, true)
	if laptopAC.Status != StatusOK {
		t.Fatalf("expected laptop AC OK, got %+v", laptopAC)
	}
	laptopBat := evaluateLinuxPowerSupply(true, false)
	if laptopBat.Status != StatusWarn {
		t.Fatalf("expected laptop battery Warn, got %+v", laptopBat)
	}
}

func TestFormatTerminalReport(t *testing.T) {
	rep := Report{
		Supported:   true,
		AdapterName: "enp3s0",
		AdapterMAC:  "02:00:00:00:00:01",
		FailCount:   1,
		Items: []CheckItem{
			{ID: IDWired, Title: "連線方式", Status: StatusOK, Current: "有線（enp3s0）"},
			{ID: IDWolMagic, Title: "Wake on Magic Packet", Status: StatusFail, Current: "關閉", Recommended: "開啟（g）", Detail: "尚未開啟", Fixable: true},
		},
	}
	out := FormatTerminalReport(rep)
	for _, want := range []string{"enp3s0", "[OK]", "[FAIL]", "sudo rouse-host --fix wol_magic", "sudo rouse-host --fix all"} {
		if !containsString(out, want) {
			t.Fatalf("expected %q in report output:\n%s", want, out)
		}
	}
}

func containsString(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexString(s, sub) >= 0)
}

func indexString(s, sub string) int {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
