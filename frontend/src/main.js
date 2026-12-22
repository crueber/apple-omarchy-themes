import "./styles.css";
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
} from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/service/omarchyservice.js";
import {
  DEFAULT_SETTINGS,
  EMPTY_ACTIVE,
  EMPTY_CACHE,
  EMPTY_LIVE,
  EMPTY_UPDATE_STATUS,
  parseSortMode,
  readInitialSortMode,
  saveStoredSortMode,
} from "./constants.js";
import { el, setChildren } from "./dom.js";
import { createExploreView } from "./views/explore.js";
import { createDrawerView } from "./views/drawer.js";
import { createWallpaperView } from "./views/wallpaper.js";
import { createAdaptersView } from "./views/adapters.js";

const store = {
  tab: "explore",
  themes: [],
  collections: [],
  installedSlugs: new Set(),
  catalogLoading: true,
  error: "",
  toast: "",
  selectedTheme: null,
  themeDetail: null,
  detailLoading: false,
  applying: false,
  downloadingAll: false,
  progress: null,
  lastResults: null,
  active: { ...EMPTY_ACTIVE },
  activeScenes: [],
  settings: structuredClone(DEFAULT_SETTINGS),
  sortMode: readInitialSortMode(),
  adapters: [],
  live: { ...EMPTY_LIVE },
  cacheInfo: { ...EMPTY_CACHE },
  updateStatus: { ...EMPTY_UPDATE_STATUS },
  dismissedUpdateVersion: "",
};

let toastTimer = null;
let lastActiveSlug = "";

// Persistent titlebar & shell nodes
const exploreCountBadge = el("span", { className: "seg-count", style: { display: "none" } });
const exploreBtn = el(
  "button",
  { type: "button", className: "seg-btn active", onClick: () => setTab("explore") },
  "Explore",
  exploreCountBadge
);
const wallpaperBtn = el(
  "button",
  { type: "button", className: "seg-btn", onClick: () => setTab("wallpaper") },
  "Wallpaper & Triggers"
);
const adaptersBtn = el(
  "button",
  { type: "button", className: "seg-btn", onClick: () => setTab("adapters") },
  "Mac Adapters"
);

const activePillName = el("span");
const activePill = el(
  "span",
  { className: "active-pill", style: { display: "none" } },
  el("span", { className: "active-dot" }),
  activePillName
);
const replayBtn = el(
  "button",
  {
    type: "button",
    className: "btn btn-sm",
    style: { display: "none" },
    onClick: () => void ReplayIntro().catch((err) => setError(String(err))),
  },
  "Replay Intro"
);
const refreshBtn = el(
  "button",
  {
    type: "button",
    className: "btn btn-sm btn-icon",
    title: "Refresh catalog",
    onClick: () => void loadCatalog(true),
  },
  "↻"
);

const header = el(
  "header",
  { className: "titlebar" },
  el(
    "div",
    { className: "titlebar-left" },
    el(
      "div",
      { className: "titlebar-brand" },
      el("img", {
        className: "brand-icon",
        src: "/appicon.png",
        alt: "",
        width: "22",
        height: "22",
        draggable: "false",
      }),
      el("span", null, "Omarchy Themes for Mac")
    )
  ),
  el("nav", { className: "titlebar-center no-drag" }, el("div", { className: "seg-nav" }, exploreBtn, wallpaperBtn, adaptersBtn)),
  el("div", { className: "titlebar-right no-drag" }, activePill, replayBtn, refreshBtn)
);

const errorBannerSlot = el("div");
const updateBannerSlot = el("div");
const tabContentSlot = el("div");
const mainBody = el("main", { className: "main-body" }, errorBannerSlot, updateBannerSlot, tabContentSlot);
const drawerSlot = el("div");
const toastSlot = el("div");

const appShell = el("div", { className: "app-shell" }, header, mainBody, drawerSlot, toastSlot);

// Mount views
const exploreView = createExploreView({
  onSortModeChange: handleChangeSortMode,
  onSelectTheme: (t) => void openTheme(t),
});

const wallpaperView = createWallpaperView({
  onUpdateSettings: (next) => void handleUpdateSettings(next),
  onSwitchScene: (stem) => void SwitchScene(stem).catch((err) => setError(String(err))),
  onNextScene: () => void NextScene().catch((err) => setError(String(err))),
  onReplayIntro: () => void ReplayIntro().catch((err) => setError(String(err))),
  onTogglePause: () => void TogglePause().catch((err) => setError(String(err))),
});

const adaptersView = createAdaptersView({
  onUpdateSettings: (next) => void handleUpdateSettings(next),
  onPickVault: () => void handlePickVault(),
  onPickHookScript: () => void handlePickHookScript(),
  onRevert: () => void handleRevert(),
  onClearCache: () => void handleClearCache(),
  onCheckForUpdates: () => void handleCheckForUpdates(),
  onInstallUpdate: () => void handleInstallUpdate(),
  onClearSkippedUpdate: () => void handleClearSkippedUpdate(),
  onOpenExternalURL: (url) => void OpenExternalURL(url).catch((err) => setError(String(err))),
  onCopy: (txt, label) => void handleCopy(txt, label),
});

const drawerView = createDrawerView({
  onClose: () => {
    store.selectedTheme = null;
    renderDrawer();
  },
  onApply: (stem, mode) => void handleApply(stem, mode),
  onDownloadAll: () => void handleDownloadAll(),
  onOpenRepo: (url) => void OpenExternalURL(url).catch((err) => setError(String(err))),
  onCopy: (txt, label) => void handleCopy(txt, label),
});

function showToast(msg) {
  store.toast = msg;
  renderToast();
  if (toastTimer) {
    window.clearTimeout(toastTimer);
  }
  toastTimer = window.setTimeout(() => {
    if (store.toast === msg) {
      store.toast = "";
      renderToast();
    }
  }, 2400);
}

function setError(msg) {
  store.error = msg;
  renderBanners();
}

function setTab(nextTab) {
  if (store.tab === nextTab) return;
  store.tab = nextTab;
  renderChrome();
  renderActiveTab();
}

function renderChrome() {
  const found = store.themes.find((t) => t.slug === store.active.theme_slug);
  const accent = found?.colors?.accent || "#eab869";
  appShell.style.setProperty("--accent", accent);

  exploreBtn.classList.toggle("active", store.tab === "explore");
  wallpaperBtn.classList.toggle("active", store.tab === "wallpaper");
  adaptersBtn.classList.toggle("active", store.tab === "adapters");

  if (store.themes.length > 0) {
    exploreCountBadge.style.display = "";
    exploreCountBadge.textContent = String(store.themes.length);
  } else {
    exploreCountBadge.style.display = "none";
  }

  if (store.active.theme_name) {
    activePill.style.display = "";
    activePillName.textContent = store.active.theme_name;
  } else {
    activePill.style.display = "none";
  }

  const canReplay =
    store.active.resolved_mode === "intro" || store.active.resolved_mode === "intro+loop";
  replayBtn.style.display = canReplay ? "" : "none";
  refreshBtn.disabled = store.catalogLoading;
}

function renderBanners() {
  if (store.error) {
    setChildren(
      errorBannerSlot,
      el(
        "div",
        { className: "banner banner-error", style: { marginBottom: "14px" } },
        el("span", null, store.error),
        el(
          "button",
          { type: "button", className: "btn btn-sm", onClick: () => setError("") },
          "Dismiss"
        )
      )
    );
  } else {
    setChildren(errorBannerSlot);
  }

  const up = store.updateStatus;
  const showUpdate =
    store.dismissedUpdateVersion !== up.latest_version &&
    (up.state === "available" ||
      up.state === "downloading" ||
      up.state === "verifying" ||
      up.state === "installing" ||
      up.state === "restarting");

  if (!showUpdate) {
    setChildren(updateBannerSlot);
    return;
  }

  let title = "";
  if (up.state === "available") title = `Update v${up.latest_version} is available`;
  else if (up.state === "downloading") title = `Downloading v${up.latest_version} (${up.download_percent}%)…`;
  else if (up.state === "verifying") title = `Verifying SHA-256 checksum for v${up.latest_version}…`;
  else if (up.state === "installing") title = `Installing v${up.latest_version}…`;
  else if (up.state === "restarting") title = `Restarting into v${up.latest_version}…`;

  const progressBar =
    up.state === "downloading" || up.state === "verifying" || up.state === "installing"
      ? el(
          "div",
          { className: "update-progress-track" },
          el("div", {
            className: "update-progress-fill",
            style: {
              width: `${up.state === "downloading" ? Math.min(100, Math.max(0, up.download_percent)) : 100}%`,
            },
          })
        )
      : null;

  const actions =
    up.state === "available"
      ? el(
          "div",
          { className: "update-banner-actions" },
          up.can_self_install
            ? el(
                "button",
                {
                  type: "button",
                  className: "btn btn-sm btn-primary",
                  onClick: () => void handleInstallUpdate(),
                },
                "Install & Restart"
              )
            : up.release_url
              ? el(
                  "button",
                  {
                    type: "button",
                    className: "btn btn-sm btn-primary",
                    onClick: () => void OpenExternalURL(up.release_url),
                  },
                  "Download on GitHub"
                )
              : null,
          up.release_url &&
            el(
              "button",
              {
                type: "button",
                className: "btn btn-sm",
                onClick: () => void OpenExternalURL(up.release_url),
              },
              "Release Notes"
            ),
          el(
            "button",
            {
              type: "button",
              className: "btn btn-sm",
              onClick: () => void handleSkipUpdate(up.latest_version),
            },
            "Skip"
          ),
          el(
            "button",
            {
              type: "button",
              className: "btn btn-sm",
              onClick: () => {
                store.dismissedUpdateVersion = up.latest_version;
                renderBanners();
              },
            },
            "Later"
          )
        )
      : null;

  setChildren(
    updateBannerSlot,
    el(
      "div",
      { className: "banner banner-update", style: { marginBottom: "14px" } },
      el(
        "div",
        { className: "update-banner-body" },
        el("div", { className: "update-banner-title" }, title),
        up.state === "available" &&
          !up.can_self_install &&
          up.install_block_reason &&
          el("div", { className: "update-banner-sub" }, up.install_block_reason),
        progressBar
      ),
      actions
    )
  );
}

function renderActiveTab() {
  if (store.tab === "explore") {
    exploreView.update({
      themes: store.themes,
      collections: store.collections,
      installedSlugs: store.installedSlugs,
      activeSlug: store.active.theme_slug,
      loading: store.catalogLoading,
      sortMode: store.sortMode,
    });
    if (tabContentSlot.firstChild !== exploreView.root) {
      setChildren(tabContentSlot, exploreView.root);
    }
  } else if (store.tab === "wallpaper") {
    wallpaperView.update({
      active: store.active,
      activeScenes: store.activeScenes,
      settings: store.settings,
      live: store.live,
    });
    if (tabContentSlot.firstChild !== wallpaperView.root) {
      setChildren(tabContentSlot, wallpaperView.root);
    }
  } else {
    adaptersView.update({
      adapters: store.adapters,
      settings: store.settings,
      live: store.live,
      cacheInfo: store.cacheInfo,
      updateStatus: store.updateStatus,
    });
    if (tabContentSlot.firstChild !== adaptersView.root) {
      setChildren(tabContentSlot, adaptersView.root);
    }
  }
}

function renderDrawer() {
  if (store.selectedTheme) {
    drawerView.update({
      theme: store.selectedTheme,
      detail: store.themeDetail,
      loading: store.detailLoading,
      defaultWallpaperMode: store.settings.wallpaper_mode,
      applying: store.applying,
      downloadingAll: store.downloadingAll,
      progress: store.progress,
      lastResults: store.lastResults,
    });
    if (drawerSlot.firstChild !== drawerView.root) {
      setChildren(drawerSlot, drawerView.root);
    }
  } else if (drawerSlot.firstChild) {
    drawerView.update({ theme: null });
    setChildren(drawerSlot);
  }
}

function renderToast() {
  if (store.toast) {
    setChildren(toastSlot, el("div", { className: "toast" }, store.toast));
  } else {
    setChildren(toastSlot);
  }
}

function syncActiveScenes() {
  const slug = store.active.theme_slug;
  if (slug === lastActiveSlug) return;
  lastActiveSlug = slug;
  if (!slug) {
    store.activeScenes = [];
    if (store.tab === "wallpaper") renderActiveTab();
    return;
  }
  GetThemeDetail(slug)
    .then((d) => {
      if (store.active.theme_slug !== slug) return;
      store.activeScenes = d?.scenes ?? [];
      if (store.tab === "wallpaper") renderActiveTab();
    })
    .catch(() => {});
}

// Actions
async function loadCatalog(forceRefresh) {
  store.catalogLoading = true;
  store.error = "";
  renderChrome();
  renderBanners();
  if (store.tab === "explore") renderActiveTab();

  try {
    const res = await GetCatalog(forceRefresh);
    store.themes = res?.themes ?? [];
    store.collections = res?.collections ?? [];
    store.installedSlugs = new Set(res?.installed_slugs ?? []);
    if (forceRefresh) {
      showToast(`Catalog refreshed (${res?.themes?.length ?? 0} themes)`);
    }
  } catch (err) {
    store.error = `Could not load catalog: ${String(err)}`;
  } finally {
    store.catalogLoading = false;
    renderChrome();
    renderBanners();
    if (store.tab === "explore") renderActiveTab();
  }
}

async function refreshSideState() {
  try {
    const [act, set, adp, lv, ci, up] = await Promise.all([
      GetActiveState(),
      GetSettings(),
      GetAdapters(),
      GetLiveStatus(),
      GetCacheInfo(),
      GetUpdateStatus(),
    ]);
    if (act) store.active = act;
    if (set) {
      store.settings = set;
      store.sortMode = parseSortMode(set.sort_mode);
      saveStoredSortMode(store.sortMode);
    }
    if (adp) store.adapters = adp;
    if (lv) store.live = lv;
    if (ci) store.cacheInfo = ci;
    if (up) store.updateStatus = up;
    syncActiveScenes();
    renderChrome();
    renderBanners();
    renderActiveTab();
  } catch {
    // Ignore outside Wails runtime (e.g. standalone browser preview).
  }
}

async function openTheme(theme) {
  store.selectedTheme = theme;
  store.themeDetail = null;
  store.lastResults = null;
  store.detailLoading = true;
  renderDrawer();
  try {
    const detail = await GetThemeDetail(theme.slug);
    if (store.selectedTheme?.slug !== theme.slug) return;
    store.themeDetail = detail;
  } catch (err) {
    setError(`Could not load details for ${theme.name}: ${String(err)}`);
  } finally {
    if (store.selectedTheme?.slug === theme.slug) {
      store.detailLoading = false;
      renderDrawer();
    }
  }
}

async function handleApply(sceneStem, mode) {
  if (!store.selectedTheme) return;
  const targetSlug = store.selectedTheme.slug;
  const targetName = store.selectedTheme.name;
  store.applying = true;
  store.error = "";
  store.lastResults = null;
  store.progress = null;
  renderBanners();
  renderDrawer();
  try {
    const res = await ApplyTheme({
      slug: targetSlug,
      scene_stem: sceneStem,
      wallpaper_mode: mode,
    });
    if (res) {
      if (res.active) store.active = res.active;
      if (store.selectedTheme?.slug === targetSlug) {
        store.lastResults = res.adapter_results ?? null;
      }
      const next = new Set(store.installedSlugs);
      next.add(targetSlug);
      store.installedSlugs = next;
      showToast(`Applied ${targetName}`);
    }
    const [detail, ci, lv] = await Promise.all([
      GetThemeDetail(targetSlug),
      GetCacheInfo(),
      GetLiveStatus(),
    ]);
    if (detail && store.selectedTheme?.slug === targetSlug) store.themeDetail = detail;
    if (ci) store.cacheInfo = ci;
    if (lv) store.live = lv;
    syncActiveScenes();
  } catch (err) {
    setError(`Apply failed: ${String(err)}`);
  } finally {
    store.applying = false;
    store.progress = null;
    renderChrome();
    renderBanners();
    renderActiveTab();
    renderDrawer();
  }
}

async function handleDownloadAll() {
  if (!store.selectedTheme) return;
  const targetSlug = store.selectedTheme.slug;
  const targetName = store.selectedTheme.name;
  store.downloadingAll = true;
  renderDrawer();
  try {
    await DownloadAllScenes(targetSlug);
    const next = new Set(store.installedSlugs);
    next.add(targetSlug);
    store.installedSlugs = next;
    const [detail, ci] = await Promise.all([
      GetThemeDetail(targetSlug),
      GetCacheInfo(),
    ]);
    if (detail && store.selectedTheme?.slug === targetSlug) store.themeDetail = detail;
    if (ci) store.cacheInfo = ci;
    showToast(`Cached all scenes for ${targetName}`);
  } catch (err) {
    setError(`Download failed: ${String(err)}`);
  } finally {
    store.downloadingAll = false;
    store.progress = null;
    renderActiveTab();
    renderDrawer();
  }
}

async function handleUpdateSettings(next) {
  store.settings = next;
  renderActiveTab();
  try {
    const saved = await UpdateSettings(next);
    if (saved) store.settings = saved;
    const lv = await GetLiveStatus();
    if (lv) store.live = lv;
    renderActiveTab();
  } catch (err) {
    setError(String(err));
  }
}

function handleChangeSortMode(next) {
  store.sortMode = parseSortMode(next);
  saveStoredSortMode(store.sortMode);
  if (store.tab === "explore") renderActiveTab();
  void handleUpdateSettings({ ...store.settings, sort_mode: store.sortMode });
}

async function handlePickVault() {
  try {
    const dir = await PickObsidianVault();
    if (!dir) return;
    await handleUpdateSettings({
      ...store.settings,
      adapter_options: {
        ...(store.settings.adapter_options ?? {}),
        obsidian: {
          ...(store.settings.adapter_options?.obsidian ?? {}),
          vaultPath: dir,
        },
      },
    });
    showToast("Obsidian vault selected");
  } catch (err) {
    setError(String(err));
  }
}

async function handlePickHookScript() {
  try {
    const file = await PickHookScript();
    if (!file) return;
    await handleUpdateSettings({
      ...store.settings,
      adapter_options: {
        ...(store.settings.adapter_options ?? {}),
        "custom-hook": {
          ...(store.settings.adapter_options?.["custom-hook"] ?? {}),
          scriptPath: file,
        },
      },
    });
    showToast("Hook script selected");
  } catch (err) {
    setError(String(err));
  }
}

async function handleRevert() {
  try {
    await RevertToOriginal();
    store.active = { ...EMPTY_ACTIVE };
    store.activeScenes = [];
    lastActiveSlug = "";
    const lv = await GetLiveStatus();
    if (lv) store.live = lv;
    renderChrome();
    renderActiveTab();
    showToast("Reverted to original Mac state");
  } catch (err) {
    setError(String(err));
  }
}

async function handleClearCache() {
  try {
    await ClearCache();
    const ci = await GetCacheInfo();
    if (ci) store.cacheInfo = ci;
    await loadCatalog(false);
    showToast("Unused cache cleared");
  } catch (err) {
    setError(String(err));
  }
}

async function handleCheckForUpdates() {
  try {
    const st = await CheckForUpdates(true);
    if (st) {
      store.updateStatus = st;
      if (st.state === "available" && st.latest_version) {
        store.dismissedUpdateVersion = "";
        showToast(`Update v${st.latest_version} available`);
      } else if (st.state === "up_to_date") {
        showToast("You are up to date");
      }
      renderBanners();
      if (store.tab === "adapters") renderActiveTab();
    }
  } catch (err) {
    setError(`Update check failed: ${String(err)}`);
  }
}

async function handleInstallUpdate() {
  try {
    await InstallUpdate();
  } catch (err) {
    setError(`Update install failed: ${String(err)}`);
  }
}

async function handleSkipUpdate(ver) {
  try {
    const st = await SkipUpdateVersion(ver);
    if (st) store.updateStatus = st;
    store.dismissedUpdateVersion = ver;
    const saved = await GetSettings();
    if (saved) store.settings = saved;
    renderBanners();
    if (store.tab === "adapters") renderActiveTab();
    showToast(`Skipped v${ver}`);
  } catch (err) {
    setError(String(err));
  }
}

async function handleClearSkippedUpdate() {
  try {
    const st = await ClearSkippedUpdateVersion();
    if (st) store.updateStatus = st;
    store.dismissedUpdateVersion = "";
    const saved = await GetSettings();
    if (saved) store.settings = saved;
    renderBanners();
    if (store.tab === "adapters") renderActiveTab();
    showToast("Skipped version cleared");
  } catch (err) {
    setError(String(err));
  }
}

async function handleCopy(text, label) {
  try {
    await navigator.clipboard.writeText(text);
    showToast(`Copied ${label}`);
  } catch {
    showToast(text);
  }
}

// Subscribe to Wails runtime events
try {
  Events.On("download:progress", (ev) => {
    store.progress = ev.data;
    if (store.selectedTheme) drawerView.updateProgress(ev.data);
  });
  Events.On("state:changed", (ev) => {
    if (ev.data) {
      store.active = ev.data;
      syncActiveScenes();
      renderChrome();
      if (store.tab === "wallpaper") renderActiveTab();
    }
    GetCacheInfo()
      .then((ci) => {
        if (!ci) return;
        store.cacheInfo = ci;
        if (store.tab === "adapters") renderActiveTab();
      })
      .catch(() => {});
  });
  Events.On("engine:status", (ev) => {
    if (!ev.data) return;
    const prevHasOriginal = store.live.has_original_state;
    store.live = ev.data;
    // Patch coverage meter in-place so range sliders are never interrupted
    if (store.tab === "wallpaper") wallpaperView.updateLive(ev.data);
    if (store.tab === "adapters" && prevHasOriginal !== ev.data.has_original_state) {
      renderActiveTab();
    }
  });
  Events.On("update:status", (ev) => {
    if (!ev.data) return;
    store.updateStatus = ev.data;
    renderBanners();
    if (store.tab === "adapters") renderActiveTab();
  });
  Events.On("update:progress", (ev) => {
    if (!ev.data) return;
    store.updateStatus = {
      ...store.updateStatus,
      download_written: ev.data.written,
      download_total: ev.data.total,
      download_percent: ev.data.percent,
    };
    renderBanners();
    if (store.tab === "adapters") renderActiveTab();
  });
  Events.On("ui:open-updates", () => {
    setTab("adapters");
  });
} catch {
  // Running outside Wails runtime.
}

// Initial mount
const rootEl = document.getElementById("root");
if (rootEl) {
  rootEl.appendChild(appShell);
}
renderChrome();
renderBanners();
renderActiveTab();
void loadCatalog(false);
void refreshSideState();
