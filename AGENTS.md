# AGENTS.md — Omarchy Themes for Mac

This repository follows `crueber/AI-Instructions` (`REPO-BASELINE.md`).

## Forges & Publishing

- **Canonical dev forge:** `git.packden.us/crueber/apple-omarchy-themes` (via `tea`)
- **Public release mirror:** `github.com/crueber/apple-omarchy-themes` (via `gh`, read-only to humans)
- **Publish flow:** Run `.forgejo/workflows/publish-github.yml` via `workflow_dispatch` on Forgejo. Never push feature work directly to GitHub.
- **License:** MIT (`Copyright (c) 2026 Christopher Rueber`). **CoC:** Verbatim `CODE_OF_CONDUCT.md`.

## Entry Points

Always drive workflows through `Makefile`:

- `make dev` — Wails v3 dev mode
- `make fmt` / `make fmt-check` — Go formatting
- `make lint` — `go vet` + frontend JS syntax check (`node --check`) & Vite build
- `make test` — Go `-race` tests (OS-aware: full tree on macOS, `./internal/...` on Linux)
- `make repo-check` — `scripts/check-repo.sh`
- `make product-check` — `scripts/check-product.sh`
- `make check` — full gate (`fmt-check lint test repo-check product-check`)
- `make package` — build & ad-hoc sign `bin/omarchy-themes-for-mac.app`
- `make dmg` / `make release` — build Universal macOS `.dmg`, `.zip`, and `dist/SHA256SUMS`

## Hard Invariants

1. **CGo Objective-C safety (`internal/macos/`):**
   - Keep `bridge.h` pure C (no Cocoa imports).
   - Never replace or swizzle `[NSApp delegate]`.
   - Dispatch AppKit/AVFoundation mutations on `dispatch_get_main_queue()`.
   - Guard `SMAppService` with `@available(macOS 13.0, *)`.
   - Remove `AVPlayerItemDidPlayToEndTimeNotification` and time observers before replacing players.
2. **Privacy:** Never read `kCGWindowName` or call `CGRequestScreenCaptureAccess()` / `ScreenCaptureKit`.
3. **Non-destructive adapters (`internal/adapters/`):** Always check `os.Lstat` for symlinks before modifying or removing any user file. Never break capture-once `OriginalMacState` semantics.
4. **Catalog video detection:** Never trust `backgrounds.has_video` alone; scan `installed_files` for `backgrounds/intros/*`, `backgrounds/loops/*`, and direct video files.
5. **UI / Wails v3:** Start tray-only (`ActivationPolicyAccessory`) and lazily create + `Close()` the picker `WebviewWindow` to avoid startup `WKWebView` retention. Keep `frontend/bindings/` committed so Linux CI builds cleanly without `wails3`.
6. **Secrets:** Never print, log, or commit tokens or credentials.

## Stop Conditions

Stop and ask before: changing signing/notarization or entitlements, pushing tags/releases outside requested flow, altering `LICENSE`/`CODE_OF_CONDUCT.md`, adding analytics/tracking/cookies to `site/`, or modifying `OriginalMacState` revert behavior.
