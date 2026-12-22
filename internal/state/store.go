package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	settingsFileName = "settings.json"
	activeFileName   = "active.json"
	originalFileName = "original_mac_state.json"

	defaultRevealThresholdPct = 65
	minRevealThresholdPct     = 40
	maxRevealThresholdPct     = 90

	defaultCooldownSeconds = 6
	minCooldownSeconds     = 1
	maxCooldownSeconds     = 60
)

// DefaultBaseDir returns ~/Library/Application Support/OmarchyThemesForMac.
func DefaultBaseDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, "Library", "Application Support", "OmarchyThemesForMac"), nil
}

// TriggerSettings controls when animated wallpaper playback triggers.
type TriggerSettings struct {
	OnThemeSwitch      bool `json:"on_theme_switch"`
	OnWake             bool `json:"on_wake"`
	OnUnlock           bool `json:"on_unlock"`
	OnSessionActive    bool `json:"on_session_active"`
	OnSpaceSwitch      bool `json:"on_space_switch"`
	OnDesktopReveal    bool `json:"on_desktop_reveal"`
	RevealThresholdPct int  `json:"reveal_threshold_pct"`
	CooldownSeconds    int  `json:"cooldown_seconds"`
}

// PowerSettings controls power-saving pause rules.
type PowerSettings struct {
	PauseWhenOccluded   bool `json:"pause_when_occluded"`
	PauseOnLowPowerMode bool `json:"pause_on_low_power_mode"`
	PauseOnBattery      bool `json:"pause_on_battery"`
}

// DisplaySettings controls desktop layer placement.
type DisplaySettings struct {
	BehindWidgets bool `json:"behind_widgets"`
}

// UpdateSettings holds auto-updater preferences and persisted check metadata.
type UpdateSettings struct {
	AutoCheck      bool   `json:"auto_check"`
	LastCheckedAt  string `json:"last_checked_at"`
	SkippedVersion string `json:"skipped_version"`
}

// Settings holds persisted user preferences for OmarchyThemesForMac.
type Settings struct {
	WallpaperMode  string                       `json:"wallpaper_mode"`
	SortMode       string                       `json:"sort_mode"`
	Triggers       TriggerSettings              `json:"triggers"`
	Power          PowerSettings                `json:"power"`
	Display        DisplaySettings              `json:"display"`
	Adapters       map[string]bool              `json:"adapters"`
	AdapterOptions map[string]map[string]string `json:"adapter_options"`
	LaunchAtLogin  bool                         `json:"launch_at_login"`
	Updates        UpdateSettings               `json:"updates"`
}

// DefaultSettings returns the default user settings with non-nil maps.
func DefaultSettings() Settings {
	return Settings{
		WallpaperMode: "auto",
		SortMode:      "recent",
		Triggers: TriggerSettings{
			OnThemeSwitch:      true,
			OnWake:             true,
			OnUnlock:           true,
			OnSessionActive:    true,
			OnSpaceSwitch:      false,
			OnDesktopReveal:    true,
			RevealThresholdPct: defaultRevealThresholdPct,
			CooldownSeconds:    defaultCooldownSeconds,
		},
		Power: PowerSettings{
			PauseWhenOccluded:   true,
			PauseOnLowPowerMode: true,
			PauseOnBattery:      false,
		},
		Display: DisplaySettings{
			BehindWidgets: false,
		},
		Adapters: map[string]bool{
			"macos-appearance": true,
			"macos-accent":     false,
		},
		AdapterOptions: map[string]map[string]string{},
		LaunchAtLogin:  false,
		Updates: UpdateSettings{
			AutoCheck: true,
		},
	}
}

// ActiveState records the currently applied theme and scene.
type ActiveState struct {
	ThemeSlug       string   `json:"theme_slug"`
	ThemeName       string   `json:"theme_name"`
	Commit          string   `json:"commit"`
	SceneStem       string   `json:"scene_stem"`
	ResolvedMode    string   `json:"resolved_mode"`
	AppliedAt       string   `json:"applied_at"`
	Paused          bool     `json:"paused"`
	AppliedAdapters []string `json:"applied_adapters"`
}

// OriginalMacState captures the user's pre-Omarchy macOS state for restoration.
type OriginalMacState struct {
	Captured          bool              `json:"captured"`
	CapturedAt        string            `json:"captured_at"`
	WallpaperPaths    map[string]string `json:"wallpaper_paths"`
	DarkMode          bool              `json:"dark_mode"`
	HasAccentColor    bool              `json:"has_accent_color"`
	AccentColor       int               `json:"accent_color"`
	HasHighlightColor bool              `json:"has_highlight_color"`
	HighlightColor    string            `json:"highlight_color"`
	AdapterBackups    map[string]string `json:"adapter_backups"`
}

// Store manages thread-safe atomic JSON persistence under baseDir.
type Store struct {
	mu       sync.RWMutex
	baseDir  string
	settings Settings
	active   ActiveState
	original OriginalMacState
}

// NewStore initializes a Store under baseDir (defaulting to DefaultBaseDir if empty)
// and loads any existing state files.
func NewStore(baseDir string) (*Store, error) {
	if baseDir == "" {
		var err error
		baseDir, err = DefaultBaseDir()
		if err != nil {
			return nil, err
		}
	}

	s := &Store{
		baseDir:  baseDir,
		settings: DefaultSettings(),
		original: OriginalMacState{
			WallpaperPaths: map[string]string{},
			AdapterBackups: map[string]string{},
		},
	}

	for _, dir := range []string{s.baseDir, s.CacheDir(), s.ThemesDir()} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", dir, err)
		}
	}

	if err := s.loadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) BaseDir() string   { return s.baseDir }
func (s *Store) CacheDir() string  { return filepath.Join(s.baseDir, "cache") }
func (s *Store) ThemesDir() string { return filepath.Join(s.baseDir, "themes") }

func (s *Store) settingsPath() string { return filepath.Join(s.baseDir, settingsFileName) }
func (s *Store) activePath() string   { return filepath.Join(s.baseDir, activeFileName) }
func (s *Store) originalPath() string { return filepath.Join(s.baseDir, originalFileName) }

func (s *Store) loadAll() error {
	if data, err := os.ReadFile(s.settingsPath()); err == nil {
		cfg := DefaultSettings()
		if err := json.Unmarshal(data, &cfg); err != nil {
			return fmt.Errorf("parse %s: %w", settingsFileName, err)
		}
		s.settings = normalizeSettings(cfg)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s: %w", settingsFileName, err)
	}

	if data, err := os.ReadFile(s.activePath()); err == nil {
		var active ActiveState
		if err := json.Unmarshal(data, &active); err != nil {
			return fmt.Errorf("parse %s: %w", activeFileName, err)
		}
		s.active = cloneActiveState(active)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s: %w", activeFileName, err)
	}

	if data, err := os.ReadFile(s.originalPath()); err == nil {
		var orig OriginalMacState
		if err := json.Unmarshal(data, &orig); err != nil {
			return fmt.Errorf("parse %s: %w", originalFileName, err)
		}
		s.original = cloneOriginalState(orig)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read %s: %w", originalFileName, err)
	}

	return nil
}

// GetSettings returns a deep copy of current Settings.
func (s *Store) GetSettings() Settings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneSettings(s.settings)
}

// SaveSettings normalizes and persists settings atomically.
// A stale UI save with an empty or older Updates.LastCheckedAt will not roll
// back a newer persisted check timestamp.
func (s *Store) SaveSettings(cfg Settings) error {
	normalized := normalizeSettings(cfg)
	s.mu.Lock()
	defer s.mu.Unlock()
	if cur := s.settings.Updates.LastCheckedAt; cur != "" {
		if curTime, err := time.Parse(time.RFC3339, cur); err == nil {
			incoming := normalized.Updates.LastCheckedAt
			if incoming == "" {
				normalized.Updates.LastCheckedAt = cur
			} else if inTime, err := time.Parse(time.RFC3339, incoming); err == nil && inTime.Before(curTime) {
				normalized.Updates.LastCheckedAt = cur
			}
		}
	}
	if err := writeJSONAtomic(s.settingsPath(), normalized); err != nil {
		return err
	}
	s.settings = normalized
	return nil
}

// RecordUpdateCheck atomically persists the timestamp of the latest successful update check.
func (s *Store) RecordUpdateCheck(t time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneSettings(s.settings)
	next.Updates.LastCheckedAt = t.UTC().Format(time.RFC3339)
	if err := writeJSONAtomic(s.settingsPath(), next); err != nil {
		return err
	}
	s.settings = next
	return nil
}

// SetSkippedUpdateVersion atomically persists the user's skipped update version (without leading "v").
func (s *Store) SetSkippedUpdateVersion(ver string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := cloneSettings(s.settings)
	next.Updates.SkippedVersion = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if err := writeJSONAtomic(s.settingsPath(), next); err != nil {
		return err
	}
	s.settings = next
	return nil
}

// GetActiveState returns a copy of current ActiveState.
func (s *Store) GetActiveState() ActiveState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneActiveState(s.active)
}

// SaveActiveState persists ActiveState atomically.
func (s *Store) SaveActiveState(a ActiveState) error {
	cloned := cloneActiveState(a)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeJSONAtomic(s.activePath(), cloned); err != nil {
		return err
	}
	s.active = cloned
	return nil
}

// ClearActiveState clears in-memory ActiveState and removes active.json.
func (s *Store) ClearActiveState() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.activePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.active = ActiveState{}
	return nil
}

// GetOriginalState returns a deep copy of OriginalMacState.
func (s *Store) GetOriginalState() OriginalMacState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneOriginalState(s.original)
}

// CaptureOriginalIfNeeded captures snapshot once if not already captured.
// Any previously recorded AdapterBackups entries are preserved.
// Returns true if a new snapshot was saved.
func (s *Store) CaptureOriginalIfNeeded(snapshot OriginalMacState) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.original.Captured {
		return false, nil
	}

	next := cloneOriginalState(snapshot)
	next.Captured = true
	if next.CapturedAt == "" {
		next.CapturedAt = time.Now().UTC().Format(time.RFC3339)
	}
	for k, v := range s.original.AdapterBackups {
		next.AdapterBackups[k] = v
	}

	if err := writeJSONAtomic(s.originalPath(), next); err != nil {
		return false, err
	}
	s.original = next
	return true, nil
}

// SetAdapterBackup stores a single adapter backup entry without disturbing other fields.
func (s *Store) SetAdapterBackup(key, val string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	next := cloneOriginalState(s.original)
	next.AdapterBackups[key] = val
	if err := writeJSONAtomic(s.originalPath(), next); err != nil {
		return err
	}
	s.original = next
	return nil
}

// ResetOriginalState clears in-memory OriginalMacState and removes original_mac_state.json.
func (s *Store) ResetOriginalState() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.Remove(s.originalPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	s.original = OriginalMacState{
		WallpaperPaths: map[string]string{},
		AdapterBackups: map[string]string{},
	}
	return nil
}

func normalizeSettings(cfg Settings) Settings {
	out := cloneSettings(cfg)

	switch out.WallpaperMode {
	case "auto", "intro+loop", "loop", "intro", "static":
	default:
		out.WallpaperMode = "auto"
	}

	switch out.SortMode {
	case "recent", "stars", "name", "installed":
	default:
		out.SortMode = "recent"
	}

	if out.Triggers.RevealThresholdPct == 0 {
		out.Triggers.RevealThresholdPct = defaultRevealThresholdPct
	} else if out.Triggers.RevealThresholdPct < minRevealThresholdPct {
		out.Triggers.RevealThresholdPct = minRevealThresholdPct
	} else if out.Triggers.RevealThresholdPct > maxRevealThresholdPct {
		out.Triggers.RevealThresholdPct = maxRevealThresholdPct
	}

	if out.Triggers.CooldownSeconds == 0 {
		out.Triggers.CooldownSeconds = defaultCooldownSeconds
	} else if out.Triggers.CooldownSeconds < minCooldownSeconds {
		out.Triggers.CooldownSeconds = minCooldownSeconds
	} else if out.Triggers.CooldownSeconds > maxCooldownSeconds {
		out.Triggers.CooldownSeconds = maxCooldownSeconds
	}

	return out
}

func cloneSettings(cfg Settings) Settings {
	out := cfg
	if cfg.Adapters == nil {
		out.Adapters = map[string]bool{
			"macos-appearance": true,
			"macos-accent":     false,
		}
	} else {
		out.Adapters = make(map[string]bool, len(cfg.Adapters))
		for k, v := range cfg.Adapters {
			out.Adapters[k] = v
		}
	}

	if cfg.AdapterOptions == nil {
		out.AdapterOptions = map[string]map[string]string{}
	} else {
		out.AdapterOptions = make(map[string]map[string]string, len(cfg.AdapterOptions))
		for k, m := range cfg.AdapterOptions {
			cp := make(map[string]string, len(m))
			for mk, mv := range m {
				cp[mk] = mv
			}
			out.AdapterOptions[k] = cp
		}
	}
	return out
}

func cloneActiveState(a ActiveState) ActiveState {
	out := a
	if a.AppliedAdapters != nil {
		out.AppliedAdapters = make([]string, len(a.AppliedAdapters))
		copy(out.AppliedAdapters, a.AppliedAdapters)
	}
	return out
}

func cloneOriginalState(o OriginalMacState) OriginalMacState {
	out := o
	if o.WallpaperPaths == nil {
		out.WallpaperPaths = map[string]string{}
	} else {
		out.WallpaperPaths = make(map[string]string, len(o.WallpaperPaths))
		for k, v := range o.WallpaperPaths {
			out.WallpaperPaths[k] = v
		}
	}
	if o.AdapterBackups == nil {
		out.AdapterBackups = map[string]string{}
	} else {
		out.AdapterBackups = make(map[string]string, len(o.AdapterBackups))
		for k, v := range o.AdapterBackups {
			out.AdapterBackups[k] = v
		}
	}
	return out
}

func writeJSONAtomic(dst string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal %s: %w", filepath.Base(dst), err)
	}
	data = append(data, '\n')

	tmp := dst + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create temp %s: %w", filepath.Base(tmp), err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("write %s: %w", filepath.Base(tmp), err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close %s: %w", filepath.Base(tmp), err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename %s: %w", filepath.Base(dst), err)
	}
	return nil
}
