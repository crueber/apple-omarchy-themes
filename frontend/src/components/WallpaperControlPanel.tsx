import React from "react";
import { ActiveState, LiveStatus, SceneStatus, Settings, WALLPAPER_MODES } from "../types";

interface WallpaperControlPanelProps {
  active: ActiveState;
  activeScenes: SceneStatus[];
  settings: Settings;
  live: LiveStatus;
  onUpdateSettings: (next: Settings) => void;
  onSwitchScene: (stem: string) => void;
  onNextScene: () => void;
  onReplayIntro: () => void;
  onTogglePause: () => void;
}

const Toggle: React.FC<{ on: boolean; onToggle: () => void; label: string }> = ({
  on,
  onToggle,
  label,
}) => (
  <button
    type="button"
    className={`toggle ${on ? "on" : ""}`}
    onClick={onToggle}
    aria-label={label}
    aria-pressed={on}
  >
    <span className="toggle-knob" />
  </button>
);

export const WallpaperControlPanel: React.FC<WallpaperControlPanelProps> = ({
  active,
  activeScenes,
  settings,
  live,
  onUpdateSettings,
  onSwitchScene,
  onNextScene,
  onReplayIntro,
  onTogglePause,
}) => {
  const hasActive = Boolean(active.theme_slug);
  const canReplay = active.resolved_mode === "intro" || active.resolved_mode === "intro+loop";
  const hasVideo = hasActive && active.resolved_mode !== "static";

  const patchTrigger = <K extends keyof Settings["triggers"]>(
    key: K,
    val: Settings["triggers"][K]
  ) => {
    onUpdateSettings({
      ...settings,
      triggers: { ...settings.triggers, [key]: val },
    });
  };

  const patchPower = <K extends keyof Settings["power"]>(
    key: K,
    val: Settings["power"][K]
  ) => {
    onUpdateSettings({
      ...settings,
      power: { ...settings.power, [key]: val },
    });
  };

  return (
    <div className="panel-stack">
      <div className="card">
        <div className="card-heading">
          <div>
            <h2>Active Wallpaper Engine</h2>
            <p className="card-subtitle">
              {hasActive
                ? `${active.theme_name} · mode: ${active.resolved_mode || "static"}`
                : "Select any theme from Explore to activate desktop wallpapers or videos."}
            </p>
          </div>
          <div style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
            <button className="btn btn-sm" disabled={!hasActive} onClick={onNextScene}>
              Next Background
            </button>
            <button className="btn btn-sm btn-primary" disabled={!canReplay} onClick={onReplayIntro}>
              Replay Intro
            </button>
            <button className="btn btn-sm" disabled={!hasVideo} onClick={onTogglePause}>
              {active.paused ? "Resume Video" : "Pause Video"}
            </button>
          </div>
        </div>

        {activeScenes.length > 0 && (
          <div>
            <h3 className="section-label">Scenes in {active.theme_name}</h3>
            <div className="pill-group" style={{ flexWrap: "wrap", width: "fit-content" }}>
              {activeScenes.map((sc) => (
                <button
                  key={sc.stem}
                  className={`pill ${active.scene_stem === sc.stem ? "active" : ""}`}
                  onClick={() => onSwitchScene(sc.stem)}
                >
                  {sc.display_name || sc.stem}
                </button>
              ))}
            </div>
          </div>
        )}

        <div>
          <h3 className="section-label">Default Playback Mode</h3>
          <div className="pill-group" style={{ flexWrap: "wrap", width: "fit-content" }}>
            {WALLPAPER_MODES.map((m) => (
              <button
                key={m.value}
                className={`pill ${settings.wallpaper_mode === m.value ? "active" : ""}`}
                onClick={() => onUpdateSettings({ ...settings, wallpaper_mode: m.value })}
              >
                {m.label}
              </button>
            ))}
          </div>
        </div>

        <div className="coverage-meter">
          <div className="coverage-stats">
            <span>
              <strong>Desktop Uncovered:</strong> {live.uncovered_pct}%
            </span>
            <span className="badge badge-soft">Phase: {live.phase || "idle"}</span>
            {live.occluded && <span className="badge">Occluded (paused)</span>}
            {live.last_trigger && (
              <span style={{ color: "var(--text-dim)" }}>
                Last trigger: <b>{live.last_trigger}</b>
              </span>
            )}
          </div>
          <div className="coverage-bar">
            <div
              className="coverage-fill"
              style={{ width: `${Math.max(0, Math.min(100, live.uncovered_pct))}%` }}
            />
            <div
              className="coverage-threshold"
              style={{ left: `${settings.triggers.reveal_threshold_pct}%` }}
              title={`Reveal trigger threshold (${settings.triggers.reveal_threshold_pct}%)`}
            />
          </div>
          <div className="hint-note">
            Uses bounds-only Quartz window metadata — never reads window titles and never triggers a
            Screen Recording permission prompt.
          </div>
        </div>
      </div>

      <div className="card">
        <div className="card-heading">
          <div>
            <h2>Intro Video Triggers</h2>
            <p className="card-subtitle">
              Choose when companion intro videos replay before settling onto the loop or still.
            </p>
          </div>
        </div>

        <div className="control-grid">
          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Desktop Comes Into View</span>
              <span className="setting-desc">
                Heuristic trigger on Show Desktop or uncovering windows.
              </span>
            </div>
            <Toggle
              on={settings.triggers.on_desktop_reveal}
              label="Trigger on desktop reveal"
              onToggle={() =>
                patchTrigger("on_desktop_reveal", !settings.triggers.on_desktop_reveal)
              }
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Theme / Scene Switch</span>
              <span className="setting-desc">Play intro whenever you apply a theme or scene.</span>
            </div>
            <Toggle
              on={settings.triggers.on_theme_switch}
              label="Trigger on theme switch"
              onToggle={() => patchTrigger("on_theme_switch", !settings.triggers.on_theme_switch)}
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Screen Unlock</span>
              <span className="setting-desc">Replay intro right after unlocking macOS.</span>
            </div>
            <Toggle
              on={settings.triggers.on_unlock}
              label="Trigger on unlock"
              onToggle={() => patchTrigger("on_unlock", !settings.triggers.on_unlock)}
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Wake from Sleep</span>
              <span className="setting-desc">Replay intro when displays wake back up.</span>
            </div>
            <Toggle
              on={settings.triggers.on_wake}
              label="Trigger on wake"
              onToggle={() => patchTrigger("on_wake", !settings.triggers.on_wake)}
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Session Becomes Active</span>
              <span className="setting-desc">Replay intro on fast user switch / login.</span>
            </div>
            <Toggle
              on={settings.triggers.on_session_active}
              label="Trigger on session active"
              onToggle={() =>
                patchTrigger("on_session_active", !settings.triggers.on_session_active)
              }
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Space Switch</span>
              <span className="setting-desc">Replay intro every time you change Spaces.</span>
            </div>
            <Toggle
              on={settings.triggers.on_space_switch}
              label="Trigger on space switch"
              onToggle={() => patchTrigger("on_space_switch", !settings.triggers.on_space_switch)}
            />
          </div>
        </div>

        <div className="control-grid">
          <div className="slider-row">
            <div className="slider-head">
              <span>Reveal Threshold (Uncovered Area)</span>
              <strong>{settings.triggers.reveal_threshold_pct}%</strong>
            </div>
            <input
              type="range"
              min={40}
              max={90}
              step={5}
              value={settings.triggers.reveal_threshold_pct}
              onChange={(e) => patchTrigger("reveal_threshold_pct", Number(e.target.value))}
            />
          </div>

          <div className="slider-row">
            <div className="slider-head">
              <span>Reveal Cooldown</span>
              <strong>{settings.triggers.cooldown_seconds}s</strong>
            </div>
            <input
              type="range"
              min={1}
              max={60}
              step={1}
              value={settings.triggers.cooldown_seconds}
              onChange={(e) => patchTrigger("cooldown_seconds", Number(e.target.value))}
            />
          </div>
        </div>
      </div>

      <div className="card">
        <div className="card-heading">
          <div>
            <h2>Power &amp; Display Layer</h2>
            <p className="card-subtitle">
              Keep Apple Silicon efficiency high with hardware-decoded AVFoundation auto-pausing.
            </p>
          </div>
        </div>

        <div className="control-grid">
          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Pause When Occluded</span>
              <span className="setting-desc">Stop decoding when fullscreen apps cover the display.</span>
            </div>
            <Toggle
              on={settings.power.pause_when_occluded}
              label="Pause when occluded"
              onToggle={() => patchPower("pause_when_occluded", !settings.power.pause_when_occluded)}
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Pause on Low Power Mode</span>
              <span className="setting-desc">Fall back to the crisp still image in Low Power Mode.</span>
            </div>
            <Toggle
              on={settings.power.pause_on_low_power_mode}
              label="Pause on Low Power Mode"
              onToggle={() =>
                patchPower("pause_on_low_power_mode", !settings.power.pause_on_low_power_mode)
              }
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Pause on Battery</span>
              <span className="setting-desc">Only animate video wallpapers when plugged in.</span>
            </div>
            <Toggle
              on={settings.power.pause_on_battery}
              label="Pause on battery"
              onToggle={() => patchPower("pause_on_battery", !settings.power.pause_on_battery)}
            />
          </div>

          <div className="setting-row">
            <div className="setting-text">
              <span className="setting-title">Place Behind Desktop Widgets</span>
              <span className="setting-desc">
                Uses raw desktop plane instead of directly behind icons.
              </span>
            </div>
            <Toggle
              on={settings.display.behind_widgets}
              label="Behind desktop widgets"
              onToggle={() =>
                onUpdateSettings({
                  ...settings,
                  display: { behind_widgets: !settings.display.behind_widgets },
                })
              }
            />
          </div>
        </div>
      </div>
    </div>
  );
};
