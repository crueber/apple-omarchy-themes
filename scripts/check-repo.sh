#!/usr/bin/env bash
set -euo pipefail

fail() {
  echo "ERROR: $*" >&2
  exit 1
}

required_files=(
  "README.md"
  "AGENTS.md"
  "CONTRIBUTING.md"
  "SECURITY.md"
  "CHANGELOG.md"
  "LICENSE"
  "CODE_OF_CONDUCT.md"
  "NOTICE"
  "PRODUCT-CHECKLIST.md"
  "Makefile"
  ".editorconfig"
  ".gitattributes"
  ".gitignore"
  "docs/ARCHITECTURE.md"
  "docs/OPERATIONS.md"
  "docs/DECISIONS/0001-architecture.md"
  "docs/DECISIONS/0002-brand.md"
  "assets/brand/icon.svg"
  "build/appicon.png"
  "build/darwin/icons.icns"
)

for f in "${required_files[@]}"; do
  [ -s "$f" ] || fail "missing or empty required file: $f"
done

grep -q "MIT License" LICENSE || fail "LICENSE must contain 'MIT License'"
grep -q "Christopher Rueber" LICENSE || fail "LICENSE must contain copyright holder"
grep -q "No political advocacy" CODE_OF_CONDUCT.md || grep -q "Political advocacy isn't welcome" CODE_OF_CONDUCT.md || fail "CODE_OF_CONDUCT.md missing baseline text"

# Bidirectional social card check
if [ -f assets/social/card.svg ] || [ -f assets/social/card.png ]; then
  [ -s assets/social/card.svg ] || fail "assets/social/card.png exists without assets/social/card.svg"
  [ -s assets/social/card.png ] || fail "assets/social/card.svg exists without assets/social/card.png"
  size=$(wc -c < assets/social/card.png | tr -d ' ')
  [ "$size" -le 307200 ] || fail "assets/social/card.png is ${size} bytes (max 300 KB)"
fi

# Validate workflow files across both forges
wf_count=0
for wf in .github/workflows/*.yml .forgejo/workflows/*.yml; do
  [ -e "$wf" ] || continue
  wf_count=$((wf_count + 1))
  grep -q '^jobs:' "$wf" || fail "$wf missing jobs:"
  grep -q 'runs-on:' "$wf" || fail "$wf missing runs-on:"
  grep -q 'timeout-minutes:' "$wf" || fail "$wf missing timeout-minutes:"
  grep -q 'steps:' "$wf" || fail "$wf missing steps:"
done
[ "$wf_count" -ge 2 ] || fail "expected workflow files in both .github/workflows and .forgejo/workflows"

# Check Info.plist executable matches Taskfile APP_NAME
if [ -f build/darwin/Info.plist ] && [ -f Taskfile.yml ]; then
  app_name=$(sed -n 's/^[[:space:]]*APP_NAME:[[:space:]]*"\([^"]*\)".*/\1/p' Taskfile.yml | head -n 1)
  plist_exec=$(python3 -c 'import plistlib; print(plistlib.load(open("build/darwin/Info.plist","rb"))["CFBundleExecutable"])')
  [ "$app_name" = "$plist_exec" ] || fail "Info.plist CFBundleExecutable ($plist_exec) != Taskfile APP_NAME ($app_name)"
fi

# Prevent stale pre-rename strings from slipping back in
if grep -rnI -E 'Omarchy Mac|omarchy-mac|OmarchyMac|omarchy_mac|Omarchy-Mac|OMARCHY_MAC' \
  --exclude-dir=.git --exclude-dir=node_modules --exclude-dir=bin --exclude-dir=dist --exclude-dir=.task --exclude-dir=bindings \
  --exclude=CHANGELOG.md --exclude=check-repo.sh . | grep -v '^./site/changelog/index.html:' >/dev/null 2>&1; then
  fail "stale 'Omarchy Mac' reference detected outside CHANGELOG.md"
fi

# Lightweight secret-pattern scan across tracked-style source files
if grep -rnE '(ghp_[A-Za-z0-9]{30,}|github_pat_[A-Za-z0-9_]{30,}|AKIA[0-9A-Z]{16}|-----BEGIN (RSA|OPENSSH|EC) PRIVATE KEY-----)' \
  --exclude-dir=.git --exclude-dir=node_modules --exclude-dir=bin --exclude-dir=dist --exclude-dir=.task . >/dev/null 2>&1; then
  fail "potential secret detected in repository"
fi

# Verify relative links inside README.md exist
python3 - <<'PY'
import os, re, sys
with open("README.md", "r", encoding="utf-8") as fh:
    text = fh.read()
missing = []
for m in re.finditer(r'(?:!\[[^\]]*\]|\[[^\]]+\])\(([^)]+)\)|src="([^"]+)"', text):
    target = (m.group(1) or m.group(2)).strip()
    if not target or target.startswith(("http://", "https://", "#", "mailto:")):
        continue
    target = target.split("#", 1)[0].split("?", 1)[0]
    if target and not os.path.exists(target):
        missing.append(target)
if missing:
    print("ERROR: broken local link(s) in README.md:", ", ".join(missing), file=sys.stderr)
    sys.exit(1)
PY

echo "repo-check OK (${wf_count} workflows verified)"
