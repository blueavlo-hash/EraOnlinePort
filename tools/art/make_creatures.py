"""Pre-render the animals and monsters as sprites.

Each creature is a small 3D model made of tapered tubes, posed for eight steps
and drawn from four sides at the game's own pixel size. Writes one sheet per
creature (columns: steps, rows: north, east, south, west) and points the
creature's body at it in grh_data.json and bodies.json.

  python make_creatures.py             make everything
  python make_creatures.py 33 61       only these bodies
"""
import json, os, sys
from math import cos, pi, sin
from multiprocessing import Pool
import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter, map_coordinates, minimum_filter

HERE = os.path.dirname(os.path.abspath(__file__)) + '/'
BASE = HERE + '../../EraOnline/'
SS = 4                                   # drawn this many times larger, then reduced
PITCH = .42                              # how far the camera looks down
LIGHT = np.array([-.46, -.66, .60]); LIGHT /= np.linalg.norm(LIGHT)
NOISE = gaussian_filter(np.random.default_rng(3).standard_normal((48, 48, 48)), .8, mode='wrap')
NOISE /= NOISE.std()
FILE0, GRH0 = 4100, 20000                # sheet numbers and grh numbers used here


def noise(p, s):
    """Smooth 3D noise at points p; s is the size of a blob along x, y, z."""
    return map_coordinates(NOISE, [p[..., k] / s[k] * 1.6 for k in range(3)], order=1, mode='grid-wrap')


class Model:
    """Tubes in creature space: x forward, y to its left, z up. Units are pixels."""

    def __init__(self, pitch=PITCH):
        self.balls, self.mats, self.pitch = [], [], pitch
        self.crease = .62

    def mat(self, rgb, under=None, kind='skin', amount=.10, glow=False, spots=None):
        self.mats.append((np.array(rgb, float), np.array(under if under else rgb, float), kind, amount, glow,
                          None if spots is None else np.array(spots, float)))
        return len(self.mats) - 1

    def ball(self, p, r, m):
        self.balls.append((*p, r, m))

    def tube(self, pts, rads, m):
        """Through the points, with a radius at each."""
        pts = [np.array(p, float) for p in pts]
        if not hasattr(rads, '__len__'):
            rads = [rads] * len(pts)
        for a, b, ra, rb in zip(pts, pts[1:], rads, rads[1:]):
            n = max(2, int(np.linalg.norm(b - a) / max(.22 * min(max(ra, .5), max(rb, .5)), .12)))
            n = min(n, 60)
            for t in np.linspace(0, 1, n):
                self.ball(a + (b - a) * t, ra + (rb - ra) * t, m)

    def curve(self, pts, rads, m, n=9):
        """A tube through the points, rounded off."""
        t = np.linspace(0, 1, len(pts)); u = np.linspace(0, 1, n)
        k = max(1, len(pts) - 1)
        q = np.array(pts, float)
        p = np.stack([np.polyval(np.polyfit(t, q[:, j], k), u) for j in range(3)], -1)
        self.tube(list(p), list(np.interp(u, t, rads)), m)

    def sheet(self, a, b, c, d, r, m):
        """A flat skin between four corners (wings, cloaks, ears)."""
        a, b, c, d = (np.array(v, float) for v in (a, b, c, d))
        w = max(np.linalg.norm(b - a), np.linalg.norm(d - c)); h = max(np.linalg.norm(c - a), np.linalg.norm(d - b))
        for u in np.linspace(0, 1, max(3, int(w / r / .7))):
            for v in np.linspace(0, 1, max(3, int(h / r / .7))):
                self.ball((a * (1 - u) + b * u) * (1 - v) + (c * (1 - u) + d * u) * v, r, m)

    def draw(self, heading, w, h):
        """Returns an RGBA picture w x h with the ground point at the middle, 3/4 down."""
        CP, SP = cos(self.pitch), sin(self.pitch)
        b = np.array(self.balls); x, y, z, r, m = b.T
        twist = .20 if heading in (1, 3) else 0                     # turned a little to us, so all legs show
        x, y = x * cos(twist) + y * sin(twist), y * cos(twist) - x * sin(twist)
        sx, dv = {0: (-y, -x), 1: (x, -y), 2: (y, x), 3: (-x, y)}[heading]
        u, v, d = sx, -z * CP + dv * SP, z * SP + dv * CP
        W, H = w * SS, h * SS
        ox, oy = W / 2, H * .75
        D = np.full((H, W), -1e9); N = np.zeros((H, W, 3)); M = np.full((H, W), -1)
        for cu, cv, cd, cr, cm in zip(u * SS + ox, v * SS + oy, d * SS, np.maximum(r * SS, 1.3), m.astype(int)):
            x0, x1, y0, y1 = int(cu - cr), int(cu + cr) + 2, int(cv - cr), int(cv + cr) + 2
            x0, y0, x1, y1 = max(x0, 0), max(y0, 0), min(x1, W), min(y1, H)
            if x0 >= x1 or y0 >= y1:
                continue
            gx, gy = np.arange(x0, x1) - cu, (np.arange(y0, y1) - cv)[:, None]
            q = cr * cr - gx * gx - gy * gy
            s = np.sqrt(np.maximum(q, 0)); dep = cd + s
            win = (q > 0) & (dep > D[y0:y1, x0:x1])
            D[y0:y1, x0:x1][win] = dep[win]; M[y0:y1, x0:x1][win] = cm
            n = N[y0:y1, x0:x1]
            n[..., 0][win] = (gx + 0 * gy)[win] / cr; n[..., 1][win] = (gy + 0 * gx)[win] / cr; n[..., 2][win] = s[win] / cr
        for i, t in enumerate(self.mats):
            if t[2] == 'hide':
                M[M == i] = -1
        on = M >= 0
        # back to creature space, so the markings stay on the animal
        uu, vv = (np.arange(W) - ox) / SS, ((np.arange(H) - oy) / SS)[:, None]
        dd = np.where(on, D, 0) / SS
        zz = -vv * CP + dd * SP; dv2 = vv * SP + dd * CP; uu = uu + 0 * vv
        px, py = {0: (-dv2, -uu), 1: (uu, -dv2), 2: (dv2, uu), 3: (-uu, dv2)}[heading]
        px, py = px * cos(twist) - py * sin(twist), py * cos(twist) + px * sin(twist)
        P = np.stack([px, py, zz], -1)
        wt = gaussian_filter(on.astype(float), 1.6) + 1e-6
        N = np.stack([gaussian_filter(N[..., k], 1.6) / wt for k in range(3)], -1)
        # creases: darker where something close by is in front
        dq = np.where(on, D, 0)
        near = gaussian_filter(dq, 2.2 * SS / 2) / (gaussian_filter(on.astype(float), 2.2 * SS / 2) + 1e-6)
        crease = np.clip((near - dq) / (3.2 * SS), 0, 1) * on
        out = np.zeros((H, W, 3)); up = -N[..., 1] * CP + N[..., 2] * SP
        for i, (rgb, under, kind, amount, glow, spots) in enumerate(self.mats):
            k = M == i
            if not k.any():
                continue
            p, n = P[k], N[k].copy()
            if glow:
                out[k] = rgb * (.8 + .3 * n[:, 2:3]); continue
            if kind == 'fur':
                t = noise(p, (3.2, 1.1, 1.3)) * .7 + noise(p, (7, 5, 5)) * .5
                n[:, 1] += noise(p + 9, (3, 1, 1.2)) * .16; n[:, 0] += noise(p + 21, (3, 1, 1.2)) * .12
            elif kind == 'wool':
                t = noise(p, (2.4, 2.4, 2.4)); n[:, :2] += np.stack([noise(p + 5, (2.2,) * 3), noise(p + 31, (2.2,) * 3)], -1) * .42
            elif kind == 'scale':
                q = np.sin(p[:, 0] * 2.3 + np.sin(p[:, 2] * 2.1 + p[:, 1]) * 1.2) * np.sin((p[:, 2] + p[:, 1] * .6) * 2.5)
                t = q * .9 + noise(p, (6, 6, 6)) * .5; n[:, 1] += q * .14
            elif kind == 'cloth':
                t = noise(p, (1.6, 1.6, 9)) * .8; n[:, 0] += noise(p + 13, (2.4, 2.4, 14)) * .30
            elif kind == 'wrap':
                q = np.sin(p[:, 2] * 1.5 + p[:, 1] * .7 + noise(p, (7, 7, 7)) * 1.1); t = np.minimum(q, .1) * 3.4; n[:, 1] += q * .3
            else:
                t = noise(p, (3, 3, 3)) * .6
            n /= np.linalg.norm(n, axis=1, keepdims=True) + 1e-6
            low = np.clip(.30 - up[k] * 1.1, 0, 1)[:, None]
            c = rgb * (1 - low) + under * low
            if spots is not None:
                s = np.clip((noise(p + 40, (5, 5, 5)) - .55) * 5, 0, 1)[:, None]
                c = c * (1 - s) + spots * s
            lit = np.clip(n @ LIGHT * .62 + .44, 0, 1.1)
            shade = (.30 + .92 * lit + amount * t) * (1 - self.crease * crease[k])
            shade = np.clip(shade, .12, 1.5)[:, None]
            c = c * shade + np.clip(1 - shade, 0, 1) * [0, 2, 12] + np.clip(shade - 1, 0, 1) * [60, 52, 30]
            if kind in ('scale', 'skin', 'metal'):
                gl = np.clip(n @ np.array([-.3, -.48, .82]), 0, 1) ** (22 if kind != 'metal' else 9)
                c = c + gl[:, None] * (34 if kind != 'metal' else 90)
            out[k] = c
        a = on.reshape(h, SS, w, SS).mean((1, 3))
        o = (out * on[..., None]).reshape(h, SS, w, SS, 3).sum((1, 3)) / np.maximum(on.reshape(h, SS, w, SS).sum((1, 3)), 1)[..., None]
        k = a > .42
        rim = k & (minimum_filter(k, footprint=np.array([[0, 1, 0], [1, 1, 1], [0, 1, 0]]), mode='constant') == 0)
        o[rim] *= .62                                                # a soft dark outline, as on the people
        im = np.zeros((h, w, 4), np.uint8)
        im[..., :3][k] = np.clip(o[k], 6, 255); im[..., 3][k] = 255
        return im


# ---- walking ---------------------------------------------------------------

def stride(step, offset, reach, lift):
    """How far forward and how high a foot is at this step. Step 0 stands still."""
    if step == 0:
        return 0., 0.
    a = 2 * pi * step / 8 + offset
    return reach * sin(a), max(0., cos(a)) * lift


def beast(step, L, H, r, leg, coat, hoof, head, neck=None, tail=None, reach=None, width=None, knee=.14, back=(0, 0, 0)):
    """Four legs and a body. r: thickness at hip, belly and chest."""
    m = Model(); ct = m.mat(**coat); hf = m.mat(hoof, kind='skin')
    far = reach or H * .42; wd = width or r[2] * .62
    bob = abs(sin(2 * pi * step / 8)) * .5
    z = H + r[1] * .55 + bob
    hip, mid, chest = (-L / 2, 0, z + back[0]), (0, 0, z + back[1]), (L / 2, 0, z + back[2])
    m.curve([hip, mid, chest], r, ct, 13)
    for sx, sy, off in ((1, 1, 0), (1, -1, pi), (-1, 1, pi), (-1, -1, 0)):
        dx, dz = stride(step, off, far, H * .24)
        top = np.array([sx * (L / 2 - r[0] * .15), sy * wd, z - r[1] * .15])
        foot = np.array([sx * L / 2 + dx, sy * wd, leg * .7 + dz])
        kn = (top + foot) / 2 + [(-sx * .5 + .5) * -H * knee + (sx > 0) * H * knee * .6 * (dz > 0), 0, 0]
        m.tube([top, kn, foot + [0, 0, leg]], [leg * 1.9, leg * 1.15, leg * .85], ct)
        m.tube([foot + [0, 0, leg * .7], foot + [leg * .5, 0, -leg * .1]], [leg * .95, leg * 1.0], hf)
    sway = sin(2 * pi * step / 8) * 1.2
    head(m, ct, np.array(chest), bob, step)
    if tail:
        tail(m, ct, np.array(hip), sway)
    return m


def eyes(m, c, spread, r, col=(18, 12, 10), glow=False):
    e = m.mat(col, glow=glow, kind='metal')
    for s in (1, -1):
        m.ball((c[0], c[1] + s * spread, c[2]), r, e)


def deer(i):
    def head(m, ct, c, bob, step):
        n = c + [5, 0, 10]; m.tube([c + [0, 0, 1], n], [3.6, 2.2], ct)
        m.tube([n + [0, 0, 1], n + [6, 0, -1.6]], [2.7, 1.3], ct)
        nose = m.mat((30, 22, 20)); m.ball(n + [7, 0, -1.6], .9, nose)
        eyes(m, n + [2.4, 0, 1.5], 2.0, .75)
        horn = m.mat((196, 166, 120), kind='skin')
        for s in (1, -1):
            m.tube([n + [-1, s * 2, 2], n + [-2.5, s * 5.2, 3.6]], [1.1, .5], ct)
            a, b, e = n + [0, s * 1.3, 3], n + [-3, s * 5, 9], n + [0, s * 7, 14]
            m.tube([a, b, e], [.8, .7, .4], horn)
            m.tube([b, b + [4, s * .6, 3.4]], [.6, .35], horn); m.tube([(b + e) / 2, (b + e) / 2 + [-3.4, s, 3]], [.55, .35], horn)
    def tail(m, ct, h, s):
        m.tube([h + [-3, 0, 2], h + [-6, s * .5, .6]], [1.5, .8], m.mat((238, 226, 204), kind='fur'))
    return beast(i, 22, 13, (5, 4.6, 5.2), 1.25, dict(rgb=(158, 98, 50), under=(226, 196, 152), kind='fur', amount=.13), (44, 30, 24), head, tail=tail)


def sheep(i):
    def head(m, ct, c, bob, step):
        f = m.mat((70, 58, 52), kind='fur'); n = c + [6, 0, 3]
        m.ball(c + [3, 0, 2], 5, ct); m.tube([n, n + [5, 0, -2]], [3, 1.8], f); m.ball(n + [0, 0, 2.2], 2.8, ct)
        for s in (1, -1):
            m.tube([n + [0, s * 2.4, .6], n + [-.6, s * 5.4, -.8]], [1.2, .7], f)
        eyes(m, n + [2.6, 0, 1], 2.1, .7, (230, 214, 120))
    def tail(m, ct, h, s):
        m.ball(h + [-7, s * .4, 1], 2.1, ct)
    m = beast(i, 16, 7, (7.6, 8.2, 7.6), 1.15, dict(rgb=(226, 220, 204), under=(176, 164, 150), kind='wool', amount=.15), (48, 38, 34), head, tail=tail, width=3.8)
    return m


def cow(i):
    def head(m, ct, c, bob, step):
        n = c + [7.5, 0, 3.6]; ct = m.mat((104, 60, 34), (132, 88, 58), 'fur', .1); m.tube([c + [2, 0, 1], n], [5.4, 4.1], ct)
        m.tube([n, n + [5.6, 0, -2.6]], [3.7, 2.4], ct); mz = m.mat((214, 168, 156)); m.ball(n + [6.8, 0, -3.1], 2.5, mz)
        horn = m.mat((226, 214, 186))
        for s in (1, -1):
            m.tube([n + [-.6, s * 3, 1.6], n + [-1.4, s * 6.4, .6]], [1.3, .7], ct)
            m.tube([n + [0, s * 2.3, 3], n + [.8, s * 4.4, 4.4], n + [1.4, s * 4.4, 6.6]], [1, .8, .35], horn)
        eyes(m, n + [2.6, 0, 1.4], 3.1, .8)
    def tail(m, ct, h, s):
        m.tube([h + [-5, 0, 4], h + [-8, s, -2], h + [-8, s * 1.5, -8]], [.9, .7, .6], ct); m.ball(h + [-8, s * 1.6, -9], 1.5, m.mat((52, 36, 28), kind='fur'))
        ud = m.mat((222, 160, 150)); m.ball(h + [5, 0, -6.4], 3, ud)
    return beast(i, 24, 9, (7.4, 8, 7.6), 1.75, dict(rgb=(112, 66, 36), under=(150, 104, 70), kind='fur', amount=.10, spots=(232, 222, 204)), (36, 28, 26), head, tail=tail)


def pig(i):
    def head(m, ct, c, bob, step):
        n = c + [5.5, 0, 1]; m.ball(n, 4.4, ct); m.tube([n + [2, 0, -.8], n + [5.8, 0, -1.6]], [2.5, 1.9], ct)
        sn = m.mat((222, 130, 126)); m.ball(n + [6.7, 0, -1.6], 1.8, sn)
        for s in (1, -1):
            m.tube([n + [.2, s * 2.4, 3], n + [2.4, s * 3.6, 4.6]], [1.5, .6], ct)
        eyes(m, n + [3.2, 0, 1.4], 2.5, .7)
    def tail(m, ct, h, s):
        m.tube([h + [-6.4, 0, 1], h + [-8.4, 1, 3], h + [-8.6, -1, 4], h + [-9.6, 0, 3]], [.7, .6, .6, .4], ct)
    return beast(i, 14, 4.6, (6.4, 7, 6.4), 1.4, dict(rgb=(232, 158, 148), under=(206, 122, 118), kind='skin', amount=.05, spots=(206, 128, 120)), (90, 56, 52), head, tail=tail, width=3.6)


def horse(i, camel=False):
    def head(m, ct, c, bob, step):
        if camel:
            k = c + [8, 0, 1]; n = c + [13, 0, 17]
            m.curve([c + [-1, 0, 0], k, n], [5, 3.6, 2.6], ct); dk = m.mat((132, 84, 46), kind='fur')
            m.tube([n + [0, 0, .8], n + [7, 0, -1.4]], [3.1, 2.1], ct); m.ball(n + [-1, 0, 2.8], 2.1, dk)
            for hx, hr in ((-L * .22, 1), (L * .22, 1)):
                m.tube([(hx, 0, H0 + 8), (hx, 0, H0 + 17)], [6.4, 2.8], ct); m.ball((hx, 0, H0 + 18.4), 2.4, dk)
        else:
            n = c + [9.5, 0, 14]
            m.tube([c + [-1, 0, 1], n], [6.2, 3.1], ct); m.tube([n + [0, 0, 1], n + [9, 0, -4.4]], [3.6, 2.0], ct)
            mane = m.mat((54, 32, 22), kind='fur', amount=.2)
            m.tube([n + [0, 0, 4.4], n + [-4.5, 0, 0], c + [-3, 0, 6.4]], [1.5, 2.1, 1.9], mane); m.tube([n + [0, 0, 4.4], n + [3.2, 0, 2.6]], [1.3, .8], mane)
            m.ball(n + [9.4, 0, -4.8], 1.9, m.mat((74, 50, 42)))
        for s in (1, -1):
            m.tube([n + [-.8, s * 1.9, 3], n + [-1, s * 2.5, 6.2]], [1.2, .5], ct)
        eyes(m, n + [3.2, 0, 1.3], 2.7, .9)
    def tail(m, ct, h, s):
        t = m.mat((132, 84, 46) if camel else (54, 32, 22), kind='fur', amount=.2)
        if camel:
            m.tube([h + [-5.5, 0, 3], h + [-8, s, -5]], [1.0, .8], ct); m.ball(h + [-8, s, -6.4], 1.6, t)
        else:
            m.curve([h + [-6, 0, 4], h + [-11, s, 0], h + [-11, s * 2, -14]], [1.7, 2.6, 1.0], t)
    L, H0 = 30, 21 if camel else 18
    coat = dict(rgb=(200, 150, 92), under=(222, 184, 132), kind='fur', amount=.12) if camel else dict(rgb=(136, 78, 40), under=(110, 62, 36), kind='fur', amount=.07)
    return beast(i, L, H0, (7.4, 7.4, 7.8), 1.9, coat, (40, 30, 26) if not camel else (120, 84, 54), head, tail=tail, knee=.12)


def camel(i):
    return horse(i, True)


def bear(i, polar=False):
    def head(m, ct, c, bob, step):
        n = c + [9.5, 0, 2.4]; m.tube([c, n], [9, 6.2], ct); mz = m.mat((206, 196, 176) if polar else (164, 118, 76), kind='fur')
        m.tube([n + [3, 0, -1.4], n + [8.6, 0, -2.8]], [3.7, 2.5], mz); m.ball(n + [10.6, 0, -1.9], 1.5, m.mat((24, 20, 22), kind='metal'))
        for s in (1, -1):
            m.ball(n + [-.6, s * 4.8, 4.8], 2.3, ct); m.ball(n + [.4, s * 4.8, 4.8], 1.3, mz)
        eyes(m, n + [4.6, 0, 1.9], 2.7, .9)
    def tail(m, ct, h, s):
        m.ball(h + [-9.4, 0, 3], 2.3, ct)
    coat = dict(rgb=(222, 220, 208), under=(176, 178, 180), kind='fur', amount=.13) if polar else dict(rgb=(108, 66, 36), under=(74, 44, 28), kind='fur', amount=.17)
    return beast(i, 25, 9, (10, 10, 10.4), 3.2, coat, (52, 44, 42), head, tail=tail, width=5.6, back=(0, 0, 1.4))


def polar(i):
    return bear(i, True)


def chicken(i):
    m = Model(); ct = m.mat((236, 228, 208), (190, 176, 156), 'fur', .12); ft = m.mat((226, 160, 46)); red = m.mat((196, 36, 30))
    b = abs(sin(2 * pi * i / 8)) * .5; z = 6.2 + b; hd = np.array([4.2 + sin(4 * pi * i / 8) * .7, 0, z + 6.4])
    m.curve([(-4, 0, z + 1.4), (0, 0, z - .6), (3, 0, z + .8)], [2.8, 4.2, 3.2], ct); m.tube([(3, 0, z + 1), hd], [2.7, 1.9], ct)
    for k in (-1, 0, 1):
        m.tube([(-4, k, z + 2), (-7.6, k * 2, z + 5.6)], [1.6, .9], ct)
    for s in (1, -1):
        m.tube([(1.5, s * 3.2, z + .8), (-3.4, s * 3.7, z - .2)], [2.0, 1.0], ct)
        dx, dz = stride(i, 0 if s > 0 else pi, 2.6, 1.6)
        m.tube([(0, s * 1.6, z - 3), (dx, s * 1.6, .6 + dz)], [.7, .6], ft); m.tube([(dx, s * 1.6, .5 + dz), (dx + 2, s * 1.6, .4 + dz)], [.6, .5], ft)
    m.tube([hd + [1.5, 0, 0], hd + [3.6, 0, -.5]], [.9, .4], ft); m.ball(hd + [1.6, 0, -1.9], .9, red)
    for k in (-1.1, .2, 1.4):
        m.ball(hd + [k, 0, 2.1], .9, red)
    eyes(m, hd + [1, 0, .5], 1.5, .55)
    return m


def snake(i):
    """Slides along: the bends run down the body from head to tail."""
    m = Model(.98); ct = m.mat((88, 124, 50), (206, 192, 118), 'scale', .26, spots=(40, 58, 26)); tg = m.mat((206, 34, 40), glow=True)
    a = 2 * pi * i / 8; pts, rad = [], []
    for k in np.linspace(0, 1, 46):
        x = 15 - 38 * k; amp = 5.6 * min(1, k * 4 + .12) * (1 - .25 * k)
        rise = max(0, 1 - k * 6.5) ** 1.3 * 9
        pts.append((x + rise * .25, amp * sin(k * 11.5 - a), 2.5 * (1 - k) + .8 + rise)); rad.append(np.interp(k, [0, .07, .16, .5, 1], [2.9, 2.6, 3.2, 3.9, .6]))
    m.tube(pts, rad, ct)
    h = np.array(pts[0]); m.tube([h + [-.6, 0, .3], h + [2.6, 0, .2], h + [5.6, 0, -.8]], [3.0, 3.5, 2.0], ct)
    eyes(m, h + [3.4, 0, 1.9], 2.5, .75, (246, 206, 40), True)
    if i % 4 in (1, 2):
        m.tube([h + [6.5, 0, -1], h + [9.4, 0, -1.2]], [.45, .4], tg)
        for s in (1, -1):
            m.tube([h + [9.4, 0, -1.2], h + [11, s * 1.1, -1]], [.4, .35], tg)
    return m


def spider(i):
    m = Model(.62); ct = m.mat((74, 56, 40), (46, 34, 28), 'fur', .22, spots=(128, 92, 46)); lg = m.mat((60, 44, 32), None, 'fur', .2)
    z = 6.4 + abs(sin(2 * pi * i / 8)) * .5
    m.ball((-7.2, 0, z + 2), 6.4, ct); m.ball((-4, 0, z + 1.6), 5, ct); m.ball((1.6, 0, z), 3.8, ct)
    for s in (1, -1):
        for k, ang in enumerate((.55, 1.15, 1.85, 2.5)):
            dx, dz = stride(i, (k % 2) * pi + (0 if s > 0 else pi), 2.6, 2.2)
            c, q = cos(ang), sin(ang)
            a = np.array([1.2 + c * 2.6, s * q * 2.6, z]); kn = np.array([1 + c * 9.4 + dx * .5, s * (q * 8 + 1.4), z + 6 + dz * .5]); f = np.array([1 + c * 15 + dx, s * (q * 12.6 + 2), .6 + dz])
            m.tube([a, kn, f], [1.25, 1.0, .5], lg)
        m.tube([(4.4, s * 1.3, z - .6), (5.8, s * 1.1, z - 3)], [1.1, .5], m.mat((28, 20, 20), kind='metal'))
    eyes(m, (4.8, 0, z + 1.5), .95, .75, (226, 44, 30), True); eyes(m, (4.1, 0, z + 2.6), 2, .6, (226, 44, 30), True)
    return m


def bat(i):
    m = Model(.85); ct = m.mat((78, 56, 50), (122, 92, 78), 'fur', .18); wg = m.mat((70, 42, 42), (96, 56, 54), 'skin', .12); bn = m.mat((50, 32, 32))
    f = sin(2 * pi * i / 8 + .6); z = 19 - f * 1.5
    m.tube([(-3.4, 0, z - 1.5), (1.4, 0, z)], [2.0, 3.0], ct); h = np.array([4, 0, z + 2.2]); m.ball(h, 2.7, ct)
    for s in (1, -1):
        m.tube([h + [-.4, s * 1.5, 2], h + [-.6, s * 2.5, 5.2]], [1.2, .5], ct)
        a, e = np.array([1.6, s * 2, z + 1]), np.array([2.6, s * 9.4, z + 2.4 + f * 5.5]); t = np.array([-2, s * 18.5, z + 1 + f * 8.5])
        m.tube([a, e, t], [.9, .75, .5], bn)
        b0, b1, b2 = np.array([-4, s * 1.6, z - 2]), np.array([-7, s * 8.4, z - 1 + f * 4]), np.array([-5.6, s * 16, z - 1 + f * 7.5])
        m.sheet(a, e, b0, b1, .62, wg); m.sheet(e, t, b1, b2, .55, wg); m.tube([e, b1], [.6, .5], bn)
    eyes(m, h + [1.9, 0, .5], 1.15, .65, (240, 70, 40), True)
    return m


# ---- two legs --------------------------------------------------------------

def man(i, H=40, skin=(190, 140, 100), top=None, legs=None, feet=None, bulk=1., hunch=0, head=5.2, arms=None, belt=None,
        skirt=None, kind='skin', topkind='cloth', long_arm=0, robe=None, robekind='cloth', hands=None, legkind=None):
    """A walking figure. Returns the model and where its head, hands and shoulders are."""
    m = Model(); k = H / 40; b = bulk * k
    sk = m.mat(skin, kind=kind, amount=.12); tp = m.mat(top, kind=topkind, amount=.13) if top else sk
    lg = m.mat(legs, kind=legkind or 'cloth', amount=.12) if legs else sk; ft = m.mat(feet, kind='skin') if feet else lg
    ar = m.mat(arms, kind=topkind, amount=.12) if arms else (tp if top else sk); hd = m.mat(hands) if hands else sk
    a = 2 * pi * i / 8; bob = abs(sin(a)) * .7 * k
    hip, sh = 15.5 * k + bob, 27.5 * k + bob - hunch * .25; lean = hunch * .55
    for s in (1, -1):
        dx, dz = stride(i, 0 if s > 0 else pi, (2.2 if robe else 5.6) * k, (1 if robe else 3.2) * k)
        t, f = np.array([0, s * 2.7 * b, hip]), np.array([dx, s * 2.9 * b, 1.5 * k + dz]); kn = (t + f) / 2 + [1.3 * k + .25 * dz, 0, 0]
        m.tube([t, kn, f + [0, 0, 1.2 * k]], [2.9 * b, 2.2 * b, 1.7 * b], lg); m.tube([f + [-.6 * k, 0, 0], f + [2.9 * k, 0, -.3 * k]], [1.8 * b, 1.45 * b], ft)
    m.curve([(0, 0, hip), (lean * .4, 0, (hip + sh) / 2), (lean, 0, sh - 1.5 * k)], [3.9 * b, 3.9 * b, 4.5 * b], tp, 9)
    m.tube([(lean, 4.2 * b, sh - 1.4 * k), (lean, -4.2 * b, sh - 1.4 * k)], [2.7 * b, 2.7 * b], tp)
    if skirt:
        c = m.mat(skirt, kind='cloth', amount=.2)
        for q in np.linspace(0, 2 * pi, 15):
            m.tube([(cos(q) * 2.6 * b, sin(q) * 3.2 * b, hip + 1 * k), (cos(q) * 3.6 * b, sin(q) * 4.6 * b, hip - (5.6 + (sin(q * 5) * 1)) * k)], [1.7 * b, 1.1 * b], c)
    if robe:
        c = m.mat(robe, kind=robekind, amount=.16); sw = sin(a) * 1.4 * k
        for q in np.linspace(0, 2 * pi, 19):
            m.tube([(cos(q) * 2.2 * b + lean * .5, sin(q) * 3.2 * b, hip + 5 * k), (cos(q) * 4.4 * b + sw * sin(q), sin(q) * 5.6 * b, 2 * k)], [2.4 * b, 1.6 * b], c)
    if belt:
        c = m.mat(belt, kind='metal')
        for q in np.linspace(0, 2 * pi, 25):
            m.ball((cos(q) * 3.9 * b, sin(q) * 4.2 * b, hip + 1.8 * k), 1.0 * k, c)
    hand = []
    for s in (1, -1):
        dx = -stride(i, 0 if s > 0 else pi, 5 * k, 0)[0]
        p = np.array([lean, s * 6.2 * b, sh - 1.3 * k]); e = p + [dx * .35 - .8 * k, s * 1.3 * b, -(5.6 + long_arm * .5) * k]; w = e + [dx * .65 + 1.6 * k, -s * .3 * b, -(5 + long_arm * .5) * k]
        m.tube([p, e, w], [2.3 * b, 1.8 * b, 1.5 * b], ar); m.ball(w + [.2, 0, -1.2 * k], 1.9 * b, hd); hand.append(w + [0, 0, -1.2 * k])
    h = np.array([lean + 1.2 * k, 0, sh + (head * .95) * k]); m.tube([(lean, 0, sh), h], [2.1 * b, 2.1 * b], sk); m.ball(h, head * .84 * k, sk); m.ball(h + [.9 * k, 0, -1.6 * k], head * .66 * k, sk)
    return m, h, hand, np.array([lean, 0, sh]), sk, k


def face(m, h, k, col, r=.8, up=.6, out=3.6, apart=1.7, glow=True):
    eyes(m, h + [out * k, 0, up * k], apart * k, r * max(k, .9), col, glow)


def horns(m, h, k, col, pts, rads):
    c = m.mat(col, kind='skin')
    for s in (1, -1):
        m.tube([h + np.array([x, y * s, z]) * k for x, y, z in pts], [r * k for r in rads], c)


def skeleton(i):
    m = Model(); bn = m.mat((224, 214, 188), (168, 154, 128), 'skin', .12); dk = m.mat((26, 20, 20)); a = 2 * pi * i / 8; bob = abs(sin(a)) * .6; hip, sh = 16 + bob, 28 + bob
    m.tube([(0, 0, hip), (-.6, 0, 22), (0, 0, sh + 2)], [1.2, 1.1, 1.0], bn); m.tube([(0, 2.8, hip), (0, -2.8, hip)], [1.7, 1.7], bn); m.tube([(0, 5.6, sh), (0, -5.6, sh)], [1.1, 1.1], bn)
    for n, z in enumerate((26.4, 24.2, 22)):
        for s in (1, -1):
            m.curve([(-1.2, 0, z + bob), (.6, s * (4.5 - n * .5), z - .4 + bob), (3.2, s * .7, z - 1.2 + bob)], [.75, .75, .65], bn)
    m.tube([(3, 0, 26 + bob), (3, 0, 21 + bob)], [.8, .6], bn)
    for s in (1, -1):
        dx, dz = stride(i, 0 if s > 0 else pi, 5.4, 3); f = np.array([dx, s * 2.9, 1.1 + dz]); t = np.array([0, s * 2.7, hip]); kn = (t + f) / 2 + [1.4, 0, 0]
        m.tube([t, kn], [1.15, .95], bn); m.ball(kn, 1.4, bn); m.tube([kn, f], [.95, .85], bn); m.tube([f, f + [3, 0, -.3]], [1.1, .8], bn)
        p = np.array([0, s * 6, sh]); dx = -dx; e = p + [dx * .3 - .6, s * 1, -6]; w = e + [dx * .6 + 1.8, 0, -5.4]; m.ball(p, 1.6, bn); m.tube([p, e], [1.0, .85], bn); m.ball(e, 1.15, bn); m.tube([e, w], [.85, .75], bn); m.ball(w, 1.3, bn)
    h = np.array([.8, 0, sh + 6.2]); m.ball(h, 4.3, bn); m.tube([h + [1.4, 0, -2.8], h + [2.2, 0, -4]], [2.5, 2.1], bn)
    for s in (1, -1):
        m.ball(h + [3.3, s * 1.7, -.2], 1.25, dk)
    m.ball(h + [4, 0, -1.9], .7, dk); m.tube([h + [4, 1.3, -3.9], h + [4, -1.3, -3.9]], [.45, .45], dk); return m


def zombie(i):
    m, h, hd, sh, sk, k = man(i, 40, (122, 140, 104), (86, 74, 58), (66, 62, 70), (60, 48, 40), .96, 5, arms=(122, 140, 104), kind='skin')
    r = m.mat((126, 26, 24)); m.ball(h + [2.2, 2.4, 2.2], 1.5, r); m.ball((3.8, -1.4, 21), 1.8, r); m.ball((3.6, 2.6, 24), 1.3, r)
    m.tube([h + [-1, 0, 3.6], h + [-3.6, 0, 0]], [2.3, 1.9], m.mat((58, 50, 42), kind='fur', amount=.25)); face(m, h, k, (236, 226, 150), .8); return m


def wraith(i):
    m, h, hd, sh, sk, k = man(i, 42, (30, 26, 38), (44, 38, 58), None, None, 1, 4, head=4.6, robe=(44, 38, 58), hands=(176, 176, 166)); c = m.mat((52, 44, 68), kind='cloth', amount=.2)
    for q in np.linspace(.75, 2 * pi - .75, 13):
        m.tube([h + [cos(q) * 2.6 - .6, sin(q) * 3.4, 3.4], h + [cos(q) * 3.6 - 1, sin(q) * 4.7, -4.4]], [1.9, 1.7], c)
    m.ball(h + [-.6, 0, 3.2], 3.6, c); a = 2 * pi * i / 8
    for n, q in enumerate(np.linspace(0, 2 * pi, 11)):
        m.tube([(cos(q) * 4.2, sin(q) * 5.4, 5), (cos(q) * 5.4 - 1.6 + sin(a + n), sin(q) * 6.6, .6 + (n % 3))], [1.5, .5], c)
    face(m, h, k, (255, 60, 44), 1.0, .2, 4.0); return m


def air(i):
    """A whirl of wind with a pale figure in it."""
    m = Model(); a = 2 * pi * i / 8; c = [m.mat((126, 186, 222), (84, 142, 196), 'skin', .2), m.mat((206, 232, 242), (150, 200, 226), 'skin', .2)]
    for n in range(4):
        pts = [(cos(t * 9 + a + n * pi / 2) * (1.2 + t * 7.6), sin(t * 9 + a + n * pi / 2) * (1.2 + t * 7.6), 1 + t * 23) for t in np.linspace(0, 1, 34)]
        m.tube(pts, list(np.linspace(.7, 2.3, 34)), c[n % 2])
    b = m.mat((184, 220, 238), (116, 170, 214), 'cloth', .16); m.curve([(0, 0, 14), (0, 0, 24), (0, 0, 31)], [3, 5, 4.4], b); h = np.array([.8, 0, 38.5]); m.ball(h, 4.1, b)
    for n in range(3):
        m.tube([h + [-1, (n - 1) * 2, 2], h + [-6.5, (n - 1) * 3 + sin(a + n), 4 + sin(a + n)]], [2, .6], c[1])
    for s in (1, -1):
        m.tube([(0, s * 4.6, 30), (1.5, s * 10, 26 + sin(a + s) * 1.5), (5.5, s * 11, 23 + sin(a + s) * 2)], [2.5, 1.9, .9], b)
    face(m, h, 1, (30, 86, 170), .9, .2, 3.6); return m


def beholder(i):
    m = Model(); a = 2 * pi * i / 8; z = 22 + sin(a) * 1.4; ct = m.mat((158, 52, 44), (104, 32, 40), 'skin', .2, spots=(112, 30, 36)); m.ball((0, 0, z), 10.6, ct)
    w = m.mat((238, 230, 212), (190, 160, 150), 'skin', .05); m.ball((3.4, 0, z + 1.2), 8.4, w); ir = m.mat((86, 176, 60), kind='metal'); m.ball((9.2, 0, z + 1.2), 3.7, ir); m.ball((11.6, 0, z + 1.2), 1.9, m.mat((12, 10, 12), kind='metal'))
    m.tube([(7, 4.4, z - 6.4), (9, 0, z - 7.4), (7, -4.4, z - 6.4)], [1.1, 1.3, 1.1], m.mat((40, 10, 14))); t = m.mat((240, 232, 206))
    for y in (-3, -1, 1, 3):
        m.tube([(9, y, z - 6.3), (9.4, y, z - 8)], [.6, .25], t)
    for n, q in enumerate(np.linspace(-2.1, 2.1, 7)):
        p = np.array([-2 - abs(q), sin(q) * 7, z + 8]); e = p + [sin(a + n) * 1.2 + 1, sin(q) * 5, 6.6 - abs(q)]; m.tube([p, (p + e) / 2 + [-1, 0, 1], e], [1.3, 1, .9], ct); m.ball(e, 1.9, w); m.ball(e + [1.5, 0, .2], .9, m.mat((20, 14, 14), glow=True))
    for n in range(5):
        y = (n - 2) * 3; m.tube([(-1, y, z - 9), (-2 + sin(a + n) * 1.5, y * 1.1, z - 15 - n % 2 * 2)], [1.6, .5], ct)
    return m


def desert_troll(i):
    m, h, hd, sh, sk, k = man(i, 43, (206, 140, 76), None, None, None, 1.28, 4, 4.9, skirt=(92, 104, 46), long_arm=2); m.tube([h + [-2, 0, 3.4], h + [-5, 0, 0]], [2.0, 1.4], m.mat((74, 48, 30), kind='fur', amount=.25))
    m.ball(h + [4.2, 0, -.9], 1.4, sk); horns(m, h, k, (236, 226, 196), [(3.4, 1.5, -3), (4.2, 1.9, -.9)], [.7, .35]); face(m, h, k, (250, 224, 90)); return m


def devil_angel(i):
    m, h, hd, sh, sk, k = man(i, 42, (222, 194, 180), (58, 54, 66), (58, 54, 66), (34, 30, 36), .98, robe=None, belt=(196, 36, 34)); c = m.mat((178, 30, 28), kind='fur', amount=.2); m.ball(h + [-1, 0, 1.8], 4.6, c); m.tube([h + [-2.4, 0, 0], h + [-3.4, 0, -7]], [3.2, 1.8], c)
    w, f = m.mat((214, 212, 220), (150, 146, 166), 'fur', .2), sin(2 * pi * i / 8) * 1.6
    for s in (1, -1):
        e = sh + [-4, s * 10.5, 8 + f]; m.tube([sh + [-3, s * 2, -2], e], [1.8, 1.5], w)
        for n in range(6):
            q = n / 5; p = sh + [-3, s * 2, -2] + (e - (sh + [-3, s * 2, -2])) * (.25 + .75 * q); m.tube([p, p + [-2.4, s * (1 + q * 5), -(7 + 4 * q)]], [1.6, .7], w)
    face(m, h, k, (200, 24, 24)); return m


def gnome(i):
    m, h, hd, sh, sk, k = man(i, 25, (226, 172, 134), (62, 104, 52), (110, 76, 46), (60, 40, 28), 1.28, head=7.2, belt=(220, 180, 70)); r = m.mat((190, 34, 30), kind='cloth', amount=.14)
    m.tube([h + [-.4, 0, 2.6], h + [-1, 0, 6], h + [-3.6, sin(2 * pi * i / 8), 12]], [4.3, 2.9, .5], r); w = m.mat((232, 228, 218), kind='fur', amount=.18); m.tube([h + [2.6, 0, -2.4], h + [3, 0, -6.4]], [2.6, .9], w); m.ball(h + [4, 0, -.9], 1.15, sk); face(m, h, 1, (24, 20, 30), .6, .7, 3.5, 1.5, False); return m


def orc(i, shaman=False):
    gr = (104, 138, 62)
    if shaman:
        m, h, hd, sh, sk, k = man(i, 41, gr, (132, 44, 38), None, None, 1.08, 4, robe=(132, 44, 38), belt=(206, 180, 110)); c = m.mat((92, 84, 78), kind='fur', amount=.25)
        for q in np.linspace(.9, 2 * pi - .9, 11):
            m.tube([h + [cos(q) * 2.4 - .8, sin(q) * 3, 3.4], h + [cos(q) * 3.4 - 1.2, sin(q) * 4.4, -3.6]], [1.8, 1.8], c)
        w = m.mat((110, 72, 40)); p = hd[1]; m.tube([p * [1, 1, 0] + [1.5, 0, 1], p * [1, 1, 0] + [1.5, 0, 38]], [.9, .9], w); m.ball(p * [1, 1, 0] + [1.5, 0, 40], 2.5, m.mat((96, 232, 140), glow=True))
    else:
        m, h, hd, sh, sk, k = man(i, 42, gr, (104, 78, 50), (84, 62, 42), (58, 44, 34), 1.2, 3, arms=gr, belt=(168, 150, 110), topkind='skin'); st = m.mat((150, 154, 162), kind='metal')
        for s in (1, -1):
            m.ball(sh + [0, s * 7, .2], 3.4, st)
        p = hd[1] + [1, 0, 0]; m.tube([p + [-3, 0, -2], p + [9, 0, 7]], [.8, .8], m.mat((96, 64, 38))); q = p + [8, 0, 6]; m.sheet(q + [-1.6, 0, 2.6], q + [3.4, 0, 6], q + [2.6, 0, -2.4], q + [7, 0, 0], .7, st)
    m.ball(h + [3.2, 0, -1.7], 2.5, sk); horns(m, h, k, (238, 230, 204), [(4.6, 1.5, -3), (5.2, 1.9, -.6)], [.75, .35])
    for s in (1, -1):
        m.tube([h + [0, s * 3.6, .6], h + [-1.6, s * 7.2, 2.4]], [1.5, .45], sk)
    face(m, h, k, (250, 200, 50), .8, 1.2); return m


def shaman(i):
    return orc(i, True)


def follower(i):
    m, h, hd, sh, sk, k = man(i, 42, (214, 180, 148), (70, 44, 116), None, None, 1, 1, robe=(70, 44, 116), belt=(214, 180, 70)); c = m.mat((58, 34, 100), kind='cloth', amount=.16)
    for q in np.linspace(.85, 2 * pi - .85, 13):
        m.tube([h + [cos(q) * 2.4 - .6, sin(q) * 3.3, 3.4], h + [cos(q) * 3.6 - .8, sin(q) * 4.9, -4.4]], [1.9, 1.9], c)
    m.ball(h + [-.8, 0, 3], 3.7, c); m.ball((4.8, 0, 23), 1.3, m.mat((248, 212, 80), kind='metal')); face(m, h, k, (60, 30, 90), .7, .4, 3.8, 1.6, False); return m


def yeti(i):
    m, h, hd, sh, sk, k = man(i, 118, (206, 220, 228), None, None, None, 1.42, 16, 5.0, kind='fur', long_arm=3.5, hands=(118, 128, 146)); f = m.mat((112, 124, 146), kind='skin'); m.ball(h + np.array([2.2, 0, -.6]) * k, 3.1 * k, f)
    m.ball(h + np.array([3.6, 0, -2.2]) * k, 2.1 * k, f); m.tube([h + np.array([5.3, 1.3, -2.6]) * k, h + np.array([5.3, -1.3, -2.6]) * k], .5 * k, m.mat((52, 24, 34)))
    horns(m, h, k, (236, 232, 216), [(5.4, 1, -3), (5.7, 1.1, -1.7)], [.4, .15]); horns(m, h, k, (92, 84, 84), [(0, 3, 3), (.4, 5.6, 4.6), (1.4, 5.8, 7)], [1, .8, .2]); face(m, h, k, (96, 206, 250), .55, .5, 4.9, 1.4); return m


def troll(i):
    m, h, hd, sh, sk, k = man(i, 46, (112, 158, 70), None, None, None, 1.05, 8, 4.7, skirt=(120, 84, 46), long_arm=3); c = m.mat((196, 120, 36), kind='fur', amount=.25); m.tube([h + [2, 0, 4.4], h + [-3.6, 0, 3.4], h + [-5.4, 0, -2]], [1.6, 2.3, 1.2], c)
    m.tube([h + [3.6, 0, -.2], h + [7.4, 0, -2]], [1.4, 1.1], sk)
    for s in (1, -1):
        m.tube([h + [0, s * 3.4, .4], h + [-2, s * 8, 2]], [1.5, .4], sk)
    face(m, h, k, (250, 226, 80), .8, 1, 3.6, 1.8); return m


def demon(i):
    m, h, hd, sh, sk, k = man(i, 45, (178, 40, 32), None, (52, 40, 44), (36, 28, 30), 1.34, 4, 4.9, belt=(206, 168, 70), hands=(112, 22, 22), legkind='fur'); horns(m, h, k, (70, 58, 50), [(1, 2.6, 2.4), (1, 6, 4), (2.4, 7, 8.4)], [1.6, 1.2, .3])
    w, b, f = m.mat((112, 24, 28), (80, 16, 24), 'skin', .15), m.mat((74, 18, 20)), sin(2 * pi * i / 8) * 1.8
    for s in (1, -1):
        a = sh + [-3.6, s * 2, -1]; e = sh + [-6, s * 10, 11 + f]; t = sh + [-7, s * 17, 2 + f]; m.tube([a, e, t], [1.3, 1, .6], b); m.sheet(a, e, a + [-1, s * 1, -11], sh + [-6, s * 8.5, -9], .7, w); m.sheet(e, t, sh + [-6, s * 8.5, -9], sh + [-7, s * 14.5, -8], .6, w)
    horns(m, h, k, (240, 232, 210), [(4, 1.3, -2.4), (4.6, 1.4, -4)], [.6, .25]); face(m, h, k, (255, 222, 60), .85, .6, 3.8); return m


def gnoll(i, coat=(154, 116, 72), dark=(84, 58, 40), H=42, top=(98, 70, 44), skirt=(104, 34, 30), ears=5, bulk=1.06, mz=(70, 50, 40)):
    m, h, hd, sh, sk, k = man(i, H, coat, top, None, None, bulk, 6, 4.8, arms=coat, skirt=skirt, kind='fur', topkind='fur', long_arm=1.5, hands=dark); d = m.mat(dark, kind='fur', amount=.25); z = m.mat(mz, kind='fur', amount=.2)
    m.tube([h + [2.4, 0, -.8], h + [7.8, 0, -2.2]], [2.7, 1.5], sk); m.ball(h + [9, 0, -1.9], 1.1, m.mat((22, 18, 20), kind='metal')); m.tube([h + [1, 0, 4.2], h + [-3.6, 0, 2], sh + [-3.6, 0, -4]], [1.2, 2.2, 1.8], d); m.tube([h + [4, 0, -3], h + [7.4, 0, -3.7]], [1.5, .9], z)
    for s in (1, -1):
        m.tube([h + [-.6, s * 2.7, 3], h + [-1.2, s * 3.9, 3 + ears]], [1.7, .4], sk)
    horns(m, h, k, (242, 236, 214), [(7, 1, -2.8), (7.2, 1, -4.3)], [.5, .2]); face(m, h, k, (250, 206, 60), .85, 1.4, 3.7, 1.9); return m, h, sh


def gnoll_(i):
    return gnoll(i)[0]


def werewolf(i):
    m, h, sh = gnoll(i, (122, 120, 126), (66, 64, 74), 45, (134, 132, 138), (70, 52, 44), 5.6, 1.2, (86, 82, 88)); t = m.mat((96, 94, 102), kind='fur', amount=.25); s = sin(2 * pi * i / 8) * 2; m.curve([(-3, 0, 17), (-9, s, 16), (-13, s * 2, 11)], [1.6, 2.7, .8], t); return m


def mummy(i):
    m, h, hd, sh, sk, k = man(i, 41, (206, 194, 160), None, None, None, 1.06, 3, kind='wrap'); w = m.mat((214, 202, 168), kind='wrap', amount=.14); s = sin(2 * pi * i / 8) * 1.5
    m.tube([hd[0], hd[0] + [-2 + s, .6, -6]], [.9, .6], w); m.tube([hd[1], hd[1] + [-1 - s, -.6, -4.4]], [.9, .6], w); m.tube([h + [-3, 1, 0], h + [-7 + s, 2, -5]], [1, .6], w)
    d = m.mat((34, 26, 22)); m.tube([h + [3.5, 2.2, .6], h + [4.2, -2.2, .6]], 1.25, d); face(m, h, k, (255, 170, 50), .75, .6, 4.7); return m


def cyclops(i, H=112, bulk=1.34):
    m, h, hd, sh, sk, k = man(i, H, (98, 134, 72), None, None, None, bulk, 3 * H / 40, 5.4, skirt=(112, 72, 42), long_arm=2); w = m.mat((240, 234, 214), kind='metal'); m.ball(h + np.array([3.5, 0, 1.2]) * k, 1.9 * k, w)
    m.ball(h + np.array([4.9, 0, 1.2]) * k, .95 * k, m.mat((190, 40, 28), kind='metal')); m.ball(h + np.array([5.5, 0, 1.2]) * k, .5 * k, m.mat((14, 10, 12), glow=True)); m.tube([h + np.array([3.6, 2.2, 3.3]) * k, h + np.array([4.5, 0, 3]) * k, h + np.array([3.6, -2.2, 3.3]) * k], .7 * k, sk)
    m.tube([h + np.array([4.3, 1.5, -2.7]) * k, h + np.array([4.3, -1.5, -2.7]) * k], .5 * k, m.mat((58, 26, 26))); horns(m, h, k, (238, 230, 204), [(4.4, 1.3, -3), (4.8, 1.4, -1.6)], [.45, .2]); horns(m, h, k, (196, 178, 140), [(1, 0, 4), (1.6, 0, 7)], [1.1, .25])
    for s in (1, -1):
        m.tube([h + np.array([0, s * 4, .2]) * k, h + np.array([-1, s * 6.6, 1.4]) * k], [1.5 * k, .6 * k], sk)
    c = m.mat((116, 78, 46), kind='fur', amount=.2); p = hd[1]; m.tube([p + np.array([-1, 0, -1]) * k, p + np.array([8, 0, 6]) * k], [1.0 * k, 2.1 * k], c); return m


def whelp(i):
    return cyclops(i, 40, 1.12)


def minotaur(i):
    m, h, hd, sh, sk, k = man(i, 45, (150, 96, 58), None, (84, 52, 36), (40, 32, 30), 1.36, 5, 4.9, skirt=(132, 40, 34), belt=(200, 166, 84), kind='fur', legkind='fur'); d = m.mat((74, 46, 32), kind='fur', amount=.25); m.ball(h + [-.6, 0, 1], 4.5, d); m.tube([h + [2.4, 0, -.8], h + [6.4, 0, -2.8]], [3.0, 2.2], sk)
    m.ball(h + [7.6, 0, -3.1], 1.9, m.mat((190, 146, 122))); m.ball(h + [9.2, 0, -4.2], .8, m.mat((240, 204, 80), kind='metal')); horns(m, h, k, (232, 222, 196), [(0, 3, 2.2), (.6, 7.4, 2.8), (2, 8.8, 7)], [1.5, 1.15, .25])
    for s in (1, -1):
        m.tube([h + [-.6, s * 3.4, .4], h + [-1.4, s * 6.4, -.6]], [1.2, .5], sk)
    face(m, h, k, (240, 60, 40), .8, 1, 4); return m


def serpent_man(i):
    m, h, hd, sh, sk, k = man(i, 42, (92, 150, 68), (186, 96, 40), None, None, 1.02, 2, 4.8, arms=(92, 150, 68), kind='scale', topkind='scale', belt=(216, 184, 76)); m.balls = [b for b in m.balls if not (b[2] < 15 and abs(b[1]) > .5 and b[4] in (sk,))]
    a = 2 * pi * i / 8; c = m.mat((84, 142, 60), (206, 200, 112), 'scale', .15); m.tube([(0, 0, 17), (1, 0, 9), (0, 0, 3.6)], [4.4, 4.3, 3.9], c); pts = [(-t * 23, sin(t * 7 - a) * 5.5 * min(1, t * 3), 3.4 * (1 - t) + .6) for t in np.linspace(0, 1, 24)]; m.tube(pts, list(np.linspace(3.9, .5, 24)), c)
    m.tube([h + [2, 0, -.6], h + [6, 0, -1.6]], [2.9, 1.8], sk)
    for s in (1, -1):
        m.sheet(h + [-1, s * 2.6, 3], h + [-2, s * 6.4, 1], sh + [0, s * 2.4, 0], sh + [-1, s * 5.6, 0], .9, c)
    face(m, h, k, (252, 214, 50), .85, 1, 3.8, 2); return m


def dragon(i):
    m = Model(); a = 2 * pi * i / 8; f = sin(a); ct = m.mat((158, 30, 24), (206, 140, 74), 'scale', .15, spots=(134, 24, 22)); wg = m.mat((176, 58, 34), (120, 30, 26), 'skin', .2); bn = m.mat((120, 22, 20)); hn = m.mat((226, 212, 176))
    z = 46 + abs(f) * 1.2; m.curve([(-26, 0, z - 4), (-4, 0, z - 2), (18, 0, z + 4)], [15, 19, 15], ct, 15)
    for s in (1, -1):
        for x, off in ((17, 0 if s > 0 else pi), (-24, pi if s > 0 else 0)):
            dx, dz = stride(i, off, 11, 7); t = np.array([x, s * 12, z - 6]); g = np.array([x + 2 + dx, s * 16, 4 + dz]); kn = (t + g) / 2 + [-6 if x < 0 else 5, s * 3, 2]
            m.tube([t, kn, g], [10.5 if x < 0 else 8.5, 6.2, 4.6], ct)
            for y in (-3.4, 0, 3.4):
                m.tube([g + [1, y, -.6], g + [7.5, y * 1.5, -2]], [2.6, 1.9], ct); m.tube([g + [8, y * 1.5, -2], g + [11.5, y * 1.6, -3.2]], [1.5, .4], hn)
    tl = [(-30 - t * 54, sin(t * 4.4 - a) * 13 * t, z - 8 - t * 34 + t * t * 14) for t in np.linspace(0, 1, 16)]; m.tube(tl, list(np.linspace(13, 1.6, 16)), ct); e = np.array(tl[-1])
    m.sheet(e + [3, 0, 7], e + [-9, 0, 3], e + [2, 0, -3], e + [-12, 0, -1], 1.3, bn)
    n = np.array([48, 0, z + 42 + f]); nk = [(20, 0, z + 6), (38, 0, z + 14), (35, 0, z + 34), tuple(n)]; m.curve(nk, [13, 10, 7.5, 7], ct, 17); m.tube([n, n + [11, 0, -1.6], n + [25, 0, -6]], [8.4, 7, 4.4], ct); m.tube([n + [5, 0, -6], n + [20, 0, -12.5]], [4, 2.6], ct)
    m.tube([n + [9, 0, -7.6], n + [22, 0, -9.8]], [2.4, 1.4], m.mat((70, 12, 14)))
    for s in (1, -1):
        for x in (12, 16, 20, 24):
            m.tube([n + [x, s * 3.1, -7.2 - (x - 12) * .2], n + [x, s * 3.1, -10.6 - (x - 12) * .2]], [1, .3], hn)
        m.tube([n + [-2, s * 4.6, 5], n + [-12, s * 7, 12], n + [-21, s * 7, 13]], [3, 2.2, .5], hn); m.tube([n + [0, s * 7, -1], n + [-9, s * 12, -1]], [2.2, .5], ct); m.ball(n + [25.6, s * 2, -3.6], 1.3, bn)
        sh = np.array([10, s * 9, z + 13]); e = np.array([2, s * 33, z + 46 + f * 9]); t = np.array([-18, s * 74, z + 36 + f * 22]); m.tube([sh, e, t], [4.6, 3.4, 1.4], bn); m.tube([e, e + [5, 0, 7]], [2, .4], hn)
        b0, b1, b2, b3 = (-22, s * 10, z + 8), (-40, s * 27, z + 8 + f * 5), (-44, s * 48, z + 10 + f * 12), t; m.sheet(sh, e, b0, b1, 1.15, wg); m.sheet(e, e, b1, b2, 1.15, wg); m.sheet(e, t, b2, b3, 1.15, wg)
        for q in (b1, b2):
            m.tube([e, q], [2, .9], bn)
    for x in np.linspace(0, 1, 9):
        p = np.array([18 - x * 46, 0, z + 18 - x * 5 + (1 if x < .5 else 0)]); m.tube([p, p + [-3.6, 0, 7.5 - x * 2]], [2.6, .4], hn)
    for x in (.25, .45, .65, .85):
        p = np.array(tl[int(x * 15)]); m.tube([p + [0, 0, 11 * (1 - x)], p + [-3, 0, 6 + 11 * (1 - x)]], [2, .3], hn)
    eyes(m, n + [9.5, 0, 3.6], 6, 1.7, (255, 214, 50), True); return m


# body: (model, sheet cell width, height)
ALL = {3: (werewolf, 52, 64), 4: (serpent_man, 64, 60), 26: (skeleton, 40, 58), 27: (zombie, 40, 58), 28: (air, 44, 60), 29: (beholder, 44, 60), 30: (desert_troll, 46, 62),
       31: (devil_angel, 54, 64), 32: (bat, 52, 50), 33: (snake, 62, 50), 34: (spider, 52, 40), 35: (gnome, 36, 48), 40: (deer, 56, 56), 41: (sheep, 48, 40), 42: (cow, 64, 48), 43: (pig, 46, 34),
       44: (chicken, 28, 28), 45: (camel, 78, 72), 46: (horse, 78, 66), 47: (shaman, 48, 64), 48: (follower, 40, 62), 49: (orc, 54, 62), 50: (yeti, 186, 260, 1.5), 51: (troll, 50, 64), 52: (demon, 64, 72),
       53: (wraith, 44, 62), 54: (gnoll_, 48, 62), 55: (mummy, 44, 60), 56: (whelp, 46, 60), 57: (cyclops, 186, 256, 1.5), 58: (bear, 74, 56), 59: (polar, 74, 56), 60: (minotaur, 52, 66), 61: (dragon, 264, 264, 1.27)}
LIFT = {32: 9, 29: 3, 28: 1, 53: 1}      # these float above the ground


def render(job):
    body, step = job
    fn, w, h, *grow = ALL[body]; m = fn(step)
    if grow:
        m.balls = [tuple(v * grow[0] for v in b[:4]) + (b[4],) for b in m.balls]
    big = max(w, h) + 40                 # room to work in; cropped to the cell below
    return body, step, [m.draw(k, big if big % 2 == 0 else big + 1, 2 * big) for k in range(4)]


def main():
    want = [int(a) for a in sys.argv[1:]] or list(ALL)
    got = {}
    with Pool(max(1, (os.cpu_count() or 4) // 2)) as pool:
        for body, step, ims in pool.imap_unordered(render, [(b, s) for b in want for s in range(8)]):
            got[body, step] = ims
    gp, bp = BASE + 'data/grh_data.json', BASE + 'data/bodies.json'
    G, B = json.load(open(gp)), json.load(open(bp))
    for body in want:
        w, h = ALL[body][1:3]; sheet = np.zeros((h * 4, w * 8, 4), np.uint8); cut = 0
        for k in range(4):
            low = [np.nonzero(got[body, s][k][..., 3].any(1))[0][-1] for s in range(8)]
            foot = max(low) + LIFT.get(body, 0) + 1                  # the lowest step goes on the bottom line
            for s in range(8):
                im = got[body, s][k]; x0 = (im.shape[1] - w) // 2
                full = im[..., 3].any(); part = im[foot - h + 1:foot + 1, x0:x0 + w]; cut += int((im[..., 3] > 0).sum() - (part[..., 3] > 0).sum())
                sheet[k * h:k * h + part.shape[0], s * w:s * w + w] = part
        num = FILE0 + body
        flat = Image.fromarray(sheet); flat.save(f'{BASE}assets/graphics/grh{num}.png', optimize=True)
        for k in range(4):
            ids = [GRH0 + body * 40 + k * 8 + s for s in range(8)]
            for s, g in enumerate(ids):
                G['entries'][str(g)] = dict(num_frames=1, frames=[g], speed=0, file_num=num, sx=s * w, sy=k * h, pixel_width=w, pixel_height=h)
            e = G['entries'][str(B['entries'][str(body)]['walk'][k])]
            e.update(num_frames=8, frames=ids, file_num=num, sx=0, sy=k * h, pixel_width=w, pixel_height=h)
        B['entries'][str(body)]['own_head'] = True
        print(body, ALL[body][0].__name__, f'{w}x{h}', 'pixels cut off:', cut)
    G['count'] = len(G['entries']) if 'count' in G else None
    if '--dry' not in sys.argv:
        json.dump(G, open(gp, 'w', newline='\n'), separators=(',', ':')); json.dump(B, open(bp, 'w', newline='\r\n'), indent=2)


if __name__ == '__main__':
    main()
