import { useCallback, useEffect, useMemo, useState } from "react";
import { Events } from "@wailsio/runtime";
import {
  ApplyTheme,
  CheckForUpdates,
  ClearCache,
  ClearSkippedUpdateVersion,
  DownloadAllScenes,
  GetActiveState,
  GetAdapters,
  GetCacheInfo,
  GetCatalog,
  GetLiveStatus,
  GetSettings,
  GetThemeDetail,
  GetUpdateStatus,
  InstallUpdate,
  NextScene,
  OpenExternalURL,
  PickHookScript,
  PickObsidianVault,
  ReplayIntro,
  RevertToOriginal,
  SkipUpdateVersion,
  SwitchScene,
  TogglePause,
  UpdateSettings,
} from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/service/omarchyservice";
import { ThemeGrid } from "./components/ThemeGrid";
import { ThemeDetailDrawer } from "./components/ThemeDetailDrawer";
import { WallpaperControlPanel } from "./components/WallpaperControlPanel";
import { AdaptersPanel } from "./components/AdaptersPanel";
import {
  ActiveState,
  AdapterInfo,
  ApplyResult,
  CacheInfo,
  CatalogTheme,
  Collection,
  DownloadProgress,
  LiveStatus,
  SceneStatus,
  Settings,
  SortMode,
  TabID,
  ThemeDetailResponse,
  UpdateProgress,
  UpdateStatus,
} from "./types";

const SORT_STORAGE_KEY = "omarchy_themes_for_mac_sort_mode";
const VALID_SORT_MODES: SortMode[] = ["recent", "stars", "name", "installed"];

function parseSortMode(raw: string | null | undefined): SortMode {
  if (raw && VALID_SORT_MODES.includes(raw as SortMode)) {
    return raw as SortMode;
  }
  return "recent";
}

function readInitialSortMode(): SortMode {
  try {
    return parseSortMode(window.localStorage.getItem(SORT_STORAGE_KEY));
  } catch {
    return "recent";
  }
}

const DEFAULT_SETTINGS: Settings = {
  wallpaper_mode: "auto",
  sort_mode: "recent",
  triggers: {
    on_theme_switch: true,
    on_wake: true,
    on_unlock: true,
    on_session_active: true,
    on_space_switch: false,
    on_desktop_reveal: true,
    reveal_threshold_pct: 65,
    cooldown_seconds: 6,
  },
  power: {
    pause_when_occluded: true,
    pause_on_low_power_mode: true,
    pause_on_battery: false,
  },
  display: { behind_widgets: false },
  adapters: { "macos-appearance": true },
  adapter_options: {},
  launch_at_login: false,
  updates: {
    auto_check: true,
    last_checked_at: "",
    skipped_version: "",
  },
};

const EMPTY_ACTIVE: ActiveState = {
  theme_slug: "",
  theme_name: "",
  commit: "",
  scene_stem: "",
  resolved_mode: "",
  applied_at: "",
  paused: false,
  applied_adapters: [],
};

const EMPTY_LIVE: LiveStatus = {
  uncovered_pct: 0,
  occluded: false,
  playing: false,
  paused: false,
  phase: "idle",
  last_trigger: "",
  last_trigger_at: "",
  login_item_enabled: false,
  is_dark_mode: true,
  has_original_state: false,
};

const EMPTY_CACHE: CacheInfo = {
  bytes: 0,
  theme_count: 0,
  file_count: 0,
  themes_dir: "",
};

const EMPTY_UPDATE_STATUS: UpdateStatus = {
  state: "idle",
  current_version: "0.3.0",
  latest_version: "",
  release_name: "",
  release_notes: "",
  release_url: "",
  published_at: "",
  asset_name: "",
  asset_size: 0,
  last_checked_at: "",
  skipped_version: "",
  can_self_install: false,
  install_block_reason: "",
  download_written: 0,
  download_total: 0,
  download_percent: 0,
  error: "",
};

function App() {
  const [tab, setTab] = useState<TabID>("explore");
  const [themes, setThemes] = useState<CatalogTheme[]>([]);
  const [collections, setCollections] = useState<Collection[]>([]);
  const [installedSlugs, setInstalledSlugs] = useState<Set<string>>(new Set());
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [error, setError] = useState<string>("");
  const [toast, setToast] = useState<string>("");

  const [selectedTheme, setSelectedTheme] = useState<CatalogTheme | null>(null);
  const [themeDetail, setThemeDetail] = useState<ThemeDetailResponse | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [applying, setApplying] = useState(false);
  const [downloadingAll, setDownloadingAll] = useState(false);
  const [progress, setProgress] = useState<DownloadProgress | null>(null);
  const [lastResults, setLastResults] = useState<ApplyResult[] | null>(null);

  const [active, setActive] = useState<ActiveState>(EMPTY_ACTIVE);
  const [activeScenes, setActiveScenes] = useState<SceneStatus[]>([]);
  const [settings, setSettings] = useState<Settings>(DEFAULT_SETTINGS);
  const [sortMode, setSortMode] = useState<SortMode>(() => readInitialSortMode());
  const [adapters, setAdapters] = useState<AdapterInfo[]>([]);
  const [live, setLive] = useState<LiveStatus>(EMPTY_LIVE);
  const [cacheInfo, setCacheInfo] = useState<CacheInfo>(EMPTY_CACHE);
  const [updateStatus, setUpdateStatus] = useState<UpdateStatus>(EMPTY_UPDATE_STATUS);
  const [dismissedUpdateVersion, setDismissedUpdateVersion] = useState<string>("");

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => {
      setToast((curr) => (curr === msg ? "" : curr));
    }, 2400);
  }, []);

  const loadCatalog = useCallback(async (forceRefresh = false) => {
    setCatalogLoading(true);
    setError("");
    try {
      const resp = await GetCatalog(forceRefresh);
      if (resp) {
        setThemes(resp.themes ?? []);
        setCollections(resp.collections ?? []);
        setInstalledSlugs(new Set(resp.installed_slugs ?? []));
      }
      if (forceRefresh) showToast("Catalog refreshed");
    } catch (err) {
      setError(`Could not load catalog: ${String(err)}`);
    } finally {
      setCatalogLoading(false);
    }
  }, [showToast]);

  const refreshSideState = useCallback(async () => {
    try {
      const [act, set, adp, lv, ci, up] = await Promise.all([
        GetActiveState(),
        GetSettings(),
        GetAdapters(),
        GetLiveStatus(),
        GetCacheInfo(),
        GetUpdateStatus(),
      ]);
      if (act) setActive(act);
      if (set) {
        setSettings(set);
        const syncedSort = parseSortMode(set.sort_mode);
        setSortMode(syncedSort);
        try {
          window.localStorage.setItem(SORT_STORAGE_KEY, syncedSort);
        } catch {
          // Ignore storage failures.
        }
      }
      if (adp) setAdapters(adp);
      if (lv) setLive(lv);
      if (ci) setCacheInfo(ci);
      if (up) setUpdateStatus(up);
    } catch {
      // Ignore outside Wails runtime (e.g. standalone browser preview).
    }
  }, []);

  useEffect(() => {
    void loadCatalog(false);
    void refreshSideState();

    const offs: (() => void)[] = [];
    try {
      offs.push(
        Events.On("download:progress", (ev: { data: DownloadProgress }) => {
          setProgress(ev.data);
        })
      );
      offs.push(
        Events.On("state:changed", (ev: { data: ActiveState }) => {
          if (ev.data) setActive(ev.data);
          void GetCacheInfo().then((ci) => ci && setCacheInfo(ci)).catch(() => {});
        })
      );
      offs.push(
        Events.On("engine:status", (ev: { data: LiveStatus }) => {
          if (ev.data) setLive(ev.data);
        })
      );
      offs.push(
        Events.On("update:status", (ev: { data: UpdateStatus }) => {
          if (ev.data) setUpdateStatus(ev.data);
        })
      );
      offs.push(
        Events.On("update:progress", (ev: { data: UpdateProgress }) => {
          if (!ev.data) return;
          setUpdateStatus((prev) => ({
            ...prev,
            download_written: ev.data.written,
            download_total: ev.data.total,
            download_percent: ev.data.percent,
          }));
        })
      );
      offs.push(
        Events.On("ui:open-updates", () => {
          setTab("adapters");
        })
      );
    } catch {
      // Running outside Wails runtime.
    }

    return () => {
      for (const off of offs) off();
    };
  }, [loadCatalog, refreshSideState]);

  useEffect(() => {
    if (!active.theme_slug) {
      setActiveScenes([]);
      return;
    }
    void GetThemeDetail(active.theme_slug)
      .then((d) => {
        if (d) setActiveScenes(d.scenes ?? []);
      })
      .catch(() => {});
  }, [active.theme_slug]);

  const openTheme = async (theme: CatalogTheme) => {
    setSelectedTheme(theme);
    setThemeDetail(null);
    setLastResults(null);
    setDetailLoading(true);
    try {
      const detail = await GetThemeDetail(theme.slug);
      setThemeDetail(detail);
    } catch (err) {
      setError(`Could not load theme details: ${String(err)}`);
    } finally {
      setDetailLoading(false);
    }
  };

  const handleApply = async (sceneStem: string, mode: string) => {
    if (!selectedTheme) return;
    setApplying(true);
    setError("");
    setLastResults(null);
    setProgress(null);
    try {
      const res = await ApplyTheme({
        slug: selectedTheme.slug,
        scene_stem: sceneStem,
        wallpaper_mode: mode,
      });
      if (res) {
        setActive(res.active);
        setLastResults(res.adapter_results ?? null);
        setInstalledSlugs((prev) => new Set([...prev, selectedTheme.slug]));
        showToast(`Applied ${selectedTheme.name}`);
      }
      const [detail, ci, lv] = await Promise.all([
        GetThemeDetail(selectedTheme.slug),
        GetCacheInfo(),
        GetLiveStatus(),
      ]);
      if (detail) setThemeDetail(detail);
      if (ci) setCacheInfo(ci);
      if (lv) setLive(lv);
    } catch (err) {
      setError(`Apply failed: ${String(err)}`);
    } finally {
      setApplying(false);
      setProgress(null);
    }
  };

  const handleDownloadAll = async () => {
    if (!selectedTheme) return;
    setDownloadingAll(true);
    setError("");
    setProgress(null);
    try {
      await DownloadAllScenes(selectedTheme.slug);
      setInstalledSlugs((prev) => new Set([...prev, selectedTheme.slug]));
      const [detail, ci] = await Promise.all([
        GetThemeDetail(selectedTheme.slug),
        GetCacheInfo(),
      ]);
      if (detail) setThemeDetail(detail);
      if (ci) setCacheInfo(ci);
      showToast(`Cached all scenes for ${selectedTheme.name}`);
    } catch (err) {
      setError(`Download failed: ${String(err)}`);
    } finally {
      setDownloadingAll(false);
      setProgress(null);
    }
  };

  const handleUpdateSettings = async (next: Settings) => {
    setSettings(next);
    try {
      const saved = await UpdateSettings(next);
      if (saved) setSettings(saved);
    } catch (err) {
      setError(String(err));
    }
  };

  const handleChangeSortMode = (next: SortMode) => {
    setSortMode(next);
    try {
      window.localStorage.setItem(SORT_STORAGE_KEY, next);
    } catch {
      // Ignore storage failures.
    }
    void handleUpdateSettings({ ...settings, sort_mode: next });
  };

  const handlePickVault = async () => {
    try {
      const dir = await PickObsidianVault();
      if (!dir) return;
      await handleUpdateSettings({
        ...settings,
        adapter_options: {
          ...(settings.adapter_options ?? {}),
          obsidian: {
            ...(settings.adapter_options?.obsidian ?? {}),
            vaultPath: dir,
          },
        },
      });
      showToast("Obsidian vault selected");
    } catch (err) {
      setError(String(err));
    }
  };

  const handlePickHookScript = async () => {
    try {
      const file = await PickHookScript();
      if (!file) return;
      await handleUpdateSettings({
        ...settings,
        adapter_options: {
          ...(settings.adapter_options ?? {}),
          "custom-hook": {
            ...(settings.adapter_options?.["custom-hook"] ?? {}),
            scriptPath: file,
          },
        },
      });
      showToast("Hook script selected");
    } catch (err) {
      setError(String(err));
    }
  };

  const handleRevert = async () => {
    try {
      await RevertToOriginal();
      setActive(EMPTY_ACTIVE);
      setActiveScenes([]);
      const lv = await GetLiveStatus();
      if (lv) setLive(lv);
      showToast("Reverted to original Mac state");
    } catch (err) {
      setError(String(err));
    }
  };

  const handleClearCache = async () => {
    try {
      await ClearCache();
      const ci = await GetCacheInfo();
      if (ci) setCacheInfo(ci);
      await loadCatalog(false);
      showToast("Unused cache cleared");
    } catch (err) {
      setError(String(err));
    }
  };

  const handleCheckForUpdates = async () => {
    try {
      const st = await CheckForUpdates(true);
      if (st) {
        setUpdateStatus(st);
        if (st.state === "available" && st.latest_version) {
          setDismissedUpdateVersion("");
          showToast(`Update v${st.latest_version} available`);
        } else if (st.state === "up_to_date") {
          showToast("You are up to date");
        }
      }
    } catch (err) {
      setError(`Update check failed: ${String(err)}`);
    }
  };

  const handleInstallUpdate = async () => {
    try {
      await InstallUpdate();
    } catch (err) {
      setError(`Update install failed: ${String(err)}`);
    }
  };

  const handleSkipUpdate = async (ver: string) => {
    try {
      const st = await SkipUpdateVersion(ver);
      if (st) setUpdateStatus(st);
      setDismissedUpdateVersion(ver);
      const saved = await GetSettings();
      if (saved) setSettings(saved);
      showToast(`Skipped v${ver}`);
    } catch (err) {
      setError(String(err));
    }
  };

  const handleClearSkippedUpdate = async () => {
    try {
      const st = await ClearSkippedUpdateVersion();
      if (st) setUpdateStatus(st);
      setDismissedUpdateVersion("");
      const saved = await GetSettings();
      if (saved) setSettings(saved);
      showToast("Skipped version cleared");
    } catch (err) {
      setError(String(err));
    }
  };

  const handleCopy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      showToast(`Copied ${label}`);
    } catch {
      showToast(text);
    }
  };

  const activeAccent = useMemo(() => {
    const found = themes.find((t) => t.slug === active.theme_slug);
    return found?.colors?.accent || "#eab869";
  }, [themes, active.theme_slug]);

  const canReplayActive =
    active.resolved_mode === "intro" || active.resolved_mode === "intro+loop";

  return (
    <div
      className="app-shell"
      style={{ ["--accent" as string]: activeAccent }}
    >
      <header className="titlebar">
        <div className="titlebar-left">
          <div className="titlebar-brand">
            <span className="brand-mark">
              <span className="brand-mark-inner" />
            </span>
            <span>Omarchy Themes for Mac</span>
          </div>
        </div>

        <nav className="titlebar-center no-drag">
          <div className="seg-nav">
            <button
              className={`seg-btn ${tab === "explore" ? "active" : ""}`}
              onClick={() => setTab("explore")}
            >
              Explore
              {themes.length > 0 && <span className="seg-count">{themes.length}</span>}
            </button>
            <button
              className={`seg-btn ${tab === "wallpaper" ? "active" : ""}`}
              onClick={() => setTab("wallpaper")}
            >
              Wallpaper &amp; Triggers
            </button>
            <button
              className={`seg-btn ${tab === "adapters" ? "active" : ""}`}
              onClick={() => setTab("adapters")}
            >
              Mac Adapters
            </button>
          </div>
        </nav>

        <div className="titlebar-right no-drag">
          {active.theme_name && (
            <span className="active-pill" title={`${active.theme_name} (${active.resolved_mode})`}>
              <span className="active-dot" />
              <span>{active.theme_name}</span>
            </span>
          )}
          {canReplayActive && (
            <button className="btn btn-sm" onClick={() => void ReplayIntro()}>
              Replay Intro
            </button>
          )}
          <button
            className="btn btn-sm btn-icon"
            title="Refresh catalog"
            onClick={() => void loadCatalog(true)}
            disabled={catalogLoading}
          >
            ↻
          </button>
        </div>
      </header>

      <main className="main-body">
        {error && (
          <div className="banner banner-error" style={{ marginBottom: 14 }}>
            <span>{error}</span>
            <button className="btn btn-sm" onClick={() => setError("")}>
              Dismiss
            </button>
          </div>
        )}

        {dismissedUpdateVersion !== updateStatus.latest_version &&
          (updateStatus.state === "available" ||
            updateStatus.state === "downloading" ||
            updateStatus.state === "verifying" ||
            updateStatus.state === "installing" ||
            updateStatus.state === "restarting") && (
            <div className="banner banner-update" style={{ marginBottom: 14 }}>
              <div className="update-banner-body">
                <div className="update-banner-title">
                  {updateStatus.state === "available" &&
                    `Update v${updateStatus.latest_version} is available`}
                  {updateStatus.state === "downloading" &&
                    `Downloading v${updateStatus.latest_version} (${updateStatus.download_percent}%)…`}
                  {updateStatus.state === "verifying" &&
                    `Verifying SHA-256 checksum for v${updateStatus.latest_version}…`}
                  {updateStatus.state === "installing" &&
                    `Installing v${updateStatus.latest_version}…`}
                  {updateStatus.state === "restarting" &&
                    `Restarting into v${updateStatus.latest_version}…`}
                </div>
                {updateStatus.state === "available" && !updateStatus.can_self_install && updateStatus.install_block_reason && (
                  <div className="update-banner-sub">{updateStatus.install_block_reason}</div>
                )}
                {(updateStatus.state === "downloading" ||
                  updateStatus.state === "verifying" ||
                  updateStatus.state === "installing") && (
                  <div className="update-progress-track">
                    <div
                      className="update-progress-fill"
                      style={{
                        width: `${
                          updateStatus.state === "downloading"
                            ? Math.min(100, Math.max(0, updateStatus.download_percent))
                            : 100
                        }%`,
                      }}
                    />
                  </div>
                )}
              </div>
              {updateStatus.state === "available" && (
                <div className="update-banner-actions">
                  {updateStatus.can_self_install ? (
                    <button
                      className="btn btn-sm btn-primary"
                      onClick={() => void handleInstallUpdate()}
                    >
                      Install &amp; Restart
                    </button>
                  ) : (
                    updateStatus.release_url && (
                      <button
                        className="btn btn-sm btn-primary"
                        onClick={() => void OpenExternalURL(updateStatus.release_url)}
                      >
                        Download on GitHub
                      </button>
                    )
                  )}
                  {updateStatus.release_url && (
                    <button
                      className="btn btn-sm"
                      onClick={() => void OpenExternalURL(updateStatus.release_url)}
                    >
                      Release Notes
                    </button>
                  )}
                  <button
                    className="btn btn-sm"
                    onClick={() => void handleSkipUpdate(updateStatus.latest_version)}
                  >
                    Skip
                  </button>
                  <button
                    className="btn btn-sm"
                    onClick={() => setDismissedUpdateVersion(updateStatus.latest_version)}
                  >
                    Later
                  </button>
                </div>
              )}
            </div>
          )}

        {tab === "explore" && (
          <ThemeGrid
            themes={themes}
            collections={collections}
            installedSlugs={installedSlugs}
            activeSlug={active.theme_slug}
            loading={catalogLoading}
            sortMode={sortMode}
            onSortModeChange={handleChangeSortMode}
            onSelectTheme={(t) => void openTheme(t)}
          />
        )}

        {tab === "wallpaper" && (
          <WallpaperControlPanel
            active={active}
            activeScenes={activeScenes}
            settings={settings}
            live={live}
            onUpdateSettings={(next) => void handleUpdateSettings(next)}
            onSwitchScene={(stem) => void SwitchScene(stem)}
            onNextScene={() => void NextScene()}
            onReplayIntro={() => void ReplayIntro()}
            onTogglePause={() => void TogglePause()}
          />
        )}

        {tab === "adapters" && (
          <AdaptersPanel
            adapters={adapters}
            settings={settings}
            live={live}
            cacheInfo={cacheInfo}
            updateStatus={updateStatus}
            onUpdateSettings={(next) => void handleUpdateSettings(next)}
            onPickVault={() => void handlePickVault()}
            onPickHookScript={() => void handlePickHookScript()}
            onRevert={() => void handleRevert()}
            onClearCache={() => void handleClearCache()}
            onCheckForUpdates={() => void handleCheckForUpdates()}
            onInstallUpdate={() => void handleInstallUpdate()}
            onClearSkippedUpdate={() => void handleClearSkippedUpdate()}
            onOpenExternalURL={(url) => void OpenExternalURL(url)}
            onCopy={(txt, label) => void handleCopy(txt, label)}
          />
        )}
      </main>

      {selectedTheme && (
        <ThemeDetailDrawer
          theme={selectedTheme}
          detail={themeDetail}
          loading={detailLoading}
          defaultWallpaperMode={settings.wallpaper_mode}
          applying={applying}
          downloadingAll={downloadingAll}
          progress={progress}
          lastResults={lastResults}
          onClose={() => setSelectedTheme(null)}
          onApply={(stem, mode) => void handleApply(stem, mode)}
          onDownloadAll={() => void handleDownloadAll()}
          onOpenRepo={(url) => void OpenExternalURL(url)}
          onCopy={(txt, label) => void handleCopy(txt, label)}
        />
      )}

      {toast && <div className="toast">{toast}</div>}
    </div>
  );
}

export default App;
