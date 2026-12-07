#!/bin/bash
# explore.sh NAME COLS ROWS THEME STATEDIR [args]: start app in tmux session ex-NAME (no recording)
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
n=$1 cols=$2 rows=$3 theme=$4 st=$5; shift 5
mkdir -p "$st"/{home,state,cache,config,data}
tmux kill-session -t ex-$n 2>/dev/null || true
tmux new-session -d -s ex-$n -x "$cols" -y "$rows" "cd $st/home && env -i PATH=/usr/local/bin:/usr/bin:/bin HOME=$st/home USER=learner LOGNAME=learner LANG=en_US.UTF-8 TERM=xterm-256color COLORTERM=truecolor XDG_STATE_HOME=$st/state XDG_CACHE_HOME=$st/cache XDG_CONFIG_HOME=$st/config XDG_DATA_HOME=$st/data OMALEARN_NO_AUDIO=1 OMALEARN_THEME=$theme $C/omalearn $*; sleep 600"
