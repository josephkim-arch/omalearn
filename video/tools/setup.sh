#!/bin/bash
# setup.sh: rebuild everything derived that the video needs, outside the Dropbox tree.
#   node_modules (here, Dropbox-ignored), $C/omalearn (capture binary), $C/public/fonts.
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
mkdir -p "$C/public/fonts" "$C/public/footage" "$C/out" "$C/renders"
if [[ ! -d $W/node_modules ]]; then
  (cd "$W" && npm ci)
  attr -q -s com.dropbox.ignored -V 1 "$W/node_modules"
fi
for s in Regular Bold Italic BoldItalic; do
  cp -u /usr/share/fonts/TTF/JetBrainsMonoNerdFont-$s.ttf "$C/public/fonts/JBM-$s.ttf"
done
cp -u "$W/node_modules/@fontsource-variable/inter/files/inter-latin-wght-normal.woff2" "$C/public/fonts/InterVar.woff2"
(cd "$W/.." && mise exec go -- go build -trimpath -o "$C/omalearn" .)
"$C/omalearn" --version
