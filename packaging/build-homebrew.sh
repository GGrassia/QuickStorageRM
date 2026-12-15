#!/usr/bin/env bash
# Crea dist/QuickStorageRM.app dai sorgenti, per il preflight del cask Homebrew.
# Uso: packaging/build-homebrew.sh GO
# Tutti i file temporanei e le cache restano in build/homebrew
# (il sandbox del cask permette di scrivere solo nello staged tree).
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
project="$(dirname "$here")"
go_bin="${1:-go}"

if /usr/bin/pgrep -x quickstoragerm-gui >/dev/null 2>&1; then
  echo "QuickStorageRM.app è in esecuzione. Chiudila (Cmd-Q) e riprova." >&2
  exit 1
fi

base="$project/build/homebrew"
rm -rf "$base"
mkdir -p "$base/home" "$base/tmp" "$base/cache" "$base/gopath" "$base/gomodcache"
export HOME="$base/home"
export TMPDIR="$base/tmp"
export XDG_CACHE_HOME="$base/cache"
export GOCACHE="$base/cache/go-build"
export GOPATH="$base/gopath"
export GOMODCACHE="$base/gomodcache"
export GOTOOLCHAIN=local
export PATH="$(dirname "$go_bin"):$PATH"

# fyne CLI in un GOPATH temporaneo (versione fissata per build riproducibili).
"$go_bin" install fyne.io/tools/cmd/fyne@v1.7.5
export FYNE="$GOPATH/bin/fyne"

"$project/build_macos.sh"

rm -rf "$project/dist"
mkdir -p "$project/dist"
mv "$project/QuickStorageRM.app" "$project/dist/QuickStorageRM.app"
rm -f "$project/quickstoragerm" "$project/quickstoragerm-gui"
rm -rf "$base"
rmdir "$project/build" 2>/dev/null || true
