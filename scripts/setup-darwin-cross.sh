#!/usr/bin/env bash
set -euo pipefail

# Sets up Zig + macOS SDK wrappers for cross-compiling Darwin CGo/Objective-C
# universal binaries from a Linux host (no macOS runner required).
ZIG_VERSION="${ZIG_VERSION:-0.14.0}"
MACOS_SDK_VERSION="${MACOS_SDK_VERSION:-14.5}"
DARWIN_CROSS_DIR="${DARWIN_CROSS_DIR:-$HOME/.cache/darwin-cross}"

UNAME_M="$(uname -m)"
case "$UNAME_M" in
  x86_64|amd64) ZIG_ARCH="x86_64" ;;
  aarch64|arm64) ZIG_ARCH="aarch64" ;;
  *)
    echo "ERROR: unsupported Linux host architecture: ${UNAME_M}" >&2
    exit 1
    ;;
esac

ZIG_DIR="${DARWIN_CROSS_DIR}/zig-${ZIG_VERSION}"
ZIG_BIN="${ZIG_DIR}/zig"
SDK_DIR="${DARWIN_CROSS_DIR}/MacOSX${MACOS_SDK_VERSION}.sdk"
BIN_DIR="${DARWIN_CROSS_DIR}/bin"

mkdir -p "${DARWIN_CROSS_DIR}" "${BIN_DIR}"

if [ ! -x "${ZIG_BIN}" ]; then
  ZIG_FILE="zig-linux-${ZIG_ARCH}-${ZIG_VERSION}.tar.xz"
  ZIG_TMP="$(mktemp -d)"
  trap 'rm -rf "$ZIG_TMP"' EXIT
  echo "==> Downloading Zig ${ZIG_VERSION} (${ZIG_ARCH})..."
  curl -fsSL "https://ziglang.org/download/${ZIG_VERSION}/${ZIG_FILE}" -o "${ZIG_TMP}/${ZIG_FILE}"
  EXPECTED="$(curl -fsSL "https://ziglang.org/download/index.json" | python3 -c 'import json, sys; d = json.load(sys.stdin); print(d[sys.argv[1]][sys.argv[2] + "-linux"]["shasum"])' "${ZIG_VERSION}" "${ZIG_ARCH}")"
  echo "${EXPECTED}  ${ZIG_TMP}/${ZIG_FILE}" | sha256sum -c -
  rm -rf "${ZIG_DIR}"
  mkdir -p "${ZIG_DIR}"
  tar -xJf "${ZIG_TMP}/${ZIG_FILE}" --strip-components=1 -C "${ZIG_DIR}"
  rm -rf "${ZIG_TMP}"
  trap - EXIT
fi

if [ ! -f "${SDK_DIR}/SDKSettings.json" ]; then
  SDK_TMP="$(mktemp -d)"
  trap 'rm -rf "$SDK_TMP"' EXIT
  echo "==> Downloading macOS SDK ${MACOS_SDK_VERSION}..."
  curl -fsSL "https://github.com/joseluisq/macosx-sdks/releases/download/${MACOS_SDK_VERSION}/MacOSX${MACOS_SDK_VERSION}.sdk.tar.xz" -o "${SDK_TMP}/sdk.tar.xz"
  rm -rf "${SDK_DIR}"
  mkdir -p "${SDK_DIR}"
  tar -xJf "${SDK_TMP}/sdk.tar.xz" --strip-components=1 -C "${SDK_DIR}"
  rm -rf "${SDK_TMP}"
  trap - EXIT
fi

write_wrapper() {
  local wrapper_path="$1"
  local zig_target="$2"
  cat > "${wrapper_path}" <<EOF
#!/usr/bin/env bash
set -euo pipefail
args=()
skip_next=0
for arg in "\$@"; do
  if [ "\$skip_next" -eq 1 ]; then
    skip_next=0
    continue
  fi
  case "\$arg" in
    -target) skip_next=1 ;;
    -mmacosx-version-min=*) ;;
    *) args+=("\$arg") ;;
  esac
done
exec "${ZIG_BIN}" cc -fno-sanitize=all -target "${zig_target}" \\
  -isysroot "${SDK_DIR}" \\
  -I"${SDK_DIR}/usr/include" \\
  -L"${SDK_DIR}/usr/lib" \\
  -F"${SDK_DIR}/System/Library/Frameworks" \\
  -w "\${args[@]}"
EOF
  chmod +x "${wrapper_path}"
}

write_wrapper "${BIN_DIR}/zcc-darwin-arm64" "aarch64-macos.13.0-none"
write_wrapper "${BIN_DIR}/zcc-darwin-amd64" "x86_64-macos.13.0-none"

if [ -n "${GITHUB_PATH:-}" ]; then
  echo "${BIN_DIR}" >> "${GITHUB_PATH}"
fi

echo "==> Darwin cross-compile toolchain ready:"
echo "    Zig: $("${ZIG_BIN}" version) (${ZIG_BIN})"
echo "    SDK: ${SDK_DIR}"
echo "    Wrappers: ${BIN_DIR}/zcc-darwin-arm64, ${BIN_DIR}/zcc-darwin-amd64"
