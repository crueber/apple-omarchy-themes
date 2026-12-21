import React, { useEffect, useState } from "react";
import {
  ApplyResult,
  CatalogTheme,
  DownloadProgress,
  ThemeDetailResponse,
  WALLPAPER_MODES,
  formatBytes,
} from "../types";

interface ThemeDetailDrawerProps {
  theme: CatalogTheme;
  detail: ThemeDetailResponse | null;
  loading: boolean;
  defaultWallpaperMode: string;
  applying: boolean;
  downloadingAll: boolean;
  progress: DownloadProgress | null;
  lastResults: ApplyResult[] | null;
  onClose: () => void;
  onApply: (sceneStem: string, mode: string) => void;
  onDownloadAll: () => void;
  onOpenRepo: (url: string) => void;
  onCopy: (text: string, label: string) => void;
}

const PALETTE_FIELDS: [string, string][] = [
  ["accent", "Accent"],
  ["background", "Background"],
  ["dark_background", "Dark BG"],
  ["darker_background", "Darker BG"],
  ["lighter_background", "Lighter BG"],
  ["selection", "Selection"],
  ["muted", "Muted"],
  ["foreground", "Foreground"],
  ["dark_foreground", "Dark FG"],
  ["light_foreground", "Light FG"],
  ["bright_foreground", "Bright FG"],
  ["red", "Red"],
  ["orange", "Orange"],
  ["yellow", "Yellow"],
  ["green", "Green"],
  ["cyan", "Cyan"],
  ["blue", "Blue"],
  ["magenta", "Magenta"],
  ["brown", "Brown"],
  ["bright_red", "Bright Red"],
  ["bright_yellow", "Bright Yellow"],
  ["bright_green", "Bright Green"],
  ["bright_cyan", "Bright Cyan"],
  ["bright_blue", "Bright Blue"],
  ["bright_magenta", "Bright Magenta"],
];

export const ThemeDetailDrawer: React.FC<ThemeDetailDrawerProps> = ({
  theme,
  detail,
  loading,
  defaultWallpaperMode,
  applying,
  downloadingAll,
  progress,
  lastResults,
  onClose,
  onApply,
  onDownloadAll,
  onOpenRepo,
  onCopy,
}) => {
  const scenes = detail?.scenes ?? [];
  const [selectedStem, setSelectedStem] = useState("");
  const [selectedMode, setSelectedMode] = useState(defaultWallpaperMode || "auto");
  const [previewVideo, setPreviewVideo] = useState<"none" | "intro" | "loop">("none");

  useEffect(() => {
    if (scenes.length > 0 && !scenes.some((s) => s.stem === selectedStem)) {
      setSelectedStem(scenes[0].stem);
      setPreviewVideo("none");
    }
  }, [scenes, selectedStem]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  const activeScene = scenes.find((s) => s.stem === selectedStem) ?? scenes[0];
  const pct =
    progress && progress.slug === theme.slug && progress.bytes_total > 0
      ? Math.min(100, Math.round((progress.bytes_done / progress.bytes_total) * 100))
      : 0;

  const warnings = (lastResults ?? []).filter((r) => r.warning);

  const heroSrc =
    previewVideo === "intro" && activeScene?.intro_url
      ? activeScene.intro_url
      : previewVideo === "loop" && activeScene?.loop_url
      ? activeScene.loop_url
      : activeScene?.still_url || theme.preview?.src || theme.preview?.thumb;

  return (
    <div className="drawer-backdrop" onClick={onClose}>
      <div className="drawer-panel" onClick={(e) => e.stopPropagation()}>
        <div className="drawer-header">
          <div>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <h2 style={{ margin: 0, fontSize: 16, fontWeight: 700 }}>{theme.name}</h2>
              <span className="badge badge-soft">{theme.mode}</span>
              {detail?.mac_accent_name && (
                <span className="badge badge-soft">Mac Accent: {detail.mac_accent_name}</span>
              )}
            </div>
            <div style={{ fontSize: 11.5, color: "var(--text-muted)", marginTop: 2 }}>
              by @{theme.author?.login || "community"} · ★ {theme.stars ?? 0}
              {theme.license ? ` · ${theme.license}` : ""}
              {theme.backgrounds?.total_bytes
                ? ` · ${formatBytes(theme.backgrounds.total_bytes)}`
                : ""}
            </div>
          </div>
          <div style={{ display: "flex", gap: 6 }}>
            {theme.repo && (
              <button className="btn btn-sm" onClick={() => onOpenRepo(theme.repo)}>
                GitHub ↗
              </button>
            )}
            <button className="btn btn-sm" onClick={onClose}>
              Close
            </button>
          </div>
        </div>

        <div className="drawer-scroll">
          <div className="drawer-hero">
            {previewVideo !== "none" &&
            ((previewVideo === "intro" && activeScene?.intro_url) ||
              (previewVideo === "loop" && activeScene?.loop_url)) ? (
              <video
                key={heroSrc}
                src={heroSrc}
                autoPlay
                muted
                loop={previewVideo === "loop"}
                playsInline
                controls
              />
            ) : (
              <img src={heroSrc} alt={theme.name} />
            )}

            {(activeScene?.intro_url || activeScene?.loop_url) && (
              <div className="hero-toggle">
                <button
                  className={`btn btn-sm ${previewVideo === "none" ? "btn-primary" : ""}`}
                  onClick={() => setPreviewVideo("none")}
                >
                  Still
                </button>
                {activeScene?.intro_url && (
                  <button
                    className={`btn btn-sm ${previewVideo === "intro" ? "btn-primary" : ""}`}
                    onClick={() => setPreviewVideo("intro")}
                  >
                    Play Intro
                  </button>
                )}
                {activeScene?.loop_url && (
                  <button
                    className={`btn btn-sm ${previewVideo === "loop" ? "btn-primary" : ""}`}
                    onClick={() => setPreviewVideo("loop")}
                  >
                    Play Loop
                  </button>
                )}
              </div>
            )}
          </div>

          {theme.description && (
            <p style={{ margin: 0, color: "var(--text-muted)", fontSize: 12.5 }}>
              {theme.description}
            </p>
          )}

          {loading ? (
            <div style={{ color: "var(--text-muted)", fontSize: 12 }}>Resolving theme details…</div>
          ) : (
            <>
              <div>
                <h3 className="section-label">Scenes ({scenes.length})</h3>
                {scenes.length === 0 ? (
                  <div className="hint-note">This theme has no background files listed.</div>
                ) : (
                  <div className="scene-list">
                    {scenes.map((sc) => {
                      const isSel = sc.stem === activeScene?.stem;
                      const cached = sc.still_downloaded || sc.intro_downloaded || sc.loop_downloaded;
                      return (
                        <button
                          key={sc.stem}
                          className={`scene-item ${isSel ? "selected" : ""}`}
                          onClick={() => {
                            setSelectedStem(sc.stem);
                            setPreviewVideo("none");
                          }}
                        >
                          <div className="scene-title">{sc.display_name || sc.stem}</div>
                          <div className="scene-badges">
                            {sc.has_still && <span className="badge badge-soft">Still</span>}
                            {sc.has_intro && <span className="badge badge-intro">Intro</span>}
                            {sc.has_loop && !sc.has_direct_video && (
                              <span className="badge badge-loop">Loop</span>
                            )}
                            {sc.has_direct_video && (
                              <span className="badge badge-video">Video</span>
                            )}
                            {cached && <span className="badge badge-ok">Cached</span>}
                          </div>
                        </button>
                      );
                    })}
                  </div>
                )}
              </div>

              <div>
                <h3 className="section-label">Playback Mode</h3>
                <div className="pill-group" style={{ flexWrap: "wrap", width: "fit-content" }}>
                  {WALLPAPER_MODES.map((m) => (
                    <button
                      key={m.value}
                      className={`pill ${selectedMode === m.value ? "active" : ""}`}
                      title={m.desc}
                      onClick={() => setSelectedMode(m.value)}
                    >
                      {m.label}
                    </button>
                  ))}
                </div>
                <div className="hint-note" style={{ marginTop: 6 }}>
                  {WALLPAPER_MODES.find((m) => m.value === selectedMode)?.desc}
                </div>
              </div>

              {detail?.palette && (
                <div>
                  <h3 className="section-label">Palette (click swatch to copy)</h3>
                  <div className="palette-grid">
                    {PALETTE_FIELDS.map(([key, label]) => {
                      const hex = (detail.palette as unknown as Record<string, string>)[key];
                      if (!hex) return null;
                      return (
                        <button
                          key={key}
                          className="swatch-chip"
                          onClick={() => onCopy(hex, `${label} (${hex})`)}
                          title={`Copy ${hex}`}
                        >
                          <span className="swatch-box" style={{ backgroundColor: hex }} />
                          <span className="swatch-info">
                            <span className="swatch-name">{label}</span>
                            <span className="swatch-hex">{hex}</span>
                          </span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {warnings.length > 0 && (
                <div className="banner banner-ok" style={{ flexDirection: "column", alignItems: "flex-start" }}>
                  <strong>Theme applied with notes:</strong>
                  <ul style={{ margin: "4px 0 0", paddingLeft: 18 }}>
                    {warnings.map((w) => (
                      <li key={w.id}>
                        <b>{w.id}</b>: {w.warning}
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
        </div>

        <div className="drawer-footer">
          {(applying || downloadingAll) && progress && progress.slug === theme.slug && (
            <div className="progress-box">
              <div className="progress-label">
                <span>
                  Downloading {progress.file.split("/").pop()} ({progress.file_idx}/
                  {progress.file_count})
                </span>
                <span>
                  {progress.bytes_total > 0
                    ? `${pct}% · ${formatBytes(progress.bytes_done)} / ${formatBytes(
                        progress.bytes_total
                      )}`
                    : formatBytes(progress.bytes_done)}
                </span>
              </div>
              <div className="progress-track">
                <div className="progress-fill" style={{ width: `${pct || 12}%` }} />
              </div>
            </div>
          )}

          <div className="drawer-actions">
            <button
              className="btn btn-primary"
              style={{ flex: 1 }}
              disabled={applying || downloadingAll}
              onClick={() => onApply(activeScene?.stem || "", selectedMode)}
            >
              {applying
                ? "Applying Theme…"
                : activeScene
                ? `Apply "${activeScene.display_name || theme.name}"`
                : `Apply ${theme.name}`}
            </button>
            {scenes.length > 1 && (
              <button
                className="btn"
                disabled={applying || downloadingAll}
                onClick={onDownloadAll}
              >
                {downloadingAll ? "Downloading…" : "Cache All Scenes"}
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
};
