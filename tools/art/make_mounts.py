"""Pre-render the animals people ride, saddled and with the rider's legs.

Two sheets per mount: "under" is the whole animal, drawn first; "over" has a hole
where the rider sits in front of it, drawn last. The rider's own outfit, head,
shield and weapon go between them, so everybody keeps their looks. Writes the
pictures, grh_data.json and the "ride" part of data/pets.json.
"""
import json
from math import cos, sin
from multiprocessing import Pool
import numpy as np
from PIL import Image
from make_creatures import BASE, PITCH, bear, camel, horse, polar
from make_people import FOOT, Person

W, H, LOW = 100, 112, 14                 # the cell, and the rows below the ground point
FILE0, GRH0 = 4700, 29000
LEATHER, DARK, BRASS = (122, 70, 36), (74, 44, 26), (214, 172, 70)
# species: (model, where the rider sits: forward, height, half width of the back there, colour of the cloth)
MOUNTS = {518: (horse, -2, 29.4, 7.0, (54, 84, 132)), 517: (camel, 0, 31.5, 7.0, (150, 44, 38)),
          531: (bear, -2, 25.2, 9.6, (60, 96, 58)), 532: (polar, -2, 25.2, 9.6, (46, 74, 128))}


def saddle(m, sp, step):
    fn, sx, top, wide, cloth = MOUNTS[sp]
    bob = abs(sin(2 * np.pi * step / 8)) * .5; top += bob
    c, l, d, b = m.mat(cloth, kind='cloth', amount=.1), m.mat(LEATHER), m.mat(DARK), m.mat(BRASS, kind='metal')
    for k, (r, drop, mt, half) in enumerate(((.9, 1.0, c, 8), (1.3, .55, l, 5.2))):     # the cloth, and the saddle on it
        for x in np.arange(-half, half + .1, .8):
            pts = [(sx + x, s * (wide + .5 + k * .3) * sin(a), top - 7.6 + (7.6 + k * .9) * cos(a)) for s in (1,) for a in np.linspace(-1.75, 1.75, 15) * (1 if k == 0 else drop + .25)]
            m.tube(pts, r, mt)
            if k == 0:
                for q in (pts[0], pts[-1]): m.ball(q, .8, b)
    m.tube([(sx + 5, 0, top + 1.4), (sx + 6.2, 0, top + 4.2)], [1.5, 1.1], d)
    m.tube([(sx - 5.4, -3, top + 1.6), (sx - 6.4, 0, top + 4), (sx - 5.4, 3, top + 1.6)], 1.3, d)
    # the rider's legs, bent at the knee, boots in the stirrups
    t, bt = m.mat((92, 74, 58), kind='cloth'), m.mat((58, 40, 30))
    for s in (1, -1):
        hip, kn, ft = np.array([sx, s * 3.4, top + 1.8]), np.array([sx + 6.4, s * (wide + 1.6), top - 4.4]), np.array([sx + 2.8, s * (wide + 2.4), top - 13])
        m.tube([hip, kn, ft + [0, 0, 1]], [3.0, 2.5, 1.9], t); m.tube([ft + (kn - ft) * .55, ft], [2.4, 1.9], bt); m.tube([ft, ft + [3, 0, -.4]], [1.8, 1.5], bt)
        m.tube([ft + [1, s * .6, -1.8], ft + [1, -s * 1.4, -1.8]], .8, b)
    return sx, top


def rein(m, sp, sx, top):
    at = {518: (21.5, 3.0, 37.5), 517: (30, 3.0, 47), 531: (29, 3, 17.6), 532: (29, 3, 17.6)}[sp]; d = m.mat(DARK)
    for s in (1, -1):
        m.tube([(at[0], s * at[1], at[2]), ((at[0] + sx + 4) / 2, s * (at[1] + 1.4), (at[2] + top + 5) / 2 - 2.4), (sx + 4, s * 1.5, top + 6)], .55, d)


def render(job):
    sp, step = job; out = []
    for hole in (False, True):
        m = MOUNTS[sp][0](step); sx, top = saddle(m, sp, step); rein(m, sp, sx, top)
        if hole:                                                                    # a slightly stout standard figure
            p = Person(0); p.torso((9, 9, 9), grow=.5, low=16.4); p.sleeves((9, 9, 9), r=2.1); p.ball((.3, 0, 33.8), 6.4, p.mat((9, 9, 9)))
            h = m.mat((9, 9, 9), kind='hide'); up = top + 1.2 - 15.4
            m.balls += [(x + sx, y, z + up, r, h) for x, y, z, r, _ in p.balls]
        row = []
        for k in range(4):
            im = m.draw(k, W + 24, 2 * H + 32); g = int((2 * H + 32) * .75); part = im[g + LOW - H:g + LOW, 12:12 + W]
            row.append((part, int((im[..., 3] > 0).sum() - (part[..., 3] > 0).sum())))
        out.append(row)
    return job, out


def seat(sp):
    """How far to move the rider on the screen for each heading, in pixels."""
    _, sx, top, _, _ = MOUNTS[sp]; up = (top + 1.2 - 15.4) * cos(PITCH); tw = .20
    f, s = sx, sx * sin(PITCH)
    return [[0, round(-up - s)], [round(f * cos(tw)), round(-up + 0)], [0, round(-up + s)], [round(-f * cos(tw)), round(-up)]]


def main():
    with Pool(6) as pool:
        got = dict(pool.imap_unordered(render, [(sp, i) for sp in MOUNTS for i in range(8)]))
    gp, pp = BASE + 'data/grh_data.json', BASE + 'data/pets.json'
    G, P = json.load(open(gp, encoding='utf8')), json.load(open(pp, encoding='utf8')); cut = 0
    for n, sp in enumerate(MOUNTS):
        ride = P['species'][str(sp)]['ride']; ride['seat'] = seat(sp); ride['low'] = LOW - FOOT
        for part, name in enumerate(('under', 'over')):
            sheet = np.zeros((H * 4, W * 8, 4), np.uint8); num = FILE0 + n * 2 + part; base = GRH0 + n * 100 + part * 50; ride[name] = []
            for d in range(4):
                for i in range(8):
                    im, lost = got[sp, i][part][d]; cut += lost; sheet[d * H:d * H + H, i * W:i * W + W] = im
                    G['entries'][str(base + d * 8 + i)] = dict(num_frames=1, frames=[base + d * 8 + i], speed=0, file_num=num, sx=i * W, sy=d * H, pixel_width=W, pixel_height=H)
                g = base + 32 + d; ride[name].append(g)
                G['entries'][str(g)] = dict(num_frames=8, frames=[base + d * 8 + i for i in range(8)], speed=2, file_num=num, sx=0, sy=d * H, pixel_width=W, pixel_height=H)
            Image.fromarray(sheet).save(f'{BASE}assets/graphics/grh{num}.png', optimize=True)
    N, B = (json.load(open(BASE + f'data/{f}.json', encoding='utf8'))['entries'] for f in ('npcs', 'bodies'))
    for sp, e in P['species'].items():                                              # shop and window pictures
        f = G['entries'][str(G['entries'][str(B[str(N[sp]['body'])]['walk'][1])]['frames'][0])]
        im = Image.open(f"{BASE}assets/graphics/grh{f['file_num']}.png").convert('RGBA').crop((f['sx'], f['sy'], f['sx'] + f['pixel_width'], f['sy'] + f['pixel_height']))
        im = im.crop(im.getbbox()); z = min(1, 40 / max(im.size)); a = np.array(im, float); a[..., :3] *= a[..., 3:] / 255
        im = Image.fromarray(a.astype(np.uint8)).resize((max(1, round(im.width * z)), max(1, round(im.height * z))), Image.BOX); a = np.array(im, float)
        solid = a[..., 3] > 110; a[..., :3] = np.clip(a[..., :3] * 255 / np.maximum(a[..., 3:], 1), 7, 255); a[..., 3] = solid * 255; a[~solid] = 0
        im = Image.fromarray(a.astype(np.uint8)); out = Image.new('RGBA', (40, 40)); out.paste(im, ((40 - im.width) // 2, (40 - im.height) // 2)); num = 4720 + e['icon'] - 29900
        out.save(f'{BASE}assets/graphics/grh{num}.png', optimize=True); G['entries'][str(e['icon'])] = dict(num_frames=1, frames=[e['icon']], speed=0, file_num=num, sx=0, sy=0, pixel_width=40, pixel_height=40)
    G['count'] = len(G['entries'])
    json.dump(G, open(gp, 'w', encoding='utf8', newline='\n'), separators=(',', ':')); json.dump(P, open(pp, 'w', encoding='utf8', newline='\n'), indent=1)
    print('pixels cut off:', cut)


if __name__ == '__main__':
    main()
