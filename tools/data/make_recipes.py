"""Writes every crafting recipe, part, gem and meal into EraOnline/data/objects.json.

This table is the whole crafting balance. Edit it and run the script again; it is
safe to run as often as you like. Server and client read the same file.

The rule: one craft per character. An item needs its own craft's material, and
from skill 20 up also parts that only the other crafts can make:
  skill 20-39  parts of one other craft
  skill 40-59  two other crafts
  skill 60-79  all three
  skill 80+    all three, more of each, and a gem
Alchemy makes things that are used up, three at a time, so it needs fewer parts.
"""
import json
P = __file__.replace('\\', '/').rsplit('/tools/', 1)[0] + '/EraOnline/data/'
raw = json.load(open(P + 'objects.json', encoding='utf8')); O = raw['entries']
N = json.load(open(P + 'npcs.json', encoding='utf8')); NP = N['entries']

COAL, RUBY, SAPPHIRE, EMERALD, DIAMOND = 336, 337, 338, 339, 340
FITTING, FRAME, BINDING, OIL = 341, 342, 343, 344
STEEL, PLANK, CLOTH, MEAT, BOWL, ANYFISH = 153, 148, 151, 117, 30, -39
SMITH, WOOD, TAILOR, COOK, ALCHEMY = 9, 4, 3, 1, 30
TYPE = {SMITH: 26, WOOD: 25, TAILOR: 27, COOK: 53, ALCHEMY: 61}
MAIN = {SMITH: STEEL, WOOD: PLANK, TAILOR: CLOTH}
OTHERS = {SMITH: (FRAME, BINDING, OIL), WOOD: (FITTING, BINDING, OIL), TAILOR: (FITTING, OIL, FRAME), COOK: (BOWL, CLOTH, FITTING), ALCHEMY: (406, FITTING, BINDING)}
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

# Herbs (57) and the plants they are picked from (58, lying in the world; the
# server's herbs.go says where each grows). `skill` is the Herbalism it takes.
HERB = [('meadow sage', 4, 0, 'Grows in any meadow.'), ('silverleaf', 7, 10, 'Grows in the shade of trees.'), ('reedroot', 10, 20, 'Grows at the water`s edge.'),
        ('sunpetal', 16, 35, 'Grows in the desert sand.'), ('frostcap', 24, 50, 'Grows in the snow.'), ('nightshade', 36, 65, 'Grows where dangerous creatures live.'),
        ('dragonroot', 60, 80, 'Grows only among the worst monsters.')]
SAGE, SILVER, REED, SUN, FROST, NIGHT, DRAGON = range(390, 397)
for k, (name, value, skill, about) in enumerate(HERB):
    thing(390 + k, name, 154, 57, value, about=about, **G(28014 + k)); O[str(390 + k)]['skill'] = skill
    thing(397 + k, name, 154, 58, 0, **G(28039 + k)); O[str(397 + k)].update(pickable=0, sellable=0, skill=skill, make_item=0)
VIAL, MORTAR, FAT, SPIDER = 404, 405, 406, 232
thing(VIAL, 'glass vial', 154, 30, 3, **G(28021)); thing(MORTAR, 'Mortar And Pestle', 154, 59, 25, about='For grinding herbs. Used at a fire or stove.', **G(28022)); thing(FAT, 'rendered fat', 153, 56, 60, **G(28023))
# id, name, value, kind, power, what it does. The server's herbs.go has the kinds.
for k, (name, value, kind, power, about) in enumerate([
        ('Minor Healing Potion', 20, 'heal', 25, 'Restores a quarter of your health.'), ('Healing Potion', 70, 'heal', 45, 'Restores nearly half your health.'), ('Greater Healing Potion', 190, 'heal', 70, 'Restores most of your health.'),
        ('Mana Draught', 40, 'mana', 35, 'Restores a third of your mana.'), ('Greater Mana Draught', 130, 'mana', 70, 'Restores most of your mana.'), ('Stamina Draught', 25, 'stamina', 60, 'Restores more than half your stamina.'),
        ('Antidote', 30, 'cure', 0, 'Ends poison and bleeding.'), ('Weak Venom', 45, 'venom', 1, 'Coats a weapon. Poisoning decides how well.'), ('Strong Venom', 130, 'venom', 3, 'Coats a weapon. Poisoning decides how well.'),
        ('Deadly Venom', 320, 'venom', 5, 'Coats a weapon. Poisoning decides how well.'), ('Elixir Of Might', 120, 'might', 8, 'Hit 8% harder for 10 minutes.'), ('Elixir Of Stone', 180, 'stone', 8, 'Take 8% less from blows for 10 minutes.'),
        ('Elixir Of Clarity', 190, 'clarity', 2, 'Mana returns three times as fast for 10 minutes.'), ('Elixir Of Plenty', 240, 'plenty', 30, 'Often gather one more for 10 minutes.'), ('Elixir Of The Dragon', 600, 'dragon', 10, 'Hit 10% harder and take 10% less for 10 minutes.')]):
    thing(407 + k, name, 22, 60, value, category='Potion', grh_index=28024 + k, food=0, potion=kind, power=power, about=about)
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
         (SMITH, 20, FITTING, 2, [[STEEL, 12], [COAL, 1]]), (WOOD, 20, FRAME, 2, [[PLANK, 12]]), (TAILOR, 20, BINDING, 2, [[CLOTH, 12]]), (ALCHEMY, 20, OIL, 2, [[REED, 2], [FAT, 1]]),
         (COOK, 5, 29, 2, [[MEAT, 1], [99, 1], [BOWL, 2]]), (COOK, 20, 345, 4, [[ANYFISH, 2], [95, 1], [100, 1]]), (COOK, 40, 346, 4, [[MEAT, 3], [99, 2], [108, 1]]),
         (COOK, 60, 347, 4, [[MEAT, 3], [ANYFISH, 3], [100, 2], [118, 1]]), (COOK, 80, 348, 4, [[MEAT, 5], [ANYFISH, 5], [127, 1], [131, 3]])]
# Added later. These keep their own numbers from 422 up: players have learned
# recipes by number, so never put anything in the middle of a list above.
KNOWN2 = [(COOK, 20, FAT, 2, [[MEAT, 3]]), (ALCHEMY, 1, 407, 3, [[SAGE, 3], [VIAL, 3]]), (ALCHEMY, 6, 412, 3, [[SAGE, 4], [VIAL, 3]]), (ALCHEMY, 12, 413, 3, [[SILVER, 3], [VIAL, 3]])]
FORMULAS = [(16, 410, 3, [[SILVER, 3], [SAGE, 2], [VIAL, 3]]), (22, 414, 3, [[REED, 2], [SPIDER, 1], [VIAL, 3]]), (28, 408, 3, [[REED, 3], [SAGE, 4], [VIAL, 3]]), (36, 417, 2, [[SUN, 3], [SILVER, 3], [VIAL, 2]]),
            (42, 415, 3, [[SUN, 3], [SPIDER, 2], [VIAL, 3]]), (46, 411, 3, [[SUN, 3], [SILVER, 5], [VIAL, 3]]), (52, 418, 2, [[FROST, 3], [REED, 4], [VIAL, 2]]), (58, 419, 2, [[FROST, 3], [SUN, 3], [VIAL, 2]]),
            (66, 409, 3, [[FROST, 4], [SUN, 4], [VIAL, 3]]), (72, 420, 2, [[NIGHT, 3], [SAGE, 8], [VIAL, 2]]), (82, 416, 3, [[NIGHT, 5], [SPIDER, 4], [VIAL, 3]]), (90, 421, 2, [[DRAGON, 4], [FROST, 4], [VIAL, 2]])]
SELLER = {SMITH: 'a blacksmith', WOOD: 'a woodworker', TAILOR: 'a tailor'}


def parts(craft, skill, makes):
    if skill < 20 or makes in (FITTING, FRAME, BINDING, OIL, 406):
        return []
    if craft == ALCHEMY:
        return [[p, k] for p, k in zip(OTHERS[craft], (1, 0, 0) if skill < 40 else (1, 1, 0) if skill < 60 else (1, 1, 1) if skill < 80 else (2, 2, 1)) if k]
    n = (1, 0, 0) if skill < 40 else (2, 1, 0) if skill < 60 else (3, 2, 1) if skill < 80 else (5, 4, 3)
    return [[p, k] for p, k in zip(OTHERS[craft], n) if k] + ([[GEM[craft], 1]] if skill >= 80 else [])


for v in O.values():
    for f in ('needs', 'make_count', 'known'):
        v.pop(f, None)
    if v['obj_type'] in TYPE.values() and not v['name'].startswith('(') and v.get('make_item'):
        v['make_item'] = 0
nid = 349; new = {}


def recipe(i, craft, skill, makes, count, needs, known):
    like = {SMITH: 178, WOOD: 257, TAILOR: 158, COOK: 158, ALCHEMY: 158}[craft]
    thing(i, f"{'Formula' if craft == ALCHEMY else 'Drawing'}: {O[str(makes)]['name']}", like, TYPE[craft], 0 if known else 10 + skill * skill, make_item=makes, skill=skill, needs=needs, make_count=count)
    if known:
        O[str(i)].update(known=1, pickable=0, sellable=0)


for craft, rows in RECIPES.items():
    for skill, makes, n, old in rows:
        i = old or nid; nid += not old; recipe(i, craft, skill, makes, 1, [[MAIN[craft], n]] + parts(craft, skill, makes), False)
        if not old:
            new.setdefault(craft, []).append(i)
for craft, skill, makes, count, needs in KNOWN:
    recipe(nid, craft, skill, makes, count, needs + parts(craft, skill, makes), True); nid += 1
assert nid == 390, nid
nid = 422; formulas = []
for craft, skill, makes, count, needs in KNOWN2:
    recipe(nid, craft, skill, makes, count, needs + parts(craft, skill, makes), True); nid += 1
for skill, makes, count, needs in FORMULAS:
    recipe(nid, ALCHEMY, skill, makes, count, needs + parts(ALCHEMY, skill, makes), False); formulas.append(nid); nid += 1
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
# Mages and wizards sell formulas, and with the provisioners what goes with them.
for v in NP.values():
    more = [VIAL, MORTAR] + formulas if v['name'] in ('a mage', 'a wizard') else [VIAL, MORTAR] if v['name'] in ('a provisioner', 'a cook') else []
    if more and len(v['inventory']) > 10:
        keep = [s for s in v['inventory'] if s['obj_index'] < 390 and O[str(s['obj_index'])]['name'] != '-'][:40 - len(more)]
        v['inventory'] = [{**s, 'slot': i + 1} for i, s in enumerate(keep + [dict(slot=0, obj_index=i, amount=1, equipped=0) for i in more])]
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
