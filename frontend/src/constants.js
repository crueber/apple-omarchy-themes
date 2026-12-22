export const SORT_STORAGE_KEY = "omarchy_themes_for_mac_sort_mode";
export const VALID_SORT_MODES = ["recent", "stars", "name", "installed"];

export function parseSortMode(raw) {
  return raw && VALID_SORT_MODES.includes(raw) ? raw : "recent";
}

export function readInitialSortMode() {
  try {
    return parseSortMode(window.localStorage.getItem(SORT_STORAGE_KEY));
  } catch {
    return "recent";
  }
}

export function saveStoredSortMode(mode) {
  try {
    window.localStorage.setItem(SORT_STORAGE_KEY, mode);
  } catch {
    // Ignore storage failures.
  }
}

export const DEFAULT_SETTINGS = {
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

export const EMPTY_ACTIVE = {
  theme_slug: "",
  theme_name: "",
  commit: "",
  scene_stem: "",
  resolved_mode: "",
  applied_at: "",
  paused: false,
  applied_adapters: [],
};

export const EMPTY_LIVE = {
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

export const EMPTY_CACHE = {
  bytes: 0,
  theme_count: 0,
  file_count: 0,
  themes_dir: "",
};

export const EMPTY_UPDATE_STATUS = {
  state: "idle",
  current_version: "0.3.1",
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

export const HUE_SWATCHES = [
  { id: "red", label: "Red", color: "#e06c75" },
  { id: "orange", label: "Orange", color: "#e59c5f" },
  { id: "yellow", label: "Yellow", color: "#e5c07b" },
  { id: "green", label: "Green", color: "#98c379" },
  { id: "teal", label: "Teal", color: "#56b6c2" },
  { id: "blue", label: "Blue", color: "#61afef" },
  { id: "purple", label: "Purple", color: "#b67ce8" },
  { id: "pink", label: "Pink", color: "#e884b4" },
  { id: "gray", label: "Gray", color: "#8b92a0" },
];

export const WALLPAPER_MODES = [
  { value: "auto", label: "Auto", desc: "Best available (intro + loop → loop → intro → still)" },
  { value: "intro+loop", label: "Intro + Loop", desc: "Play intro reveal then crossfade into loop" },
  { value: "loop", label: "Loop Only", desc: "Continuous ambient video loop" },
  { value: "intro", label: "Intro → Still", desc: "Play intro on reveal, settle on crisp still" },
  { value: "static", label: "Static Only", desc: "Zero video playback; native wallpaper image" },
];

export const PALETTE_FIELDS = [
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

export const CATEGORY_ORDER = ["System", "Terminals", "Editors", "TUI & Bars", "Apps", "Hooks"];

export function formatBytes(bytes) {
  if (!bytes || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB"];
  let val = bytes;
  let i = 0;
  while (val >= 1024 && i < units.length - 1) {
    val /= 1024;
    i++;
  }
  return `${val >= 10 || i === 0 ? val.toFixed(0) : val.toFixed(1)} ${units[i]}`;
}

export function previewDots(theme) {
  const c = theme?.colors ?? {};
  return [c.accent, c.red, c.yellow, c.green, c.cyan, c.blue, c.magenta]
    .filter(Boolean)
    .slice(0, 6);
}

export function formatLastChecked(iso) {
  if (!iso) return "Never checked";
  const dt = new Date(iso);
  if (Number.isNaN(dt.getTime())) return iso;
  return dt.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}
