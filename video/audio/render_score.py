#!/usr/bin/env python3
"""omalearn intro score: 72 s, fully synthesized, deterministic.

Run (from anywhere):
    cache/score/venv/bin/python audio/render_score.py
Writes audio/score.wav, audio/stems/music.wav, audio/stems/sfx.wav (48 kHz, stereo,
24-bit PCM) and audio/events.json (every placed cue hit, used by audio/measure.py).

Everything here is generated from oscillators and seeded noise. No samples.
Stems: music + sfx sum to score.wav sample-for-sample (both carry the master gain
and the limiter's gain envelope; only the music bus is saturated, before the sum).

To move a hit: edit its number in CUES. Section boundaries are CUES too.
"""
import json
import os
import sys
import time
import wave
import zlib

import numpy as np
from scipy import linalg, signal

# =====================================================================
# PARAMETERS
# =====================================================================
SR = 48000
DUR = 72.0
HEAD = 6.0                   # the film opens here (cue times stay absolute); output is DUR - HEAD long
BPM = 120.0
BEAT = 60.0 / BPM            # 0.5 s
BAR = 4 * BEAT               # 2.0 s
SIXTEENTH = BEAT / 4         # 0.125 s
SEED = 20261202
TARGET_LUFS = -14.0          # integrated, BS.1770-4
CEILING_DBTP = -1.4          # limiter ceiling, true-peak aware (spec: <= -1.0 dBTP)
LIMITER_LOOKAHEAD = 0.003    # s
LIMITER_RELEASE = 0.120      # s (time constant)
MUSIC_SAT_DRIVE = 0.9        # gentle tanh on the music bus (2x oversampled)
PAD_S = 8.0                  # render headroom past DUR for tails, trimmed at the end

OUT_DIR = os.path.join(os.environ.get("OMALEARN_VIDEO_CACHE") or os.path.expanduser("~/.cache/omalearn-video"), "audio")
os.makedirs(OUT_DIR, exist_ok=True)

# ---------------------------------------------------------------------
# CUES: the picture-locked cue sheet. Seconds. One number per hit.
# ---------------------------------------------------------------------
CUES = {
    # 0-8 VOID
    "drone_full":      0.8,    # drone fade-in length from HEAD
    "heartbeat_first": 6.0,    # sub pulse every HEARTBEAT_STEP until "ignition"
    "blink_first":     6.0,    # cursor-blink tick every beat ...
    "blink_last":      8.0,    # ... through this time
    # 8-12 IGNITION
    "ignition":        8.0,    # riser start
    "keys": [8.60, 8.74, 8.86, 9.02, 9.14, 9.31, 9.44, 9.57],  # typing "omalearn"
    "pre_enter_gap":   11.88,  # near-silence from here until "enter"
    # 12 ENTER
    "enter":           12.0,   # enter key + impact; boot pulse starts
    "boot_end":        13.6,
    # 13.6-16 WARP / DECODE
    "warp":            13.6,
    "warp_peak":       14.6,
    "decode":          15.0,
    # 16 LOGO LOCK
    "logo_lock":       16.0,   # braam Dm + sub boom + bright transient
    # 20-24 MEET OMA
    "meet_oma":        20.0,   # Oma motif starts
    "robot_chirp":     20.3,
    "fill":            23.0,   # drum fill into the drop
    # 24-36 LEARN BY DOING
    "drop":            24.0,
    "sparkles":        [25.0, 27.0, 29.0],   # step solved
    "cards_learn":     [26.0, 28.0, 30.0],   # reverse swoosh lands here
    "combos":          [30.5, 31.0],
    "level_up":        32.0,
    "lesson_complete": 34.0,   # fireworks crash + pops ...
    "fireworks_end":   35.5,   # ... until here
    # 36-48 PLAY
    "play":            36.0,   # backbeat + brighter arp/lead
    "game_switches":   [38.0, 40.0, 42.0],
    "egg_sl":          44.0,   # synth train whistle
    "egg_matrix":      46.0,   # digital rain shimmer
    "egg_pops":        [47.0, 47.3],
    # 48-52 COLLECT
    "collect":         48.0,   # breakdown, low-pass opening
    "unlocks":         [48.5, 49.5, 50.5],
    # 52-62 YOUR OMARCHY
    "themes":          52.0,   # theme tick every beat ...
    "themes_half":     56.0,   # ... every half beat ...
    "themes_16th":     58.0,   # ... every 16th ...
    "wall":            60.0,   # ... wall of themes + big riser
    # 62-64 COLLAPSE
    "collapse":        62.0,
    "silence":         63.55,  # digital zero from here until "final_hit"
    # 64-72 FINALE
    "final_hit":       64.0,
    "oma_restate":     65.0,
    "end_card":        68.0,
    "tail_end":        71.8,   # digital zero from here to DUR
}
HEARTBEAT_STEP = 1.0

# Harmony, by bar (bar n starts at (n-1)*BAR). Chord holds until the next entry.
HARMONY = [
    (1, "Dm"), (10, "Bb"), (11, "F"), (12, "C"),
    (13, "Dm"), (14, "Bb"), (15, "F"), (16, "C"), (17, "Bb"), (18, "C"),
    (19, "Dm"), (20, "Bb"), (21, "F"), (22, "C"), (23, "Bb"), (24, "C"),
    (25, "Dm"), (26, "Bb"),
    (27, "Dm"), (28, "Bb"), (29, "F"), (30, "C"), (31, "Bb"), (32, "A"),
    (33, "D"),
]
CHORDS = {   # pad voicing (oct 3-4), arp tones (oct 4-5), bass root pitch class
    "Dm": dict(pad=[50, 53, 57, 62, 64], arp=[62, 65, 69, 74, 77], root=2),
    "Bb": dict(pad=[50, 53, 58, 62, 65], arp=[62, 65, 70, 74, 77], root=10),
    "F":  dict(pad=[48, 53, 57, 60, 67], arp=[60, 65, 69, 72, 77], root=5),
    "C":  dict(pad=[48, 52, 55, 60, 62], arp=[60, 64, 67, 72, 76], root=0),
    "A":  dict(pad=[49, 52, 57, 61, 64], arp=[61, 64, 69, 73, 76], root=9),
    "D":  dict(pad=[50, 54, 57, 62, 64], arp=[62, 66, 69, 74, 78], root=2),
}
ARP_PATTERN = [0, 1, 2, 3, 2, 1, 2, 4, 0, 1, 2, 3, 4, 3, 2, 1]
# Oma's motif: (offset in beats, note, length in beats). Stated in F major at
# "meet_oma", restated slow in D major at "oma_restate".
OMA_MOTIF = [(0.0, "C5", 0.5), (0.5, "F5", 0.5), (1.0, "A5", 1.0), (2.0, "G5", 0.5), (2.5, "C6", 1.5)]
OMA_ANSWER = [(4.0, "Bb5", 0.5), (4.5, "A5", 0.5), (5.0, "G5", 0.5), (5.5, "E5", 0.5)]
OMA_FINALE = [(0.0, "A4", 1.0), (1.0, "D5", 1.0), (2.0, "F#5", 1.5), (3.5, "E5", 1.0), (4.5, "A5", 1.5)]
# PLAY / THEMES lead line: per chord, (beat, note, beats)
LEAD = {
    "Dm": [(0, "A5", 1.5), (1.5, "G5", 0.5), (2, "F5", 1.0), (3, "E5", 1.0)],
    "Bb": [(0, "D5", 1.5), (1.5, "F5", 0.5), (2, "Bb5", 2.0)],
    "F":  [(0, "A5", 1.5), (1.5, "C6", 0.5), (2, "A5", 1.0), (3, "G5", 1.0)],
    "C":  [(0, "G5", 2.0), (2, "E5", 1.0), (3, "G5", 1.0)],
}
D_MINOR_SCALE = [62, 64, 65, 67, 69, 70, 72]   # D5 E5 F5 G5 A5 Bb5 C6 (midi 74.. via +12)

# Mix levels (dB, pre-master). Tuned by measurement, see report.md.
LV = dict(
    drone=-30, heartbeat=-21, blink=-50, card_swell=-29,
    riser=-17, keys=-24, rev_swell=-20,
    enter_click=-12, impact=-6, boot=-31, boot_ticks=-40,
    warp=-13, decode=-19,
    braam=-2, boom=-5, hit_transient=-12, hit_crash=-14, air_pad=-24, air=-38,
    oma_pluck=-17, oma_pad=-28, oma_sub=-22, chirp=-19, light_clicks=-32, fill=-17,
    kick=-8, sub=-14, hat=-30, clap=-17, crash=-19, arp=-24, pad=-25, lead=-24, midbass=-22,
    swoosh=-25, sparkle=-22, combo=-19, levelup_brass=-14, levelup_chime=-19, pop=-17,
    game_hit=-14, glitch=-22, whistle=-18, rain=-24,
    unlock=-20, bd_riser=-20, tick=-21, big_riser=-16, collapse_swell=-15,
    final_braam=0, final_chord=-12, final_bells=-18, oma_final=-17,
)

# =====================================================================
# BASICS
# =====================================================================
N = int(round(DUR * SR))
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


def bar_t(bar):
    return (bar - 1) * BAR


def chord_at(t):
    name = HARMONY[0][1]
    for b, c in HARMONY:
        if bar_t(b) <= t + 1e-9:
            name = c
    return name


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
# MIXER
# =====================================================================
class Mixer:
    def __init__(self):
        self.b = {}
        self.events = []

    def bus(self, name):
        if name not in self.b:
            self.b[name] = np.zeros((2, L))
        return self.b[name]

    def add(self, name, t, sig, lvl=0.0, pan=0.0, sends=None, a=0.002, r=0.002):
        sig = np.asarray(sig, float)
        st = pan_mono(sig, pan) if sig.ndim == 1 else sig
        st = edge(st, a, r)
        g = db(lvl)
        i0 = ns(t)
        j0 = 0
        if i0 < 0:
            j0, i0 = -i0, 0
        n = min(st.shape[1] - j0, L - i0)
        if n <= 0:
            return
        seg = g * st[:, j0:j0 + n]
        self.bus(name)[:, i0:i0 + n] += seg
        for sb, sl in (sends or {}).items():
            self.bus(sb)[:, i0:i0 + n] += db(sl) * seg

    def log(self, cue, t, stem, kind="hit", note=""):
        self.events.append(dict(cue=cue, t=round(float(t), 6), stem=stem, kind=kind, note=note))


# =====================================================================
# INSTRUMENTS (return mono (n,) or stereo (2, n) buffers, peak ~1)
# =====================================================================
def kick(rng, punch=1.0):
    n = ns(0.5)
    t = tv(n)
    f = 46 + 120 * np.exp(-t / 0.03) + 60 * np.exp(-t / 0.005)
    body = sine(f, n) * env_ar(n, 0.002, 0.40)
    click = lp(hp(rng.standard_normal(n), 900), 4500) * env_ar(n, 0.002, 0.010) * 0.22 * punch
    y = softclip(body + click, 1.8)
    return hp(y, 28, 2)


def sub_note(f, gate):
    n = ns(gate + 0.04)
    t = tv(n)
    y = np.sin(TWO_PI * f * t) + 0.22 * np.sin(TWO_PI * 2 * f * t) + 0.06 * np.sin(TWO_PI * 3 * f * t)
    y = softclip(0.9 * y, 1.4)
    mid = lp(saw(2 * f, n), 420, 2) * 0.28          # harmonics so laptops hear the line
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


def train_whistle(rng, dur_total=1.6):
    n = ns(dur_total)
    t = tv(n)
    blasts = [(0.0, 0.42), (0.55, 1.05)]
    y = np.zeros(n)
    doppler = 2 ** ((-0.6 * (1 / (1 + np.exp(-(t - 0.8) / 0.15)))) / 12)
    for b0, bl in blasts:
        i0 = ns(b0)
        m = ns(bl)
        tt = tv(m)
        scoop = 2 ** ((-1.0 * np.exp(-tt / 0.035)) / 12)
        vib = 1 + 0.004 * np.sin(TWO_PI * 5.6 * tt)
        amp = env_adsr(m, 0.006, 0.08, 0.75, 0.06, bl - 0.07)
        chuff = bp(rng.standard_normal(m), 900, 4000, 1) * env_ar(m, 0.002, 0.04) * 0.6
        tone = np.zeros(m)
        for note, g in (("D5", 1.0), ("F5", 0.85)):
            f = float(mtof(nm(note))) * scoop * vib * doppler[i0:i0 + m]
            ph = np.cumsum(f) / SR
            tone += g * (np.sin(TWO_PI * ph) + 0.22 * np.sin(2 * TWO_PI * ph) + 0.06 * np.sin(3 * TWO_PI * ph))
            breath = tvf(rng.standard_normal(m), f, "bp", q=9, block=64) * 0.9
            tone += g * breath
        y[i0:i0 + m] += tone * amp + chuff
    pan = np.linspace(0.75, -0.75, n)
    a = (pan + 1) * np.pi / 4
    return hp(np.stack([np.cos(a) * y, np.sin(a) * y]), 150, 2)


def firework_pop(rng, crackle=0.6):
    n = ns(1.2)
    t = tv(n)
    pop = bp(rng.standard_normal(n), 500, 2600, 1) * env_ar(n, 0.002, 0.035)
    thump = sine(140 * (1 + np.exp(-t / 0.01)), n) * env_ar(n, 0.002, 0.10)
    y = pan_mono(0.9 * pop + 0.7 * thump, rng.uniform(-0.4, 0.4))
    k = int(40 * crackle)
    for _ in range(k):
        st = rng.uniform(0.12, 0.95) ** 1.3
        i0 = ns(st)
        m = ns(0.004)
        if i0 + m >= n:
            continue
        g = rng.uniform(0.15, 0.5) * (1 - st)
        grain = hp(rng.standard_normal(m), 2500, 1) * np.hanning(m) * g
        y[:, i0:i0 + m] += pan_mono(grain, rng.uniform(-0.9, 0.9))
    return y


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


def robot_chirp(rng):
    n = ns(0.34)
    t = tv(n)
    y = np.zeros(n)
    m1 = ns(0.09)
    f1 = 900 * 2 ** (t[:m1] / 0.09)
    y[:m1] += (sine(f1, m1) + 0.25 * sine(2 * f1, m1)) * env_adsr(m1, 0.003, 0.05, 0.8, 0.01, 0.08)
    i2, m2 = ns(0.12), ns(0.2)
    tt = tv(m2)
    f2 = 1500 - 500 * np.sin(np.pi * tt / 0.2) + 90 * np.sin(TWO_PI * 18 * tt)
    y[i2:i2 + m2] += (sine(f2, m2) + 0.3 * sine(2 * f2, m2)) * env_adsr(m2, 0.003, 0.1, 0.75, 0.02, 0.18)
    y *= 0.7 + 0.3 * np.sin(TWO_PI * 62 * t)
    return lp(y, 7000, 2)


# =====================================================================
# ARRANGEMENT
# =====================================================================
def render():
    C = CUES
    mx = Mixer()
    t_start = time.time()
    HALL = fdn_ir(4.8, rt60_dc=3.0, rt60_hf=1.3, predelay=0.024, dmin_ms=31, dmax_ms=97, key="hall")
    ROOM = fdn_ir(1.6, rt60_dc=0.85, rt60_hf=0.45, predelay=0.008, dmin_ms=13, dmax_ms=41, key="room")
    ROOM = ROOM[:, : ns(1.6)]

    def mu(t, sig, lvl, pan=0.0, hall=None, room=None, delay=None, bus="m", **k):
        sends = {}
        if hall is not None: sends["m_hall"] = hall
        if room is not None: sends["m_room"] = room
        if delay is not None: sends["m_delay"] = delay
        if bus == "m_bd":
            sends = {}      # breakdown bus is filtered as a whole; its sends are added post-filter
        mx.add(bus, t, sig, LV[lvl] if isinstance(lvl, str) else lvl, pan, sends, **k)

    def fx(t, sig, lvl, pan=0.0, hall=None, room=None, delay=None, **k):
        sends = {}
        if hall is not None: sends["s_hall"] = hall
        if room is not None: sends["s_room"] = room
        if delay is not None: sends["s_delay"] = delay
        mx.add("s", t, sig, LV[lvl] if isinstance(lvl, str) else lvl, pan, sends, **k)

    # ------------------------------------------------ 0-8 VOID
    t_ig = C["ignition"]
    n = ns(C["pre_enter_gap"])
    t = tv(n)
    rng = rng_for("drone")
    dr = np.zeros((2, n))
    for m, g, p in ((26, 1.0, 0.0), (38, 0.7, -0.3), (38.07, 0.7, 0.3), (45, 0.35, 0.15), (50, 0.18, -0.2)):
        lfo = 1 + 0.25 * np.sin(TWO_PI * (0.07 + 0.03 * g) * t + rng.uniform(0, TWO_PI))
        dr += pan_mono(saw(float(mtof(m)), n, rng.random()) * g * lfo, p)
    dr = lp(dr, 260, 4)
    dr = softclip(dr * 0.6, 1.3)
    dr += 0.6 * pan_mono(np.sin(TWO_PI * float(mtof(38)) * t), 0.0)     # D2 body (laptop-audible)
    fade = np.clip((t - HEAD) / C["drone_full"], 0, 1)
    dr *= (0.5 - 0.5 * np.cos(np.pi * fade))
    swell_out = np.clip((t - (C["pre_enter_gap"] - 1.2)) / 1.2, 0, 1)
    dr *= 1 - 0.85 * swell_out
    mu(0.0, dr, "drone", hall=-14, a=0.002, r=0.005)

    k = 0
    while C["heartbeat_first"] + k * HEARTBEAT_STEP < t_ig - 1e-6:
        th = C["heartbeat_first"] + k * HEARTBEAT_STEP
        hb = sub_boom(55.0, 0.6, 1.6)
        hb2 = np.zeros_like(hb)
        dd = ns(0.19)
        hb2[dd:] = 0.45 * hb[: len(hb) - dd]
        mu(th, lp(hb + hb2, 400, 2), "heartbeat")
        mx.log("heartbeat", th, "music")
        k += 1

    k = 0
    while C["blink_first"] + k * BEAT <= C["blink_last"] + 1e-6:
        tb = C["blink_first"] + k * BEAT
        y = chime(1760.0, 0.09, 0.6)
        fx(tb, y, "blink", pan=0.1, room=-6)
        mx.log("blink", tb, "sfx")
        k += 1

    # ------------------------------------------------ 8-12 IGNITION
    gap = C["pre_enter_gap"]
    rng = rng_for("ign_riser")
    r = riser(gap - t_ig, rng, 38, 62, 300, 7000)
    mu(t_ig, r, "riser", hall=-12, r=0.004)
    for i, tk in enumerate(C["keys"]):
        y = keyclick(rng_for("key", tk, i))
        fx(tk, y, "keys", pan=-0.1 + 0.03 * i, room=-10)
        mx.log("key", tk, "sfx")
    rng = rng_for("ign_rev")
    rs = reverse_swell(1.5, rng, [50, 57, 62, 65], HALL)
    mu(gap - rs.shape[1] / SR, rs, "rev_swell", a=0.002, r=0.003)
    mx.log("reverse_swell_end", gap, "music", "end")

    # ------------------------------------------------ 12 ENTER
    te = C["enter"]
    fx(te, keyclick(rng_for("enter_key"), big=True), "enter_click", room=-8)
    mx.log("enter_click", te, "sfx")
    rng = rng_for("impact")
    imp = msum((1.0, sub_boom(36.7, 1.6, 3.0)), (0.5, bright_transient(rng)), (0.5, tom(65.4, rng)))
    mu(te, imp, "impact", hall=-10)
    mx.log("enter_impact", te, "music")
    k = 0
    pent = [74, 81, 77, 84, 79, 74, 86, 81]
    while te + k * SIXTEENTH < C["boot_end"] - 1e-6:
        tb = te + k * SIXTEENTH
        rng = rng_for("boot", tb)
        f = float(mtof(pent[k % len(pent)] - (12 if k % 4 == 0 else 0)))
        nn = ns(0.05)
        y = lp(pulse(f, nn, 0.25, 0.0), 3200, 2) * env_ar(nn, 0.002, 0.04)
        mu(tb, y, "boot", pan=0.35 * (1 if k % 2 else -1), delay=-10)
        if rng.random() < 0.7:
            tt_ = tb + SIXTEENTH * rng.choice([0.25, 0.5, 0.75])
            nn = ns(0.012)
            fx(tt_, hp(rng.standard_normal(nn), 8000, 2) * env_ar(nn, 0.002, 0.006), "boot_ticks", pan=rng.uniform(-0.7, 0.7))
        k += 1

    # ------------------------------------------------ 13.6-16 WARP + DECODE
    tw, tp, td = C["warp"], C["warp_peak"], C["decode"]
    rng = rng_for("warp")
    nn = ns(td - tw + 0.15)
    tt = tv(nn)
    pk = tp - tw
    nz = rng.standard_normal((2, nn))
    fcw = np.where(tt < pk, 220 * (7500 / 220) ** ((tt / pk) ** 1.3), 7500 * (9000 / 7500) ** np.clip((tt - pk) / (nn / SR - pk), 0, 1))
    w = tvf(nz, fcw, "bp", q=1.4, block=64)
    fm = np.where(tt < pk, 70 * (900 / 70) ** ((tt / pk) ** 1.6), 900 * 1.2 ** ((tt - pk) / 0.4))
    tone = np.stack([saw(fm * 0.996, nn, 0.1), saw(fm * 1.004, nn, 0.6)])
    tone = tvf(tone, np.minimum(fm * 3, 6000), "lp", q=1.1, block=64)
    amp = np.where(tt < pk, db(-30 * (1 - (tt / pk) ** 2)), db(-20 * ((tt - pk) / (nn / SR - pk))))
    wid = np.where(tt < pk, 0.3 + 1.3 * tt / pk, 1.6)
    y = (0.9 * w + 0.35 * tone) * amp
    m_ = 0.5 * (y[0] + y[1]); s_ = 0.5 * (y[0] - y[1]) * wid
    y = hp(np.stack([m_ + s_, m_ - s_]), 120, 2)
    fx(tw, y, "warp", hall=-10, r=0.01)
    mx.log("warp_peak", tp, "sfx", "peak")

    rng = rng_for("decode")
    seg = td + (C["logo_lock"] - td) - 0.03
    dec_n = ns(seg - td)
    dec = np.zeros((2, dec_n))
    times = np.concatenate([[0.0], np.sort(rng.uniform(0.04, seg - td - 0.06, 15))])
    for i, ct in enumerate(times):
        cl = rng.uniform(0.02, 0.06)
        m = ns(cl)
        tt = tv(m)
        f0, f1 = rng.uniform(600, 3200), rng.uniform(600, 3200)
        ch = sine(f0 * (f1 / f0) ** (tt / cl), m) * env_ar(m, 0.002, cl * 1.5)
        ch = crush(ch, int(rng.integers(3, 10)), int(rng.integers(4, 7)))
        ch = lp(ch, 8500, 2) * (1.0 if i == 0 else rng.uniform(0.4, 0.9))
        i0 = ns(ct)
        e = min(i0 + m, dec_n)
        dec[:, i0:e] += pan_mono(ch[: e - i0], 0.0 if i == 0 else rng.uniform(-0.8, 0.8))
    for _ in range(110):
        gt = rng.uniform(0, seg - td - 0.02) ** 0.8 * (seg - td - 0.02) ** 0.2
        m = ns(rng.uniform(0.005, 0.014))
        f = rng.uniform(4000, 9000)
        gr = np.sin(TWO_PI * f * tv(m)) * np.hanning(m) * rng.uniform(0.05, 0.22)
        i0 = ns(gt)
        e = min(i0 + m, dec_n)
        dec[:, i0:e] += pan_mono(gr[: e - i0], rng.uniform(-1, 1))
    fx(td, hp(dec, 150, 2), "decode", room=-8, hall=-14, r=0.004)
    mx.log("decode", td, "sfx")

    # ------------------------------------------------ 16 LOGO LOCK
    tl = C["logo_lock"]
    rng = rng_for("braam1")
    dur = 5.5
    tt = tv(ns(dur))
    fc = 250 + 350 * np.exp(-tt / 3) + 2300 * (1 - np.exp(-tt / 0.02)) * np.exp(-tt / 0.6)
    b = brass([38, 45, 50, 53, 57], dur, rng, fc)
    b *= (1 + 0.35 * np.exp(-tt / 0.15)) * env_adsr(len(tt), 0.005, 2.5, 0.35, 1.6, dur - 1.7)
    mu(tl, hp(b, 35, 2), "braam", hall=-9)
    mu(tl, pan_mono(sub_boom(36.7, 3.2, 2.4), 0), "boom")
    mu(tl, bright_transient(rng), "hit_transient", hall=-8)
    mu(tl, crash(rng_for("crash_logo")), "hit_crash", hall=-10)
    mx.log("logo_lock", tl, "music")
    # airy pad 16-20
    for k_, ch in enumerate(["Dm", "Bb"]):
        t0 = tl + k_ * BAR
        rng = rng_for("airpad", t0)
        dur = BAR + 1.6
        nn = ns(dur)
        tt = tv(nn)
        p = supersaw(CHORDS[ch]["pad"], dur, rng, voices=7, detune=16, cutoff=2200)
        env = env_adsr(nn, 0.6 if k_ == 0 else 0.35, 1.0, 1.0, 1.0, BAR + 0.1)
        mu(t0, width(p * env, 1.6), "air_pad", hall=-4)
        nz = bp(rng.standard_normal((2, nn)), 5000, 10000, 2) * env * (1 + 0.3 * np.sin(TWO_PI * 0.4 * tt))
        mu(t0, nz, "air", hall=-6)

    # ------------------------------------------------ 20-24 MEET OMA
    to = C["meet_oma"]
    for (b_, note, ln) in OMA_MOTIF + OMA_ANSWER:
        tn = to + b_ * BEAT
        rng = rng_for("oma", tn)
        f = float(mtof(nm(note)))
        mu(tn, pluck(f, rng, t60=0.8 + 0.25 * ln), "oma_pluck", pan=0.15 * np.sin(b_), delay=-9, hall=-14)
        mx.log("oma_motif_note", tn, "music", "hit", note)
    for k_, ch in enumerate(["F", "C"]):
        t0 = to + k_ * BAR
        rng = rng_for("omapad", t0)
        nn = ns(BAR + 0.8)
        p = supersaw(CHORDS[ch]["pad"], BAR + 0.8, rng, voices=5, detune=9, cutoff=1300)
        mu(t0, p * env_adsr(nn, 0.25, 1.0, 1.0, 0.6, BAR), "oma_pad", hall=-8)
        mu(t0 + BEAT, sub_note(bass_freq(CHORDS[ch]["root"]), BAR - BEAT - 0.03), "oma_sub")
    fx(C["robot_chirp"], robot_chirp(rng_for("chirp")), "chirp", pan=0.2, delay=-12, room=-10)
    mx.log("robot_chirp", C["robot_chirp"], "sfx")
    k = 0
    while to + k * (BEAT / 2) < C["fill"] - 1e-6:
        tc = to + k * (BEAT / 2)
        rng = rng_for("lclick", tc)
        nn = ns(0.05)
        tt = tv(nn)
        y = (np.sin(TWO_PI * 950 * tt) + 0.5 * np.sin(TWO_PI * 2210 * tt)) * env_ar(nn, 0.002, 0.03)
        y += hp(rng.standard_normal(nn), 6000, 2) * env_ar(nn, 0.002, 0.008) * 0.4
        mu(tc, y, LV["light_clicks"] + (0 if k % 2 else -5), pan=0.4 * (1 if k % 4 < 2 else -1), room=-6)
        k += 1
    # fill into the drop
    tf = C["fill"]
    tdrop = C["drop"]
    hits = [tf + i * SIXTEENTH for i in range(4)] + [tf + BEAT + i * SIXTEENTH / 2 for i in range(7)]
    for i, th in enumerate(hits):
        v = 0.35 + 0.65 * (i / len(hits))
        mu(th, snare(rng_for("fill_sn", th), v), "fill", pan=0.1, room=-8)
    for i, (th, f) in enumerate(((tf + 2 * BEAT - SIXTEENTH * 0, 110.0), (tf + 2.5 * BEAT, 82.4), (tf + 3 * BEAT, 65.4), (tf + 3.5 * BEAT, 55.0))):
        if th < tdrop - 0.02:
            mu(th, tom(f, rng_for("fill_tom", th)), LV["fill"] + 2, pan=0.4 - 0.27 * i, room=-8)
    rng = rng_for("fill_riser")
    r = riser(tdrop - 0.05 - (tf - BAR / 2), rng, 50, 74, 400, 9000, curve=2.2)
    mu(tf - BAR / 2, r, LV["riser"] - 4, hall=-14, r=0.004)

    # ------------------------------------------------ GROOVE helpers
    kicks = []

    def groove_bar(t0, sect, bus_melo="m_duck"):
        ch = chord_at(t0 + 0.01)
        cd = CHORDS[ch]
        rngb = rng_for("bar", t0, sect)
        full = sect in ("learn", "play", "themes", "collapse")
        if full:
            for bt in range(4):
                tk = t0 + bt * BEAT
                kicks.append(tk)
                mu(tk, kick(rng_for("kick", tk)), "kick")
        # sub bass (ducked)
        mu(t0, sub_note(bass_freq(cd["root"]), BAR - 0.03), "sub", bus="m_duck")
        # hats
        for s in range(16):
            ts = t0 + s * SIXTEENTH
            if sect == "learn":
                if s % 4 == 0:
                    continue
                lvl = LV["hat"] + (0 if s % 4 == 2 else -9)
            elif sect == "collect":
                if s % 4 != 2:
                    continue
                lvl = LV["hat"] - 2
            elif sect in ("play", "themes", "collapse"):
                lvl = LV["hat"] + (0 if s % 4 == 2 else -7 if s % 2 else -4)
            else:
                continue
            open_ = sect in ("themes", "collapse") and s % 4 == 2
            mu(ts, hat(rng_for("hat", ts), open_), lvl - (5 if open_ else 0), pan=0.25, room=-14)
        # backbeat
        if sect in ("play", "themes", "collapse"):
            for bt in (1, 3):
                tc = t0 + bt * BEAT
                mu(tc, clap(rng_for("clap", tc)), "clap", pan=-0.05, room=-6, hall=-16)
        # pad
        pad_lvl = {"learn": LV["pad"], "play": LV["pad"] + 1, "collect": LV["pad"] + 2,
                   "themes": LV["pad"] + 3, "collapse": LV["pad"] + 3}[sect]
        nn = ns(BAR + 0.5)
        p = supersaw(cd["pad"], BAR + 0.5, rngb, voices=7, detune=15,
                     cutoff=2600 if sect in ("themes", "collapse") else 1900)
        mu(t0, width(p * env_adsr(nn, 0.02, 1.0, 1.0, 0.35, BAR), 1.4), pad_lvl, bus=bus_melo, hall=-10)
        # arp
        cut = {"learn": 1500, "play": 2800, "collect": 2600, "themes": 3600, "collapse": 3600}[sect]
        for s in range(16):
            ts = t0 + s * SIXTEENTH
            m = cd["arp"][ARP_PATTERN[s]] + (12 if sect == "themes" and s % 8 == 7 else 0)
            y = arp_note(float(mtof(m)), SIXTEENTH * 0.8, cut * (1.0 if s % 4 == 0 else 0.75), rng_for("arp", ts))
            lv = LV["arp"] + (1 if s % 4 == 0 else -1) + (2 if sect in ("play", "themes", "collapse") else 0)
            mu(ts, y, lv, pan=0.3 * np.sin(s * 0.9), bus=bus_melo, delay=-7, hall=-16)
        # offbeat mid-bass
        if sect in ("play", "themes", "collapse"):
            fb = bass_freq(cd["root"]) * 2
            for bt in range(4):
                tm = t0 + bt * BEAT + BEAT / 2
                mu(tm, midbass(fb, SIXTEENTH * 1.3, rng_for("mb", tm)), "midbass")
        # lead
        if sect in ("play", "themes") and ch in LEAD:
            for (bb, note, ln) in LEAD[ch]:
                tn = t0 + bb * BEAT
                f = float(mtof(nm(note) + (12 if sect == "themes" else 0)))
                mu(tn, lead_note(f, ln * BEAT - 0.04, rng_for("lead", tn), 2400 if sect == "play" else 3000),
                   "lead", pan=-0.15, delay=-6, hall=-12)

    # ------------------------------------------------ 24-36 LEARN
    tdrop = C["drop"]
    for i in range(int(round((C["play"] - tdrop) / BAR))):
        groove_bar(tdrop + i * BAR, "learn")
    mu(tdrop, crash(rng_for("crash_drop")), "crash", hall=-12)
    mx.log("drop", tdrop, "music")
    sparkle_chords = {"Dm": ["F5", "A5", "C6"], "Bb": ["F5", "Bb5", "D6"], "F": ["A5", "C6", "F6"], "C": ["G5", "C6", "E6"]}
    for ts in C["sparkles"]:
        notes = sparkle_chords.get(chord_at(ts), ["F5", "A5", "C6"])
        rng = rng_for("sparkle", ts)
        y = np.zeros(ns(1.6))
        for i, nt in enumerate(notes):
            c = chime(float(mtof(nm(nt))), 0.9, 0.8, rng)
            i0 = ns(i * 0.06)
            y[i0:i0 + len(c)] += c[: len(y) - i0] * (0.8 + 0.1 * i)
        nn = len(y)
        y += hp(rng.standard_normal(nn), 8000, 2) * env_ar(nn, 0.002, 0.25) * 0.2
        fx(ts, y, "sparkle", pan=0.2, delay=-8, hall=-12)
        mx.log("sparkle", ts, "sfx")
    for tcard in C["cards_learn"]:
        rng = rng_for("swoosh", tcard)
        d = 0.6
        cr = crash(rng, dur=d, t60=d * 0.9)[:, ::-1]
        cr = hp(cr, 900, 2)
        fx(tcard - d, cr, "swoosh", hall=-14, a=0.01, r=0.002)
        mx.log("card_swoosh", tcard, "sfx", "end")
    for i, tcmb in enumerate(C["combos"]):
        rng = rng_for("combo", tcmb)
        base = [nm("G5"), nm("C6"), nm("E6")] if i == 0 else [nm("C6"), nm("E6"), nm("G6")]
        nn = ns(0.7)
        tt = tv(nn)
        st = np.zeros(nn)
        for m in base:
            st += saw(float(mtof(m - 12)), nn, rng.random())
        st = tvf(st / 3, 600 + 4000 * np.exp(-tt / 0.06), "lp", q=1.0, block=32) * env_ar(nn, 0.002, 0.35)
        blip = sine(float(mtof(base[0])) * 2 ** (np.minimum(tt / 0.07, 1.0)), nn) * env_ar(nn, 0.002, 0.12)
        ch = sum(chime(float(mtof(m)), 0.6, 0.7, rng)[:nn] for m in base) / 2
        y = hp(0.6 * st + 0.35 * blip + 0.5 * ch, 150, 2)
        fx(tcmb, y, LV["combo"] + 2.5 * i, pan=0.1, delay=-9, hall=-12)
        mx.log("combo", tcmb, "sfx")
    tlu = C["level_up"]
    rng = rng_for("levelup")
    dur = 2.4
    tt = tv(ns(dur))
    fc = 400 + 2600 * (1 - np.exp(-tt / 0.5))
    bsw = brass([nm("Bb3"), nm("D4"), nm("F4"), nm("Bb4")], dur, rng, fc, scoop=-20, drive=1.6, spread=0.8)
    bsw *= env_adsr(len(tt), 0.08, 2.0, 0.7, 0.6, dur - 0.7)
    mu(tlu, hp(bsw, 120, 2), "levelup_brass", hall=-8, bus="m_duck")
    mu(tlu, crash(rng_for("crash_lu")), "crash", hall=-12)
    y = np.zeros(ns(2.0))
    for i, nt in enumerate(["Bb5", "D6", "F6", "Bb6"]):
        c = chime(float(mtof(nm(nt))), 1.3, 0.8, rng)
        i0 = ns(i * 0.05)
        y[i0:i0 + len(c)] += c[: len(y) - i0]
    fx(tlu, y, "levelup_chime", delay=-8, hall=-10)
    mx.log("level_up", tlu, "sfx")
    tlc = C["lesson_complete"]
    mu(tlc, crash(rng_for("crash_lc"), dur=3.0), LV["crash"] + 1, hall=-10)
    fx(tlc, firework_pop(rng_for("fw", tlc), 0.9), "pop", hall=-10)
    mx.log("lesson_complete", tlc, "sfx")
    rng = rng_for("fireworks")
    span = C["fireworks_end"] - tlc
    for i, frac in enumerate(sorted(rng.uniform(0.15, 0.85, 4))):
        tpp = tlc + frac * span
        fx(tpp, firework_pop(rng_for("fw", tpp), 0.6), LV["pop"] - 4 - 2 * i, hall=-10)

    # ------------------------------------------------ 36-48 PLAY
    tpl = C["play"]
    for i in range(int(round((C["collect"] - tpl) / BAR))):
        groove_bar(tpl + i * BAR, "play")
    mu(tpl, crash(rng_for("crash_play")), "crash", hall=-12)
    for tg in C["game_switches"]:
        rng = rng_for("game", tg)
        h = msum((0.8, tom(98.0, rng)), (0.45, bright_transient(rng)))
        fx(tg, h, "game_hit", room=-6)
        fx(tg + 0.015, glitch_swish(rng), "glitch", room=-10)
        mx.log("game_switch", tg, "sfx")
    fx(C["egg_sl"], train_whistle(rng_for("sl")), "whistle", hall=-9)
    mx.log("egg_sl", C["egg_sl"], "sfx")
    rng = rng_for("matrix")
    tm = C["egg_matrix"]
    nn = ns(1.6)
    rain = np.zeros((2, nn))
    pent_hi = [86, 89, 91, 93, 96, 98]
    times = np.concatenate([[0.0], np.sort(rng.uniform(0.02, 1.0, 34) ** 1.4)])
    for i, gt in enumerate(times):
        m = pent_hi[int(np.clip(5 - gt * 5 + rng.uniform(-1, 1), 0, 5))] - 12 * (gt > 0.6)
        c = chime(float(mtof(m)), 0.16, 0.5, rng) * (1.0 if i == 0 else rng.uniform(0.3, 0.7))
        i0 = ns(gt)
        e = min(i0 + len(c), nn)
        rain[:, i0:e] += pan_mono(c[: e - i0], 0.0 if i == 0 else rng.uniform(-0.9, 0.9))
    sh = bp(rng.standard_normal((2, nn)), 7000, 11000, 2)
    gates = (rng.random((2, nn // ns(0.008) + 1)) < 0.35).repeat(ns(0.008), axis=1)[:, :nn]
    gates = signal.lfilter([0.05], [1, -0.95], gates.astype(float), axis=-1)
    rain += 0.5 * sh * gates * env_ar(nn, 0.002, 1.2)
    fx(tm, rain, "rain", delay=-8, hall=-9)
    mx.log("egg_matrix", tm, "sfx")
    for i, tpp in enumerate(C["egg_pops"]):
        fx(tpp, firework_pop(rng_for("egg_pop", tpp), 0.8), LV["pop"] - 2 * i, hall=-10)
        mx.log("egg_pop", tpp, "sfx")

    # ------------------------------------------------ 48-52 COLLECT (breakdown)
    tcol = C["collect"]
    for i in range(int(round((C["themes"] - tcol) / BAR))):
        groove_bar(tcol + i * BAR, "collect", bus_melo="m_bd")
    unlock_sets = [["D6", "F6", "A6"], ["F6", "A6", "C7"], ["A6", "C7", "D7"]]
    for i, tu in enumerate(C["unlocks"]):
        rng = rng_for("unlock", tu)
        y = np.zeros(ns(1.4))
        for j, nt in enumerate(unlock_sets[i % 3]):
            c = chime(float(mtof(nm(nt) - 12)), 0.8, 0.85, rng)
            i0 = ns(j * 0.045)
            y[i0:i0 + len(c)] += c[: len(y) - i0] * (0.85 + 0.08 * j)
        nn = len(y)
        y += bp(rng.standard_normal(nn), 2000, 6000, 1) * env_ar(nn, 0.002, 0.01) * 0.3
        fx(tu, y, LV["unlock"] + i, pan=0.15 * (i - 1), delay=-8, hall=-12)
        mx.log("unlock", tu, "sfx")
    rng = rng_for("bd_riser")
    tth = C["themes"]
    r = riser(tth - 0.04 - (tth - BAR), rng, 50, 74, 300, 9000, curve=2.0)
    mu(tth - BAR, r, "bd_riser", hall=-12, r=0.004)
    for i in range(8):
        th = tth - BEAT * 2 + i * SIXTEENTH
        if th < tth - 0.03:
            mu(th, snare(rng_for("bd_sn", th), 0.3 + 0.7 * i / 8), LV["fill"] - 2, room=-8)

    # ------------------------------------------------ 52-62 YOUR OMARCHY
    twall = C["wall"]
    for i in range(int(round((twall - tth) / BAR))):
        groove_bar(tth + i * BAR, "themes")
    mu(tth, crash(rng_for("crash_themes")), "crash", hall=-12)
    mx.log("themes_downbeat", tth, "music")
    # wall bar: kick + hats + pad + riser
    t0 = twall
    cd = CHORDS[chord_at(t0 + 0.01)]
    for bt in range(4):
        tk = t0 + bt * BEAT
        kicks.append(tk)
        mu(tk, kick(rng_for("kick", tk)), LV["kick"] - 1 - bt * 0.5)
    mu(t0, sub_note(bass_freq(cd["root"]), BAR - 0.03), "sub", bus="m_duck")
    nn = ns(BAR + 0.3)
    p = supersaw(cd["pad"], BAR + 0.3, rng_for("wallpad"), voices=7, detune=16,
                 cutoff=np.linspace(1500, 6000, nn))
    mu(t0, width(p * env_adsr(nn, 0.02, 1.0, 1.0, 0.2, BAR), 1.5), LV["pad"] + 4, bus="m_duck", hall=-10)
    rng = rng_for("big_riser")
    tcol2 = C["collapse"]
    r = riser(tcol2 - twall, rng, 50, 86, 300, 10000, curve=1.6)
    mu(twall, r, "big_riser", hall=-10, r=0.003)
    for i in range(24):
        th = twall + (i * SIXTEENTH if i < 8 else BAR / 2 + (i - 8) * SIXTEENTH / 2)
        if th < tcol2 - 0.02:
            mu(th, snare(rng_for("wall_sn", th), 0.3 + 0.7 * i / 24), LV["fill"] - 1, pan=0.1, room=-8)
    # theme ticks (sfx): every beat, half beat, 16th
    tick_times = []
    for (a_, b_, step, t60, stab) in ((tth, C["themes_half"], BEAT, 0.09, True),
                                      (C["themes_half"], C["themes_16th"], BEAT / 2, 0.07, True),
                                      (C["themes_16th"], twall, SIXTEENTH, 0.05, False)):
        k = 0
        while a_ + k * step < b_ - 1e-6:
            tick_times.append((a_ + k * step, t60, stab))
            k += 1
    for i, (tk_, t60, stab) in enumerate(tick_times):
        m = D_MINOR_SCALE[i % 7] + 12 + (12 if (i // 7) % 2 and not stab else 0)
        fx(tk_, theme_tick(m, rng_for("tick", tk_), t60, stab), LV["tick"] - (2 if not stab else 0),
           pan=0.35 * np.sin(i * 1.7), room=-10)
        mx.log("theme_tick", tk_, "sfx", "hit", f"midi {m}")
    # wall of themes: 32nd-note shimmer of tiny ticks under the riser
    k = 0
    while twall + k * SIXTEENTH / 2 < tcol2 - 0.03:
        tk_ = twall + k * SIXTEENTH / 2
        m = D_MINOR_SCALE[k % 7] + 24
        fx(tk_, theme_tick(m, rng_for("wall_tick", tk_), 0.03, False), LV["tick"] - 12 + 6 * (k / 32), pan=np.sin(k * 2.3) * 0.8)
        k += 1

    # ------------------------------------------------ 62-64 COLLAPSE (source material; tape-stop later)
    groove_bar(tcol2, "collapse")

    # ------------------------------------------------ 64 FINAL HIT
    tfh = C["final_hit"]
    rng = rng_for("braam2")
    dur = 7.0
    tt = tv(ns(dur))
    fc = 260 + 450 * np.exp(-tt / 3) + 2600 * (1 - np.exp(-tt / 0.02)) * np.exp(-tt / 0.7)
    b = brass([38, 45, 50, 57, 62], dur, rng, fc, drive=2.4)
    b *= (1 + 0.35 * np.exp(-tt / 0.15)) * env_adsr(len(tt), 0.005, 3.0, 0.3, 2.0, dur - 2.2)
    mu(tfh, hp(b, 35, 2), "final_braam", hall=-8)
    mu(tfh, pan_mono(sub_boom(36.7, 4.0, 2.4), 0), "boom")
    mu(tfh, bright_transient(rng), LV["hit_transient"] + 1, hall=-8)
    mu(tfh, crash(rng_for("crash_final"), dur=4.5, t60=3.4), LV["hit_crash"] + 1, hall=-8)
    endc = C["end_card"]
    dur = C["tail_end"] - tfh
    nn = ns(dur)
    tt = tv(nn)
    bloom = 900 * (6000 / 900) ** np.clip(tt / 3.0, 0, 1)
    close = np.clip((tt - (endc - tfh)) / (C["tail_end"] - endc - 0.5), 0, 1)
    fcb = bloom * (1 - close) + 500 * close
    p = supersaw(CHORDS["D"]["pad"] + [74, 78, 81], dur, rng, voices=7, detune=13, cutoff=fcb, q=0.6)
    envp = env_adsr(nn, 0.006, 1.5, 0.75, 1.6, endc - tfh + 0.6) * (1 + 0.25 * np.sin(np.pi * np.clip(tt / 4, 0, 1)))
    mu(tfh, width(p * envp, 1.5), "final_chord", hall=-4)
    y = np.zeros(ns(3.0))
    for i, nt in enumerate(["D6", "A6", "F#6", "D7"]):
        c = chime(float(mtof(nm(nt))), 2.4, 0.8, rng)
        i0 = ns(i * 0.03)
        y[i0:i0 + len(c)] += c[: len(y) - i0]
    mx.add("s", tfh, y, LV["final_bells"], 0.0, {"s_hall": -4, "s_delay": -10})
    mx.log("final_hit", tfh, "music")
    tor = C["oma_restate"]
    for (b_, note, ln) in OMA_FINALE:
        tn = tor + b_ * BEAT
        rng = rng_for("omaF", tn)
        f = float(mtof(nm(note)))
        y = pluck(f, rng, t60=1.6 + 0.4 * ln, bright=0.7)
        ch = chime(2 * f, 1.4, 0.6, rng)
        m = min(len(y), len(ch))
        y[:m] += 0.35 * ch[:m]
        mu(tn, y, "oma_final", pan=0.5 * np.sin(1.3 * b_ + 0.5), delay=-5, hall=-6)
        mx.log("oma_restate_note", tn, "music", "hit", note)
    rng = rng_for("endcard")
    nn = ns(C["tail_end"] - endc)
    low = pan_mono(np.sin(TWO_PI * float(mtof(38)) * tv(nn)) * env_adsr(nn, 0.4, 1.0, 1.0, 1.5, 2.0), 0)
    mu(endc, low, LV["oma_sub"] - 2)

    print(f"  arrangement rendered ({time.time() - t_start:.1f} s)")

    # =================================================================
    # MIX
    # =================================================================
    b = mx.b
    # sidechain: duck pad/sub/arp bus on every kick
    env = np.ones(L)
    att, rel = ns(0.004), ns(0.22)
    shape = np.concatenate([1 - ramp(att), (1 - (1 - np.linspace(0, 1, rel)) ** 2)])
    depth = 1 - db(-9.0)
    for tk in kicks:
        i0 = ns(tk) - att
        seg = 1 - depth * (1 - shape)
        e = min(i0 + len(seg), L)
        env[i0:e] = np.minimum(env[i0:e], seg[: e - i0])
    duck = b["m_duck"] * env
    # breakdown bus: low-pass opening 48 -> 52
    tcol, tth = C["collect"], C["themes"]
    i0, i1 = ns(tcol - 0.05), ns(tth + 0.3)
    seg = b["m_bd"][:, i0:i1]
    ts = tv(i1 - i0) + tcol - 0.05
    u = np.clip((ts - tcol) / (tth - tcol), 0, 1)
    fcs = 300 * (16000 / 300) ** (u ** 2.2)
    bdf = np.zeros_like(b["m_bd"])
    bdf[:, i0:i1] = tvf(seg, fcs, "lp", q=0.9, stages=2, block=32)
    duck = duck + bdf
    b["m_hall"] += db(-12) * bdf

    print(f"  reverbs/delays ...")
    music = b["m"] + duck
    music += 0.9 * convolve_st(b["m_hall"], HALL)
    music += 0.9 * convolve_st(b.get("m_room", np.zeros((2, L))), ROOM)
    music += pingpong(b.get("m_delay", np.zeros((2, L))), 0.375, 0.42, 7)
    sfx = b["s"].copy()
    sfx += 0.9 * convolve_st(b.get("s_hall", np.zeros((2, L))), HALL)
    sfx += 0.9 * convolve_st(b.get("s_room", np.zeros((2, L))), ROOM)
    sfx += pingpong(b.get("s_delay", np.zeros((2, L))), 0.375, 0.4, 6)

    # tame 2-5 kHz on both buses, keep the very low end clean
    music = hp(peq(music, 3400, -2.0, 0.7), 24, 2)
    sfx = hp(peq(sfx, 3400, -1.5, 0.7), 60, 2)

    # ---------------- COLLAPSE: tape-stop + width collapse + reverse swell
    tc0, tsil = C["collapse"], C["silence"]
    i0, i1 = ns(tc0), ns(tsil)
    T = tsil - tc0
    tau = tv(i1 - i0)
    rate = (1 - tau / T) ** 1.4
    pos = np.cumsum(rate) / SR                     # seconds of source consumed
    src_idx = i0 + pos * SR
    base = np.arange(L)
    for st in (music,):
        seg = np.stack([np.interp(src_idx, base, st[c]) for c in range(2)])
        st[:, i0:i1] = seg
    wcol = np.clip(1 - tau / T, 0, 1) ** 0.7
    for st in (music, sfx):
        m_ = 0.5 * (st[0, i0:i1] + st[1, i0:i1])
        s_ = 0.5 * (st[0, i0:i1] - st[1, i0:i1]) * wcol
        st[0, i0:i1] = m_ + s_
        st[1, i0:i1] = m_ - s_
    rs = reverse_swell(T - 0.15, rng_for("collapse_rev"), [45, 52, 57, 61, 64], HALL, tone_lvl=0.8)
    j0 = i1 - rs.shape[1]
    music[:, j0:i1] += db(LV["collapse_swell"]) * edge(rs, 0.002, 0.004)
    mx.log("collapse_swell_end", tsil, "music", "end")

    # ---------------- gates (post reverb): pre-enter near-silence, true silence, tail
    def gate(st, t0, t1, floor, ramp_s=0.004):
        a0, a1 = ns(t0), ns(t1)
        r = ns(ramp_s)
        g = np.ones(L)
        g[a0:a1] = floor
        g[a0:a0 + r] = floor + (1 - floor) * ramp(r)[::-1]
        g[a1 - r:a1] = floor + (1 - floor) * ramp(r)
        st *= g
    for st in (music, sfx):
        gate(st, C["pre_enter_gap"], C["enter"], db(-80))
        a0 = ns(C["silence"])
        st[:, a0 - ns(0.005):a0] *= ramp(ns(0.005))[::-1]
        st[:, a0:ns(C["final_hit"])] = 0.0
        # tail: smooth fade over the last 1.6 s before tail_end, zero after
        f1 = ns(C["tail_end"])
        f0 = f1 - ns(1.6)
        st[:, f0:f1] *= (0.5 + 0.5 * np.cos(np.pi * np.arange(f1 - f0) / (f1 - f0)))
        st[:, f1:] = 0.0

    music = music[:, :N]
    sfx = sfx[:, :N]
    # gentle saturation on the music bus (2x oversampled)
    up = signal.resample_poly(music, 2, 1, axis=-1)
    music = signal.resample_poly(np.tanh(MUSIC_SAT_DRIVE * up) / MUSIC_SAT_DRIVE, 1, 2, axis=-1)[:, :N]
    for st in (music,):
        a0 = ns(C["silence"])
        st[:, a0:ns(C["final_hit"])] = 0.0
        st[:, ns(C["tail_end"]):] = 0.0
    return music, sfx, mx.events


# =====================================================================
# MASTER: BS.1770 meter, true-peak look-ahead limiter
# =====================================================================
def k_weight(x):
    b1 = [1.53512485958697, -2.69169618940638, 1.19839281085285]
    a1 = [1.0, -1.69065929318241, 0.73248077421585]
    b2 = [1.0, -2.0, 1.0]
    a2 = [1.0, -1.99004745483398, 0.99007225036621]
    return signal.lfilter(b2, a2, signal.lfilter(b1, a1, x, axis=-1), axis=-1)


def momentary(x, hop=0.1):
    y = k_weight(x)
    p = np.sum(y ** 2, axis=0)
    w, h = ns(0.4), ns(hop)
    c = np.concatenate([[0], np.cumsum(p)])
    starts = np.arange(0, len(p) - w + 1, h)
    ms = (c[starts + w] - c[starts]) / w
    return starts / SR + 0.4, -0.691 + 10 * np.log10(ms + 1e-20)


def integrated(x):
    y = k_weight(x)
    p = np.sum(y ** 2, axis=0)
    w, h = ns(0.4), ns(0.1)
    c = np.concatenate([[0], np.cumsum(p)])
    starts = np.arange(0, len(p) - w + 1, h)
    ms = (c[starts + w] - c[starts]) / w
    lk = -0.691 + 10 * np.log10(ms + 1e-20)
    g1 = ms[lk > -70]
    rel = -0.691 + 10 * np.log10(np.mean(g1)) - 10
    g2 = ms[(lk > -70) & (lk > rel)]
    return -0.691 + 10 * np.log10(np.mean(g2))


def true_peak(x):
    up = signal.resample_poly(x, 4, 1, axis=-1)
    return 20 * np.log10(np.max(np.abs(up)) + 1e-20)


def limiter_gain(x, ceiling_db):
    """Gain envelope (<=1) so that x*g stays under the ceiling at 4x oversampling."""
    up = np.abs(signal.resample_poly(x, 4, 1, axis=-1)).max(axis=0)
    pk = up[: (len(up) // 4) * 4].reshape(-1, 4).max(axis=1)
    pk = np.maximum(pk, np.concatenate([pk[1:], [0]]))
    pk = np.concatenate([pk, np.zeros(x.shape[1] - len(pk))])
    ceil = db(ceiling_db)
    need = np.minimum(1.0, ceil / np.maximum(pk, 1e-12))
    la = ns(LIMITER_LOOKAHEAD)
    from scipy.ndimage import minimum_filter1d
    held = minimum_filter1d(need, size=la, origin=-(la // 2))   # min over [n, n+la)
    q = 1.0 - held
    c = np.exp(-1.0 / (LIMITER_RELEASE * SR))
    nz = np.nonzero(q > 1e-9)[0]
    out = np.zeros_like(q)
    if len(nz):
        ql = q.tolist()
        o = [0.0] * len(ql)
        prev = 0.0
        for i in range(len(ql)):
            v = prev * c
            qi = ql[i]
            if qi > v:
                v = qi
            o[i] = v
            prev = v
        out = np.array(o)
    g = 1.0 - out
    k = np.ones(la) / la
    g = np.convolve(np.concatenate([np.ones(la - 1), g]), k, mode="valid")  # trailing average (unity before t=0): reaches target by the peak
    g = np.minimum(g, 1.0)
    return g


def write_wav24(path, x):
    x = np.clip(x, -1.0, 1.0 - 2 ** -23)
    q = np.ascontiguousarray(np.round(x.T * (2 ** 23)).astype("<i4"))
    b = q.view(np.uint8).reshape(-1, 4)[:, :3].tobytes()
    with wave.open(path, "wb") as w:
        w.setnchannels(2)
        w.setsampwidth(3)
        w.setframerate(SR)
        w.writeframes(b)


def main():
    t0 = time.time()
    print("rendering ...")
    music, sfx, events = render()
    h = ns(HEAD)  # the film starts at HEAD: drop the lead-in, keep cue times absolute
    music, sfx = music[:, h:], sfx[:, h:]
    pre = music + sfx
    print(f"  pre-master peak {20*np.log10(np.abs(pre).max()):.2f} dBFS, LUFS {integrated(pre):.2f}")
    G = db(TARGET_LUFS - integrated(pre))
    for it in range(6):
        g = limiter_gain(pre * G, CEILING_DBTP)
        mix = pre * G * g
        li = integrated(mix)
        err = TARGET_LUFS - li
        print(f"  iter {it}: gain {20*np.log10(G):+.2f} dB -> {li:.2f} LUFS, max GR {-20*np.log10(g.min()):.2f} dB")
        if abs(err) < 0.03:
            break
        G *= db(err * 1.1)
    gain = G * g
    music_o, sfx_o = music * gain, sfx * gain
    mix = music_o + sfx_o
    for st in (mix, music_o, sfx_o):
        st[:, ns(CUES["silence"]) - h:ns(CUES["final_hit"]) - h] = 0.0
        st[:, ns(CUES["tail_end"]) - h:] = 0.0
    print(f"  final: {integrated(mix):.2f} LUFS, true peak {true_peak(mix):.2f} dBTP, sample peak {20*np.log10(np.abs(mix).max()):.2f} dBFS")
    tm, mm = momentary(mix)
    tm = tm + HEAD
    def mmax(a, b):
        s = (tm >= a) & (tm <= b)
        return mm[s].max()
    h16 = mmax(CUES["logo_lock"], CUES["logo_lock"] + 1.2)
    h64 = mmax(CUES["final_hit"], CUES["final_hit"] + 1.2)
    outside = (tm < CUES["logo_lock"]) | ((tm > CUES["logo_lock"] + 1.2) & (tm < CUES["final_hit"])) | (tm > CUES["final_hit"] + 1.2)
    o_max = mm[outside].max()
    o_at = tm[outside][np.argmax(mm[outside])]
    intro = mmax(HEAD + 0.4, CUES["ignition"])
    print(f"  momentary: hit16 {h16:.2f}, hit64 {h64:.2f}, max elsewhere {o_max:.2f} @ {o_at:.1f}s, intro max {intro:.2f}")
    if not (o_max < min(h16, h64)):
        print("  WARNING: loudness shape: a non-hit moment is as loud as a hit")
    write_wav24(os.path.join(OUT_DIR, "score.wav"), mix)
    os.makedirs(os.path.join(OUT_DIR, "stems"), exist_ok=True)
    write_wav24(os.path.join(OUT_DIR, "stems", "music.wav"), music_o)
    write_wav24(os.path.join(OUT_DIR, "stems", "sfx.wav"), sfx_o)
    meta = dict(sr=SR, duration=DUR - HEAD, head=HEAD, master_gain_db=round(20 * np.log10(G), 3),
                max_gain_reduction_db=round(float(-20 * np.log10(g.min())), 3),
                internal_lufs=round(float(integrated(mix)), 3), cues=CUES, events=sorted(events, key=lambda e: e["t"]))
    with open(os.path.join(OUT_DIR, "events.json"), "w") as f:
        json.dump(meta, f, indent=1)
    print(f"done in {time.time() - t0:.1f} s")


if __name__ == "__main__":
    main()
