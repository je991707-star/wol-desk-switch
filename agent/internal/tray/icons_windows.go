//go:build windows

package tray

import _ "embed"

//go:embed assets/icon_dark_ok.ico
var iconDarkOK []byte

//go:embed assets/icon_dark_err.ico
var iconDarkErr []byte

//go:embed assets/icon_light_ok.ico
var iconLightOK []byte

//go:embed assets/icon_light_err.ico
var iconLightErr []byte
