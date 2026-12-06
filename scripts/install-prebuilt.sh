#!/usr/bin/env bash
# Install the prebuilt filogen from an extracted release archive for the
# current user (no sudo, no Go toolchain): binaries in ~/.local/bin, icons in
# the hicolor theme, a .desktop launcher. Packaged as install.sh.
# Runtime libraries (libgl1, libasound2, libxkbcommon, ...) must be installed
# by the system; see README.md.
set -euo pipefail

ID=io.github.ruskilli.filogen
root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
data="${XDG_DATA_HOME:-$HOME/.local/share}"
bin="$HOME/.local/bin"

[ -x "$root/filogen" ] || { echo "install.sh: $root/filogen not found; run this from the extracted archive" >&2; exit 1; }

mkdir -p "$bin" "$data/applications"
install -m 755 "$root/filogen" "$bin/filogen"
if [ -x "$root/filogen-render" ]; then
	install -m 755 "$root/filogen-render" "$bin/filogen-render"
fi

for dir in "$root"/assets/icons/hicolor/*/apps; do
	size="$(basename "$(dirname "$dir")")"
	mkdir -p "$data/icons/hicolor/$size/apps"
	cp "$dir/$ID.png" "$data/icons/hicolor/$size/apps/$ID.png"
done

# Exec= must resolve even when ~/.local/bin is not on the desktop's PATH.
sed "s|^Exec=.*|Exec=$bin/filogen|" "$root/assets/$ID.desktop" >"$data/applications/$ID.desktop"

if command -v gtk-update-icon-cache >/dev/null; then
	gtk-update-icon-cache -f -t "$data/icons/hicolor" || true
fi
if command -v update-desktop-database >/dev/null; then
	update-desktop-database "$data/applications" || true
fi

echo "Installed $bin/filogen, $bin/filogen-render, icons and $ID.desktop under $data"
case ":$PATH:" in
*":$bin:"*) ;;
*) echo "Note: $bin is not on your PATH." ;;
esac
