import { el, setChildren } from "../dom.js";
import { HUE_SWATCHES, previewDots } from "../constants.js";

const PAGE_SIZE = 48;

export function createExploreView({ onSortModeChange, onSelectTheme }) {
  let state = {
    themes: [],
    collections: [],
    installedSlugs: new Set(),
    activeSlug: "",
    loading: true,
    sortMode: "recent",
  };

  let query = "";
  let animFilter = "all";
  let modeFilter = "all";
  let hueFilter = "";
  let collectionSlug = "";
  let visibleCount = PAGE_SIZE;

  const searchInput = el("input", {
    type: "search",
    className: "search-input",
    placeholder: "Search themes, authors, tags...",
    onInput: (e) => {
      query = e.target.value;
      visibleCount = PAGE_SIZE;
      renderGrid();
    },
  });

  const collectionSelect = el("select", {
    className: "select-input",
    "aria-label": "Collection",
    onChange: (e) => {
      collectionSlug = e.target.value;
      visibleCount = PAGE_SIZE;
      renderGrid();
    },
  });

  const sortSelect = el(
    "select",
    {
      className: "select-input",
      "aria-label": "Sort order",
      onChange: (e) => {
        const next = e.target.value;
        visibleCount = PAGE_SIZE;
        onSortModeChange(next);
      },
    },
    el("option", { value: "recent" }, "Recently Updated"),
    el("option", { value: "stars" }, "Most Stars"),
    el("option", { value: "name" }, "Name A–Z"),
    el("option", { value: "installed" }, "Downloaded First")
  );

  const animGroup = el("div", { className: "pill-group" });
  const modeGroup = el("div", { className: "pill-group" });
  const hueStrip = el("div", { className: "hue-strip" });
  const filterMeta = el("span", { className: "filter-meta" });

  const filterBar = el(
    "div",
    { className: "filter-bar" },
    el("div", { className: "filter-row" }, searchInput, collectionSelect, sortSelect),
    el("div", { className: "filter-row" }, animGroup, modeGroup, hueStrip, filterMeta)
  );

  const contentWrap = el("div");
  const sentinelWrap = el("div", { className: "load-more-wrap" });

  const root = el("div", null, filterBar, contentWrap, sentinelWrap);

  let lastFilteredLen = 0;
  let observer = null;
  if (typeof IntersectionObserver !== "undefined") {
    observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting) && visibleCount < lastFilteredLen) {
          visibleCount = Math.min(lastFilteredLen, visibleCount + PAGE_SIZE);
          renderGrid();
        }
      },
      { rootMargin: "240px" }
    );
    observer.observe(sentinelWrap);
  }

  function resetFilters() {
    query = "";
    searchInput.value = "";
    animFilter = "all";
    modeFilter = "all";
    hueFilter = "";
    collectionSlug = "";
    collectionSelect.value = "";
    visibleCount = PAGE_SIZE;
    renderControls();
    renderGrid();
  }

  function renderControls() {
    // Sync collection options without resetting focus unnecessarily
    const nextOpts = [
      el("option", { value: "" }, "All Collections"),
      ...state.collections.map((c) => el("option", { value: c.slug }, c.title)),
    ];
    const sig = state.collections.map((c) => `${c.slug}:${c.title}`).join("|");
    if (collectionSelect.dataset.sig !== sig) {
      collectionSelect.dataset.sig = sig;
      setChildren(collectionSelect, ...nextOpts);
    }
    if (collectionSelect.value !== collectionSlug) {
      collectionSelect.value = collectionSlug;
    }
    if (sortSelect.value !== state.sortMode) {
      sortSelect.value = state.sortMode;
    }

    const animatedCount = state.themes.filter((t) => t.has_any_video).length;
    setChildren(
      animGroup,
      ...[
        ["all", "All"],
        ["animated", `Animated (${animatedCount})`],
        ["intro", "Has Intro"],
        ["loop", "Has Loop"],
      ].map(([val, label]) =>
        el(
          "button",
          {
            type: "button",
            className: `pill ${animFilter === val ? "active" : ""}`,
            onClick: () => {
              animFilter = val;
              visibleCount = PAGE_SIZE;
              renderControls();
              renderGrid();
            },
          },
          label
        )
      )
    );

    setChildren(
      modeGroup,
      ...[
        ["all", "All"],
        ["dark", "Dark"],
        ["light", "Light"],
      ].map(([val, label]) =>
        el(
          "button",
          {
            type: "button",
            className: `pill ${modeFilter === val ? "active" : ""}`,
            onClick: () => {
              modeFilter = val;
              visibleCount = PAGE_SIZE;
              renderControls();
              renderGrid();
            },
          },
          label
        )
      )
    );

    setChildren(
      hueStrip,
      ...HUE_SWATCHES.map((h) =>
        el("button", {
          type: "button",
          className: `hue-dot ${hueFilter === h.id ? "active" : ""}`,
          style: { backgroundColor: h.color },
          title: hueFilter === h.id ? `${h.label} (click to clear)` : h.label,
          "aria-label": `Filter by ${h.label}`,
          onClick: () => {
            hueFilter = hueFilter === h.id ? "" : h.id;
            visibleCount = PAGE_SIZE;
            renderControls();
            renderGrid();
          },
        })
      )
    );
  }

  function computeFiltered() {
    const q = query.trim().toLowerCase();
    let collectionSet = null;
    if (collectionSlug) {
      const col = state.collections.find((c) => c.slug === collectionSlug);
      collectionSet = new Set(col ? col.themes : []);
    }

    const list = state.themes.filter((t) => {
      if (collectionSet && !collectionSet.has(t.slug)) return false;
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

    list.sort((a, b) => {
      switch (state.sortMode) {
        case "recent": {
          const ap = a.pushed_at || "";
          const bp = b.pushed_at || "";
          if (ap !== bp) return bp.localeCompare(ap);
          const aa = a.added_at || "";
          const ba = b.added_at || "";
          if (aa !== ba) return ba.localeCompare(aa);
          const starDiff = (b.stars || 0) - (a.stars || 0);
          return starDiff !== 0 ? starDiff : a.name.localeCompare(b.name);
        }
        case "name":
          return a.name.localeCompare(b.name);
        case "installed": {
          const ai = state.installedSlugs.has(a.slug) ? 1 : 0;
          const bi = state.installedSlugs.has(b.slug) ? 1 : 0;
          if (ai !== bi) return bi - ai;
          return (b.stars || 0) - (a.stars || 0);
        }
        default: {
          const starDiff = (b.stars || 0) - (a.stars || 0);
          return starDiff !== 0 ? starDiff : a.name.localeCompare(b.name);
        }
      }
    });

    return list;
  }

  function buildCard(theme) {
    const isActive = state.activeSlug === theme.slug;
    const isInstalled = state.installedSlugs.has(theme.slug);
    const thumb = theme.preview?.thumb || theme.preview?.src || "";
    const dots = previewDots(theme);

    return el(
      "button",
      {
        type: "button",
        className: `theme-card ${isActive ? "is-active" : ""}`,
        onClick: () => onSelectTheme(theme),
      },
      el(
        "div",
        {
          className: "card-media",
          style: { backgroundColor: theme.preview?.placeholder || "#14151b" },
        },
        thumb &&
          el("img", {
            src: thumb,
            alt: theme.name,
            loading: "lazy",
            decoding: "async",
          }),
        el(
          "div",
          { className: "card-badges-left" },
          isActive && el("span", { className: "badge badge-active" }, "Active"),
          !isActive && isInstalled && el("span", { className: "badge badge-active" }, "Cached")
        ),
        el(
          "div",
          { className: "card-badges" },
          theme.has_intro && el("span", { className: "badge badge-intro" }, "Intro"),
          theme.has_loop &&
            !theme.has_direct_video &&
            el("span", { className: "badge badge-loop" }, "Loop"),
          theme.has_direct_video && el("span", { className: "badge badge-video" }, "Video")
        )
      ),
      el(
        "div",
        { className: "card-body" },
        el(
          "div",
          { className: "card-title-row" },
          el("span", { className: "card-name" }, theme.name),
          el("span", { className: "card-stars" }, `★ ${theme.stars ?? 0}`)
        ),
        el(
          "div",
          { className: "card-footer" },
          el("span", { className: "card-author" }, `@${theme.author?.login || "community"}`),
          el(
            "div",
            { className: "swatch-dots" },
            ...dots.map((hex) =>
              el("span", {
                className: "swatch-dot",
                style: { backgroundColor: hex },
              })
            )
          )
        )
      )
    );
  }

  function renderGrid() {
    const filtered = computeFiltered();
    lastFilteredLen = filtered.length;
    const visible = filtered.slice(0, visibleCount);
    const hasMore = visible.length < filtered.length;

    filterMeta.textContent = `Showing ${visible.length} of ${filtered.length}`;

    if (state.loading && state.themes.length === 0) {
      setChildren(
        contentWrap,
        el("div", { className: "empty-state" }, el("p", null, "Loading themes from themes.omarchy.org…"))
      );
      setChildren(sentinelWrap);
      return;
    }

    if (filtered.length === 0) {
      setChildren(
        contentWrap,
        el(
          "div",
          { className: "empty-state" },
          el("p", null, "No themes match your current filters."),
          el(
            "button",
            {
              type: "button",
              className: "btn btn-sm",
              onClick: resetFilters,
            },
            "Reset Filters"
          )
        )
      );
      setChildren(sentinelWrap);
      return;
    }

    setChildren(contentWrap, el("div", { className: "theme-grid" }, ...visible.map(buildCard)));

    if (hasMore) {
      setChildren(
        sentinelWrap,
        el(
          "button",
          {
            type: "button",
            className: "btn btn-sm",
            onClick: () => {
              visibleCount = Math.min(filtered.length, visibleCount + PAGE_SIZE);
              renderGrid();
            },
          },
          `Load More (${filtered.length - visible.length} remaining)`
        )
      );
    } else {
      setChildren(sentinelWrap);
    }
  }

  return {
    root,
    update(next) {
      const sortChanged = next.sortMode !== state.sortMode;
      state = { ...state, ...next };
      if (sortChanged) {
        visibleCount = PAGE_SIZE;
      }
      renderControls();
      renderGrid();
    },
    destroy() {
      if (observer) {
        observer.disconnect();
        observer = null;
      }
    },
  };
}
