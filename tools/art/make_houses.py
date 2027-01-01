"""Paint new doors, windows and shutters onto the house fronts. The pictures as they were
are kept in original/houses/. Run after make_sprites.py. Needs numpy, Pillow and scipy."""
import os, shutil
from multiprocessing import Pool
import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter

HERE = os.path.dirname(os.path.abspath(__file__)) + '/'
DST, SRC = HERE + '../../EraOnline/assets/graphics/', HERE + 'original/houses/'
FILES = {x.lower(): x for x in os.listdir(DST)}
Z = 6                                   # drawn this much larger, then shrunk
OAK, DARK, RED = (134, 88, 48), (92, 58, 34), (134, 44, 30)
GREEN, BLUE, GREY = (58, 92, 58), (54, 78, 112), (128, 112, 96)
STONE, IRON, BRASS, BAMBOO = (150, 148, 142), (58, 58, 64), (206, 160, 70), (186, 152, 84)


class Art:
    """Colour, height and glow for one piece; the light falls from the top left."""
    def __init__(s, w, h, seed):
        s.w, s.h = w, h
        s.Y, s.X = np.mgrid[0:h * Z, 0:w * Z] / Z
        s.c = np.zeros((h * Z, w * Z, 3)); s.z = np.zeros((h * Z, w * Z)); s.a = np.zeros((h * Z, w * Z))
        s.lit = np.zeros((h * Z, w * Z)); s.r = np.random.default_rng(seed)

    def box(s, x0, y0, x1, y1):
        return (s.X >= x0) & (s.X < x1) & (s.Y >= y0) & (s.Y < y1)

    def put(s, m, colour, height, grain=0, across=False, lit=0.0, round_=0.0):
        """Fill mask m. round_ softens the edge by that many pixels."""
        n = np.zeros(s.z.shape)
        if grain:
            n = s.r.normal(size=s.z.shape)
            n = gaussian_filter(n, (Z * .35, Z * 7) if across else (Z * 7, Z * .35)); n /= n.std() + 1e-9
        s.c = np.where(m[..., None], np.array(colour) * (1 + grain * n)[..., None], s.c)
        z = height + .12 * n * (grain > 0)
        if round_:
            z = z - 1.2 * (1 - np.clip(gaussian_filter(m.astype(float), round_ * Z) * 2 - 1, 0, 1))
        s.z = np.where(m, z, s.z); s.a = np.where(m, 1, s.a); s.lit = np.where(m, lit, s.lit)

    def done(s):
        z = gaussian_filter(s.z, Z * .22) * Z
        gy, gx = np.gradient(z)
        light = 1 + np.clip(.42 * gx + .6 * gy, -.62, .55)
        d = Z * 1                                                                     # what stands out shades what is below and right
        over = np.zeros_like(s.z)
        for k in (1, 2):
            sh = np.roll(s.z, (d * k, d * k), (0, 1)); sh[:d * k] = 0; sh[:, :d * k] = 0
            over = np.maximum(over, np.clip(sh - s.z - .5 * k, 0, 1))
        light *= 1 - .42 * gaussian_filter(over, Z * .3)
        c = s.c * (light * (1 - s.lit) + s.lit)[..., None]
        box = lambda v: v.reshape(s.h, Z, s.w, Z, -1).mean((1, 3))
        a = box(s.a)
        return np.clip(box(c * s.a[..., None]) / np.maximum(a, 1e-6), 7, 255), a[..., 0]


def planks(s, m, x0, x1, colour, n, height):
    e = np.linspace(x0, x1, n + 1)
    for i in range(n):
        s.put(m & (s.X >= e[i]) & (s.X < e[i + 1]), np.array(colour) * s.r.uniform(.86, 1.12), height, .1)
        s.put(m & (abs(s.X - e[i]) < .28) & (i > 0), np.array(colour) * .35, height - 1)


def door(w, h, colour=OAK, frame=OAK, arch=False, fw=4, light=False, seed=1, double=False):
    s = Art(w, h, seed)
    stone = frame is STONE
    s.put(s.box(0, 0, w, h), np.array(frame) * .9, 2, .0 if stone else .09, round_=.5)
    if stone:                                                                         # dressed blocks
        for i, y in enumerate(np.arange(fw, h, 9)):
            for x0, x1 in ((0, fw), (w - fw, w)):
                s.put(s.box(x0, y + .4, x1, y + 8.7), np.array(frame) * s.r.uniform(.88, 1.1), 2.3, .03, round_=.5)
        for x0, x1 in zip(np.linspace(0, w, 6)[:-1], np.linspace(0, w, 6)[1:]):
            s.put(s.box(x0 + .25, 0, x1 - .25, fw + (9 if arch else 0)), np.array(frame) * s.r.uniform(.92, 1.1), 2.3, .03, round_=.5)
    else:
        s.put(s.box(0, 0, w, fw), np.array(frame) * 1.08, 2.6, .09, True, round_=.6)
    x0, x1, y0 = fw, w - fw, fw
    m = s.box(x0, y0, x1, h)
    if arch:
        r, cx = (x1 - x0) / 2, w / 2
        ry = r * .62
        m &= (s.Y > y0 + ry) | (((s.X - cx) / r) ** 2 + ((s.Y - y0 - ry) / ry) ** 2 < 1)
    s.put(m, (16, 12, 10), 0)                                                         # the gap round the leaf
    leaf = m & (gaussian_filter(m.astype(float), Z * .35) > .72)
    planks(s, leaf, x0, x1, colour, max(4, int((x1 - x0) / 5.5)), 1)
    top, H = y0 + (ry if arch else 0), h - y0
    if double:
        s.put(leaf & (abs(s.X - w / 2) < .5), (18, 12, 10), 0)
    for y in (top + H * (.06 if arch else .13), h - H * .2):                          # iron straps with a pointed end and nails
        for side in ((0, 1) if double else (0,)):
            L = (x1 - x0) * (.4 if double else .74)
            u = (s.X - x0) if side == 0 else (x1 - s.X)
            half = 1.25 * np.clip((L - u) / 4, 0, 1)
            s.put(leaf & (u < L) & (abs(s.Y - y) < half + .05), IRON, 1.8, round_=.3)
            for q in (.15, .45, .75):
                s.put(leaf & ((u - L * q) ** 2 + (s.Y - y) ** 2 < .42), (128, 128, 136), 2.3)
    hy = h - H * .46
    for hx in ((w / 2 - 3.2, w / 2 + 3.2) if double else (x1 - 4.4,)):                # ring handle
        d = np.hypot(s.X - hx, s.Y - hy)
        s.put(leaf & (d < 1.5), IRON, 1.9); s.put(leaf & (abs(np.hypot(s.X - hx, s.Y - hy - 1.7) - 2) < .5), BRASS, 2.5)
    if light:                                                                         # small lit pane
        cx, cy, r = w / 2, top + H * .31, min(4.6, (x1 - x0) * .17)
        s.put(s.box(cx - r - 1, cy - r - 1, cx + r + 1, cy + r + 1), np.array(colour) * .62, 2, round_=.4)
        pane(s, s.box(cx - r, cy - r, cx + r, cy + r), cy - r, cy + r)
        s.put(s.box(cx - .4, cy - r, cx + .4, cy + r) | s.box(cx - r, cy - .4, cx + r, cy + .4), IRON, 1.6)
    s.put(s.box(x0, h - 2, x1, h), (120, 114, 106), 1.6, .03, True)                   # threshold
    return s.done()


def pane(s, m, y0, y1):
    """Glass with a lamp burning behind it."""
    v = np.clip((s.Y - y0) / (y1 - y0), 0, 1)
    cx = (s.X[m].min() + s.X[m].max()) / 2
    glow = np.exp(-((s.X - cx) / 11) ** 2 - ((v - .62) / .42) ** 2)
    c = np.array((92, 58, 30)) + glow[..., None] * np.array((158, 128, 62))
    c = c + (12 * np.sin(s.X * 1.9 + s.Y * .7) + 8 * np.sin(s.Y * 2.3))[..., None] * .5
    c = np.where((np.abs((s.X - cx) + (s.Y - y0) * .8 - 1) < 1.5)[..., None], c * .8 + 46, c)      # a streak of sky
    s.put(m, (1, 1, 1), 0, lit=1); s.c = np.where(m[..., None], c, s.c)


def window(w, h, frame=OAK, shutters=None, sill=True, flowers=False, leaded=False, seed=1, point=False):
    """w includes the shutters."""
    s = Art(w, h, seed)
    sh = round(w * .21) if shutters else 0
    b = h - (4 if sill else 0) - (1 if flowers else 0)
    x0, x1 = sh, w - sh
    s.put(s.box(x0, 0, x1, b), np.array(frame) * .95, 2, .08, round_=.5)
    s.put(s.box(x0, 0, x1, 2.6), np.array(frame) * 1.1, 2.5, .08, True, round_=.5)
    gx0, gx1, gy0, gy1 = x0 + 2.6, x1 - 2.6, 2.8, b - (1 if sill else 2.6)
    g = s.box(gx0, gy0, gx1, gy1)
    pane(s, g, gy0, gy1)
    if leaded:
        k = 4.2
        s.put(g & ((np.abs((s.X + s.Y * .8) % k - k / 2) < .26) | (np.abs((s.X - s.Y * .8) % k - k / 2) < .26)), (48, 44, 44), .5)
    bars = max(1, round((gx1 - gx0) / 13))
    for i in range(1, bars + 1):
        x = gx0 + (gx1 - gx0) * i / (bars + 1); s.put(s.box(x - .7, gy0, x + .7, gy1), np.array(frame) * .85, 1.5, .06, round_=.3)
    if not leaded:
        for i in range(1, max(2, round((gy1 - gy0) / 9))):
            y = gy0 + (gy1 - gy0) * i / max(2, round((gy1 - gy0) / 9)); s.put(s.box(gx0, y - .55, gx1, y + .55), np.array(frame) * .85, 1.5, .06, True, round_=.3)
    if shutters:
        for q0, q1 in ((0, sh - .3), (w - sh + .3, w)):
            m = s.box(q0, 1, q1, b); s.put(m, np.array(shutters) * .8, 1.6, .05, round_=.4)
            for y in np.arange(3, b - 3, 2.5): s.put(s.box(q0 + 1.3, y, q1 - 1.3, y + 1.6), np.array(shutters) * 1.12, 2.1, .04, True, round_=.3)
            s.put(s.box(q0 + 1, b / 2 - 1, q1 - 1, b / 2 + 1), shutters, 2.2, .04, True)
    if sill:
        y = h - 4
        s.put(s.box(max(0, x0 - 2), y - (1 if flowers else 0), min(w, x1 + 2), h - 1), np.array(frame) * 1.02, 3.2, .08, True, round_=.5)
    if flowers:
        for _ in range(int(w * 1.6)):
            x, y = s.r.uniform(x0, x1), h - 5 + s.r.normal(0, 1.1)
            s.put(np.hypot(s.X - x, s.Y - y) < s.r.uniform(.8, 1.4), np.array((62, 104, 44)) * s.r.uniform(.7, 1.2), 3.4, round_=.2)
        for _ in range(int(w * .5)):
            x, y = s.r.uniform(x0 + 1, x1 - 1), h - 5.6 + s.r.normal(0, 1.1)
            s.put(np.hypot(s.X - x, s.Y - y) < .8, ((206, 58, 64), (232, 196, 90), (226, 222, 230))[s.r.integers(3)], 3.8, round_=.2)
    return s.done()


def lancet(w, h, frame=STONE, seed=1):
    """A pair of pointed church windows."""
    s = Art(w, h, seed)
    def point(cx, half, y0, y1):
        ry = half * 1.7
        return (abs(s.X - cx) < half) & (s.Y < y1) & ((s.Y > y0 + ry) | (abs(s.X - cx) < half * (1 - ((y0 + ry - s.Y) / ry).clip(0, 1) ** 1.7)) & (s.Y > y0))
    for cx in (w * .27, w * .73):
        s.put(point(cx, w * .25, 0, h - 3), frame, 2, .03, round_=.6)
    for cx in (w * .27, w * .73):
        g = point(cx, w * .25 - 2.6, 3, h - 4)
        pane(s, g, 3, h - 4)
        k = 3.6
        tint = np.array(((1.0, .55, .5), (.6, .8, 1.25), (1.05, 1, .6)))[(np.floor((s.X + s.Y) / k) + np.floor((s.X - s.Y) / k)).astype(int) % 3]
        s.c = np.where(g[..., None], s.c * tint, s.c)
        s.put(g & ((np.abs((s.X + s.Y) % k) < .4) | (np.abs((s.X - s.Y) % k) < .4)), (40, 38, 44), .5)
    s.put(s.box(0, h - 4, w, h), np.array(frame) * 1.05, 3, .03, True, round_=.5)
    return s.done()


def barn(w, h, seed=1, loft=False):
    s = Art(w, h, seed); W = (226, 214, 194)
    planks(s, s.box(0, 0, w, h), 0, w, (132, 42, 32), w // 8, 1)
    t = 4
    X, Y = s.X, s.Y
    for a, b in (((0, w),) if loft else ((0, w / 2), (w / 2, w))):
        u, v = (X - a) / (b - a), Y / h
        for line in (u - v, u + v - 1):
            s.put((abs(line) * (b - a) * h / np.hypot(b - a, h) < 1.7) & (X >= a) & (X < b), W, 2, .05, round_=.4)
        s.put(s.box(a, 0, a + t, h) | s.box(b - t, 0, b, h), W, 2.4, .05, round_=.5)
        s.put(s.box(a, 0, b, t) | s.box(a, h - t, b, h), W, 2.5, .05, True, round_=.5)
    if not loft:
        s.put(s.box(w / 2 - .5, 0, w / 2 + .5, h), (30, 16, 12), 0)
        for x in (w / 2 - 3, w / 2 + 3): s.put(s.box(x - .8, h * .42, x + .8, h * .6), IRON, 3.2, round_=.3)
    return s.done()


def paste(im, x, y, piece, shade=5):
    """Put a piece on the wall with a soft shadow round it. See-through (black) pixels outside it stay."""
    c, a = piece; h, w = a.shape
    solid = im.max(2) > 0
    full = np.zeros(im.shape[:2]); full[y:y + h, x:x + w] = a
    fall = np.roll(gaussian_filter(full, 1.8), (2, 2), (0, 1)) * (1 - full)
    im[:] = np.where(solid[..., None], np.maximum(im * (1 - .5 * fall)[..., None], 2), 0)
    at = im[y:y + h, x:x + w]; at[:] = at * (1 - a[..., None]) + c * a[..., None]


def wall(im, x0, y0, x1, y1, dx):
    """Cover something old with the wall dx pixels to the side, blended at the rim."""
    yy, xx = np.mgrid[y0:y1, x0:x1]
    f = np.clip(np.minimum(np.minimum(xx - x0, x1 - 1 - xx), np.minimum(yy - y0, y1 - 1 - yy)) / 2.0 + .34, 0, 1)[..., None]
    im[y0:y1, x0:x1] = im[y0:y1, x0:x1] * (1 - f) + im[y0:y1, x0 + dx:x1 + dx].copy() * f


def tone(im, k):
    """Same brightness, calmer colour."""
    m = im.max(2) > 0; l = (im @ [.3, .59, .11])[..., None]
    im[:] = np.where(m[..., None], np.maximum(l * k, 2), 0)


def paint(n, im):
    if n == 85:
        for x, d in ((63, -38), (221, -39)):
            wall(im, x, 311, x + 41, 353, d); paste(im, x - 5, 309, window(51, 35, OAK, GREEN, flowers=True, seed=x))
        paste(im, 142, 306, door(40, 52, RED, DARK, light=True, seed=5))
    elif n == 84:
        for x in (59, 219): paste(im, x, 308, window(42, 35, DARK, BLUE, seed=x))
        paste(im, 142, 307, door(42, 51, OAK, DARK, light=True, seed=6))
    elif n == 353:
        for x in (60, 204): paste(im, x, 259, window(51, 41, DARK, None, leaded=True, seed=x))
        paste(im, 125, 246, door(67, 79, (126, 62, 34), STONE, arch=True, fw=8, seed=7, double=True))
    elif n == 355:
        for x in (65, 211): paste(im, x, 257, window(50, 53, OAK, GREEN, flowers=True, seed=x))
        paste(im, 131, 257, door(65, 68, OAK, STONE, fw=8, seed=8, double=True))
    elif n == 351:
        plaster(im); paste(im, 126, 250, door(68, 75, OAK, DARK, fw=6, seed=9, double=True))
        for x in (66, 214): paste(im, x, 262, window(44, 42, DARK, RED, seed=x))
    elif n == 350:
        plaster(im)
        for x, y in ((268, 159), (368, 162), (462, 163)): paste(im, x, y, window(46, 50, DARK, RED, flowers=True, seed=x))
        paste(im, 71, 281, door(51, 72, OAK, DARK, fw=5, light=True, seed=10))
    elif n == 354:
        for x, y in ((229, 160), (350, 160), (465, 162)): paste(im, x, y, window(46, 50, OAK, GREEN, flowers=True, seed=x))
        for x in (23, 134): paste(im, x, 287, window(41, 49, OAK, GREEN, flowers=True, seed=x))
        paste(im, 75, 287, door(50, 66, OAK, STONE, fw=6, light=True, seed=11))
    elif n in (374, 375, 376, 377):
        sh = {374: BLUE, 375: GREEN, 376: RED, 377: GREY}[n]
        for x in (52, 209): paste(im, x, 310, window(52, 39, DARK if n == 377 else OAK, sh, flowers=n == 375, seed=x + n))
        paste(im, 136, 308, door(41, 50, {374: BLUE, 375: OAK, 376: RED, 377: DARK}[n], DARK if n != 377 else OAK, light=True, seed=n))
    elif n == 380:                                                                    # the brick was all speckle
        at = im[246:, 15:299]; m = at.max(2, keepdims=True) > 0
        calm = gaussian_filter(at, (.35, 1.6, 0)); at[:] = np.where(m, np.maximum(at * .25 + calm * .75, 2) * (.98, .94, .98), 0)
        paste(im, 137, 309, door(40, 49, DARK, OAK, seed=12))
    elif n == 86:
        for x in (39, 259): paste(im, x, 250, window(28, 39, OAK, None, seed=x))
        paste(im, 145, 250, door(34, 75, OAK, DARK, fw=3, light=True, seed=13))
    elif n == 87:
        for x in (333, 493): paste(im, x, 154, window(33, 39, OAK, None, seed=x))
        paste(im, 76, 283, door(39, 70, OAK, DARK, fw=4, light=True, seed=14))
    elif n == 373:
        for x in (55, 196): paste(im, x, 306, window(60, 29, BAMBOO, BAMBOO, seed=x))
        paste(im, 137, 301, door(45, 57, (150, 112, 60), BAMBOO, seed=15))
    elif n == 379:
        for x, y in ((306, 229), (465, 229), (633, 229), (31, 394)): paste(im, x, y, window(61, 50, BAMBOO, BAMBOO, seed=x))
        paste(im, 160, 395, door(49, im.shape[0] - 395, (150, 112, 60), BAMBOO, fw=5, seed=16))
    elif n == 352:
        for x in (224, 350, 468): paste(im, x - 3, 156, window(46, 52, OAK, BLUE, flowers=True, seed=x))
        for x in (19, 129): paste(im, x, 287, window(44, 50, OAK, BLUE, flowers=True, seed=x))
        paste(im, 68, 277, door(56, 76, RED, STONE, arch=True, fw=7, light=True, seed=22))
    elif n == 34:                                                                     # the temple: dressed stone, church windows, a proper door
        s, r = Art(520, 52, 34), np.random.default_rng(34)
        s.put(s.box(0, 0, 520, 52), (120, 114, 108), 0)
        for i in range(4):
            x = -12.0 * (i % 2)
            while x < 520:
                w = r.uniform(24, 36); s.put(s.box(x + .4, i * 13 + .4, x + w - .4, i * 13 + 12.6), np.array((206, 200, 190)) * r.uniform(.92, 1.06), 1.2, .025, round_=.6); x += w
        im[344:396] = s.done()[0]
        for x in (10, 58, 106, 154, 202, 282, 330, 378, 426, 474): paste(im, x, 346, lancet(36, 42, seed=x))
        paste(im, 241, 338, door(39, 60, (126, 62, 34), STONE, arch=True, fw=5, seed=23, double=True))
    elif n == 384:                                                                    # a frame round the gate of the fort
        for x in (163, 211):
            s = Art(10, 62, x); s.put(s.box(0, 0, 10, 62), DARK, 3, .1, round_=2); im[321:383, x:x + 10] = s.done()[0]
        s = Art(66, 11, 9); s.put(s.box(0, 0, 66, 11), np.array(DARK) * 1.15, 3, .1, True, round_=2); im[316:327, 159:225] = s.done()[0]
    elif n in (361, 362, 363):
        iron(im)
    elif n == 30:
        paste(im, 11, 9, door(33, im.shape[0] - 9, OAK, DARK, fw=3, light=True, seed=19))
    elif n == 32:
        paste(im, 21, 8, window(30, 38, OAK, None, seed=20))
    elif n == 293:
        paste(im, 7, 104, door(111, im.shape[0] - 105, OAK, STONE, fw=6, seed=21, double=True))
    elif n == 382:
        paste(im, 126, 217, barn(69, 46, 17, True)); paste(im, 115, 295, barn(92, im.shape[0] - 295, 18))
    elif n in (83, 80):
        if n == 83: tone(im, np.array((1.16, 1.02, .78)))
        y = 0 if n == 83 else 325
        for x in (30, 124, 404, 498): paste(im, x, 82 + y, lancet(38, 46, seed=x))
        for x in (207, 301): paste(im, x, 101 + y, door(58, im.shape[0] - 101 - y - 3, (126, 58, 34), STONE, fw=4, seed=x, double=True))


def iron(im):
    """The flat teal fence becomes wrought iron: round bars lit from the left."""
    m = im.max(2) > 0
    h = gaussian_filter(m.astype(float), .9)
    gy, gx = np.gradient(h)
    v = np.clip(.42 + 1.5 * gx + .7 * gy, .1, 1)[..., None]
    im[:] = np.where(m[..., None], np.array((26, 28, 34)) + v * np.array((112, 116, 126)), 0)


def plaster(im):
    """The lemon plaster becomes warm ochre."""
    r, g, b = im[..., 0], im[..., 1], im[..., 2]
    m = (r > 150) & (g > 145) & (r - b > 30) & (abs(r - g) < 32)
    w = gaussian_filter(m.astype(float), .8)[..., None] * m[..., None]
    im[:] = im * (1 - w) + np.clip(im * (1.04, .93, .96) + (4, 2, 14), 0, 255) * w


def one(n):
    f = FILES[f'grh{n}.png']
    if not os.path.exists(SRC + f.lower()): shutil.copy(DST + f, SRC + f.lower())
    p = Image.open(SRC + f.lower()); mode = p.mode
    full = np.array(p.convert('RGBA')); im = full[..., :3].astype(float)
    im[full[..., 3] == 0] = 0
    paint(n, im)
    out = np.dstack([np.clip(im, 0, 255).round().astype(np.uint8), np.where(im.max(2) > 0, 255, full[..., 3])]).astype(np.uint8)
    Image.fromarray(out).convert(mode if mode in ('RGB', 'RGBA') else 'RGB').save(DST + f)
    return n


if __name__ == '__main__':
    os.makedirs(SRC, exist_ok=True)
    with Pool(4) as pool:
        print(pool.map(one, (80, 83, 84, 85, 86, 87, 350, 351, 353, 354, 355, 373, 374, 375, 376, 377, 379, 380, 382, 352, 34, 384, 30, 32, 293, 361, 362, 363), 1))
