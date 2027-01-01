"""Draw the working tools (held while mining, smithing, fishing...) and the item
pictures for crafting: coal, gems, parts, meals and the pickaxe.

Tools are only ever seen in a working hand, so they have one flat picture each,
like a weapon's swing picture (see make_people.py). Run: python make_tools.py
"""
from math import cos, pi, sin
import numpy as np
from PIL import Image
from make_creatures import BASE, Model
from make_people import read, write

WOODC, IRON, DARK = (122, 80, 46), (168, 174, 186), (92, 94, 104)


def pick(m, t):
    t((-5, 0, 0), (13, 0, 0), .9, .9, m.mat(WOODC)); b = m.mat(IRON, kind='metal')
    for s in (1, -1):
        q = [(12.6 - .05 * v * v, 0, s * v) for v in np.linspace(0, 8.6, 9)]
        for k, (a, c) in enumerate(zip(q, q[1:])):
            t(a, c, 1.25 - k * .12, 1.13 - k * .12, b)
    t((12.6, 0, -1.3), (12.6, 0, 1.3), 1.5, 1.5, m.mat(DARK, kind='metal'))


def hammer(m, t):
    t((-4, 0, 0), (10, 0, 0), .85, .85, m.mat(WOODC)); t((10.6, 0, -3.6), (10.6, 0, 3.6), 2.0, 2.0, m.mat((146, 150, 162), kind='metal')); t((10.6, 0, 3.4), (10.6, 0, 4.2), 2.15, 2.15, m.mat(DARK, kind='metal'))


def skewer(m, t):
    t((-4, 0, 0), (17, 0, 0), .5, .35, m.mat((150, 152, 160), kind='metal')); f = m.mat((156, 78, 44), (110, 48, 30))
    for x, r in ((9, 2.3), (12.4, 2.6), (15.2, 1.9)):
        t((x - .7, 0, 0), (x + .7, 0, .3), r, r, f)


def rod(m, t):
    t((-4, 0, 0), (21, 0, 1.4), .85, .35, m.mat((146, 98, 54))); t((-.5, 0, -1), (.5, 0, -1), 1.3, 1.3, m.mat((92, 92, 100), kind='metal'))


def saw(m, t):
    b = m.mat((190, 194, 204), kind='metal')
    for v in np.linspace(0, 1, 7):
        t((2, 0, 1.4 - v * 3), (15, 0, 1.2 - v * 1.4), .55, .5, b)
    for x in np.linspace(3, 14, 8):
        t((x, 0, -1.3 + (x - 3) * .1), (x + .4, 0, -2.4 + (x - 3) * .1), .5, .2, b)
    for a, c in (((-3, 0, -2), (-3, 0, 2)), ((-3, 0, 2), (1, 0, 1.6)), ((-3, 0, -2), (1, 0, -1.6)), ((1, 0, -1.6), (1, 0, 1.6))):
        t(a, c, .95, .95, m.mat(WOODC))


def needle(m, t):
    t((-1, 0, 0), (8, 0, 0), .55, .25, m.mat((214, 218, 228), kind='metal')); r = m.mat((186, 52, 48), kind='cloth', amount=0)
    q = [(-1 - v * 1.2, 0, 2.2 * sin(v * 1.1)) for v in np.linspace(0, 5, 9)]
    for a, c in zip(q, q[1:]):
        t(a, c, .4, .4, r)


TOOL = {13: pick, 14: hammer, 15: skewer, 16: rod, 17: saw, 18: needle}


# ---- item pictures: x to the right, z up, 32x32 around the middle -----------

def lumps(m, t, c, kind='skin', seed=3, n=9, r=3.4):
    g = np.random.default_rng(seed); k = [m.mat(tuple(int(v * s) for v in c), kind=kind) for s in (1, .8, 1.2)]
    for i in range(n):
        x, z = g.uniform(-6.5, 6.5), g.uniform(-5, 1); z += 3.5 - abs(x) * .5; m.tube([(x - 1, -z * .3, z), (x + 1.2, -z * .3, z + g.uniform(-1, 1))], [r * g.uniform(.7, 1), r * .8], k[i % 3])


def gem(c):
    def f(m, t):
        lumps(m, t, (112, 104, 98), seed=5, n=7, r=2.7); a = m.mat(c, tuple(v // 2 for v in c), kind='metal')
        for x, z, l, q in ((0, 0, 9, .1), (-4, -2, 6, -.5), (4, -2, 6.5, .5), (1.8, -1, 7, .3)):
            e = (x + l * sin(q), -6, z + l * cos(q)); t((x, -6, z), (x + l * .7 * sin(q), -6, z + l * .7 * cos(q)), 1.9, 1.9, a); t((x + l * .7 * sin(q), -6, z + l * .7 * cos(q)), e, 1.9, .2, a)
    return f


def coal(m, t): lumps(m, t, (62, 62, 70), 'metal')


def fittings(m, t):
    a, b = m.mat(IRON, kind='metal'), m.mat((196, 150, 74), kind='metal')
    for q in np.linspace(0, 2 * pi, 30):
        m.ball((-3.6 + 5 * cos(q), 0, 2 + 5 * sin(q)), 1.5, a)
    t((2.5, -3, -7), (10, -3, 2), 1.5, 1.3, b); t((1.8, -3, -7.8), (3.4, -3, -6.2), 2.6, 2.6, b); t((-9, -3, -8), (-3, -3, -7), 1.3, 1.1, a); m.ball((-9, -3, -8), 2.3, a)


def frame(m, t):
    w, d = m.mat((150, 98, 54)), m.mat((110, 68, 38))
    for a, c, k in (((-8, 0, -8), (-8, 0, 8), w), ((8, 0, -8), (8, 0, 8), w), ((-8, -1, 8), (8, -1, 8), w), ((-8, -1, -8), (8, -1, -8), w), ((-8, .5, -8), (8, .5, 8), d)):
        t(a, c, 1.7, 1.7, k)
    for x in (-8, 8):
        for z in (-8, 8):
            m.ball((x, -2, z), 2.1, d)


def binding(m, t):
    l, d = m.mat((158, 100, 58), (104, 62, 36)), m.mat((206, 170, 110))
    for k in range(5):
        q = np.linspace(0, 2 * pi, 30); p = [((8 - k * 1.5) * cos(v), -k * .8, (5.6 - k) * sin(v) - 1) for v in q]; m.tube(p, 1.25, l if k % 2 == 0 else m.mat((134, 82, 46)))
    t((6, -5, 2), (10, -5, 9), 1.1, .7, l); m.tube([(-3, -6, -4), (3, -6, -4)], 1.1, d)


def oil(m, t):
    g, c = m.mat((96, 140, 120), (54, 86, 76), kind='metal'), m.mat((214, 168, 60), (150, 100, 30), kind='metal')
    m.ball((0, 0, -3.4), 7, c); t((0, 0, 2), (0, 0, 7), 2.6, 2.2, g); t((0, 0, 7), (0, 0, 7.6), 3, 3, g); t((0, 0, 8.6), (0, 0, 11), 1.9, 2.1, m.mat((150, 104, 62))); m.ball((2.6, -6, -1.4), 1.6, m.mat((252, 232, 168), glow=True))


def plate(m, rx=12, z=-6, c=(206, 200, 190)):
    p = m.mat(c, tuple(int(v * .6) for v in c))
    for r in np.linspace(0, 1, 7):
        for q in np.linspace(0, 2 * pi, 40):
            m.ball((rx * r * cos(q), -3 * r * sin(q), z + 1.3 * r * r * r - 1.8 * r * sin(q) * -.6), 1.1, p)


def pie(m, t):
    plate(m, 12, -7); k = m.mat((214, 158, 84), (150, 96, 46)); d = m.mat((168, 108, 52))
    for r in np.linspace(0, 1, 7):
        for q in np.linspace(0, 2 * pi, 36):
            m.ball((9 * r * cos(q), -4 + 3 * r * sin(q), -2.5 + 2.6 * (1 - r * r) + 2 * r * sin(q) * .6), 1.6, k)
    for q in np.linspace(0, 2 * pi, 16):
        m.ball((9.6 * cos(q), -6 + 3 * sin(q), -3 + 2.4 * sin(q)), 1.7, d)
    f = m.mat((120, 152, 176), kind='metal'); t((-3, -14, 1.4), (3, -14, 1.4), 1.9, 1.3, f); t((3, -14, 1.4), (5.4, -14, 3), 1.0, .5, f); t((3, -14, 1.4), (5.4, -14, -.4), 1.0, .5, f)


def roast(m, t):
    plate(m, 13, -7); k = m.mat((164, 92, 46), (104, 50, 26)); b = m.mat((238, 228, 206)); t((-4, -5, -1), (3, -5, 1), 6, 4.6, k); t((3, -6, 1), (7.5, -6, 3.4), 2.6, 1.8, k); t((7.5, -6, 3.4), (11, -6, 5.6), 1, 1, b); m.ball((11.4, -6, 6.6), 1.5, b); m.ball((12, -6, 5), 1.5, b)
    for x in (-9, 9.5):
        m.ball((x, -8, -4.6), 1.9, m.mat((222, 120, 44)))


def feast(m, t):
    plate(m, 14, -8, (196, 166, 84)); roast_(m, t, -4, 1); f = m.mat((136, 160, 172), (200, 196, 180), kind='metal'); t((3, -9, -4), (9, -9, -3), 2.8, 1.6, f); t((9, -9, -3), (12, -9, -1), 1.2, .4, f); t((9, -9, -3), (12, -9, -5), 1.2, .4, f)
    for x, z, c in ((6, 2, (96, 160, 66)), (9, 1, (190, 44, 44)), (3.4, 4, (226, 176, 62))):
        m.ball((x, -4, z), 2.5, m.mat(c))


def roast_(m, t, x, s):
    k = m.mat((168, 94, 46), (104, 50, 26)); t((x - 3, -5, -1), (x + 2, -5, 1.4), 4.8 * s, 3.8 * s, k); t((x - 1, -6, 3), (x + 2, -6, 8), 2, 1.2, k); m.ball((x + 2.4, -6, 9.4), 1.5, m.mat((238, 228, 206)))


def banquet(m, t):
    plate(m, 15, -9, (222, 186, 84)); roast_(m, t, -5, .95); g = m.mat((110, 52, 140), kind='metal')
    for x, z in ((6, 0), (9, 0), (7.5, -2.6), (4.6, -2.4), (10.4, -2.4), (7.4, 2.4)):
        m.ball((x, -7, z), 1.9, g)
    c = m.mat((226, 190, 88), (150, 104, 40), kind='metal'); t((6, -3, 4), (6, -3, 7), 1, 1.2, c); t((6, -3, 7.4), (6, -3, 11), 2.6, 3, c); m.ball((6, -4.6, 11.4), 2.4, m.mat((140, 30, 44)))


def icon_pick(m, t):
    r = lambda p: (p[0] * .72 - p[2] * .72 - 4, p[1], p[0] * .72 + p[2] * .72 - 4); pick(m, lambda a, c, ra, rb, k: t(r(a), r(c), ra * 1.15, rb * 1.15, k))


ICON = [coal, gem((214, 42, 54)), gem((52, 92, 214)), gem((44, 172, 84)), gem((206, 232, 244)), fittings, frame, binding, oil, pie, roast, feast, banquet, icon_pick]


def main():
    G, WA = read('grh_data'), read('weapon_anims')

    def still(g, num, x, w, h):
        G['entries'][str(g)] = dict(num_frames=1, frames=[g], speed=0, file_num=num, sx=x, sy=0, pixel_width=w, pixel_height=h)
    for n, f in TOOL.items():
        m = Model(0); f(m, lambda a, b, ra, rb, c: m.tube([a, b], [ra, rb], c)); im = m.draw(1, 56, 96)[56:88]; Image.fromarray(im).save(f'{BASE}assets/graphics/grh{4440 + n}.png', optimize=True)
        g = 27900 + n * 4; still(g, 4440 + n, 0, 56, 32); WA['entries'][str(n)] = dict(walk=[0, 0, 0, 0], swing=dict(grh=g, grip=[28, 16], tip=[int(np.nonzero(im[..., 3].any(0))[0][-1]), 16]))
    for i, f in enumerate(ICON):                                    # one file each: the game's windows show whole files
        m = Model(0); f(m, lambda a, b, ra, rb, c: m.tube([a, b], [ra, rb], c)); still(28000 + i, 4470 + i, 0, 32, 32)
        Image.fromarray(m.draw(1, 32, 96)[56:88]).save(f'{BASE}assets/graphics/grh{4470 + i}.png', optimize=True)
    G['count'] = len(G['entries']); WA['count'] = len(WA['entries'])
    write('grh_data', G, dict(separators=(',', ':'))); write('weapon_anims', WA, dict(indent=2))


if __name__ == '__main__':
    main()
