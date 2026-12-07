#!/usr/bin/env python3
"""omalearn 2.0.0 intro scores: two cuts, fully synthesized, deterministic.

    <venv>/bin/python video/audio/render_score.py [--cut github|x|all]      (default: all)

    github   IntroGitHub, 56.000 s  ->  $C/audio/score-github.wav
    x        IntroX,      32.000 s  ->  $C/audio/score-x.wav   (its own 16-bar arrangement)
    plus     $C/audio/stems/<cut>-music.wav, $C/audio/stems/<cut>-sfx.wav, $C/audio/events-<cut>.json
    ($C = $OMALEARN_VIDEO_CACHE or ~/.cache/omalearn-video; 48 kHz, stereo, 24-bit PCM)

Every cue time is read from notes/cuts.json (A.cues, B.cues): to move a hit, edit it there.
The render fails if a cue of that file is never read, or never placed and logged. There is
no head offset: cue time = film time = audio time.

Everything is generated from oscillators and seeded noise. No samples. The UI sounds use a
port of the app's own chip voice (internal/sound: 12.5/25/50 % PolyBLEP pulses, the 4-bit
triangle, the 15-bit LFSR noise) and its cue shapes, transposed into the score's harmony.

Stems: music + sfx sum to the mix sample for sample (both carry the master gain and the
limiter's gain envelope; only the music bus is saturated, before the sum).
audio/measure.py checks the written files (ffmpeg and its own onset audit).
"""
import argparse
import json
import os
import subprocess
import sys
import time
import wave
import zlib

import numpy as np
from scipy import linalg, signal
from scipy.ndimage import minimum_filter1d

# =====================================================================
# PARAMETERS
# =====================================================================
SR = 48000
BPM = 120.0
BEAT = 60.0 / BPM            # 0.5 s
BAR = 4 * BEAT               # 2.0 s; bar lines sit on even seconds in both cuts
SIXTEENTH = BEAT / 4         # 0.125 s
SEED = 20261207
TARGET_LUFS = -14.0          # integrated, BS.1770-4
CEILING_DBTP = -1.4          # limiter ceiling, true-peak aware (spec: <= -1.0 dBTP)
LIMITER_LOOKAHEAD = 0.003    # s
LIMITER_RELEASE = 0.120      # s (time constant)
MUSIC_SAT_DRIVE = 0.9        # gentle tanh on the music bus (2x oversampled)
PAD_S = 6.0                  # work-buffer room past the end for tails, trimmed at the end
DIP_LEN = 0.045              # the breath before a big hit: both stems dip for this long ...
DIP_DB = -14.0               # ... to this level, and are back 2 ms before the hit
GAP_DB = -60.0               # level of the near-silence before Enter (cut A)

HERE = os.path.dirname(os.path.abspath(__file__))
CUTS_JSON = os.path.join(HERE, os.pardir, "notes", "cuts.json")
CUTS = {"github": "A", "x": "B"}       # --cut name -> key in cuts.json
OUT_DIR = os.path.join(os.environ.get("OMALEARN_VIDEO_CACHE") or os.path.expanduser("~/.cache/omalearn-video"), "audio")

# Harmony: D minor body, V (A) under the theme wall, D major on the final hit. Each cut
# places these chords on its own cue times (Score.arrange_github / arrange_x).
CHORDS = {   # pad voicing (oct 3-4), arp tones (oct 4-5), bass root pitch class
    "Dm": dict(pad=[50, 53, 57, 62, 64], arp=[62, 65, 69, 74, 77], root=2),
    "Bb": dict(pad=[50, 53, 58, 62, 65], arp=[62, 65, 70, 74, 77], root=10),
    "F":  dict(pad=[48, 53, 57, 60, 67], arp=[60, 65, 69, 72, 77], root=5),
    "C":  dict(pad=[48, 52, 55, 60, 62], arp=[60, 64, 67, 72, 76], root=0),
    "A":  dict(pad=[49, 52, 57, 61, 64], arp=[61, 64, 69, 73, 76], root=9),
    "D":  dict(pad=[50, 54, 57, 62, 64], arp=[62, 66, 69, 74, 78], root=2),
}
ARP_PATTERN = [0, 1, 2, 3, 2, 1, 2, 4, 0, 1, 2, 3, 4, 3, 2, 1]
# DHH's motif: six notes in a 3+3+2 rhythm (offsets in beats), 1-3-5-6-5-3 of the major
# chord. Stated as a warm pluck in F at "meet_dhh" (landing on G over C), played as the
# lead over each chord in PLAY and THEMES, double speed as cut B's hook, and restated
# slow and wide in D major after the final hit, falling A-F#-D to close.
MOTIF_RHY = [0.0, 0.75, 1.5, 2.0, 2.75, 3.5]
MOTIF = {
    "F":  ["F5", "A5", "C6", "D6", "C6", "A5"],
    "Dm": ["F5", "A5", "C6", "D6", "C6", "A5"],
    "Bb": ["D5", "F5", "Bb5", "C6", "Bb5", "F5"],
    "C":  ["E5", "G5", "C6", "D6", "C6", "G5"],
    "D":  ["D5", "F#5", "A5", "B5", "A5", "F#5"],
}
D_MINOR_SCALE = [62, 64, 65, 67, 69, 70, 72]   # D5 E5 F5 G5 A5 Bb5 C6
# The app's cues are written in C major. Semitones that move them onto each chord
# (on Dm they become F major: the top of Dm7).
CHIP_SHIFT = {"Dm": 5, "Bb": -2, "F": 5, "C": 0, "A": -3, "D": 2}
SOLVE_BELLS = {"Dm": ["F5", "A5", "C6"], "Bb": ["F5", "Bb5", "D6"], "F": ["A5", "C6", "F6"],
               "C": ["G5", "C6", "E6"], "A": ["E5", "A5", "C#6"], "D": ["F#5", "A5", "D6"]}

# Groove per section: kick and clap steps (16ths of the bar), hat pattern, arp cutoff and
# level trim, mid-bass trim (None = off), sub, pad cutoff and trim, lead cutoff (None = off).
SECT = dict(
    learn=dict(kick=(0, 4, 8, 12), clap=(), hat="off", arp=2400, arp_lv=0, mb=-2, sub=True, pad=2600, pad_lv=0, lead=None),
    lift=dict(kick=(), clap=(), hat="16", arp=3600, arp_lv=3, mb=0, sub=False, pad=3000, pad_lv=3, lead=None),
    keep=dict(kick=(0, 10), clap=(8,), hat="8", arp=1400, arp_lv=-3, mb=None, sub=True, pad=1500, pad_lv=1, lead=None),
    play=dict(kick=(0, 4, 8, 12), clap=(4, 12), hat="16", arp=4000, arp_lv=2, mb=0, sub=True, pad=3000, pad_lv=1, lead=3400),
    eggs=dict(kick=(0, 4, 8, 12), clap=(4, 12), hat="16", arp=3600, arp_lv=1, mb=0, sub=True, pad=3000, pad_lv=1, lead=None),
    themes=dict(kick=(0, 4, 8, 12), clap=(4, 12), hat="open", arp=5000, arp_lv=3, mb=0, sub=True, pad=3600, pad_lv=4, lead=4200),
    build=dict(kick=(0, 4, 8, 12), clap=(), hat="16", arp=5000, arp_lv=3, mb=0, sub=True, pad=4200, pad_lv=4, lead=None),
)

# Mix levels (dB, pre-master; instruments peak near 1). Tuned by measurement, see notes/score.md.
LV = dict(
    # prompt, boot, warp, decode (cut A)
    drone=-31, keys=-21, riser=-17, rev_swell=-20, enter_click=-10, impact=-9,
    boot_beep=-23, boot=-27, boot_ticks=-40, bed=-26, warp=-13, warp_pips=-21, decode=-22, decode_chip=-22,
    # big hits
    braam=-8, boom=-11, hit_transient=-13, hit_crash=-15, air_pad=-24, air=-38, reveal=-20,
    type_tick=-30, greet=-20, any_key=-25,
    # DHH's motif
    motif=-13, motif_pad=-23, motif_sub=-26, light_clicks=-32, track_tick=-20, fill=-17,
    # groove
    kick=-11, sub=-19, hat=-21, clap=-14, crash=-18, arp=-19, pad=-21, lead=-18, chip_lead=-22, midbass=-19,
    # UI sounds
    swoosh=-25, tab=-20, solve=-21, solve_bell=-26, sweep=-27, diag=-19, hint=-24, why=-19, rsearch=-19,
    key_roll=-16, complete=-18, complete_brass=-14, rocket=-13, pop=-11,
    near_miss=-25, box_up=-26, search=-14, list_tick=-19,
    arcade_start=-18, game_hit=-10, slam=-14, glitch=-19, stinger=-17,
    whistle=-24, chuff=-30, rain=-26,
    tick=-12, tile=-27, wall_stab=-10, big_riser=-16, collapse_swell=-15,
    # finale
    final_braam=-7, final_chord=-12, final_bells=-20, motif_final=-16, cta=-14,
    # cut B's hook
    hook_stab=-10, hook_lead=-19,
)

# =====================================================================
# BASICS
# =====================================================================
N = L = 0                    # samples of the cut being rendered, and of its work buffers


def set_length(dur):
    global N, L
    N = int(round(dur * SR))
    L = N + int(PAD_S * SR)


TWO_PI = 2 * np.pi
LN1000 = np.log(1000.0)


def ns(sec):
    return int(round(sec * SR))


def tv(n):
    return np.arange(n) / SR


def db(x):
    return 10.0 ** (x / 20.0)


def mtof(m):
    return 440.0 * 2.0 ** ((np.asarray(m, float) - 69.0) / 12.0)


_PC = {"C": 0, "C#": 1, "Db": 1, "D": 2, "D#": 3, "Eb": 3, "E": 4, "F": 5, "F#": 6,
       "Gb": 6, "G": 7, "G#": 8, "Ab": 8, "A": 9, "A#": 10, "Bb": 10, "B": 11}


def nm(s):
    return 12 * (int(s[-1]) + 1) + _PC[s[:-1]]


def rng_for(*keys):
    ks = [SEED]
    for k in keys:
        ks.append(zlib.crc32(k.encode()) if isinstance(k, str) else int(round(k * 1000)) & 0xFFFFFFFF)
    return np.random.default_rng(ks)


def bass_freq(pc):
    f = mtof(24 + pc)          # C1 + pc
    while f < 40.0:
        f *= 2
    while f >= 80.0:
        f /= 2
    return float(f)


# ---------------- envelopes ----------------
def ramp(n):
    return 0.5 - 0.5 * np.cos(np.pi * np.arange(n) / max(n, 1))


def edge(x, a=0.002, r=0.002):
    """Raised-cosine fade on both ends (min 2 ms) of a mono or stereo buffer."""
    x = np.array(x, float, copy=True)
    n = x.shape[-1]
    na, nr = min(ns(a), n // 2), min(ns(r), n // 2)
    if na > 0:
        x[..., :na] *= ramp(na)
    if nr > 0:
        x[..., n - nr:] *= ramp(nr)[::-1]
    return x


def env_ar(n, attack, t60, hold=0.0):
    t = tv(n)
    e = np.exp(-LN1000 * np.maximum(t - attack - hold, 0.0) / t60)
    na = max(ns(attack), 1)
    e[:na] *= ramp(na)
    return e


def env_adsr(n, a, d, s, r, gate):
    t = tv(n)
    a = max(a, 0.002)
    e = np.where(t < a, 0.5 - 0.5 * np.cos(np.pi * np.minimum(t / a, 1.0)),
                 s + (1 - s) * np.exp(-LN1000 * np.maximum(t - a, 0) / max(d, 1e-3)))
    g = min(ns(gate), n - 1)
    rel = np.exp(-LN1000 * np.maximum(t - gate, 0) / max(r, 0.002))
    e = np.where(np.arange(n) >= g, e[g] * rel, e)
    return e


# ---------------- oscillators ----------------
def phase_of(freq, n, ph0=0.0):
    f = np.broadcast_to(np.asarray(freq, float), (n,))
    dt = f / SR
    p = ph0 + np.concatenate(([0.0], np.cumsum(dt[:-1])))
    return p, dt


def _blep(p, dt):
    y = np.zeros_like(p)
    m = p < dt
    t = p[m] / dt[m]
    y[m] = t + t - t * t - 1.0
    m = p > 1.0 - dt
    t = (p[m] - 1.0) / dt[m]
    y[m] = t * t + t + t + 1.0
    return y


def saw(freq, n, ph0=0.0):
    p, dt = phase_of(freq, n, ph0)
    p = p % 1.0
    return 2.0 * p - 1.0 - _blep(p, dt)


def pulse(freq, n, width=0.5, ph0=0.0):
    p, dt = phase_of(freq, n, ph0)
    p1 = p % 1.0
    p2 = (p + (1.0 - width)) % 1.0
    s1 = 2 * p1 - 1 - _blep(p1, dt)
    s2 = 2 * p2 - 1 - _blep(p2, dt)
    y = s1 - s2
    return y - np.mean(y) if n > 0 else y


def sine(freq, n, ph0=0.0):
    p, _ = phase_of(freq, n, ph0)
    return np.sin(TWO_PI * p)


def pan_mono(x, pan):
    a = (np.clip(pan, -1, 1) + 1) * np.pi / 4
    return np.stack([np.cos(a) * x, np.sin(a) * x])


def msum(*items):
    """Sum (gain, buffer) pairs of any length, mono buffers centred, into one stereo buffer."""
    n = max(np.shape(b)[-1] for _, b in items)
    out = np.zeros((2, n))
    for g, b in items:
        b = np.asarray(b, float)
        st = pan_mono(b, 0.0) if b.ndim == 1 else b
        out[:, : st.shape[1]] += g * st
    return out


def width(st, w):
    m = 0.5 * (st[0] + st[1])
    s = 0.5 * (st[0] - st[1]) * w
    return np.stack([m + s, m - s])


# ---------------- filters ----------------
_SOS = {}


def _sos(btype, fc, order):
    key = (btype, tuple(np.atleast_1d(fc)), order)
    if key not in _SOS:
        _SOS[key] = signal.butter(order, fc, btype=btype, fs=SR, output="sos")
    return _SOS[key]


def lp(x, fc, order=2):
    return signal.sosfilt(_sos("lowpass", min(fc, 0.45 * SR), order), x, axis=-1)


def hp(x, fc, order=2):
    return signal.sosfilt(_sos("highpass", fc, order), x, axis=-1)


def bp(x, lo, hi, order=2):
    return signal.sosfilt(_sos("bandpass", (lo, min(hi, 0.45 * SR)), order), x, axis=-1)


def peq(x, f0, gain_db, q):
    A = 10 ** (gain_db / 40)
    w = TWO_PI * f0 / SR
    al = np.sin(w) / (2 * q)
    b = np.array([1 + al * A, -2 * np.cos(w), 1 - al * A])
    a = np.array([1 + al / A, -2 * np.cos(w), 1 - al / A])
    return signal.lfilter(b / a[0], a / a[0], x, axis=-1)


def shelf(x, f0, gain_db, slope=0.7):
    """RBJ high shelf."""
    A = 10 ** (gain_db / 40)
    w = TWO_PI * f0 / SR
    al = np.sin(w) / 2 * np.sqrt((A + 1 / A) * (1 / slope - 1) + 2)
    c, r = np.cos(w), 2 * np.sqrt(A) * al
    b = np.array([A * ((A + 1) + (A - 1) * c + r), -2 * A * ((A - 1) + (A + 1) * c), A * ((A + 1) + (A - 1) * c - r)])
    a = np.array([(A + 1) - (A - 1) * c + r, 2 * ((A - 1) - (A + 1) * c), (A + 1) - (A - 1) * c - r])
    return signal.lfilter(b / a[0], a / a[0], x, axis=-1)


def _rbj_rows(kind, fc, q):
    w = TWO_PI * fc / SR
    c, s = np.cos(w), np.sin(w)
    al = s / (2 * q)
    if kind == "lp":
        b0 = (1 - c) / 2; b1 = 1 - c; b2 = b0
    elif kind == "hp":
        b0 = (1 + c) / 2; b1 = -(1 + c); b2 = b0
    else:  # band-pass, 0 dB peak
        b0 = al; b1 = 0 * c; b2 = -al
    a0 = 1 + al
    return np.stack([b0 / a0, b1 / a0, b2 / a0, np.ones_like(c), -2 * c / a0, (1 - al) / a0], -1)


def tvf(x, fc, kind="lp", q=0.707, stages=1, block=32):
    """Time-varying biquad (RBJ), coefficients updated every `block` samples, state carried."""
    mono = np.ndim(x) == 1
    x2 = np.atleast_2d(np.asarray(x, float))
    n = x2.shape[-1]
    fc = np.broadcast_to(np.asarray(fc, float), (n,))
    nb = -(-n // block)
    centers = np.minimum(np.arange(nb) * block + block // 2, n - 1)
    rows = _rbj_rows(kind, np.clip(fc[centers], 20.0, 0.45 * SR), q)
    y = np.empty_like(x2)
    zi = np.zeros((stages, x2.shape[0], 2))
    for bi in range(nb):
        s0, s1 = bi * block, min(bi * block + block, n)
        y[:, s0:s1], zi = signal.sosfilt(np.repeat(rows[bi][None], stages, 0), x2[:, s0:s1], axis=-1, zi=zi)
    return y[0] if mono else y


def softclip(x, drive):
    return np.tanh(drive * x) / np.tanh(drive)


def crush(x, hold, bits):
    n = x.shape[-1]
    idx = (np.arange(n) // hold) * hold
    y = x[..., idx]
    q = 2.0 ** (bits - 1)
    return np.round(y * q) / q


# ---------------- space ----------------
def _allpass(x, m, g):
    b = np.zeros(m + 1); a = np.zeros(m + 1)
    b[0], b[m] = -g, 1.0
    a[0], a[m] = 1.0, -g
    return signal.lfilter(b, a, x)


def fdn_ir(length, rt60_dc, rt60_hf, predelay, dmin_ms, dmax_ms, key, lines=16):
    """Stereo impulse response of a 16-line feedback delay network (Hadamard feedback,
    per-line one-pole damping for frequency-dependent decay, input diffusion).
    The FDN is LTI, so rendering its IR and convolving is exactly equivalent to running it."""
    rng = rng_for("fdn", key)
    n = ns(length)
    d = np.unique(np.round(np.exp(np.linspace(np.log(dmin_ms), np.log(dmax_ms), lines))
                           * SR / 1000 * rng.uniform(0.97, 1.03, lines)).astype(int))
    while len(d) < lines:
        d = np.unique(np.append(d, d[-1] + 7))
    d = d[:lines]
    A = linalg.hadamard(lines) / np.sqrt(lines)
    g_dc = 10 ** (-3 * d / (SR * rt60_dc))
    g_hf = 10 ** (-3 * d / (SR * rt60_hf))
    r = g_hf / g_dc
    acoef = (1 - r) / (1 + r)
    u = np.zeros(n); u[0] = 1.0
    for m, g in ((142, 0.7), (107, 0.7), (379, 0.65), (277, 0.65), (613, 0.6)):
        u = _allpass(u, m, g)
    bvec = rng.choice([-1.0, 1.0], lines) / np.sqrt(lines)
    cl = rng.choice([-1.0, 1.0], lines)
    cr = cl * rng.choice([-1.0, 1.0], lines)
    dmax = int(d.max())
    w = np.zeros((lines, n + dmax))
    zi = np.zeros((lines, 1))
    out = np.zeros((2, n))
    B = int(d.min())
    for s0 in range(0, n, B):
        s1 = min(s0 + B, n)
        o = np.stack([w[i, s0 + dmax - d[i]: s1 + dmax - d[i]] for i in range(lines)])
        od = np.empty_like(o)
        for i in range(lines):
            od[i], zi[i] = signal.lfilter([g_dc[i] * (1 - acoef[i])], [1, -acoef[i]], o[i], zi=zi[i])
        w[:, s0 + dmax: s1 + dmax] = A @ od + bvec[:, None] * u[s0:s1]
        out[0, s0:s1] = cl @ od
        out[1, s0:s1] = cr @ od
    # sparse early reflections
    for k in range(10):
        dt = ns(rng.uniform(0.004, 0.035))
        out[:, dt] += rng.uniform(-0.6, 0.6, 2) * (1 - k / 12)
    out = hp(out, 140, 2)
    out = lp(out, 9500, 2)
    tail = ns(0.3)
    out[:, -tail:] *= ramp(tail)[::-1]
    out /= np.sqrt(np.mean(np.sum(out ** 2, axis=1)))
    return np.concatenate([np.zeros((2, ns(predelay))), out], axis=1)


def convolve_st(x, ir):
    """Mono-summed input into a stereo IR (decorrelated stereo return)."""
    m = 0.5 * (x[0] + x[1])
    y = np.stack([signal.oaconvolve(m, ir[0])[: x.shape[1]], signal.oaconvolve(m, ir[1])[: x.shape[1]]])
    return y


def pingpong(x, delay_s, fb, taps, lp_fc=4500, hp_fc=250):
    m = 0.5 * (x[0] + x[1])
    d = ns(delay_s)
    y = np.zeros_like(x)
    cur = m
    for k in range(1, taps + 1):
        cur = lp(cur, lp_fc, 1) * fb
        ch = (k + 1) % 2
        y[ch, d * k:] += cur[: x.shape[1] - d * k]
    return hp(y, hp_fc, 2)


# =====================================================================
# INSTRUMENTS (return mono (n,) or stereo (2, n) buffers, peak ~1)
# =====================================================================
def kick(rng, punch=1.0):
    n = ns(0.5)
    t = tv(n)
    f = 46 + 120 * np.exp(-t / 0.03) + 60 * np.exp(-t / 0.005)
    body = sine(f, n) * env_ar(n, 0.002, 0.30)
    click = lp(hp(rng.standard_normal(n), 900), 4500) * env_ar(n, 0.002, 0.010) * 0.28 * punch
    y = softclip(body + click, 1.8)
    return hp(y, 28, 2)


def sub_note(f, gate):
    n = ns(gate + 0.04)
    t = tv(n)
    y = np.sin(TWO_PI * f * t) + 0.22 * np.sin(TWO_PI * 2 * f * t) + 0.06 * np.sin(TWO_PI * 3 * f * t)
    y = softclip(0.9 * y, 1.4)
    mid = lp(saw(2 * f, n), 520, 2) * 0.45          # harmonics so laptops and phones hear the line
    return (y + mid) * env_adsr(n, 0.006, 0.4, 0.9, 0.03, gate)


def midbass(f, gate, rng):
    n = ns(gate + 0.06)
    t = tv(n)
    o = saw(f, n, rng.random()) + saw(f * 1.004, n, rng.random())
    o = tvf(o, 180 + 900 * np.exp(-t / 0.05), "lp", q=1.1, block=32)
    return o * env_adsr(n, 0.003, 0.12, 0.5, 0.04, gate) * 0.6


def hat(rng, open_=False):
    n = ns(0.5 if open_ else 0.09)
    t = tv(n)
    x = hp(rng.standard_normal(n), 7200, 4)
    metal = sum(np.sin(TWO_PI * f * t + rng.uniform(0, TWO_PI)) for f in (6170, 7260, 8340, 9980, 11200)) * 0.12
    return (0.8 * x + metal) * env_ar(n, 0.002, 0.30 if open_ else 0.045)


def clap(rng):
    n = ns(0.45)
    t = tv(n)
    x = bp(rng.standard_normal(n), 850, 2100, 2)
    e = np.zeros(n)
    for off in (0.0, 0.010, 0.021):
        e += np.where(t >= off, np.exp(-np.maximum(t - off, 0) / 0.0045), 0.0) * np.clip((t - off) / 0.002, 0, 1)
    tail = np.exp(-np.maximum(t - 0.026, 0) / 0.065) * np.clip((t - 0.021) / 0.004, 0, 1)
    body = np.sin(TWO_PI * 188 * t) * env_ar(n, 0.002, 0.13)
    snap = hp(rng.standard_normal(n), 6500, 2) * env_ar(n, 0.002, 0.06)
    return x * (0.9 * e + 0.55 * tail) + 0.45 * body + 0.25 * snap


def snare(rng, vel=1.0):
    n = ns(0.25)
    t = tv(n)
    body = sine(200 * (1 + 0.25 * np.exp(-t / 0.01)), n) * env_ar(n, 0.002, 0.11)
    nz = bp(rng.standard_normal(n), 700, 2600, 1) * env_ar(n, 0.002, 0.16)
    snap = hp(rng.standard_normal(n), 6000, 2) * env_ar(n, 0.002, 0.07)
    return (0.6 * body + 0.8 * nz + 0.3 * snap) * vel


def tom(f, rng):
    n = ns(0.45)
    t = tv(n)
    body = sine(f * (1 + 0.6 * np.exp(-t / 0.025)), n) * env_ar(n, 0.002, 0.38)
    nz = bp(rng.standard_normal(n), 250, 1400, 1) * env_ar(n, 0.002, 0.05)
    return softclip(body + 0.4 * nz, 1.3)


def crash(rng, dur=3.4, t60=2.6):
    n = ns(dur)
    t = tv(n)
    x = rng.standard_normal((2, n))
    x = lp(hp(x, 480, 2), 12500, 2)
    e = 0.55 * env_ar(n, 0.002, 0.22) + 0.6 * env_ar(n, 0.002, t60)
    y = x * e
    fs = np.exp(rng.uniform(np.log(380), np.log(8200), 36))
    metal = np.zeros((2, n))
    for f in fs:
        p = rng.uniform(-0.9, 0.9)
        part = np.sin(TWO_PI * f * t + rng.uniform(0, TWO_PI)) * env_ar(n, 0.002, rng.uniform(0.9, 2.6)) / np.sqrt(f / 380)
        metal += pan_mono(part, p)
    y = y + 0.35 * metal
    y = peq(y, 3300, -5, 0.8)
    return hp(y, 320, 2)


def chime(f, t60=1.2, bright=1.0, rng=None):
    parts = [(1.0, 1.0, 1.0), (2.0, 0.42, 0.6), (3.0, 0.22, 0.42), (4.16, 0.14, 0.3), (5.43, 0.08, 0.2), (6.79, 0.05, 0.14)]
    n = ns(t60 * 1.1 + 0.05)
    t = tv(n)
    y = np.zeros(n)
    for i, (rt, amp, dec) in enumerate(parts):
        fr = f * rt
        if fr > 15000:
            continue
        ph = 0.0 if rng is None else rng.uniform(0, TWO_PI)
        y += amp * bright ** i * np.sin(TWO_PI * fr * t + ph) * np.exp(-LN1000 * t / (t60 * dec))
    return y * env_ar(n, 0.002, 1e9)


def pluck(f, rng, t60=0.9, bright=1.0):
    n = ns(t60 * 1.05 + 0.06)
    t = tv(n)
    y = np.sin(TWO_PI * f * t) * np.exp(-LN1000 * t / t60)
    if 4 * f < 15000:
        y += 0.28 * np.sin(TWO_PI * 4 * f * t) * np.exp(-LN1000 * t / (t60 * 0.18))
    if 10 * f < 15000:
        y += 0.08 * np.sin(TWO_PI * 10 * f * t) * np.exp(-LN1000 * t / (t60 * 0.06))
    s = saw(f, n, rng.random())
    s = tvf(s, f * 1.2 + 2600 * bright * np.exp(-t / 0.05), "lp", q=0.9, block=32)
    s *= np.exp(-LN1000 * t / (t60 * 0.45))
    mallet = lp(rng.standard_normal(n), 2400, 2) * env_ar(n, 0.002, 0.012) * 0.12
    return (y + 0.33 * s + mallet) * env_ar(n, 0.002, 1e9)


def arp_note(f, gate, cutoff, rng):
    n = ns(gate + 0.22)
    t = tv(n)
    o = saw(f, n, rng.random()) + 0.7 * saw(f * 1.0035, n, rng.random()) + 0.35 * pulse(f * 0.5, n, 0.3, rng.random())
    o = tvf(o, 260 + cutoff * np.exp(-t / 0.075), "lp", q=1.5, block=48)
    return o * env_adsr(n, 0.003, 0.14, 0.3, 0.09, gate) * 0.5


def lead_note(f, gate, rng, bright=2800):
    n = ns(gate + 0.25)
    t = tv(n)
    vib = 1 + 0.0035 * np.sin(TWO_PI * 5.3 * t) * np.clip((t - 0.18) / 0.25, 0, 1)
    fq = f * vib
    o = saw(fq, n, rng.random()) + saw(fq * 1.006, n, rng.random()) + 0.5 * pulse(fq * 0.998, n, 0.42, rng.random())
    o = tvf(o, bright * (0.55 + 0.45 * np.exp(-t / 0.25)), "lp", q=0.9, block=64)
    return o * env_adsr(n, 0.012, 0.35, 0.7, 0.16, gate) * 0.35


def supersaw(midis, dur, rng, voices=7, detune=14.0, spread=0.85, cutoff=1800.0, q=0.7):
    n = ns(dur)
    out = np.zeros((2, n))
    for m in midis:
        f = float(mtof(m))
        for v in range(voices):
            c = detune * (2 * v / (voices - 1) - 1) + rng.uniform(-1.5, 1.5)
            o = saw(f * 2 ** (c / 1200), n, rng.random())
            out += pan_mono(o, spread * (2 * v / (voices - 1) - 1) * (1 if v % 2 else -1))
    out /= np.sqrt(voices * len(midis)) * 1.6
    if np.ndim(cutoff) == 0:
        out = lp(out, cutoff, 2)
    else:
        out = tvf(out, cutoff, "lp", q=q, stages=2, block=64)
    return hp(out, 120, 2)


def brass(midis, dur, rng, fc, scoop=-35.0, voices=5, detune=9.0, drive=2.2, spread=0.75):
    n = ns(dur)
    t = tv(n)
    out = np.zeros((2, n))
    bend = 2 ** (scoop * np.exp(-t / 0.06) / 1200)
    for m in midis:
        f0 = float(mtof(m))
        for v in range(voices):
            c = detune * (2 * v / (voices - 1) - 1) + rng.uniform(-1.5, 1.5)
            o = saw(f0 * 2 ** (c / 1200) * bend, n, rng.random())
            p = 0.0 if f0 < 120 else spread * (2 * v / (voices - 1) - 1)
            out += pan_mono(o, p)
    out /= np.sqrt(voices * len(midis))
    out = tvf(out, fc, "lp", q=0.85, stages=2, block=32)
    return softclip(out, drive)


def sub_boom(f_end, dur, start_mult=2.2):
    n = ns(dur)
    t = tv(n)
    f = f_end * (1 + (start_mult - 1) * np.exp(-t / 0.11))
    y = sine(f, n) * env_ar(n, 0.003, dur * 0.85)
    return softclip(y, 1.6)


def bright_transient(rng):
    n = ns(0.8)
    t = tv(n)
    nz = hp(rng.standard_normal((2, n)), 1800, 2) * env_ar(n, 0.002, 0.08)
    clang = np.zeros(n)
    for f, dec in ((293.7, 0.6), (587.3, 0.45), (881.0, 0.4), (1318.5, 0.3), (1975.0, 0.22), (2960.0, 0.15)):
        clang += np.sin(TWO_PI * f * t + rng.uniform(0, TWO_PI)) * env_ar(n, 0.002, dec)
    return 0.7 * nz + pan_mono(0.25 * clang, 0.0)


def riser(dur, rng, m0, m1, nlo, nhi, curve=1.7):
    n = ns(dur)
    t = tv(n)
    u = t / dur
    nz = rng.standard_normal((2, n))
    fcn = nlo * (nhi / nlo) ** (u ** 1.4)
    nz = tvf(nz, fcn, "bp", q=1.6, block=64)
    fm = mtof(m0 + (m1 - m0) * u ** 1.5)
    tone = np.zeros((2, n))
    for k, c in enumerate((-10, 0, 10)):
        tone += pan_mono(saw(fm * 2 ** (c / 1200), n, rng.random()), (k - 1) * 0.7)
    tone = tvf(tone / 3, 300 * (5000 / 300) ** u, "lp", q=1.2, block=64)
    rate = 6 + 18 * u ** 2
    trem = 1 - 0.35 * (0.5 + 0.5 * np.sin(TWO_PI * np.cumsum(rate) / SR))
    amp = db(-36 * (1 - u ** curve))
    y = (0.8 * nz + 0.55 * tone) * trem * amp
    return hp(y, 120, 2)


def reverse_swell(dur, rng, midis, ir, tone_lvl=0.5):
    """Reverse reverb: a chord+noise stab through the hall, reversed, ending at its last sample."""
    n0 = ns(0.12)
    t = tv(n0)
    stab = np.zeros(n0)
    for m in midis:
        stab += saw(float(mtof(m)), n0, rng.random())
    stab = lp(stab, 2400, 2) * tone_lvl + hp(rng.standard_normal(n0), 500, 2)
    stab *= env_ar(n0, 0.002, 0.08)
    wet = np.stack([signal.oaconvolve(stab, ir[0]), signal.oaconvolve(stab, ir[1])])
    wet = wet[:, : ns(dur)][:, ::-1]
    wet /= np.max(np.abs(wet)) + 1e-12
    return hp(wet, 120, 2)


def keyclick(rng, big=False):
    n = ns(0.16 if big else 0.10)
    t = tv(n)
    f1 = rng.uniform(4800, 6800)
    tick = bp(rng.standard_normal(n), f1 * 0.8, min(f1 * 1.25, 11000), 1) * env_ar(n, 0.002, 0.012)
    fb = rng.uniform(1300, 1900) * (0.6 if big else 1.0)
    body = np.sin(TWO_PI * fb * t) * env_ar(n, 0.002, 0.018)
    fl = rng.uniform(260, 380) * (0.6 if big else 1.0)
    thock_d = ns(rng.uniform(0.005, 0.009))
    thock = np.zeros(n)
    thock[thock_d:] = (np.sin(TWO_PI * fl * t[: n - thock_d]) * env_ar(n - thock_d, 0.002, 0.045 if big else 0.03))
    rel = np.zeros(n)
    rd = ns(rng.uniform(0.055, 0.075))
    if rd < n - ns(0.02):
        rel[rd:] = bp(rng.standard_normal(n - rd), 3000, 7000, 1) * env_ar(n - rd, 0.002, 0.008) * 0.25
    g = rng.uniform(0.85, 1.0)
    y = 0.6 * tick + 0.35 * body + (0.9 if big else 0.55) * thock + rel
    return y * g


def theme_tick(m, rng, t60, stab=False):
    f = float(mtof(m))
    n = ns(t60 * 1.1 + 0.03)
    t = tv(n)
    y = np.sin(TWO_PI * f * t) + 0.35 * np.sin(TWO_PI * 2 * f * t) + 0.12 * np.sin(TWO_PI * 3 * f * t)
    y *= np.exp(-LN1000 * t / t60)
    if stab:
        s = saw(f / 2, n, rng.random()) + saw(f * 0.75, n, rng.random())
        s = tvf(s, 400 + 3000 * np.exp(-t / 0.03), "lp", q=1.0, block=32) * np.exp(-LN1000 * t / (t60 * 0.8))
        y = y + 0.5 * s
    tk = hp(rng.standard_normal(n), 6000, 2) * env_ar(n, 0.002, 0.006) * 0.3
    return (y + tk) * env_ar(n, 0.002, 1e9)


def glitch_swish(rng):
    n = ns(0.24)
    t = tv(n)
    nz = rng.standard_normal(n)
    sw = tvf(nz, 400 * (6000 / 400) ** (t / t[-1]), "bp", q=2.0, block=32)
    gate = (np.floor(t / 0.0155) % 2 == 0).astype(float)
    gate = np.convolve(gate, np.hanning(ns(0.002)) / np.sum(np.hanning(ns(0.002))), "same")
    chirp = sine(2400 * (0.4 + t / t[-1]), n)
    y = crush(0.8 * sw * gate + 0.25 * chirp * (1 - gate), 6, 5)
    y = lp(y, 8500, 2) * env_adsr(n, 0.002, 0.2, 0.7, 0.04, 0.19)
    pan = np.linspace(-0.8, 0.8, n)
    a = (pan + 1) * np.pi / 4
    return np.stack([np.cos(a) * y, np.sin(a) * y]) * 1.2


def train_whistle(rng, dur_total=1.6):
    """Two-tone synth whistle (a short blast, a long one), passing right to left with a
    little doppler. Everything scales with `dur_total`."""
    k = dur_total / 1.6
    n = ns(dur_total)
    t = tv(n)
    y = np.zeros(n)
    doppler = 2 ** ((-0.6 * (1 / (1 + np.exp(-(t - 0.8 * k) / (0.15 * k))))) / 12)
    for b0, bl in ((0.0, 0.42 * k), (0.55 * k, 1.05 * k)):
        i0 = ns(b0)
        m = min(ns(bl), n - i0)
        tt = tv(m)
        scoop = 2 ** ((-1.0 * np.exp(-tt / 0.035)) / 12)
        vib = 1 + 0.004 * np.sin(TWO_PI * 5.6 * tt)
        amp = env_adsr(m, 0.006, 0.08, 0.75, 0.06 * k, m / SR - 0.07 * k)
        chuff = bp(rng.standard_normal(m), 900, 4000, 1) * env_ar(m, 0.002, 0.04) * 0.6
        tone_ = np.zeros(m)
        for note, g in (("D5", 1.0), ("F5", 0.85)):
            f = float(mtof(nm(note))) * scoop * vib * doppler[i0:i0 + m]
            ph = np.cumsum(f) / SR
            tone_ += g * (np.sin(TWO_PI * ph) + 0.22 * np.sin(2 * TWO_PI * ph) + 0.06 * np.sin(3 * TWO_PI * ph))
            tone_ += g * tvf(rng.standard_normal(m), f, "bp", q=9, block=64) * 0.9
        y[i0:i0 + m] += tone_ * amp + chuff
    a = (np.linspace(0.75, -0.75, n) + 1) * np.pi / 4
    return hp(np.stack([np.cos(a) * y, np.sin(a) * y]), 150, 2)


def firework_pop(rng, crackle=0.6, dur=1.2):
    n = ns(dur)
    t = tv(n)
    pop = bp(rng.standard_normal(n), 500, 2600, 1) * env_ar(n, 0.002, 0.035)
    thump = sine(140 * (1 + np.exp(-t / 0.01)), n) * env_ar(n, 0.002, 0.10)
    y = pan_mono(0.9 * pop + 0.7 * thump, rng.uniform(-0.4, 0.4))
    for _ in range(int(40 * crackle)):
        st = rng.uniform(0.12, 0.95) ** 1.3
        i0 = ns(st * dur / 1.2)
        m = ns(0.004)
        if i0 + m >= n:
            continue
        grain = hp(rng.standard_normal(m), 2500, 1) * np.hanning(m) * rng.uniform(0.15, 0.5) * (1 - st)
        y[:, i0:i0 + m] += pan_mono(grain, rng.uniform(-0.9, 0.9))
    return y


def rain_shimmer(rng, dur):
    """Digital rain: falling D-minor-pentatonic droplets over gated high noise."""
    nn = ns(dur)
    rain = np.zeros((2, nn))
    pent_hi = [86, 89, 91, 93, 96, 98]
    times = np.concatenate([[0.0], np.sort(rng.uniform(0.02, 1.0, 34) ** 1.4)]) * dur * 0.62
    for i, gt in enumerate(times):
        u = gt / dur
        m = pent_hi[int(np.clip(5 - u * 8 + rng.uniform(-1, 1), 0, 5))] - 12 * (u > 0.38)
        c = chime(float(mtof(m)), 0.16, 0.5, rng) * (1.0 if i == 0 else rng.uniform(0.3, 0.7))
        i0 = ns(gt)
        e = min(i0 + len(c), nn)
        rain[:, i0:e] += pan_mono(c[: e - i0], 0.0 if i == 0 else rng.uniform(-0.9, 0.9))
    sh = bp(rng.standard_normal((2, nn)), 7000, 11000, 2)
    g = ns(0.008)
    gates = (rng.random((2, nn // g + 1)) < 0.35).repeat(g, axis=1)[:, :nn]
    gates = signal.lfilter([0.05], [1, -0.95], gates.astype(float), axis=-1)
    return rain + 0.5 * sh * gates * env_ar(nn, 0.002, dur * 0.75)


def rocket(rng, dur, m0):
    """A firework rocket: launch fizz, then a rising whistle with a noise trail."""
    n = ns(dur)
    u = tv(n) / dur
    f = mtof(m0 + 26 * u ** 0.7)
    ph = np.cumsum(f) / SR
    wh = (np.sin(TWO_PI * ph) + 0.2 * np.sin(2 * TWO_PI * ph)) * (0.3 + 0.7 * u)
    trail = tvf(rng.standard_normal(n), f * 2.0, "bp", q=3.0, block=64) * 0.8
    fizz = hp(rng.standard_normal(n), 3000, 2) * env_ar(n, 0.002, 0.035) * 0.9
    return hp((wh + trail) * env_adsr(n, 0.004, 0.2, 0.8, 0.03, dur - 0.05) * 0.7 + fizz, 400, 2)


def edge_sweep(rng, dur=0.33):
    """The success sweep along the answer box's bottom border: a short rising band of
    noise, left to right."""
    n = ns(dur)
    u = tv(n) / dur
    y = tvf(rng.standard_normal(n), 1800 * (9000 / 1800) ** u, "bp", q=2.5, block=32) * np.sin(np.pi * u) ** 0.7
    a = (np.linspace(-0.8, 0.8, n) + 1) * np.pi / 4
    return np.stack([np.cos(a) * y, np.sin(a) * y])


# =====================================================================
# CHIP VOICE: a port of omalearn's own SFX synth (internal/sound/synth.go, sfx.go)
# =====================================================================
P25, P50, P12, TRI, NOI, SIN = "pulse25", "pulse50", "pulse12", "triangle", "noise", "sine"
_DUTY = {P25: 0.25, P50: 0.50, P12: 0.125}
_LFSR = None


def _lfsr_seq():
    """One period of the app's 15-bit LFSR (taps 0 and 1), as +1/-1."""
    global _LFSR
    if _LFSR is None:
        reg = 0x4B2D
        out = np.empty(32767)
        for i in range(32767):
            bit = (reg ^ (reg >> 1)) & 1
            reg = (reg >> 1) | (bit << 14)
            out[i] = 1.0 if reg & 1 else -1.0
        _LFSR = out
    return _LFSR


def tone(wave, delay, dur, note, amp, pan=0.0, decay=0.0, end=None, attack=0.003, vib=None):
    """The app's toneSpec. `note`/`end` are MIDI notes (Hz of the LFSR clock for noise);
    `vib` is (rate Hz, depth in semitones, delay s)."""
    return dict(wave=wave, delay=delay, dur=dur, note=note, end=end, amp=amp, pan=pan,
                decay=decay, attack=attack, vib=vib)


def chip_tone(sp, shift=0.0):
    n = ns(sp["dur"])
    t = tv(n)
    noise = sp["wave"] == NOI
    f0 = float(sp["note"]) if noise else float(mtof(sp["note"] + shift))
    freq = np.full(n, f0)
    if sp["end"] is not None:
        f1 = float(sp["end"]) if noise else float(mtof(sp["end"] + shift))
        freq = f0 * (f1 / f0) ** (t / sp["dur"])
    if sp["vib"]:
        hz, depth, vdel = sp["vib"]
        vt = np.maximum(t - vdel, 0.0)
        freq = freq * 2 ** (np.sin(TWO_PI * hz * vt) * depth * np.minimum(vt / 0.12, 1.0) / 12)
    env = np.minimum(t / sp["attack"], 1.0)            # linear de-click attack
    if sp["decay"] > 0:
        env = env * np.exp(-sp["decay"] * t)
    env = env * np.minimum((sp["dur"] - t) / min(0.015, sp["dur"] * 0.25), 1.0)
    w = sp["wave"]
    if w in _DUTY:                                     # PolyBLEP pulse, high for `duty` of the cycle
        p, dt = phase_of(freq, n)
        p1 = p % 1.0
        p2 = (p + 1.0 - _DUTY[w]) % 1.0
        raw = (2 * p2 - 1 - _blep(p2, dt)) - (2 * p1 - 1 - _blep(p1, dt))
    elif w == TRI:                                     # 16-step triangle; 4x oversampled so the steps stay band-limited
        p = (np.cumsum(np.repeat(freq, 4)) / (4 * SR)) % 1.0
        v = np.where(p < 0.5, 4 * p - 1, 3 - 4 * p)
        raw = signal.resample_poly(np.round(v * 7.5) / 7.5, 1, 4)[:n]
    elif w == NOI:                                     # LFSR clocked at `freq` Hz
        steps = np.floor(np.cumsum(freq) / SR).astype(int)
        raw = np.where(steps > 0, _lfsr_seq()[(steps - 1) % 32767], 1.0)
    else:
        raw = np.sin(TWO_PI * np.cumsum(freq) / SR)
    return raw * env * sp["amp"]


def chip(specs, shift=0.0):
    """Render a cue (a list of tones) through the app's 11.5 kHz one-pole output filter.
    Stereo, peak 1. `shift` transposes every pitched tone by that many semitones."""
    n = max(ns(s["delay"] + s["dur"]) for s in specs) + ns(0.012)
    out = np.zeros((2, n))
    for s in specs:
        y = chip_tone(s, shift)
        i0 = ns(s["delay"])
        out[:, i0:i0 + len(y)] += pan_mono(y, s["pan"])
    out = hp(lp(out, 11500, 1), 100, 2)
    return out / (np.max(np.abs(out)) + 1e-12)


def mono(st):
    """A centred stereo buffer back to mono at the same level (to pan it again)."""
    return (st[0] + st[1]) / np.sqrt(2.0)


def _chip_table():
    T = tone
    c = {}
    c["tick"] = [T(TRI, 0, .022, 76, .14, decay=65, end=79, attack=.002)]
    c["open"] = [T(P25, 0, .048, 72, .22, -.1, 22), T(P25, .036, .085, 79, .24, .1, 18)]
    c["toggle"] = [T(P25, 0, .040, 69, .20, 0, 25), T(P25, .034, .075, 76, .22, 0, 20)]
    c["correct"] = [
        T(P25, 0, .070, 72, .26, -.15, 14), T(P25, .055, .075, 76, .28, .15, 13),
        T(P25, .110, .160, 79, .30, -.05, 10), T(P50, .110, .160, 84, .16, .18, 11),
        T(TRI, 0, .180, 60, .20, 0, 9)]
    c["correct_combo"] = c["correct"] + [T(P12, .165, .180, 84, .20, .25, 11, vib=(7, .18, .04))]
    c["wrong"] = [
        T(P25, 0, .100, 52, .26, -.1, 10, end=50), T(P25, .095, .170, 48, .28, .1, 9, end=45),
        T(TRI, .095, .170, 36, .22, 0, 10)]
    c["hint"] = [T(P50, 0, .070, 69, .20, -.12, 16), T(P50, .060, .080, 74, .20, 0, 14), T(P50, .120, .140, 76, .22, .14, 12)]
    c["complete"] = [   # the 3-voice victory fanfare
        T(P25, .00, .10, 72, .28, -.12, 9), T(P25, .11, .10, 76, .28, -.12, 9), T(P25, .22, .10, 79, .29, -.12, 9),
        T(P25, .33, .20, 84, .31, -.10, 6), T(P25, .55, .12, 79, .27, -.10, 8),
        T(P25, .68, .62, 84, .32, -.08, 2.5, vib=(6.2, .22, .14)),
        T(P50, .33, .20, 76, .18, .20, 6), T(P50, .55, .12, 74, .17, .20, 8),
        T(P50, .68, .62, 79, .20, .22, 2.8, vib=(6.2, .15, .16)),
        T(P12, .72, .12, 88, .13, .30, 14), T(P12, .80, .12, 91, .13, -.30, 14), T(P12, .88, .32, 96, .14, .25, 7),
        T(TRI, .00, .32, 48, .28, 0, 4), T(TRI, .33, .20, 53, .28, 0, 5), T(TRI, .55, .12, 55, .28, 0, 6),
        T(TRI, .68, .60, 48, .30, 0, 2.8),
        T(NOI, .68, .08, 7200, .12, 0, 30, end=2400)]
    c["arcade_start"] = [
        T(P25, .00, .06, 72, .26, -.15, 16), T(P25, .05, .06, 76, .27, 0, 16), T(P25, .10, .06, 79, .28, .15, 16),
        T(P25, .15, .22, 84, .30, 0, 8), T(TRI, .15, .22, 60, .24, 0, 8)]
    c["arcade_hit"] = [T(P25, 0, .055, 76, .24, -.1, 20, end=83), T(P12, .04, .095, 88, .18, .15, 16)]
    c["intro_boot"] = [T(P50, 0, .095, 72, .22, 0, 14), T(P25, .085, .120, 79, .24, 0, 12)]
    c["intro_tick"] = [T(P12, 0, .024, 81, .11, -.12, 65, end=76, attack=.002), T(NOI, 0, .014, 9500, .04, 0, 95, attack=.001)]
    c["intro_glitch"] = [
        T(NOI, 0, .14, 11000, .14, 0, 12, end=2600), T(P12, .02, .05, 84, .18, -.3, 24, end=60),
        T(P12, .07, .06, 62, .18, .3, 22, end=86)]
    arp = [60, 64, 67, 72, 74, 76, 79, 83, 84, 86, 88, 91]
    c["intro_warp"] = [    # the engine hum, the whoosh and the accelerating pips (flash apart, below)
        T(TRI, 0, 1.28, 36, .26, 0, .3, end=67, attack=.08),
        T(NOI, .10, 1.18, 1800, .10, 0, .4, end=14000, attack=.35)]
    for i, m in enumerate(arp):
        u = i / len(arp)
        c["intro_warp"].append(T(P12, .12 + 1.05 * u ** .85, .09, m, .11 + .07 * u, -.35 + .70 * (i % 2), 18))
    c["intro_flash"] = [T(P25, 0, .18, 84, .24, 0, 12, end=91), T(NOI, 0, .14, 14000, .13, 0, 18, end=3200)]
    dec = [72, 76, 79, 83, 86, 84, 79, 88, 91]
    c["intro_decode"] = [T(P50, i * .095, .11, m, .15, -.35 + .70 * i / (len(dec) - 1), 15) for i, m in enumerate(dec)]
    c["intro_reveal"] = [
        T(P25, .00, .14, 72, .25, -.22, 9), T(P25, .07, .14, 79, .26, -.08, 9), T(P25, .14, .16, 83, .27, .08, 8),
        T(P25, .21, .20, 86, .28, .22, 6), T(P25, .30, .90, 84, .29, 0, 2.2, vib=(5.8, .20, .18)),
        T(P50, .30, .90, 76, .17, -.28, 2.4), T(P50, .30, .90, 79, .17, .28, 2.4), T(P12, .36, .55, 91, .12, .32, 4.0),
        T(TRI, .00, .28, 48, .24, 0, 4.0), T(TRI, .30, .90, 48, .30, 0, 2.2)]
    c["intro_type"] = [T(TRI, 0, .018, 79, .10, .08, 80, end=74, attack=.001)]
    return c


CHIP = _chip_table()

_IR = {}


def ir(name):
    """The two reverbs, built once per process."""
    if name not in _IR:
        if name == "hall":
            _IR[name] = fdn_ir(4.8, rt60_dc=3.0, rt60_hf=1.3, predelay=0.024, dmin_ms=31, dmax_ms=97, key="hall")
        else:
            _IR[name] = fdn_ir(1.6, rt60_dc=0.85, rt60_hf=0.45, predelay=0.008, dmin_ms=13, dmax_ms=41, key="room")[:, : ns(1.6)]
    return _IR[name]


# =====================================================================
# CUES AND MIXER
# =====================================================================
class Cues:
    """The cue sheet of one cut, straight from notes/cuts.json. Remembers what was read."""

    def __init__(self, d):
        self.d = d
        self.read = set()

    def __getitem__(self, k):
        self.read.add(k)
        return self.d[k]

    def has(self, k):
        return k in self.d


class Mixer:
    """Buses in two epochs: everything placed before `split` (the final hit) and everything
    from it on. The epochs are mixed apart, so no tail of the body rings under the finale
    and the silence before it is exact."""

    def __init__(self, split):
        self.split = split
        self.b = {}
        self.events = []

    def bus(self, name):
        if name not in self.b:
            self.b[name] = np.zeros((2, L))
        return self.b[name]

    def add(self, name, t, sig, lvl=0.0, pan=0.0, sends=None, a=0.002, r=0.002):
        if t < -1e-9:
            raise ValueError(f"{name}: event before 0 ({t:.4f} s)")
        ep = "post/" if t >= self.split - 1e-9 else "pre/"
        sig = np.asarray(sig, float)
        st = edge(pan_mono(sig, pan) if sig.ndim == 1 else sig, a, r)
        i0 = ns(max(t, 0.0))
        n = min(st.shape[1], L - i0)
        if n <= 0:
            return
        seg = db(lvl) * st[:, :n]
        self.bus(ep + name)[:, i0:i0 + n] += seg
        for sb, sl in (sends or {}).items():
            self.bus(ep + sb)[:, i0:i0 + n] += db(sl) * seg

    def log(self, cue, t, stem, kind="hit", note=""):
        """kind: hit (a transient on the cue; measure.py audits it), start, peak, end, gate."""
        self.events.append(dict(cue=cue, t=round(float(t), 6), stem=stem, kind=kind, note=note))


# =====================================================================
# SCORE: shared sections, then one arrangement per cut
# =====================================================================
class Score:
    def __init__(self, name):
        with open(CUTS_JSON, encoding="utf-8") as f:
            cut = json.load(f)[CUTS[name]]
        self.name = name
        self.dur = float(cut["seconds"])
        self.C = Cues(cut["cues"])
        set_length(self.dur)
        self.mx = Mixer(float(cut["cues"]["final_hit"]))
        self.harmony = []       # (time, chord), set by the arrangement
        self.kicks = []         # sidechain triggers
        self.dips = []          # big hits that get a breath before them
        self.gap = None         # (t0, t1) of near-silence

    # ------------------------------------------------ plumbing
    def _add(self, bus, pre, t, sig, lvl, pan, hall, room, delay, k):
        sends = {}
        if hall is not None: sends[pre + "_hall"] = hall
        if room is not None: sends[pre + "_room"] = room
        if delay is not None: sends[pre + "_delay"] = delay
        self.mx.add(bus, t, sig, LV[lvl] if isinstance(lvl, str) else lvl, pan, sends, **k)

    def mu(self, t, sig, lvl, pan=0.0, hall=None, room=None, delay=None, bus="m", **k):
        self._add(bus, "m", t, sig, lvl, pan, hall, room, delay, k)

    def fx(self, t, sig, lvl, pan=0.0, hall=None, room=None, delay=None, **k):
        self._add("s", "s", t, sig, lvl, pan, hall, room, delay, k)

    def log(self, cue, t, stem, kind="hit", note=""):
        self.mx.log(cue, t, stem, kind, note)

    def chord(self, t):
        return max((h for h in self.harmony if h[0] <= t + 1e-9), key=lambda h: h[0])[1]

    def shift(self, t):
        return CHIP_SHIFT[self.chord(t)]

    def spans(self, t0, t1):
        """[t0, t1] cut at bar lines and chord changes."""
        cuts = {round(t0, 6), round(t1, 6)}
        k = int(np.floor(t0 / BAR)) + 1
        while k * BAR < t1 - 1e-6:
            cuts.add(round(k * BAR, 6))
            k += 1
        for th, _ in self.harmony:
            if t0 + 1e-6 < th < t1 - 1e-6:
                cuts.add(round(th, 6))
        c = sorted(cuts)
        return list(zip(c[:-1], c[1:]))

    def check_coverage(self):
        """Every cue of cuts.json must have been read and logged on its exact time."""
        logged = {(e["cue"], e["t"]) for e in self.mx.events}
        missing = [f"{k}@{t}" for k, v in self.C.d.items() for t in (v if isinstance(v, list) else [v])
                   if (k, round(float(t), 6)) not in logged]
        unread = sorted(set(self.C.d) - self.C.read)
        if missing or unread:
            raise SystemExit(f"{self.name}: cues never read {unread}, never placed {missing}")

    # ------------------------------------------------ groove
    def groove(self, t0, t1, sect, lead_scale=1.0):
        """16th-step sequencer from t0 to t1, following the harmony."""
        S = SECT[sect]
        keep = sect == "keep"
        for k in range(int(round(t0 / SIXTEENTH)), int(round(t1 / SIXTEENTH))):
            ts, s = k * SIXTEENTH, k % 16
            cd = CHORDS[self.chord(ts)]
            if s in S["kick"]:
                self.kicks.append(ts)
                self.mu(ts, kick(rng_for("kick", ts)), LV["kick"] - (2 if keep else 0))
            if s in S["clap"]:
                self.mu(ts, clap(rng_for("clap", ts)), LV["clap"] - (3 if keep else 0), pan=-0.05, room=-6, hall=-16)
                if not keep:
                    self.mu(ts, snare(rng_for("snare", ts), 0.8), LV["clap"] - 3, pan=0.05, room=-8)
            h = S["hat"]
            if h == "off":
                hl = None if s % 4 == 0 else (0 if s % 4 == 2 else -9)
            elif h == "8":
                hl = (-2 if s % 4 == 2 else -5) if s % 2 == 0 else None
            else:
                hl = 0 if s % 4 == 2 else (-7 if s % 2 else -4)
            if hl is not None:
                op = h == "open" and s % 4 == 2
                self.mu(ts, hat(rng_for("hat", ts), op), LV["hat"] + hl - (5 if op else 0), pan=0.25, room=-14)
            if not keep or s % 2 == 0:
                m = cd["arp"][ARP_PATTERN[s]] + (12 if sect == "themes" and s % 8 == 7 else 0)
                y = arp_note(float(mtof(m)), SIXTEENTH * (1.6 if keep else 0.8),
                             S["arp"] * (1.0 if s % 4 == 0 else 0.75), rng_for("arp", ts))
                self.mu(ts, y, LV["arp"] + S["arp_lv"] + (1 if s % 4 == 0 else -1), pan=0.3 * np.sin(s * 0.9),
                        bus="m_duck", delay=-7, hall=-16)
            if S["mb"] is not None and s % 4 == 2:
                self.mu(ts, midbass(bass_freq(cd["root"]) * 2, SIXTEENTH * 1.3, rng_for("mb", ts)), LV["midbass"] + S["mb"])
        for a, b in self.spans(t0, t1):
            ch = self.chord(a)
            cd = CHORDS[ch]
            d = b - a
            if S["sub"]:
                self.mu(a, sub_note(bass_freq(cd["root"]), d - 0.03), "sub", bus="m_duck")
            nn = ns(d + 0.5)
            p = supersaw(cd["pad"], d + 0.5, rng_for("pad", a, sect), voices=7, detune=15, cutoff=S["pad"])
            self.mu(a, width(p * env_adsr(nn, 0.02, 1.0, 1.0, 0.35, d), 1.4), LV["pad"] + S["pad_lv"],
                    bus="m_duck", hall=-10)
            if S["lead"] and ch in MOTIF:
                self.lead_phrase(a, b, ch, lead_scale, S["lead"])

    def lead_phrase(self, a, b, ch, scale, bright):
        """DHH's motif over the chord: saw lead, doubled an octave up by the app's 25 % pulse."""
        span = 4 * BEAT * scale
        t = a
        while t + span <= b + 1e-6:
            for i, (off, note) in enumerate(zip(MOTIF_RHY, MOTIF[ch])):
                tn = t + off * BEAT * scale
                ln = ((MOTIF_RHY[i + 1] if i < 5 else 4.0) - off) * BEAT * scale
                self.mu(tn, lead_note(float(mtof(nm(note))), ln - 0.03, rng_for("lead", tn), bright),
                        "lead", pan=-0.15, delay=-6, hall=-12)
                y = chip([tone(P25, 0, ln * 0.9, nm(note) + 12, .3, decay=4, vib=(6.2, .18, .10))])
                self.mu(tn, y, "chip_lead", delay=-8, hall=-14)
            t += span

    def fill(self, tf, td, cue=None):
        """Snare roll (16ths, then 32nds) with falling toms into `td`."""
        half = tf + (td - tf) / 2
        hits, t = [], tf
        while t < half - 1e-6:
            hits.append(t)
            t += SIXTEENTH
        while t < td - 0.05:
            hits.append(t)
            t += SIXTEENTH / 2
        for i, th in enumerate(hits):
            v = 1.0 if i == 0 else 0.5 + 0.5 * i / len(hits)          # accent, then a crescendo
            self.mu(th, snare(rng_for("fill_sn", th), v), LV["fill"] + (3 if i == 0 else 0), pan=0.1, room=-8)
        self.mu(tf, tom(130.8, rng_for("fill_tom", tf)), LV["fill"] + 1, pan=0.5, room=-8)
        for i, f in enumerate((110.0, 82.4, 65.4, 55.0)):
            th = td - (4 - i) * SIXTEENTH
            if th >= tf - 1e-6:
                self.mu(th, tom(f, rng_for("fill_tom", th)), LV["fill"] + 2, pan=0.4 - 0.27 * i, room=-8)
        if cue:
            self.log(cue, tf, "music")

    def big_hit(self, t, cue, midis, hold, final=False):
        """Braam + sub boom + bright transient + crash. The brass holds `hold` seconds."""
        rng = rng_for("braam", t)
        dur = hold + 1.0
        tt = tv(ns(dur))
        fc = 250 + 350 * np.exp(-tt / 3) + (2600 if final else 2300) * (1 - np.exp(-tt / 0.02)) * np.exp(-tt / (0.7 if final else 0.6))
        b = brass(midis, dur, rng, fc, drive=2.4 if final else 2.2)
        b *= (1 + 0.35 * np.exp(-tt / 0.15)) * env_adsr(len(tt), 0.005, hold * 0.55, 0.15, 0.5, hold * 0.8)
        self.mu(t, hp(b, 35, 2), "final_braam" if final else "braam", hall=-9)
        self.mu(t, pan_mono(sub_boom(36.7, min(hold + 0.6, 4.0), 2.4), 0), "boom")
        self.mu(t, bright_transient(rng), LV["hit_transient"] + (1 if final else 0), hall=-8)
        self.mu(t, crash(rng_for("crash", t), dur=min(hold + 1.5, 4.5), t60=min(hold + 0.6, 3.4)),
                LV["hit_crash"] + (1 if final else 0), hall=-9)
        self.log(cue, t, "music")

    def type_roll(self, t_end, cue, shift, up=0):
        """The tagline types for 0.47 s and is whole on the cue: a soft tick roll (the app's
        CueIntroType), the last tick on the cue."""
        k = 8
        for i in range(k + 1):
            y = chip(CHIP["intro_type"], shift + (0, 4, 7)[i % 3])
            self.fx(t_end - (k - i) * 0.467 / k, y, LV["type_tick"] + up, room=-12)
        self.log(cue, t_end, "sfx")

    # ------------------------------------------------ cut A, bars 1-6
    def prompt(self):
        """0-2: a faint D drone, the keys of `omalearn`, a snappy riser, 120 ms of
        near-silence, Enter."""
        C = self.C
        keys, gap, te = C["keys"], C["pre_enter_gap"], C["enter"]
        n = ns(gap)
        t = tv(n)
        rng = rng_for("drone")
        dr = np.zeros((2, n))
        for m, g, p in ((38, 1.0, 0.0), (45, 0.6, -0.3), (50, 0.4, 0.3), (57, 0.2, 0.1)):
            lfo = 1 + 0.25 * np.sin(TWO_PI * (0.11 + 0.05 * g) * t + rng.uniform(0, TWO_PI))
            dr += pan_mono(saw(float(mtof(m)), n, rng.random()) * g * lfo, p)
        dr = softclip(lp(dr, 300, 4) * 0.6, 1.3) + 0.5 * pan_mono(np.sin(TWO_PI * float(mtof(38)) * t), 0.0)
        dr *= np.sin(0.5 * np.pi * np.clip(t / 1.0, 0, 1)) ** 2 * (0.6 + 0.9 * (t / gap) ** 2)
        self.mu(0.0, hp(dr, 50, 2), "drone", hall=-12, a=0.01, r=0.01)
        for i, tk in enumerate(keys):
            self.fx(tk, keyclick(rng_for("key", tk, i)), "keys", pan=-0.14 + 0.04 * i, room=-9)
            self.log("keys", tk, "sfx")
        t0 = keys[-1] + 0.06
        self.mu(t0, riser(gap - t0, rng_for("prompt_riser"), 50, 74, 500, 9000, curve=2.0), "riser", hall=-12, r=0.004)
        rs = reverse_swell(min(1.2, gap - 0.05), rng_for("prompt_rev"), [50, 57, 62, 65], ir("hall"))
        self.mu(gap - rs.shape[1] / SR, rs, "rev_swell", a=0.002, r=0.003)
        self.log("pre_enter_gap", gap, "music", "end")
        self.gap = (gap, te)
        self.fx(te, keyclick(rng_for("enter_key"), big=True), "enter_click", room=-8)
        self.log("enter", te, "sfx")
        rng = rng_for("impact")
        imp = msum((1.0, sub_boom(36.7, 1.6, 3.0)), (0.5, bright_transient(rng)), (0.5, tom(65.4, rng)))
        self.mu(te, imp, "impact", hall=-10)
        self.log("enter", te, "music")

    def boot_warp_decode(self):
        """2-6: the app's own intro, scored with its own cues: POST beep and boot-log pulse,
        the warp sweep with its accelerating pips, the decode blips, all over a D pedal."""
        C = self.C
        te, tb, tbe = C["enter"], C["boot"], C["boot_end"]
        tw, tp, td, tl = C["warp"], C["warp_peak"], C["decode"], C["logo_lock"]
        dur = tl - te - 0.05
        n = ns(dur)
        t = tv(n)
        bed = supersaw([38, 45, 50, 57], dur, rng_for("bed"), voices=5, detune=10,
                       cutoff=300 * (2200 / 300) ** ((t / dur) ** 2))
        bed *= env_adsr(n, 0.3, 1.0, 1.0, 0.05, dur - 0.06) * (0.35 + 0.65 * (t / dur) ** 1.5)
        self.mu(te, width(bed, 1.4), "bed", hall=-10)
        # boot
        self.fx(tb, chip(CHIP["intro_boot"], 2), "boot_beep", room=-10, delay=-14)
        self.log("boot", tb, "sfx")
        pent = [74, 81, 77, 84, 79, 74, 86, 81]
        k0 = int(np.ceil((tb + 0.06) / SIXTEENTH))
        k = k0
        while k * SIXTEENTH < tbe - 1e-6:
            tk, i = k * SIXTEENTH, k - k0
            rng = rng_for("boot", tk)
            m = pent[i % 8] - (12 if i % 4 == 0 else 0)
            y = chip([tone(P12, 0, .05, m, .3, decay=40, end=m - 1, attack=.002), tone(NOI, 0, .014, 9500, .08, decay=95, attack=.001)])
            self.mu(tk, y, "boot", delay=-10)
            if rng.random() < 0.7:
                nn = ns(0.012)
                self.fx(tk + SIXTEENTH * rng.choice([0.25, 0.5, 0.75]),
                        hp(rng.standard_normal(nn), 8000, 2) * env_ar(nn, 0.002, 0.006), "boot_ticks", pan=rng.uniform(-0.7, 0.7))
            k += 1
        self.log("boot_end", tbe, "music", "end")
        # warp: whoosh up to the peak, gone by the decode
        rng = rng_for("warp")
        wd = td - tw
        nn = ns(wd)
        tt = tv(nn)
        pk = tp - tw
        nz = rng.standard_normal((2, nn))
        fcw = np.where(tt < pk, 220 * (7500 / 220) ** ((tt / pk) ** 1.3), 7500 * (9000 / 7500) ** np.clip((tt - pk) / (wd - pk), 0, 1))
        w = tvf(nz, fcw, "bp", q=1.4, block=64)
        fm = np.where(tt < pk, 70 * (900 / 70) ** ((tt / pk) ** 1.6), 900 * 1.2 ** ((tt - pk) / 0.4))
        tn_ = np.stack([saw(fm * 0.996, nn, 0.1), saw(fm * 1.004, nn, 0.6)])
        tn_ = tvf(tn_, np.minimum(fm * 3, 6000), "lp", q=1.1, block=64)
        amp = np.where(tt < pk, db(-30 * (1 - (tt / pk) ** 2)), db(-34 * ((tt - pk) / (wd - pk))))
        wid = np.where(tt < pk, 0.3 + 1.3 * tt / pk, 1.6)
        y = (0.9 * w + 0.35 * tn_) * amp
        m_ = 0.5 * (y[0] + y[1])
        s_ = 0.5 * (y[0] - y[1]) * wid
        self.fx(tw, hp(np.stack([m_ + s_, m_ - s_]), 120, 2), "warp", hall=-10, a=0.01, r=0.02)
        self.log("warp", tw, "sfx", "start")
        sc = pk / 1.24                                   # the app's flash sits 1.24 s into its warp cue
        specs = [dict(s, delay=s["delay"] * sc, dur=s["dur"] * (sc if s["dur"] > 0.5 else 1.0)) for s in CHIP["intro_warp"]]
        self.fx(tw, chip(specs, 5), "warp_pips", delay=-10, hall=-14)
        self.fx(tp, chip(CHIP["intro_flash"], 5), LV["warp_pips"] + 3, hall=-10)
        self.log("warp_peak", tp, "sfx", "peak")
        # decode: glitch zap, the app's cascading blips, bit-crushed chirps and grains until the lock
        rng = rng_for("decode")
        span = tl - 0.03 - td
        dn = ns(span)
        dec = np.zeros((2, dn))
        for ct in np.sort(rng.uniform(0.05, span - 0.06, 15)):
            cl = rng.uniform(0.02, 0.06)
            m = ns(cl)
            tt = tv(m)
            f0, f1 = rng.uniform(600, 3200), rng.uniform(600, 3200)
            ch = sine(f0 * (f1 / f0) ** (tt / cl), m) * env_ar(m, 0.002, cl * 1.5)
            ch = lp(crush(ch, int(rng.integers(3, 10)), int(rng.integers(4, 7))), 8500, 2) * rng.uniform(0.4, 0.9)
            i0 = ns(ct)
            e = min(i0 + m, dn)
            dec[:, i0:e] += pan_mono(ch[: e - i0], rng.uniform(-0.8, 0.8))
        for _ in range(110):
            gt = rng.uniform(0, span - 0.02) ** 0.8 * (span - 0.02) ** 0.2
            m = ns(rng.uniform(0.005, 0.014))
            gr = np.sin(TWO_PI * rng.uniform(4000, 9000) * tv(m)) * np.hanning(m) * rng.uniform(0.05, 0.22)
            i0 = ns(gt)
            e = min(i0 + m, dn)
            dec[:, i0:e] += pan_mono(gr[: e - i0], rng.uniform(-1, 1))
        self.fx(td, hp(dec, 150, 2), "decode", room=-8, hall=-14, a=0.02, r=0.004)
        self.fx(td, chip(CHIP["intro_glitch"], 5), LV["decode_chip"] + 2, room=-8)
        gapd = (span - 0.02 - 0.11) / 8
        self.fx(td, chip([dict(s, delay=i * gapd) for i, s in enumerate(CHIP["intro_decode"])], 5),
                "decode_chip", delay=-12, room=-10)
        self.log("decode", td, "sfx")
        self.mu(td, riser(tl - DIP_LEN - td, rng_for("decode_riser"), 62, 86, 800, 10000, curve=1.8),
                LV["riser"] - 3, hall=-12, r=0.004)

    def logo_lock(self, t, hold):
        """The lock: Dm braam, sub boom, the app's reveal shimmer (as Fmaj9 over D), airy pad."""
        self.dips.append(t)
        self.big_hit(t, "logo_lock", [38, 45, 50, 53, 57], hold)
        self.mu(t, chip(CHIP["intro_reveal"], 5), "reveal", delay=-9, hall=-10)
        rng = rng_for("airpad", t)
        dur = hold + 1.0
        nn = ns(dur)
        tt = tv(nn)
        env = env_adsr(nn, 0.5, 1.0, 1.0, 0.7, hold - 0.1)
        self.mu(t, width(supersaw(CHORDS["Dm"]["pad"], dur, rng, voices=7, detune=16, cutoff=2200) * env, 1.6), "air_pad", hall=-4)
        nz = bp(rng.standard_normal((2, nn)), 5000, 10000, 2) * env * (1 + 0.3 * np.sin(TWO_PI * 0.4 * tt))
        self.mu(t, nz, "air", hall=-6)

    def greeting(self, t):
        self.fx(t, chime(float(mtof(nm("A5"))), 0.5, 0.6) + 0.5 * chime(float(mtof(nm("D6"))), 0.5, 0.5), "greet",
                pan=0.1, hall=-10, delay=-12)
        self.log("greeting", t, "sfx")

    def meet_dhh(self):
        """8-12: DHH's motif as a warm pluck over F then C, a tick per track, the fill."""
        C = self.C
        to, tf, td = C["meet_dhh"], C["fill"], C["drop"]
        for i, (off, note) in enumerate(zip(MOTIF_RHY + [4.0], MOTIF["F"] + ["G5"])):
            tn = to + off * BEAT
            f = float(mtof(nm(note)))
            y = pluck(f, rng_for("motif", tn), t60=1.5 if i == 6 else 0.95)
            y2 = chip([tone(P50, 0, .16, nm(note) + 12, .2, decay=14)])
            self.mu(tn, y, "motif", pan=0.15 * np.sin(off), delay=-9, hall=-13)
            self.mu(tn, y2, LV["motif"] - 14, delay=-10)
        self.log("meet_dhh", to, "music")
        for a, b in self.spans(to, td):
            cd = CHORDS[self.chord(a)]
            nn = ns(b - a + 0.8)
            p = supersaw(cd["pad"], b - a + 0.8, rng_for("motif_pad", a), voices=5, detune=9, cutoff=1300)
            self.mu(a, p * env_adsr(nn, 0.25, 1.0, 1.0, 0.6, b - a), "motif_pad", hall=-8)
            self.mu(a, sub_note(bass_freq(cd["root"]), b - a - 0.03), "motif_sub")
        k = 0
        while to + k * BEAT / 2 < tf - 1e-6:
            tc = to + k * BEAT / 2
            rng = rng_for("lclick", tc)
            nn = ns(0.05)
            tt = tv(nn)
            y = (np.sin(TWO_PI * 950 * tt) + 0.5 * np.sin(TWO_PI * 2210 * tt)) * env_ar(nn, 0.002, 0.03)
            y += hp(rng.standard_normal(nn), 6000, 2) * env_ar(nn, 0.002, 0.008) * 0.4
            self.mu(tc, y, LV["light_clicks"] + (0 if k % 2 else -5), pan=0.4 * (1 if k % 4 < 2 else -1), room=-6)
            k += 1
        for i, tk in enumerate(C["track_ticks"]):
            m = D_MINOR_SCALE[i % 7] + 12 * (i // 7) + 12
            y = msum((1.0, chip([tone(TRI, 0, .06, m, .5, decay=30, attack=.002)])),
                     (0.6, theme_tick(m, rng_for("track", tk), 0.08)))
            self.fx(tk, y, "track_tick", room=-10, delay=-14)
            self.log("track_ticks", tk, "sfx", "hit", f"midi {m}")
        for tk in (td - 2 * BAR / 2, td - 3 * BEAT):       # a soft pulse joins before the fill
            if to < tk < tf:
                self.mu(tk, lp(kick(rng_for("softkick", tk)), 220, 2), LV["kick"] - 6)
        self.fill(tf, td, "fill")
        t0 = td - 3 * BEAT
        self.mu(t0, riser(td - DIP_LEN - t0, rng_for("fill_riser"), 50, 74, 400, 9000, curve=2.2), LV["riser"] - 4, hall=-14, r=0.004)

    # ------------------------------------------------ UI sounds (both cuts)
    def drop(self, t):
        self.dips.append(t)
        self.mu(t, crash(rng_for("crash_drop", t)), "crash", hall=-12)
        self.mu(t, pan_mono(sub_boom(36.7, 1.2, 2.6), 0), LV["boom"] - 4)
        self.log("drop", t, "music")

    def swoosh(self, t):
        """Reverse swoosh into a headline change; it lets go just before the downbeat."""
        d = 0.6
        cr = hp(crash(rng_for("swoosh", t), dur=d, t60=d * 0.9)[:, ::-1], 900, 2)
        self.fx(t - d - 0.035, cr, "swoosh", hall=-14, a=0.01, r=0.015)
        self.log("card_swooshes", t, "sfx", "end")

    def sfx_tab(self, t):
        """Tab completion: a soft double click and the app's two-note toggle blip."""
        rng = rng_for("tab", t)
        y = np.zeros(ns(0.25))
        k1, k2 = keyclick(rng), keyclick(rng) * 0.7
        y[: len(k1)] += k1
        i0 = ns(0.055)
        y[i0:i0 + len(k2)] += k2
        self.fx(t, y, "tab", pan=-0.1, room=-8)
        self.fx(t, chip(CHIP["toggle"], self.shift(t)), LV["tab"] - 2, delay=-12, room=-10)
        self.log("tab", t, "sfx")

    def sfx_solve(self, t, hero=False):
        """Step solved: the app's CueCorrect arpeggio on the chord, bells on top, and the
        sweep along the answer box. The hero solve adds the combo ping and an impact."""
        rng = rng_for("solve", t)
        up = 6 if hero else 0
        self.fx(t, chip(CHIP["correct_combo" if hero else "correct"], self.shift(t)), LV["solve"] + up, delay=-9, hall=-13)
        y = np.zeros(ns(1.6))
        for i, nt in enumerate(SOLVE_BELLS[self.chord(t)]):
            c = chime(float(mtof(nm(nt))), 0.9, 0.8, rng)
            i0 = ns(i * 0.055)
            y[i0:i0 + len(c)] += c[: len(y) - i0] * (0.8 + 0.1 * i)
        y += hp(rng.standard_normal(len(y)), 8000, 2) * env_ar(len(y), 0.002, 0.25) * 0.2
        self.fx(t, y, LV["solve_bell"] + up, pan=0.2, delay=-8, hall=-12)
        self.fx(t + 0.07, edge_sweep(rng), LV["sweep"] + up, room=-10, a=0.02, r=0.02)
        if hero:
            self.fx(t, msum((0.8, tom(98.0, rng)), (0.45, bright_transient(rng))), LV["slam"] - 1, room=-6)
            self.mu(t, crash(rng_for("crash_hero", t), dur=2.0, t60=1.5), LV["crash"] + 1, hall=-12)
            self.mu(t, pan_mono(sub_boom(46.2, 0.8, 2.2), 0), LV["boom"] - 5)
        self.log("sparkles", t, "sfx")

    def sfx_diag(self, t):
        """"Not yet": the shape of the app's CueWrong (two falling notes) on a 50 % pulse,
        low-passed, over two muted taps. Soft, never a buzzer."""
        rng = rng_for("diag", t)
        sp = [tone(P50, 0, .100, 52, .26, -.1, 10, end=51.5), tone(P50, .105, .190, 48, .28, .1, 9, end=47),
              tone(TRI, 0, .100, 40, .22, 0, 10), tone(TRI, .105, .190, 36, .26, 0, 10)]
        y = lp(chip(sp, self.shift(t)), 1500, 2)
        tap = lp(tom(92.5, rng), 500, 2)
        n = max(y.shape[1], ns(0.105) + len(tap))
        out = np.zeros((2, n))
        out[:, : y.shape[1]] += y
        out[:, : len(tap)] += 0.5 * tap
        out[:, ns(0.105): ns(0.105) + len(tap)] += 0.6 * tap
        self.fx(t, out / np.max(np.abs(out)), "diag", room=-9)
        self.log("diag", t, "sfx")

    def sfx_hint(self, t):
        """Hint: the app's CueHint (three rising 50 % pulses) with a bell on the last one."""
        sh = self.shift(t)
        self.fx(t, chip(CHIP["hint"], sh), "hint", delay=-10, room=-10)
        self.fx(t + 0.12, chime(float(mtof(76 + sh + 12)), 0.7, 0.6), LV["hint"] - 5, pan=0.15, hall=-10, delay=-10)
        self.log("hint", t, "sfx")

    def sfx_why(self, t):
        """Quiz, wrong pick: a muted thud, then a small rising "aha" as the reason appears."""
        rng = rng_for("why", t)
        sh = self.shift(t)
        self.fx(t, msum((1.0, lp(tom(98.0, rng), 600, 2)), (0.4, keyclick(rng))), "why", room=-8)
        y = chip([tone(P50, 0, .07, 79, .2, -.1, 15), tone(P50, .065, .16, 84, .22, .1, 10)], sh)
        self.fx(t + 0.16, y, LV["why"] - 2, delay=-10, room=-10)
        self.fx(t + 0.225, chime(float(mtof(84 + sh)), 0.7, 0.6), LV["why"] - 5, pan=0.15, hall=-10, delay=-10)
        self.log("why", t, "sfx")

    def sfx_rsearch(self, t):
        """Ctrl+R: a key click and a quick two-step search blip."""
        sh = self.shift(t)
        self.fx(t, keyclick(rng_for("rsearch", t)), LV["rsearch"] + 1, pan=-0.1, room=-8)
        y = chip([tone(P12, 0, .05, 81, .22, -.1, 20, end=88), tone(P12, .06, .10, 88, .2, .1, 14)], sh)
        self.fx(t, y, "rsearch", delay=-10, room=-10)
        self.log("rsearch", t, "sfx")

    def sfx_type_warp(self, t0, t1):
        """The pipeline typed at 3.75x: a key roll on 32nds and a riser into the solve."""
        k = 0
        n = int((t1 - 0.11 - t0) / (SIXTEENTH / 2)) + 1
        for k in range(n):
            tk = t0 + k * SIXTEENTH / 2
            rng = rng_for("roll", tk)
            self.fx(tk, keyclick(rng), LV["key_roll"] + 3.0 * k / n, pan=rng.uniform(-0.4, 0.4), room=-10)
        self.mu(t0, riser(t1 - 0.03 - t0, rng_for("typewarp", t0), 57, 81, 600, 9000, curve=1.4), LV["riser"] + 1, hall=-13, r=0.004)
        self.log("type_warp", t0, "sfx")

    def lesson_complete(self):
        """LESSON COMPLETE: crash, brass swell, the app's own victory fanfare on the chord;
        rockets whistle up; the fireworks burst and crackle until `fireworks_end`."""
        C = self.C
        t, tr, tfw, tend = C["lesson_complete"], C["rockets"], C["fireworks"], C["fireworks_end"]
        ch = self.chord(t)
        rng = rng_for("complete", t)
        # the bar before: roll and swell into the banner
        self.fill(t - BEAT, t)
        rs = reverse_swell(0.9, rng_for("complete_rev"), CHORDS[ch]["pad"], ir("hall"))
        self.mu(t - DIP_LEN - rs.shape[1] / SR, rs, LV["rev_swell"] + 2, a=0.002, r=0.003)
        self.dips.append(t)
        self.groove(t, tend, "eggs")
        self.mu(t, crash(rng_for("crash_lc", t), dur=3.0), LV["crash"] + 3, hall=-10)
        dur = tend - t + 0.3
        tt = tv(ns(dur))
        root = 48 + CHORDS[ch]["root"]
        bsw = brass([root, root + 4, root + 7, root + 12], dur, rng, 400 + 2600 * (1 - np.exp(-tt / 0.5)),
                    scoop=-20, drive=1.6, spread=0.8) * env_adsr(len(tt), 0.05, 2.0, 0.7, 0.4, dur - 0.5)
        self.mu(t, hp(bsw, 120, 2), "complete_brass", hall=-8, bus="m_duck")
        self.mu(t, chip(CHIP["complete"], CHIP_SHIFT[ch]), "complete", delay=-9, hall=-11)
        self.log("lesson_complete", t, "music")
        self.fx(t, msum((0.8, tom(87.3, rng)), (0.5, bright_transient(rng))), "slam", room=-6)
        self.log("lesson_complete", t, "sfx")
        for dt, pan, m0 in ((0.0, -0.6, 72), (0.11, 0.6, 74), (0.25, 0.1, 77)):
            self.fx(tr + dt, rocket(rng_for("rocket", dt), tfw - 0.05 - tr - dt, m0), "rocket", pan=pan, hall=-12)
        self.log("rockets", tr, "sfx")
        k = 0
        while tfw + k * BEAT / 2 < tend - 0.2:
            tb = tfw + k * BEAT / 2
            self.fx(tb, firework_pop(rng_for("fw", tb), 0.9 if k == 0 else 0.6, dur=min(1.2, tend - tb)),
                    LV["pop"] + (1 if k == 0 else -2 - k), hall=-10, r=0.03)
            k += 1
        cr = hp(crash(rng_for("crackle", tfw), dur=min(1.0, tend - tfw), t60=0.6), 2500, 2)
        self.fx(tfw, cr, LV["pop"] - 6, hall=-12, r=0.03)
        self.log("fireworks", tfw, "sfx")
        self.log("fireworks_end", tend, "sfx", "end")

    def keep(self, t0, t1):
        """Half-time breather: thin drums, dark pad, the motif's first three notes each bar."""
        self.groove(t0, t1, "keep")
        k = int(np.ceil(t0 / BAR - 1e-9))
        while k * BAR < t1 - 1e-6:
            tb = k * BAR
            ch = self.chord(tb)
            for off, note in list(zip(MOTIF_RHY, MOTIF[ch]))[:3]:
                tn = tb + off * BEAT
                self.mu(tn, pluck(float(mtof(nm(note))), rng_for("keep", tn), t60=0.9), LV["motif"] - 5,
                        pan=-0.2, delay=-7, hall=-12)
            k += 1
        # and back up into PLAY
        self.mu(t1 - 2 * BEAT, riser(2 * BEAT - DIP_LEN, rng_for("keep_riser", t1), 50, 74, 400, 9000, curve=2.0),
                LV["riser"] - 3, hall=-13, r=0.004)
        self.fill(t1 - BEAT, t1)

    def sfx_near_miss(self, t):
        """"Almost": a soft step down and back, on a 50 % pulse."""
        y = chip([tone(P50, 0, .07, 76, .2, -.1, 14), tone(P50, .07, .07, 74, .18, .1, 14), tone(P50, .14, .13, 76, .2, 0, 11)],
                 self.shift(t))
        self.fx(t, lp(y, 3500, 2), "near_miss", delay=-11, room=-10)
        self.log("near_miss", t, "sfx")

    def sfx_box_up(self, t):
        """Up a Leitner box: a rising two-note chime, lighter than a solve."""
        sh = self.shift(t)
        self.fx(t, chip([tone(P25, 0, .06, 79, .2, -.1, 16), tone(P25, .055, .15, 84, .22, .1, 10)], sh), "box_up",
                delay=-10, room=-10)
        y = np.zeros(ns(1.0))
        for i, m in enumerate((79, 84)):
            c = chime(float(mtof(m + sh)), 0.7, 0.7)
            i0 = ns(i * 0.055)
            y[i0:i0 + len(c)] += c[: len(y) - i0]
        self.fx(t, y, LV["box_up"] - 4, pan=0.15, hall=-11, delay=-10)
        self.log("box_up", t, "sfx")

    def sfx_search(self, t):
        """`grep` typed into the cheat sheet's search box: four quick keys."""
        for i in range(4):
            self.fx(t + i * 0.04, keyclick(rng_for("search", t, i)), LV["search"] + (0 if i == 0 else -2),
                    pan=-0.1 + 0.07 * i, room=-9)
        self.log("search", t, "sfx")

    def sfx_list_tick(self, t, i):
        """The selection walks down the list: the app's menu tick, a step lower each move."""
        y = msum((1.0, chip(CHIP["tick"], self.shift(t) - 2 * i)), (0.5, keyclick(rng_for("list", t)) * 0.6))
        self.fx(t, y, "list_tick", room=-9)
        self.log("search_moves", t, "sfx")

    def sfx_play(self, t):
        """PLAY: crash, and the app's arcade "go" flourish."""
        self.dips.append(t)
        self.mu(t, crash(rng_for("crash_play", t)), "crash", hall=-12)
        self.log("play", t, "music")
        self.fx(t, chip(CHIP["arcade_start"], self.shift(t)), "arcade_start", delay=-9, hall=-13)
        self.log("play", t, "sfx")

    def sfx_game_switch(self, t):
        rng = rng_for("game", t)
        self.fx(t, msum((0.8, tom(98.0, rng)), (0.45, bright_transient(rng))), "game_hit", room=-6)
        self.fx(t + 0.015, glitch_swish(rng), "glitch", room=-10)
        self.log("game_switches", t, "sfx")

    def sfx_game_hit(self, t, i):
        """A score in a game: the app's CueArcadeHit, an octave up every other time."""
        sh = self.shift(t) + (12 if i % 2 else 0)
        self.fx(t, chip(CHIP["arcade_hit"], sh), "stinger", delay=-10, room=-10)
        self.fx(t + 0.04, chime(float(mtof(88 + self.shift(t))), 0.5, 0.6), LV["stinger"] - 6, pan=0.2, hall=-12)
        self.log("game_hits", t, "sfx")

    def eggs(self):
        """sl: the two-tone whistle and a chuffing engine, right to left; cmatrix: digital
        rain; fireworks: pops. Each one ends where the next begins."""
        C = self.C
        tsl, tmx, pops = C["sl"], C["matrix"], C["egg_pops"]
        d = min(1.9, (tmx - tsl) * 0.85)
        self.fx(tsl, train_whistle(rng_for("sl"), min(1.6, d)), "whistle", hall=-11)
        k = 0
        while tsl + k * SIXTEENTH < tsl + d - 0.06:
            u = k * SIXTEENTH / d
            y = chip([tone(NOI, 0, .055, 2600, .3, 0.75 - 1.5 * u, 45, end=1100)])
            self.fx(tsl + k * SIXTEENTH, y, LV["chuff"] + (2 if k % 4 == 0 else 0), room=-8)
            k += 1
        self.log("sl", tsl, "sfx")
        d = min(1.6, pops[0] - tmx - 0.04)
        self.fx(tmx, rain_shimmer(rng_for("matrix"), d), "rain", delay=-8, hall=-9, r=0.04)
        fall = [98, 96, 93, 91, 89, 86, 84, 81]
        self.fx(tmx, chip([tone(P50, i * d / 10, .09, m, .15, -.5 + i / 7, 16) for i, m in enumerate(fall)]),
                LV["rain"] + 2, delay=-10)
        self.log("matrix", tmx, "sfx")
        for i, tp in enumerate(pops):
            nxt = pops[i + 1] if i + 1 < len(pops) else C["themes"]
            self.fx(tp, firework_pop(rng_for("egg_pop", tp), 0.8, dur=min(1.2, nxt - tp + 0.4)), LV["pop"] - 2 * i, hall=-10, r=0.03)
            self.log("egg_pops", tp, "sfx")

    def theme_ticks(self):
        """One tonal stab per theme, climbing the D minor scale; the cuts get faster."""
        C = self.C
        self.mu(C["themes"], crash(rng_for("crash_themes")), "crash", hall=-12)
        self.dips.append(C["themes"])
        self.log("themes", C["themes"], "music")
        seq = [(tk, t60, stab, key)
               for key, t60, stab in (("theme_beats", 0.09, True), ("theme_halves", 0.07, True), ("theme_16ths", 0.05, False))
               if C.has(key) for tk in C[key]]
        for i, (tk, t60, stab, key) in enumerate(seq):
            m = D_MINOR_SCALE[i % 7] + 12 + (12 if (i // 7) % 2 and not stab else 0)
            y = mono(msum((1.0, theme_tick(m, rng_for("tick", tk), t60, stab)),
                          (0.3, chip([tone(P12, 0, t60, m + 12, .2, decay=30, attack=.002)]))))
            self.fx(tk, y, LV["tick"] - (0 if stab else 2), pan=0.35 * np.sin(i * 1.7), room=-10)
            self.log(key, tk, "sfx", "hit", f"midi {m}")

    def wall(self, tile_dt):
        """The wall of themes: a tick per tile (panned by column) under a riser, the big
        stab on the headline (A, the dominant), a second riser, then the collapse."""
        C = self.C
        tw, th, tc, ts = C["wall"], C["wall_hit"], C["collapse"], C["silence"]
        rng = rng_for("wall")
        self.dips.append(tw)
        self.groove(tw, th, "build")
        self.mu(tw, msum((0.8, tom(73.4, rng)), (0.35, hat(rng, True)), (0.4, bright_transient(rng))), LV["slam"] - 1, room=-6)
        self.log("wall", tw, "music")
        for i in range(24):
            tk = tw + i * tile_dt
            m = D_MINOR_SCALE[i % 7] + 24
            self.fx(tk, theme_tick(m, rng_for("tile", tk), 0.03), LV["tile"] + 7 * i / 23, pan=-0.8 + 1.6 * (i % 6) / 5)
        self.mu(tw, riser(th - DIP_LEN - tw, rng_for("wall_riser"), 50, 86, 300, 10000, curve=1.6), "big_riser", hall=-10, r=0.003)
        n = int((th - 0.05 - tw) / (SIXTEENTH / 2)) + 1
        for i in range(n):
            tsn = tw + i * SIXTEENTH / 2
            if i % 2 == 0 or i >= n // 2:
                self.mu(tsn, snare(rng_for("wall_sn", tsn), 0.3 + 0.7 * i / n), LV["fill"] - 1, pan=0.1, room=-8)
        # the hit
        self.dips.append(th)
        hold = tc - th
        rng = rng_for("wall_hit")
        dur = hold + 0.5
        tt = tv(ns(dur))
        b = brass([45, 52, 57, 61, 64], dur, rng, 300 + 3200 * np.exp(-tt / 0.25), scoop=-25, drive=2.2)
        b *= env_adsr(len(tt), 0.004, 0.6, 0.4, 0.3, hold)
        self.mu(th, hp(b, 40, 2), "wall_stab", hall=-9)
        self.mu(th, pan_mono(sub_boom(55.0, min(1.2, hold + 0.4), 2.2), 0), LV["boom"] - 2)
        self.mu(th, bright_transient(rng), "hit_transient", hall=-8)
        self.mu(th, crash(rng_for("crash_wall"), dur=min(2.5, hold + 0.9), t60=min(2.0, hold + 0.5)), LV["hit_crash"] + 2, hall=-9)
        self.log("wall_hit", th, "music")
        y = np.zeros(ns(1.2))
        for i, nt in enumerate(("A5", "E6", "A6")):
            c = chime(float(mtof(nm(nt))), 1.0, 0.8, rng)
            i0 = ns(i * 0.02)
            y[i0:i0 + len(c)] += c[: len(y) - i0]
        self.fx(th, y, "final_bells", hall=-6)
        self.log("wall_hit", th, "sfx")
        # on, under a second riser; the mixdown tape-stops all of it from `collapse` to `silence`
        self.groove(th, np.ceil(ts / SIXTEENTH) * SIXTEENTH, "build")
        self.mu(th + 0.03, riser(tc - th - 0.03, rng_for("wall_riser2"), 57, 93, 600, 11000, curve=1.4), LV["big_riser"] - 1, hall=-10, r=0.003)
        k = 1
        while th + k * SIXTEENTH / 2 < tc - 0.02:
            tsn = th + k * SIXTEENTH / 2
            self.mu(tsn, snare(rng_for("wall_sn2", tsn), 0.5 + 0.5 * (tsn - th) / hold), LV["fill"] - 1, pan=0.1, room=-8)
            k += 1
        self.log("collapse", tc, "music", "start")
        self.log("silence", ts, "music", "gate")

    def finale(self, motif_scale):
        """The final hit: braam, sub, crash, D major blooming open, bells, the app's reveal
        shimmer in D; the tagline's tick roll; DHH's motif slow and wide, its third note on
        the URL with a clear chime; tail to nothing between `fade` and `end`."""
        C = self.C
        tf, ttag, tcta, tfade, tend = C["final_hit"], C["final_tagline"], C["cta"], C["fade"], C["end"]
        span = tfade - tf
        hold = min(3.0, span * 0.55)
        rng = rng_for("finale")
        self.big_hit(tf, "final_hit", [38, 45, 50, 57, 62], hold, final=True)
        dur = tend - tf
        nn = ns(dur)
        tt = tv(nn)
        bloom = 900 * (6000 / 900) ** np.clip(tt / (span * 0.5), 0, 1)
        close = np.clip((tt - span * 0.6) / (span * 0.4), 0, 1)
        p = supersaw(CHORDS["D"]["pad"] + [74, 78, 81], dur, rng, voices=7, detune=13,
                     cutoff=bloom * (1 - close) + 700 * close, q=0.6)
        envp = env_adsr(nn, 0.08, 1.5, 0.75, span * 0.25, span * 0.7) * (1 + 0.25 * np.sin(np.pi * np.clip(tt / (span * 0.7), 0, 1)))
        self.mu(tf, width(p * envp, 1.5), "final_chord", hall=-4)
        self.mu(tf, chip(CHIP["intro_reveal"], 2), "reveal", delay=-9, hall=-8)
        y = np.zeros(ns(3.0))
        for i, nt in enumerate(("D6", "A6", "F#6", "D7")):
            c = chime(float(mtof(nm(nt))), 2.4, 0.8, rng)
            i0 = ns(i * 0.03)
            y[i0:i0 + len(c)] += c[: len(y) - i0]
        self.mu(tf, y, "final_bells", hall=-4, delay=-10)
        self.type_roll(ttag, "final_tagline", 2, up=10)
        start = tcta - 1.5 * BEAT * motif_scale
        for i, (off, note) in enumerate(zip(MOTIF_RHY + [4.0], MOTIF["D"] + ["D5"])):
            tn = start + off * BEAT * motif_scale
            f = float(mtof(nm(note)))
            r = rng_for("motif_final", tn)
            y = pluck(f, r, t60=1.0 + 0.5 * motif_scale + (0.6 if i == 6 else 0), bright=0.7)
            c = chime(2 * f, 1.4, 0.6, r)
            m = min(len(y), len(c))
            y[:m] += 0.35 * c[:m]
            self.mu(tn, y, "motif_final", pan=0.5 * np.sin(1.3 * i + 0.5), delay=None if i == 6 else -6, hall=-6)
        self.fx(tcta, msum((1.0, chime(float(mtof(nm("A6"))), 1.6, 0.7)), (0.6, chime(float(mtof(nm("D7"))), 1.4, 0.6))), "cta", hall=-6)
        self.log("cta", tcta, "sfx")
        t0 = tf + hold * 0.8
        nn = ns(tfade - t0 + 0.3)
        low = np.sin(TWO_PI * float(mtof(38)) * tv(nn)) * env_adsr(nn, 0.4, 1.0, 1.0, 0.5, nn / SR - 0.6)
        self.mu(t0, pan_mono(low, 0.0), LV["motif_sub"] - 3)
        self.log("fade", tfade, "music", "start")
        self.log("end", tend, "music", "end")

    # ------------------------------------------------ cut B, bars 1-2
    def hook(self):
        """0-2: no fade-in. A stab per headline line (Dm, Bb, C, the third the brightest)
        over the groove from the first sample, the motif at double speed on the app's
        25 % pulse, a riser from the third stab and a roll into the lock."""
        C = self.C
        hooks, tr, tl = C["hook"], C["hook_riser"], C["logo_lock"]
        tb = tl - BEAT
        self.groove(hooks[0], tb, "learn")
        self.groove(tb, tl, "build")
        self.mu(hooks[0], crash(rng_for("crash_hook"), dur=2.0, t60=1.4), "crash", hall=-12)
        for i, th in enumerate(hooks):
            rng = rng_for("hook", th)
            dur = 0.42
            tt = tv(ns(dur))
            b = brass(CHORDS[self.chord(th)]["pad"], dur, rng, 500 + (2400 + 900 * i) * np.exp(-tt / 0.12), scoop=-18, drive=2.0)
            b *= env_adsr(len(tt), 0.003, 0.35, 0.25, 0.08, dur - 0.1)
            self.mu(th, hp(b, 110, 2), LV["hook_stab"] + i, hall=-12)
            self.mu(th, bright_transient(rng), LV["hit_transient"] - 4 + 2 * i, hall=-10)
            self.log("hook", th, "music")
        for t0, ch, up in ((hooks[0], "Dm", 0), (hooks[2], "C", 12)):
            for i, (off, note) in enumerate(zip(MOTIF_RHY, MOTIF[ch])):
                tn = t0 + off * BEAT * 0.5
                if tn > tl - 0.3:
                    break
                ln = ((MOTIF_RHY[i + 1] if i < 5 else 4.0) - off) * BEAT * 0.5
                m = nm(note) + up
                y = chip([tone(P25, 0, ln, m, .30, -.1, 5, vib=(6.2, .15, .08)), tone(P50, 0, ln, m - 12, .14, .1, 6)])
                self.mu(tn, y, "hook_lead", delay=-9, hall=-12)
        self.mu(tr, riser(tl - DIP_LEN - tr, rng_for("hook_riser"), 50, 86, 400, 10000, curve=1.8), "riser", hall=-12, r=0.004)
        self.log("hook_riser", tr, "music", "start")
        self.fill(tb, tl)

    def lock_to_drop(self):
        """2-4: the lock rings; a filtered 16th pulse opens under it into the fill."""
        C = self.C
        tl, tf, td = C["logo_lock"], C["fill"], C["drop"]
        steps = int(round((td - tl) / SIXTEENTH))
        for k in range(1, steps):
            ts, u = tl + k * SIXTEENTH, k / steps
            m = CHORDS["Dm"]["arp"][ARP_PATTERN[k % 16]]
            y = arp_note(float(mtof(m)), SIXTEENTH * 0.8, 500 + 2800 * u ** 1.5, rng_for("pulse", ts))
            self.mu(ts, y, LV["arp"] - 6 + 7 * u, pan=0.3 * np.sin(k * 0.9), delay=-8, hall=-14)
        t0 = tl + 2 * BEAT
        self.mu(t0, riser(td - DIP_LEN - t0, rng_for("lock_riser"), 50, 74, 400, 9000, curve=2.2), LV["riser"] - 3, hall=-14, r=0.004)
        self.fill(tf, td, "fill")

    # ------------------------------------------------ the two arrangements
    def arrange_github(self):
        """Cut A, 28 bars: PROMPT 1 · BOOT/WARP/DECODE 2-3 · LOGO 4 · DHH/TRACKS 5-6 ·
        LEARN 7-12 · LESSON COMPLETE 13 · KEEP IT 14-15 · PLAY 16-19 · EGGS 20-21 ·
        THEMES/WALL 22-25 · FINALE 26-28."""
        C = self.C
        tl, tm, td, tlc, tpl = C["logo_lock"], C["meet_dhh"], C["drop"], C["lesson_complete"], C["play"]
        tsl, tth, tw, twh, tfh = C["sl"], C["themes"], C["wall"], C["wall_hit"], C["final_hit"]
        tk0 = C["fireworks_end"]
        self.harmony = [
            (0.0, "Dm"), (tm, "F"), (tm + BAR, "C"),
            (td, "Dm"), (td + BAR, "Bb"), (td + 2 * BAR, "F"), (td + 3 * BAR, "C"), (td + 4 * BAR, "Dm"),
            (tlc - BAR, "Bb"), (tlc - 2 * BEAT, "C"), (tlc, "F"),
            (tk0, "Dm"), (tpl - BAR, "Bb"), (tpl - 2 * BEAT, "C"),
            (tpl, "Dm"), (tpl + BAR, "Bb"), (tpl + 2 * BAR, "F"), (tpl + 3 * BAR, "C"),
            (tsl, "Bb"), (tsl + BAR, "C"),
            (tth, "Dm"), (tth + BAR, "Bb"), (tth + 2 * BAR, "C"), (twh, "A"), (tfh, "D")]
        self.prompt()
        self.boot_warp_decode()
        self.logo_lock(tl, tm - tl)
        self.type_roll(C["tagline"], "tagline", 5)
        self.greeting(C["greeting"])
        self.fx(C["any_key"], chip(CHIP["open"], 5), "any_key", delay=-12, room=-10)
        self.log("any_key", C["any_key"], "sfx")
        self.meet_dhh()
        # LEARN BY DOING: the groove drops out under the 3.75x typing and slams back on the hero solve
        s1, s2 = C["sparkles"]
        tt = C["type_warp"]
        self.drop(td)
        self.groove(td, tt, "learn")
        self.groove(tt, s2, "lift")
        self.groove(s2, tlc, "learn")
        for t in C["card_swooshes"]:
            self.swoosh(t)
        self.sfx_tab(C["tab"])
        self.sfx_solve(s1)
        self.sfx_diag(C["diag"])
        self.sfx_hint(C["hint"])
        self.sfx_why(C["why"])
        self.sfx_rsearch(C["rsearch"])
        self.sfx_type_warp(tt, s2)
        self.sfx_solve(s2, hero=True)
        self.lesson_complete()
        # KEEP IT
        self.keep(tk0, tpl)
        self.sfx_near_miss(C["near_miss"])
        self.sfx_box_up(C["box_up"])
        self.sfx_search(C["search"])
        for i, t in enumerate(C["search_moves"]):
            self.sfx_list_tick(t, i)
        # PLAY
        self.sfx_play(tpl)
        self.groove(tpl, tsl, "play")
        for t in C["game_switches"]:
            self.sfx_game_switch(t)
        for i, t in enumerate(C["game_hits"]):
            self.sfx_game_hit(t, i)
        # EASTER EGGS
        self.groove(tsl, tth, "eggs")
        self.eggs()
        # YOUR THEME
        self.groove(tth, tw, "themes")
        self.theme_ticks()
        self.wall(0.06)
        self.finale(2.0)

    def arrange_x(self):
        """Cut B, 16 bars, its own form: HOOK 1 · LOGO 2 · LEARN 3-7 · LESSON COMPLETE 8 ·
        KEEP IT 9 · PLAY 10-11 (a chord per game) · EGGS 12 · THEMES/WALL 13-14 · FINALE 15-16."""
        C = self.C
        hooks = C["hook"]
        tl, td, tlc, tpl = C["logo_lock"], C["drop"], C["lesson_complete"], C["play"]
        tsl, tth, tw, twh, tfh = C["sl"], C["themes"], C["wall"], C["wall_hit"], C["final_hit"]
        tk0 = C["fireworks_end"]
        self.harmony = [
            (0.0, "Dm"), (hooks[1], "Bb"), (hooks[2], "C"), (tl, "Dm"),
            (td, "Dm"), (td + BAR, "Bb"), (td + 2 * BAR, "F"), (td + 3 * BAR, "C"),
            (tlc - BAR, "Bb"), (tlc - 2 * BEAT, "C"), (tlc, "F"),
            (tk0, "Bb"), (tpl - 2 * BEAT, "C"),
            (tpl, "Dm"), (tpl + 2 * BEAT, "Bb"), (tpl + BAR, "F"), (tpl + 3 * BAR / 2, "C"),
            (tsl, "Bb"), (tsl + 2 * BEAT, "C"),
            (tth, "Dm"), (tth + 2 * BEAT, "Bb"), (tw, "C"), (twh, "A"), (tfh, "D")]
        self.hook()
        self.logo_lock(tl, td - tl)
        self.type_roll(C["tagline"], "tagline", 5)
        self.greeting(C["greeting"])
        self.lock_to_drop()
        # LEARN
        s1, s2 = C["sparkles"]
        tt = C["type_warp"]
        self.drop(td)
        self.groove(td, tt, "learn")
        self.groove(tt, s2, "lift")
        self.groove(s2, tlc, "learn")
        self.sfx_tab(C["tab"])
        self.sfx_solve(s1)
        self.sfx_diag(C["diag"])
        self.sfx_hint(C["hint"])
        self.sfx_why(C["why"])
        self.sfx_type_warp(tt, s2)
        self.sfx_solve(s2, hero=True)
        self.lesson_complete()
        # KEEP IT
        self.keep(tk0, tpl)
        self.sfx_box_up(C["box_up"])
        self.sfx_search(C["search"])
        # PLAY: a game, a chord and the motif at double speed every second
        self.sfx_play(tpl)
        self.groove(tpl, tsl, "play", lead_scale=0.5)
        for t in C["game_switches"]:
            self.sfx_game_switch(t)
        for i, t in enumerate(C["game_hits"]):
            self.sfx_game_hit(t, i)
        # EASTER EGGS
        self.groove(tsl, tth, "eggs")
        self.eggs()
        # YOUR THEME
        self.groove(tth, tw, "themes", lead_scale=0.5)
        self.theme_ticks()
        self.wall(1.0 / 24)
        self.finale(1.0)

    # ------------------------------------------------ mixdown
    def mixdown(self):
        C, b = self.C, self.mx.b
        # sidechain: duck the pad/sub/arp bus on every kick
        env = np.ones(L)
        att, rel = ns(0.004), ns(0.22)
        seg = 1 - (1 - db(-9.0)) * (1 - np.concatenate([1 - ramp(att), 1 - (1 - np.linspace(0, 1, rel)) ** 2]))
        for tk in self.kicks:
            i0 = ns(tk) - att
            j0 = max(0, -i0)
            i0 = max(i0, 0)
            e = min(i0 + len(seg) - j0, L)
            env[i0:e] = np.minimum(env[i0:e], seg[j0:j0 + e - i0])

        def mix(ep, p, fb, taps):
            out = np.zeros((2, L))
            if ep + p in b:
                out += b[ep + p]
            if p == "m" and ep + "m_duck" in b:
                out += b[ep + "m_duck"] * env
            for send, rev in (("_hall", "hall"), ("_room", "room")):
                if ep + p + send in b:
                    out += 0.9 * convolve_st(b[ep + p + send], ir(rev))
            if ep + p + "_delay" in b:
                out += pingpong(b[ep + p + "_delay"], 0.375, fb, taps)
            return out

        stems = {}
        for ep in ("pre/", "post/"):
            # tame 2-5 kHz on both buses, a little air on the music, keep the very low end clean
            stems[ep] = [hp(shelf(peq(mix(ep, "m", 0.42, 7), 3400, -2.0, 0.7), 5000, 3.0), 24, 2),
                         hp(peq(mix(ep, "s", 0.40, 6), 3400, -1.5, 0.7), 60, 2)]
        music, sfx = stems["pre/"]

        # COLLAPSE: tape-stop, the width folding to mono, and a reverse swell into the silence
        tc0, tsil, tfh = C["collapse"], C["silence"], C["final_hit"]
        i0, i1 = ns(tc0), ns(tsil)
        T = tsil - tc0
        tau = tv(i1 - i0)
        src = i0 + np.cumsum((1 - tau / T) ** 1.4)
        base = np.arange(L)
        music[:, i0:i1] = np.stack([np.interp(src, base, music[c]) for c in range(2)])
        wcol = np.clip(1 - tau / T, 0, 1) ** 0.7
        for st in (music, sfx):
            m_ = 0.5 * (st[0, i0:i1] + st[1, i0:i1])
            s_ = 0.5 * (st[0, i0:i1] - st[1, i0:i1]) * wcol
            st[0, i0:i1] = m_ + s_
            st[1, i0:i1] = m_ - s_
        rs = reverse_swell(min(1.2, tsil - C["wall_hit"] - 0.05), rng_for("collapse_rev"), [45, 52, 57, 61, 64], ir("hall"), tone_lvl=0.8)
        music[:, i1 - rs.shape[1]:i1] += db(LV["collapse_swell"]) * edge(rs, 0.002, 0.004)
        # The tape-stop slides the low end down to DC. Take that out here: left in, the bus
        # filter after the saturation swings out as the collapse fades and the cut into the
        # silence is a step (it was -21.6 dBFS).
        music[:, i0:i1] = hp(music[:, i0:i1], 20, 2)

        # the breath before each big hit; the near-silence before Enter; the true silence
        r_dn, r_up, floor = ns(0.008), ns(0.002), db(DIP_DB)
        for th in self.dips:
            a0, a1 = ns(th - DIP_LEN), ns(th)
            g = np.full(a1 - a0, floor)
            g[:r_dn] = 1 - (1 - floor) * ramp(r_dn)
            g[-r_up:] = floor + (1 - floor) * ramp(r_up)
            for st in (music, sfx):
                st[:, a0:a1] *= g
        if self.gap:
            a0, a1 = ns(self.gap[0]), ns(self.gap[1])
            r, floor = ns(0.004), db(GAP_DB)
            g = np.full(a1 - a0, floor)
            g[:r] = floor + (1 - floor) * ramp(r)[::-1]
            g[-r:] = floor + (1 - floor) * ramp(r)
            for st in (music, sfx):
                st[:, a0:a1] *= g
        for st in (music, sfx):
            st[:, i1 - ns(0.005):i1] *= ramp(ns(0.005))[::-1]
            st[:, i1:] = 0.0

        # the finale: nothing before the hit, a smooth fade from `fade`, zero from `end`
        f0, f1 = ns(C["fade"]), ns(C["end"])
        for k, st in enumerate(stems["post/"]):
            assert np.abs(st[:, : ns(tfh)]).max() < 1e-9, "finale material before the final hit"
            st[:, : ns(tfh)] = 0.0                      # (the FFT convolutions leave 1e-17 there)
            st[:, f0:f1] *= 0.5 + 0.5 * np.cos(np.pi * np.arange(f1 - f0) / (f1 - f0))
            st[:, f1:] = 0.0
        music = (music + stems["post/"][0])[:, :N]
        sfx = (sfx + stems["post/"][1])[:, :N]
        # gentle saturation on the music bus (2x oversampled); its filter rings, so re-zero
        up = signal.resample_poly(music, 2, 1, axis=-1)
        music = signal.resample_poly(np.tanh(MUSIC_SAT_DRIVE * up) / MUSIC_SAT_DRIVE, 1, 2, axis=-1)[:, :N]
        music = hp(music, 20, 2)                        # tanh on asymmetric waves leaves a little DC
        music[:, i1 - ns(0.005):i1] *= ramp(ns(0.005))[::-1]    # whatever that filter holds, the silence starts from zero
        music[:, i1:ns(tfh)] = 0.0
        music[:, f1:] = 0.0
        music[:, 0] = 0.0
        return music, sfx


# =====================================================================
# MASTER: BS.1770 meter, true-peak look-ahead limiter
# =====================================================================
def k_weight(x):
    b1 = [1.53512485958697, -2.69169618940638, 1.19839281085285]
    a1 = [1.0, -1.69065929318241, 0.73248077421585]
    b2 = [1.0, -2.0, 1.0]
    a2 = [1.0, -1.99004745483398, 0.99007225036621]
    return signal.lfilter(b2, a2, signal.lfilter(b1, a1, x, axis=-1), axis=-1)


def _blocks(x, hop=0.1):
    p = np.sum(k_weight(x) ** 2, axis=0)
    w, h = ns(0.4), ns(hop)
    c = np.concatenate([[0], np.cumsum(p)])
    starts = np.arange(0, len(p) - w + 1, h)
    return starts / SR + 0.4, (c[starts + w] - c[starts]) / w


def momentary(x):
    t, ms = _blocks(x)
    return t, -0.691 + 10 * np.log10(ms + 1e-20)


def integrated(x):
    _, ms = _blocks(x)
    lk = -0.691 + 10 * np.log10(ms + 1e-20)
    rel = -0.691 + 10 * np.log10(np.mean(ms[lk > -70])) - 10
    return -0.691 + 10 * np.log10(np.mean(ms[(lk > -70) & (lk > rel)]))


def true_peak(x):
    return 20 * np.log10(np.max(np.abs(signal.resample_poly(x, 4, 1, axis=-1))) + 1e-20)


def limiter_gain(x, ceiling_db):
    """Gain envelope (<= 1) that keeps x*g under the ceiling at 4x oversampling."""
    up = np.abs(signal.resample_poly(x, 4, 1, axis=-1)).max(axis=0)
    pk = up[: (len(up) // 4) * 4].reshape(-1, 4).max(axis=1)
    pk = np.maximum(pk, np.concatenate([pk[1:], [0]]))
    pk = np.concatenate([pk, np.zeros(x.shape[1] - len(pk))])
    need = np.minimum(1.0, db(ceiling_db) / np.maximum(pk, 1e-12))
    la = ns(LIMITER_LOOKAHEAD)
    held = minimum_filter1d(need, size=la, origin=-(la // 2))   # min over [n, n+la)
    c = np.exp(-1.0 / (LIMITER_RELEASE * SR))
    o, prev = [], 0.0
    for qi in (1.0 - held).tolist():                            # instant attack, exponential release
        prev = max(prev * c, qi)
        o.append(prev)
    g = 1.0 - np.array(o)
    # trailing average over the look-ahead, so the gain is down by the time the peak arrives;
    # seeded with the first value: a cut that opens on a hit is limited from its first sample
    g = np.convolve(np.concatenate([np.full(la - 1, g[0]), g]), np.ones(la) / la, mode="valid")
    return np.minimum(g, 1.0)


def write_wav24(path, x):
    x = np.clip(x, -1.0, 1.0 - 2 ** -23)
    q = np.ascontiguousarray(np.round(x.T * (2 ** 23)).astype("<i4"))
    with wave.open(path, "wb") as w:
        w.setnchannels(2)
        w.setsampwidth(3)
        w.setframerate(SR)
        w.writeframes(q.view(np.uint8).reshape(-1, 4)[:, :3].tobytes())


def render_cut(name):
    t0 = time.time()
    sc = Score(name)
    getattr(sc, "arrange_" + name)()
    sc.check_coverage()
    print(f"  arranged: {len(sc.mx.events)} cue events, {len(sc.kicks)} kicks ({time.time() - t0:.1f} s)")
    music, sfx = sc.mixdown()
    C = sc.C.d
    pre = music + sfx
    print(f"  pre-master: peak {20 * np.log10(np.abs(pre).max()):.2f} dBFS, {integrated(pre):.2f} LUFS "
          f"(music {integrated(music):.2f}, sfx {integrated(sfx):.2f}) ({time.time() - t0:.1f} s)")
    G = db(TARGET_LUFS - integrated(pre))
    for it in range(8):
        g = limiter_gain(pre * G, CEILING_DBTP)
        li = integrated(pre * G * g)
        print(f"  master {it}: gain {20 * np.log10(G):+.2f} dB -> {li:.2f} LUFS, max GR {-20 * np.log10(g.min()):.2f} dB")
        if abs(TARGET_LUFS - li) < 0.02:
            break
        G *= db((TARGET_LUFS - li) * 1.1)
    gain = G * g
    gr = -20 * np.log10(g[: ns(C["end"])])
    top = np.argsort(gr)[::-1]
    worst = []
    for i in top:                                               # the five deepest, 0.25 s apart
        if all(abs(i - j) > SR // 4 for j in worst):
            worst.append(int(i))
        if len(worst) == 5:
            break
    print(f"  limiter: over 1 dB {100 * np.mean(gr > 1):.1f} % of the time, over 3 dB {100 * np.mean(gr > 3):.1f} %; deepest "
          + ", ".join(f"{gr[i]:.1f} dB @ {i / SR:.2f} s" for i in worst))
    fh = ns(C["final_hit"])
    print("  limiter after the final hit: " + ", ".join(f"{gr[fh + ns(d / 1000)]:.1f} dB @ +{d} ms" for d in (5, 20, 50, 100, 200, 400, 800)))
    music_o, sfx_o = music * gain, sfx * gain
    mix = music_o + sfx_o
    z0, z1, ze = ns(C["silence"]), ns(C["final_hit"]), ns(C["end"])
    for st in (mix, music_o, sfx_o):
        st[:, z0:z1] = 0.0
        st[:, ze:] = 0.0
    tm, mm = momentary(mix)
    hit = lambda t: mm[(tm >= t) & (tm <= t + 1.2)].max()
    out = (tm < C["final_hit"]) | (tm > C["final_hit"] + 1.2)
    print(f"  final: {integrated(mix):.2f} LUFS, true peak {true_peak(mix):.2f} dBTP, sample peak {20 * np.log10(np.abs(mix).max()):.2f} dBFS")
    print(f"  momentary max: final hit {hit(C['final_hit']):.2f}, logo lock {hit(C['logo_lock']):.2f}, "
          f"elsewhere {mm[out].max():.2f} @ {tm[out][np.argmax(mm[out])]:.1f} s")
    write_wav24(os.path.join(OUT_DIR, f"score-{name}.wav"), mix)
    write_wav24(os.path.join(OUT_DIR, "stems", f"{name}-music.wav"), music_o)
    write_wav24(os.path.join(OUT_DIR, "stems", f"{name}-sfx.wav"), sfx_o)
    meta = dict(cut=name, composition=CUTS[name], sr=SR, duration=sc.dur, bpm=BPM, seed=SEED,
                master_gain_db=round(20 * np.log10(G), 3), max_gain_reduction_db=round(float(-20 * np.log10(g.min())), 3),
                internal_lufs=round(float(integrated(mix)), 3), dip=dict(length=DIP_LEN, db=DIP_DB, before=sorted(sc.dips)),
                harmony=sc.harmony, cues=C, events=sorted(sc.mx.events, key=lambda e: (e["t"], e["cue"], e["stem"])))
    with open(os.path.join(OUT_DIR, f"events-{name}.json"), "w", encoding="utf-8") as f:
        json.dump(meta, f, indent=1)
    print(f"  wrote score-{name}.wav, stems/{name}-music.wav, stems/{name}-sfx.wav, events-{name}.json ({time.time() - t0:.1f} s)")


def main():
    ap = argparse.ArgumentParser(description="Render the omalearn 2.0.0 intro scores (cue times from notes/cuts.json).")
    ap.add_argument("--cut", choices=[*CUTS, "all"], default="all", help="which cut to render (default: all)")
    cut = ap.parse_args().cut
    os.makedirs(os.path.join(OUT_DIR, "stems"), exist_ok=True)
    if cut != "all":
        print(f"rendering {cut} ...")
        render_cut(cut)
        return
    # both cuts side by side, each in its own process
    procs = [(c, subprocess.Popen([sys.executable, os.path.abspath(__file__), "--cut", c],
                                  stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)) for c in CUTS]
    bad = False
    for c, p in procs:
        out, _ = p.communicate()
        print(out.rstrip())
        bad = bad or p.returncode != 0
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
