import json, sys, datetime, os
# seed-video.py out.json [xp] [profile]: a believable mid-way learner (First Steps + Reading & Searching done).
# profile "veteran" unlocks more (for the trophies shot).
out = sys.argv[1]; xp = int(sys.argv[2]) if len(sys.argv) > 2 else 2665
prof = sys.argv[3] if len(sys.argv) > 3 else 'mid'
t = datetime.date.today(); d = lambda n: (t - datetime.timedelta(days=n)).isoformat()
lens = {'basics-01-navigate': 7, 'basics-02-files': 8, 'basics-03-help': 8, 'basics-04-file-types': 7,
        'text-01-viewing': 7, 'text-02-grep': 7, 'text-03-find': 7, 'text-04-sort-cut': 7}
done = {k: [True] * v for k, v in lens.items()}
cards = {'basics-01-navigate#5': dict(box=3, due=d(-2), seen=3, miss=0), 'text-02-grep#3': dict(box=2, due=d(-1), seen=2, miss=0)}
unlocks = dict(first_step=d(12), first_lesson=d(12), track_basics=d(9), track_text=d(3), streak_3=d(10), streak_7=d(6),
               level_5=d(8), egg_1=d(7), perfect=d(11), speed=d(5))
eggs = {'sl': d(7), 'whoami': d(7), 'fortune': d(4)}
stats = dict(steps=60, lessons=8, reviews=14, reviews_right=13, launches=19, best_combo=4, eggs=3, eggs_total=30, perfect=6,
             game_sprint=4, game_blitz=3)
scores = dict(sprint=dict(best=180, plays=4, last=d(2)), blitz=dict(best=4200, plays=3, last=d(1)))
if prof == 'eggs':
    unlocks.update(egg_5=d(1), level_10=d(1)); eggs = {'whoami': d(7), 'fortune': d(4), 'party': d(3), 'hack': d(3), 'xyzzy': d(2)}
if prof == 'veteran':
    unlocks.update(track_pipes=d(2), level_10=d(2), combo_5=d(2), combo_10=d(1), review_50=d(1), arcade_all=d(1),
                   game_sprint=d(1), game_blitz=d(1), game_pipeline=d(1), egg_5=d(1), no_hints_track=d(2), night_owl=d(3))
    eggs.update({'cmatrix': d(1), 'aquarium': d(1), 'fireworks': d(1), 'cowsay': d(2), 'party': d(2)})
    stats.update(eggs=8, best_combo=11, reviews=61, reviews_right=57, game_pipeline=3, game_rogue=2)
    scores.update(pipeline=dict(best=6100, plays=3, last=d(1)), rogue=dict(best=890, plays=2, last=d(1)))
    for k, v in {'pipes-01-pipe': 6, 'pipes-02-redirect': 7, 'pipes-03-chaining': 7, 'pipes-04-tee-xargs-subst': 7}.items():
        done[k] = [True] * v; lens[k] = v
st = dict(done=done, finished={k: d(3) for k in lens}, xp=xp, streak=12, best=12, last_active=d(0),
          cards=cards, last_lesson='text-04-sort-cut', days={d(i): v for i, v in enumerate([40, 120, 300, 80, 60, 200, 150])},
          stats=stats, unlocks=unlocks, tracks_done=dict(basics=d(9), text=d(3)), hinted={}, scores=scores, eggs=eggs,
          last_seen=d(0), settings=dict(intro='short', effects=True, mascot=True))
if prof == 'veteran':
    st['tracks_done']['pipes'] = d(2)
os.makedirs(os.path.dirname(out), exist_ok=True)
json.dump(st, open(out, 'w'), indent=2)
