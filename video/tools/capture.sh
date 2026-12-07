#!/bin/bash
# capture.sh SCENE COLS ROWS THEME STATEDIR KEYSCRIPT [omalearn args...]
#   Runs the real omalearn in a tmux pane under `script` (bytes + timing), with a
#   neutral identity, HOME/XDG inside STATEDIR and audio off. KEYSCRIPT is
#   sourced with these helpers:
#     k KEY...        send keys (tmux names)
#     t 'text'        type like a human (~11 chars/s)
#     w SECONDS       sleep
#     scr             print the pane text
#     has 'regex'     is the regex on screen now?
#     wf 'regex' [s]  wait until the screen matches (fails the capture after s, default 12)
#     pick 'regex'    press the digit of the numbered choice row matching regex
#     mark NAME       log "<seconds since capture start> NAME" to SCENE.log
#     bail            give up with exit 7 (an unlucky random roll; capture-all.sh retries)
#   Output: footage/raw/SCENE.{raw,tim,meta} (+ .log when a scene calls mark)
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
scene=$1 cols=$2 rows=$3 theme=$4 st=$5 keys=$6; shift 6
BIN=${BIN:-$C/omalearn}
# DHH's greeting follows the clock (morning, evening, night): record at about 14:00
# app time whatever the hour here, so every capture greets with a welcome line.
# CAPTURE_TZ must also be the TZ seed-video.py ran in (capture-all.sh does both).
if [[ -z ${CAPTURE_TZ:-} ]]; then
  h=$(( (14 - 10#$(date -u +%H) + 24) % 24 )); ((h > 12)) && h=$((h - 24))
  if ((h >= 0)); then CAPTURE_TZ=Etc/GMT-$h; else CAPTURE_TZ=Etc/GMT+$((-h)); fi
fi
out=$W/footage/raw; mkdir -p "$out" "$st"/{home,state,cache,config,data}
sess=vid-$scene
tmux kill-session -t "$sess" 2>/dev/null || true
rm -f "$out/$scene".{raw,tim,log}
# the binary is run by name from PATH, so no home path lands in script's header line
inner="cd $st/home && env -i PATH=$(dirname "$BIN"):/usr/local/bin:/usr/bin:/bin HOME=$st/home USER=learner LOGNAME=learner LANG=en_US.UTF-8 TERM=xterm-256color COLORTERM=truecolor TZ=$CAPTURE_TZ XDG_STATE_HOME=$st/state XDG_CACHE_HOME=$st/cache XDG_CONFIG_HOME=$st/config XDG_DATA_HOME=$st/data OMALEARN_NO_AUDIO=1 OMALEARN_THEME=$theme script -q -f -E never --log-out $out/$scene.raw --log-timing $out/$scene.tim -c '$(basename "$BIN") $*'; sleep 30"
tmux new-session -d -s "$sess" -x "$cols" -y "$rows" "$inner"
T0=$(awk '{print $1}' /proc/uptime)
printf 'cols=%s\nrows=%s\ntheme=%s\n' "$cols" "$rows" "${theme/#$HOME/\~}" > "$out/$scene.meta"
k() { tmux send-keys -t "$sess" "$@"; }
w() { sleep "$1"; }
t() { # type text with human cadence: ~11 chars/s, jitter, small pause after spaces
  local s=$1 i ch
  for ((i=0; i<${#s}; i++)); do ch=${s:i:1}
    case $ch in
      " ") tmux send-keys -t "$sess" Space ;;
      ";") tmux send-keys -t "$sess" -l -- '\;' ;;
      *) tmux send-keys -t "$sess" -l -- "$ch" ;;
    esac
    sleep "0.0$((55 + RANDOM % 45))"
    if [[ $ch == " " ]]; then sleep 0.05; fi
  done; return 0; }
scr() { tmux capture-pane -p -t "$sess"; }
has() { local s; s=$(scr); grep -qE -- "$1" <<<"$s"; }  # is the regex on screen now?
wf() { # wait for a regex on screen
  local i n=$(( ${2:-12} * 20 ))
  for ((i=0; i<n; i++)); do if has "$1"; then return 0; fi; sleep 0.05; done
  echo "capture $scene: timed out waiting for /$1/" >&2; scr >&2; tmux kill-session -t "$sess" 2>/dev/null; exit 1; }
pick() { # press the digit of the choice whose text matches
  local d; d=$(scr | grep -E -- "$1" | grep -oE '(^|[^0-9])[1-9]  ' | grep -oE '[1-9]' | head -1 || true)
  if [[ -z $d ]]; then echo "capture $scene: no choice matches /$1/" >&2; scr >&2; tmux kill-session -t "$sess" 2>/dev/null; exit 1; fi
  k "$d"; }
bail() { tmux kill-session -t "$sess" 2>/dev/null || true; exit 7; }  # a random roll went the wrong way: capture-all.sh retries
mark() { echo "$(awk -v t0="$T0" '{printf "%.2f", $1 - t0}' /proc/uptime) $*" >> "$out/$scene.log"; }
sleep 0.4
source "$keys"
sleep 0.3
tmux kill-session -t "$sess" 2>/dev/null || true
for i in $(seq 40); do tail -c 80 "$out/$scene.raw" | grep -q 'Script done' && break; sleep 0.05; done  # script flushes its footer
# privacy guard: nothing of this machine or its user may be in the tracked capture
leak=$(grep -a -c -e "$HOME" -e "/home/$(id -un)" -e "$(uname -n)" "$out/$scene.raw" || true)
if [[ $leak != 0 ]]; then echo "capture $scene: $leak line(s) of $scene.raw name this user or host" >&2; exit 1; fi
echo "captured $scene: $(stat -c %s "$out/$scene.raw") bytes, $(wc -l < "$out/$scene.tim") chunks"
