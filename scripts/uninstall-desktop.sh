#!/usr/bin/env bash
# Remove what scripts/install-desktop.sh installed.
set -euo pipefail

ID=io.github.ruskilli.filogen
data="${XDG_DATA_HOME:-$HOME/.local/share}"

rm -f "$HOME/.local/bin/filogen" "$HOME/.local/bin/filogen-render" "$data/applications/$ID.desktop"
for f in "$data"/icons/hicolor/*/apps/$ID.png; do
	[ -e "$f" ] && rm -f "$f"
done

if command -v gtk-update-icon-cache >/dev/null && [ -f "$data/icons/hicolor/index.theme" ]; then
	gtk-update-icon-cache -f -t "$data/icons/hicolor" || true
fi
if command -v update-desktop-database >/dev/null; then
	update-desktop-database "$data/applications" || true
fi

echo "Removed filogen desktop integration."
