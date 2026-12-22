#!/bin/sh
# Puts Microsoft's MSALRuntime into internal/signin/msalruntime/lib for each
# platform named, from the wheels pinned in scripts/msalruntime.txt, each
# checked against its sha256. A macOS library is signed again with the
# Developer ID named in SIGN_ID, when set, so a tender signed with the same
# ID and the hardened runtime may load it.
#
# Usage: scripts/msalruntime.sh darwin/arm64 windows/amd64 ...
set -eu
here=$(cd "$(dirname "$0")" && pwd)
out="$here/../internal/signin/msalruntime/lib"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

sha() { shasum -a 256 "$1" | awk '{print $1}'; }

for platform in "$@"; do
	line=$(grep "^$platform " "$here/msalruntime.txt") || { echo "msalruntime: no wheel pinned for $platform" >&2; exit 1; }
	set -- $line
	url=$2 want=$3 member=$4
	name="msalruntime-$(echo "$platform" | tr / -)"
	case $platform in
	darwin/*) name="$name.dylib" ;;
	windows/*) name="$name.dll" ;;
	esac
	wheel="$work/$(basename "$url")"
	curl -fsSL -o "$wheel" "$url"
	got=$(sha "$wheel")
	[ "$got" = "$want" ] || { echo "msalruntime: $url has sha256 $got, want $want" >&2; exit 1; }
	unzip -p "$wheel" "$member" > "$work/$name"
	case $platform in
	darwin/*)
		if [ -n "${SIGN_ID:-}" ]; then
			codesign --force --timestamp --sign "$SIGN_ID" "$work/$name"
		fi
		;;
	esac
	sha "$work/$name" > "$out/$name.sha256"
	gzip -9 -c "$work/$name" > "$out/$name.gz"
	echo "msalruntime: $platform $(cat "$out/$name.sha256")"
done
