//go:build !windows

package tray

import _ "embed"

//go:embed assets/icon_ok.png
var iconOK []byte

//go:embed assets/icon_err.png
var iconErr []byte
