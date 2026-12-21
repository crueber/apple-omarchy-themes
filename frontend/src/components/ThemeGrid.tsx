import React, { useEffect, useMemo, useRef, useState } from "react";
import {
  AnimFilter,
  CatalogTheme,
  Collection,
  HUE_SWATCHES,
  ModeFilter,
  SortMode,
  previewDots,
} from "../types";

interface ThemeGridProps {
  themes: CatalogTheme[];
  collections: Collection[];
  installedSlugs: Set<string>;
  activeSlug: string;
  loading: boolean;
  sortMode: SortMode;
  onSortModeChange: (next: SortMode) => void;
  onSelectTheme: (theme: CatalogTheme) => void;
}

const PAGE_SIZE = 48;

export const ThemeGrid: React.FC<ThemeGridProps> = ({
  themes,
  collections,
  installedSlugs,
  activeSlug,
  loading,
  sortMode,
  onSortModeChange,
  onSelectTheme,
}) => {
  const [query, setQuery] = useState("");
  const [animFilter, setAnimFilter] = useState<AnimFilter>("all");
  const [modeFilter, setModeFilter] = useState<ModeFilter>("all");
  const [hueFilter, setHueFilter] = useState<string>("");
  const [collectionSlug, setCollectionSlug] = useState<string>("");
  const [visibleCount, setVisibleCount] = useState(PAGE_SIZE);

  const sentinelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    setVisibleCount(PAGE_SIZE);
  }, [query, animFilter, modeFilter, hueFilter, collectionSlug, sortMode]);

  const collectionMap = useMemo(() => {
    const map = new Map<string, Set<string>>();
    for (const col of collections) {
      map.set(col.slug, new Set(col.themes ?? []));
    }
    return map;
  }, [collections]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    const colSet = collectionSlug ? collectionMap.get(collectionSlug) : undefined;

    const out = themes.filter((t) => {
      if (colSet && !colSet.has(t.slug)) return false;
      if (modeFilter !== "all" && t.mode !== modeFilter) return false;
      if (hueFilter && t.hue !== hueFilter) return false;
      if (animFilter === "animated" && !t.has_any_video) return false;
      if (animFilter === "intro" && !t.has_intro) return false;
      if (animFilter === "loop" && !t.has_loop) return false;
      if (q) {
        const hay = [
          t.name,
          t.slug,
          t.author?.login ?? "",
          t.description ?? "",
          ...(t.tags ?? []),
        ]
          .join(" ")
          .toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });

    out.sort((a, b) => {
      switch (sortMode) {
        case "recent":
          return (
            (b.pushed_at || "").localeCompare(a.pushed_at || "") ||
            (b.added_at || "").localeCompare(a.added_at || "") ||
            (b.stars || 0) - (a.stars || 0) ||
            a.name.localeCompare(b.name)
          );
        case "name":
          return a.name.localeCompare(b.name);
        case "installed": {
          const ai = installedSlugs.has(a.slug) ? 1 : 0;
          const bi = installedSlugs.has(b.slug) ? 1 : 0;
          if (ai !== bi) return bi - ai;
          return (b.stars || 0) - (a.stars || 0);
        }
        case "stars":
        default:
          if ((b.stars || 0) !== (a.stars || 0)) {
            return (b.stars || 0) - (a.stars || 0);
          }
          return a.name.localeCompare(b.name);
      }
    });

    return out;
  }, [themes, query, animFilter, modeFilter, hueFilter, collectionSlug, collectionMap, sortMode, installedSlugs]);

  const visible = useMemo(() => filtered.slice(0, visibleCount), [filtered, visibleCount]);
  const hasMore = visible.length < filtered.length;

  useEffect(() => {
    if (!hasMore || !sentinelRef.current) return;
    const obs = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          setVisibleCount((c) => Math.min(c + PAGE_SIZE, filtered.length));
        }
      },
      { rootMargin: "240px" }
    );
    obs.observe(sentinelRef.current);
    return () => obs.disconnect();
  }, [hasMore, filtered.length]);

  const animatedCount = useMemo(
    () => themes.filter((t) => t.has_any_video).length,
    [themes]
  );

  return (
    <div>
      <div className="filter-bar">
        <div className="filter-row">
          <input
            className="search-input"
            type="search"
            placeholder="Search themes, authors, tags..."
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
          <select
            className="select-input"
            value={collectionSlug}
            onChange={(e) => setCollectionSlug(e.target.value)}
            aria-label="Collection"
          >
            <option value="">All Collections</option>
            {collections.map((c) => (
              <option key={c.slug} value={c.slug}>
                {c.title}
              </option>
            ))}
          </select>
          <select
            className="select-input"
            value={sortMode}
            onChange={(e) => onSortModeChange(e.target.value as SortMode)}
            aria-label="Sort order"
          >
            <option value="recent">Recently Updated</option>
            <option value="stars">Most Stars</option>
            <option value="name">Name A–Z</option>
            <option value="installed">Downloaded First</option>
          </select>
        </div>

        <div className="filter-row">
          <div className="pill-group">
            {(
              [
                ["all", "All"],
                ["animated", `Animated (${animatedCount})`],
                ["intro", "Has Intro"],
                ["loop", "Has Loop"],
              ] as [AnimFilter, string][]
            ).map(([id, label]) => (
              <button
                key={id}
                className={`pill ${animFilter === id ? "active" : ""}`}
                onClick={() => setAnimFilter(id)}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="pill-group">
            {(
              [
                ["all", "All"],
                ["dark", "Dark"],
                ["light", "Light"],
              ] as [ModeFilter, string][]
            ).map(([id, label]) => (
              <button
                key={id}
                className={`pill ${modeFilter === id ? "active" : ""}`}
                onClick={() => setModeFilter(id)}
              >
                {label}
              </button>
            ))}
          </div>

          <div className="hue-strip" title="Filter by hue">
            {HUE_SWATCHES.map((h) => (
              <button
                key={h.id}
                className={`hue-dot ${hueFilter === h.id ? "active" : ""}`}
                style={{ backgroundColor: h.color }}
                title={`${h.label}${hueFilter === h.id ? " (click to clear)" : ""}`}
                onClick={() => setHueFilter(hueFilter === h.id ? "" : h.id)}
              />
            ))}
          </div>

          <span className="filter-meta">
            Showing {visible.length} of {filtered.length}
          </span>
        </div>
      </div>

      {loading && themes.length === 0 ? (
        <div className="empty-state">
          <div style={{ fontSize: 15, fontWeight: 600 }}>Loading themes.omarchy.org catalog…</div>
          <div>Fetching live theme previews and animated video metadata.</div>
        </div>
      ) : filtered.length === 0 ? (
        <div className="empty-state">
          <div style={{ fontSize: 15, fontWeight: 600 }}>No matching themes</div>
          <div>Try clearing a filter or broadening your search term.</div>
          <button
            className="btn btn-sm"
            onClick={() => {
              setQuery("");
              setAnimFilter("all");
              setModeFilter("all");
              setHueFilter("");
              setCollectionSlug("");
            }}
          >
            Reset Filters
          </button>
        </div>
      ) : (
        <>
          <div className="theme-grid">
            {visible.map((theme) => {
              const isActive = theme.slug === activeSlug;
              const isCached = installedSlugs.has(theme.slug);
              const dots = previewDots(theme);
              return (
                <button
                  key={theme.slug}
                  className={`theme-card ${isActive ? "is-active" : ""}`}
                  onClick={() => onSelectTheme(theme)}
                >
                  <div
                    className="card-media"
                    style={{ backgroundColor: theme.preview?.placeholder || "#14151b" }}
                  >
                    <img
                      src={theme.preview?.thumb || theme.preview?.src}
                      alt={theme.name}
                      loading="lazy"
                      decoding="async"
                    />
                    <div className="card-badges-left">
                      {isActive && <span className="badge badge-active">Active</span>}
                      {!isActive && isCached && <span className="badge">Cached</span>}
                    </div>
                    <div className="card-badges">
                      {theme.has_intro && <span className="badge badge-intro">Intro</span>}
                      {theme.has_loop && !theme.has_direct_video && (
                        <span className="badge badge-loop">Loop</span>
                      )}
                      {theme.has_direct_video && (
                        <span className="badge badge-video">Video</span>
                      )}
                    </div>
                  </div>
                  <div className="card-body">
                    <div className="card-title-row">
                      <span className="card-name">{theme.name}</span>
                      <span className="card-stars">★ {theme.stars ?? 0}</span>
                    </div>
                    <div className="card-footer">
                      <span className="card-author">@{theme.author?.login || "community"}</span>
                      <div className="swatch-dots">
                        {dots.map((hex, i) => (
                          <span
                            key={`${theme.slug}-${i}`}
                            className="swatch-dot"
                            style={{ backgroundColor: hex }}
                          />
                        ))}
                      </div>
                    </div>
                  </div>
                </button>
              );
            })}
          </div>

          {hasMore && (
            <div ref={sentinelRef} className="load-more-wrap">
              <button
                className="btn"
                onClick={() => setVisibleCount((c) => Math.min(c + PAGE_SIZE, filtered.length))}
              >
                Load More ({filtered.length - visible.length} remaining)
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
};
