import { el, setChildren } from "../dom.js";
import { PALETTE_FIELDS, WALLPAPER_MODES, formatBytes } from "../constants.js";

export function createDrawerView({ onClose, onApply, onDownloadAll, onOpenRepo, onCopy }) {
  let state = {
    theme: null,
    detail: null,
    loading: false,
    defaultWallpaperMode: "auto",
    applying: false,
    downloadingAll: false,
    progress: null,
    lastResults: null,
  };

  let lastThemeSlug = "";
  let selectedStem = "";
  let selectedMode = "auto";
  let previewVideo = "none"; // "none" | "intro" | "loop"
  let currentHeroKey = "";

  const headerNode = el("div", { className: "drawer-header" });
  const heroMediaSlot = el("div", { style: { width: "100%", height: "100%" } });
  const heroToggleSlot = el("div", { className: "hero-toggle" });
  const heroNode = el("div", { className: "drawer-hero" }, heroMediaSlot, heroToggleSlot);
  const bodySlot = el("div", { style: { display: "flex", flexDirection: "column", gap: "18px" } });
  const scrollNode = el("div", { className: "drawer-scroll" }, heroNode, bodySlot);
  const progressSlot = el("div");
  const actionsSlot = el("div", { className: "drawer-actions" });
  const footerNode = el("div", { className: "drawer-footer" }, progressSlot, actionsSlot);

  const panel = el(
    "div",
    {
      className: "drawer-panel",
      onClick: (e) => e.stopPropagation(),
    },
    headerNode,
    scrollNode,
    footerNode
  );

  const root = el(
    "div",
    {
      className: "drawer-backdrop",
      onClick: () => onClose(),
    },
    panel
  );

  const onKeyDown = (e) => {
    if (e.key === "Escape" && state.theme) {
      onClose();
    }
  };
  window.addEventListener("keydown", onKeyDown);

  function getActiveScene() {
    const scenes = state.detail?.scenes ?? [];
    return scenes.find((s) => s.stem === selectedStem) || scenes[0] || null;
  }

  function renderHeader() {
    const t = state.theme;
    if (!t) return;
    const metaParts = [`by @${t.author?.login || "community"}`, `★ ${t.stars ?? 0}`];
    if (t.license) metaParts.push(t.license);
    if (t.backgrounds?.total_bytes) metaParts.push(formatBytes(t.backgrounds.total_bytes));

    setChildren(
      headerNode,
      el(
        "div",
        null,
        el(
          "div",
          { style: { display: "flex", alignItems: "center", gap: "8px", flexWrap: "wrap" } },
          el("h2", { style: { margin: 0, fontSize: "19px" } }, t.name),
          el("span", { className: "badge badge-soft" }, t.mode),
          state.detail?.mac_accent_name &&
            el("span", { className: "badge badge-soft" }, `Mac Accent: ${state.detail.mac_accent_name}`)
        ),
        el(
          "div",
          { className: "hint-note", style: { marginTop: "4px" } },
          metaParts.join(" · ")
        )
      ),
      el(
        "div",
        { style: { display: "flex", gap: "8px" } },
        t.repo &&
          el(
            "button",
            {
              type: "button",
              className: "btn btn-sm",
              onClick: () => onOpenRepo(`https://github.com/${t.repo}`),
            },
            "GitHub ↗"
          ),
        el(
          "button",
          {
            type: "button",
            className: "btn btn-sm",
            onClick: () => onClose(),
          },
          "Close"
        )
      )
    );
  }

  function renderHero() {
    const t = state.theme;
    if (!t) return;
    const activeScene = getActiveScene();
    const stillUrl = activeScene?.still_url || t.preview?.src || t.preview?.thumb || "";
    const introUrl = activeScene?.intro_url || "";
    const loopUrl = activeScene?.loop_url || "";

    const activeVideoUrl =
      previewVideo === "intro" ? introUrl : previewVideo === "loop" ? loopUrl : "";
    const heroKey = activeVideoUrl
      ? `video:${previewVideo}:${activeVideoUrl}`
      : `img:${stillUrl}`;

    if (heroKey !== currentHeroKey) {
      currentHeroKey = heroKey;
      if (activeVideoUrl) {
        setChildren(
          heroMediaSlot,
          el("video", {
            src: activeVideoUrl,
            autoplay: true,
            muted: true,
            loop: previewVideo === "loop",
            playsInline: true,
            controls: true,
          })
        );
      } else {
        setChildren(
          heroMediaSlot,
          stillUrl ? el("img", { src: stillUrl, alt: t.name }) : null
        );
      }
    }

    if (introUrl || loopUrl) {
      heroToggleSlot.style.display = "flex";
      setChildren(
        heroToggleSlot,
        el(
          "button",
          {
            type: "button",
            className: `btn btn-sm ${previewVideo === "none" ? "btn-primary" : ""}`,
            onClick: () => {
              previewVideo = "none";
              renderHero();
            },
          },
          "Still"
        ),
        introUrl &&
          el(
            "button",
            {
              type: "button",
              className: `btn btn-sm ${previewVideo === "intro" ? "btn-primary" : ""}`,
              onClick: () => {
                previewVideo = "intro";
                renderHero();
              },
            },
            "Play Intro"
          ),
        loopUrl &&
          el(
            "button",
            {
              type: "button",
              className: `btn btn-sm ${previewVideo === "loop" ? "btn-primary" : ""}`,
              onClick: () => {
                previewVideo = "loop";
                renderHero();
              },
            },
            "Play Loop"
          )
      );
    } else {
      heroToggleSlot.style.display = "none";
      setChildren(heroToggleSlot);
    }
  }

  function renderBody() {
    const t = state.theme;
    if (!t) return;
    const scenes = state.detail?.scenes ?? [];
    const paletteObj = state.detail?.palette ?? null;
    const warnings = (state.lastResults ?? []).filter((r) => r.warning);
    const activeModeObj = WALLPAPER_MODES.find((m) => m.value === selectedMode);

    const children = [];

    if (t.description) {
      children.push(
        el(
          "p",
          {
            style: {
              margin: 0,
              fontSize: "13px",
              color: "var(--text-muted)",
              lineHeight: "1.5",
            },
          },
          t.description
        )
      );
    }

    if (state.loading) {
      children.push(el("div", { className: "hint-note" }, "Resolving theme details…"));
    }

    if (scenes.length > 0) {
      children.push(
        el(
          "div",
          null,
          el("div", { className: "section-label" }, `Background Scenes (${scenes.length})`),
          el(
            "div",
            { className: "scene-list" },
            ...scenes.map((sc) =>
              el(
                "button",
                {
                  type: "button",
                  className: `scene-item ${sc.stem === selectedStem ? "selected" : ""}`,
                  onClick: () => {
                    selectedStem = sc.stem;
                    previewVideo = "none";
                    renderHero();
                    renderBody();
                    renderFooterActions();
                  },
                },
                el("div", { className: "scene-title" }, sc.display_name || sc.stem),
                el(
                  "div",
                  { className: "scene-badges" },
                  sc.has_still && el("span", { className: "badge badge-soft" }, "Still"),
                  sc.has_intro && el("span", { className: "badge badge-intro" }, "Intro"),
                  sc.has_loop &&
                    !sc.has_direct_video &&
                    el("span", { className: "badge badge-loop" }, "Loop"),
                  sc.has_direct_video && el("span", { className: "badge badge-video" }, "Video"),
                  (sc.still_downloaded || sc.intro_downloaded || sc.loop_downloaded) &&
                    el("span", { className: "badge badge-ok" }, "Cached")
                )
              )
            )
          )
        )
      );
    }

    children.push(
      el(
        "div",
        null,
        el("div", { className: "section-label" }, "Playback Mode"),
        el(
          "div",
          { className: "pill-group" },
          ...WALLPAPER_MODES.map((m) =>
            el(
              "button",
              {
                type: "button",
                className: `pill ${selectedMode === m.value ? "active" : ""}`,
                onClick: () => {
                  selectedMode = m.value;
                  renderBody();
                },
              },
              m.label
            )
          )
        ),
        activeModeObj &&
          el("div", { className: "hint-note", style: { marginTop: "6px" } }, activeModeObj.desc)
      )
    );

    if (paletteObj) {
      const chips = PALETTE_FIELDS.filter(([key]) => Boolean(paletteObj[key])).map(
        ([key, label]) => {
          const hex = paletteObj[key];
          return el(
            "button",
            {
              type: "button",
              className: "swatch-chip",
              title: `Click to copy ${hex}`,
              onClick: () => onCopy(hex, `${label} (${hex})`),
            },
            el("span", { className: "swatch-box", style: { backgroundColor: hex } }),
            el(
              "span",
              { className: "swatch-info" },
              el("span", { className: "swatch-name" }, label),
              el("span", { className: "swatch-hex" }, hex)
            )
          );
        }
      );
      children.push(
        el(
          "div",
          null,
          el("div", { className: "section-label" }, "Resolved Palette (click swatch to copy)"),
          el("div", { className: "palette-grid" }, ...chips)
        )
      );
    }

    if (warnings.length > 0) {
      children.push(
        el(
          "div",
          { className: "banner banner-ok" },
          el(
            "div",
            null,
            el("strong", null, "Theme applied with adapter notes:"),
            ...warnings.map((r) =>
              el("div", { style: { marginTop: "3px" } }, `${r.id}: ${r.warning}`)
            )
          )
        )
      );
    }

    setChildren(bodySlot, ...children);
  }

  function renderProgress() {
    const t = state.theme;
    const p = state.progress;
    const show = (state.applying || state.downloadingAll) && p && t && p.slug === t.slug;
    if (!show) {
      setChildren(progressSlot);
      return;
    }
    const pct =
      p.bytes_total > 0 ? Math.min(100, Math.round((p.bytes_done / p.bytes_total) * 100)) : 0;
    const basename = p.file ? p.file.split("/").pop() : "";
    setChildren(
      progressSlot,
      el(
        "div",
        { className: "progress-box" },
        el(
          "div",
          { className: "progress-label" },
          el("span", null, `${basename} (${p.file_idx}/${p.file_count})`),
          el("span", null, `${pct}% · ${formatBytes(p.bytes_done)} / ${formatBytes(p.bytes_total)}`)
        ),
        el(
          "div",
          { className: "progress-track" },
          el("div", { className: "progress-fill", style: { width: `${pct || 12}%` } })
        )
      )
    );
  }

  function renderFooterActions() {
    const t = state.theme;
    if (!t) return;
    const scenes = state.detail?.scenes ?? [];
    const activeScene = getActiveScene();
    const busy = state.applying || state.downloadingAll;

    setChildren(
      actionsSlot,
      el(
        "button",
        {
          type: "button",
          className: "btn btn-primary",
          disabled: busy,
          onClick: () => onApply(selectedStem, selectedMode),
        },
        state.applying
          ? "Applying…"
          : activeScene
            ? `Apply "${activeScene.display_name || t.name}"`
            : `Apply ${t.name}`
      ),
      scenes.length > 1 &&
        el(
          "button",
          {
            type: "button",
            className: "btn",
            disabled: busy,
            onClick: () => onDownloadAll(),
          },
          state.downloadingAll ? "Downloading…" : "Cache All Scenes"
        )
    );
  }

  return {
    root,
    update(next) {
      const prevSlug = lastThemeSlug;
      state = { ...state, ...next };
      if (!state.theme) {
        lastThemeSlug = "";
        currentHeroKey = "";
        setChildren(heroMediaSlot);
        return;
      }
      if (state.theme.slug !== prevSlug) {
        lastThemeSlug = state.theme.slug;
        selectedMode = state.defaultWallpaperMode || "auto";
        selectedStem = "";
        previewVideo = "none";
        currentHeroKey = "";
      }
      const scenes = state.detail?.scenes ?? [];
      if (scenes.length > 0 && !scenes.some((s) => s.stem === selectedStem)) {
        selectedStem = scenes[0].stem;
        previewVideo = "none";
      }
      renderHeader();
      renderHero();
      renderBody();
      renderProgress();
      renderFooterActions();
    },
    updateProgress(progress) {
      state.progress = progress;
      renderProgress();
    },
    destroy() {
      window.removeEventListener("keydown", onKeyDown);
    },
  };
}
