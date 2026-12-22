import type { CatalogTheme, Collection } from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/catalog/models";
import type { AdapterInfo, ApplyResult } from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/adapters/models";
import type { Palette } from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/palette/models";
import type { ActiveState, Settings } from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/state/models";
import type { Status as UpdateStatus } from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/updater/models";
import type {
  CacheInfo,
  CatalogResponse,
  LiveStatus,
  SceneStatus,
  ThemeDetailResponse,
} from "../bindings/git.packden.us/crueber/apple-omarchy-themes/internal/service/models";

export type {
  ActiveState,
  AdapterInfo,
  ApplyResult,
  CacheInfo,
  CatalogResponse,
  CatalogTheme,
  Collection,
  LiveStatus,
  Palette,
  SceneStatus,
  Settings,
  ThemeDetailResponse,
  UpdateStatus,
};

export interface UpdateProgress {
  written: number;
  total: number;
  percent: number;
  phase: string;
}

export interface DownloadProgress {
  slug: string;
  file: string;
  bytes_done: number;
  bytes_total: number;
  file_idx: number;
  file_count: number;
}

export type TabID = "explore" | "wallpaper" | "adapters";
export type AnimFilter = "all" | "animated" | "intro" | "loop";
export type ModeFilter = "all" | "dark" | "light";
export type SortMode = "stars" | "recent" | "name" | "installed";

export const HUE_SWATCHES: { id: string; label: string; color: string }[] = [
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

export const WALLPAPER_MODES: { value: string; label: string; desc: string }[] = [
  { value: "auto", label: "Auto", desc: "Best available (intro + loop → loop → intro → still)" },
  { value: "intro+loop", label: "Intro + Loop", desc: "Play intro reveal then crossfade into loop" },
  { value: "loop", label: "Loop Only", desc: "Continuous ambient video loop" },
  { value: "intro", label: "Intro → Still", desc: "Play intro on reveal, settle on crisp still" },
  { value: "static", label: "Static Only", desc: "Zero video playback; native wallpaper image" },
];

export function formatBytes(bytes: number): string {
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

export function previewDots(theme: CatalogTheme): string[] {
  const c = theme.colors ?? {};
  return [
    c.accent,
    c.red,
    c.yellow,
    c.green,
    c.cyan,
    c.blue,
    c.magenta,
  ].filter((x): x is string => Boolean(x)).slice(0, 6);
}
