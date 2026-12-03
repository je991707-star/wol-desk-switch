//go:build windows

package tray

import _ "embed"

//go:embed assets/icon_ok.ico
var iconOK []byte

//go:embed assets/icon_err.ico
var iconErr []byte
