package tray

import (
	"bytes"
	"testing"
)

func TestSelectIconReturnsDistinctEmbeddedAssets(t *testing.T) {
	darkOK := selectIcon(false, false)
	darkErr := selectIcon(false, true)
	lightOK := selectIcon(true, false)
	lightErr := selectIcon(true, true)

	all := [][]byte{darkOK, darkErr, lightOK, lightErr}
	names := []string{"dark_ok", "dark_err", "light_ok", "light_err"}
	for i, b := range all {
		if len(b) == 0 {
			t.Fatalf("icon %s is empty", names[i])
		}
		for j := i + 1; j < len(all); j++ {
			if bytes.Equal(b, all[j]) {
				t.Errorf("icons %s and %s must be distinct", names[i], names[j])
			}
		}
	}
}
