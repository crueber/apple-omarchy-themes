#!/usr/bin/env bash
set -euo pipefail

# Builds a Universal (arm64 + x86_64) ad-hoc signed macOS .app, .dmg, .zip, and SHA256SUMS.
APP_DISPLAY="Omarchy Themes for Mac"
BIN_NAME="omarchy-themes-for-mac"
VERSION="${VERSION:-0.3.0}"
CLEAN_VER="${VERSION#v}"
APP_DIR="dist/${APP_DISPLAY}.app"
DMG_NAME="Omarchy-Themes-for-Mac-${CLEAN_VER}-universal.dmg"
ZIP_NAME="Omarchy-Themes-for-Mac-${CLEAN_VER}-universal.zip"
DMG_PATH="dist/${DMG_NAME}"
ZIP_PATH="dist/${ZIP_NAME}"

rm -rf dist bin/omarchy-themes-for-mac-arm64 bin/omarchy-themes-for-mac-amd64 bin/omarchy-themes-for-mac-universal
mkdir -p dist bin

echo "==> Building frontend & bindings..."
if command -v wails3 >/dev/null 2>&1; then
  wails3 generate bindings -f '-tags production -trimpath -buildvcs=false -ldflags="-w -s"' -clean=true -ts -i
fi
(cd frontend && npm ci --no-audit --no-fund && npm run build)

echo "==> Building arm64 & amd64 binaries (CGO_ENABLED=1)..."
export MACOSX_DEPLOYMENT_TARGET="13.0"
export CGO_CFLAGS="-mmacosx-version-min=13.0"
export CGO_LDFLAGS="-mmacosx-version-min=13.0"
export CGO_ENABLED=1
export GOOS=darwin

GOARCH=arm64 go build -tags production -trimpath -buildvcs=false -ldflags="-w -s -X git.packden.us/crueber/apple-omarchy-themes/internal/version.Version=${CLEAN_VER}" -o bin/omarchy-themes-for-mac-arm64 .
GOARCH=amd64 go build -tags production -trimpath -buildvcs=false -ldflags="-w -s -X git.packden.us/crueber/apple-omarchy-themes/internal/version.Version=${CLEAN_VER}" -o bin/omarchy-themes-for-mac-amd64 .

lipo -create -output bin/omarchy-themes-for-mac-universal bin/omarchy-themes-for-mac-arm64 bin/omarchy-themes-for-mac-amd64
lipo -info bin/omarchy-themes-for-mac-universal

echo "==> Assembling ${APP_DIR}..."
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"
cp bin/omarchy-themes-for-mac-universal "${APP_DIR}/Contents/MacOS/${BIN_NAME}"
chmod +x "${APP_DIR}/Contents/MacOS/${BIN_NAME}"
cp build/darwin/icons.icns "${APP_DIR}/Contents/Resources/icons.icns"
cp build/darwin/Info.plist "${APP_DIR}/Contents/Info.plist"

# Keep Info.plist version aligned with tag/VERSION when building releases.
/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString ${CLEAN_VER}" "${APP_DIR}/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion ${CLEAN_VER}" "${APP_DIR}/Contents/Info.plist"

echo "==> Ad-hoc signing ${APP_DIR}..."
touch "${APP_DIR}"
xattr -cr "${APP_DIR}"
codesign --force --deep --sign - "${APP_DIR}"
codesign --verify --deep --strict --verbose=2 "${APP_DIR}"

echo "==> Creating ZIP archive ${ZIP_PATH}..."
ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" "${ZIP_PATH}"

echo "==> Creating DMG ${DMG_PATH}..."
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

# Clean intermediate .app folder from dist/ so release upload contains only artifacts + checksums.
rm -rf "${APP_DIR}"

echo "==> Writing SHA256SUMS..."
(
  cd dist
  shasum -a 256 "${DMG_NAME}" "${ZIP_NAME}" > SHA256SUMS
  shasum -a 256 -c SHA256SUMS
)
ls -lh dist/
