//go:build !darwin

package macos

import "errors"

// WallMode selects how the wallpaper engine displays a theme.
type WallMode int

const (
	WallStatic    WallMode = 0
	WallIntro     WallMode = 1
	WallLoop      WallMode = 2
	WallIntroLoop WallMode = 3
)

// WallpaperConfig configures the native wallpaper overlay stack.
type WallpaperConfig struct {
	WallMode      WallMode
	StillPath     string
	IntroPath     string
	LoopPath      string
	BehindWidgets bool
}

// MonitorConfig configures wake, unlock, session, space, reveal, and power behaviors.
type MonitorConfig struct {
	OnWake              bool
	OnUnlock            bool
	OnSessionActive     bool
	OnSpaceSwitch       bool
	OnDesktopReveal     bool
	RevealThresholdPct  int
	CooldownSeconds     int
	PauseWhenOccluded   bool
	PauseOnLowPowerMode bool
	PauseOnBattery      bool
}

// EngineEvent represents an asynchronous event emitted by the native macOS engine.
type EngineEvent struct {
	Kind         string
	Reason       string
	UncoveredPct int
	Occluded     bool
	Playing      bool
	Paused       bool
	Phase        string
}

// AccentState captures macOS accent and highlight preferences for save/restore.
type AccentState struct {
	HasAccent    bool
	Accent       int
	HasHighlight bool
	Highlight    string
}

var eventCh = make(chan EngineEvent, 64)

func Events() <-chan EngineEvent                                                   { return eventCh }
func Init()                                                                        {}
func Shutdown()                                                                    {}
func ApplyWallpaper(cfg WallpaperConfig)                                           {}
func ClearOverlay()                                                                {}
func ReplayIntro(reason string)                                                    {}
func SetPaused(paused bool)                                                        {}
func IsPaused() bool                                                               { return false }
func SetStaticAllScreens(imagePath string) bool                                    { return false }
func SetStaticByMap(paths map[string]string) bool                                  { return false }
func GetCurrentStaticWallpapers() (map[string]string, error)                       { return map[string]string{}, nil }
func NotifyOcclusion(occluded bool)                                                {}
func NotifySystemActive(active bool)                                               {}
func OnSpaceChange()                                                               {}
func UpdateMonitorConfig(cfg MonitorConfig)                                        {}
func CurrentUncoveredPct() int                                                     { return 100 }
func IsDarkMode() bool                                                             { return false }
func SetDarkMode(dark bool) bool                                                   { return false }
func GetAccentState() AccentState                                                  { return AccentState{} }
func SetAccent(useAccent bool, accent int, useHighlight bool, highlightRGB string) {}
func ResetAccent(state AccentState)                                                {}
func IsLoginItemEnabled() bool                                                     { return false }
func SetLoginItemEnabled(enabled bool) error                                       { return errors.New("unsupported platform") }
func ActivateApp()                                                                 {}
