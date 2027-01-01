"""Write data/pets.json (the animals that can be kept), the items they are traded
as, and the stable keeper. Safe to run again. Then run tools/art/make_mounts.py."""
import json, os
D = os.path.dirname(os.path.abspath(__file__)) + '/../../EraOnline/data/'
GRASS = [6, 99, 95, 108, 118, 127, 131]                     # apple, carrots, bread, grapes, melon, pumpkin, strawberries
MEAT = [117, 156, 307, 232, 233, 234, 346]                  # raw and roasted meat, fish, and bits of animals
ALL = sorted(GRASS + MEAT + [100, 106, 107])
# npc: name, taming needed, health, damage, food, ride speed %, price, shop pays at most, about
S = {516: ('Chicken', 1, 30, (1, 3), GRASS, 0, 60, 6, 'Braver than it looks. Slightly.'),
     513: ('Sheep', 4, 55, (2, 4), GRASS, 0, 150, 12, 'Warm, woolly and loyal.'),
     515: ('Pig', 6, 65, (3, 5), ALL, 0, 200, 15, 'Eats anything.'),
     509: ('Giant Snake', 8, 45, (3, 6), MEAT, 0, 260, 18, 'Quiet company.'),
     514: ('Cow', 10, 95, (3, 6), GRASS, 0, 320, 24, 'Hard to knock over.'),
     508: ('Bat', 12, 45, (4, 7), MEAT, 0, 350, 26, 'Flutters along behind you.'),
     528: ('Tree Snake', 14, 55, (5, 8), MEAT, 0, 420, 30, 'Bites harder than its cousins.'),
     518: ('Horse', 15, 110, (5, 8), GRASS, 50, 1500, 90, 'The fastest way along a road.'),
     510: ('Spider', 18, 70, (6, 10), MEAT, 0, 650, 45, 'Eight legs, one friend.'),
     517: ('Camel', 20, 130, (5, 9), GRASS, 40, 1300, 80, 'Steady, patient, rather smug.'),
     512: ('Deer', 22, 90, (6, 11), GRASS, 0, 800, 55, 'Shy until somebody threatens you.'),
     531: ('Brown Bear', 35, 170, (10, 16), ALL, 25, 4500, 220, 'Slower than a horse, and nobody argues with it.'),
     532: ('Polar Bear', 45, 200, (12, 19), MEAT, 30, 7000, 300, 'King of the snowfields, with a saddle on.'),
     529: ('Cyclop Whelp', 60, 230, (16, 25), MEAT, 0, 12000, 400, 'Will grow. Not yet, happily.'),
     524: ('Demon', 80, 260, (22, 33), MEAT, 0, 25000, 600, 'Bound to you. Keep it fed.')}
OBJ0, TYPE = 438, 62
WILD = {79: [(8, 42), (24, 44), (36, 62), (40, 74)]}


def load(n): return json.load(open(D + n, encoding='utf8'))
def save(n, d, **k):
    raw = open(D + n, 'rb').read(2000) if os.path.exists(D + n) else b''
    json.dump(d, open(D + n, 'w', encoding='utf8', newline='\r\n' if b'\r\n' in raw else '\n'), **k)


old = load('pets.json') if os.path.exists(D + 'pets.json') else {'species': {}}
O, N = load('objects.json'), load('npcs.json')
P = {'species': {}}
for n, (npc, (name, need, hp, dmg, food, speed, price, most, about)) in enumerate(S.items()):
    e = P['species'][str(npc)] = dict(name=name, need=need, hp=hp, dmg=list(dmg), food=food, eats={'GRASS': 'fruit, carrots and bread', 'MEAT': 'meat and fish', 'ALL': 'nearly anything'}['GRASS' if food is GRASS else 'MEAT' if food is MEAT else 'ALL'], obj=OBJ0 + n, about=about)
    if speed:
        e['ride'] = {**old['species'].get(str(npc), {}).get('ride', {}), 'speed': speed}
    e['icon'] = 29900 + n
    o = {k: ([] if isinstance(v, list) else 0) for k, v in O['entries']['437'].items() if k not in ('needs', 'make_count')}
    o.update(name=f'{name} on a lead', category='Animal', grh_index=29900 + n, obj_type=TYPE, value=str(price), pickable=1, sellable=1, pet=npc, shop_max=most,
             about=f'Use it to make the animal yours.{f" Can be ridden, {speed}% faster than walking." if speed else ""}{f" Needs Animal Taming {need // 2}." if need >= 35 else ""}')
    O['entries'][str(OBJ0 + n)] = o
if 'count' in O: O['count'] = len(O['entries'])
for i, v in N['entries'].items():
    v['tameable'] = int(i in P['species'])                  # dragons, yetis and grown cyclopes bow to nobody
for i in ('517', '518'):
    N['entries'][i]['hostile'] = 0                          # horses and camels do not hunt people
k = {**N['entries']['16'], 'name': 'a stable keeper', 'head': 11, 'body': 17, 'movement': 1, 'npc_type': 200, 'npc_number': 536, 'category': 'Animal'}
goods = [S_ for S_ in (518, 517, 513, 516)]
k['inventory'] = [dict(slot=j + 1, obj_index=x, amount=0, equipped=0) for j, x in enumerate([P['species'][str(g)]['obj'] for g in goods] + [99, 6, 117])]
N['entries']['536'] = k
if 'count' in N: N['count'] = len(N['entries'])
save('pets.json', P, indent=1)
save('objects.json', O, **({'indent': 2} if b'\n  ' in open(D + 'objects.json', 'rb').read(300) else {'separators': (',', ':')}))
save('npcs.json', N, **({'indent': 2} if b'\n  ' in open(D + 'npcs.json', 'rb').read(300) else {'separators': (',', ':')}))

# who stands where: the keeper and two of their animals at the west gate, and some
# wild horses not too far off
W = load('npc_spawns.json')
def free(m, x, y):
    return not load(f'maps/map_{m}.json')['tiles'].get(f'{y},{x}', {}).get('blocked')
mine = {'a stable horse', 'a stable camel'}
new = {81: [dict(npc_index=536, x=12, y=46)] + [dict(name=n, body=b, head=0, heading=h, hostile=0, level=1, max_hp=500, max_hit=0, min_hit=0, movement=1, npc_type=0, x=x, y=y, gold=0, weapon_anim=0, shield_anim=0)
            | {'def': 0} for n, b, h, x, y in (('a stable horse', 46, 2, 7, 45), ('a stable camel', 45, 4, 14, 48))],
       79: [dict(npc_index=518, x=x, y=y, wild=1) for x, y in WILD[79]]}
for m, es in new.items():
    W[str(m)] = [e for e in W.get(str(m), []) if int(e.get('npc_index', 0)) != 536 and e.get('name') not in mine and not e.get('wild')] + es
    for e in es: assert free(m, e['x'], e['y']), (m, e)
raw = open(D + 'npc_spawns.json', 'rb').read(400)
save('npc_spawns.json', W, **({'indent': 4} if b'\n ' in raw else {}))
