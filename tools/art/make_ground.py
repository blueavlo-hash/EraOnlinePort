"""Paint the large seamless ground textures and the shapes of the tiles where two
of them meet. Colours come from the original 32x32 tiles, so the look carries
over. Output: assets/graphics/ground/*.png and data/ground.json."""
import json, os
import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter, binary_dilation, median_filter
from scipy.spatial import cKDTree

B = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'EraOnline', '')
OUT = B + 'assets/graphics/ground/'
N = 512                      # 16 tiles
R = np.random.default_rng(7)
YY, XX = np.mgrid[0:N, 0:N].astype(float)
GRH = json.load(open(B + 'data/grh_data.json'))['entries']


def tile(g):
    e = GRH[str(g)]
    if e['num_frames'] > 1:
        e = GRH[str(e['frames'][0])]
    im = Image.open(f"{B}assets/graphics/grh{e['file_num']}.png").convert('RGB')
    return np.array(im.crop((e['sx'], e['sy'], e['sx'] + 32, e['sy'] + 32))).astype(float)


def noise(s, n=N):
    """Seamless smooth noise, zero mean and unit spread."""
    a = gaussian_filter(R.standard_normal((n, n)), s, mode='wrap')
    return (a - a.mean()) / a.std()


def unit(a):
    return (a - a.mean()) / a.std()


def recolour(h, g, contrast=1.0, bias=0.0, tint=None):
    """Give height map h the colours of tile g: darkest to lowest."""
    c = tile(g).reshape(-1, 3)
    if g == 39:
        c = c * .25 + np.array([176, 140, 48]) * .75 + (c - c.mean(0)) * .5   # the old lime yellow was hard to look at
    if g == 134:
        c = c.mean(0) * np.linspace(.62, 1.3, len(c))[:, None]                 # one brown, not brown and red
    if g == 768:
        c = np.array([128, 26, 24]) * np.linspace(.66, 1.25, len(c))[:, None]  # wool, not pure red
    if g == 8:
        c = c[c[:, 0] > c[:, 1] * 1.3]                    # not the grass in its corners
        c = c[R.integers(0, len(c), 1024)]
    c = c[np.argsort(c @ [.3, .59, .11])]
    c = gaussian_filter(c, (24, 0), mode='nearest')
    mid = c.mean(0)
    c = mid + (c - mid) * contrast + bias
    rank = np.empty(h.size)
    rank[np.argsort(h, axis=None)] = np.linspace(0, len(c) - 1, h.size)
    out = np.stack([np.interp(rank, np.arange(len(c)), c[:, k]) for k in range(3)], -1).reshape(h.shape + (3,))
    if tint is not None:
        out *= 1 + tint[..., None]
    return out


def save(name, a, colours=72):
    a = np.clip(a, 1, 255).astype(np.uint8)          # pure black is see-through in the game
    im = Image.fromarray(a).quantize(colours, method=Image.Quantize.MEDIANCUT, dither=Image.Dither.NONE)
    im.save(OUT + name + '.png', optimize=True)


def cells(n, size=N, pts=None):
    """Distance to the nearest and second nearest of n points, and which it is."""
    p = R.random((n, 2)) * size if pts is None else pts
    q = np.concatenate([p + [a * size, b * size] for a in (-1, 0, 1) for b in (-1, 0, 1)])
    yy, xx = np.mgrid[0:size, 0:size]
    d, i = cKDTree(q).query(np.stack([yy, xx], -1).reshape(-1, 2), k=2)
    return d[:, 0].reshape(size, size), d[:, 1].reshape(size, size), (i[:, 0] % len(p)).reshape(size, size)


def even(n, size=N, steps=6):
    """Points spread evenly, like laid stones."""
    p = R.random((n, 2)) * size
    for _ in range(steps):
        _, _, i = cells(n, size, p)
        yy, xx = np.mgrid[0:size, 0:size]
        for k in range(n):
            m = i == k
            if m.any():
                dy = (yy[m] - p[k, 0] + size / 2) % size - size / 2
                dx = (xx[m] - p[k, 1] + size / 2) % size - size / 2
                p[k] = (p[k] + [dy.mean(), dx.mean()]) % size
    return p


def light(h, k=1.0):
    """Relief lit from the upper left."""
    return k * ((h - np.roll(h, -1, 0)) * -1 + (h - np.roll(h, -1, 1)) * -1)


def grass():
    h = noise(1.1) * .35 + noise(5) * .2
    z = np.zeros((N, N)) - 9
    for _ in range(15000):                                  # blades, drawn back to front
        y, x = R.random(2) * N
        ln, lean = R.integers(4, 9), R.normal(0, .45)
        tone = R.normal(0, .5) + h[int(y), int(x)]
        for t in range(ln):
            yy, xx = int(y - t) % N, int(round(x + lean * t * t / ln)) % N
            z[yy, xx] = tone - .9 + 2.0 * t / ln
    h = np.where(z > -9, z, h - 1.1)
    return recolour(gaussian_filter(h, .35, mode='wrap'), 10, .95, 2, noise(38) * .025 + noise(12) * .02)


def pebbles(h, n, lo, hi, amp):
    for _ in range(n):
        y, x = R.random(2) * N
        r = R.uniform(lo, hi)
        m = int(r + 2)
        for dy in range(-m, m + 1):
            for dx in range(-m, m + 1):
                d = np.hypot(dy * 1.25, dx) / r
                if d < 1:
                    h[int(y + dy) % N, int(x + dx) % N] = amp * (.9 - (dy + dx) / r * .9)
                elif d < 1.4 and dy + dx > 0:
                    h[int(y + dy) % N, int(x + dx) % N] = -amp * 1.1
    return h


def dirt(g, contrast, stones):
    h = noise(.7) * .8 + noise(1.8) * .7 + noise(7) * .28
    return recolour(pebbles(h, stones, 1.2, 2.8, 1.9), g, contrast, 0, noise(30) * .035)


def sand():
    warp = noise(22) * 9 + noise(9) * 2
    ripple = np.sin((YY * 2 + XX * .0 + warp * 1.6) * 2 * np.pi / 16)
    h = ripple * .55 * (1 + .5 * noise(26)) + noise(.6) * .6 + noise(3) * .35
    return recolour(h, 118, .8, 2, noise(34) * .02)


def snow():
    h = light(noise(5) * 5 + noise(14) * 12, 1) * .45 + noise(.7) * .6 + noise(1.6) * .5
    a = recolour(h, 52, .62, 0)
    glint = R.random((N, N)) > .9985
    a[glint] = 255
    return a


def stones(n, g, gap, contrast):
    a, b, i = cells(n, pts=even(n))
    edge = (b - a) / 2 + noise(2.5) * .45
    dome = np.clip(edge / 4, 0, 1) ** .6
    lit = light(gaussian_filter(dome, .8, mode='wrap'), 6)
    tone = R.normal(0, .55, n)[i]
    h = unit(lit) * .8 + tone + noise(.9) * .3 + noise(3) * .25
    h[edge < gap] = -6 + noise(1)[edge < gap] * .3
    return recolour(h, g, contrast, 0, noise(30) * .03)


def setts(rows, wide=(9, 17), tint=(132, 128, 121), spread=.10, joint=(70, 62, 50), bend=3.2):
    """A laid street: worn stones of uneven width in rows that wander a little."""
    wy, wx = noise(24) * bend + noise(5) * .5, noise(18) * bend * .8 + noise(4) * .5
    y, x = (YY + wy) % N, (XX + wx) % N
    t = N / rows; row = (y / t).astype(int) % rows; dy = y - row * t
    dx, w, col = np.zeros((N, N)), np.zeros((N, N)), np.zeros((N, N), int); n = 0
    for r in range(rows):
        cut = [0.0]
        while cut[-1] < N: cut.append(cut[-1] + R.uniform(*wide))
        cut = np.array(cut) * N / cut[-1]; off = R.uniform(0, N)
        m = row == r; q = (x[m] + off) % N; k = np.clip(np.searchsorted(cut, q, 'right') - 1, 0, len(cut) - 2)
        dx[m], w[m], col[m] = q - cut[k], cut[k + 1] - cut[k], k + n; n += len(cut)
    c = 3.4                                                                        # how round the corners are
    ax, ay = np.abs(dx - w / 2) - (w / 2 - c), np.abs(dy - t / 2) - (t / 2 - c)
    edge = c - np.hypot(np.maximum(ax, 0), np.maximum(ay, 0)) - np.minimum(np.maximum(ax, ay), 0) + noise(1.3) * .22
    dome = gaussian_filter(np.clip((edge - .6) / 3.2, 0, 1) ** .6, .6, mode='wrap')
    lit = light(dome, 1.0); lit = lit / lit.std()
    tone = 1 + np.clip(R.normal(0, spread, n), -.2, .2)[col] + noise(30) * .03
    warm = np.clip(R.normal(0, 1, n), -1.5, 1.5)[col][..., None] * np.array([.022, .004, -.024])     # some stones browner, some bluer
    a = np.array(tint, float) * (tone[..., None] + warm) * (.84 + .17 * dome + lit * .075 + noise(.8) * .03 + noise(2.5) * .025)[..., None]
    j = np.array(joint, float) * (1 + noise(.8) * .10)[..., None]
    damp = noise(11) + noise(1.2) * .3 > 1.55
    j[damp] = (np.array([66, 80, 42.]) * (1 + noise(.7) * .14)[..., None])[damp]                    # a little moss where it is damp
    a[edge < .8] = j[edge < .8]
    return np.clip(a, 9, 255)


def rock():
    a, b, i = cells(1100, pts=even(1100, steps=3))
    edge = (b - a) / 2 + noise(2.2) * .5
    slab = np.clip(edge / 2.5, 0, 1)
    lit = light(gaussian_filter(slab, .7, mode='wrap'), 3) + light(noise(4) * 3 + noise(9) * 5, .3)
    h = unit(lit) * .75 + R.normal(0, .4, 1100)[i] + noise(.8) * .45
    h[edge < .55] -= 2.6
    return recolour(h, 110, .7, 0, noise(30) * .03)


def waves(n, count, lo, hi, flat, t):
    """Random waves that fit the sheet exactly and come back after one loop."""
    yy, xx = np.mgrid[0:n, 0:n] * (2 * np.pi / n)
    h = np.zeros((n, n))
    rng = np.random.default_rng(count * 100 + lo)
    for _ in range(count):
        k, a = rng.uniform(lo, hi), rng.normal(np.pi / 2, flat)
        kx, ky = round(k * np.cos(a)), round(k * np.sin(a))
        h += np.sin(kx * xx + ky * yy + rng.uniform(0, 2 * np.pi) + rng.choice((-1, 1)) * t) / (k ** .5)
    return unit(h)


def water(frames=16, n=256, deep=(21, 36, 96), mid=(35, 66, 138), top=(98, 146, 202), spark=(188, 216, 240)):
    """Rippling water: curved lines of light on a slow swell, looping."""
    sheet = np.zeros((n * 4, n * 4, 3))
    deep, mid, top, spark = (np.array(c, float) for c in (deep, mid, top, spark))
    for f in range(frames):
        t = 2 * np.pi * f / frames
        swell = waves(n, 14, 1, 4, .9, t)
        big = waves(n, 40, 5, 11, .55, t)
        small = waves(n, 60, 12, 24, .5, t)
        body = np.clip(.45 + .17 * swell + .10 * big + .06 * small, 0, 1)
        where = np.clip(.55 + .35 * waves(n, 20, 2, 6, .9, t), 0, 1)
        crest = np.exp(-np.abs(big + .35 * small) / .11) * where
        glint = np.exp(-np.abs(small - .3) / .10) * np.clip(big - .5, 0, 1) * .5
        v = np.clip(crest * .62 + glint, 0, 1)
        v, body = np.round(v * 6) / 6, np.round(body * 9) / 9   # stepped, like the rest of the art
        col = deep + (mid - deep) * body[..., None]
        col += (top - col) * (v * .8)[..., None]
        hot = (crest > .93) & (small > 1.0)
        col[hot] = spark
        y, x = f // 4 * n, f % 4 * n
        sheet[y:y + n, x:x + n] = col
    return sheet


def planks(g, wide, long_, down=True, contrast=.9):
    """Boards with grain, butt joints and nails. They line up with the tiles."""
    a = np.arange(N)
    lane = a // wide
    n = N // wide
    off, tone = R.integers(0, long_, n), R.normal(0, .5, (n, N // long_ + 1))
    h = np.zeros((N, N))
    g1 = gaussian_filter(R.standard_normal((N, N)), (9, .7), mode='wrap')
    g2 = gaussian_filter(R.standard_normal((N, N)), (26, 2), mode='wrap')
    for x in range(N):                                          # boards run down the sheet
        k = lane[x]
        seg = ((a + off[k]) % N) // long_
        h[:, x] = tone[k][seg] + g1[:, x] / g1.std() * .45 + g2[:, x] / g2.std() * .35
        if x % wide == 0:
            h[:, x] = -3.4
        elif x % wide == 1:
            h[:, x] += .9
        at = (a + off[k]) % long_
        h[at == 0, x] = -3
        if x % wide in (2, wide - 2):
            h[(at == 3) | (at == long_ - 3), x] = -2.4
    return recolour(h if down else h.T, g, contrast, 0, noise(30) * .025)


def bricks(g, w, t, contrast=.9, gap=1, rough=.5):
    """Courses of brick or dressed stone, half a brick apart."""
    row = (YY // t).astype(int)
    x = (XX + (row % 2) * (w // 2)) % N
    col = (x // w).astype(int)
    tone = R.normal(0, .55, (N // t + 1, N // w + 1))[row, col]
    dy, dx = YY % t, x % w
    edge = np.minimum(np.minimum(dy, t - dy - 1), np.minimum(dx, w - dx - 1)) + np.clip(noise(1.5), -1, 1) * .4
    h = tone + noise(.8) * rough + noise(3) * .3
    h += np.where((dy <= gap + .5) | (dx <= gap + .5), .9, 0) - np.where((dy >= t - 2) | (dx >= w - 2), .9, 0)
    h[edge < gap * .6] = -3.2
    return recolour(h, g, contrast, 0, noise(30) * .03)


def slabs(g, size, contrast=.8):
    """Square flagstones."""
    return bricks(g, size, size, contrast, 1, .4)


def rubble(g, n, contrast, moss=0.0):
    """Cave floor: angular broken stone."""
    a, b, i = cells(n, pts=even(n, steps=1))
    edge = (b - a) / 2 + noise(1.6) * .6
    h = R.normal(0, .7, n)[i] + light(gaussian_filter(np.clip(edge / 3, 0, 1), .8, mode='wrap'), 4)
    h += noise(.9) * .4 + noise(4) * .3 + moss * noise(9)
    h[edge < .5] -= 1.6
    return recolour(h, g, contrast, 0, noise(34) * .05)


def carpet(g, contrast=.8):
    """Woven cloth with a fine diagonal weave."""
    h = np.sin((XX + YY) * np.pi / 2) * .5 + np.sin((XX - YY) * np.pi / 2) * .5 + noise(.7) * .5 + noise(8) * .4
    return recolour(h, g, contrast, 0, noise(30) * .02)


INDOOR = {5: ('boards', lambda: planks(5, 16, 128)), 41: ('panel', lambda: planks(41, 8, 256, contrast=.8)),
          159: ('deck', lambda: planks(159, 8, 64)), 46: ('brick', lambda: bricks(46, 16, 8)),
          37: ('castle', lambda: bricks(37, 32, 16)), 75: ('paving', lambda: slabs(75, 16)),
          182: ('sandbrick', lambda: bricks(182, 16, 8)), 180: ('slate', lambda: slabs(180, 32, .9)),
          131: ('cave', lambda: rubble(131, 900, .75)), 133: ('mosscave', lambda: rubble(133, 1000, .75, .5)),
          45: ('gravel', lambda: rubble(45, 2600, .8)), 42: ('green', lambda: carpet(42)), 47: ('teal', lambda: carpet(47, .7)),
          39: ('gold', lambda: carpet(39)), 768: ('red', lambda: carpet(768)), 132: ('tan', lambda: planks(132, 16, 128)),
          134: ('umber', lambda: planks(134, 16, 128)), 204: ('pale', lambda: slabs(204, 32, .9))}

# grh -> (lower ground, upper ground); what is drawn on top of what
EDGES = {**{g: ('dirt', 'grass') for g in (90, 91, 92, 93, 94, 95, 96, 97, 98, 99, 100, 101)},
         **{g: ('clay', 'grass') for g in (7, 8, 9, 11, 12, 13, 14)},
         66: ('sand', 'grass'), **{g: ('sand', 'cobble') for g in (68, 69, 70, 71, 72, 73, 74)},
         **{g: ('sand', 'grass', 'water') for g in (150, 151, 152, 153, 154, 156, 157, 158)}}
PLAIN = {10: 'grass', 52: 'snow', 118: 'sand', 55: 'dirt', 56: 'cobble', 110: 'rock', 3500: 'water', 320: 'water', 333: 'lava'}


def pier():
    """The pier's end keeps its picture; the water round it is cut away."""
    t = tile(161)
    wood = t[..., 0] > t[..., 2]
    wood = median_filter(wood.astype(np.uint8), 3, mode='nearest') > 0
    out = np.zeros((32, 128, 4), np.uint8)
    out[:, 96:128, :3] = np.clip(t, 1, 255)
    out[:, 96:128, 3] = wood * 255
    return out


def shape(g, lower, upper, wet):
    """Cut a tile into its grounds. Rows: lower, lower in shade, upper."""
    t = tile(g)
    r, gg, b = t[..., 0], t[..., 1], t[..., 2]
    if upper == 'grass':
        up = gg > r * 1.08
        if wet:
            sea = (b > r * 1.5) & (b > gg * 1.3)
            up &= ~sea & (b < 120)
    else:
        up = (np.abs(r - b) < 26) & (r < 205)
    up = median_filter(up.astype(np.uint8), 3, mode='nearest') > 0
    low = ~up
    if wet:
        sea = median_filter(sea.astype(np.uint8), 3, mode='nearest') > 0
        low &= ~sea
    near = np.zeros_like(up)                                # shade falls down and right
    for dy, dx in ((1, 0), (0, 1), (1, 1), (2, 1), (2, 0)):
        s = np.zeros_like(up)
        s[dy:, dx:] = up[:32 - dy, :32 - dx]
        near |= s
    shade = low & near
    out = np.zeros((32, 128, 4), np.uint8)
    for k, m in enumerate((low, shade, up)):
        out[:, k * 32:k * 32 + 32][m] = 255
    if wet:                                                 # foam where the sand meets the sea
        foam = sea & binary_dilation(low, iterations=2)
        out[:, 96:128][foam] = (214, 232, 240, 150)
        out[:, 96:128][sea & binary_dilation(low)] = (236, 246, 248, 230)
    return out


if __name__ == '__main__':
    os.makedirs(OUT, exist_ok=True)
    save('grass', grass()); save('snow', snow(), 48); save('sand', sand()); save('dirt', dirt(55, .85, 900))
    save('clay', dirt(8, 1.2, 420)); save('cobble', setts(46), 96); save('rock', rock())
    save('water', water(), 96)
    save('lava', water(deep=(84, 6, 2), mid=(146, 22, 4), top=(236, 110, 22), spark=(255, 226, 120)), 96)
    for g, (name, paint) in INDOOR.items():
        save(name, paint(), 48)
        PLAIN[g] = name
    data = {'plain': {str(k): v for k, v in PLAIN.items()}, 'edges': {}}
    for g, (lower, upper, *wet) in EDGES.items():
        Image.fromarray(shape(g, lower, upper, bool(wet))).save(f'{OUT}edge{g}.png', optimize=True)
        data['edges'][str(g)] = [lower, upper] + wet
    Image.fromarray(pier()).save(OUT + 'edge161.png', optimize=True)
    data['edges']['161'] = ['sand', 'grass', 'water']
    json.dump(data, open(B + 'data/ground.json', 'w'), indent=1)
