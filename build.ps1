# Compila CLI e GUI su Windows. La GUI (Fyne) richiede CGO: usiamo zig come compilatore C.
$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "1"
$env:CC  = "zig cc -target x86_64-windows-gnu"
$env:CXX = "zig c++ -target x86_64-windows-gnu"
Set-Location $PSScriptRoot
go build -o quickstoragerm.exe ./cmd/quickstoragerm
go build -ldflags "-H=windowsgui" -o quickstoragerm-gui.exe ./cmd/quickstoragerm-gui
Write-Host "ok: quickstoragerm.exe, quickstoragerm-gui.exe"
