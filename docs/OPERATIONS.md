# Operations & User Guide

## Installing on macOS

1. Download `Omarchy-Themes-for-Mac-<version>-universal.dmg` from [GitHub Releases](https://github.com/crueber/apple-omarchy-themes/releases/latest) (supports both Apple Silicon and Intel Macs running macOS 13+).
2. (Optional) Verify the checksum:
   ```bash
   shasum -a 256 -c SHA256SUMS --ignore-missing
   ```
3. Open the DMG and drag **Omarchy Themes for Mac.app** into **Applications**.

## First Launch & Gatekeeper (Self-Signed Build)

Omarchy Themes for Mac releases are **ad-hoc signed (self-signed)** and not notarized by Apple (no paid Apple Developer account yet). macOS Gatekeeper will warn on first launch — this is expected.

Choose whichever method fits your macOS version:

- **macOS 15 Sequoia / macOS 26 Tahoe (recommended):**
  1. Double-click **Omarchy Themes for Mac** in Applications once (dismiss the warning).
  2. Open **System Settings → Privacy & Security**.
  3. Scroll down and click **Open Anyway** next to Omarchy Themes for Mac, then confirm.
- **macOS 14 Sonoma:**
  1. Control-click (right-click) **Omarchy Themes for Mac.app** in Applications.
  2. Choose **Open**, then click **Open** in the confirmation dialog.
- **Terminal (any macOS version):**
  ```bash
  xattr -dr com.apple.quarantine "/Applications/Omarchy Themes for Mac.app"
  open "/Applications/Omarchy Themes for Mac.app"
  ```

## Automatic Updates

Omarchy Themes for Mac checks [GitHub Releases](https://github.com/crueber/apple-omarchy-themes/releases/latest) **once every 24 hours** when **Check Automatically (Daily)** is enabled (on by default):

- **Manual check:** Choose **Check for Updates...** from the menu-bar icon, or click **Check Now** under **Mac Adapters → Software Updates**.
- **Integrity verification:** Before replacing the app, updates must pass HTTPS download, fail-closed `SHA256SUMS` verification, strict bundle extraction (`__MACOSX/` ignored), bundle ID verification, and `codesign --verify --deep --strict` validation. If swapping or relaunching fails, the previous `.app` bundle is restored automatically.
- **Skipping a release:** Click **Skip** on the update banner to suppress daily prompts for that version; click **Reset** in **Software Updates** to re-enable prompts.
- **Read-only or dev locations:** When running directly from a mounted DMG or another non-writable folder (or outside a `.app` bundle), the app links you to GitHub Releases instead of attempting an in-place swap.

## Reverting & Uninstalling

- **Revert your Mac's look:** Open **Omarchy Themes for Mac → Mac Adapters → Revert to Original Mac State** (or select **Revert to Original Mac State** from the menu-bar icon). This removes the video overlay and restores your captured original wallpapers, Light/Dark mode, Accent/Highlight colors, and backed-up editor themes.
- **Clear cached downloads:** Use **Mac Adapters → Clear Unused** to free disk space from previously tried themes.
- **Uninstall completely:**
  1. Revert to your original Mac state and disable **Launch at Login**.
  2. Quit Omarchy Themes for Mac from the menu bar.
  3. Move `/Applications/Omarchy Themes for Mac.app` to Trash.
  4. Optionally remove app state and generated exports:
     ```bash
     rm -rf ~/Library/Application\ Support/OmarchyThemesForMac ~/.config/omarchy-themes-for-mac
     ```

## Data Locations

- App settings, active state, original snapshot, catalog cache & downloaded theme media:
  `~/Library/Application Support/OmarchyThemesForMac/`
- Universal palette exports (always refreshed on theme apply):
  `~/.config/omarchy-themes-for-mac/{palette.json,colors.sh,current.json}`

## Release & Mirror Runbook (Maintainers)

1. Ensure `main` on Forgejo (`git.packden.us/crueber/apple-omarchy-themes`) passes CI (`ci.yml`).
2. Update `CHANGELOG.md` and tag `vX.Y.Z` on Forgejo (or dispatch `publish-github.yml` with `bump=patch|minor|major`).
3. Forgejo's `.forgejo/workflows/publish-github.yml` runs `make repo-check && make product-check` and mirrors `main` + tags to `github.com/crueber/apple-omarchy-themes`.
4. On GitHub, pushing a `v*` tag triggers `.github/workflows/release.yml` (`ubuntu-latest`), which cross-compiles a Universal (`arm64` + `x86_64`) self-signed `.dmg`, `.zip`, and `SHA256SUMS` using Zig + the macOS SDK and Wails v3 pure-Go signing/DMG tools, verifies checksums, and publishes from draft.
5. `.github/workflows/pages.yml` automatically deploys `site/` to `https://crueber.github.io/apple-omarchy-themes/`.
