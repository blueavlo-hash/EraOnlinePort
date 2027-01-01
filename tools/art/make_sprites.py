"""Repaint buildings, furniture and characters from the original pictures, kept in
original/. Outlines stay exactly where they were, so maps and animations still
fit; only colour, texture and light change."""
import json, os, shutil, sys
import numpy as np
from PIL import Image
from scipy.ndimage import (binary_fill_holes, distance_transform_edt, gaussian_filter,
                           maximum_filter, minimum_filter)

HERE = os.path.dirname(os.path.abspath(__file__)) + '/'
B = HERE + '../../EraOnline/'
SRC, DST = HERE + 'original/', B + 'assets/graphics/'
R = np.random.default_rng(11)
GRH = json.load(open(B + 'data/grh_data.json'))['entries']


def ramp(v, *stops):
    c = np.array(stops, float)
    return np.stack([np.interp(v, np.linspace(0, 1, len(c)), c[:, k]) for k in range(3)], -1)


OAK = ((44, 25, 13), (88, 53, 26), (132, 85, 43), (170, 116, 62), (206, 156, 96))
HONEY = ((40, 19, 8), (104, 56, 22), (164, 98, 40), (206, 138, 64), (238, 188, 110))
STRAW = ((74, 54, 22), (126, 96, 42), (172, 138, 66), (206, 174, 98), (232, 208, 140))
PLASTER = ((132, 118, 98), (186, 172, 148), (216, 204, 180), (232, 222, 202), (244, 238, 224))
LIMESTONE = ((60, 60, 64), (104, 104, 108), (142, 142, 144), (174, 173, 170), (208, 206, 200))


def parts(a):
    """Hue (degrees), saturation, value 0..1 and what is not see-through."""
    f = a.astype(float)
    mx, mn = f.max(2), f.min(2)
    d = np.where(mx > mn, mx - mn, 1)
    r, g, b = f[..., 0], f[..., 1], f[..., 2]
    h = np.where(mx == r, (g - b) / d % 6, np.where(mx == g, (b - r) / d + 2, (r - g) / d + 4)) * 60
    return h, (mx - mn) / np.maximum(mx, 1), mx / 255, mx > 0


def lum(a):
    return a.astype(float) @ [.3, .59, .11]


def relief(mask, depth):
    """Light from the upper left on a soft-edged shape: -1 in shade to 1 lit."""
    h = gaussian_filter(np.minimum(distance_transform_edt(np.pad(mask, 1))[1:-1, 1:-1], depth), .7)
    gy, gx = np.gradient(h)
    return np.clip((gy + gx * .7) * 1.1, -1, 1) * mask


def regions(a, mask, tol=26):
    """Split a mask where the original changes brightness sharply."""
    l = lum(a)
    flat = mask & (maximum_filter(l, 3) - minimum_filter(l, 3) < tol)
    return flat


def grain(shape, along, fine=.7):
    """Wood grain or straw running down (0) or across (1)."""
    n = R.standard_normal(shape)
    s = (7, fine) if along == 0 else (fine, 7)
    n = gaussian_filter(n, s)
    w = gaussian_filter(R.standard_normal(shape), (18, 2.5) if along == 0 else (2.5, 18))
    return n / n.std() * .6 + w / w.std() * .5


def level(a, mask, size=9):
    """Detail of the original: brightness against its surroundings, -1..1."""
    l = np.where(mask, lum(a), 0)
    w = gaussian_filter(mask.astype(float), size) + 1e-6
    base = gaussian_filter(l, size) / w
    return np.clip((l - base) / 70, -1, 1)


def cover(out, a, mask, stops, along=None, base=.56, depth=3, tex=.10, keep=.34, edge=.20):
    """Paint a mask as one material, keeping the drawing that was there."""
    if not mask.any():
        return
    flat = regions(a, mask)
    v = base + keep * level(a, mask) + edge * relief(flat if flat.mean() > .02 else mask, depth)
    if along is not None:
        v += tex * grain(mask.shape, along)
    else:
        n = gaussian_filter(R.standard_normal(mask.shape), 1.0)
        m = gaussian_filter(R.standard_normal(mask.shape), 7)
        v += tex * (n / n.std() * .5 + m / m.std() * .6)
    out[mask] = ramp(np.clip(v, 0, 1), *stops)[mask]


def furniture(a, along=1, low=18, linen=False):
    h, s, v, on = parts(a)
    out = a.astype(float)
    wood = on & (h > low) & (h < 62) & (s > .55) & (v > .28)
    cover(out, a, wood, HONEY, along, base=.58)
    stone = on & (s < .10) & (v > .35) & (v < .93)
    cover(out, a, stone, LIMESTONE, None, base=.56, tex=.05)
    if linen:
        stone[:] = False
    white = on & (s < .08) & (v >= (.55 if linen else .93))
    cover(out, a, white, PLASTER, None, base=.84, tex=.03)
    cloth = on & ~wood & ~stone & ~white & (s > .5) & (v > .25)
    shade = 1 + .22 * relief(cloth, 4)[..., None]
    grey = lum(a)[..., None]
    soft = (a * .80 + grey * .20) * .92 * shade
    out[cloth] = soft[cloth]
    full = binary_fill_holes(on)
    rim = on & (minimum_filter(full, 3, mode='constant') == 0)           # a dark rim keeps it clear of the floor
    out[rim] *= .42
    return out


def eaves(out, mask, top=14, dark=.34):
    """The roof throws shade on the top of a wall."""
    run = np.zeros(mask.shape[1])
    for y in range(mask.shape[0]):
        run = np.where(mask[y], run + 1, 0)
        k = np.where(mask[y], dark * np.clip(1 - run / top, 0, 1), 0)
        out[y] *= (1 - k)[:, None]


def building(a, walls='plaster'):
    barn = walls == 'barn'
    h, s, v, on = parts(a)
    out = a.astype(float)
    white = on & (s < .12) & (v > .90)
    timber = on & (h > 20) & (h < 48) & (s > .72) & (v > (.04 if barn else .22))
    straw = on & (h >= 40) & (h < 62) & (s > .45) & (v > .55) & ~white
    if walls == 'thatch':
        timber &= ~straw
        cover(out, a, straw, STRAW, 0, base=.55, tex=.16, edge=.12)
    if barn:
        out[timber] = ramp(np.clip(.08 + v * .85 + grain(v.shape, 0) * .05, 0, 1), *OAK)[timber]
        white[:] = False
    else:
        cover(out, a, timber, OAK, 1, base=.45, tex=.09)
    cover(out, a, white, PLASTER, None, base=.80, tex=.05, edge=.08)
    eaves(out, white, 5 if walls == 'thatch' else 14, .34)
    glass = on & (h > 205) & (h < 245) & (s > .45)
    if glass.any():
        yy, xx = np.mgrid[0:a.shape[0], 0:a.shape[1]]
        sheen = ((xx + yy) % 23 < 5) * .25
        out[glass] = ramp(np.clip(.45 + sheen, 0, 1), (28, 40, 58), (70, 96, 122), (150, 182, 196))[glass]
    red = on & ((h < 12) | (h > 350)) & (s > .75) & (v > .35)
    n = grain(red.shape, 1)
    col = ramp(np.clip(.25 + v * .45 + n * .07, 0, 1), (52, 14, 10), (112, 30, 22), (156, 52, 36), (186, 84, 60))
    out[red] = col[red]
    rest = on & ~white & ~timber & ~straw & ~glass & ~red
    warm = out * [1.05, 1.0, .93]
    out[rest] = (128 + (warm - 128) * 1.08)[rest]
    return out


def stakes(a):
    """The pink fences become rows of logs."""
    h, s, v, on = parts(a)
    out = a.astype(float)
    k = on & (s > .2) & ((h < 45) | (h > 340))
    cover(out, a, k, OAK, 0, base=.55, keep=.75, tex=.10, edge=.06)
    return out


def figure(a, depth=5.0, power=.30):
    """Round out a flat-filled figure and soften its black outline."""
    h, s, v, on = parts(a)
    l = lum(a)
    ink = on & (a.max(2) < 42)
    body = on & ~ink
    if not body.any():
        return a.astype(float)
    whole = relief(on, depth) * .75 + relief(body, 2.2) * .55
    cloth = gaussian_filter(R.standard_normal(l.shape), .6)
    folds = gaussian_filter(R.standard_normal(l.shape), (5, 1.0))
    lit = np.clip(whole * 1.15 + .10 * cloth / cloth.std() * (l > 20) + .13 * folds / folds.std(), -1, 1)
    f = a.astype(float)
    calm = np.clip((s - .45) / .55, 0, 1)[..., None]                 # quieten the pure primaries
    f = f * (1 - .20 * calm) + l[..., None] * .20 * calm
    f *= (1 - .06 * calm)
    up, down = np.clip(lit, 0, 1)[..., None], np.clip(-lit, 0, 1)[..., None]
    f = f * (1 + power * 1.25 * up) + up * np.array([26, 20, 8]) * (f.max(2, keepdims=True) / 255 + .2)
    f = f * (1 - power * 1.55 * down) + down * np.array([0, 2, 12])
    w = gaussian_filter(body.astype(float), 1.1)[..., None] + 1e-3
    near = np.stack([gaussian_filter(np.where(body, f[..., c], 0), 1.1) for c in range(3)], -1) / w
    out = np.where(body[..., None], f, near * .30 + 4)
    return out


def plant(a):
    """Give a flat tree or cactus a lit side, a shaded side and leaf clumps."""
    on = a.max(2) > 0
    d = np.minimum(distance_transform_edt(np.pad(on, 1))[1:-1, 1:-1], 40)
    h = gaussian_filter(np.sqrt(d) * 5, 2.5)
    gy, gx = np.gradient(h)
    k = np.clip((gy + gx * .8) * .55, -1, 1)
    c = gaussian_filter(R.standard_normal(on.shape), 3.2)
    cy, cx = np.gradient(c / c.std())
    k = np.clip(k + (cy + cx) * .9, -1, 1)[..., None]
    f = a * .94 + lum(a)[..., None] * .06
    return f * (1 + .34 * k) + np.clip(k, 0, 1) * [14, 14, 2] + np.clip(-k, 0, 1) * [-4, 0, 7]


def original(num):
    p = f'{SRC}grh{num}.png'
    if not os.path.exists(p):
        os.makedirs(SRC, exist_ok=True)
        shutil.copy(f'{DST}grh{num}.png', p)
    im = Image.open(p)
    return np.array(im.convert('RGBA'))


def save(num, rgba, out):
    on = (rgba[..., :3].max(2) > 0) & (rgba[..., 3] > 0)
    o = rgba.copy()
    o[..., :3] = np.where(on[..., None], np.clip(out, 4, 255), rgba[..., :3]).astype(np.uint8)
    Image.fromarray(o).save(f'{DST}grh{num}.png', optimize=True)


def files(name, key):
    d = json.load(open(f'{B}data/{name}.json'))
    d = d.get('entries', d)
    got = set()
    for v in d.values():
        for g in v[key] if isinstance(v, dict) and key in v else []:
            e = GRH.get(str(g))
            if e:
                got |= {GRH[str(f)]['file_num'] for f in (e['frames'] if e['num_frames'] > 1 else [g]) if str(f) in GRH}
    return got


FURNITURE = [237, 706, 703, 707, 704, 738, 700, 701, 712, 708, 261, 264, 278, 258, 715, 762, 710, 716, 714, 720, 764, 765, 743,
             718, 725, 709, 722, 713, 745, 790, 763, 773, 717, 769, 770, 740, 702, 236, 230, 35, 289, 742, 774, 775, 776]
BUILDINGS = {56: 'thatch', 373: 'thatch', 379: 'thatch', **{n: 'plaster' for n in (84, 85, 374, 375, 376, 377, 380)}, 382: 'barn'}
PLANTS = [197, 193, 194, 195, 214, 104, 124, 125, 17, 179]
STAKES = [384, 385, 386, 387, 388]

if __name__ == '__main__':
    only = set(sys.argv[1:])
    for n in FURNITURE:
        a = original(n)
        save(n, a, furniture(a[..., :3], low=29 if n in (230, 790) else 18, linen=n in (700, 701, 702)))
    for n, w in BUILDINGS.items():
        a = original(n); save(n, a, building(a[..., :3], w))
    for n in STAKES:
        a = original(n); save(n, a, stakes(a[..., :3]))
    for g in PLANTS:
        n = GRH[str(g)]['file_num']; a = original(n); save(n, a, plant(a[..., :3]))
    items = {GRH[str(v['grh_index'])]['file_num'] for v in json.load(open(B + 'data/objects.json', encoding='utf8'))['entries'].values()
             if 800 <= v.get('grh_index', 0) < 1000 and str(v['grh_index']) in GRH}
    items = {n for n in items if os.path.exists(f'{DST}grh{n}.png')}
    for n in sorted(items):
        a = original(n)
        save(n, a, figure(a[..., :3], 3.0, .26))
    people = files('bodies', 'walk') | files('heads', 'head') | files('weapon_anims', 'walk') | files('shield_anims', 'walk')
    people = {n for n in people if not 4100 <= n < 4500}     # made by make_creatures.py and make_people.py
    for n in sorted(people):
        a = original(n)
        big = n in files('heads', 'head')
        save(n, a, figure(a[..., :3], 3.0 if big else 5.0, .20 if big else .36))
    print(len(FURNITURE), 'furniture,', len(BUILDINGS) + len(STAKES), 'buildings,', len(people), 'figures,', len(items), 'items')
