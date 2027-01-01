"""Build the outposts factions fight over, find room for the towns' banners and
trade factors, and write data/lands.json. Safe to run again: each site is cleared
first. Run tools/render_world_map.py afterwards."""
import json, os, random, re
D = os.path.dirname(os.path.abspath(__file__)) + '/../../EraOnline/data/'
METAL, TIMBER, CLOTH, FOOD, HERBS, ARMS = range(6)
WALL, WEST, EAST, TOWER = 208, 210, 211, 212             # Fort Cabboth's palisade
ROCK, STUMP, LOG, LOGS, FIRE, BARREL, CRATE, FENCE, BARN, PALM, REEDS, TABLE, BENCH, TREE, WATER = \
    24, 214, 909, 910, 9001, 129, 165, 762, 1026, 124, 119, 738, 169, 83, 3500
DIRT, COBBLE = 55, 56
# id: name, layout, map, x, y, guards' level, guards, opens the way to, goods, amount an hour, gold an hour
OUT = {
    'sheepfold':   ('Sheepfold',      'farm',  68,  50, 45,  8, 4, 'greathill',  152, 24, 40),
    'mistwood':    ('Mistwood Camp',  'camp',  119, 50, 50, 10, 4, 'woodhill',   114, 30, 40),
    'thornfield':  ('Thornfield',     'camp',  69,  66, 70, 12, 4, 'angelmoor',  114, 36, 45),
    'oldquarry':   ('Old Quarry',     'mine',  112, 54, 46, 14, 4, 'angelmoor',  154, 30, 50),
    'lakewatch':   ('Lakewatch',      'fort',  44,  66, 42, 14, 5, 'angelmoor',  117, 20, 60),
    'greenfield':  ('Greenfield',     'farm',  48,  26, 26, 12, 4, 'sandreach',  151, 18, 50),
    'sunwell':     ('The Sunwell',    'oasis', 57,  60, 32, 20, 4, 'sandreach',  393, 10, 60),
    'bonesand':    ('Bonesand Mine',  'mine',  59,  36, 50, 22, 5, 'sandreach',  336, 30, 65),
    'whitepine':   ('Whitepine Camp', 'camp',  105, 72, 68, 20, 4, 'darkroam',   148, 30, 60),
    'icevein':     ('Icevein Mine',   'mine',  95,  48, 32, 24, 5, 'darkroam',   153, 14, 70),
    'frostwatch':  ('Frostwatch',     'fort',  97,  48, 56, 26, 6, 'darkroam',   394,  8, 80),
    'longmeadow':  ('Long Meadow',    'farm',  182, 50, 46, 24, 5, 'valenfall',  151, 24, 70),
    'valenwatch':  ('Valen Watch',    'fort',  158, 52, 56, 28, 6, 'valenfall',  391, 24, 80),
    'cinderpit':   ('The Cinder Pit', 'mine',  203, 36, 62, 32, 6, 'ashgate',    153, 20, 90),
    'ashwatch':    ('Ashwatch',       'fort',  201, 40, 68, 34, 7, 'ashgate',    344,  6, 100),
    'blackstone':  ('Blackstone',     'fort',  188, 58, 76, 36, 7, 'emberkeep',  343,  6, 110),
}
# id: name, map, guards' level, guards, wants, makes, kind, whether a trade factor works there
TOWN = {
    'castlefall': ('CastleFall', 81,  0, 0, [TIMBER, FOOD], [ARMS], None, True),
    'greathill':  ('GreatHill',  3,  16, 6, [METAL, HERBS], [CLOTH, FOOD], 'town', True),
    'woodhill':   ('WoodHill',   115, 18, 6, [METAL, CLOTH], [TIMBER], 'town', True),
    'angelmoor':  ('AngelMoor',  18, 20, 7, [ARMS, HERBS], [TIMBER], 'town', True),
    'sandreach':  ('Sandreach',  22, 26, 7, [TIMBER, FOOD], [METAL], 'town', True),
    'darkroam':   ('DarkRoam',   140, 28, 8, [FOOD, CLOTH], [METAL], 'town', True),
    'valenfall':  ('ValenFall',  169, 32, 8, [ARMS, METAL], [HERBS, CLOTH], 'town', True),
    'ashgate':    ('Ashgate',    206, 36, 8, [HERBS, FOOD], [ARMS], 'town', True),
    'emberkeep':  ('Ember Keep', 194, 42, 10, [], [], 'keep', False),
}
FENCE_AT = [(121, 70, 70), (133, 60, 60), (175, 40, 60)]


def load(n): return json.load(open(D + n, encoding='utf8'))


def save(n, d):
    """Write a file back in the style it had, so that only real changes show."""
    raw = open(D + n, 'rb').read(3000)
    first = re.match(rb'\{\r?\n([ \t]+)', raw)
    k = {'indent': first[1].decode() if first[1][:1] == b'\t' else len(first[1])} if first else {'separators': (',', ':')}
    text = json.dumps(d, **k)
    end = '\n' if raw and open(D + n, 'rb').read().endswith(b'\n') else ''
    open(D + n, 'w', encoding='utf8', newline='\r\n' if b'\r\n' in raw else '\n').write(text + end)


class Site:
    def __init__(s, m, cx, cy):
        s.m, s.cx, s.cy = m, cx, cy
        s.file = load(f'maps/map_{m}.json'); s.t = s.file['tiles']

    def at(s, x, y): return s.t[f'{s.cy + y},{s.cx + x}']

    def clear(s, rx, ry):
        for y in range(-ry, ry + 1):
            for x in range(-rx, rx + 1):
                t = s.at(x, y)
                assert not t.get('exit'), (s.m, x, y, t)
                if t.get('npc_index'):                                  # what lives here moves out
                    for k in range(60):
                        to = s.t.get(f'{s.cy + y + k // 4},{s.cx + (16 + k % 4) * (1 if x >= 0 else -1)}')
                        if to and not any(to.get(b) for b in ('blocked', 'npc_index', 'exit')): break
                    to['npc_index'] = t.pop('npc_index')
                if t['layers'][0] == WATER and (x, y) not in s.pool():
                    continue
                t['layers'][0] = s.base
                if len(t['layers']) > 1: t['layers'][1] = 0
                t.pop('obj', None); t.pop('blocked', None); t.pop('locked', None)

    def pool(s): return {(x, y) for y in range(-7, -3) for x in range(4, 10)}

    def put(s, x, y, grh, *block):
        """A picture at a tile, and the tiles it stands on, relative to it."""
        t = s.at(x, y); t['layers'] = (t['layers'] + [0, 0])[:3]; t['layers'][1] = grh
        for dx, dy in block: s.at(x + dx, y + dy)['blocked'] = 1

    def ground(s, rx, ry, g, cx=0, cy=0):
        for y in range(-ry, ry + 1):
            for x in range(-rx, rx + 1):
                if (x / (rx + .5)) ** 2 + (y / (ry + .5)) ** 2 <= 1: s.at(cx + x, cy + y)['layers'][0] = g

    def tower(s, x, y): s.put(x, y, TOWER, *[(a, b) for a in (-1, 0, 1) for b in (-1, 0)])

    def build(s, kind):
        r = random.Random(s.m)
        s.base = max(((g, sum(1 for t in s.t.values() if t.get('layers') and t['layers'][0] == g)) for g in (10, 52, 118, 110)), key=lambda p: p[1])[0]
        s.clear(13, 11)
        path = COBBLE if kind == 'fort' else DIRT
        s.ground(4, 3, path)
        for y in range(3, 12): s.at(0, y)['layers'][0] = s.at(1, y)['layers'][0] = s.at(-1, y)['layers'][0] = path
        ONE = (0, 0)
        if kind == 'fort':
            for x in (-7, -2, 3, 7): s.put(x, -7, WALL)
            for x in (-7, 7): s.put(x, 8, WALL)
            for x in range(-11, 12):
                s.at(x, -7)['blocked'] = s.at(x, -8)['blocked'] = 1
                if abs(x) > 2: s.at(x, 8)['blocked'] = s.at(x, 7)['blocked'] = 1
            for y in range(-7, 9): s.at(-11, y)['blocked'] = s.at(11, y)['blocked'] = 1
            for y in range(-5, 7, 2): s.put(-9, y, WEST); s.put(9, y, EAST)
            for x in (-10, 10): s.tower(x, -7); s.tower(x, 8)
            s.tower(-4, 8); s.tower(4, 8)
            s.put(-5, -3, BENCH, (-2, 0), (-1, 0), (0, 0), (1, 0), (2, 0)); s.put(-5, 1, FIRE, ONE)
            for x, y in ((6, -5), (7, -5), (7, -4)): s.put(x, y, BARREL, ONE)
            for x, y in ((5, -2), (6, -2), (7, -2), (6, 3)): s.put(x, y, CRATE, ONE)
        elif kind == 'camp':
            s.tower(-7, -4)
            for x, y in ((-11, 2), (-9, 7), (6, 8), (10, 4), (11, -4), (4, -8), (-3, -9), (8, -1)): s.put(x, y, STUMP, ONE)
            for x, y in ((6, -4), (7, -4), (6, -5), (9, 7), (-6, 4)): s.put(x, y, LOGS, ONE)
            for x, y in ((5, 3), (-4, 7), (9, -6)): s.put(x, y, LOG)
            s.put(-4, 1, FIRE, ONE); s.put(5, -1, CRATE, ONE); s.put(6, -1, CRATE, ONE); s.put(-7, -1, BARREL, ONE)
            for x in (-10, 10): s.put(x, 10, TREE if s.base == 10 else 84, ONE); s.put(x, -9, TREE if s.base == 10 else 84, ONE)
        elif kind == 'mine':
            s.tower(7, -4)
            for x, y in ((-11, -8), (-8, -9), (-5, -9), (-10, -5), (-7, -6), (-12, -2), (-9, -2), (-11, 2), (-8, 4), (0, -9), (11, 5), (9, 8), (-5, -6)): s.put(x, y, ROCK, ONE)
            for x, y in ((5, 2), (6, 2), (6, 3)): s.put(x, y, CRATE, ONE)
            s.put(-4, 2, FIRE, ONE); s.put(7, -1, BARREL, ONE); s.put(8, -1, BARREL, ONE)
        elif kind == 'farm':
            s.put(-8, -4, BARN, *[(a, b) for a in (-2, -1, 0, 1, 2) for b in (-2, -1, 0)])
            for x in (5, 8, 11): s.put(x, -9, FENCE, (-1, 0), (0, 0), (1, 0)); s.put(x, 1, FENCE, (-1, 0), (0, 0), (1, 0))
            for y in range(-7, 0, 2):
                for x in (5, 8, 11): s.put(x, y, 23 if (x + y) % 2 else 176)
            s.put(-4, 2, FIRE, ONE); s.put(-10, 3, CRATE, ONE); s.put(-9, 3, CRATE, ONE); s.put(-5, -2, BARREL, ONE); s.tower(8, 7)
        elif kind == 'oasis':
            for x, y in s.pool():
                t = s.at(x, y); t['layers'][0] = WATER; t['blocked'] = 1
            for x, y in ((3, -4), (10, -3), (7, -8), (11, -7), (2, -8), (-8, -6), (-10, 3), (9, 6), (-5, -8)): s.put(x, y, PALM, ONE)
            s.put(-7, 0, 130, (-1, 0), (0, 0), (1, 0)); s.put(-4, 3, FIRE, ONE); s.put(6, 1, CRATE, ONE); s.put(7, 1, BARREL, ONE); s.tower(-8, 8)
        save(f'maps/map_{s.m}.json', s.file)


OPEN = {(m, x, y) for m, x, y in load('world_layout.json')['open']}
OUTDOOR = {10, 52, 118, 110, 55, 56, 133, 131, 320, 75, 150, 182}


def room(m, near, r, taken):
    """The clear outdoor tile nearest to a spot, with r clear tiles around it and a
    way out of town."""
    t = load(f'maps/map_{m}.json')['tiles']
    def free(x, y):
        v = t.get(f'{y},{x}')
        return v is not None and not v.get('blocked') and not v.get('exit')
    def clear(x, y):
        v = t.get(f'{y},{x}')
        return free(x, y) and len(v['layers']) > 1 and not v['layers'][1] and v['layers'][0] in OUTDOOR or free(x, y) and len(v['layers']) == 1
    def out(x, y):
        seen, q = {(x, y)}, [(x, y)]
        for a, b in q:
            if a in (1, 100) or b in (1, 100): return True
            for c in ((a + 1, b), (a - 1, b), (a, b + 1), (a, b - 1)):
                if c not in seen and free(*c): seen.add(c); q.append(c)
        return False
    spots = sorted(((x - near[0]) ** 2 + (y - near[1]) ** 2, x, y) for x in range(8, 93) for y in range(8, 93))
    for _, x, y in spots:
        if all(max(abs(x - a), abs(y - b)) >= 5 for a, b in taken) and all(clear(x + a, y + b) for a in range(-r, r + 1) for b in range(-r, r + 1)) \
                and not any((t.get(f'{y + k},{x + j}', {}).get('layers', [0, 0]) + [0, 0])[1] > 1000 for j in range(-4, 5) for k in range(1, 9)) and out(x, y):
            return x, y
    raise SystemExit(f'no room on map {m}')


def centre(m):
    """Where the townsfolk are."""
    t = load(f'maps/map_{m}.json')['tiles']
    p = [tuple(map(int, k.split(',')))[::-1] for k, v in t.items() if v.get('npc_index')]
    return (sum(a for a, _ in p) / len(p), sum(b for _, b in p) / len(p)) if p else (50, 50)


def main():
    lands, depots = [], {}
    was = load('lands.json') if os.path.exists(D + 'lands.json') else {'lands': [], 'depots': {}}     # towns keep the places found for them
    banner = {l['id']: (l['x'], l['y']) for l in was['lands']}; stand = {i: (d['x'], d['y']) for i, d in was['depots'].items()}
    for i, (name, kind, m, x, y, lv, n, near, goods, amount, gold) in OUT.items():
        s = Site(m, x, y); s.build(kind)
        lands.append(dict(id=i, name=name, kind='outpost', map=m, x=x, y=y, level=lv, guards=n, near=near, goods=goods, amount=amount, gold=gold))
    for i, (name, m, lv, n, wants, makes, kind, trade) in TOWN.items():
        taken = []; c = {'castlefall': (16, 54)}.get(i, centre(m))
        if kind:
            x, y = banner.get(i) or room(m, c, 2, taken); taken.append((x, y))
            lands.append(dict(id=i, name=name, kind=kind, map=m, x=x, y=y, level=lv, guards=n))
        if trade:
            x, y = stand.get(i) or room(m, c, 2, taken)
            depots[i] = dict(name=name, map=m, x=x, y=y, wants=wants, makes=makes)
        if i in ('greathill', 'woodhill'):                              # a green of their own in the trees
            f = load(f'maps/map_{m}.json')
            for cx, cy in taken + [(depots[i]['x'], depots[i]['y'])]:
                for a in range(-4, 5):
                    for b in range(-3, 6):
                        q = f['tiles'][f'{cy + b},{cx + a}']
                        if len(q['layers']) > 1 and q['layers'][1] in (17, 78, 82, 83, 124, 125, 24): q['layers'][1] = 0; q.pop('blocked', None)
                        if a * a + b * b <= 7: q['layers'][0] = DIRT
            save(f'maps/map_{m}.json', f)
        print(i, taken, depots.get(i))
    json.dump({'lands': lands, 'depots': depots}, open(D + 'lands.json', 'w', encoding='utf8', newline='\n'), indent=1)

    O, N = load('objects.json'), load('npcs.json')
    o = {k: ([] if isinstance(v, list) else 0) for k, v in O['entries']['437'].items() if k not in ('needs', 'make_count')}
    o.update(name='trade pack', category='Trade', grh_index=29930, obj_type=63, value='0', about='Sell it to a trade factor in another town.')
    O['entries']['453'] = o
    if 'count' in O: O['count'] = len(O['entries'])
    for i, name, head, body in ((537, 'a trade factor', 13, 22), (538, 'a fence', 32, 38)):
        N['entries'][str(i)] = {**N['entries']['536'], 'name': name, 'head': head, 'body': body, 'npc_number': i, 'category': 'Trade', 'inventory': []}
    if 'count' in N: N['count'] = len(N['entries'])
    save('objects.json', O); save('npcs.json', N)
    W = load('npc_spawns.json')
    for m in list(W):
        W[m] = [e for e in W[m] if int(e.get('npc_index', 0)) not in (537, 538)]
        if not W[m]: del W[m]
    for d in depots.values(): W.setdefault(str(d['map']), []).append(dict(npc_index=537, x=d['x'], y=d['y']))
    for m, x, y in FENCE_AT:
        x, y = room(m, (x, y), 1, []); W.setdefault(str(m), []).append(dict(npc_index=538, x=x, y=y)); print('fence', m, x, y)
    save('npc_spawns.json', W)


if __name__ == '__main__':
    main()
