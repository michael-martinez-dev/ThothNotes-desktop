#!/usr/bin/env bash
# Regenerate desktop resources from the two paths in the Android vector.
set -euo pipefail
cd "$(dirname "$0")"
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
{
    echo '<svg xmlns="http://www.w3.org/2000/svg" viewBox="15 15 78 78" width="1024" height="1024"><rect width="108" height="108" fill="black"/>'
    sed -n '/<path /,+1p' android/res/drawable/tn.xml | sed 's/android:fillColor/fill/;s/android:pathData/d/'
    echo '</svg>'
} > "$tmp/icon.svg"
inkscape "$tmp/icon.svg" --export-filename=appicon.png
mkdir -p linux
inkscape "$tmp/icon.svg" --export-width=96 --export-filename=linux/icon.png
convert appicon.png -define icon:auto-resize=256,48,32,24,16 windows/icon.ico
