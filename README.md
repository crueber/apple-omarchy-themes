<div align="center">
  <img src="assets/social/card.png" alt="Omarchy Themes for Mac — Omarchy themes, native on Mac." width="100%" />

  <h1>Omarchy Themes for Mac</h1>

  <p><strong>Omarchy themes, native on Mac.</strong></p>

  <p>
    <a href="https://github.com/crueber/apple-omarchy-themes/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/crueber/apple-omarchy-themes/ci.yml?branch=main&label=CI" alt="CI status" /></a>
    <a href="https://github.com/crueber/apple-omarchy-themes/releases/latest"><img src="https://img.shields.io/github/v/release/crueber/apple-omarchy-themes?label=Release" alt="Latest release" /></a>
    <a href="https://crueber.github.io/apple-omarchy-themes/"><img src="https://img.shields.io/badge/Website-Omarchy%20Themes%20for%20Mac-eab869" alt="Marketing website" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-6ec4c7" alt="MIT License" /></a>
    <img src="https://img.shields.io/badge/macOS-13%2B%20Universal-333844" alt="macOS 13 or later Universal" />
  </p>

  <p>
    <a href="https://github.com/crueber/apple-omarchy-themes/releases/latest"><strong>Download for Mac</strong></a> ·
    <a href="https://crueber.github.io/apple-omarchy-themes/">Website</a> ·
    <a href="#first-launch-self-signed-build">Gatekeeper Guide</a> ·
    <a href="#for-developers">For Developers</a>
  </p>
</div>

Omarchy has over **900 community-crafted themes** — including more than **240 animated wallpapers** with smooth ambient loops and intro reveal videos — but until now they were built only for Linux. **Omarchy Themes for Mac** brings the entire [themes.omarchy.org](https://themes.omarchy.org) catalog to macOS in a lightweight menu-bar app, letting you browse, preview, and try themes on your Mac with zero risk to your existing setup.

<p align="center">
  <img src="assets/screenshots/explore.webp" alt="Omarchy Themes for Mac theme browser showing community themes with Video badges, palette swatches, search bar, hue dots, and Recently Updated sorting" width="100%" />
</p>

## Why You'll Love It

- **900+ live themes in one place** — Search and filter the full [themes.omarchy.org](https://themes.omarchy.org) catalog by mood, dark/light mode, color hue, or animation type. Defaults to **Recently Updated** and remembers your preferred sort order.
- **Living wallpapers that greet you** — Plays smooth hardware-decoded video loops and intro animations when you switch themes, wake your Mac, unlock the screen, or clear your desktop windows. Always keeps the matching still wallpaper synced underneath.
- **Easy on your battery** — Hardware-decoded via Apple Silicon/Intel `AVFoundation` and automatically pauses when locked, asleep, covered by a fullscreen app, in Low Power Mode, or optionally on battery.
- **Private by design** — Desktop reveal detection reads only window bounds and layers — never window titles, never pixels, and **never triggers a Screen Recording prompt**.
- **Optional Mac & app styling** — Match macOS Light/Dark mode, Accent & Highlight colors, and popular apps (Ghostty, iTerm2, Alacritty, Kitty, WezTerm, VS Code, Cursor, Zed, Neovim, btop, tmux, Obsidian, Starship, JankyBorders, SketchyBar). Symlinked dotfiles are never overwritten.
- **Try without worry** — Captures your original Mac setup before the first theme apply so **Revert to Original Mac State** puts your wallpapers, appearance, and backed-up editor themes right back where they were.
- **Stay up to date automatically** — Checks GitHub Releases once a day, verifies `SHA256SUMS` and the macOS bundle signature before installing, and lets you skip or check manually anytime from the menu bar or **Mac Adapters → Software Updates**.

## Quick Start

1. Download **`Omarchy-Themes-for-Mac-0.3.0-universal.dmg`** from [GitHub Releases](https://github.com/crueber/apple-omarchy-themes/releases/latest) (works on both Apple Silicon and Intel Macs, macOS 13+).
2. Open the DMG and drag **Omarchy Themes for Mac** into **Applications**.
3. Pick any theme from the **Explore** tab and click **Apply**.

### First launch (self-signed build)

> [!NOTE]
> Omarchy Themes for Mac is currently **ad-hoc signed (self-signed)** and not notarized by Apple because I don't hold a paid Apple Developer account yet. macOS Gatekeeper will warn the first time you open it — this is expected for indie open-source builds.

- **macOS 15 Sequoia / macOS 26 Tahoe:** Double-click **Omarchy Themes for Mac** once, then open **System Settings → Privacy & Security**, scroll down, and click **Open Anyway**.
- **macOS 14 Sonoma:** Right-click (Control-click) **Omarchy Themes for Mac.app** in Applications → **Open** → **Open**.
- **Terminal (any macOS):**
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Omarchy Themes for Mac.app"
  open "/Applications/Omarchy Themes for Mac.app"
  ```

See [docs/OPERATIONS.md](docs/OPERATIONS.md) for checksum verification, menu-bar background launch (`--background`), reverting, and uninstalling.

<p align="center">
  <a href="https://github.com/crueber/apple-omarchy-themes/releases/latest"><strong>Download Omarchy Themes for Mac →</strong></a>
</p>

---

## For developers

Development happens on Forgejo (`git.packden.us/crueber/apple-omarchy-themes`). This public GitHub repository is a read-only mirror for releases, issues, and the [GitHub Pages site](https://crueber.github.io/apple-omarchy-themes/).

### Prerequisites

- macOS 13+ (Apple Silicon or Intel) for native CGo/AppKit builds
- Go 1.26+
- Wails v3 (`wails3` v3.1.0): `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Node.js 20+ and npm
- Xcode Command Line Tools (`xcode-select --install`)

### Common Commands

```bash
make dev      # Launch in Wails v3 dev mode
make test     # Run Go -race tests (OS-aware)
make check    # Full gate: fmt-check, lint, test, repo-check, product-check
make package  # Build & ad-hoc sign bin/omarchy-themes-for-mac.app
make dmg      # Build Universal arm64 + x86_64 DMG, ZIP, and dist/SHA256SUMS
```

### Repository Layout

```text
main.go                  Wails v3 tray-only shell, lazy picker window, /local-media/ middleware
internal/catalog/        themes.omarchy.org CDN client, scene parser, pinned-commit downloader
internal/palette/        colors.toml / alacritty.toml resolver & OKLab macOS Accent matcher
internal/macos/          CGo Objective-C engine (AVFoundation, Quartz coverage, SkyLight, SMAppService)
internal/adapters/       Symlink-safe macOS system & developer app adapters + revert logic
internal/state/          Settings, active state, and capture-once OriginalMacState store
internal/updater/        Daily GitHub Releases checker, SHA-256 verifier, zip extractor & swap helper
internal/version/        Single-source app version (injected via ldflags on release builds)
internal/service/        Wails-bound OmarchyService API
frontend/                React + TypeScript + Vite picker UI (committed Wails bindings)
site/                    Zero-framework static marketing site for GitHub Pages
```

### Documentation & Policies

- [Architecture](docs/ARCHITECTURE.md) · [Operations & Gatekeeper Runbook](docs/OPERATIONS.md)
- [ADR 0001: Architecture](docs/DECISIONS/0001-architecture.md) · [ADR 0002: Brand](docs/DECISIONS/0002-brand.md)
- [Contributing](CONTRIBUTING.md) · [Security Policy](SECURITY.md) · [Code of Conduct](CODE_OF_CONDUCT.md)
- [Changelog](CHANGELOG.md) · [Third-Party Notices](NOTICE) · [MIT License](LICENSE)
