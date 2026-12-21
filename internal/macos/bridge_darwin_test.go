//go:build darwin

package macos

import "testing"

func TestIsDarkMode(t *testing.T) {
	dark := IsDarkMode()
	t.Logf("IsDarkMode() = %v", dark)
}

func TestCurrentUncoveredPct(t *testing.T) {
	pct := CurrentUncoveredPct()
	if pct < 0 || pct > 100 {
		t.Fatalf("CurrentUncoveredPct() = %d, want [0, 100]", pct)
	}
	t.Logf("CurrentUncoveredPct() = %d%%", pct)
}

func TestGetCurrentStaticWallpapers(t *testing.T) {
	m, err := GetCurrentStaticWallpapers()
	if err != nil {
		t.Fatalf("GetCurrentStaticWallpapers() error: %v", err)
	}
	if m == nil {
		t.Fatalf("GetCurrentStaticWallpapers() returned nil map")
	}
	t.Logf("GetCurrentStaticWallpapers() = %v", m)
}

func TestGetAccentState(t *testing.T) {
	state := GetAccentState()
	if state.HasAccent && (state.Accent < -2 || state.Accent > 10) {
		t.Fatalf("GetAccentState() unexpected Accent value: %d", state.Accent)
	}
	t.Logf("GetAccentState() = %+v", state)
}

func TestLoginItemEnabled(t *testing.T) {
	enabled := IsLoginItemEnabled()
	t.Logf("IsLoginItemEnabled() = %v", enabled)
}
