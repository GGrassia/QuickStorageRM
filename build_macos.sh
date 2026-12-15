#!/usr/bin/env bash
# Compila CLI e GUI su macOS e crea QuickStorageRM.app.
set -euo pipefail
cd "$(dirname "$0")"

go build -o quickstoragerm ./cmd/quickstoragerm
go build -o quickstoragerm-gui ./cmd/quickstoragerm-gui

FYNE="${FYNE:-$(go env GOPATH)/bin/fyne}"
if [ ! -x "$FYNE" ]; then
  echo "Installo fyne cli..."
  go install fyne.io/tools/cmd/fyne@latest
fi

rm -rf QuickStorageRM.app
"$FYNE" package -os darwin -name QuickStorageRM -app-id com.ggrassia.quickstoragerm \
  -src ./cmd/quickstoragerm-gui -icon "$PWD/assets/icon.png" \
  -app-version 1.1.0 -release

# macOS 15+ richiede una descrizione per l'accesso alla rete locale:
# senza questa chiave l'app avviata dal Finder non riesce a raggiungere il tablet.
PLIST="QuickStorageRM.app/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Add :NSLocalNetworkUsageDescription string 'QuickStorageRM si collega al reMarkable attraverso la rete locale USB.'" "$PLIST" 2>/dev/null \
  || /usr/libexec/PlistBuddy -c "Set :NSLocalNetworkUsageDescription 'QuickStorageRM si collega al reMarkable attraverso la rete locale USB.'" "$PLIST"
/usr/libexec/PlistBuddy -c "Set :LSApplicationCategoryType public.app-category.utilities" "$PLIST" 2>/dev/null || true

codesign --force --deep --sign - QuickStorageRM.app

echo "ok: QuickStorageRM.app"
