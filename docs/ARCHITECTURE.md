# Architecture

Omarchy Themes for Mac is a single-binary macOS desktop utility built with **Go**, **Wails v3**, **React + TypeScript**, and native **Objective-C** (`AppKit`, `AVFoundation`, `CoreGraphics`, `ServiceManagement`) compiled via CGo.

## System Overview

```text
React/TS UI (WKWebView, lazy-loaded & closed on dismiss)
        │  Wails v3 typed bindings + events
        ▼
internal/service (OmarchyService)
   ├── internal/catalog   ──► cdn.themes.omarchy.org/v1/catalog.json (SHA-256 cached)
   │                      ──► raw.githubusercontent.com/<owner>/<repo>/<commit>/...
   ├── internal/palette   ──► colors.toml / alacritty.toml → 25-key Palette + OKLab Mac Accent
   ├── internal/state     ──► ~/Library/Application Support/OmarchyThemesForMac/{settings,active,original_mac_state}.json
   ├── internal/adapters  ──► macOS appearance/accent + non-destructive app theme files
   └── internal/macos     ──► CGo Objective-C engine (AppKit + AVFoundation + Quartz)
```

## Key Design Choices

### 1. Tray-Only Startup & Lazy WebView Lifecycle
Omarchy Themes for Mac runs as an `ActivationPolicyAccessory` menu-bar app. Launching with `--background` starts zero `WKWebView` instances so idle memory stays minimal. Opening the picker shows the Dock icon and creates a `WebviewWindow`; closing the picker truly destroys the window (freeing `WKWebView` memory) while the video wallpaper engine continues running in the native Objective-C layer.

### 2. Zero-Flash 3-Layer Desktop Video Stack (`internal/macos/wallpaper_manager.m`)
One borderless, click-through `NSWindow` is placed per `NSScreen` at `CGWindowLevelForKey(kCGDesktopIconWindowLevelKey) - 1` (or `kCGDesktopWindowLevelKey` when placed behind desktop widgets), using `CanJoinAllSpaces | Stationary | IgnoresCycle | FullScreenNone`.
- Bottom layer: `CALayer` static poster image (also synced to `NSWorkspace.setDesktopImageURL` for Lock Screen and Space thumbnails).
- Middle layer: shared `AVQueuePlayer` + `AVPlayerLooper` (hardware-decoded via VideoToolbox).
- Top layer: shared `AVPlayer` intro video that fades cleanly into the loop or settles onto the poster using a generation-guarded boundary time observer + end-of-item fallback.

### 3. Privacy-First Desktop Reveal Heuristic (`internal/macos/desktop_monitor.m`)
Hard triggers use public/standard macOS notifications (`screensDidWake`, `com.apple.screenIsUnlocked`, `sessionDidBecomeActive`, `activeSpaceDidChange`). The optional "Desktop Comes Into View" trigger uses an event-driven 24×16 grid coverage calculation over `CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements])`, reading **only** bounds, layer, alpha, and owner PID — never `kCGWindowName` and never requesting Screen Recording permission.

### 4. Local Media Middleware (`main.go`)
`raw.githubusercontent.com` serves `.mp4` files as `application/octet-stream`. All preview videos/images inside the Theme Detail Drawer are served from local disk through `/local-media/<slug>/<commit>/<relpath>` with strict path-traversal rejection and explicit MIME types + HTTP range requests via `http.ServeContent`.

### 5. Trust Boundaries & Non-Sandboxed Rationale
Writing optional theme files into `~/.config/`, `~/Library/Application Support/`, and user-selected Obsidian vaults requires a non-sandboxed macOS binary. Every adapter checks `os.Lstat` and refuses to overwrite or delete symlinked dotfiles. `OriginalMacState` is captured once before the first apply so reverting restores pre-Omarchy wallpapers, Light/Dark mode, Accent/Highlight colors, and editor themes.
