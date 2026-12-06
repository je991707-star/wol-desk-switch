package version

import (
	"fmt"
	"strconv"
	"strings"
)

// Version is injected at build time via:
// -ldflags "-X rouse-host/internal/version.Version=1.2.0"
var Version = "0.0.0-dev"

// Clean returns the version string without a leading "v".
func Clean(v string) string {
	trimmed := strings.TrimSpace(v)
	trimmed = strings.TrimPrefix(trimmed, "v")
	trimmed = strings.TrimPrefix(trimmed, "V")
	if trimmed == "" {
		return "0.0.0-dev"
	}
	return trimmed
}

// Numeric converts a semantic version like "v1.2.3-rc1" or "0.0.0-dev" into
// a 4-part Windows numeric version string "1.2.3.0" or "0.0.0.0".
func Numeric(v string) string {
	core := Clean(v)
	if idx := strings.IndexAny(core, "-+"); idx >= 0 {
		core = core[:idx]
	}
	parts := strings.Split(core, ".")
	nums := [4]int{0, 0, 0, 0}
	for i := 0; i < len(parts) && i < 4; i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			n = 0
		}
		nums[i] = n
	}
	return fmt.Sprintf("%d.%d.%d.%d", nums[0], nums[1], nums[2], nums[3])
}
