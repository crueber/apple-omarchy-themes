# Security Policy

## Reporting a Vulnerability

If you discover a security vulnerability in Omarchy Themes for Mac, please report it privately via **GitHub Security Advisories** (`https://github.com/crueber/apple-omarchy-themes/security/advisories/new`) or by opening a private contact with `@crueber`.

Please do **not** open public issues for unpatched vulnerabilities.

- **Initial acknowledgement:** within 5 business days
- **Supported versions:** latest tagged release (`v0.2.x`) and `main`

## Scope & Security Model

Omarchy Themes for Mac is a local, non-sandboxed macOS desktop utility. Key security boundaries:

- **Filesystem writes:** App adapters write only dedicated generated theme files under `~/.config/`, `~/Library/Application Support/`, and user-selected Obsidian vault or hook paths. Every existing config file is checked with `os.Lstat`; symlinked files are never overwritten or deleted.
- **No Screen Recording / No Window Titles:** Desktop coverage detection reads only `kCGWindowBounds`, `kCGWindowLayer`, `kCGWindowOwnerPID`, and `kCGWindowAlpha` from `CGWindowListCopyWindowInfo`. It never requests Screen Recording access or reads `kCGWindowName`.
- **Network requests:** Only fetches the public `cdn.themes.omarchy.org` catalog and pinned-commit assets from `raw.githubusercontent.com`. Downloads use strict path-traversal rejection and atomic rename.
- **Local media server:** The internal `/local-media/...` handler strictly confines reads under `~/Library/Application Support/OmarchyThemesForMac/themes/`.
- **Signing status:** Releases are currently **ad-hoc signed (self-signed)** without Apple notarization. Always verify downloads against `SHA256SUMS` published on the GitHub Release page.
