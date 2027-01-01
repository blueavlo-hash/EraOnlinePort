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


def sickle(m, t):
    t((-4, 0, 0), (4, 0, 0), 1.1, 1.0, m.mat(WOODC)); b = m.mat((196, 202, 212), kind='metal')
    q = [(4 + 6.2 * (1 - cos(v)), 0, 7 * sin(v)) for v in np.linspace(0, 2.5, 12)]
    for k, (a, c) in enumerate(zip(q, q[1:])):
        t(a, c, 1.25 - k * .08, 1.17 - k * .08, b)


def pestle(m, t):
    k = m.mat((186, 182, 174)); t((-4, 0, 0), (6, 0, 0), .9, 1.1, k); t((6, 0, 0), (9, 0, 0), 1.9, 2.1, k)


TOOL = {13: pick, 14: hammer, 15: skewer, 16: rod, 17: saw, 18: needle, 19: sickle, 20: pestle}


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


# ---- herbs, as picked (tied, lying) and as they grow -------------------------

def leaf(m, a, b, w, c):
    a, b = np.array(a, float), np.array(b, float)
    for v in np.linspace(0, 1, 8):
        m.ball(tuple(a + (b - a) * v), w * (.35 + sin(pi * min(1, v * 1.02)) * .8), c)


def herb(kind, grown):
    """One of the seven. Grown plants stand on the ground and are a little larger."""
    def f(m, t):
        g = np.random.default_rng(kind + 20); s = 1.0 if grown else .8; z0 = -12 if grown else -9
        st = m.mat(((92, 132, 58), (126, 150, 132), (120, 146, 74), (96, 130, 50), (110, 150, 160), (70, 74, 60), (110, 56, 46))[kind])
        if kind == 0:                                               # sage: leafy, with small purple spikes
            l = m.mat((112, 158, 92)); fl = m.mat((154, 104, 202))
            for q in np.linspace(-1, 1, 7):
                e = (11 * q * s, -2 - abs(q) * 3, z0 + (17 - 7 * abs(q)) * s); t((0, 0, z0), e, .8, .6, st); leaf(m, (e[0] * .45, -3, z0 + 5 * s), (e[0] * .9 + 2 * q, -5, z0 + 9 * s), 1.7, l)
                for v in range(4):
                    m.ball((e[0], e[1] - 1, e[2] - v * 1.5), 1.35 - v * .05, fl)
        elif kind == 1:                                             # silverleaf: broad pale leaves
            l, d = m.mat((204, 218, 222), kind='metal'), m.mat((158, 182, 184))
            for k, q in enumerate(np.linspace(-1.2, 1.2, 7)):
                leaf(m, (0, -k % 2, z0 + 1), (13 * sin(q) * s, -4 - k % 2, z0 + (5 + 15 * cos(q)) * s), 2.5, l if k % 2 == 0 else d)
        elif kind == 2:                                             # reedroot: reeds with brown heads
            h = m.mat((124, 74, 38))
            for q in (-.42, -.2, 0, .18, .4):
                e = (21 * sin(q) * s, 0, z0 + 21 * cos(q) * s); t((q * 5, 0, z0), e, .8, .5, st); t((e[0] * .78, -1, z0 + (e[2] - z0) * .74), (e[0] * .96, -1, z0 + (e[2] - z0) * .95), 1.7, 1.5, h)
            for q in (-.8, .75):
                leaf(m, (0, -2, z0), (14 * sin(q) * s, -3, z0 + 13 * cos(q) * s), 1.1, st)
        elif kind == 3:                                             # sunpetal: one big golden flower
            p, c = m.mat((250, 190, 44)), m.mat((140, 78, 30)); z = z0 + 15 * s; t((0, 0, z0), (0, 0, z), 1.1, .9, st)
            leaf(m, (0, -1, z0 + 2), (-8 * s, -3, z0 + 7 * s), 1.7, st); leaf(m, (0, -1, z0 + 3), (8 * s, -3, z0 + 8 * s), 1.7, st)
            for q in np.linspace(0, 2 * pi, 12)[:-1]:
                leaf(m, (2 * cos(q), -3, z + 2 * sin(q)), (7.6 * cos(q) * s, -4, z + 7.6 * sin(q) * s), 1.5, p)
            m.ball((0, -5, z), 2.9 * s, c)
        elif kind == 4:                                             # frostcap: ice-blue mushrooms
            w, c = m.mat((226, 234, 240)), m.mat((116, 182, 232), kind='metal')
            for x, h, r in ((-5.5, 8, 4.2), (4.5, 12, 5.4), (9.5, 5, 2.8), (-1, 4.5, 2.6)):
                x *= s; top = z0 + h * s; t((x, 0, z0), (x, 0, top), 1.5 * s, 1.2 * s, w)
                for v in np.linspace(0, 1, 6):
                    t((x - r * s * (1 - v * v), -2, top + v * 3 * s), (x + r * s * (1 - v * v), -2, top + v * 3 * s), 1.3, 1.3, c)
                m.ball((x - r * .3, -5, top + 2.4 * s), .8, w)
        elif kind == 5:                                             # nightshade: dark leaves, black-violet berries
            l, b = m.mat((58, 84, 62)), m.mat((84, 36, 120), kind='metal')
            for q in np.linspace(-1.25, 1.25, 7):
                leaf(m, (0, 0, z0 + 1), (13 * sin(q) * s, -2, z0 + (4 + 13 * cos(q)) * s), 2.2, l)
            for x, z in ((-7, 9), (-3.6, 13), (1, 10), (5, 13.5), (8, 8), (-1, 5.5), (4.4, 6.4)):
                m.ball((x * s, -6, z0 + z * s), 2.0, b)
        else:                                                       # dragonroot: twisted, red, glowing tips
            r, e = m.mat((146, 44, 34), (88, 24, 22)), m.mat((255, 168, 60), glow=True)
            for k, q in enumerate((-.95, -.5, -.1, .35, .85)):
                p = [((v * 15 * sin(q) + 1.8 * sin(v * 7 + k)) * s, -k % 3, z0 + v * (15 + 5 * cos(q * 2)) * s) for v in np.linspace(0, 1, 12)]
                m.tube(p, [1.9 - 1.3 * v for v in np.linspace(0, 1, 12)], r); m.ball(p[-1], 1.25, e)
        if not grown:
            tie = m.mat((196, 160, 98)); t((-3, -6, z0 + 3), (3, -6, z0 + 3), 1.3, 1.3, tie)
    return f


def vial(m, t):
    g = m.mat((188, 214, 220), (120, 150, 160), kind='metal'); t((0, 0, -8), (0, 0, 4), 3.6, 3.6, g); t((0, 0, 4), (0, 0, 7), 2, 2, g); t((0, 0, 7), (0, 0, 7.6), 2.9, 2.9, g); t((0, 0, 8.6), (0, 0, 10.6), 1.7, 1.9, m.mat((150, 104, 62))); m.ball((-1.6, -4, 0), .9, m.mat((250, 252, 255), glow=True))


def mortar(m, t):
    k, d = m.mat((170, 166, 158)), m.mat((92, 88, 82))
    for v in np.linspace(0, 1, 9):
        r = 4.6 + 4.6 * v ** .6
        for q in np.linspace(0, 2 * pi, 40):
            m.ball((r * cos(q), -r * .55 * sin(q), -8 + 11 * v), 1.5, k)
    for q in np.linspace(0, 2 * pi, 30):
        for r in (2, 5, 7):
            m.ball((r * cos(q), -r * .55 * sin(q), 1.6), 1.3, d)
    t((1, -2, 2), (9, -2, 12), 1.5, 1.2, m.mat((202, 198, 190))); leaf(m, (-5, -4, 3), (-1, -5, 5), 1.4, m.mat((112, 158, 92)))


def fat(m, t):
    c, p = m.mat((246, 236, 206)), m.mat((150, 98, 54))
    for z in np.linspace(-8, 0, 7):
        for q in np.linspace(0, 2 * pi, 36):
            m.ball((8 * cos(q), -3.6 * sin(q), z), 1.4, p)
    for r in (1, 4, 6.4):
        for q in np.linspace(0, 2 * pi, 26):
            m.ball((r * cos(q), -r * .45 * sin(q), 1.2 + (6.4 - r) * .45), 2, c)


def flask(c, size=1.0, star=False):
    """A potion: the better it is, the bigger the flask; elixirs have a tall neck and a gold stopper."""
    def f(m, t):
        g = m.mat((206, 220, 226), (140, 160, 170), kind='metal'); k = m.mat(c, tuple(int(v * .55) for v in c), kind='metal'); z = -9 + 6 * size
        if star:
            for v in np.linspace(0, 1, 12):
                t((-6.4 * (1 - v) - 1.6, 0, -8.5 + 11 * v), (6.4 * (1 - v) + 1.6, 0, -8.5 + 11 * v), 1.5, 1.5, k)
            n, top = 3, 9
        else:
            m.ball((0, 0, z), 6.4 * size, k); n, top = z + 5 * size, z + 9.5 * size
        t((0, 0, n), (0, 0, top - 1.4), 2, 2, g); t((0, 0, top - 1.4), (0, 0, top - .8), 2.9, 2.9, g)
        if star:
            m.ball((0, 0, top + 1.6), 2.3, m.mat((240, 196, 80), kind='metal'))
        else:
            t((0, 0, top), (0, 0, top + 1.8), 1.8, 2, m.mat((150, 104, 62)))
        m.ball((-2.4 * size, -6.4 * size, (z if not star else -5) + 2.4 * size), 1.25, m.mat((255, 250, 240), glow=True))
    return f


POTION = [flask(c, s, e) for c, s, e in (((216, 48, 56), .74, 0), ((216, 40, 50), .95, 0), ((232, 32, 44), 1.14, 0), ((56, 108, 224), .84, 0), ((60, 92, 240), 1.12, 0), ((238, 190, 56), .84, 0), ((236, 236, 226), .84, 0),
          ((126, 176, 52), .74, 0), ((84, 160, 40), .95, 0), ((60, 116, 30), 1.14, 0), ((236, 112, 34), 1, 1), ((136, 140, 152), 1, 1), ((96, 206, 226), 1, 1), ((76, 190, 92), 1, 1), ((206, 36, 92), 1, 1))]
ICON2 = [herb(k, False) for k in range(7)] + [vial, mortar, fat] + POTION + [herb(k, True) for k in range(7)]
ICON = [coal, gem((214, 42, 54)), gem((52, 92, 214)), gem((44, 172, 84)), gem((206, 232, 244)), fittings, frame, binding, oil, pie, roast, feast, banquet, icon_pick]


def main():
    G, WA = read('grh_data'), read('weapon_anims')

    def still(g, num, x, w, h):
        G['entries'][str(g)] = dict(num_frames=1, frames=[g], speed=0, file_num=num, sx=x, sy=0, pixel_width=w, pixel_height=h)
    for n, f in TOOL.items():
        m = Model(0); f(m, lambda a, b, ra, rb, c: m.tube([a, b], [ra, rb], c)); im = m.draw(1, 56, 96)[56:88]; Image.fromarray(im).save(f'{BASE}assets/graphics/grh{4440 + n}.png', optimize=True)
        g = 27900 + n * 4; still(g, 4440 + n, 0, 56, 32); WA['entries'][str(n)] = dict(walk=[0, 0, 0, 0], swing=dict(grh=g, grip=[28, 16], tip=[int(np.nonzero(im[..., 3].any(0))[0][-1]), 16]))
    for i, f in enumerate(ICON + ICON2):                                    # one file each: the game's windows show whole files
        m = Model(0); f(m, lambda a, b, ra, rb, c: m.tube([a, b], [ra, rb], c)); still(28000 + i, 4470 + i, 0, 32, 32)
        Image.fromarray(m.draw(1, 32, 96)[56:88]).save(f'{BASE}assets/graphics/grh{4470 + i}.png', optimize=True)
    G['count'] = len(G['entries']); WA['count'] = len(WA['entries'])
    write('grh_data', G, dict(separators=(',', ':'))); write('weapon_anims', WA, dict(indent=2))


if __name__ == '__main__':
    main()
