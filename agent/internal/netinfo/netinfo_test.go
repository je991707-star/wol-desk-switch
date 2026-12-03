package netinfo

import "testing"

func TestNormalizeMAC(t *testing.T) {
	valid := map[string]string{
		"aa:bb:cc:dd:ee:ff":   "AA:BB:CC:DD:EE:FF",
		"02-00-00-00-00-01":   "02:00:00:00:00:01",
		"  a:b:c:1:2:3  ":     "0A:0B:0C:01:02:03",
		"0-a-2b-3-d-e":        "00:0A:2B:03:0D:0E",
		"00:11:22:33:44:55":   "00:11:22:33:44:55",
	}
	for in, want := range valid {
		got, err := NormalizeMAC(in)
		if err != nil {
			t.Errorf("NormalizeMAC(%q) unexpected error: %v", in, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeMAC(%q) = %q, want %q", in, got, want)
		}
	}

	invalid := []string{
		"",
		"   ",
		"AA:BB-CC:DD:EE:FF",
		"AA:BB:CC:DD:EE",
		"AA:BB:CC:DD:EE:FF:00",
		"GG:BB:CC:DD:EE:FF",
		"AABBCCDDEEFF",
		"AAA:BB:CC:DD:EE:FF",
	}
	for _, in := range invalid {
		if got, err := NormalizeMAC(in); err == nil {
			t.Errorf("NormalizeMAC(%q) = %q, expected error", in, got)
		}
	}
}
