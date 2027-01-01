"""Pre-render the wooden watchtower of the forts and outposts (grh 212, sheet 389)."""
import json
from math import cos, pi, sin
import numpy as np
from PIL import Image
from make_creatures import BASE, Model

W, H = 121, 257


def tower():
    m = Model(.36); log, old, plank, dark, roof, rope = (m.mat(c, amount=.16) for c in ((136, 92, 54), (112, 74, 44), (164, 116, 70), (70, 46, 30), (150, 118, 62), (190, 158, 104)))
    R, T = 31, 112                                            # half width at the foot, height of the floor
    at = lambda z: R - 6 * min(z, T) / T
    for a in (-1, 1):
        for b in (-1, 1):
            m.tube([(a * R, b * R, 0), (a * at(T), b * at(T), T)], [4.6, 4.0], log); m.tube([(a * at(T), b * at(T), T), (a * at(T), b * at(T), T + 46)], [3.2, 2.8], old)
    for z0, z1 in ((8, 56), (58, 106)):                       # braces
        for s in (-1, 1):
            m.tube([(R, -s * at(z0), z0), (at(z1), s * at(z1), z1)], 2.3, old); m.tube([(s * at(z0), R, z0), (s * at(z1), -at(z1), z1)], 2.0, old); m.tube([(-R + 3, -s * at(z0), z0), (-at(z1), s * at(z1), z1)], 1.9, dark)
        for s in (-1, 1): m.tube([(at(z1), -at(z1), z1), (at(z1), at(z1), z1)], 2.6, log); m.tube([(-at(z1), s * at(z1), z1), (at(z1), s * at(z1), z1)], 2.3, log)
    e = at(T) + 7
    for y in np.arange(-e, e + .1, 4): m.tube([(-e, y, T), (e, y, T)], 2.3, plank if int(y / 4) % 2 else log)
    for s in (-1, 1):
        for y in np.arange(-e, e + .1, 4.6): m.tube([(s * e, y, T), (s * e, y, T + 17 + (int(y * 3) % 3))], 2.4, plank if s > 0 else dark); m.tube([(y, s * e, T), (y, s * e, T + 17)], 2.3, log)
        m.tube([(e + 1.6, -e, T + 11), (e + 1.6, e, T + 11)], 1.3, old)
    for k in range(13):                                       # a ladder up the front
        z = 4 + k * 8.6; x = at(z) + 4; m.tube([(x, 5, z), (x, 17, z)], 1.2, plank)
    for y in (5, 17): m.tube([(R + 5, y, 0), (at(T) + 5, y, T + 6)], 1.5, old)
    top = T + 46
    for s in (-1, 1):                                         # thatch
        for k in np.linspace(0, 1, 24):
            x = s * (e + 7) * (1 - k); m.tube([(x, -e - 6, top + 30 * k), (x, e + 6, top + 30 * k)], 2.7 if int(k * 24) % 4 else 3.3, roof)
    m.tube([(0, -e - 8, top + 32), (0, e + 8, top + 32)], 2.8, dark)
    for z in (T - 4, 56): m.tube([(at(z) + 3, -at(z), z), (at(z) + 3, -at(z) + 1, z + 5)], 4.4, rope)
    return m.draw(2, W + 79, 2 * H + 126)


if __name__ == '__main__':
    im = tower(); ys, xs = np.nonzero(im[..., 3]); print('from', xs.min(), xs.max(), ys.min(), ys.max())
    out = np.zeros((H, W, 4), np.uint8); cx = im.shape[1] // 2; part = im[max(0, ys.max() - H + 1):ys.max() + 1, cx - W // 2:cx - W // 2 + W]; out[H - part.shape[0]:] = part
    Image.fromarray(out).save(BASE + 'assets/graphics/grh389.png', optimize=True)
