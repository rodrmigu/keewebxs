#!/usr/bin/env bash
set -euo pipefail

# Builds self-contained release .zip archives for non-Docker deployment (Linux / Raspberry Pi 2-5).
# Usage: ./scripts/package.sh [linux-amd64 | rpi-arm64 | rpi-armv7 | all]

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

TARGET="${1:-all}"
VERSION="${APP_VERSION:-$(tr -d '[:space:]' < "$ROOT_DIR/VERSION")}"
RELEASE_DIR="$ROOT_DIR/release"
mkdir -p "$RELEASE_DIR"

create_zip() {
  local src_dir="$1"
  local out_zip="$2"
  rm -f "$out_zip"
  if command -v zip >/dev/null 2>&1; then
    (cd "$src_dir" && zip -rq "$out_zip" .)
  else
    python3 - "$src_dir" "$out_zip" <<'PY'
import os, sys, zipfile
src_dir, out_zip = sys.argv[1], sys.argv[2]
with zipfile.ZipFile(out_zip, 'w', compression=zipfile.ZIP_DEFLATED) as zf:
    for root, dirs, files in os.walk(src_dir):
        dirs.sort()
        files.sort()
        for name in files:
            full = os.path.join(root, name)
            rel = os.path.relpath(full, src_dir)
            st = os.stat(full)
            info = zipfile.ZipInfo(rel)
            info.external_attr = (st.st_mode & 0xFFFF) << 16
            with open(full, 'rb') as f:
                zf.writestr(info, f.read(), compress_type=zipfile.ZIP_DEFLATED)
PY
  fi
  echo "Created: $out_zip ($(du -h "$out_zip" | cut -f1))"
}

write_install_txt() {
  local dst="$1"
  local label="$2"
  cat > "$dst/INSTALL.txt" <<EOF
KeeWebXS v${VERSION} (${label})
==================================================

Quick run (foreground):
  ./keewebxs
  # Troubleshooting flags: ./keewebxs --debug   or   ./keewebxs --no-https --debug

Install as a systemd service (auto-start on boot):
  sudo useradd --system --no-create-home --shell /usr/sbin/nologin keewebxs
  sudo mkdir -p /opt/keewebxs /var/lib/keewebxs
  sudo cp keewebxs /opt/keewebxs/keewebxs
  sudo chmod 755 /opt/keewebxs/keewebxs
  sudo chown -R keewebxs:keewebxs /opt/keewebxs /var/lib/keewebxs

  sudo cp keewebxs.service /etc/systemd/system/keewebxs.service
  sudo systemctl daemon-reload
  sudo systemctl enable --now keewebxs
  sudo systemctl status keewebxs

Open http://<device-ip>:3000 (vaults stored in /var/lib/keewebxs).
EOF
}

echo "Building frontend (v${VERSION})..."
APP_VERSION="$VERSION" npm run build

package_go() {
  local arch_label="$1"
  local goarch="$2"
  local goarm="${3:-}"
  local tmp
  tmp="$(mktemp -d)"
  trap 'rm -rf "$tmp"' RETURN

  local stage="$tmp/keewebxs"
  mkdir -p "$stage/data"
  touch "$stage/data/.gitkeep"

  echo "Compiling Go binary for ${arch_label} (GOARCH=${goarch} GOARM=${goarm:-none})..."
  CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" GOARM="$goarm" \
    go build -tags embed_dist -trimpath -ldflags="-s -w -X main.Version=${VERSION}" \
    -o "$stage/keewebxs" ./cmd/keewebxs
  chmod 755 "$stage/keewebxs"

  cp "$ROOT_DIR/deploy/keewebxs.service" "$stage/keewebxs.service"
  write_install_txt "$stage" "$arch_label"

  create_zip "$stage" "$RELEASE_DIR/keewebxs-v${VERSION}-${arch_label}.zip"
  rm -rf "$tmp"
  trap - RETURN
}

case "$TARGET" in
  linux-amd64|go-amd64)
    package_go "linux-amd64" "amd64" ""
    ;;
  rpi-arm64|go-arm64)
    package_go "rpi-arm64" "arm64" ""
    ;;
  rpi-armv7|go-armv7)
    package_go "rpi-armv7" "arm" "7"
    ;;
  all)
    package_go "linux-amd64" "amd64" ""
    package_go "rpi-arm64" "arm64" ""
    package_go "rpi-armv7" "arm" "7"
    ;;
  *)
    echo "Unknown target: $TARGET" >&2
    echo "Usage: $0 [linux-amd64 | rpi-arm64 | rpi-armv7 | all]" >&2
    exit 1
    ;;
esac
