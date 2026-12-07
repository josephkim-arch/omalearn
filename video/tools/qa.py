#!/usr/bin/env python3
"""qa.py: check a final MP4 of the intro (notes/PLAN.md §9).

    qa.py probe FILE SECONDS      spec, faststart, loudness, true peak, black and silent gaps
    qa.py sheets FILE A|B [DIR]   contact sheets from the encoded file, frames by index:
                                  one per section, the last and first frame at every cut
                                  of notes/cuts.json, and a few 1:1 frames (DIR/frames-*)

DIR defaults to $OMALEARN_VIDEO_CACHE/out/qa. Needs ffmpeg, ffprobe and ImageMagick.
"""
import json
import os
import re
import subprocess
import sys

HERE = os.path.dirname(os.path.abspath(__file__))
CACHE = os.environ.get("OMALEARN_VIDEO_CACHE") or os.path.expanduser("~/.cache/omalearn-video")
OUT = os.path.join(CACHE, "out", "qa")

with open(os.path.join(HERE, "..", "notes", "cuts.json")) as fh:
    _cuts = json.load(fh)
FPS = _cuts["fps"]
CUTS = {k: [round(s["from"] * FPS) for s in _cuts[k]["shots"][1:]] for k in ("A", "B")}
SECTIONS = {  # hand-picked: one or two frames per section, the fades and the black gaps
    "A": [0, 60, 110, 200, 290, 330, 400, 450, 540, 590, 660, 800, 930, 1050, 1140, 1230, 1290,
          1400, 1500, 1600, 1660, 1760, 1870, 1990, 2110, 2230, 2350, 2430, 2490, 2550, 2660,
          2760, 2783, 2850, 2900, 2960, 2990, 3003, 3060, 3150, 3250, 3330, 3350, 3359],
    "B": [0, 3, 60, 110, 180, 300, 430, 540, 580, 650, 750, 810, 900, 990, 1050, 1110, 1170, 1230,
          1290, 1350, 1395, 1425, 1470, 1530, 1590, 1630, 1650, 1670, 1683, 1740, 1800, 1860, 1900,
          1915, 1919],
}
FULL = {  # 1:1 frames to read closely
    "A": [60, 400, 540, 930, 1400, 1500, 1990, 2550, 2900, 3003, 3250],
    "B": [0, 60, 180, 430, 900, 1110, 1470, 1630, 1683, 1860],
}


def run(cmd):
    return subprocess.run(cmd, capture_output=True, text=True)


def frames(path, idx, dest, scale=None):
    """Extract frames by index (exact, no seeking)."""
    idx = sorted(set(idx))
    os.makedirs(dest, exist_ok=True)
    sel = "+".join(f"eq(n\\,{i})" for i in idx)
    vf = f"select='{sel}'" + (f",scale={scale}:flags=lanczos" if scale else "")
    tmp = os.path.join(dest, "tmp-%04d.png")
    r = run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", path, "-vf", vf,
             "-fps_mode", "passthrough", tmp])
    if r.returncode:
        sys.exit(r.stderr)
    out = []
    for k, i in enumerate(idx, 1):
        src = os.path.join(dest, f"tmp-{k:04d}.png")
        dst = os.path.join(dest, f"f{i:04d}.png")
        os.replace(src, dst)
        out.append((i, dst))
    return out


def montage(items, cols, out):
    args = ["magick", "montage"]
    for i, p in items:
        args += ["-label", f"f{i}  {i / FPS:.3f}s", p]
    args += ["-tile", f"{cols}x", "-geometry", "+4+4", "-background", "#202020", "-fill", "#e0e0e0",
             "-pointsize", "15", out]
    r = run(args)
    if r.returncode:
        sys.exit(r.stderr)


def sheets(path, cut, out=OUT):
    tag = {"A": "github", "B": "x"}[cut]
    os.makedirs(out, exist_ok=True)
    d = os.path.join(out, f"frames-{tag}")
    sec = frames(path, SECTIONS[cut], os.path.join(d, "sec"), "640:360")
    for n in range(0, len(sec), 16):
        montage(sec[n:n + 16], 4, os.path.join(out, f"sheet-{tag}-sections-{n // 16 + 1}.png"))
    pairs = [f for c in CUTS[cut] for f in (c - 1, c)]
    pair = frames(path, pairs, os.path.join(d, "cut"), "640:360")
    for n in range(0, len(pair), 16):
        montage(pair[n:n + 16], 4, os.path.join(out, f"sheet-{tag}-cuts-{n // 16 + 1}.png"))
    frames(path, FULL[cut], os.path.join(d, "full"))
    print("sheets:", " ".join(sorted(f for f in os.listdir(out) if f.startswith(f"sheet-{tag}-"))))


def probe(path, seconds):
    seconds = float(seconds)
    j = json.loads(run(["ffprobe", "-v", "error", "-show_format", "-show_streams", "-of", "json", path]).stdout)
    v = next(s for s in j["streams"] if s["codec_type"] == "video")
    a = next(s for s in j["streams"] if s["codec_type"] == "audio")
    f = j["format"]
    print(f"file      {os.path.basename(path)}  {int(f['size'])} bytes ({int(f['size']) / 1e6:.2f} MB)  "
          f"container {float(f['duration']):.3f} s  {int(f['bit_rate']) / 1e6:.2f} Mb/s  {f['format_name']}")
    print(f"video     {v['codec_name']} {v['profile']} L{v['level']} {v['width']}x{v['height']} {v['pix_fmt']} "
          f"r={v['r_frame_rate']} avg={v['avg_frame_rate']} frames={v['nb_frames']} dur={float(v['duration']):.3f} "
          f"start={v['start_time']} {int(v['bit_rate']) / 1e6:.2f} Mb/s")
    print(f"colour    range={v.get('color_range')} space={v.get('color_space')} trc={v.get('color_transfer')} "
          f"primaries={v.get('color_primaries')}")
    print(f"audio     {a['codec_name']} {a.get('profile')} {a['sample_rate']} Hz ch={a['channels']} "
          f"{a.get('channel_layout')} dur={float(a['duration']):.3f} start={a['start_time']} "
          f"{int(a['bit_rate']) / 1e3:.0f} kb/s")
    # moov before mdat
    atoms = []
    with open(path, "rb") as fh:
        pos, size = 0, os.path.getsize(path)
        while pos < size:
            fh.seek(pos)
            h = fh.read(16)
            n, t = int.from_bytes(h[:4], "big"), h[4:8].decode("latin1")
            if n == 1:
                n = int.from_bytes(h[8:16], "big")
            atoms.append(t)
            if n < 8:
                break
            pos += n
    fast = atoms.index("moov") < atoms.index("mdat")
    print(f"atoms     {' '.join(atoms)}  faststart={'yes' if fast else 'NO'}")
    r = run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-map", "0:a:0", "-af", "ebur128=peak=true",
             "-f", "null", "-"]).stderr
    tail = r[r.rindex("Summary:"):]
    i_lufs = float(re.search(r"I:\s+(-?[\d.]+) LUFS", tail).group(1))
    lra = float(re.search(r"LRA:\s+(-?[\d.]+) LU", tail).group(1))
    tp = float(re.search(r"Peak:\s+(-?[\d.]+) dBFS", tail).group(1))
    print(f"loudness  I {i_lufs:.1f} LUFS  LRA {lra:.1f} LU  true peak {tp:.1f} dBTP")
    r = run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-map", "0:a:0", "-af",
             "loudnorm=print_format=json", "-f", "null", "-"]).stderr
    ln = json.loads(r[r.rindex("{"):r.rindex("}") + 1])
    print(f"loudnorm  input_i {ln['input_i']}  input_tp {ln['input_tp']}  (cross-check)")
    r = run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-map", "0:v:0", "-vf",
             "blackdetect=d=0.05:pix_th=0.02:pic_th=0.999", "-an", "-f", "null", "-"]).stderr
    black = re.findall(r"black_start:([\d.]+) black_end:([\d.]+) black_duration:([\d.]+)", r)
    print("black     " + ("; ".join(f"{float(s):.3f}-{float(e):.3f} ({float(d):.3f} s)" for s, e, d in black) or "none"))
    for db in ("-90dB", "-60dB"):
        r = run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-map", "0:a:0", "-af",
                 f"silencedetect=n={db}:d=0.05", "-f", "null", "-"]).stderr
        st = re.findall(r"silence_start: (-?[\d.]+)", r)
        en = re.findall(r"silence_end: (-?[\d.]+)", r)
        en += ["end"] * (len(st) - len(en))
        print(f"silence   {db}: " + ("; ".join(f"{float(s):.3f}-{e if e == 'end' else format(float(e), '.3f')}" for s, e in zip(st, en)) or "none"))
    ok = (v["codec_name"] == "h264" and v["width"] == 1920 and v["height"] == 1080 and v["pix_fmt"] == "yuv420p"
          and v["r_frame_rate"] == f"{FPS}/1" and v["avg_frame_rate"] == f"{FPS}/1"
          and int(v["nb_frames"]) == round(seconds * FPS)
          and (v.get("color_range"), v.get("color_space"), v.get("color_transfer"), v.get("color_primaries"))
          == ("tv", "bt709", "bt709", "bt709")
          and a["codec_name"] == "aac" and a["sample_rate"] == "48000" and a["channels"] == 2
          and abs(float(f["duration"]) - seconds) < 0.0005 and fast
          and abs(i_lufs + 14.0) <= 0.8 and tp <= -1.0)
    print("SPEC", "PASS" if ok else "FAIL")
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    {"probe": probe, "sheets": sheets}[sys.argv[1]](*sys.argv[2:])
