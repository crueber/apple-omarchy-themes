//go:build darwin

package macos

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework Cocoa -framework AVFoundation -framework QuartzCore -framework CoreGraphics -framework CoreMedia -framework IOKit -framework ServiceManagement
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"unsafe"
)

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

func emitEvent(ev EngineEvent) {
	select {
	case eventCh <- ev:
	default:
	}
}

//export omGoOnTriggerEvent
func omGoOnTriggerEvent(reason *C.char, uncoveredPct C.int) {
	var r string
	if reason != nil {
		r = C.GoString(reason)
	}
	emitEvent(EngineEvent{
		Kind:         "trigger",
		Reason:       r,
		UncoveredPct: int(uncoveredPct),
	})
}

//export omGoOnCoverageChanged
func omGoOnCoverageChanged(uncoveredPct C.int, occluded C.bool) {
	emitEvent(EngineEvent{
		Kind:         "coverage",
		UncoveredPct: int(uncoveredPct),
		Occluded:     bool(occluded),
	})
}

//export omGoOnPlaybackStateChanged
func omGoOnPlaybackStateChanged(playing C.bool, paused C.bool, phase *C.char) {
	var p string
	if phase != nil {
		p = C.GoString(phase)
	}
	emitEvent(EngineEvent{
		Kind:    "playback",
		Playing: bool(playing),
		Paused:  bool(paused),
		Phase:   p,
	})
}

// Events returns a receive-only buffered channel of native engine events.
func Events() <-chan EngineEvent {
	return eventCh
}

// Init initializes the native wallpaper manager and desktop monitor.
func Init() {
	C.om_engine_init()
}

// Shutdown tears down overlay windows, players, timers, and observers.
func Shutdown() {
	C.om_engine_shutdown()
}

// ApplyWallpaper applies the configured static/intro/loop wallpaper stack.
func ApplyWallpaper(cfg WallpaperConfig) {
	still := C.CString(cfg.StillPath)
	intro := C.CString(cfg.IntroPath)
	loop := C.CString(cfg.LoopPath)
	defer C.free(unsafe.Pointer(still))
	defer C.free(unsafe.Pointer(intro))
	defer C.free(unsafe.Pointer(loop))

	cCfg := C.OMWallpaperConfig{
		wallMode:      C.int(cfg.WallMode),
		stillPath:     still,
		introPath:     intro,
		loopPath:      loop,
		behindWidgets: C.bool(cfg.BehindWidgets),
	}
	C.om_wallpaper_apply(cCfg)
}

// ClearOverlay removes all animated wallpaper overlay windows and players.
func ClearOverlay() {
	C.om_wallpaper_clear_overlay()
}

// ReplayIntro replays the configured intro video (with smooth handoff to loop/static).
func ReplayIntro(reason string) {
	r := C.CString(reason)
	defer C.free(unsafe.Pointer(r))
	C.om_wallpaper_replay_intro(r)
}

// SetPaused sets the user-controlled pause state.
func SetPaused(paused bool) {
	C.om_wallpaper_set_paused(C.bool(paused))
}

// IsPaused reports whether playback is currently effectively paused.
func IsPaused() bool {
	return bool(C.om_wallpaper_is_paused())
}

// SetStaticAllScreens applies the given image path as the desktop wallpaper on all screens.
func SetStaticAllScreens(imagePath string) bool {
	p := C.CString(imagePath)
	defer C.free(unsafe.Pointer(p))
	return bool(C.om_wallpaper_set_static_all_screens(p))
}

// SetStaticByMap restores per-screen static desktop wallpapers keyed by NSScreenNumber or index.
func SetStaticByMap(paths map[string]string) bool {
	if len(paths) == 0 {
		return false
	}
	data, err := json.Marshal(paths)
	if err != nil {
		return false
	}
	j := C.CString(string(data))
	defer C.free(unsafe.Pointer(j))
	return bool(C.om_wallpaper_set_static_by_map(j))
}

// GetCurrentStaticWallpapers returns the current static desktop image path for each screen.
func GetCurrentStaticWallpapers() (map[string]string, error) {
	cJSON := C.om_wallpaper_get_current_static()
	if cJSON == nil {
		return map[string]string{}, nil
	}
	defer C.free(unsafe.Pointer(cJSON))
	raw := C.GoString(cJSON)
	out := make(map[string]string)
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// NotifyOcclusion updates the occlusion pause gate.
func NotifyOcclusion(occluded bool) {
	C.om_wallpaper_notify_occlusion(C.bool(occluded))
}

// NotifySystemActive updates the sleep/lock/session pause gate.
func NotifySystemActive(active bool) {
	C.om_wallpaper_notify_system_active(C.bool(active))
}

// OnSpaceChange verifies/re-applies the active static wallpaper on space changes.
func OnSpaceChange() {
	C.om_wallpaper_on_space_change()
}

// UpdateMonitorConfig updates trigger, coverage, occlusion, and power policies.
func UpdateMonitorConfig(cfg MonitorConfig) {
	cCfg := C.OMMonitorConfig{
		onWake:              C.bool(cfg.OnWake),
		onUnlock:            C.bool(cfg.OnUnlock),
		onSessionActive:     C.bool(cfg.OnSessionActive),
		onSpaceSwitch:       C.bool(cfg.OnSpaceSwitch),
		onDesktopReveal:     C.bool(cfg.OnDesktopReveal),
		revealThresholdPct:  C.int(cfg.RevealThresholdPct),
		cooldownSeconds:     C.int(cfg.CooldownSeconds),
		pauseWhenOccluded:   C.bool(cfg.PauseWhenOccluded),
		pauseOnLowPowerMode: C.bool(cfg.PauseOnLowPowerMode),
		pauseOnBattery:      C.bool(cfg.PauseOnBattery),
	}
	C.om_monitor_update_config(cCfg)
}

// CurrentUncoveredPct returns the percentage (0..100) of the main display uncovered by normal windows.
func CurrentUncoveredPct() int {
	return int(C.om_monitor_current_uncovered_pct())
}

// IsDarkMode reports whether macOS appearance is currently dark.
func IsDarkMode() bool {
	return bool(C.om_appearance_is_dark())
}

// SetDarkMode switches macOS dark/light appearance mode.
func SetDarkMode(dark bool) bool {
	return bool(C.om_appearance_set_dark(C.bool(dark)))
}

// GetAccentState reads the current macOS accent and highlight color preferences.
func GetAccentState() AccentState {
	var hasAccent C.bool
	var accent C.int
	var hasHighlight C.bool
	var highlight *C.char

	C.om_appearance_get_accent(&hasAccent, &accent, &hasHighlight, &highlight)
	state := AccentState{
		HasAccent:    bool(hasAccent),
		Accent:       int(accent),
		HasHighlight: bool(hasHighlight),
	}
	if highlight != nil {
		state.Highlight = C.GoString(highlight)
		C.free(unsafe.Pointer(highlight))
	}
	return state
}

// SetAccent writes macOS accent and highlight color preferences and notifies observers.
func SetAccent(useAccent bool, accent int, useHighlight bool, highlightRGB string) {
	var h *C.char
	if highlightRGB != "" {
		h = C.CString(highlightRGB)
		defer C.free(unsafe.Pointer(h))
	}
	C.om_appearance_set_accent(C.bool(useAccent), C.int(accent), C.bool(useHighlight), h)
}

// ResetAccent restores a previously captured AccentState.
func ResetAccent(state AccentState) {
	var h *C.char
	if state.Highlight != "" {
		h = C.CString(state.Highlight)
		defer C.free(unsafe.Pointer(h))
	}
	C.om_appearance_reset_accent(C.bool(state.HasAccent), C.int(state.Accent), C.bool(state.HasHighlight), h)
}

// IsLoginItemEnabled reports whether the main app bundle is registered as a login item.
func IsLoginItemEnabled() bool {
	return bool(C.om_login_item_is_enabled())
}

// SetLoginItemEnabled registers or unregisters the main app bundle as a login item.
func SetLoginItemEnabled(enabled bool) error {
	var errOut *C.char
	ok := bool(C.om_login_item_set_enabled(C.bool(enabled), &errOut))
	if ok {
		if errOut != nil {
			C.free(unsafe.Pointer(errOut))
		}
		return nil
	}
	if errOut != nil {
		msg := C.GoString(errOut)
		C.free(unsafe.Pointer(errOut))
		return errors.New(msg)
	}
	return errors.New("failed to update login item setting")
}

// ActivateApp brings the application to the foreground.
func ActivateApp() {
	C.om_activate_app()
}
