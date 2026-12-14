#!/usr/bin/env bash
set -euo pipefail

VERSION="${1:-v0.1.0-rc.1}"
ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST_DIR="${ROOT_DIR}/dist"

rm -rf "${DIST_DIR}"
mkdir -p "${DIST_DIR}"

build_windows_zip() {
  local arch="$1"
  local stage="${DIST_DIR}/stage-windows-${arch}"
  local zip_name="BatteryPackGuide-${VERSION}-windows-${arch}.zip"

  mkdir -p "${stage}"
  GOOS=windows GOARCH="${arch}" CGO_ENABLED=0 \
    go build -trimpath \
    -ldflags="-s -w -H=windowsgui -X main.Version=${VERSION}" \
    -o "${stage}/BatteryPackGuide.exe" \
    ./cmd/battery-pack-guide

  cp "${ROOT_DIR}/README.md" "${stage}/README.md"
  cp "${ROOT_DIR}/CHANGELOG.md" "${stage}/CHANGELOG.md"
  cat > "${stage}/PORTABLE-MODE.txt" <<'EOF'
Battery Pack Builder Guide — Quick Start (Windows Offline)
==========================================================

1. Double-click BatteryPackGuide.exe to launch the offline workbench.
   - No internet connection or runtime installation is required.
   - Opens automatically in a dedicated Microsoft Edge app window (or default browser).
   - Closing the window cleanly shuts down the local loopback server after ~5 seconds.

2. Local Storage:
   - By default, builds save automatically to %LOCALAPPDATA%\BatteryPackGuide\sessions.json.
   - For 100% portable USB / folder storage, simply create an empty folder named "data"
     next to BatteryPackGuide.exe before launching.

3. Command-line options (optional):
   BatteryPackGuide.exe --port 18080 --data-dir C:\MyPacks --no-browser --no-auto-exit
EOF

  (cd "${stage}" && zip -q -r "${DIST_DIR}/${zip_name}" .)
  rm -rf "${stage}"
  echo "Built ${DIST_DIR}/${zip_name}"
}

build_linux_bin() {
  local out="${DIST_DIR}/BatteryPackGuide-${VERSION}-linux-amd64"
  GOOS=linux GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath \
    -ldflags="-s -w -X main.Version=${VERSION}" \
    -o "${out}" \
    ./cmd/battery-pack-guide
  echo "Built ${out}"
}

(
  cd "${ROOT_DIR}"
  build_windows_zip amd64
  build_windows_zip arm64
  build_linux_bin
  (cd "${DIST_DIR}" && sha256sum BatteryPackGuide-* > SHA256SUMS.txt)
)

echo "Generated ${DIST_DIR}/SHA256SUMS.txt:"
cat "${DIST_DIR}/SHA256SUMS.txt"
