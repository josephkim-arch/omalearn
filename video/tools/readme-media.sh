#!/usr/bin/env bash
# readme-media.sh: render the README's images into docs/media from the real
# footage (run tools/setup.sh and tools/capture-all.sh first). Needs the GitHub cut
# for the demo: $C/renders/omalearn-v2-github.mp4.
set -euo pipefail
W=$(cd "$(dirname "$0")/.." && pwd)
C=${OMALEARN_VIDEO_CACHE:-$HOME/.cache/omalearn-video}
OUT=$W/../docs/media
TMP=$C/out/readme
mkdir -p "$OUT" "$TMP"
cd "$W"
F=$C/renders/omalearn-v2-github.mp4
[[ -f $F ]] || { echo "missing $F: render IntroGitHub first (notes/PLAN.md)" >&2; exit 1; }

# full screens: 120x34 cells fill the window; crops use the film's 1.9:1 window
FULL='"width":1840,"height":1079'
CROP='"width":1300,"height":755'
shot() { # name props
  npx remotion still src/index.ts ReadmeShot "$TMP/$1.png" --props="{$2}" --image-format=png --log=error
  magick "$TMP/$1.png" -quality 92 -define webp:use-sharp-yuv=true -define webp:alpha-quality=100 "$OUT/$1.webp"
}
# clip, t and view of every shot: notes/PLAN.md §7 (CROP has the film's standard window aspect)
shot home      "\"clip\":\"themes/tokyo-night\",\"t\":0,$FULL"
shot lesson    "\"clip\":\"lesson\",\"t\":49.2,$FULL"
shot tracks    "\"clip\":\"home\",\"t\":8.6,$FULL"
shot review    "\"clip\":\"review\",\"t\":12.6,\"view\":{\"x\":3,\"y\":-3,\"w\":118},$FULL"
shot sprint    "\"clip\":\"game-sprint\",\"t\":12.6,\"view\":{\"x\":13.5,\"y\":1.5,\"w\":92},$CROP"
shot blitz     "\"clip\":\"game-blitz\",\"t\":15.0,\"view\":{\"x\":16,\"y\":2.5,\"w\":88},$CROP"
shot pipeline  "\"clip\":\"game-pipeline\",\"t\":17.7,\"view\":{\"x\":8,\"y\":1.4,\"w\":104},$CROP"
shot rogue     "\"clip\":\"game-rogue\",\"t\":16.0,\"view\":{\"x\":9,\"y\":1.9,\"w\":100},$CROP"
shot sl        "\"clip\":\"eggs\",\"t\":6.2,\"view\":{\"x\":18,\"y\":11.2,\"w\":84},$CROP"

npx remotion still src/index.ts ReadmeThemes "$TMP/themes.png" --props='{"width":1840,"height":756}' --image-format=png --log=error
magick "$TMP/themes.png" -quality 90 -define webp:use-sharp-yuv=true -define webp:alpha-quality=100 "$OUT/themes.webp"

# wordmark (vector) from the app's own logo text
(cd "$W/.." && trap 'rm -f internal/fx/zz_logo_test.go' EXIT && cat > internal/fx/zz_logo_test.go <<'GO'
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
LOGO_OUT=$TMP/logo.txt mise exec go -- go test -count=1 -run TestZZLogo ./internal/fx >/dev/null)
python3 -I tools/wordmark.py "$TMP/logo.txt" "$OUT"

# demo: highlights of the GitHub cut (film seconds; notes/PLAN.md §7). The film is
# BT.709 and WebP is BT.601, so the frames go to RGB first (format=bgra).
segs=(5.1:7.0 8.15:9.85 12.15:13.85 14.15:15.85 18.15:19.85 24.0:25.9 34.15:35.85 38.15:39.85 44.0:46.4 47.9:49.1)
fc=""; n=0
for s in "${segs[@]}"; do
  fc+="[0:v]trim=${s%:*}:${s#*:},setpts=PTS-STARTPTS,fps=16,scale=880:-2:flags=lanczos,format=bgra[v$n];"; n=$((n+1))
done
for ((i = 0; i < n; i++)); do fc+="[v$i]"; done
fc+="concat=n=$n:v=1:a=0[out]"
ffmpeg -hide_banner -loglevel error -y -i "$F" -filter_complex "$fc" -map '[out]' -c:v libwebp_anim -lossless 0 -q:v 64 -compression_level 6 -loop 0 "$OUT/demo.webp"
ls -la "$OUT"
