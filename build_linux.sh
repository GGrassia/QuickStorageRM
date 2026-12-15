#!/usr/bin/env bash
# Compila CLI e GUI su Linux (anche WSL) e crea QuickStorageRM-<arch>.AppImage.
# Dipendenze (Ubuntu/Debian/WSL):
#   sudo apt update && sudo apt install -y gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols curl
# Serve Go >= 1.22 nel PATH.
set -euo pipefail
cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "errore: Go non trovato nel PATH (serve Go >= 1.22)" >&2
  exit 1
fi
if ! command -v gcc >/dev/null 2>&1; then
  echo "errore: gcc non trovato. Installa: sudo apt install gcc libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev wayland-protocols" >&2
  exit 1
fi

ARCH="$(uname -m)"
case "$ARCH" in
  x86_64|aarch64) ;;
  *) echo "architettura non supportata: $ARCH" >&2; exit 1 ;;
esac

go build -o quickstoragerm ./cmd/quickstoragerm
go build -o quickstoragerm-gui ./cmd/quickstoragerm-gui

rm -rf AppDir
mkdir -p AppDir/usr/bin
cp quickstoragerm-gui AppDir/usr/bin/quickstoragerm-gui
cp quickstoragerm AppDir/usr/bin/quickstoragerm
cp assets/icon.png AppDir/quickstoragerm.png
cp assets/icon.png AppDir/.DirIcon

cat > AppDir/quickstoragerm.desktop <<'EOF'
[Desktop Entry]
Type=Application
Name=QuickStorageRM
Comment=Trasferisci file da e verso il reMarkable via USB
Exec=quickstoragerm-gui
Icon=quickstoragerm
Categories=Utility;
Terminal=false
EOF

cat > AppDir/AppRun <<'EOF'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/quickstoragerm-gui" "$@"
EOF
chmod +x AppDir/AppRun

TOOLS=".tools"
TOOL="$TOOLS/appimagetool-$ARCH.AppImage"
if [ ! -x "$TOOL" ]; then
  mkdir -p "$TOOLS"
  echo "Scarico appimagetool ($ARCH)..."
  curl -fL -o "$TOOL" "https://github.com/AppImage/appimagetool/releases/download/continuous/appimagetool-$ARCH.AppImage"
  chmod +x "$TOOL"
fi
rm -rf "$TOOLS/squashfs-root"
(cd "$TOOLS" && "./appimagetool-$ARCH.AppImage" --appimage-extract >/dev/null)

OUT="QuickStorageRM-$ARCH.AppImage"
rm -f "$OUT"
ARCH="$ARCH" "$TOOLS/squashfs-root/AppRun" AppDir "$OUT"
chmod +x "$OUT"
echo "ok: $OUT"
