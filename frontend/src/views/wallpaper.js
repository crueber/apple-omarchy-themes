import { createToggle, el, setChildren } from "../dom.js";
import { WALLPAPER_MODES } from "../constants.js";

export function createWallpaperView({
  onUpdateSettings,
  onSwitchScene,
  onNextScene,
  onReplayIntro,
  onTogglePause,
}) {
  let state = {
    active: null,
    activeScenes: [],
    settings: null,
    live: null,
  };

  // Persistent coverage meter nodes so live ticks never disturb sliders/focus
  const uncoveredLabel = el("span");
  const phaseBadge = el("span", { className: "badge badge-soft" });
  const occludedBadge = el("span", { className: "badge badge-soft", style: { display: "none" } }, "Occluded (paused)");
  const lastTriggerNote = el("span", { className: "hint-note", style: { display: "none" } });
  const coverageFill = el("div", { className: "coverage-fill" });
  const coverageThreshold = el("div", { className: "coverage-threshold" });

  const coverageMeter = el(
    "div",
    { className: "coverage-meter" },
    el(
      "div",
      { className: "coverage-stats" },
      uncoveredLabel,
      phaseBadge,
      occludedBadge,
      lastTriggerNote
    ),
    el("div", { className: "coverage-bar" }, coverageFill, coverageThreshold)
  );

  // Persistent range sliders so dragging is never interrupted by live updates
  const thresholdValue = el("span");
  const thresholdInput = el("input", {
    type: "range",
    min: "40",
    max: "90",
    step: "5",
    onInput: (e) => {
      const val = Number(e.target.value);
      thresholdValue.textContent = `${val}%`;
      coverageThreshold.style.left = `${val}%`;
    },
    onChange: (e) => {
      const val = Number(e.target.value);
      onUpdateSettings({
        ...state.settings,
        triggers: { ...state.settings.triggers, reveal_threshold_pct: val },
      });
    },
  });

  const cooldownValue = el("span");
  const cooldownInput = el("input", {
    type: "range",
    min: "1",
    max: "60",
    step: "1",
    onInput: (e) => {
      cooldownValue.textContent = `${Number(e.target.value)}s`;
    },
    onChange: (e) => {
      const val = Number(e.target.value);
      onUpdateSettings({
        ...state.settings,
        triggers: { ...state.settings.triggers, cooldown_seconds: val },
      });
    },
  });

  const sliderGrid = el(
    "div",
    { className: "control-grid" },
    el(
      "div",
      { className: "slider-row" },
      el("div", { className: "slider-head" }, el("span", null, "Desktop Reveal Threshold"), thresholdValue),
      thresholdInput
    ),
    el(
      "div",
      { className: "slider-row" },
      el("div", { className: "slider-head" }, el("span", null, "Trigger Cooldown"), cooldownValue),
      cooldownInput
    )
  );

  const engineHeadSlot = el("div", { className: "card-heading" });
  const scenesSlot = el("div");
  const modeSlot = el("div");
  const engineCard = el("div", { className: "card" }, engineHeadSlot, scenesSlot, modeSlot, coverageMeter);

  const triggerGridSlot = el("div", { className: "control-grid" });
  const triggersCard = el(
    "div",
    { className: "card" },
    el(
      "div",
      { className: "card-heading" },
      el(
        "div",
        null,
        el("h2", null, "Intro Video Triggers"),
        el(
          "p",
          { className: "card-subtitle" },
          "Choose when intro animations replay. Desktop reveal uses bounds-only window geometry (zero Screen Recording permissions)."
        )
      )
    ),
    triggerGridSlot,
    sliderGrid
  );

  const powerGridSlot = el("div", { className: "control-grid" });
  const powerCard = el(
    "div",
    { className: "card" },
    el(
      "div",
      { className: "card-heading" },
      el(
        "div",
        null,
        el("h2", null, "Power & Display Layer"),
        el(
          "p",
          { className: "card-subtitle" },
          "Balance battery life and control where the wallpaper sits relative to desktop widgets."
        )
      )
    ),
    powerGridSlot
  );

  const root = el("div", { className: "panel-stack" }, engineCard, triggersCard, powerCard);

  function renderLive() {
    const live = state.live || {};
    const pct = Math.min(100, Math.max(0, live.uncovered_pct ?? 0));
    uncoveredLabel.textContent = `Desktop Uncovered: ${live.uncovered_pct ?? 0}%`;
    phaseBadge.textContent = `Phase: ${live.phase || "idle"}`;
    occludedBadge.style.display = live.occluded ? "" : "none";
    if (live.last_trigger) {
      lastTriggerNote.style.display = "";
      lastTriggerNote.textContent = `Last trigger: ${live.last_trigger}`;
    } else {
      lastTriggerNote.style.display = "none";
    }
    coverageFill.style.width = `${pct}%`;
    const threshold = state.settings?.triggers?.reveal_threshold_pct ?? 65;
    coverageThreshold.style.left = `${threshold}%`;
  }

  function settingToggleRow(title, desc, on, onToggle) {
    return el(
      "div",
      { className: "setting-row" },
      el(
        "div",
        { className: "setting-text" },
        el("span", { className: "setting-title" }, title),
        el("span", { className: "setting-desc" }, desc)
      ),
      createToggle({ on, label: title, onToggle })
    );
  }

  function render() {
    const active = state.active || {};
    const settings = state.settings;
    if (!settings) return;

    const hasActive = Boolean(active.theme_slug);
    const canReplay =
      hasActive && (active.resolved_mode === "intro" || active.resolved_mode === "intro+loop");
    const hasVideo = hasActive && active.resolved_mode !== "static" && active.resolved_mode !== "";

    setChildren(
      engineHeadSlot,
      el(
        "div",
        null,
        el("h2", null, "Active Wallpaper Engine"),
        el(
          "p",
          { className: "card-subtitle" },
          hasActive
            ? `${active.theme_name} · mode: ${active.resolved_mode || "static"}`
            : "No theme applied yet — pick one in Explore."
        )
      ),
      el(
        "div",
        { style: { display: "flex", gap: "8px", flexWrap: "wrap" } },
        el(
          "button",
          {
            type: "button",
            className: "btn btn-sm",
            disabled: !hasActive,
            onClick: () => onNextScene(),
          },
          "Next Background"
        ),
        el(
          "button",
          {
            type: "button",
            className: "btn btn-sm",
            disabled: !canReplay,
            onClick: () => onReplayIntro(),
          },
          "Replay Intro"
        ),
        el(
          "button",
          {
            type: "button",
            className: "btn btn-sm btn-primary",
            disabled: !hasVideo,
            onClick: () => onTogglePause(),
          },
          active.paused ? "Resume Video" : "Pause Video"
        )
      )
    );

    if (state.activeScenes.length > 0) {
      setChildren(
        scenesSlot,
        el(
          "div",
          null,
          el("div", { className: "section-label" }, "Active Theme Scenes"),
          el(
            "div",
            { className: "pill-group" },
            ...state.activeScenes.map((sc) =>
              el(
                "button",
                {
                  type: "button",
                  className: `pill ${sc.stem === active.scene_stem ? "active" : ""}`,
                  onClick: () => onSwitchScene(sc.stem),
                },
                sc.display_name || sc.stem
              )
            )
          )
        )
      );
    } else {
      setChildren(scenesSlot);
    }

    setChildren(
      modeSlot,
      el(
        "div",
        null,
        el("div", { className: "section-label" }, "Default Playback Mode"),
        el(
          "div",
          { className: "pill-group" },
          ...WALLPAPER_MODES.map((m) =>
            el(
              "button",
              {
                type: "button",
                className: `pill ${settings.wallpaper_mode === m.value ? "active" : ""}`,
                onClick: () => onUpdateSettings({ ...settings, wallpaper_mode: m.value }),
              },
              m.label
            )
          )
        )
      )
    );

    const setTrigger = (key, val) =>
      onUpdateSettings({
        ...settings,
        triggers: { ...settings.triggers, [key]: val },
      });

    setChildren(
      triggerGridSlot,
      settingToggleRow(
        "When Desktop Comes Into View",
        "Replay intro when uncovered desktop area crosses the threshold.",
        Boolean(settings.triggers.on_desktop_reveal),
        () => setTrigger("on_desktop_reveal", !settings.triggers.on_desktop_reveal)
      ),
      settingToggleRow(
        "On Theme or Scene Switch",
        "Play intro immediately after applying a new theme or background.",
        Boolean(settings.triggers.on_theme_switch),
        () => setTrigger("on_theme_switch", !settings.triggers.on_theme_switch)
      ),
      settingToggleRow(
        "On Screen Unlock",
        "Replay intro when unlocking macOS from lock screen or screensaver.",
        Boolean(settings.triggers.on_unlock),
        () => setTrigger("on_unlock", !settings.triggers.on_unlock)
      ),
      settingToggleRow(
        "On Wake from Sleep",
        "Replay intro after opening the lid or waking displays.",
        Boolean(settings.triggers.on_wake),
        () => setTrigger("on_wake", !settings.triggers.on_wake)
      ),
      settingToggleRow(
        "On Session Become Active",
        "Replay intro when switching back to your macOS user session.",
        Boolean(settings.triggers.on_session_active),
        () => setTrigger("on_session_active", !settings.triggers.on_session_active)
      ),
      settingToggleRow(
        "On Space Switch",
        "Replay intro whenever you switch desktops / Spaces (off by default).",
        Boolean(settings.triggers.on_space_switch),
        () => setTrigger("on_space_switch", !settings.triggers.on_space_switch)
      )
    );

    const tVal = settings.triggers.reveal_threshold_pct ?? 65;
    thresholdValue.textContent = `${tVal}%`;
    if (document.activeElement !== thresholdInput) {
      thresholdInput.value = String(tVal);
    }

    const cVal = settings.triggers.cooldown_seconds ?? 6;
    cooldownValue.textContent = `${cVal}s`;
    if (document.activeElement !== cooldownInput) {
      cooldownInput.value = String(cVal);
    }

    const setPower = (key, val) =>
      onUpdateSettings({
        ...settings,
        power: { ...settings.power, [key]: val },
      });

    setChildren(
      powerGridSlot,
      settingToggleRow(
        "Pause When Covered / Fullscreen",
        "Suspends video decode when the desktop is fully hidden by windows.",
        Boolean(settings.power.pause_when_occluded),
        () => setPower("pause_when_occluded", !settings.power.pause_when_occluded)
      ),
      settingToggleRow(
        "Pause on Low Power Mode",
        "Stops video playback automatically while macOS Low Power Mode is active.",
        Boolean(settings.power.pause_on_low_power_mode),
        () => setPower("pause_on_low_power_mode", !settings.power.pause_on_low_power_mode)
      ),
      settingToggleRow(
        "Pause on Battery Power",
        "Show crisp static wallpaper whenever unplugged from AC power.",
        Boolean(settings.power.pause_on_battery),
        () => setPower("pause_on_battery", !settings.power.pause_on_battery)
      ),
      settingToggleRow(
        "Place Behind Desktop Widgets",
        "Sits behind Sonoma/Sequoia/Tahoe desktop widgets for maximum legibility.",
        Boolean(settings.display.behind_widgets),
        () =>
          onUpdateSettings({
            ...settings,
            display: { ...settings.display, behind_widgets: !settings.display.behind_widgets },
          })
      )
    );

    renderLive();
  }

  return {
    root,
    update(next) {
      state = { ...state, ...next };
      render();
    },
    updateLive(live) {
      state.live = live;
      renderLive();
    },
    destroy() {},
  };
}
