package state

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestDefaultBaseDir(t *testing.T) {
	dir, err := DefaultBaseDir()
	if err != nil {
		t.Fatalf("DefaultBaseDir failed: %v", err)
	}
	wantSuffix := filepath.Join("Library", "Application Support", "OmarchyThemesForMac")
	if !strings.HasSuffix(dir, wantSuffix) {
		t.Fatalf("DefaultBaseDir()=%q, expected suffix %q", dir, wantSuffix)
	}
}

func TestStoreDefaultsAndSettingsRoundTrip(t *testing.T) {
	base := t.TempDir()
	s, err := NewStore(base)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	got := s.GetSettings()
	if got.WallpaperMode != "auto" {
		t.Fatalf("default WallpaperMode=%q, want auto", got.WallpaperMode)
	}
	if got.SortMode != "recent" {
		t.Fatalf("default SortMode=%q, want recent", got.SortMode)
	}
	if got.Triggers.RevealThresholdPct != 65 || got.Triggers.CooldownSeconds != 6 {
		t.Fatalf("unexpected trigger defaults: %+v", got.Triggers)
	}
	if !got.Power.PauseWhenOccluded || !got.Power.PauseOnLowPowerMode || got.Power.PauseOnBattery {
		t.Fatalf("unexpected power defaults: %+v", got.Power)
	}
	if got.Display.BehindWidgets {
		t.Fatalf("unexpected display defaults: %+v", got.Display)
	}
	if !got.Adapters["macos-appearance"] || got.Adapters["macos-accent"] {
		t.Fatalf("unexpected adapter defaults: %+v", got.Adapters)
	}
	if got.AdapterOptions == nil {
		t.Fatal("expected non-nil AdapterOptions map")
	}
	if !got.Updates.AutoCheck {
		t.Fatalf("expected default Updates.AutoCheck=true, got %+v", got.Updates)
	}

	// Mutating returned copy must not affect internal store state.
	got.Adapters["macos-accent"] = true
	if s.GetSettings().Adapters["macos-accent"] {
		t.Fatal("mutating returned Settings leaked into Store")
	}

	// Save custom settings and reload from disk.
	custom := DefaultSettings()
	custom.WallpaperMode = "loop"
	custom.Triggers.RevealThresholdPct = 80
	custom.Triggers.CooldownSeconds = 12
	custom.Adapters["macos-accent"] = true
	custom.AdapterOptions["ghostty"] = map[string]string{"font": "JetBrains Mono"}
	custom.LaunchAtLogin = true
	if err := s.SaveSettings(custom); err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}

	reloaded, err := NewStore(base)
	if err != nil {
		t.Fatalf("reload NewStore failed: %v", err)
	}
	if !reflect.DeepEqual(reloaded.GetSettings(), custom) {
		t.Fatalf("reloaded settings=%+v, want %+v", reloaded.GetSettings(), custom)
	}
}

func TestSettingsClampingAndNormalization(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	low := DefaultSettings()
	low.WallpaperMode = "bogus"
	low.SortMode = "bogus"
	low.Triggers.RevealThresholdPct = 10
	low.Triggers.CooldownSeconds = -5
	if err := s.SaveSettings(low); err != nil {
		t.Fatal(err)
	}
	got := s.GetSettings()
	if got.WallpaperMode != "auto" {
		t.Fatalf("WallpaperMode=%q, want auto", got.WallpaperMode)
	}
	if got.SortMode != "recent" {
		t.Fatalf("SortMode=%q, want recent", got.SortMode)
	}
	if got.Triggers.RevealThresholdPct != 40 {
		t.Fatalf("RevealThresholdPct=%d, want 40", got.Triggers.RevealThresholdPct)
	}
	if got.Triggers.CooldownSeconds != 1 {
		t.Fatalf("CooldownSeconds=%d, want 1", got.Triggers.CooldownSeconds)
	}

	high := DefaultSettings()
	high.Triggers.RevealThresholdPct = 99
	high.Triggers.CooldownSeconds = 120
	if err := s.SaveSettings(high); err != nil {
		t.Fatal(err)
	}
	got = s.GetSettings()
	if got.Triggers.RevealThresholdPct != 90 {
		t.Fatalf("RevealThresholdPct=%d, want 90", got.Triggers.RevealThresholdPct)
	}
	if got.Triggers.CooldownSeconds != 60 {
		t.Fatalf("CooldownSeconds=%d, want 60", got.Triggers.CooldownSeconds)
	}

	zero := Settings{}
	if err := s.SaveSettings(zero); err != nil {
		t.Fatal(err)
	}
	got = s.GetSettings()
	if got.SortMode != "recent" {
		t.Fatalf("expected default SortMode recent for zero value, got %q", got.SortMode)
	}
	if got.Triggers.RevealThresholdPct != 65 || got.Triggers.CooldownSeconds != 6 {
		t.Fatalf("expected defaults for zero values, got threshold=%d cooldown=%d",
			got.Triggers.RevealThresholdPct, got.Triggers.CooldownSeconds)
	}

	// Verify all valid sort modes round-trip.
	for _, mode := range []string{"stars", "name", "installed", "recent"} {
		cfg := DefaultSettings()
		cfg.SortMode = mode
		if err := s.SaveSettings(cfg); err != nil {
			t.Fatal(err)
		}
		if gotMode := s.GetSettings().SortMode; gotMode != mode {
			t.Fatalf("SortMode=%q after save, want %q", gotMode, mode)
		}
	}
}

func TestActiveAndOriginalStateLifecycle(t *testing.T) {
	base := t.TempDir()
	s, err := NewStore(base)
	if err != nil {
		t.Fatal(err)
	}

	active := ActiveState{
		ThemeSlug:       "sumi",
		ThemeName:       "Sumi",
		Commit:          "abc123",
		SceneStem:       "1-gravity",
		ResolvedMode:    "intro+loop",
		AppliedAt:       "2026-12-21T20:00:00Z",
		Paused:          false,
		AppliedAdapters: []string{"macos-appearance"},
	}
	if err := s.SaveActiveState(active); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(base)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(reloaded.GetActiveState(), active) {
		t.Fatalf("reloaded active=%+v, want %+v", reloaded.GetActiveState(), active)
	}
	if err := reloaded.ClearActiveState(); err != nil {
		t.Fatal(err)
	}
	if reloaded.GetActiveState().ThemeSlug != "" {
		t.Fatal("expected cleared ActiveState")
	}

	// Backup set before capture must be preserved by CaptureOriginalIfNeeded.
	if err := s.SetAdapterBackup("ghostty", "backup-content-1"); err != nil {
		t.Fatal(err)
	}

	first := OriginalMacState{
		WallpaperPaths: map[string]string{"display-1": "/orig/wall.heic"},
		DarkMode:       true,
		HasAccentColor: true,
		AccentColor:    4,
		AdapterBackups: map[string]string{"nvim": "orig-nvim"},
	}
	captured, err := s.CaptureOriginalIfNeeded(first)
	if err != nil || !captured {
		t.Fatalf("expected first capture=true err=nil, got captured=%v err=%v", captured, err)
	}

	// Second capture must be ignored (capture-once semantics).
	second := OriginalMacState{
		WallpaperPaths: map[string]string{"display-1": "/new/wall.heic"},
		DarkMode:       false,
	}
	captured, err = s.CaptureOriginalIfNeeded(second)
	if err != nil || captured {
		t.Fatalf("expected second capture=false err=nil, got captured=%v err=%v", captured, err)
	}

	// Additional adapter backup must not clobber existing state or backups.
	if err := s.SetAdapterBackup("kitty", "orig-kitty"); err != nil {
		t.Fatal(err)
	}

	orig := s.GetOriginalState()
	if !orig.Captured || orig.CapturedAt == "" || !orig.DarkMode || orig.AccentColor != 4 {
		t.Fatalf("unexpected OriginalMacState: %+v", orig)
	}
	if orig.WallpaperPaths["display-1"] != "/orig/wall.heic" {
		t.Fatalf("wallpaper overwritten: %+v", orig.WallpaperPaths)
	}
	if orig.AdapterBackups["ghostty"] != "backup-content-1" ||
		orig.AdapterBackups["nvim"] != "orig-nvim" ||
		orig.AdapterBackups["kitty"] != "orig-kitty" {
		t.Fatalf("adapter backups not preserved: %+v", orig.AdapterBackups)
	}

	// Reset clears memory and removes file.
	if err := s.ResetOriginalState(); err != nil {
		t.Fatal(err)
	}
	if s.GetOriginalState().Captured {
		t.Fatal("expected Captured=false after reset")
	}
	if _, err := os.Stat(filepath.Join(base, originalFileName)); !os.IsNotExist(err) {
		t.Fatalf("expected original_mac_state.json removed, err=%v", err)
	}
}

func TestUpdateSettingsPersistenceAndLegacyDefaults(t *testing.T) {
	base := t.TempDir()
	// Legacy v0.2.0 settings.json without "updates" must default AutoCheck to true.
	legacyJSON := `{"wallpaper_mode":"loop","sort_mode":"stars","triggers":{"reveal_threshold_pct":65,"cooldown_seconds":6},"adapters":{"macos-appearance":true}}`
	if err := os.WriteFile(filepath.Join(base, settingsFileName), []byte(legacyJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := NewStore(base)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}
	got := s.GetSettings()
	if !got.Updates.AutoCheck {
		t.Fatalf("expected legacy settings to default Updates.AutoCheck=true, got %+v", got.Updates)
	}

	// Explicit false must persist cleanly.
	got.Updates.AutoCheck = false
	if err := s.SaveSettings(got); err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewStore(base)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.GetSettings().Updates.AutoCheck {
		t.Fatal("expected explicit Updates.AutoCheck=false to persist")
	}

	// RecordUpdateCheck and SetSkippedUpdateVersion persist atomically.
	t1 := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	if err := reloaded.RecordUpdateCheck(t1); err != nil {
		t.Fatal(err)
	}
	if err := reloaded.SetSkippedUpdateVersion(" v0.3.0 "); err != nil {
		t.Fatal(err)
	}
	after, err := NewStore(base)
	if err != nil {
		t.Fatal(err)
	}
	if after.GetSettings().Updates.LastCheckedAt != "2026-12-22T12:00:00Z" {
		t.Fatalf("LastCheckedAt=%q, want 2026-12-22T12:00:00Z", after.GetSettings().Updates.LastCheckedAt)
	}
	if after.GetSettings().Updates.SkippedVersion != "0.3.0" {
		t.Fatalf("SkippedVersion=%q, want 0.3.0", after.GetSettings().Updates.SkippedVersion)
	}

	// Stale UI SaveSettings with empty or older LastCheckedAt must not roll back newer timestamp.
	stale := after.GetSettings()
	stale.Updates.LastCheckedAt = ""
	if err := after.SaveSettings(stale); err != nil {
		t.Fatal(err)
	}
	if after.GetSettings().Updates.LastCheckedAt != "2026-12-22T12:00:00Z" {
		t.Fatalf("empty LastCheckedAt overwrote persisted timestamp: %q", after.GetSettings().Updates.LastCheckedAt)
	}

	older := after.GetSettings()
	older.Updates.LastCheckedAt = "2026-12-20T00:00:00Z"
	if err := after.SaveSettings(older); err != nil {
		t.Fatal(err)
	}
	if after.GetSettings().Updates.LastCheckedAt != "2026-12-22T12:00:00Z" {
		t.Fatalf("older LastCheckedAt overwrote newer timestamp: %q", after.GetSettings().Updates.LastCheckedAt)
	}

	// Newer LastCheckedAt is accepted.
	newer := after.GetSettings()
	newer.Updates.LastCheckedAt = "2026-12-23T12:00:00Z"
	if err := after.SaveSettings(newer); err != nil {
		t.Fatal(err)
	}
	if after.GetSettings().Updates.LastCheckedAt != "2026-12-23T12:00:00Z" {
		t.Fatalf("newer LastCheckedAt was not saved: %q", after.GetSettings().Updates.LastCheckedAt)
	}
}
