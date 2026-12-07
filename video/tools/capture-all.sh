#!/bin/bash
# capture-all.sh [SCENE...]: seed, record and replay the video's scenes with the
# binary in $C (tools/setup.sh builds it). Default: every scene, one after the
# other (the game bots need a quiet CPU). All 120x34 on tokyo-night; "themes"
# swaps every stock theme live, darkest first, and replays one Home frame each
# into $C/public/footage/themes/<name>.json.
#   intro home lesson review cheats game-sprint game-blitz game-pipeline game-rogue eggs themes
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
cd "$W"
TN=/usr/share/omarchy/themes/tokyo-night/colors.toml
STOCK=/usr/share/omarchy/themes
# one clock for the seed's dates and the app: about 14:00 (see capture.sh)
h=$(( (14 - 10#$(date -u +%H) + 24) % 24 )); ((h > 12)) && h=$((h - 24))
if ((h >= 0)); then export CAPTURE_TZ=Etc/GMT-$h; else export CAPTURE_TZ=Etc/GMT+$((-h)); fi

seed() { # scene profile -> state dir
  local st=$C/st-$1; rm -rf "$st"; mkdir -p "$st"
  [[ $2 == fresh ]] || TZ=$CAPTURE_TZ python3 -I tools/seed-video.py "$st/state/omalearn/progress.json" "$2"
  echo "$st"; }
cap() { # scene profile [omalearn args]: record (again after an unlucky random roll), then replay
  local scene=$1 prof=$2 n rc=0; shift 2
  for n in $(seq 40); do
    rc=0; tools/capture.sh "$scene" 120 34 "$TN" "$(seed "$scene" "$prof")" "scenes/$scene.keys" "$@" || rc=$?
    [[ $rc == 7 ]] || break
  done
  [[ $rc == 0 ]] || { echo "capture $scene failed ($rc)" >&2; exit 1; }
  ((n == 1)) || echo "$scene: take $n"
  node tools/replay.mjs "$scene" | tail -1; }
themes() {
  local st TH name at; st=$(seed themes mid); TH=$st/theme.toml
  python3 -I tools/theme-order.py "$STOCK" > "$C/themes.txt"   # "<luminance> <mode> <name>", darkest first
  cp "$STOCK/$(awk 'NR==1{print $3}' "$C/themes.txt")/colors.toml" "$TH"
  { echo "# written by capture-all.sh: every stock theme, darkest first (the app polls the file every 2 s)"
    echo "wf 'Main Menu'; w 1.5"
    while read -r _ _ name; do echo "cp $STOCK/$name/colors.toml \$C/st-themes/theme.toml; mark $name; w 3.0"; done < "$C/themes.txt"
    echo "w 0.5"; } > scenes/themes.keys
  tools/capture.sh themes 120 34 "$TH" "$st" scenes/themes.keys --no-intro
  rm -rf "$C/public/footage/themes"; mkdir -p "$C/public/footage/themes"
  while read -r at name; do
    at=$(awk -v t="$at" 'BEGIN{printf "%.3f", t + 2.7}')
    node tools/replay.mjs themes --theme "$STOCK/$name/colors.toml" --from "$at" --to "$(awk -v t="$at" 'BEGIN{printf "%.3f", t + 0.02}')" --out "themes/$name" > /dev/null
  done < footage/raw/themes.log
  python3 -I tools/theme-order.py "$STOCK" --verify "$C/public/footage/themes"; }

[[ $# -gt 0 ]] || set -- intro home lesson review cheats game-sprint game-blitz game-pipeline game-rogue eggs themes
for s in "$@"; do
  case $s in
    intro) cap intro fresh --intro ;;
    home|lesson|review|cheats|game-*) cap "$s" mid --no-intro ;;
    eggs) cap eggs eggs --no-intro ;;
    themes) themes ;;
    *) echo "unknown scene $s" >&2; exit 2 ;;
  esac
done
