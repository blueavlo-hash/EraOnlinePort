"""Give shopkeepers and guildmasters their own rooms.

In the main city (maps 80 and 81) every one is placed by hand, in the building
with their sign. Elsewhere, those npc_spawns.json put down in the open move into
the nearest empty house, or the one with their sign. Safe to run again.
"""
import collections, json, os, re

D = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'EraOnline', 'data', '')
N = json.load(open(D + 'npcs.json', encoding='utf8'))['entries']
spawns = json.load(open(D + 'npc_spawns.json', encoding='utf8'))
MAPS = {}


def tiles(m):
    if m not in MAPS: MAPS[m] = json.load(open(f'{D}maps/map_{m}.json', encoding='utf8'))['tiles']
    return MAPS[m]


def free(m, x, y):
    return 1 <= x <= 100 and 1 <= y <= 100 and not tiles(m).get(f'{y},{x}', {}).get('blocked')


def name(e): return e.get('name') or N.get(str(int(e['npc_index'])), {}).get('name', '')


# (map it is listed under, name): (map, x, y), or None where the city had the same one twice
CITY = {
    (81, 'a banker'): (81, 34, 37), (81, 'a warrior guildmaster'): (81, 84, 88), (81, 'a paladin guildmaster'): (81, 82, 88), (81, 'a hunter guildmaster'): (81, 84, 75),
    (81, 'a mage guildmaster'): (81, 70, 88), (81, 'a necromancer guildmaster'): (81, 73, 88), (81, 'a cleric guildmaster'): (81, 71, 75), (81, 'a priest of life'): (81, 69, 74),
    (81, 'a Hyliios Priestess'): (81, 68, 77), (81, 'a Griigo Priest'): (81, 70, 78), (81, 'a Bendarr Priest'): (81, 72, 78), (81, 'a Veega Priestess'): (81, 74, 77), (81, 'a Zeendic Priest'): (81, 73, 74),
    (81, 'a thief guildmaster'): (80, 30, 56), (81, 'an assasin guildmaster'): None, (81, 'a bard guildmaster'): (81, 42, 68), (81, 'a merchant guildmaster'): (81, 74, 57), (81, 'a tailor guildmaster'): (81, 78, 57),
    (81, 'a sailor guildmaster'): (81, 82, 57), (81, 'a healer'): (81, 69, 76), (81, 'a blacksmith'): (81, 37, 52), (81, 'a tailor'): (81, 85, 58), (81, 'a merchant'): (81, 52, 43), (81, 'a baker'): (80, 54, 57),
    (81, 'an alchemist'): (81, 46, 46), (81, 'a innkeeper'): (80, 31, 53), (81, 'a professional trainer'): (80, 70, 18), (81, 'a mayor'): (81, 49, 49), (81, 'a cook'): (81, 44, 56),
    (80, 'a blacksmith'): (80, 45, 68), (80, 'a tailor'): (80, 61, 19), (80, 'a banker'): (80, 68, 40), (80, 'an architect'): (80, 84, 20), (80, 'an alchemist'): (80, 88, 57),
}
# people the original map put outside their own shop: (from) -> (to)
MOVED = {80: {(69, 46): (31, 72), (58, 40): (76, 57), (64, 40): (86, 57)}}
WANT = {'an alchemist': (400,), 'a banker': (406,), 'a blacksmith': (413,), 'an armorer': (403, 413), 'a tailor': (442, 443), 'an architect': (438, 415), 'a cook': (444, 425, 405)}
FLOOR = {5, 41, 159, 46, 47, 42, 39, 768, 132, 134, 204, 182}


def city():
    got = collections.defaultdict(list)
    for m in ('80', '81'):
        for e in spawns[m]:
            k = (int(m), name(e))
            if k not in CITY: got[m].append(e); continue
            if CITY[k] is None: continue
            to, x, y = CITY[k]; assert free(to, x, y), (k, 'stands in a wall')
            got[str(to)].append({**e, 'x': float(x), 'y': float(y)})
    seen = set()
    for m in ('80', '81'):
        for e in got[m]:
            at = (m, e['x'], e['y']); assert at not in seen, at; seen.add(at)
        spawns[m] = got[m]


def rooms(m):
    """Enclosed floors people can walk into: lists of tiles."""
    floor = FLOOR | ({55} if m == 115 else set()); seen, out = set(), []
    ok = lambda x, y: free(m, x, y) and int((tiles(m).get(f'{y},{x}', {}).get('layers') or [0])[0]) in floor
    for y in range(1, 101):
        for x in range(1, 101):
            if (x, y) in seen or not ok(x, y): continue
            q, room, door = [(x, y)], [], []
            seen.add((x, y))
            while q:
                a, b = q.pop(); room.append((a, b))
                for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                    n = (a + dx, b + dy)
                    if ok(*n):
                        if n not in seen: seen.add(n); q.append(n)
                    elif free(m, *n): door.append(n)
            if 12 <= len(room) <= 170 and door: out.append((room, door[0]))
    return out


def town(m):
    R = rooms(m); inside = {t: i for i, (r, _) in enumerate(R) for t in r}
    signs = [(int(g), *map(int, reversed(k.split(',')))) for k, t in tiles(m).items() for g in t.get('layers', []) if 400 <= g <= 452]
    used = collections.Counter(inside[p] for p in [(int(e['x']), int(e['y'])) for e in spawns[str(m)]] +
                               [tuple(map(int, reversed(k.split(',')))) for k, t in tiles(m).items() if t.get('npc_index')] if p in inside)
    for e in spawns[str(m)]:
        who, p = name(e), (int(e['x']), int(e['y']))
        if who not in WANT or p in inside: continue
        best = None
        for i, (r, door) in enumerate(R):
            cx, cy = sum(a for a, _ in r) / len(r), sum(b for _, b in r) / len(r); far = max(abs(cx - p[0]), abs(cy - p[1]))
            if far > 45 or used[i] > 1: continue
            mine = any(g in WANT[who] and min(max(abs(x - a), abs(y - b)) for a, b in r) <= 7 for g, x, y in signs)
            s = far + 30 * used[i] - 60 * mine
            if best is None or s < best[0]: best = (s, i)
        if best is None: print(m, who, p, 'stays'); continue
        i = best[1]; r, door = R[i]; used[i] += 1; cx = sum(a for a, _ in r) / len(r); top = min(b for _, b in r)
        taken = {(int(o['x']), int(o['y'])) for o in spawns[str(m)]} | {door}
        t = min((t for t in r if t not in taken and (t[0], t[1] + 1) in r), key=lambda t: (abs(t[0] - cx - 2 * (used[i] - 1)) + abs(t[1] - top - 2)))
        print(m, who, p, '->', t, 'room', len(r)); e['x'], e['y'] = float(t[0]), float(t[1])


if __name__ == '__main__':
    city()
    for m, moves in MOVED.items():
        f = f'{D}maps/map_{m}.json'; s = open(f, encoding='utf8', newline='').read(); J = json.loads(s)['tiles']
        for (x, y), (a, b) in moves.items():
            i = J.get(f'{y},{x}', {}).get('npc_index')
            if not i: continue                                        # done before
            assert free(m, a, b); k = s.index(f'"{y},{x}":'); end = s.index('"npc_index"', k); assert end - k < 200
            s = s[:k] + re.sub(r'"npc_index":\s*[\d.]+', '"npc_index": 0', s[k:k + 400], count=1) + s[k + 400:]
            spawns[str(m)].append({'npc_index': float(i), 'x': float(a), 'y': float(b)})
        open(f, 'w', encoding='utf8', newline='').write(s); json.loads(s); MAPS.pop(m, None)
    for m in (1, 3, 18, 115, 140, 142): town(m)
    json.dump(spawns, open(D + 'npc_spawns.json', 'w', encoding='utf8', newline='\n'), indent=4)
