# ADR 0002: Brand Identity — Obsidian Prism

- **Status:** Accepted
- **Date:** 2026-12-21

## Context

Omarchy Themes for Mac needs a cohesive macOS app icon, vector master mark, social preview card, and marketing site palette that feels native to macOS while expressing the idea of refracting one theme palette across wallpapers and apps.

## Decision

- **App Icon:** **Obsidian Prism** (Option #1) — a dark obsidian anodized-glass rounded squircle filled tightly by a faceted crystal prism refracting warm lamplight gold, forest moss green, and glacier cyan light.
- **Vector Master:** `assets/brand/icon.svg` (no text, legible down to 16px, clean geometry).
- **Primary App Icon:** `build/appicon.png` (1024×1024 transparent PNG, anti-aliased macOS HIG squircle mask) -> `build/darwin/icons.icns`.
- **Web Derivatives:** `site/favicon.svg`, `site/favicon.ico` (16/32/48), `site/apple-touch-icon.png` (180×180), `site/icon-512.png` (512×512 maskable).
- **Color Tokens:**
  - Obsidian background: `#101217` / `#161820`
  - Surface: `#191c24`
  - Primary text: `#f3f5fa`
  - Muted text: `#9ea7ba`
  - Warm gold accent: `#eab869`
  - Glacier cyan accent: `#6ec4c7`
  - Moss green accent: `#8ec17c`
- **Typography:** System UI (`-apple-system, BlinkMacSystemFont, "SF Pro Display", sans-serif`) for the marketing site; bundled Inter (`frontend/public/Inter-Medium.ttf`) inside the app UI; `ui-monospace` for code/paths.
- **Social Card:** `assets/social/card.svg` → `assets/social/card.png` (1200×630, <300 KB, all text ≥28px inside 940×470 safe box) and `assets/social/github-preview.png` (1280×640).
