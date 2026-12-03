#!/bin/bash
# recapture-home.sh: re-record every clip that is mostly the home screen
# (intro, home, themes/*) after a home-screen change, and replay them to frames.
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
cd "$W"
TN=/usr/share/omarchy/themes/tokyo-night/colors.toml
seed() { local st=$C/st-$1; rm -rf "$st"; mkdir -p "$st/state/omalearn"; [[ -n ${2:-} ]] && python3 -I tools/seed-video.py "$st/state/omalearn/progress.json" "$2" ${3:-}; echo "$st"; }

# themes: one live session, the theme file swapped every 2.5 s (the app polls it every 2 s)
st=$(seed themes 2665); TH=$st/theme.toml; cp $TN "$TH"
ls /usr/share/omarchy/themes/ > "$C/themes.txt"
{ echo "w 1.0"; while read -r t; do echo "cp /usr/share/omarchy/themes/$t/colors.toml \$C/st-themes/theme.toml; echo \"\$(awk '{print \$1}' /proc/uptime) $t\" >> \$W/footage/raw/themes.log; w 2.5"; done < "$C/themes.txt"; echo "w 1"; } > scenes/themes.keys
echo "start $(awk '{print $1}' /proc/uptime)" > footage/raw/themes.log
tools/capture.sh themes 120 34 "$TH" "$st" scenes/themes.keys -no-intro > "$C/cap-themes.log" 2>&1 &
tools/capture.sh intro 120 34 $TN "$(seed intro)" scenes/intro.keys --intro > "$C/cap-intro.log" 2>&1 &
tools/capture.sh home 120 34 $TN "$(seed home)" scenes/home.keys -no-intro > "$C/cap-home.log" 2>&1 &
wait; cat "$C"/cap-{themes,intro,home}.log

node tools/replay.mjs intro | tail -1
node tools/replay.mjs home | tail -1
rm -rf "$C/public/footage/themes"; mkdir -p "$C/public/footage/themes"
S=$(head -1 footage/raw/themes.log | awk '{print $2}')
tail -n +2 footage/raw/themes.log | while read -r t name; do
  at=$(python3 -c "print(round($t-$S+2.25,3))")
  node tools/replay.mjs themes --theme /usr/share/omarchy/themes/$name/colors.toml --from "$at" --to "$(python3 -c "print($at+0.02)")" --out "themes/$name" | grep -o '[0-9]* distinct'
done | sort | uniq -c
