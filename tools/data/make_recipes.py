"""Writes every crafting recipe, part, gem and meal into EraOnline/data/objects.json.

This table is the whole crafting balance. Edit it and run the script again; it is
safe to run as often as you like. Server and client read the same file.

The rule: one craft per character. An item needs its own craft's material, and
from skill 20 up also parts that only the other crafts can make:
  skill 20-39  parts of one other craft
  skill 40-59  two other crafts
  skill 60-79  all three
  skill 80+    all three, more of each, and a gem
"""
import json
P = __file__.replace('\\', '/').rsplit('/tools/', 1)[0] + '/EraOnline/data/'
raw = json.load(open(P + 'objects.json', encoding='utf8')); O = raw['entries']
N = json.load(open(P + 'npcs.json', encoding='utf8')); NP = N['entries']

COAL, RUBY, SAPPHIRE, EMERALD, DIAMOND = 336, 337, 338, 339, 340
FITTING, FRAME, BINDING, OIL = 341, 342, 343, 344
STEEL, PLANK, CLOTH, MEAT, BOWL, ANYFISH = 153, 148, 151, 117, 30, -39
SMITH, WOOD, TAILOR, COOK = 9, 4, 3, 1
TYPE = {SMITH: 26, WOOD: 25, TAILOR: 27, COOK: 53}
MAIN = {SMITH: STEEL, WOOD: PLANK, TAILOR: CLOTH}
OTHERS = {SMITH: (FRAME, BINDING, OIL), WOOD: (FITTING, BINDING, OIL), TAILOR: (FITTING, OIL, FRAME), COOK: (BOWL, CLOTH, FITTING)}
GEM = {SMITH: DIAMOND, WOOD: EMERALD, TAILOR: SAPPHIRE, COOK: RUBY}


def thing(i, name, like, typ, value, **more):
    O[str(i)] = {**O[str(like)], 'name': name, 'obj_type': typ, 'value': str(value), 'pickable': 1, 'sellable': 1, 'skill': 0, 'make_item': 0, 'need_steel': 0, 'need_planks': 0, 'need_folded_cloth': 0, **more}


# name, picture, value. Shops do not sell any of these.
G = lambda g: dict(grh_index=g, category='Crafting')
thing(COAL, 'coal', 154, 54, 8, **G(28000)); thing(RUBY, 'uncut ruby', 154, 55, 120, **G(28001)); thing(SAPPHIRE, 'uncut sapphire', 154, 55, 160, **G(28002))
thing(EMERALD, 'uncut emerald', 154, 55, 200, **G(28003)); thing(DIAMOND, 'uncut diamond', 154, 55, 400, **G(28004))
thing(FITTING, 'metal fittings', 153, 56, 60, **G(28005)); thing(FRAME, 'carved frame', 153, 56, 60, **G(28006)); thing(BINDING, 'leather binding', 153, 56, 60, **G(28007)); thing(OIL, 'tempering oil', 153, 56, 60, **G(28008))
FOOD = dict(category='Food')
thing(345, 'Fisherman`s Pie', 29, 6, 12, grh_index=28009, food=40, meal=2, **FOOD); thing(346, 'Hunter`s Roast', 29, 6, 40, grh_index=28010, food=70, meal=3, **FOOD)
thing(347, 'Feast Platter', 29, 6, 200, grh_index=28011, food=110, meal=4, **FOOD); thing(348, 'Royal Banquet', 29, 6, 400, grh_index=28012, food=160, meal=5, **FOOD)
O['29']['meal'] = 1; O['306']['grh_index'] = 28013

# craft: [(skill, makes, how much of the main material, drawing already in the game or 0)]
RECIPES = {
    SMITH: [(1, 50, 5, 185), (1, 32, 10, 178), (3, 37, 14, 180), (8, 306, 30, 181), (10, 7, 20, 168), (12, 46, 34, 184), (15, 51, 72, 186), (18, 56, 56, 187),
            (20, 60, 40, 189), (25, 8, 45, 169), (30, 59, 50, 0), (35, 11, 55, 172), (38, 73, 70, 0), (40, 9, 70, 0), (45, 42, 70, 0), (50, 10, 100, 0), (52, 40, 80, 0),
            (55, 44, 90, 0), (60, 71, 110, 192), (65, 14, 150, 175), (70, 12, 160, 0), (80, 15, 200, 176), (85, 64, 200, 0), (90, 72, 240, 0), (95, 142, 320, 0)],
    WOOD: [(1, 248, 4, 257), (5, 249, 6, 258), (10, 254, 15, 262), (12, 251, 8, 260), (14, 57, 16, 0), (16, 250, 12, 259), (18, 61, 24, 0),
           (20, 253, 10, 261), (22, 23, 16, 0), (28, 58, 24, 0), (32, 247, 14, 256), (36, 246, 16, 255), (45, 26, 35, 0), (52, 24, 45, 0), (60, 62, 60, 0), (68, 25, 70, 0),
           (80, 101, 90, 0), (88, 132, 110, 0), (94, 102, 150, 0)],
    TAILOR: [(1, 145, 10, 165), (4, 147, 12, 166), (8, 18, 10, 0), (12, 140, 28, 161), (15, 136, 22, 158), (20, 137, 25, 159), (24, 138, 25, 160), (26, 43, 40, 0), (30, 243, 32, 167),
             (35, 219, 36, 0), (40, 144, 35, 164), (45, 143, 40, 163), (50, 215, 45, 0), (55, 141, 50, 0), (58, 49, 60, 0), (64, 216, 85, 0), (72, 41, 80, 0), (82, 245, 120, 0)],
}
# Known without a drawing once the skill is high enough: (craft, skill, makes, how many, needs)
KNOWN = [(WOOD, 3, BOWL, 4, [[PLANK, 2]]),
         (SMITH, 20, FITTING, 2, [[STEEL, 12], [COAL, 1]]), (WOOD, 20, FRAME, 2, [[PLANK, 12]]), (TAILOR, 20, BINDING, 2, [[CLOTH, 12]]), (COOK, 20, OIL, 2, [[ANYFISH, 2], [COAL, 1]]),
         (COOK, 5, 29, 2, [[MEAT, 1], [99, 1], [BOWL, 2]]), (COOK, 20, 345, 4, [[ANYFISH, 2], [95, 1], [100, 1]]), (COOK, 40, 346, 4, [[MEAT, 3], [99, 2], [108, 1]]),
         (COOK, 60, 347, 4, [[MEAT, 3], [ANYFISH, 3], [100, 2], [118, 1]]), (COOK, 80, 348, 4, [[MEAT, 5], [ANYFISH, 5], [127, 1], [131, 3]])]
SELLER = {SMITH: 'a blacksmith', WOOD: 'a woodworker', TAILOR: 'a tailor'}


def parts(craft, skill, makes):
    if skill < 20 or makes in (FITTING, FRAME, BINDING, OIL):
        return []
    n = (1, 0, 0) if skill < 40 else (2, 1, 0) if skill < 60 else (3, 2, 1) if skill < 80 else (5, 4, 3)
    return [[p, k] for p, k in zip(OTHERS[craft], n) if k] + ([[GEM[craft], 1]] if skill >= 80 else [])


for v in O.values():
    for f in ('needs', 'make_count', 'known'):
        v.pop(f, None)
    if v['obj_type'] in TYPE.values() and not v['name'].startswith('(') and v.get('make_item'):
        v['make_item'] = 0
nid = 349; new = {}


def recipe(i, craft, skill, makes, count, needs, known):
    like = {SMITH: 178, WOOD: 257, TAILOR: 158, COOK: 158}[craft]
    thing(i, f"Drawing: {O[str(makes)]['name']}", like, TYPE[craft], 0 if known else 10 + skill * skill, make_item=makes, skill=skill, needs=needs, make_count=count)
    if known:
        O[str(i)].update(known=1, pickable=0, sellable=0)


for craft, rows in RECIPES.items():
    for skill, makes, n, old in rows:
        i = old or nid; nid += not old; recipe(i, craft, skill, makes, 1, [[MAIN[craft], n]] + parts(craft, skill, makes), False)
        if not old:
            new.setdefault(craft, []).append(i)
for craft, skill, makes, count, needs in KNOWN:
    recipe(nid, craft, skill, makes, count, needs + parts(craft, skill, makes), True); nid += 1
for k in [k for k in O if int(k) >= nid]:
    del O[k]

# Shops: drop the empty "(None)" entries, add the new drawings.
for v in NP.values():
    for craft, who in SELLER.items():
        if v['name'] == who and len(v['inventory']) > 10:
            keep = [s['obj_index'] for s in v['inventory'] if O.get(str(s['obj_index']), {}).get('name') != '(None)' and s['obj_index'] < 349]
            keep = list(dict.fromkeys(keep)); mine = new[craft]
            if craft == WOOD and 18 in keep:
                keep.remove(18)
            room = 40 - len(mine)
            if len(keep) > room:                       # the dearest finished goods make way: players make those now
                drawn = {r[1] for r in RECIPES[craft]}; drop = sorted((i for i in keep if i in drawn), key=lambda i: -int(O[str(i)]['value']))[:len(keep) - room]; keep = [i for i in keep if i not in drop]
            v['inventory'] = [dict(slot=s + 1, obj_index=i, amount=1, equipped=0) for s, i in enumerate((keep + mine)[:40])]
# Shops sell no ore or hide: miners and hunters do. (Ore also made free money: a
# shop paid more for the steel than it asked for the ore.)
for v in NP.values():
    if not v.get('hostile') and v.get('vendor', 1) and len(v['inventory']) > 10:
        keep = [s for s in v['inventory'] if s['obj_index'] not in (152, 154)]
        if len(keep) != len(v['inventory']):
            v['inventory'] = [{**s, 'slot': i + 1} for i, s in enumerate(keep)]
# A shop pays at most half of what the materials cost for anything players can
# make (and never more than 3000 for one thing), so crafts pay by selling to players.
O['114']['value'], O['148']['value'] = '8', '6'
val = lambda i: 2 if i == ANYFISH else int(O[str(i)]['value'])
for v in O.values():
    v.pop('shop_max', None)
for v in O.values():
    if v.get('needs'):
        n = v['make_count'] + (v['make_count'] > 1)
        O[str(v['make_item'])]['shop_max'] = max(1, sum(val(p) * k for p, k in v['needs']) // 2 // n)
raw['count'] = len(O)
for name, d in (('objects', raw), ('npcs', N)):
    nl = '\r\n' if b'\r\n' in open(P + name + '.json', 'rb').read(300) else '\n'
    json.dump(d, open(P + name + '.json', 'w', encoding='utf8', newline=nl), indent=2, ensure_ascii=False)

# ---- what it all means, in gold: nobody may buy from a shop, craft, and sell to a shop at a profit
if __name__ == '__main__':
    shop = {s['obj_index'] for v in NP.values() for s in v['inventory'] if not v.get('hostile')}
    cost = {i: val(i) * .7 for i in shop if val(i) > 0}            # the best discount there is
    cost[ANYFISH] = 1.4
    for _ in range(4):
        for v in O.values():
            if v.get('needs') and all(p in cost for p, _n in v['needs']):
                c = sum(cost[p] * n for p, n in v['needs']) / (v['make_count'] + 1); m = v['make_item']
                cost[m] = min(cost.get(m, 1e9), c)
    bad = 0
    for v in O.values():
        if v.get('needs') and all(p in cost for p, _ in v['needs']):
            c = sum(cost[p] * n for p, n in v['needs']); more = v['obj_type'] != 0 and v['make_count'] + (v['make_count'] > 1)
            gain = min(3000, max(1, int(val(v['make_item']) * .45)), O[str(v['make_item'])]['shop_max']) * more
            if gain > c:
                bad += 1; print('FREE MONEY', v['name'], 'skill', v['skill'], round(c), gain)
    print('recipes', sum(1 for v in O.values() if v.get('needs')), 'last id', nid - 1, 'free money loops', bad)
