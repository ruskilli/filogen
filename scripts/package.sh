#!/usr/bin/env bash
# Package already-built binaries into a release archive under dist/.
#
#   scripts/package.sh <os> <arch> <version> [bindir]
#
# os: linux | windows | darwin    arch: amd64 | arm64 (darwin GUI: universal)
#   cli-<os> packages only filogen-render (docs + songs), as
#   dist/filogen-render_<version>_<os>_<arch>.{tar.gz,zip}
# bindir (default build/<os>_<arch>) must hold:
#   linux/windows: filogen[.exe] and filogen-render[.exe]
#   darwin:        filogen.app (a directory) and filogen-render
# Output: dist/filogen_<version>_<os>_<arch>.{tar.gz,zip}
# Called by .github/workflows/release.yml; also runnable locally.
set -euo pipefail

[ $# -ge 3 ] || { echo "usage: $0 <os> <arch> <version> [bindir]" >&2; exit 2; }
os=$1 arch=$2 version=$3
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bindir=${4:-$root/build/${os}_${arch}}
ID=io.github.ruskilli.filogen
prefix=filogen
case "$os" in cli-*) prefix=filogen-render ;; esac
name="${prefix}_${version}_${os#cli-}_${arch}"
dist="$root/dist"
stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
pkg="$stage/$name"
mkdir -p "$pkg" "$dist"

need() { [ -e "$bindir/$1" ] || { echo "package.sh: missing $bindir/$1" >&2; exit 1; }; }

case "$os" in
linux)
	need filogen
	need filogen-render
	install -m 755 "$bindir/filogen" "$bindir/filogen-render" "$pkg/"
	install -m 755 "$root/scripts/install-prebuilt.sh" "$pkg/install.sh"
	install -m 755 "$root/scripts/uninstall-desktop.sh" "$pkg/uninstall.sh"
	mkdir -p "$pkg/assets"
	cp -r "$root/assets/icons" "$pkg/assets/icons"
	cp "$root/assets/$ID.desktop" "$root/assets/icon.svg" "$pkg/assets/"
	ext=tar.gz
	;;
windows)
	need filogen.exe
	need filogen-render.exe
	install -m 755 "$bindir/filogen.exe" "$bindir/filogen-render.exe" "$pkg/"
	ext=zip
	;;
darwin)
	need filogen.app
	need filogen-render
	cp -R "$bindir/filogen.app" "$pkg/filogen.app"
	install -m 755 "$bindir/filogen-render" "$pkg/"
	ext=zip
	;;
cli-linux | cli-darwin)
	need filogen-render
	install -m 755 "$bindir/filogen-render" "$pkg/"
	ext=tar.gz
	[ "$os" = cli-darwin ] && ext=zip
	;;
cli-windows)
	need filogen-render.exe
	install -m 755 "$bindir/filogen-render.exe" "$pkg/"
	ext=zip
	;;
*)
	echo "package.sh: unknown os $os" >&2
	exit 2
	;;
esac

cp "$root/README.md" "$root/LICENSE" "$root/THIRD_PARTY.md" "$pkg/"
# The example songs, so users can open and edit the files directly.
cp -r "$root/songs" "$pkg/songs"
rm -f "$pkg"/songs/*.go

out="$dist/$name.$ext"
rm -f "$out"
if [ "$ext" = tar.gz ]; then
	# Fixed order and ownership; gzip -n keeps the archive reproducible.
	tar -C "$stage" --sort=name --owner=0 --group=0 --numeric-owner -cf - "$name" | gzip -n -9 >"$out"
else
	(cd "$stage" && zip -qry -X "$out" "$name")
fi
echo "$out"
