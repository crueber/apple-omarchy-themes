package version

import "strings"

// Version is the application version string, overridden at release build time
// via -ldflags "-X git.packden.us/crueber/apple-omarchy-themes/internal/version.Version=X.Y.Z".
var Version = "0.3.0"

// Current returns the normalized version string without a leading "v".
func Current() string {
	v := strings.TrimPrefix(strings.TrimSpace(Version), "v")
	if v == "" {
		return "0.0.0"
	}
	return v
}
