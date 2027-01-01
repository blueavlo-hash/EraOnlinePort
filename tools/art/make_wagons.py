"""Pre-render the three wagons, the trade pack and the banners of the factions.

Wagons are bodies 67 to 69, eight steps and four sides like the creatures, but
standing on the middle of their tile, so bodies.json says how many rows of the
picture are below it ("low"). Trade pack: 29930 (bag and ground) and 29931-29934
(on a back, north, east, south, west). Banners: 30200 + colour * 10 + frame, the
last colour being the crown's.
"""
import json, sys
from math import cos, pi, sin
from multiprocessing import Pool
import numpy as np
from PIL import Image
from make_creatures import BASE, Model, horse

LOW = 30
WOOD, DARK, IRON, CANVAS, HAY, ROPE = (150, 100, 56), (98, 62, 34), (74, 74, 82), (226, 214, 186), (206, 170, 84), (186, 152, 98)
COLORS = [(190, 40, 40), (38, 82, 180), (36, 130, 60), (226, 180, 44), (116, 52, 150), (226, 116, 32), (34, 148, 156), (214, 104, 150), (232, 228, 216), (44, 44, 52), (122, 76, 42), (150, 196, 60), (150, 24, 44)]


def wheel(m, x, y, r, turn, wood, iron):
    rim = [(x + r * cos(a), y, r + .6 + r * sin(a)) for a in np.linspace(0, 2 * pi, 25)]
    m.tube(rim, 1.15, iron); m.tube([(x + (p[0] - x) * .84, y, r + .6 + (p[2] - r - .6) * .84) for p in rim], 1.1, wood)
    for k in range(8):
        a = turn + k * pi / 4; m.tube([(x, y, r + .6), (x + r * .84 * cos(a), y, r + .6 + r * .84 * sin(a))], .75, wood)
    m.tube([(x, y - 1.2, r + .6), (x, y + 1.2, r + .6)], 2, iron)


def bed(m, a, b, w, z, high, wood, dark, step):
    """Planks from a to b, with sides."""
    for y in np.arange(-w, w + .1, 2.0): m.tube([(a, y, z), (b, y, z)], 1.15, wood if int(y / 2) % 2 else dark)
    for s in (1, -1):
        for k in np.arange(2, high + .1, 2.4): m.tube([(a, s * (w + .8), z + k), (b, s * (w + .8), z + k)], 1.25, wood)
        for x in np.linspace(a + 1, b - 1, 4): m.tube([(x, s * (w + 1.9), z - 1), (x, s * (w + 1.9), z + high + 1.5)], .9, dark)
    for x in (a, b):
        for k in np.arange(2, high + .1, 2.4): m.tube([(x, -w, z + k), (x, w, z + k)], 1.15, wood)


def sack(m, p, r, c, rope):
    p = np.array(p, float); m.tube([p, p + [0, 0, r * .7]], [r, r * .82], c); m.ball(p + [0, 0, r * 1.5], r * .42, c); m.tube([p + [-.8, 0, r * 1.25], p + [.8, 0, r * 1.25]], r * .42, rope)


def crate(m, p, h, wood, dark):
    x, y, z = p
    for k in np.linspace(-h, h, 5): m.sheet((x - h, y + k, z), (x + h, y + k, z), (x - h, y + k, z + 2 * h), (x + h, y + k, z + 2 * h), .8, wood)
    for a in (-h, h):
        for b in (-h, h): m.tube([(x + a, y + b, z), (x + a, y + b, z + 2 * h)], 1.05, dark)
    for z2 in (z, z + 2 * h):
        for a in (-h, h): m.tube([(x + a, y - h, z2), (x + a, y + h, z2)], 1.0, dark); m.tube([(x - h, y + a, z2), (x + h, y + a, z2)], 1.0, dark)


def parts(m): return (m.mat(WOOD, amount=.16), m.mat(DARK, amount=.14), m.mat(IRON, kind='metal'), m.mat(CANVAS, kind='cloth', amount=.08), m.mat(HAY, kind='fur', amount=.25), m.mat(ROPE))


def handcart(i):
    m = Model(); w, d, ir, cv, hay, rp = parts(m); t = -2 * pi * i / 32
    bed(m, -17, 13, 8.5, 11, 5, w, d, i)
    for s in (1, -1):
        wheel(m, -3, s * 12.6, 9.6, t, w, ir); m.tube([(12, s * 8, 12), (26, s * 7, 15), (38, s * 6, 20)], [1.5, 1.4, 1.2], d)
    m.tube([(37, -6.4, 20), (37, 6.4, 20)], 1.3, d); m.tube([(-3, -12, 10), (-3, 12, 10)], 1.4, d)
    for p, r in (((-10, 3, 15), 5.4), ((-9, -4.5, 14.6), 4.8), ((1, 3.6, 14.6), 4.9)): sack(m, p, r, m.mat((196, 166, 112), kind='cloth', amount=.08), rp)
    crate(m, (4, -4, 12.4), 3.8, w, d)
    return m


def drawn(i, back=-25):
    """The horse that draws it, in harness, and the shafts."""
    m = horse(i); m.balls = [(x + 29, y, z, r, c) for x, y, z, r, c in m.balls]; w, d, ir, cv, hay, rp = parts(m); k = m.mat((66, 40, 26)); bob = abs(sin(2 * pi * i / 8)) * .5
    for s in (1, -1):
        m.tube([(back + 24, s * 9, 15), (26, s * 9.6, 18), (47, s * 8.2, 20)], [1.5, 1.4, 1.1], d)
    for x, r in ((20, 8.4), (42, 8.9)):
        m.tube([(x + 29 - 29, r * sin(a), 22.4 + bob + r * cos(a)) for a in np.linspace(-2.2, 2.2, 15)], 1.0, k)
    return m, (w, d, ir, cv, hay, rp)


def farm(i):
    m, (w, d, ir, cv, hay, rp) = drawn(i); t = -2 * pi * i / 32
    bed(m, -58, -6, 11, 13, 7, w, d, i)
    for s in (1, -1):
        wheel(m, -47, s * 15.4, 11, t, w, ir); wheel(m, -15, s * 15.4, 9.6, t, w, ir)
    for x in (-47, -15): m.tube([(x, -15, 10.6), (x, 15, 10.6)], 1.5, d)
    r = np.random.default_rng(4)
    for x in (-50, -42, -34): m.tube([(x, -7, 18), (x, 7, 18)], 5.6, hay); m.tube([(x + 1, -4, 22), (x + 1, 4, 22)], 4.6, hay)
    for q in ((-22, 4.5, 17), (-22, -5, 17), (-14, 5, 16.6)): sack(m, q, 5.4, m.mat((196, 166, 112), kind='cloth', amount=.08), rp)
    crate(m, (-13, -5, 14.4), 4, w, d); m.tube([(-7, -9, 23), (-7, 9, 23)], 1.8, w)
    return m


def covered(i):
    m, (w, d, ir, cv, hay, rp) = drawn(i); t = -2 * pi * i / 32
    bed(m, -62, -4, 12, 14, 7, w, d, i); dk = m.mat((58, 46, 38))
    for s in (1, -1):
        wheel(m, -50, s * 16.6, 12.4, t, w, ir); wheel(m, -14, s * 16.6, 10.4, t, w, ir)
    for x in (-50, -14): m.tube([(x, -16, 11.6), (x, 16, 11.6)], 1.6, d)
    hoop = lambda x, g=0: [(x, (12.6 + g) * sin(a) * (1 if abs(a) < pi / 2 else 1), 25 + (19 + g) * max(0, cos(a)) - (0 if abs(a) <= pi / 2 else (abs(a) - pi / 2) * 8)) for a in np.linspace(-2.0, 2.0, 27)]
    for x in np.arange(-63, -9, 1.0):
        sag = 1.1 * abs(sin((x + 63) / 54 * pi * 4)); m.tube([(px, py * (1 - sag * .03), pz - sag * .8) for px, py, pz in hoop(x)], 1.0, cv)
    for x in (-63, -49.5, -36, -22.5, -9.4): m.tube(hoop(x, .8), 1.0, rp)
    for x in (-60.5, -12):
        for k in np.linspace(0, 1, 8): m.tube([(x, -11.4 * (1 - k * k) ** .5, 25 + 17 * k), (x, 11.4 * (1 - k * k) ** .5, 25 + 17 * k)], 1.6, dk)
    m.tube([(-4, -10, 24), (-4, 10, 24)], 2.0, w)
    return m


WAGONS = {67: (handcart, 92, 76), 68: (farm, 148, 110), 69: (covered, 152, 116)}


def pack(big=1.):
    """A wicker frame with a canvas roll, its flap and rope."""
    m = Model(); w, d, ir, cv, hay, rp = parts(m); c = m.mat((174, 132, 80), kind='cloth', amount=.1); f = m.mat((120, 78, 44), kind='cloth', amount=.08)
    for z in np.arange(2, 15, 1.5): m.tube([(0, -6.5, z), (0, 6.5, z)], 4.6 if z < 13 else 4.0, c)
    for z in (11, 13, 14.5): m.tube([(.6, -6.7, z), (.6, 6.7, z)], 4.9, f)
    m.tube([(0, -8.4, 20), (0, 8.4, 20)], 3.6, cv)
    for s in (1, -1):
        m.tube([(5.2, s * 3.6, 1), (5.9, s * 3.6, 13), (3, s * 3.6, 22), (-4, s * 3.6, 21), (-5.6, s * 3.6, 2)], .95, rp)
    m.tube([(5.6, -7, 7), (5.6, 7, 7)], .8, rp); m.ball((6.6, 0, 11), 1.5, m.mat((220, 180, 70), kind='metal'))
    if big != 1: m.balls = [(x * big, y * big, z * big, r * big, k) for x, y, z, r, k in m.balls]
    return m


def banner(job):
    c, i = job; m = Model(.25); w, d, ir, *_ = parts(m); col = COLORS[c]; cloth = m.mat(col, tuple(int(v * .6) for v in col), 'cloth', .05); gold = m.mat((226, 184, 78), kind='metal')
    m.tube([(0, 0, 0), (0, 0, 74)], [1.7, 1.3], d); m.ball((0, 0, 76), 2.4, gold); m.tube([(0, -1, 70), (0, 25, 70)], 1.2, d); m.ball((0, 25.6, 70), 1.6, gold)
    for k in (0, .5, 1, 1.5): m.ball((1, 3, k * 2 - 1), 3 - k, m.mat((120, 116, 110)))
    a = 2 * pi * i / 6
    for s in np.linspace(0, 1, 36):
        y = 2.5 + 21 * s; end = 30 + 9 * abs(s - .5) * -2
        for z in np.linspace(0, 1, 52):
            wave = sin(z * 5 + s * 2 - a) * 2.6 * z; zz = 69 - z * (34 - end * .0 + 7 * abs(s - .5) * 2)
            m.ball((wave, y + sin(z * 4 - a) * .8 * z, zz), .8, gold if s < .05 or s > .95 or z > .965 else cloth)
    return job, m.draw(2, 64, 160)


def render(job):
    b, i = job; m = WAGONS[b][0](i); w, h = WAGONS[b][1:]
    return job, [m.draw(k, w + 40, 2 * h + 80) for k in range(4)]


def main():
    gp, bp = BASE + 'data/grh_data.json', BASE + 'data/bodies.json'; G, B = json.load(open(gp, encoding='utf8')), json.load(open(bp, encoding='utf8')); E = G['entries']
    def one(g, num, x, y, w, h): E[str(g)] = dict(num_frames=1, frames=[g], speed=0, file_num=num, sx=x, sy=y, pixel_width=w, pixel_height=h)
    with Pool(6) as pool:
        got = dict(pool.imap_unordered(render, [(b, i) for b in WAGONS for i in range(8)])); flags = dict(pool.imap_unordered(banner, [(c, i) for c in range(len(COLORS)) for i in range(6)]))
    for n, (b, (_, w, h)) in enumerate(WAGONS.items()):
        sheet = np.zeros((h * 4, w * 8, 4), np.uint8); cut = 0; base = 30000 + n * 50
        for k in range(4):
            for i in range(8):
                im = got[b, i][k]; g = int(im.shape[0] * .75); part = im[g + LOW - h:g + LOW, 20:20 + w]; cut += int((im[..., 3] > 0).sum() - (part[..., 3] > 0).sum())
                sheet[k * h:k * h + h, i * w:i * w + w] = part; one(base + k * 8 + i, 4740 + n, i * w, k * h, w, h)
            E[str(base + 32 + k)] = dict(num_frames=8, frames=[base + k * 8 + i for i in range(8)], speed=2, file_num=4740 + n, sx=0, sy=k * h, pixel_width=w, pixel_height=h)
        Image.fromarray(sheet).save(f'{BASE}assets/graphics/grh{4740 + n}.png', optimize=True); print(b, 'pixels cut off', cut)
        B['entries'][str(b)] = dict(walk=[base + 32 + k for k in range(4)], head_offset_x=0, head_offset_y=0, own_head=True, low=LOW - 8)
    im = pack(1.25).draw(2, 40, 80); ys = np.nonzero(im[..., 3].any(1))[0]; cell = np.zeros((40, 40, 4), np.uint8); part = im[ys[0]:ys[-1] + 1]; cell[39 - len(part):39] = part
    Image.fromarray(cell).save(f'{BASE}assets/graphics/grh4743.png', optimize=True); one(29930, 4743, 0, 0, 40, 40)
    sheet = np.zeros((36, 144, 4), np.uint8)
    for k in range(4):                                       # on a back the flap faces away from the wearer
        im = pack(.92).draw((k + 2) % 4, 36, 80); ys = np.nonzero(im[..., 3].any(1))[0]; part = im[ys[0]:ys[-1] + 1][-36:]; sheet[36 - len(part):, k * 36:k * 36 + 36] = part; one(29931 + k, 4744, k * 36, 0, 36, 36)
    Image.fromarray(sheet).save(f'{BASE}assets/graphics/grh4744.png', optimize=True)
    sheet = np.zeros((96 * len(COLORS), 64 * 6, 4), np.uint8)
    for (c, i), im in flags.items(): sheet[c * 96:c * 96 + 96, i * 64:i * 64 + 64] = im[30:126]; one(30200 + c * 10 + i, 4745, i * 64, c * 96, 64, 96)
    Image.fromarray(sheet).save(f'{BASE}assets/graphics/grh4745.png', optimize=True)
    B['entries'] = dict(sorted(B['entries'].items(), key=lambda p: int(p[0])))
    if 'count' in B: B['count'] = len(B['entries'])
    G['count'] = len(E)
    json.dump(G, open(gp, 'w', encoding='utf8', newline='\n'), separators=(',', ':')); json.dump(B, open(bp, 'w', encoding='utf8', newline='\r\n'), indent=2)


if __name__ == '__main__':
    main()
