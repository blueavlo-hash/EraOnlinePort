"""The stone walls round the towns: one long face and one long walkway, which the game
cuts by place in the world so that the joints always meet (see scripts/game/world_map.gd,
WALLS). Also writes the single pictures 41, 226 and 227 for the map tools. Run after make_houses.py."""
import os, shutil
import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter
from make_houses import Art, DST, IRON, SRC, Z

LONG, W, H = 384, 102, 90                # the pattern repeats after LONG pixels
SHADE = 26                               # shadow on the ground beside or below
STONE = np.array((156, 148, 132))
MOSS = np.array((96, 108, 62))


class Slab(Art):
    """Art that only touches the part it paints: on a wall of hundreds of stones that matters."""
    def stone(s, x0, y0, x1, y1, colour, height, grain=.05, round_=.9):
        pad = 3
        X0, Y0 = max(0, int(x0) - pad), max(0, int(y0) - pad); X1, Y1 = min(s.w, int(x1) + pad + 1), min(s.h, int(y1) + pad + 1)
        if X1 <= X0 or Y1 <= Y0: return
        at = np.s_[Y0 * Z:Y1 * Z, X0 * Z:X1 * Z]; v = Art.__new__(Art); v.r = s.r
        for k in ('X', 'Y', 'c', 'z', 'a', 'lit'): setattr(v, k, getattr(s, k)[at])
        m = v.box(x0, y0, x1, y1); v.put(m, colour, height, round_=round_)
        n = sum(k * gaussian_filter(s.r.normal(size=m.shape), q * Z) * q * Z for q, k in ((.35, 1.0), (1.2, 1.6)))       # pitted, not grained
        v.c = np.where(m[..., None], v.c * (1 + grain * 1.1 * n)[..., None], v.c); v.z = np.where(m, v.z + .1 * n, v.z)
        for k in ('c', 'z', 'a', 'lit'): getattr(s, k)[at] = getattr(v, k)

    def moss(s, x, y, n, wide, low, high, k):
        X0, Y0 = max(0, int(x - 8)), max(0, int(y - 5)); at = np.s_[Y0 * Z:int(y + 6) * Z, X0 * Z:int(x + 9) * Z]
        z = s.z[at]; m = (((s.X[at] - x) / wide) ** 2 + (s.Y[at] - y) ** 2 < n * n) & (s.a[at] > 0) & (z > low) & (z < high)
        s.c[at] = np.where(m[..., None], s.c[at] * (1 - k) + MOSS * k, s.c[at])


def block(s, x0, y0, x1, y1, height, r, tone=1.0, gap=.55):
    c = STONE * tone * r.uniform(.84, 1.13) * (1, r.uniform(.97, 1.02), r.uniform(.92, 1.04))
    for o in (-LONG, 0, LONG):
        if x1 + o > 0 and x0 + o < s.w:
            s.stone(x0 + o + gap, y0 + gap, x1 + o - gap, y1 - gap, c, height + r.uniform(-.15, .35), .055, 1.0)


def course(s, y0, y1, height, r, lo, hi, tone=1.0, x0=0, x1=LONG):
    x = x0
    while x < x1:
        n = x + r.uniform(lo, hi)
        if x1 - n < lo: n = x1
        block(s, x, y0, n, y1, height, r, tone); x = n


def face(top=True):
    """Seen from in front: battlements, a ledge, the wall, buttresses and a sloping foot."""
    s, r = Slab(LONG, H, 4), np.random.default_rng(11)
    s.put(s.box(0, 15, LONG, H), (62, 57, 50), 0)
    y = 24 if top else 0
    lo = y
    while y < 75:
        h = r.uniform(9.5, 12.5) if 75 - y > 22 else (75 - y) / max(1, round((75 - y) / 11))
        course(s, y, y + h, 1.4, r, 15, 31, 1.02 - .2 * (y - lo) / 75); y += h
    course(s, 75, 82, 2.6, r, 20, 36, .88); course(s, 82, H, 3.8, r, 24, 42, .8)
    if top:
        for x in range(0, LONG, 128):                        # buttresses
            for i, y in enumerate(np.arange(26, 88, 10.4)):
                a = 2.4 * (i % 2); block(s, x + 50 - a / 2, y, x + 74 + a / 2, min(H, y + 10.4), 4.6, r, .98 - .02 * i)
            block(s, x + 46, 23, x + 78, 28, 5.6, r, 1.1)
            X = x + 112                                      # an arrow slit between them
            block(s, X - 7, 38, X + 7, 63, 2.5, r, 1.04); s.put(s.box(X - 1.5, 42, X + 1.5, 59) | s.box(X - 3.6, 48, X + 3.6, 50.6), (14, 12, 12), -1.5)
        course(s, 15, 19.5, 3.0, r, 22, 34, 1.05); course(s, 19.5, 24.5, 4.4, r, 24, 40, 1.12)
        for x in range(0, LONG, 32):                         # battlements
            block(s, x + 3, 3.5, x + 23, 15.4, 3.0, r, 1.06); block(s, x + 1.5, 0, x + 24.5, 4.4, 4.2, r, 1.2)
    for _ in range(150):                                     # moss low down and under the ledge
        x, y = r.uniform(0, LONG), (H - abs(r.normal(0, 9)) if r.random() < .75 else 27 + abs(r.normal(0, 4)))
        s.moss(x, y, r.uniform(1, 3.2), 1.6, .5, 99, .5 * r.uniform(.7, 1.05))
    c, a = s.done()
    yy = np.arange(H)[:, None, None]
    c = c * np.clip(1.16 - .36 * np.clip((yy - 26) / 64, 0, 1), 0, 2)
    c[25:31] *= np.linspace(.62, 1, 6)[:, None, None]        # under the ledge
    return np.dstack([c, a * 255])


def walk():
    """Seen from above: paving between two parapets that stand higher."""
    s, r = Slab(W, LONG, 5), np.random.default_rng(12)
    s.put(s.box(3, 0, W - 3, LONG), (58, 54, 48), 0)
    y = 0
    while y < LONG:
        h = r.uniform(13, 20)
        if LONG - y - h < 13: h = LONG - y
        x = 17
        while x < 85:
            n = min(85, x + r.uniform(14, 26)); n = 85 if 85 - n < 11 else n
            s.stone(x + .5, y + .5, n - .5, y + h - .5, np.array((138, 131, 120)) * r.uniform(.84, 1.1), 1 + r.uniform(0, .3), .05, .8); x = n
        y += h
    for x0, x1 in ((3, 17), (85, 99)):
        for y in range(0, LONG, 16): s.stone(x0 + .4, y + .4, x1 - .4, y + 15.6, STONE * r.uniform(.86, 1.02), 3.4)
        for y in range(0, LONG, 32): s.stone(x0 - 1.6, y + 3, x1 + 1.6, y + 24, STONE * r.uniform(1.12, 1.26), 7.5, .05, 1.6)
    for _ in range(70):
        s.moss(r.uniform(18, 84), r.uniform(4, LONG - 4), r.uniform(1, 2.6), 1.4, -9, 1.1, .45)
    c, a = s.done()
    xx = np.arange(W)[None, :, None]
    c = c * np.where((xx > 16) & (xx < 85), np.clip(.55 + (xx - 17) / 22, 0, 1), 1)     # the left parapet shades the walk
    for y in range(0, LONG, 32):                             # the front of each merlon is in shade, so it stands up
        for x0, x1 in ((2, 18), (84, 100)): c[y + 19:y + 24, x0:x1] *= .62
    return np.dstack([c, a * 255])


def castle():
    """The keep (391): a roof behind battlements, two towers and a gate with its portcullis up."""
    if not os.path.exists(SRC + 'grh391.png'): shutil.copy(DST + 'grh391.png', SRC + 'grh391.png')
    old = np.array(Image.open(SRC + 'grh391.png').convert('RGB')).astype(float)
    s, r = Slab(384, 384, 6), np.random.default_rng(13)
    x0, x1, top, foot = 17, 367, 236, 370
    s.put(s.box(x0, 3, x1, foot), (58, 54, 48), 0)
    y = 3
    while y < top:                                           # the roof, paved
        x = x0 + 10 - r.uniform(0, 14)
        while x < x1 - 10:
            n = x + r.uniform(18, 30); s.stone(max(x0, x) + .5, y + .5, min(n, x1) - .5, y + 14.5, np.array((126, 120, 110)) * r.uniform(.88, 1.08), 1); x = n
        y += 15
    for x in range(x0, x1 - 10, 32): block(s, x + 2, 3, x + 22, 14, 5, r, 1.15)          # the far parapet, seen from behind
    for y in range(18, top, 32):
        for a, b in ((x0, x0 + 13), (x1 - 13, x1)): block(s, a, y, b, y + 22, 5, r, 1.12)
    y = top + 18
    while y < foot - 20:
        h = min(r.uniform(11, 14), foot - 20 - y) if foot - 20 - y > 17 else foot - 20 - y
        course(s, y, y + h, 1.4, r, 18, 34, 1.0 - .2 * (y - top) / 130, x0, x1); y += h
    course(s, foot - 20, foot - 11, 2.8, r, 22, 38, .84, x0, x1); course(s, foot - 11, foot, 4, r, 26, 44, .78, x0, x1)
    course(s, top + 10, top + 18, 4.2, r, 24, 40, 1.1, x0, x1)
    for x in range(x0 + 4, x1 - 20, 32): block(s, x, top - 6, x + 22, top + 10, 3.4, r, 1.1)
    for a in (x0 - 6, x1 - 38):                              # the towers stand out on either side
        a = max(1, min(a, 384 - 46))
        for i, y in enumerate(np.arange(top - 30, foot, 12.5)):
            o = 9 * (i % 2); e = min(foot + 2, y + 12.5)
            for p, q in ((a, a + 14 + o), (a + 14 + o, a + 44)): block(s, p, y, q, e, 7, r, 1.02 - .016 * i)
        block(s, a - 1, top - 36, a + 46, top - 27, 9, r, 1.15)
        for k in range(3): block(s, a + k * 17, top - 50, a + k * 17 + 11, top - 36, 8, r, 1.16)
        s.put(s.box(a + 20, top + 20, a + 24, top + 44) | s.box(a + 16, top + 29, a + 28, top + 32), (14, 12, 12), 2)
    cx, half, arch, floor = 192, 47, 262, 319                # the way in is where it always was
    X, Y = s.X - cx, s.Y
    inside = lambda m: (abs(X) < half + m) & (Y < floor + m * .2) & ((Y > arch + 26) | ((X / (half + m)) ** 2 + ((Y - arch - 26) / (26 + m)) ** 2 < 1))
    ring = inside(9) & ~inside(0)
    ang = np.arctan2(Y - arch - 26, X); part = np.where(Y > arch + 26, np.floor(Y / 11), 40 + np.floor(ang / .262)).astype(int)
    for k in np.unique(part[ring]):
        m = ring & (part == k) & (gaussian_filter((part == k).astype(float), 2) > .55); s.put(m, STONE * r.uniform(1.02, 1.22), 6, .03, round_=.8)
    s.put(inside(0), (13, 11, 11), 0)
    glow = np.clip((Y - arch - 20) / 40, 0, 1)[..., None] * np.array((34, 26, 18)); s.c = np.where(inside(0)[..., None], s.c + glow, s.c)
    bars = inside(0) & (Y < arch + 21)                       # the portcullis, drawn up
    for k in range(-5, 6): s.put(bars & (abs(X - k * 9) < 1.4) | inside(0) & (abs(X - k * 9) < np.clip((arch + 27 - Y) / 4, 0, 1.4)) & (Y >= arch + 21), IRON, 3)
    for y in (arch + 7, arch + 17): s.put(bars & (abs(Y - y) < 1.2), IRON, 3.6)
    for i, y in enumerate(np.linspace(floor + 1, foot, 7)[:-1]):                         # steps up to it
        for p, q in ((-1, -.3), (-.3, .36), (.36, 1)): w = half + 11 + i * 3; block(s, cx + p * w, y, cx + q * w, y + 8.4, 8 - i * .4, r, 1.16 - .03 * i)
    c, a = s.done()
    yy = np.arange(384)[:, None, None]; c = np.where(yy > top + 18, c * np.clip(1.14 - .3 * (yy - top - 18) / 116, 0, 2), c)
    for x in (64, 116, 252, 304):                            # the lamps
        lamp = old[272:296, x:x + 14]; m = (gaussian_filter((lamp.max(2) - lamp.min(2) > 40).astype(float), .6) > .2)[..., None]
        c[272:296, x:x + 14] = np.where(m, lamp, c[272:296, x:x + 14])
    save('grh391.png', np.where(a[..., None] > .5, np.maximum(c, 3), 0))


def save(name, im):
    Image.fromarray(np.clip(im, 0, 255).astype(np.uint8)).save(DST + name, optimize=True)


def main():
    f, p, w = face(), face(False), walk()
    for name, im in (('front', f), ('plain', p)):
        out = np.zeros((H + SHADE, LONG + W, 4)); out[:H] = np.concatenate([im, im[:, :W]], 1)
        out[H:, :, 3] = (130 * (1 - np.arange(SHADE) / SHADE) ** 1.4)[:, None]; save(f'ground/wall_{name}.png', out)
    out = np.zeros((LONG + H, W + SHADE, 4)); out[:, :W] = np.concatenate([w, w[:H]], 0)
    sh = 130 * (1 - np.arange(SHADE) / SHADE) ** 1.4
    solid = out[:, W - 3:W, 3] == 0; out[:, W - 3:W, 3] = np.where(solid, 130, out[:, W - 3:W, 3]); out[:, W:, 3] = sh; save('ground/wall_walk.png', out)
    for n, im in ((226, f[:, :W]), (41, p[:, :W]), (227, w[:H])):
        im = np.where(im[..., 3:] < 128, 0, im); save(f'grh{n}.png', np.dstack([np.maximum(im[..., :3], 2 * (im[..., 3:] > 0)), im[..., 3]]))

    castle()


if __name__ == '__main__':
    main()
