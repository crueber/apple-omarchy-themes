# Changelog

All notable user-visible changes to Omarchy Themes for Mac are documented in this file.

## [Unreleased]

## [0.3.3] - 2026-12-22

### Fixed
- Fixed theme download size (`backgrounds.total_bytes`) and per-scene **Cached** badges (`still_downloaded` / `intro_downloaded` / `loop_downloaded`) in the theme detail drawer.
- Hardened async drawer refreshes against mid-request theme switches, kept the **Revert** button synced when reverting from the menu-bar tray, optional-chained nullable catalog responses, and added error handlers on scene/link actions.
- Polished marketing site showcase tab vertical alignment and removed stale config/doc version strings and Dependabot config from the read-only GitHub mirror.

## [0.3.2] - 2026-12-22

### Fixed
- Fixed `ApplyTheme` in the Vanilla JS UI passing positional arguments instead of an `ApplyThemeRequest` object, restoring theme application and properly unpacking `active` and `adapter_results`.
- Added zero-dependency `frontend/check-bindings.mjs` to `npm run lint` to verify all imported Wails bindings and argument counts against `omarchyservice.js`.

## [0.3.1] - 2026-12-22

### Changed
- Rebuilt the picker frontend in zero-framework **Vanilla JavaScript** (ES modules + Vite, plain JS Wails bindings), removing React, ReactDOM, `@vitejs/plugin-react`, and TypeScript with full visual and functional parity (61% smaller JS bundle).
- Replaced the legacy diamond mark in the window titlebar header with the **Obsidian Prism** app icon.

## [0.3.0] - 2026-12-22

### Added
- Daily automatic update checker via GitHub Releases (`internal/updater` & `internal/version`) with persisted 24-hour wall-clock scheduling, fail-closed `SHA256SUMS` verification, strict single-`.app` zip extraction (`__MACOSX/`-safe), `codesign --verify --deep --strict` validation, and detached swap/rollback helper.
- Menu-bar **Check for Updates...** / **Update Available** item, in-app update banner with live download progress and **Install & Restart** / **Skip** / **Later** controls, and a **Software Updates** card in **Mac Adapters** with daily auto-check toggle, last-checked timestamp, and **Check Now**.

## [0.2.0] - 2026-12-22

### Changed
- Renamed application from **Omarchy Mac** to **Omarchy Themes for Mac** across the macOS app bundle (`Omarchy Themes for Mac.app`), executable (`omarchy-themes-for-mac`), bundle identifier (`us.packden.omarchy-themes-for-mac`), release artifacts (`Omarchy-Themes-for-Mac-0.2.0-universal.dmg` / `.zip`), Application Support folder (`~/Library/Application Support/OmarchyThemesForMac`), universal exports (`~/.config/omarchy-themes-for-mac/`), adapter theme/profile identifiers, UI, social preview card, screenshots, marketing site, documentation, and CI/release workflows.
- Repository URLs (`apple-omarchy-themes`) and Go module path remain unchanged.

## [0.1.0] - 2026-12-21

### Added
- Browse ~918 community themes from `themes.omarchy.org` with SHA-256 cached catalog loading and offline fallback.
- Filter by search query, animation type (`Intro`, `Loop`, `Video`), light/dark mode, hue, and curated collections.
- Default **Recently Updated** sort order persisted across launches (in both app settings and UI storage).
- Native, SIP-safe animated desktop wallpapers (`NSWindow` + `AVFoundation` 3-layer zero-flash poster → loop → intro stack) with hardware decoding.
- Intro video replay triggers for theme/scene switch, screen unlock, wake from sleep, session switch, optional Space switch, and bounds-only **Desktop Comes Into View** detection (zero Screen Recording prompts).
- Auto-pause controls for fullscreen occlusion, Low Power Mode, and battery power, plus desktop layer placement toggle.
- Non-destructive, opt-in adapters for macOS Light/Dark Mode (SkyLight with AppleScript fallback), macOS Accent & Highlight colors, Ghostty, iTerm2 Dynamic Profiles, Alacritty, Kitty, WezTerm, VS Code, Cursor, Zed, Neovim, btop, tmux, Obsidian, Starship, JankyBorders, SketchyBar, universal palette exports (`~/.config/omarchy-mac/`), and custom executable hooks.
- Symlink-safe config writes (`os.Lstat`), comment-preserving JSONC updater for VS Code/Cursor, and one-click **Revert to Original Mac State**.
- Lightweight menu-bar app (`ActivationPolicyAccessory`, `--background` flag, lazy `WKWebView` picker window) with Launch at Login (`SMAppService`).
- Universal macOS (`arm64` + `x86_64`) ad-hoc signed `.dmg` and `.zip` release packaging with `SHA256SUMS`.
- Static marketing and support site published to GitHub Pages (`site/`).
