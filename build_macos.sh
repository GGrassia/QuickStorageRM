#!/usr/bin/env bash
# Compila CLI e GUI su macOS e crea RMsync.app.
set -euo pipefail
cd "$(dirname "$0")"

go build -o rmsync ./cmd/rmsync
go build -o rmsync-gui ./cmd/rmsync-gui

FYNE="${FYNE:-$(go env GOPATH)/bin/fyne}"
if [ ! -x "$FYNE" ]; then
  echo "Installo fyne cli..."
  go install fyne.io/tools/cmd/fyne@latest
fi

rm -rf RMsync.app
"$FYNE" package -os darwin -name RMsync -app-id dev.rmsync.app \
  -src ./cmd/rmsync-gui -icon "$PWD/assets/icon.png" \
  -app-version 1.0.0 -release

# macOS 15+ richiede una descrizione per l'accesso alla rete locale:
# senza questa chiave l'app avviata dal Finder non riesce a raggiungere il tablet.
PLIST="RMsync.app/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Add :NSLocalNetworkUsageDescription string 'RMsync si collega al reMarkable attraverso la rete locale USB.'" "$PLIST" 2>/dev/null \
  || /usr/libexec/PlistBuddy -c "Set :NSLocalNetworkUsageDescription 'RMsync si collega al reMarkable attraverso la rete locale USB.'" "$PLIST"
/usr/libexec/PlistBuddy -c "Set :LSApplicationCategoryType public.app-category.utilities" "$PLIST" 2>/dev/null || true

codesign --force --deep --sign - RMsync.app

echo "ok: RMsync.app"
