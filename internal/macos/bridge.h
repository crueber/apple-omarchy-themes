#ifndef OM_BRIDGE_H
#define OM_BRIDGE_H

#include <stdbool.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

typedef enum OMWallMode {
    OM_WALL_STATIC = 0,
    OM_WALL_INTRO = 1,
    OM_WALL_LOOP = 2,
    OM_WALL_INTRO_LOOP = 3
} OMWallMode;

typedef struct OMWallpaperConfig {
    int wallMode;
    const char *stillPath;
    const char *introPath;
    const char *loopPath;
    bool behindWidgets;
} OMWallpaperConfig;

typedef struct OMMonitorConfig {
    bool onWake;
    bool onUnlock;
    bool onSessionActive;
    bool onSpaceSwitch;
    bool onDesktopReveal;
    int revealThresholdPct;
    int cooldownSeconds;
    bool pauseWhenOccluded;
    bool pauseOnLowPowerMode;
    bool pauseOnBattery;
} OMMonitorConfig;

// Engine lifecycle
void om_engine_init(void);
void om_engine_shutdown(void);

// Wallpaper management
void om_wallpaper_apply(OMWallpaperConfig cfg);
void om_wallpaper_clear_overlay(void);
void om_wallpaper_replay_intro(const char *reason);
void om_wallpaper_set_paused(bool paused);
bool om_wallpaper_is_paused(void);
bool om_wallpaper_set_static_all_screens(const char *imagePath);
bool om_wallpaper_set_static_by_map(const char *jsonMap);
char *om_wallpaper_get_current_static(void);
void om_wallpaper_notify_occlusion(bool occluded);
void om_wallpaper_notify_system_active(bool active);
void om_wallpaper_on_space_change(void);

// Desktop / power monitoring
void om_monitor_update_config(OMMonitorConfig cfg);
int om_monitor_current_uncovered_pct(void);

// Appearance & system integration
bool om_appearance_is_dark(void);
bool om_appearance_set_dark(bool dark);
bool om_appearance_get_accent(bool *hasAccent, int *accentOut, bool *hasHighlight, char **highlightOut);
void om_appearance_set_accent(bool useAccent, int accent, bool useHighlight, const char *highlightRGB);
void om_appearance_reset_accent(bool hadAccent, int accent, bool hadHighlight, const char *highlightRGB);
bool om_login_item_is_enabled(void);
bool om_login_item_set_enabled(bool enabled, char **errOut);
void om_activate_app(void);

// Go callbacks (exported from bridge_darwin.go).
// Non-const char* matches CGo's generated _cgo_export.h prototypes.
// Go copies immediately and never mutates these strings.
extern void omGoOnTriggerEvent(char *reason, int uncoveredPct);
extern void omGoOnCoverageChanged(int uncoveredPct, bool occluded);
extern void omGoOnPlaybackStateChanged(bool playing, bool paused, char *phase);

#ifdef __cplusplus
}
#endif

#endif // OM_BRIDGE_H
