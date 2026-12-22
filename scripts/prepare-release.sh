#!/usr/bin/env bash
set -euo pipefail

# Bumps the version and tags HEAD when untagged (patch|minor|major|none).
BUMP="${1:-none}"
if [ "$BUMP" = "none" ]; then
  echo "bump=none; skipping tag creation"
  exit 0
fi

existing="$(git tag --points-at HEAD 'v[0-9]*.[0-9]*.[0-9]*' | head -n 1 || true)"
if [ -n "$existing" ]; then
  echo "HEAD already tagged ${existing}; skipping bump"
  exit 0
fi

latest="$(git tag --list 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | head -n 1 || true)"
if [ -z "$latest" ]; then
  next="v0.1.0"
else
  ver="${latest#v}"
  IFS='.' read -r maj min pat <<< "$ver"
  case "$BUMP" in
    major) maj=$((maj + 1)); min=0; pat=0 ;;
    minor) min=$((min + 1)); pat=0 ;;
    patch) pat=$((pat + 1)) ;;
    *) echo "ERROR: invalid bump '$BUMP'" >&2; exit 1 ;;
  esac
  next="v${maj}.${min}.${pat}"
fi

clean="${next#v}"
for plist in build/darwin/Info.plist build/darwin/Info.dev.plist; do
  if [ -f "$plist" ]; then
    python3 - "$plist" "$clean" <<'PY'
import re, sys
path, ver = sys.argv[1], sys.argv[2]
text = open(path, "r", encoding="utf-8").read()
text = re.sub(r'(<key>CFBundleShortVersionString</key>\s*<string>)[^<]+(</string>)', rf'\g<1>{ver}\g<2>', text)
text = re.sub(r'(<key>CFBundleVersion</key>\s*<string>)[^<]+(</string>)', rf'\g<1>{ver}\g<2>', text)
open(path, "w", encoding="utf-8").write(text)
PY
  fi
done

if [ -f internal/version/version.go ]; then
  python3 - internal/version/version.go "$clean" <<'PY'
import re, sys
path, ver = sys.argv[1], sys.argv[2]
text = open(path, "r", encoding="utf-8").read()
text = re.sub(r'(var\s+Version\s*=\s*")[^"]+(")', rf'\g<1>{ver}\g<2>', text)
open(path, "w", encoding="utf-8").write(text)
PY
fi

git add build/darwin/Info.plist build/darwin/Info.dev.plist internal/version/version.go
if ! git diff --cached --quiet; then
  git config user.name "crueber"
  git config user.email "crueber@users.noreply.github.com"
  git commit -m "Release ${next}"
fi
git tag -a "$next" -m "Release ${next}"
echo "Created tag ${next}"
