#!/usr/bin/env bash
set -euo pipefail

# Builds a Universal (arm64 + x86_64) ad-hoc signed macOS .app, .dmg, .zip, and SHA256SUMS.
# Supports both native macOS hosts and Linux hosts configured via scripts/setup-darwin-cross.sh.
APP_DISPLAY="Omarchy Themes for Mac"
BIN_NAME="omarchy-themes-for-mac"
VERSION="${VERSION:-0.3.0}"
CLEAN_VER="${VERSION#v}"
HOST_OS="$(uname -s)"
APP_DIR="dist/${APP_DISPLAY}.app"
DMG_NAME="Omarchy-Themes-for-Mac-${CLEAN_VER}-universal.dmg"
ZIP_NAME="Omarchy-Themes-for-Mac-${CLEAN_VER}-universal.zip"
DMG_PATH="dist/${DMG_NAME}"
ZIP_PATH="dist/${ZIP_NAME}"
VERSION_LDFLAGS="-w -s -X git.packden.us/crueber/apple-omarchy-themes/internal/version.Version=${CLEAN_VER}"

rm -rf dist bin/omarchy-themes-for-mac-arm64 bin/omarchy-themes-for-mac-amd64 bin/omarchy-themes-for-mac-universal
mkdir -p dist bin

echo "==> Building frontend & bindings..."
if [ "${HOST_OS}" = "Darwin" ] && command -v wails3 >/dev/null 2>&1; then
  wails3 generate bindings -f '-tags production -trimpath -buildvcs=false -ldflags="-w -s"' -clean=true -ts -i
fi
(cd frontend && npm ci --no-audit --no-fund && npm run build)

echo "==> Building arm64 & amd64 binaries (CGO_ENABLED=1)..."
export CGO_ENABLED=1
export GOOS=darwin

if [ "${HOST_OS}" = "Darwin" ]; then
  export MACOSX_DEPLOYMENT_TARGET="13.0"
  export CGO_CFLAGS="-mmacosx-version-min=13.0"
  export CGO_LDFLAGS="-mmacosx-version-min=13.0"
  GOARCH=arm64 go build -tags production -trimpath -buildvcs=false -ldflags="${VERSION_LDFLAGS}" -o bin/omarchy-themes-for-mac-arm64 .
  GOARCH=amd64 go build -tags production -trimpath -buildvcs=false -ldflags="${VERSION_LDFLAGS}" -o bin/omarchy-themes-for-mac-amd64 .
else
  export CGO_CFLAGS="-w"
  export CGO_LDFLAGS=""
  CC="${DARWIN_CC_ARM64:-zcc-darwin-arm64}" GOARCH=arm64 go build -tags production -trimpath -buildvcs=false -ldflags="${VERSION_LDFLAGS}" -o bin/omarchy-themes-for-mac-arm64 .
  CC="${DARWIN_CC_AMD64:-zcc-darwin-amd64}" GOARCH=amd64 go build -tags production -trimpath -buildvcs=false -ldflags="${VERSION_LDFLAGS}" -o bin/omarchy-themes-for-mac-amd64 .
fi

if command -v lipo >/dev/null 2>&1; then
  lipo -create -output bin/omarchy-themes-for-mac-universal bin/omarchy-themes-for-mac-arm64 bin/omarchy-themes-for-mac-amd64
  lipo -info bin/omarchy-themes-for-mac-universal
else
  wails3 tool lipo -output bin/omarchy-themes-for-mac-universal -input bin/omarchy-themes-for-mac-arm64 -input bin/omarchy-themes-for-mac-amd64
  file bin/omarchy-themes-for-mac-universal
fi

echo "==> Assembling ${APP_DIR}..."
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"
cp bin/omarchy-themes-for-mac-universal "${APP_DIR}/Contents/MacOS/${BIN_NAME}"
chmod +x "${APP_DIR}/Contents/MacOS/${BIN_NAME}"
cp build/darwin/icons.icns "${APP_DIR}/Contents/Resources/icons.icns"
cp build/darwin/Info.plist "${APP_DIR}/Contents/Info.plist"

# Keep Info.plist version aligned with tag/VERSION when building releases.
python3 - "${APP_DIR}/Contents/Info.plist" "${CLEAN_VER}" <<'PY'
import plistlib, sys
path, ver = sys.argv[1], sys.argv[2]
with open(path, "rb") as fh:
    data = plistlib.load(fh)
data["CFBundleShortVersionString"] = ver
data["CFBundleVersion"] = ver
with open(path, "wb") as fh:
    plistlib.dump(data, fh)
PY

echo "==> Ad-hoc signing ${APP_DIR}..."
if [ "${HOST_OS}" = "Darwin" ]; then
  touch "${APP_DIR}"
  xattr -cr "${APP_DIR}"
  codesign --force --deep --sign - "${APP_DIR}"
  codesign --verify --deep --strict --verbose=2 "${APP_DIR}"
else
  wails3 tool sign -input "${APP_DIR}" -identity -
fi

echo "==> Creating ZIP archive ${ZIP_PATH}..."
if [ "${HOST_OS}" = "Darwin" ]; then
  ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" "${ZIP_PATH}"
else
  (cd dist && zip -r -y "${ZIP_NAME}" "${APP_DISPLAY}.app")
fi

echo "==> Creating DMG ${DMG_PATH}..."
if [ "${HOST_OS}" = "Darwin" ]; then
  STAGE="$(mktemp -d)"
  trap 'rm -rf "$STAGE"' EXIT
  cp -R "${APP_DIR}" "${STAGE}/"
  ln -s /Applications "${STAGE}/Applications"
  if [ -f build/darwin/icons.icns ]; then
    cp build/darwin/icons.icns "${STAGE}/.VolumeIcon.icns"
    if command -v SetFile >/dev/null 2>&1; then
      SetFile -a C "${STAGE}" || true
    fi
  fi

  created=0
  for attempt in 1 2 3; do
    if hdiutil create -volname "${APP_DISPLAY}" -srcfolder "${STAGE}" -fs HFS+ -format UDZO -imagekey zlib-level=9 -ov "${DMG_PATH}"; then
      created=1
      break
    fi
    echo "hdiutil attempt ${attempt} failed; retrying..." >&2
    sleep 3
  done
  [ "$created" -eq 1 ] || { echo "ERROR: hdiutil create failed after 3 attempts" >&2; exit 1; }
  hdiutil verify "${DMG_PATH}"
else
  wails3 tool package -format dmg -name "${APP_DISPLAY}" -out dist -volume-icon build/darwin/icons.icns
  mv "dist/${APP_DISPLAY}.dmg" "${DMG_PATH}"
fi

# Clean intermediate .app folder from dist/ so release upload contains only artifacts + checksums.
rm -rf "${APP_DIR}"

echo "==> Writing SHA256SUMS..."
if command -v sha256sum >/dev/null 2>&1; then
  (
    cd dist
    sha256sum "${DMG_NAME}" "${ZIP_NAME}" > SHA256SUMS
    sha256sum -c SHA256SUMS
  )
else
  (
    cd dist
    shasum -a 256 "${DMG_NAME}" "${ZIP_NAME}" > SHA256SUMS
    shasum -a 256 -c SHA256SUMS
  )
fi
ls -lh dist/
