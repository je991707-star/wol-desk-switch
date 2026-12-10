//go:build !linux

package tray

// ShouldRunHeadless returns true only when explicitly requested via --headless.
func ShouldRunHeadless(explicitHeadless bool) bool {
	return explicitHeadless
}
