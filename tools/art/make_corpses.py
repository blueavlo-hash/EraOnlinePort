"""Lay the creatures of make_creatures.py down dead, one picture each, in the file
and at the grh the corpse object already uses. (People are laid down by the
client, from what they wore.)

  python make_corpses.py            all
  python make_corpses.py 201 239    only these objects
"""
import json, os, sys
from multiprocessing import Pool
import numpy as np
from PIL import Image
from scipy.ndimage import gaussian_filter
import make_creatures as C

SIDE, BACK, OVER, HEAP = range(4)        # on its side; on its back; turned over; fallen in
# object: (creature, how it lies)
DEAD = {1: (C.wraith, HEAP), 196: (C.beholder, SIDE), 197: (C.desert_troll, BACK), 198: (C.devil_angel, BACK), 199: (C.follower, BACK), 200: (C.bat, OVER), 201: (C.snake, OVER), 202: (C.gnome, BACK),
        203: (C.shaman, BACK), 204: (C.orc, BACK), 205: (C.skeleton, BACK), 206: (C.spider, OVER), 207: (C.troll, BACK), 208: (C.yeti, BACK), 209: (C.zombie, BACK), 210: (C.werewolf, BACK),
        211: (C.serpent_man, BACK), 235: (C.horse, SIDE), 236: (C.cow, SIDE), 237: (C.pig, SIDE), 238: (C.sheep, SIDE), 239: (C.chicken, SIDE), 240: (C.camel, SIDE), 241: (C.deer, SIDE),
        263: (C.demon, BACK), 264: (C.gnoll_, BACK), 265: (C.mummy, BACK), 266: (C.whelp, BACK), 267: (C.cyclops, BACK), 293: (C.bear, SIDE), 294: (C.polar, SIDE), 295: (C.minotaur, BACK), 296: (C.dragon, SIDE)}


def lay(m, how):
    b = np.array(m.balls, float); x, y, z = b[:, 0].copy(), b[:, 1].copy(), b[:, 2].copy(); mid = (z.max() + z.min()) / 2
    if how == SIDE:                      
        q = 2.25; h = z - mid            # rolled over, legs up and out towards us
        b[:, 1], b[:, 2] = h * np.sin(q) - y * np.cos(q), h * np.cos(q) * .9 + y * np.sin(q) * .8
        turn = .22; b[:, 0], b[:, 1] = b[:, 0] * np.cos(turn) + b[:, 1] * np.sin(turn), b[:, 1] * np.cos(turn) - b[:, 0] * np.sin(turn)
    elif how == BACK:                    # full length, head to the right
        b[:, 0], b[:, 1], b[:, 2] = (z - mid), y, x * .8
    elif how == OVER:
        b[:, 1], b[:, 2] = -y, -z
    else:
        b[:, 0], b[:, 1], b[:, 2] = x * 1.5, y * 1.5, z * .16
    b[:, 2] -= (b[:, 2] - b[:, 3]).min()
    m.balls = [tuple(r[:4]) + (int(r[4]),) for r in b]
    m.pitch = .85                        # seen from higher up: a lying body shows its length
    return m


def make(obj):
    fn, how = DEAD[obj]; m = lay(fn(1), how); grow = 1.27 if obj == 296 else 1.5 if obj in (208, 267) else 1
    if grow > 1: m.balls = [tuple(v * grow for v in b[:4]) + (b[4],) for b in m.balls]
    b = np.array(m.balls); r = int(max(np.abs(b[:, 0]).max(), np.abs(b[:, 1]).max(), b[:, 2].max()) + b[:, 3].max() + 8) * 2
    a = m.draw(1, r, r * 2).astype(float); on = a[..., 3] > 0
    a[on, :3] = (a[on, :3] * .72 + a[on, :3].mean(1, keepdims=True) * .28) * .92       # the life has gone out of it
    ys, xs = np.nonzero(on); pad = 4; y0, y1, x0, x1 = max(ys.min() - pad, 0), ys.max() + pad + 1, max(xs.min() - pad, 0), xs.max() + pad + 1
    a = a[y0:y1, x0:x1]; on = on[y0:y1, x0:x1]
    if obj not in (1, 205, 265):                                                       # a dark patch on the ground
        h, w = on.shape; yy, xx = np.mgrid[0:h, 0:w]; n = gaussian_filter(np.random.default_rng(obj).standard_normal((h, w)), 2.2); n /= n.std()
        pool = np.hypot((xx - w * .56) / (w * .36), (yy - h * .68) / (h * .30)) + n * .10 < 1; k = pool & ~on
        a[k] = (74, 16, 14, 255); rim = k & ~np.roll(pool, 1, 0); a[rim] = (104, 26, 20, 255)
    low = (a[..., 3] > 0) & (a[..., :3].max(-1) < 9); a[low, :3] = 9
    return obj, a.clip(0, 255).astype(np.uint8)


def main():
    want = [int(a) for a in sys.argv[1:]] or list(DEAD)
    O = json.load(open(C.BASE + 'data/objects.json', encoding='utf8'))['entries']; gp = C.BASE + 'data/grh_data.json'; G = json.load(open(gp))
    with Pool(max(1, (os.cpu_count() or 4) // 2)) as pool:
        for obj, a in pool.imap_unordered(make, want):
            e = G['entries'][str(O[str(obj)]['grh_index'])]
            num = 4600 if obj == 1 else e['file_num']                                  # the old file of 1 is used for other things
            e.update(file_num=num, sx=0, sy=0, pixel_width=a.shape[1], pixel_height=a.shape[0])
            Image.fromarray(a).save(f"{C.BASE}assets/graphics/grh{num}.png", optimize=True); print(obj, O[str(obj)]['name'], a.shape[1], a.shape[0])
    json.dump(G, open(gp, 'w', newline='\n'), separators=(',', ':'))


if __name__ == '__main__':
    main()
