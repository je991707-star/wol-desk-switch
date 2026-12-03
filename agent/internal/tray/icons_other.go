//go:build !windows

package tray

import _ "embed"

//go:embed assets/icon_dark_ok.png
var iconDarkOK []byte

//go:embed assets/icon_dark_err.png
var iconDarkErr []byte

//go:embed assets/icon_light_ok.png
var iconLightOK []byte

//go:embed assets/icon_light_err.png
var iconLightErr []byte
