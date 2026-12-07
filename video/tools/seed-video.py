"""seed-video.py out.json [profile]: a believable omalearn 2.0 learner for the video captures.

profile "fresh": no progress at all (first run).
profile "eggs": "mid" with the sl easter egg already found (no "found" toast over the train).
profile "mid" (default): First Steps + Reading & Searching finished, so Home
continues at Pipes & Redirection; every quiz/type step of those lessons is a
review card and two are due today (Home says "2 due"): the type card
basics-03-help#3 in box 1 and the quiz card basics-03-help#4 in box 2.
Step counts and card ids are read from ../lessons, and rev is the app's
currentRev, so Load() and Migrate() change nothing.
"""
import datetime, glob, json, os, re, sys, tomllib

out = sys.argv[1]
prof = sys.argv[2] if len(sys.argv) > 2 else 'mid'
APP = os.path.abspath(os.path.join(os.path.dirname(__file__), '..', '..'))
rev = int(re.search(r'const currentRev = (\d+)', open(f'{APP}/internal/progress/progress.go').read()).group(1))
t = datetime.date.today()
d = lambda n: (t - datetime.timedelta(days=n)).isoformat()  # n days ago (negative: ahead)

lessons = {}  # id -> steps
for f in sorted(glob.glob(f'{APP}/lessons/*/[0-9]*.toml')):
    l = tomllib.load(open(f, 'rb'))
    lessons[l['id']] = l['step']
tracks = [] if prof == 'fresh' else ['basics', 'text']
ids = [i for i in lessons if i.split('-')[0] in tracks]

done = {i: [True] * len(lessons[i]) for i in ids}
finished = {i: d(12 - n) for n, i in enumerate(ids)}
due = {'basics-03-help#3': 1, 'basics-03-help#4': 2}  # card -> box, due today
cards = {}
for n, i in enumerate(ids):
    for j, s in enumerate(lessons[i]):
        if s['kind'] in ('quiz', 'type') and s.get('card', True):
            c = f'{i}#{j}'
            if c in due:
                cards[c] = dict(box=due[c], due=d(0), seen=due[c], miss=0)
            else:
                cards[c] = dict(box=3 + (n + j) % 2, due=d(-(2 + (n * 3 + j) % 9)), seen=3, miss=0)
steps = sum(len(v) for v in done.values())
st = dict(rev=rev, done=done, finished=finished, xp=0, streak=5, best=12, last_active=d(0), cards=cards,
          last_lesson=ids[-1] if ids else '', days={d(i): v for i, v in enumerate([40, 120, 300, 80, 60])} if ids else {},
          stats=dict(steps=steps, lessons=len(ids), reviews=3 * len(cards), reviews_right=3 * len(cards), launches=19, eggs=0),
          unlocks={k: d(9) for k in ['first_step', 'first_lesson', 'streak_3', 'streak_7'] + ['track_' + x for x in tracks]} if ids else {},
          tracks_done={k: d(9 - 6 * n) for n, k in enumerate(tracks)}, last_seen=d(0),
          settings=dict(intro='short', effects=True, mascot=True, sound=True, music=False))
if prof == 'eggs':
    st['eggs'] = {'sl': d(3)}
    st['stats']['eggs'] = 1
os.makedirs(os.path.dirname(out), exist_ok=True)
json.dump(st, open(out, 'w'), indent=2)
