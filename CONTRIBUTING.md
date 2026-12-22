# Contributing to Omarchy Themes for Mac

Development happens on Forgejo (`git.packden.us/crueber/apple-omarchy-themes`). The public GitHub repository (`github.com/crueber/apple-omarchy-themes`) is a read-only mirror for releases, issues, and the documentation/marketing site.

## Code of Conduct

All participants are expected to follow [CODE_OF_CONDUCT.md](CODE_OF_CONDUCT.md).

## Prerequisites

- macOS 13+ (Apple Silicon or Intel) for full CGo/AppKit builds and live testing
- Go 1.26+
- Wails v3 (`wails3` v3.1.0): `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Node.js 20+ and npm
- Xcode Command Line Tools (`xcode-select --install`)

## Local Development & Gate

```bash
make dev      # Launch in Wails dev mode
make test     # Run Go race tests (and frontend checks on Linux)
make check    # Full gate: fmt-check, lint, test, repo-check, product-check
make package  # Build & ad-hoc sign bin/omarchy-themes-for-mac.app
make dmg      # Build Universal (arm64 + x86_64) DMG, ZIP, and SHA256SUMS
```

Every pull request must pass `make check`.

## Commit & Merge Conventions

- **Merge strategy:** Squash merge only.
- **Branches:** One focused branch per change; merge `main` in rather than rebasing shared branches.
- **Commits:** Vertical slices with concise, user-visible subject lines (no `WIP`, `fixup`, or attribution trailers).
- **Decisions:** Record architecture or branding choices in `docs/DECISIONS/`.
- **Safety:** Never commit tokens or secrets; never overwrite symlinked user dotfiles in adapter code; never introduce Screen Recording prompts.
