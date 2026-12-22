# ADR 0001: Go + Wails v3 + Native CGo Objective-C Architecture

- **Status:** Accepted
- **Date:** 2026-12-21

## Context

We want a lightweight, universal macOS app that lets any Mac user browse all ~918 themes from `themes.omarchy.org`, loop 4K video wallpapers smoothly, play intro animations when the desktop comes into view, and safely adapt macOS appearance and developer apps.

## Decision

1. **Go + Wails v3 (`v3.1.0`) + Vanilla JS UI:**
   - Wails v3 provides native `SystemTray`, `dock.HideAppIcon()`/`ShowAppIcon()`, multi-window support, and Go-to-JS bindings without bundling Chromium/Electron.
   - Start headless (`ActivationPolicyAccessory`) and lazily create/`Close()` the picker `WKWebView` so idle RAM stays low while wallpapers run.
2. **Native CGo Objective-C desktop video layer (`internal/macos/`):**
   - Uses borderless desktop-level `NSWindow` overlays with `AVPlayerLooper` + `AVPlayer` (hardware-decoded via VideoToolbox).
   - Avoids Apple's private `idleassetsd`/Aerial decoy hacks, which break on macOS 26 Tahoe and cannot loop continuously or replay custom intros on demand.
3. **Bounds-only Quartz desktop reveal detection:**
   - Reads only `kCGWindowBounds`, `kCGWindowLayer`, `kCGWindowOwnerPID`, and `kCGWindowAlpha` — avoiding `kCGWindowName` and any Screen Recording permission prompt.
4. **No remote accounts / OIDC / MCP surface (baseline exception):**
   - Omarchy Themes for Mac is a local, single-user desktop utility with zero accounts, backend servers, or remote user data. Accordingly, OIDC sign-in and remote API/MCP surfaces from `REPO-BASELINE.md` §14–§15 do not apply.

## Consequences

- Must build with `CGO_ENABLED=1` on macOS (cannot use Wails' `-tags purego` for the Darwin app bundle).
- Linux CI (`ubuntu-latest` / Forgejo `docker`) runs tests and linting on pure-Go `./internal/...` packages plus the frontend build; Universal (`arm64` + `x86_64`) CGo/AppKit releases cross-compile on GitHub Actions `ubuntu-latest` using Zig + the macOS SDK and Wails v3 pure-Go signing/DMG tooling.
- Releases are distributed as Universal (`arm64` + `x86_64`) ad-hoc signed `.dmg` and `.zip` bundles until an Apple Developer ID certificate is available.
