#!/usr/bin/env python3
"""Checks the written scores. Reads only the files in $C/audio, never the renderer's
own numbers:

    <venv>/bin/python video/audio/measure.py [--cut github|x|all]

- format and exact length (wave header and sample count)
- ffmpeg ebur128 (integrated loudness, LRA, true peak, momentary shape), astats (peak,
  DC, flat factor), silencedetect (-90 dB, 50 ms)
- clipped samples, exact digital zero in the silence before the final hit and after
  `end`, no step into that silence, the first sample and first transient, the level going into `end`
- onset audit: every cue logged as a hit in events-<cut>.json is located in the written
  stem (the big ones in the mix too) and must sit within 10 ms of its notes/cuts.json time
- stems sum to the mix; band balance; L/R correlation (overall and below 120 Hz)
- loudness per section (mean momentary) and with the low end filtered out; how far each
  UI sound stands out of the music (informational)

Prints a Markdown report per cut (pasted into notes/score.md), writes
$C/audio/measure-<cut>.json and $C/audio/spectrogram-<cut>.png, exits 1 on any failure.
"""
import argparse
import json
import os
import re
import subprocess
import sys
import wave

import numpy as np
from scipy import signal

HERE = os.path.dirname(os.path.abspath(__file__))
CUTS_JSON = os.path.join(HERE, os.pardir, "notes", "cuts.json")
OUT_DIR = os.path.join(os.environ.get("OMALEARN_VIDEO_CACHE") or os.path.expanduser("~/.cache/omalearn-video"), "audio")
CUTS = {"github": "A", "x": "B"}
SR = 48000
LUFS, LUFS_TOL = -14.0, 0.5
TP_MAX = -1.0                # dBTP
TOL = 0.010                  # s, onset tolerance
MAJOR = ("logo_lock", "drop", "lesson_complete", "wall", "wall_hit", "final_hit")   # also audited in the mix
FULL = (1 << 23) - 1


def read_wav(path):
    with wave.open(path, "rb") as w:
        nch, sw, sr, nf = w.getnchannels(), w.getsampwidth(), w.getframerate(), w.getnframes()
        raw = w.readframes(nf)
    a = np.frombuffer(raw, dtype=np.uint8).reshape(-1, 3).astype(np.int32)
    v = a[:, 0] | (a[:, 1] << 8) | (a[:, 2] << 16)
    v = np.where(v >= 1 << 23, v - (1 << 24), v).reshape(-1, nch)
    return v, dict(channels=nch, bits=8 * sw, rate=sr, frames=nf)


def ff(path, af):
    r = subprocess.run(["ffmpeg", "-hide_banner", "-nostats", "-i", path, "-af", af, "-f", "null", "-"],
                       capture_output=True, text=True)
    if r.returncode:
        sys.exit(r.stderr)
    return r.stderr


def ebur128(path):
    out = ff(path, "ebur128=peak=true")
    summ = out[out.rindex("Summary:"):]
    num = lambda pat: float(re.search(pat, summ).group(1))
    mom = np.array([(float(a), float(b)) for a, b in re.findall(r"t:\s*([\d.]+)\s+TARGET:.*?M:\s*(-?[\d.]+|-inf)", out)
                    if b != "-inf"] or [(0.0, -120.0)])
    return dict(I=num(r"I:\s+(-?[\d.]+) LUFS"), LRA=num(r"LRA:\s+(-?[\d.]+) LU"),
                TP=num(r"Peak:\s+(-?[\d.]+) dBFS")), mom


def astats(path):
    out = ff(path, "astats=measure_perchannel=none")
    o = out[out.rindex("Overall"):]
    num = lambda k: float(re.search(k + r":\s*(-?[\d.]+(?:e-?\d+)?|-?inf|nan)", o).group(1))
    return dict(dc=num("DC offset"), peak_db=num("Peak level dB"), rms_db=num("RMS level dB"),
                flat=num("Flat factor"), peak_count=num("Peak count"))


def silences(path):
    out = ff(path, "silencedetect=noise=-90dB:d=0.05")
    st = [float(x) for x in re.findall(r"silence_start: (-?[\d.]+)", out)]
    en = [float(x) for x in re.findall(r"silence_end: (-?[\d.]+)", out)]
    return list(zip(st, en + [None] * (len(st) - len(en))))


def energy(v):
    """1 ms-smoothed energy of both channels (full scale = 1)."""
    x = v.astype(float) / (1 << 23)
    w = np.hanning(49)[1:-1]
    return np.convolve(np.sum(x * x, axis=1), w / w.sum(), mode="same")


def onset(e, t):
    """Where the cue's sound starts: the first moment, between 12 ms before the cue and
    30 ms after it, that the energy is above both 4x (6 dB) the highest level of the 18 ms
    before that window and 10 % of the highest level inside it. Returns the offset from
    the cue in seconds (None: nothing rises there) and the rise in dB."""
    c = int(round(t * SR))
    a0, a1, b1 = max(c - 1440, 0), max(c - 576, 0), min(c + 1440, len(e))
    base = float(e[a0:a1].max()) if a1 > a0 else 0.0
    win = e[a1:b1]
    pk = float(win.max())
    rise = 10 * np.log10((pk + 1e-30) / (base + 1e-30))
    if pk <= 4 * base or pk < 1e-12:
        return None, rise
    return (a1 + int(np.argmax(win >= max(4 * base, 0.1 * pk)))) / SR - t, rise


def bands(v):
    x = v.astype(float).mean(axis=1) / (1 << 23)
    f, p = signal.welch(x, SR, nperseg=16384)
    tot = p.sum()
    edges = [(0, 60), (60, 200), (200, 500), (500, 2000), (2000, 6000), (6000, 20000)]
    return {f"{lo}-{hi} Hz": round(float(10 * np.log10(p[(f >= lo) & (f < hi)].sum() / tot)), 1) for lo, hi in edges}


def corr(v, lowpass=None):
    x = v.astype(float)
    if lowpass:
        x = signal.sosfiltfilt(signal.butter(4, lowpass, fs=SR, output="sos"), x, axis=0)
    return float(np.sum(x[:, 0] * x[:, 1]) / (np.sqrt(np.sum(x[:, 0] ** 2) * np.sum(x[:, 1] ** 2)) + 1e-30))


def dbfs(a):
    return 20 * np.log10(max(float(a), 1e-12))


def sections(c):
    """The film's sections, from the cue times of either cut."""
    head = [("prompt", 0.0, c["enter"]), ("boot, warp, decode", c["enter"], c["logo_lock"])] if "enter" in c \
        else [("hook", 0.0, c["logo_lock"])]
    return head + [("logo lock to drop", c["logo_lock"], c["drop"]), ("LEARN", c["drop"], c["lesson_complete"]),
                   ("lesson complete", c["lesson_complete"], c["fireworks_end"]), ("KEEP", c["fireworks_end"], c["play"]),
                   ("PLAY", c["play"], c["sl"]), ("eggs", c["sl"], c["themes"]), ("THEMES", c["themes"], c["wall_hit"]),
                   ("wall hit", c["wall_hit"], c["silence"]), ("finale", c["final_hit"], c["fade"])]


def section_loudness(mom, cues):
    """Mean (in power) of ffmpeg's momentary loudness over the 400 ms windows that lie inside each section."""
    out = {}
    for name, a, b in sections(cues):
        m = mom[(mom[:, 0] >= a + 0.4) & (mom[:, 0] <= b), 1]
        out[name] = round(float(10 * np.log10(np.mean(10 ** (m / 10)))), 1) if len(m) else None
    return out


def prominence(sv, events):
    """Per sfx hit: level of the sfx stem over the music stem, 500 Hz-8 kHz, in the 150 ms after the cue (dB)."""
    sos = signal.butter(4, [500, 8000], btype="bandpass", fs=SR, output="sos")
    mu, sx = (signal.sosfilt(sos, sv[k].astype(float) / (1 << 23), axis=0) for k in ("music", "sfx"))
    out = {}
    for ev in events:
        if ev["stem"] == "sfx" and ev["kind"] == "hit":
            i = int(round(ev["t"] * SR))
            out.setdefault(ev["cue"], []).append(round(float(10 * np.log10(
                (np.mean(sx[i:i + 7200] ** 2) + 1e-20) / (np.mean(mu[i:i + 7200] ** 2) + 1e-20))), 1))
    return out


def measure(name):
    with open(CUTS_JSON, encoding="utf-8") as f:
        cut = json.load(f)[CUTS[name]]
    cues, secs = cut["cues"], cut["seconds"]
    with open(os.path.join(OUT_DIR, f"events-{name}.json"), encoding="utf-8") as f:
        events = json.load(f)["events"]
    path = os.path.join(OUT_DIR, f"score-{name}.wav")
    stems = {s: os.path.join(OUT_DIR, "stems", f"{name}-{s}.wav") for s in ("music", "sfx")}
    v, fmt = read_wav(path)
    sv = {s: read_wav(p)[0] for s, p in stems.items()}
    checks, md = [], []

    def check(label, ok, value):
        checks.append(dict(check=label, ok=bool(ok), value=value))
        md.append(f"| {label} | {value} | {'ok' if ok else '**FAIL**'} |")

    md += [f"### `score-{name}.wav` ({cut['id']})", "", "| check | measured | |", "|---|---|---|"]
    check("format", fmt["channels"] == 2 and fmt["bits"] == 24 and fmt["rate"] == SR,
          f"{fmt['channels']} ch, {fmt['bits']}-bit PCM, {fmt['rate']} Hz")
    check(f"length = {secs:.3f} s", fmt["frames"] == secs * SR, f"{fmt['frames']} samples = {fmt['frames'] / SR:.3f} s")
    lu, mom = ebur128(path)
    st = astats(path)
    check(f"integrated loudness {LUFS:.0f} ± {LUFS_TOL} LUFS", abs(lu["I"] - LUFS) <= LUFS_TOL, f"{lu['I']:.1f} LUFS (LRA {lu['LRA']:.1f} LU)")
    check(f"true peak <= {TP_MAX:.1f} dBTP", lu["TP"] <= TP_MAX, f"{lu['TP']:.1f} dBTP")
    peak = int(np.abs(v).max())
    nclip = int(np.sum(np.abs(v) >= FULL))
    check("no clipped samples", nclip == 0 and st["peak_db"] < 0,
          f"{nclip} at full scale; sample peak {dbfs(peak / (1 << 23)):.2f} dBFS (astats {st['peak_db']:.2f} dB, flat factor {st['flat']:.1f})")
    check("DC offset", abs(st["dc"]) < 1e-4, f"{st['dc']:+.6f} (astats)")
    # silence before the final hit
    z0, z1 = int(round(cues["silence"] * SR)), int(round(cues["final_hit"] * SR))
    nz = int(np.count_nonzero(v[z0:z1]))
    check(f"digital zero {cues['silence']:.2f}–{cues['final_hit']:.2f} s", nz == 0,
          f"{z1 - z0} sample frames, {nz} non-zero values")
    step = dbfs(np.abs(v[z0 - 1]).max() / (1 << 23))
    check("no step into the silence (last sample before it <= -60 dBFS)", step <= -60,
          f"last sample {step:.0f} dBFS; peak {dbfs(np.abs(v[z0 - 48:z0]).max() / (1 << 23)):.0f} dBFS in the last 1 ms, "
          f"{dbfs(np.abs(v[z0 - 960:z0 - 48]).max() / (1 << 23)):.0f} dBFS in the 19 ms before that")
    # tail
    ze, zf = int(round(cues["end"] * SR)), int(round(cues["fade"] * SR))
    nz = int(np.count_nonzero(v[ze:]))
    last = np.abs(v[ze - 480:ze]).max() / (1 << 23)
    check(f"digital zero from {cues['end']:.2f} s to the end", nz == 0 and dbfs(last) < -60,
          f"{len(v) - ze} sample frames, {nz} non-zero values; peak {dbfs(last):.0f} dBFS in the 10 ms before")
    x = v.astype(float) / (1 << 23)
    w = int(0.05 * SR)
    rms = np.array([np.sqrt(np.mean(x[i:i + w] ** 2)) for i in range(zf, ze - w + 1, w)])
    lv = 20 * np.log10(rms + 1e-12)
    check(f"fade {cues['fade']:.1f}–{cues['end']:.1f} s only falls", np.all(np.diff(lv) < 0.5),
          f"50 ms RMS {lv[0]:.0f} → {lv[len(lv) // 2]:.0f} → {lv[-1]:.0f} dBFS, largest step up {max(np.diff(lv).max(), 0):.1f} dB")
    # start
    e = energy(v)
    first = int(np.abs(v[0]).max())
    head = 10 * np.log10((float(np.mean(np.sum(x[:12] ** 2, axis=1))) + 1e-30) / (float(e[:960].max()) + 1e-30))
    check("start: no pop", first <= 8 and (head < -20 or e[:960].max() < 1e-8),
          f"first sample {first} LSB; first 0.25 ms {head:.0f} dB under the loudest millisecond of the first 20 ms "
          f"({10 * np.log10(e[:960].max() + 1e-30):.0f} dBFS)")
    if "hook" in cues:
        off, _ = onset(e, cues["hook"][0])
        check("first transient within 20 ms", off is not None and off <= 0.020, "none" if off is None else f"{off * 1000:.1f} ms")
    # stems
    d = int(np.abs(v - (sv["music"] + sv["sfx"])).max())
    check("stems sum to the mix", d <= 2, f"largest difference {d} LSB (24-bit rounding)")
    # silencedetect
    sil = silences(path)
    want = [(cues["silence"], cues["final_hit"]), (cues["end"], secs)]
    seen = [any(w0 - 0.06 <= a <= w0 + 0.01 and (b is None or abs(b - w1) < 0.01) for a, b in sil) for w0, w1 in want]
    check("silencedetect (-90 dB, 50 ms)", all(seen), "; ".join(f"{a:.3f}–{'end' if b is None else format(b, '.3f')}" for a, b in sil))
    # loudness shape
    tmax = mom[np.argmax(mom[:, 1])]
    fh = cues["final_hit"]
    check("loudest moment is the final hit", fh <= tmax[0] <= fh + 1.5, f"momentary max {tmax[1]:.1f} LUFS at {tmax[0]:.1f} s")
    c_all, c_low = corr(v), corr(v, 120)
    check("mono-safe low end (L/R correlation below 120 Hz)", c_low > 0.95, f"{c_low:.3f} (full band {c_all:.2f})")
    sl = section_loudness(mom, cues)
    check("groove contour: PLAY and THEMES at least 1 LU above LEARN", min(sl["PLAY"], sl["THEMES"]) >= sl["LEARN"] + 1.0,
          f"LEARN {sl['LEARN']:.1f}, PLAY {sl['PLAY']:.1f}, THEMES {sl['THEMES']:.1f} LUFS (mean momentary)")
    bd = bands(v)
    hp_i = {f: float(re.search(r"I:\s+(-?[\d.]+) LUFS", (o := ff(path, f"highpass=f={f}:p=2,ebur128"))[o.rindex("Summary:"):]).group(1))
            for f in (200, 400)}
    pr = prominence(sv, events)
    md += ["", "Mean momentary loudness per section (LUFS): " + ", ".join(f"{k} {val:.1f}" for k, val in sl.items() if val is not None) + ".",
           "", "Band balance (share of the energy, dB): " + ", ".join(f"{k} {val:+.1f}" for k, val in bd.items()) + ".",
           "", f"Integrated loudness with the low end filtered out: {hp_i[200]:.1f} LUFS above 200 Hz, {hp_i[400]:.1f} LUFS above 400 Hz "
               f"(full band {lu['I']:.1f}).",
           "", "UI sounds over the music (sfx stem minus music stem, 500 Hz–8 kHz, 150 ms after the cue, dB): " +
               ", ".join(f"`{k}` " + " ".join(f"{x:+.1f}" for x in val) for k, val in pr.items()) + "."]

    # onset audit
    es = {s: energy(sv[s]) for s in sv}
    rows, bad = [], 0
    for ev in events:
        if ev["kind"] != "hit":
            continue
        off, rise = onset(es[ev["stem"]], ev["t"])
        ok = off is not None and abs(off) <= TOL
        row = dict(cue=ev["cue"], t=ev["t"], stem=ev["stem"], offset_ms=None if off is None else round(off * 1000, 2),
                   rise_db=round(rise, 1), ok=ok)
        if ev["cue"] in MAJOR and ev["stem"] == "music":
            moff, mrise = onset(e, ev["t"])
            row.update(mix_offset_ms=None if moff is None else round(moff * 1000, 2), mix_rise_db=round(mrise, 1))
            row["ok"] = ok = ok and moff is not None and abs(moff) <= TOL
        bad += not ok
        rows.append(row)
    offs = np.array([r["offset_ms"] for r in rows if r["offset_ms"] is not None])
    md += ["", "| check | measured | |", "|---|---|---|"]
    check(f"onsets within ±{TOL * 1000:.0f} ms of cuts.json", bad == 0,
          f"{len(rows) - bad} of {len(rows)} hits; offsets {offs.min():+.1f} … {offs.max():+.1f} ms, mean {offs.mean():+.1f} ms")
    md += ["", "| cue | cuts.json s | mix onset | music stem | sfx stem | |", "|---|---|---|---|---|---|"]
    fmt_off = lambda r, k="offset_ms": "none" if r.get(k) is None else f"{r[k]:+.1f} ms"
    for cue in MAJOR:
        for t in sorted({r["t"] for r in rows if r["cue"] == cue}):
            rr = {r["stem"]: r for r in rows if r["cue"] == cue and r["t"] == t}
            mu, sx = rr.get("music"), rr.get("sfx")
            md.append(f"| `{cue}` | {t:.3f} | {fmt_off(mu, 'mix_offset_ms') if mu else '—'} | {fmt_off(mu) if mu else '—'} | "
                      f"{fmt_off(sx) if sx else '—'} | {'ok' if all(r['ok'] for r in rr.values()) else '**FAIL**'} |")
    md += ["", "Every hit, in its stem (ms from the cue): " +
           ", ".join(f"`{r['cue']}` {r['t']:g} {fmt_off(r).replace(' ms', '')}{'' if r['ok'] else ' **FAIL**'}" for r in rows) + "."]
    other = [ev for ev in events if ev["kind"] != "hit"]
    md += ["", "Not transients, placed on the cue and logged (" + ", ".join(sorted({ev['kind'] for ev in other})) + "): " +
           ", ".join(f"`{ev['cue']}` {ev['t']:g}" for ev in other) + "."]
    png = os.path.join(OUT_DIR, f"spectrogram-{name}.png")
    subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-y", "-i", path, "-lavfi",
                    "showspectrumpic=s=1680x720:legend=1:scale=log:fscale=log:drange=96", png], check=True)
    ok = all(c["ok"] for c in checks)
    with open(os.path.join(OUT_DIR, f"measure-{name}.json"), "w", encoding="utf-8") as f:
        json.dump(dict(cut=name, ok=ok, ebur128=lu, astats=st, silences=sil, bands=bd, correlation=dict(full=c_all, below_120=c_low),
                       sections=sl, highpassed_lufs=hp_i, sfx_over_music=pr,
                       checks=checks, onsets=rows), f, indent=1)
    print("\n".join(md) + "\n")
    return ok


def main():
    ap = argparse.ArgumentParser(description="Measure the rendered omalearn intro scores.")
    ap.add_argument("--cut", choices=[*CUTS, "all"], default="all")
    cut = ap.parse_args().cut
    ok = [measure(c) for c in (CUTS if cut == "all" else [cut])]
    sys.exit(0 if all(ok) else 1)


if __name__ == "__main__":
    main()
