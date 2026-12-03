#!/usr/bin/env bash
# readme-media.sh: render the README's images into docs/media from the real
# footage (run tools/setup.sh and the captures first). Needs the final film for
# the demo: $C/renders/omalearn-intro.mp4.
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
OUT=$W/../docs/media
TMP=$C/out/readme
mkdir -p "$OUT" "$TMP"
cd "$W"

# full screens: 120x34 cells fill the window; crops use the film's 1.9:1 window
FULL='"width":1840,"height":1079'
CROP='"width":1300,"height":755'
shot() { # name props
  npx remotion still src/index.ts ReadmeShot "$TMP/$1.png" --props="{$2}" --image-format=png --log=error
  magick "$TMP/$1.png" -quality 92 -define webp:use-sharp-yuv=true -define webp:alpha-quality=100 "$OUT/$1.webp"
}
shot home      "\"clip\":\"themes/tokyo-night\",\"t\":0,$FULL"
shot lesson    "\"clip\":\"lesson\",\"t\":26.5,$FULL"
shot trophies  "\"clip\":\"trophies\",\"t\":3.5,$FULL"
shot sprint    "\"clip\":\"game-sprint\",\"t\":9,\"view\":{\"x\":16,\"y\":3.5,\"w\":86},$CROP"
shot blitz     "\"clip\":\"game-blitz\",\"t\":12.5,\"view\":{\"x\":19,\"y\":4.5,\"w\":82},$CROP"
shot pipeline  "\"clip\":\"game-pipeline\",\"t\":12.9,\"view\":{\"x\":8,\"y\":3.5,\"w\":94},$CROP"
shot rogue     "\"clip\":\"game-rogue\",\"t\":14.6,\"view\":{\"x\":15,\"y\":1,\"w\":96},$CROP"
shot sl        "\"clip\":\"eggs\",\"t\":8.0,\"view\":{\"x\":66,\"y\":17.2,\"w\":54},$CROP"

npx remotion still src/index.ts ReadmeThemes "$TMP/themes.png" --props='{"width":1840,"height":756}' --image-format=png --log=error
magick "$TMP/themes.png" -quality 90 -define webp:use-sharp-yuv=true -define webp:alpha-quality=100 "$OUT/themes.webp"

# wordmark (vector) from the app's own logo text
(cd "$W/.." && cat > internal/fx/zz_logo_test.go <<'GO'
package fx

import (
	"os"
	"strings"
	"testing"
)

func TestZZLogo(t *testing.T) {
	os.WriteFile(os.Getenv("LOGO_OUT"), []byte(strings.Join(BigText("OMALEARN"), "\n")+"\n"), 0o644)
}
GO
LOGO_OUT=$TMP/logo.txt mise exec go -- go test -count=1 -run TestZZLogo ./internal/fx >/dev/null; rm internal/fx/zz_logo_test.go)
python3 -I tools/wordmark.py "$TMP/logo.txt" "$OUT"

# demo: highlights of the film (cue-sheet seconds; the film starts at 6)
F=$C/renders/omalearn-intro.mp4
segs=(15.05:16.9 20.15:21.85 26.15:27.85 32.15:33.85 40.15:41.85 44.15:45.85 52.15:55.4 59.6:61.8)
fc=""; n=0
for s in "${segs[@]}"; do
  a=$(echo "${s%:*} - 6" | awk '{print $1-$3}'); b=$(echo "${s#*:} - 6" | awk '{print $1-$3}')
  fc+="[0:v]trim=$a:$b,setpts=PTS-STARTPTS,fps=16,scale=880:-2:flags=lanczos[v$n];"; n=$((n+1))
done
for ((i = 0; i < n; i++)); do fc+="[v$i]"; done
fc+="concat=n=$n:v=1:a=0[out]"
ffmpeg -hide_banner -loglevel error -y -i "$F" -filter_complex "$fc" -map '[out]' -c:v libwebp_anim -lossless 0 -q:v 64 -compression_level 6 -loop 0 "$OUT/demo.webp"
ls -la "$OUT"
