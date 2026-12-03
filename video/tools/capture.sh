#!/bin/bash
# capture.sh SCENE COLS ROWS THEME STATEDIR KEYSCRIPT [omalearn args...]
#   Runs the real omalearn in a tmux pane under `script` (bytes + timing), with a
#   neutral identity and HOME/XDG inside STATEDIR. KEYSCRIPT is sourced with
#   helpers k (send keys), t (type like a human), w (sleep). Output:
#   footage/raw/SCENE.{raw,tim,meta}
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
scene=$1 cols=$2 rows=$3 theme=$4 st=$5 keys=$6; shift 6
BIN=${BIN:-$C/omalearn}
out=$W/footage/raw; mkdir -p "$out" "$st"/{home,state,cache,config,data}
sess=vid-$scene
tmux kill-session -t "$sess" 2>/dev/null || true
rm -f "$out/$scene".{raw,tim}
inner="cd $st/home && env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=$st/home USER=learner LOGNAME=learner LANG=en_US.UTF-8 TERM=xterm-256color COLORTERM=truecolor XDG_STATE_HOME=$st/state XDG_CACHE_HOME=$st/cache XDG_CONFIG_HOME=$st/config XDG_DATA_HOME=$st/data OMALEARN_THEME=$theme script -q -f -E never --log-out $out/$scene.raw --log-timing $out/$scene.tim -c '$BIN $*'; sleep 30"
tmux new-session -d -s "$sess" -x "$cols" -y "$rows" "$inner"
printf 'cols=%s\nrows=%s\ntheme=%s\n' "$cols" "$rows" "${theme/#$HOME/\~}" > "$out/$scene.meta"
k() { tmux send-keys -t "$sess" "$@"; }
w() { sleep "$1"; }
t() { # type text with human cadence: ~11 chars/s, jitter, small pause after spaces
  local s=$1 i ch
  for ((i=0; i<${#s}; i++)); do ch=${s:i:1}
    if [[ $ch == " " ]]; then tmux send-keys -t "$sess" Space; else tmux send-keys -t "$sess" -l -- "$ch"; fi
    sleep "0.0$((55 + RANDOM % 45))"
    if [[ $ch == " " ]]; then sleep 0.05; fi
  done; return 0; }
sleep 0.4
source "$keys"
sleep 0.3
tmux kill-session -t "$sess" 2>/dev/null || true
echo "captured $scene: $(stat -c %s "$out/$scene.raw") bytes, $(wc -l < "$out/$scene.tim") chunks"
