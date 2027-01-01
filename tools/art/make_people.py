"""Pre-render people: outfits, heads, weapons and shields on one shared figure.

Every layer is drawn in the same 56x64 cell with the ground at the same place, so
the game simply stacks them. Each layer is hidden where the standard figure would
be in front of it: a sword goes behind the body when walking away, long hair lies
on the back. Order in the game: outfit, head, shield, weapon.

  python make_people.py            everything
  python make_people.py body 1 5   only these outfits (or head / weapon / shield)
"""
import json, os, sys
from math import cos, pi, sin
from multiprocessing import Pool
import numpy as np
from PIL import Image
from make_creatures import BASE, HERE, Model, stride

W, H = 56, 64
FOOT = 5                                  # rows below the middle of the feet
FILES = dict(body=4200, head=4300, weapon=4400, shield=4420, swing=4440)
GRHS = dict(body=23000, head=26000, weapon=27000, shield=27500, swing=27900)
SKIN = (208, 158, 120)
STEEL, GOLD, LEATHER = (164, 168, 178), (222, 176, 66), (112, 72, 42)
HEAD_Z = 34.6


def arms(i):
    """Shoulder, elbow and hand on both sides; left first. The same for everybody."""
    out = []
    for s in (1, -1):
        dx = -stride(i, 0 if s > 0 else pi, 3.4, 0)[0]
        p = np.array([0, s * 5.5, 26.2]); e = p + [dx * .3 - .7, s * 1.3, -5.4]; h = e + [dx * .7 + 2.0, -s * .2, -4.8]
        out.append((p, e, h))
    return out


class Person(Model):
    def __init__(self, i, hidden=False):
        super().__init__(); self.i, self.hidden = i, hidden

    def mat(self, rgb, under=None, kind='cloth', amount=.12, **k):
        return super().mat(rgb, under, 'hide' if self.hidden else kind, amount, **k)

    def legs(self, c, boots, kind='cloth', long_=False, high=5.5, r=2.35):
        lg = self.mat(c, kind=kind); bt = self.mat(boots, kind='metal' if kind == 'metal' else 'skin')
        for s in (1, -1):
            dx, dz = stride(self.i, 0 if s > 0 else pi, 2.2 if long_ else 5.2, .9 if long_ else 2.8)
            t, f = np.array([0, s * 2.3, 15.4]), np.array([dx, s * 2.5, 1.5 + dz]); kn = (t + f) / 2 + [1.1 + .25 * dz, 0, 0]
            self.tube([t, kn, f + [0, 0, 1]], [r + .45, r, r - .45], lg)
            self.tube([f + (kn - f) * min(1, high / 7), f + [0, 0, .4]], [r + .15, r - .15], bt); self.tube([f + [-.5, 0, 0], f + [2.6, 0, -.25]], [1.75, 1.45], bt)

    def torso(self, c, kind='cloth', grow=0., low=15.2, high=26, slim=False, amount=.12):
        t = self.mat(c, kind=kind, amount=amount); q = (16, 19, 23, 26)
        wide, r = ((1.5, 1.0, 2.0, 3.0), (3.3, 2.7, 3.3, 2.6)) if slim else ((1.4, 1.5, 2.3, 3.5), (3.2, 3.2, 3.6, 2.7))
        z = np.linspace(low, high, 8)
        for s in (1, 0, -1):
            self.tube([(0, s * np.interp(v, q, wide), v) for v in z], [np.interp(v, q, r) + grow for v in z], t)
        return t

    def sleeves(self, c, hands=SKIN, kind='cloth', short=False, r=1.95, cuff=None):
        a = self.mat(c, kind=kind); h = self.mat(hands, kind='skin')
        for p, e, w in arms(self.i):
            self.ball(p, r + .55, a); self.tube([p, e], [r + .35, r], a); self.tube([e, w], [r, r - .45], h if short else a); self.ball(w + [.3, 0, -.9], 1.75, h)
            if cuff:
                self.tube([w + (e - w) * .3, w], [r + .15, r + .05], self.mat(cuff, kind=kind))

    def ring(self, z, rx, ry, r, c, kind='metal', n=34, drop=0):
        m = self.mat(c, kind=kind)
        for q in np.linspace(0, 2 * pi, n):
            self.ball((cos(q) * rx, sin(q) * ry, z - drop * max(0, cos(q))), r, m)

    def belt(self, c=(66, 44, 30), buckle=GOLD):
        self.ring(16.6, 3.2, 4.5, .95, c, 'skin')
        if buckle:
            self.ball((4.1, 0, 16.6), 1.05, self.mat(buckle, kind='metal'))

    def skirt(self, c, end=3, flare=5.4, trim=None, kind='cloth', top=17, open_=0., amount=.17, r=1.55):
        m = self.mat(c, kind=kind, amount=amount); t = self.mat(trim, kind='cloth') if trim else m; sw = sin(2 * pi * self.i / 8) * .9
        for q in np.linspace(open_, 2 * pi - open_, 25):
            a = np.array([cos(q) * 2.4, sin(q) * 3.6, top]); f = 1 + .05 * sin(q * 6)
            b = np.array([cos(q) * flare * .86 * f + sw * sin(q), sin(q) * flare * 1.04 * f, end]); self.tube([a, (a * .45 + b * .55) * [1.04, 1.04, 1], b], [r + .6, r + .2, r], m)
            if trim:
                self.tube([b + (a - b) * .06, b], [r + .12, r + .1], t)

    def cloak(self, c, end=4, trim=None, wide=7, inner=None, top=27.5, kind='cloth', wrap=0.):
        m = self.mat(c, kind=kind, amount=.17); t = self.mat(trim) if trim else m; sw = sin(2 * pi * self.i / 8) * .8
        for u in np.linspace(-1, 1, 15):
            a = np.array([-2.6 + abs(u) ** 2 * (2.4 + wrap), u * 5.9, top - abs(u) * 1.5]); b = np.array([-5.6 - sw + .5 * sin(u * 9) + abs(u) ** 2 * (2.6 + wrap * 1.6), u * wide, end])
            self.tube([a, (a + b) / 2 + [-.7, 0, 0], b], [1.5, 1.45, 1.35], m)
            if trim:
                self.tube([b + (a - b) * .05, b], [1.5, 1.45], t)
        self.tube([(-1.8, -5, top - .6), (-2.6, 0, top + .6), (-1.8, 5, top - .6)], 1.7, m)

    def pads(self, c=STEEL, r=3.0, trim=None):
        m = self.mat(c, kind='metal')
        for p, e, w in arms(self.i):
            s = np.sign(p[1]); self.ball(p + [0, s * .5, .5], r, m); self.tube([p + [0, s * .9, -.4], p + [0, s * 1.5, -2]], [r - .1, r - .8], m)
            if trim:
                t = self.mat(trim, kind='metal'); self.tube([p + [2.1, s * 1.1, -1.4], p + [0, s * 3.2, -1.9], p + [-2.1, s * 1.1, -1.4]], .6, t)

    def line(self, pts, r, c, kind='metal', **k):
        self.tube(pts, r, self.mat(c, kind=kind, **k))

    def front(self, pts, r, c, x=4.1, kind='cloth', back=False):
        """A mark on the chest (and the back), given as y, z."""
        self.line([(x, y, z) for y, z in pts], r, c, kind)
        if back:
            self.line([(-x, y, z) for y, z in pts], r, c, kind)

    def plate(self, c=STEEL, legs=None, trim=None, mail=None):
        """A full suit of armour."""
        self.legs(legs or c, tuple(int(v * .8) for v in c), 'metal', r=2.5); self.sleeves(mail or c, c, 'scale' if mail else 'metal', r=2.1)
        self.torso(c, 'metal', .35); self.skirt(mail or c, 11.4, 4.3, kind='scale' if mail else 'metal', r=1.3); self.pads(c, 3.1, trim)
        k = self.mat(c, kind='metal')
        for s in (1, -1):
            dx, dz = stride(self.i, 0 if s > 0 else pi, 5.2, 2.8); self.ball((dx * .5 + 2 + .25 * dz, s * 2.4, 8.6 + dz * .5), 1.75, k); self.ball((2.3, s * 1.9, 23), 2.1, k)
        self.ring(26.9, 2.5, 3.3, .9, trim or c)


def dress(i, main, skirt, trim, bodice=None, hands=SKIN, sash=None, short=False):
    p = Person(i); p.legs(skirt, (72, 46, 34), long_=True); p.torso(bodice or main, slim=True, grow=.1); p.sleeves(main, hands, short=short, r=1.7); p.skirt(skirt, 2.6, 5.7, trim)
    p.ball((1.7, 1.7, 23), 2.35, p.mat(bodice or main)); p.ball((1.7, -1.7, 23), 2.35, p.mat(bodice or main)); p.ring(17.5, 2.9, 4.0, .75, sash or trim, 'cloth'); p.ring(26.5, 2.4, 3.3, .6, trim, 'cloth'); return p


def suit(i, top, legs, boots=(62, 44, 34), sleeves=None, hands=SKIN, belt=(60, 42, 30), buckle=GOLD, tail=0, kind='cloth', legkind='cloth', short=False, cuff=None):
    p = Person(i); p.legs(legs, boots, legkind); p.torso(top, kind); p.sleeves(sleeves or top, hands, kind, short, cuff=cuff)
    if tail:
        p.skirt(top, 15 - tail, 4.3, kind=kind, r=1.3)
    if belt:
        p.belt(belt, buckle)
    return p


def robe(i, c, trim=None, belt=(84, 56, 34), hands=SKIN, end=2.4, buckle=None, amount=.17):
    p = Person(i); p.legs(c, (62, 44, 36), long_=True); p.torso(c, grow=.2); p.sleeves(c, hands, r=2.2, cuff=trim); p.skirt(c, end, 5.5, trim, amount=amount); p.belt(belt, buckle); p.ring(26.7, 2.5, 3.5, .85, trim or c, 'cloth'); return p


def o_villager(i):
    p = suit(i, (70, 124, 54), (116, 80, 50), tail=3); p.front([(0, 26), (0, 23)], .5, (222, 206, 170)); return p


def o_mage(i):
    p = robe(i, (158, 36, 34), GOLD, (72, 30, 30), end=6.5, buckle=GOLD); p.front([(0, 25.6), (0, 17)], .55, GOLD); return p


def o_necro(i):
    p = robe(i, (52, 48, 60), (122, 24, 28), (24, 20, 26), (186, 168, 160), 5.5); p.front([(0, 25.4), (0, 18.4)], .6, (196, 34, 34), back=True); p.front([(-1.9, 20.4), (1.9, 20.4)], .6, (196, 34, 34), back=True); return p


def o_cleric(i):
    p = robe(i, (226, 220, 204), (196, 162, 74), (92, 82, 76), end=5.5); p.front([(0, 25.6), (0, 18.4)], .65, GOLD, back=True); p.front([(-2, 23.4), (2, 23.4)], .65, GOLD, back=True); return p


def o_veega(i):
    p = Person(i); p.plate((136, 143, 156), trim=GOLD); p.belt((96, 70, 44)); return p


def o_redrobe(i):
    p = robe(i, (142, 38, 32), None, (196, 168, 116)); p.line([(4.2, 1, 16), (4.8, 1.4, 9)], .6, (196, 168, 116), 'cloth'); return p


def o_wizard(i):
    p = robe(i, (44, 54, 124), (206, 168, 72), GOLD); p.cloak((34, 42, 104), 2.6, GOLD, 7.4, wrap=2.4); m = p.mat((240, 214, 120), glow=True)
    for y, z in ((-4, 20), (3, 14), (-2.5, 9), (4.4, 8), (0, 17), (1, 23)):
        p.ball((-5.2 - (24 - z) * .12, y, z), .7, m)
    p.pads((120, 124, 138), 2.7); return p


def o_bendarr(i):
    p = Person(i); p.plate((92, 96, 108), trim=(150, 154, 164), mail=(78, 80, 90)); p.belt((50, 36, 28)); return p


def o_bluedress(i):
    return dress(i, (52, 74, 156), (46, 66, 144), GOLD)


def o_gypsy(i):
    p = dress(i, (226, 212, 190), (222, 214, 198), (62, 130, 176), (172, 44, 42), sash=GOLD); m = p.mat(GOLD, kind='metal')
    for y in (-2, -1, 0, 1, 2):
        p.ball((3.9 - abs(y) * .2, y, 25.3 - (2 - abs(y)) * .7), .6, m)
    return p


def o_paladin(i):
    p = Person(i); p.plate((152, 160, 182), trim=(122, 140, 206)); p.cloak((124, 138, 214), 3, (222, 226, 240)); p.belt((94, 108, 176), GOLD); return p


def o_lumber(i):
    p = suit(i, (150, 46, 40), (62, 92, 140), (110, 74, 46), buckle=STEEL, tail=2); c = (84, 28, 28)
    for z in (19, 22, 25):
        p.ring(z, 3.75, 5.2, .35, c, 'cloth')
    for y in (-3, 0, 3):
        p.front([(y, 26), (y, 17.5)], .35, c, 3.8, back=True)
    return p


def o_statue(i):
    p = Person(0); g = (142, 142, 138); p.legs(g, g, 'skin'); p.torso(g, 'skin'); p.sleeves(g, g, 'skin'); p.skirt(g, 8, 4.8, kind='skin'); return p


def o_rags(i):
    p = suit(i, (98, 92, 82), (112, 82, 54), (62, 52, 46), hands=(190, 142, 108), belt=(128, 108, 76), buckle=None, tail=4); m = p.mat((128, 112, 78)); n = p.mat((74, 54, 38))
    p.ball((3, 2, 21), 1.7, m); p.ball((-3, -1.6, 22.4), 1.9, m); p.ball((1.7, -2.5, 10), 1.5, n); p.ball((1.6, 2.6, 7), 1.3, m); return p


def o_smith(i):
    p = suit(i, (216, 206, 186), (104, 70, 44), (74, 48, 32), belt=None, short=True); c = (74, 58, 48); m = p.mat(c, kind='skin')
    for y in np.linspace(-3.4, 3.4, 8):
        p.tube([(4 - abs(y) * .22, y * .8, 24.6), (4.3 - abs(y) * .2, y, 17), (5 - abs(y) * .15, y * 1.12, 6.6)], [.9, 1.1, 1.1], m)
    p.line([(3, 2.4, 25), (0, 2.8, 28.6), (-3, 1, 26)], .65, c, 'skin'); p.line([(3, -2.4, 25), (0, -2.8, 28.6), (-3, -1, 26)], .65, c, 'skin'); p.ring(17, 3.5, 4.7, .7, c, 'skin'); return p


def o_ranger(i):
    p = suit(i, (62, 104, 50), (148, 122, 72), (74, 92, 46), hands=(92, 72, 52), tail=3); c = p.mat((124, 82, 48), kind='skin')
    for s in (1, -1):
        p.tube([(2.9, s * 2.9, 26), (3.5, s * 2.9, 21), (3.2, s * 3.2, 14)], [1.5, 1.6, 1.4], c); p.tube([(-2.9, s * 2.2, 26), (-3.3, s * 2.4, 20), (-3.2, s * 2.9, 14)], [2, 2.1, 1.7], c)
    p.line([(-5.4, 3, 14), (-5.4, -2.6, 27.4)], 1.5, (92, 58, 36), 'skin')
    for y in (-3.3, -2.4):
        p.line([(-5.4, y, 27.6), (-5.4, y - .9, 30.6)], .55, (232, 226, 210), 'cloth')
    p.line([(3.9, -3, 26), (4.5, 1, 20), (3.4, 4, 17)], .6, (86, 54, 34), 'skin'); return p


def o_greennoble(i):
    p = suit(i, (74, 142, 62), (48, 92, 48), (98, 64, 38), tail=5, cuff=GOLD); m = p.mat(GOLD, kind='metal')
    for z in (18.6, 21, 23.4, 25.6):
        p.ball((4.1, 0, z), .7, m)
    p.ring(26.8, 2.5, 3.5, .8, (232, 226, 208), 'cloth'); return p


def o_leather(i):
    p = suit(i, (134, 84, 46), (106, 68, 42), (72, 46, 32), kind='skin', legkind='skin', hands=(92, 60, 40), tail=4); p.pads((116, 72, 42), 2.6); m = p.mat(STEEL, kind='metal')
    for z in (19.4, 22, 24.6):
        for y in (-2.2, 0, 2.2):
            p.ball((3.9 - abs(y) * .1, y, z), .55, m)
    return p


def o_merchant(i):
    p = suit(i, (52, 76, 138), (112, 78, 50), tail=3); p.cloak((72, 130, 176), 3.4, (52, 98, 142), 7.2, wrap=2.6); b = p.mat((118, 78, 46), kind='skin'); p.ball((-7.6, 1.4, 15), 3.6, b); p.ball((-7.4, 1.4, 18), 2.8, b); p.line([(-7, 3.4, 18), (-3, 5, 27), (3.4, 2, 24), (4.2, -3.4, 17)], .65, (84, 54, 34), 'skin')
    p.ball((3.5, 0, 26.4), 1, p.mat(GOLD, kind='metal')); return p


def o_pirate(i):
    p = suit(i, (224, 214, 194), (74, 72, 80), (48, 40, 38), belt=(156, 42, 38), buckle=GOLD); v = p.mat((64, 58, 66))
    for s in (1, -1):
        p.tube([(2.7, s * 3, 26), (3.5, s * 3.2, 21), (3.2, s * 3.2, 17)], [1.4, 1.6, 1.4], v); p.tube([(-2.9, s * 2, 26), (-3.3, s * 2.2, 17)], [2.1, 2.1], v); p.line([(3.8, s * 1.6, 25.6), (4.6, s * 1.9, 17.4)], .5, GOLD, 'cloth')
    return p


def o_gm(i):
    p = suit(i, (56, 76, 166), (128, 130, 140), (98, 66, 40), hands=(222, 218, 208), tail=3); p.cloak((170, 34, 34), 4, GOLD); p.pads(GOLD, 2.5); p.front([(-1.6, 23.6), (-1.2, 21.4), (1.2, 21.4), (1.6, 23.6)], .6, GOLD, kind='metal'); p.front([(0, 24), (0, 21.4)], .6, GOLD, kind='metal'); return p


def o_moon(i):
    p = robe(i, (104, 50, 132), (62, 30, 88), (44, 30, 56), (74, 62, 78), 6.4, GOLD); p.front([(1, 25), (-1, 23.8), (-1.2, 22), (1, 20.6)], .65, (244, 222, 112), kind='metal'); return p


def o_greendress(i):
    return dress(i, (58, 128, 62), (222, 214, 198), (176, 44, 48), (58, 128, 62), hands=(160, 50, 50), sash=GOLD)


def o_bard(i):
    p = suit(i, (54, 72, 158), (164, 40, 42), (120, 32, 34), hands=(160, 46, 44), tail=6, cuff=GOLD); p.skirt((54, 72, 158), 9, 4.9, GOLD, r=1.3); l = p.mat((168, 108, 54), kind='skin')
    p.ball((-5.4, 2, 16.6), 3.7, l); p.ball((-5.4, .8, 19.6), 2.9, l); p.tube([(-5.6, 0, 21), (-5.2, -4.4, 30)], [.95, .8], p.mat((104, 64, 36), kind='skin')); p.ball((-8.6, 1.8, 17), 1, p.mat((44, 28, 22))); p.line([(-3, -3, 27), (3.4, -1, 25), (4.3, 2.8, 18)], .6, GOLD, 'cloth'); return p


def o_rusty(i):
    p = Person(i); p.plate((134, 98, 72), trim=(92, 62, 44), mail=(104, 92, 84)); p.belt((56, 40, 30)); m = p.mat((158, 86, 42), kind='skin'); p.ball((3.2, 2.6, 21), 1.5, m); p.ball((-3.2, -2, 24), 1.7, m); return p


def o_rich(i):
    p = suit(i, (228, 222, 210), (220, 214, 202), (206, 198, 186), tail=7, belt=GOLD); p.cloak((46, 60, 150), 4, GOLD, 7); p.line([(-1, 5, 27), (3.2, 3, 26), (4.2, -1.6, 22), (2.8, -4.4, 19)], 1.35, (46, 60, 150), 'cloth'); return p


def o_winter(i):
    p = dress(i, (122, 78, 48), (176, 140, 124), (232, 226, 214), (122, 78, 48), sash=(92, 58, 38)); f = p.mat((236, 230, 220), kind='wool')
    for q in np.linspace(0, 2 * pi, 18):
        p.ball((cos(q) * 2.7, sin(q) * 4.2, 26.6), 1.35, f)
    for _, _, h in arms(i):
        p.ball(h + [0, 0, .7], 2.1, f)
    return p


def o_holy(i):
    p = Person(i); p.plate((140, 158, 164), trim=(70, 150, 150), mail=(132, 152, 156)); p.cloak((48, 122, 126), 3, (190, 206, 206)); p.front([(0, 25), (0, 19)], .65, GOLD, 4.6, 'metal'); p.front([(-1.8, 23.2), (1.8, 23.2)], .65, GOLD, 4.6, 'metal'); return p


def o_demonmail(i):
    p = Person(i); p.plate((104, 106, 116), trim=(168, 34, 34), mail=(92, 92, 100)); p.belt((126, 28, 28), (212, 70, 50)); return p


def o_farmer(i):
    p = suit(i, (206, 198, 180), (142, 104, 58), (98, 64, 40), belt=None, short=True); c = p.mat((156, 116, 64)); p.ring(17, 3.4, 4.6, 1.2, (156, 116, 64), 'cloth')
    for s in (1, -1):
        p.tube([(3.6, s * 2, 17), (3.5, s * 2, 24.6), (0, s * 2.8, 28.4), (-3.4, s * 1.2, 24), (-3.4, 0, 18)], .85, c)
    for y in (-1.2, 0, 1.2):
        p.tube([(3.9, y, 17), (3.8, y, 22.6)], .95, c)
    return p


def o_devil(i):
    p = Person(i); p.plate((88, 86, 96), trim=(184, 36, 34), mail=(70, 66, 76)); p.cloak((150, 28, 30), 3, (72, 14, 18)); m = p.mat((206, 196, 176), kind='skin')
    for a, _, _ in arms(i):
        s = np.sign(a[1]); p.tube([a + [0, s * 2, 2], a + [0, s * 3.6, 5.6]], [1.1, .25], m)
    p.belt((60, 20, 22), (214, 60, 40)); return p


BODY = {1: o_villager, 5: o_mage, 6: o_necro, 7: o_cleric, 8: o_veega, 9: o_redrobe, 10: o_wizard, 11: o_bendarr, 12: o_bluedress, 13: o_gypsy, 14: o_paladin, 15: o_lumber, 16: o_statue, 17: o_rags, 18: o_smith, 19: o_ranger,
        20: o_greennoble, 21: o_leather, 22: o_merchant, 23: o_pirate, 24: o_gm, 25: o_moon, 36: o_greendress, 37: o_bard, 38: o_rusty, 39: o_rich, 62: o_winter, 63: o_holy, 64: o_demonmail, 65: o_farmer, 66: o_devil}


def standard(i, head=False):
    """The figure the other layers are hidden behind."""
    p = Person(i, True); p.legs(SKIN, SKIN); p.torso(SKIN); p.sleeves(SKIN)
    if head:
        p.ball((.5, 0, HEAD_Z), 5.3, 0)
    p.hidden = False; return p


# ---- heads: style, extras, hair colour, skin colour (None: taken from the old picture)
HEADS = {1: ('bob', '', (232, 196, 88)), 3: ('messy', 'beard', (150, 150, 148), (136, 136, 134)), 4: ('long', '', (42, 36, 44)), 5: ('hood', '', (112, 114, 122), (34, 30, 36)), 6: ('sides',), 7: ('braids', 'beads'), 8: ('sides', 'old', (190, 186, 178)), 9: ('short',),
         10: ('mohawk', '', (104, 26, 24)), 11: ('messy',), 12: ('messy', 'beard'), 13: ('short', 'beard old'), 14: ('bob', '', (204, 180, 84)), 15: ('short', 'hat', (98, 58, 34)), 16: ('tail', 'band', (226, 180, 70)), 17: ('long', 'headband', (132, 82, 48)), 18: ('long',), 19: ('long', 'lady', (222, 92, 176)),
         20: ('afro', 'old'), 21: ('bob', 'lady'), 22: ('long', 'lady'), 23: ('tail', 'bald', (236, 232, 224), (226, 178, 150)), 24: ('long', 'hat', (206, 168, 92)), 25: ('long', 'lady'), 26: ('short', '', None, (196, 142, 92)), 27: ('short', 'scar', (142, 72, 48)), 28: ('short', 'beard'), 29: ('messy', 'beard', (212, 84, 34)),
         30: ('short', 'beard', (116, 74, 44)), 31: ('messy', 'beard old', (186, 178, 166)), 32: ('none', 'paint', (120, 40, 30)), 33: ('tail', '', (150, 92, 52)), 34: ('short',), 35: ('short', 'beard', (196, 112, 40)), 36: ('tail', 'bald', (214, 104, 40), (222, 160, 124)), 37: ('long', 'lady', (124, 96, 52)), 38: ('long', 'lady'), 39: ('long', 'lady', (190, 142, 62)),
         40: ('afro', 'lady long', (134, 64, 36)), 41: ('tail', 'lady', (150, 62, 34)), 42: ('messy',), 43: ('long', 'lady', (212, 166, 62)), 44: ('messy',), 45: ('messy', '', (208, 108, 36), (212, 160, 120)), 46: ('short', 'elf'), 47: ('short', 'elf'), 48: ('messy', 'elf'), 49: ('short', 'elf'), 50: ('short', 'elf'), 51: ('short', 'elf goatee'),
         52: ('short', 'elf'), 53: ('short', 'elf goatee'), 54: ('short', 'elf beard'), 55: ('short', 'elf'), 56: ('long', 'elf lady', (186, 90, 50)), 57: ('tail', 'elf lady', (182, 142, 58)), 58: ('long', 'elf lady'), 59: ('long', 'elf'), 60: ('long', 'elf lady', (222, 204, 166)), 61: ('long', 'elf lady'), 62: ('long', 'elf lady'), 63: ('long', 'elf lady'), 64: ('long', 'elf lady'), 65: ('long', 'elf lady'),
         66: ('short', 'elf dark', (30, 30, 36)), 67: ('short', 'elf dark', (222, 224, 230)), 68: ('messy', 'elf dark', (176, 180, 184)), 69: ('mohawk', 'elf dark', (164, 30, 34)), 70: ('short', 'elf dark', (34, 32, 42)), 71: ('short', 'elf dark goatee', (228, 228, 232)), 72: ('none', 'elf dark'), 73: ('none', 'elf dark goatee', (40, 50, 110)), 74: ('short', 'elf dark', (36, 40, 86)),
         75: ('long', 'elf dark lady', (28, 26, 36)), 76: ('short', 'elf dark', (232, 232, 236)), 77: ('messy', 'elf dark long', (226, 226, 230)), 78: ('mohawk', 'elf dark', (30, 28, 36)), 79: ('tail', 'elf dark lady', (30, 28, 36)), 80: ('long', 'elf dark lady', (236, 236, 238)), 81: ('long', 'elf dark lady', (52, 58, 140)), 82: ('long', 'elf dark lady', (70, 104, 176)), 83: ('long', 'elf dark lady', (40, 50, 110)), 84: ('tail', 'elf dark lady', (236, 236, 238))}


def old_colours(n):
    """Hair and skin of the head this one replaces."""
    src = f'{HERE}original/heads.json'
    return json.load(open(src))[str(n)]


def head(n):
    style, extra, hair, skin = (list(HEADS[n]) + ['', None, None])[:4] if len(HEADS[n]) < 4 else HEADS[n]
    hair, skin = hair or old_colours(n)[0], skin or old_colours(n)[1]
    if 'dark' in extra:
        skin = {0: (96, 104, 164), 1: (78, 122, 152), 2: (120, 112, 168)}[n % 3]
    hair = tuple(v * .84 + sum(hair) / 3 * .16 - (14 if min(hair) < 90 < max(hair) else 0) for v in hair); skin = tuple(min(238, v * 1.1 + 8) for v in skin)
    p = standard(0); p.crease = .25; c = np.array([.5, 0, HEAD_Z]); dark = tuple(int(v * .62) for v in hair); stone = n == 3
    sk = p.mat(skin, kind='skin', amount=.05); hr = p.mat(hair, kind='fur', amount=.22); lady = 'lady' in extra
    p.ball(c, 4.95, sk); p.tube([c + [1, 0, -1], c + [1.6, 0, -3.1]], [4.2, 2.5 if lady else 3.0], sk); p.tube([(0, 0, 27), c], 2.0, sk)
    p.ball(c + [5.5, 0, -1.3], .85, sk)
    if style == 'hood':
        h = p.mat(hair, kind='cloth', amount=.16)
        for q in np.linspace(.75, 2 * pi - .75, 15):
            p.tube([c + [cos(q) * 2 - .8, sin(q) * 2.6, 4], c + [cos(q) * 4.4 - .5, sin(q) * 5.1, 0], c + [cos(q) * 4 - .5, sin(q) * 5, -6]], [2, 1.5, 1.6], h)
        p.ball(c + [-.8, 0, 3], 3.9, h); e = p.mat((255, 60, 44), glow=True)
        for s in (1, -1):
            p.ball(c + [4.6, s * 1.9, .2], .95, e)
        return p
    white, iris = p.mat((240, 236, 226) if 'dark' not in extra else (236, 214, 200), kind='cloth', amount=0), p.mat((44, 32, 30) if 'dark' not in extra else (168, 34, 40), glow=True)
    for s in (1, -1):
        p.ball(c + [3.9, s * 2.05, .1], 1.25, white); p.ball(c + [4.6, s * 1.95, .05], .9, sk if stone else iris)
        if not stone:
            p.tube([c + [4.7, s * 1.1, 1.9], c + [4.1, s * 3.1, 1.8]], .5, p.mat(dark, kind='fur'))
        if 'elf' in extra:
            p.tube([c + [0, s * 4.4, -.3], c + [-1, s * 6.6, 1.6], c + [-1.8, s * 8.2, 3.6]], [1.5, 1.1, .35], sk)
        else:
            p.ball(c + [-.2, s * 4.9, -.5], 1.25, sk)
    p.tube([c + [4.5, 1.15, -3.4], c + [4.7, 0, -3.5], c + [4.5, -1.15, -3.4]], .55, p.mat((178, 48, 52) if lady else tuple(int(v * .62) for v in skin), kind='cloth'))

    def cap(r=1.9, low=-1.0, brow=2.9, m=hr):
        for th in np.linspace(0, pi / 2 + .5, 9):
            for q in np.linspace(0, 2 * pi, 26):
                d = np.array([cos(q) * sin(th), sin(q) * sin(th), cos(th)]); z = d[2] * 4.9
                face = d[0] > .35
                if z < (brow if face else low if d[0] < .2 else 1.2):
                    continue
                p.ball(c + d * 4.6 + [-.5, 0, .5], r, m)

    def strands(top, bottom, r, k=17, open_=1.15, flare=1.1, m=hr):
        for q in np.linspace(open_, 2 * pi - open_, k):
            a = c + [cos(q) * 3.9 - .6, sin(q) * 4.5, top]; b = c + [cos(q) * 4.5 - 1.1, sin(q) * 4.9 * flare, bottom + .8 * sin(q * 7)]; p.tube([a, (a + b) / 2 + [-.2, 0, 0], b], [r, r, r * .7], m)
    if style in ('short', 'tail') and 'bald' not in extra:
        cap(1.35)
    if style == 'bob':
        cap(1.9, -1, 2.6); strands(1, -3.4, 1.9, open_=1.0)
    if style == 'long':
        cap(1.5); strands(1, -9.5 if 'lady' in extra else -7.5, 1.75)
    if style == 'afro':
        cap(2.6, -1.5, 3.2); strands(1, -8 if 'long' in extra else -1.5, 2.2, flare=1.25)
    if style == 'messy':
        cap(1.3)
        for th, q, l in [(t, v + t, 2.9 + (j % 3) * .7) for t in (.25, .75, 1.2) for j, v in enumerate(np.linspace(0, 2 * pi, 10)[:-1])]:
            d = np.array([cos(q) * sin(th), sin(q) * sin(th), cos(th)])
            if d[0] > .55 and d[2] < .6:
                continue
            p.tube([c + d * 4.6 + [-.4, 0, .4], c + d * (4.6 + l) + [-.8, 0, .3]], [1.5, .45], hr)
        if 'long' in extra:
            strands(1, -7, 1.6)
    if style == 'sides':
        for s in (1, -1):
            p.tube([c + [1, s * 4.5, 1.6], c + [-1.5, s * 4.9, .6], c + [-4, s * 2.6, -.6]], [1.5, 2.1, 1.7], hr)
        p.ball(c + [-4.3, 0, -.6], 1.8, hr)
    if style == 'mohawk':
        for q in np.linspace(-.9, 1.9, 15):
            p.tube([c + [cos(q + .6) * 4.4, 0, sin(q + .6) * 4.4 if q + .6 < pi else 0], c + [cos(q + .6) * 7, 0, sin(q + .6) * 7.4]], [1.25, .8], hr) if sin(q + .6) > .2 else None
    if style == 'braids':
        cap(1.4); bd = [p.mat(v, kind='metal') for v in ((74, 96, 176), (206, 186, 90), (166, 52, 50))]
        for s in (1, -1):
            for k in range(6):
                p.ball(c + [1 - k * .15, s * (5.1 + .1 * k), -.4 - k * 1.55], 1.25 if k % 2 == 0 else 1.0, hr if k % 2 == 0 else bd[k // 2])
    if style == 'tail':
        p.ball(c + [-4.6, 0, 3], 1.7, hr); p.curve([c + [-4.9, 0, 3], c + [-7.4, .8, 0], c + [-6.4, 1, -7]], [1.6, 2.1, .7], hr); p.ball(c + [-5.2, 0, 2.8], 1.25, p.mat((66, 132, 60) if n == 57 else (150, 42, 40), kind='cloth'))
    if 'hat' in extra:
        g = p.mat((58, 110, 50), kind='cloth')
        for q in np.linspace(0, 2 * pi, 24):
            p.ball(c + [cos(q) * 5.3 - .4, sin(q) * 5.5, 2.9 + .8 * (cos(q) < 0)], 1.35, g)
        p.tube([c + [-.3, 0, 3.4], c + [-1, 0, 6.4]], [4.8, 2.7], g); p.curve([c + [0, 4.4, 4], c + [-2.6, 5.4, 7], c + [-6, 5.2, 8.6]], [.8, 1.1, .4], p.mat((236, 230, 214), kind='fur'))
    if 'band' in extra.split():
        cap(1.7, 1.2, 2.4, p.mat((62, 124, 58), kind='cloth'))
    if 'headband' in extra:
        b = p.mat((226, 220, 206), kind='cloth')
        for q in np.linspace(0, 2 * pi, 30):
            p.ball(c + [cos(q) * 5.5 - .4, sin(q) * 5.7, 2.5], .85, b)
    if 'beard' in extra:
        for y in np.linspace(-3.2, 3.2, 7):
            p.tube([c + [3.5 - abs(y) * .45, y, -2.6 - .3 * (3 - abs(y))], c + [3.9 - abs(y) * .4, y * .6, -6.4 + abs(y) * .6]], [1.3, .9], hr)
        for s in (1, -1):
            p.tube([c + [5, 0, -2.5], c + [4.3, s * 2, -2.9]], .65, hr)
    if 'goatee' in extra:
        p.tube([c + [4.4, 0, -4.6], c + [4.6, 0, -6.8]], [1.25, .6], hr)
    if 'paint' in extra or 'scar' in extra:
        r = p.mat((156, 34, 30), kind='cloth'); p.tube([c + [4.4, 2.9, 1.6], c + [4.5, 2.6, -2.2]], .6, r)
        if 'paint' in extra:
            p.tube([c + [4.4, -2.9, 1.6], c + [4.5, -2.6, -2.2]], .6, r); p.tube([c + [3.6, 0, 4.1], c + [-3.6, 0, 4.1]], .8, r)
    return p


# ---- weapons: drawn along +x from the hand -----------------------------------

def sword(m, at, blade, guard, length=15, wide=1.05, pommel=None):
    b, g, k = m.mat(blade, kind='metal'), m.mat(guard, kind='metal'), m.mat((86, 54, 36), kind='skin')
    at((-2.6, 0, 0), (1.4, 0, 0), .8, .8, k); at((-3, 0, 0), (-3.1, 0, 0), 1.15, 1.15, m.mat(pommel or guard, kind='metal')); at((1.7, 0, -2.6), (1.7, 0, 2.6), .85, .85, g); at((2, 0, 0), (length - 2, 0, 0), wide, wide * .9, b); at((length - 2, 0, 0), (length, 0, 0), wide * .9, .3, b)


def w_bow(m, at):
    w, s = m.mat((138, 88, 46), kind='skin'), m.mat((232, 224, 200), kind='cloth', amount=0); q = [(3 - 4.6 * v * v, 0, v * 12) for v in np.linspace(-1, 1, 13)]
    for a, b in zip(q, q[1:]):
        at(a, b, 1.0, 1.0, w)
    at(q[0], q[-1], .42, .42, s); at((3, 0, -1.6), (3, 0, 1.6), 1.25, 1.25, m.mat((86, 52, 34), kind='skin'))


def w_axe(m, at):
    h, b = m.mat((116, 76, 42), kind='skin'), m.mat((176, 180, 190), kind='metal'); at((-5, 0, 0), (13.4, 0, 0), .85, .85, h)
    for v in np.linspace(-1, 1, 9):
        at((11.4, 0, 1), (11.4 + v * 3.6, 0, 5.4 - v * v * 1.1), 1.0, .75, b)
    at((11.4, 0, -1), (11.4, 0, -3), 1.1, .7, b)


def w_rod(m, at):
    at((-4, 0, 0), (20, 0, 1.6), .85, .4, m.mat((146, 98, 54), kind='skin')); s = m.mat((232, 232, 226), kind='cloth', amount=0); at((20, 0, 1.6), (18, 0, -9), .35, .35, s); at((18, 0, -9), (18, 0, -10), .7, .5, m.mat((196, 44, 40), kind='metal')); at((-.5, 0, -1), (.5, 0, -1), 1.3, 1.3, m.mat((92, 92, 100), kind='metal'))


def staff(m, at, wood, tips=None, band=None):
    at((-15, 0, 0), (19, 0, 0), .95, .95, m.mat(wood, kind='skin'))
    if tips:
        t = m.mat(tips, kind='metal'); at((19, 0, 0), (20.4, 0, 0), 1.6, 1.3, t); at((-15, 0, 0), (-16, 0, 0), 1.2, 1.0, t); at((3, 0, 0), (5, 0, 0), 1.2, 1.2, m.mat(band, kind='skin'))
    else:
        at((18.4, 0, 0), (19.4, 0, 0), 1.35, 1.1, m.mat((92, 62, 38), kind='skin'))


WEAPON = {1: (w_bow, 'bow'), 3: (w_axe, 'tool'), 4: (w_rod, 'tool'), 5: (lambda m, at: sword(m, at, (186, 190, 200), (118, 76, 44), 14), 'blade'), 6: (lambda m, at: staff(m, at, (132, 86, 48)), 'staff'), 7: (lambda m, at: sword(m, at, (150, 32, 36), (98, 98, 108), 16, 1.2), 'blade'),
          8: (lambda m, at: sword(m, at, (92, 100, 196), (70, 52, 60), 16, 1.15), 'blade'), 9: (lambda m, at: sword(m, at, (232, 194, 84), (196, 200, 210), 16, 1.15, (176, 40, 40)), 'blade'), 10: (lambda m, at: staff(m, at, (172, 176, 188), GOLD, (124, 70, 40)), 'staff'), 11: (lambda m, at: sword(m, at, (208, 212, 222), GOLD, 16), 'blade'),
          12: (lambda m, at: sword(m, at, (202, 206, 214), (134, 84, 48), 12, 1.2), 'blade')}


def weapon(n, i):
    fn, kind = WEAPON[n]; p = standard(i, True); h = arms(i)[1][2] + [.6, 0, -.9]
    f = {'blade': (.70, .71), 'tool': (.52, .85), 'staff': (.05, 1.0), 'bow': (1, 0)}[kind]; l = np.hypot(*f); f = (f[0] / l, f[1] / l)
    turn = lambda v: h + [v[0] * f[0] - v[2] * f[1] * (-1 if kind in ('tool',) else 1), v[1] - (.9 if kind == 'staff' else 0), v[0] * f[1] + v[2] * f[0] * (-1 if kind == 'tool' else 1)]
    fn(p, lambda a, b, ra, rb, m: p.tube([turn(a), turn(b)], [ra, rb], m)); return p


def swing(n):
    m = Model(0); WEAPON[n][0](m, lambda a, b, ra, rb, c: m.tube([a, b], [ra, rb], c)); return m


def shield(n, i):
    p = standard(i, True); h = arms(i)[0][2] + [1.0, 1.6, 1.8]; u = np.array([.74, -.67, 0]); k = np.array([.67, .74, 0]); z = np.array([0, 0, 1])
    face, rim = {1: ((150, 154, 164), (104, 108, 118)), 3: ((132, 84, 46), (120, 120, 128)), 4: ((168, 174, 186), (214, 218, 226)), 5: ((168, 174, 186), GOLD), 6: ((52, 76, 166), GOLD), 7: ((120, 126, 140), (52, 66, 150)), 8: ((160, 162, 172), (50, 42, 66))}[n]
    a, b = p.mat(face, kind='skin' if n == 3 else 'metal', amount=.14), p.mat(rim, kind='metal'); round_ = n in (1, 3, 6)
    for y in np.arange(-5.6, 5.7, .8):
        for v in np.arange(-7.4, 6.2, .8):
            if round_:
                q = np.hypot(y, v) / 5.7
            else:
                q = max(abs(y) / 4.9, v / 5.4 if v > 0 else 0, np.hypot(y, max(0, -v - 1)) / 5.3 if v < -1 else 0)
            if q <= 1:
                p.ball(h + u * y + z * v + k * (1.3 * (1 - q * q)), .95, b if q > .8 else a)

    def mark(pts, c, r=.65):
        p.line([h + u * y + z * v + k * 2.1 for y, v in pts], r, c)
    if n in (1, 3):
        mark([(0, 0), (0, .1)], rim, 1.7)
    if n in (5, 7):
        mark([(-2, 2.4), (-2, .6), (2, .6), (2, 2.4)], GOLD); mark([(0, 2.7), (0, .6)], GOLD); mark([(-1.8, -1.4), (0, -3), (1.8, -1.4)], GOLD)
    if n == 4:
        mark([(0, 3.4), (0, -4)], (112, 126, 190)); mark([(-2.8, 1), (2.8, 1)], (112, 126, 190))
    if n == 6:
        mark([(0, 3), (0, -3)], (236, 234, 226), .8); mark([(-2.6, 1), (2.6, 1)], (236, 234, 226), .8)
    if n == 8:
        mark([(-2.6, 3), (-1.4, .4), (0, -2.8), (1.4, .4), (2.6, 3)], (186, 32, 34), .8)
    return p


SHIELD = (1, 3, 4, 5, 6, 7, 8)


def cells(m, w=W, h=H, foot=FOOT, heads=range(4)):
    """All four sides, cropped so the ground is always in the same row."""
    out = []
    for k in heads:
        im = m.draw(k, w + 24, 2 * h + 32); g = int((2 * h + 32) * .75); part = im[g + foot - h:g + foot, 12:12 + w]
        out.append((part, int((im[..., 3] > 0).sum() - (part[..., 3] > 0).sum())))
    return out


def render(job):
    kind, n, i = job
    if kind == 'swing':
        m = swing(n); return job, [(m.draw(1, 56, 96)[72 - 16:72 + 16], 0)]
    m = BODY[n](i) if kind == 'body' else head(n) if kind == 'head' else weapon(n, i) if kind == 'weapon' else shield(n, i)
    return job, cells(m)


def read(name):
    return json.load(open(f'{BASE}data/{name}.json', encoding='utf8'))


def write(name, d, old):
    nl = '\r\n' if b'\r\n' in open(f'{BASE}data/{name}.json', 'rb').read(400) else '\n'
    json.dump(d, open(f'{BASE}data/{name}.json', 'w', encoding='utf8', newline=nl), **old)


def main():
    a = sys.argv[1:]; kinds = [a[0]] if a else ['body', 'head', 'weapon', 'shield', 'swing']; only = [int(v) for v in a[1:]]
    have = dict(body=BODY, head=HEADS, weapon=WEAPON, shield=SHIELD, swing=[n for n in WEAPON if n != 1])
    jobs = [(k, n, i) for k in kinds for n in have[k] if not only or n in only for i in range(1 if k in ('head', 'swing') else 8)]
    with Pool(max(1, (os.cpu_count() or 4) // 2)) as pool:
        got = dict(pool.imap_unordered(render, jobs, 4))
    G, B, HD, WA, SA = (read(f) for f in ('grh_data', 'bodies', 'heads', 'weapon_anims', 'shield_anims')); cut = {}

    def still(g, num, x, y, w=W, h=H):
        G['entries'][str(g)] = dict(num_frames=1, frames=[g], speed=0, file_num=num, sx=x, sy=y, pixel_width=w, pixel_height=h)
    for k, n in dict.fromkeys((k, n) for k, n, _ in jobs):
        steps = 1 if k in ('head', 'swing') else 8; num = FILES[k] + n; pics = [got[k, n, i] for i in range(steps)]
        ph, pw = pics[0][0][0].shape[:2]; sheet = np.zeros((ph * len(pics[0]), pw * steps, 4), np.uint8); base = GRHS[k] + n * (40 if k in ('body', 'weapon', 'shield') else 4)
        for i, side in enumerate(pics):
            for d, (im, lost) in enumerate(side):
                sheet[d * ph:d * ph + ph, i * pw:i * pw + pw] = im; cut[k, n] = cut.get((k, n), 0) + lost
                still(base + (d * 8 + i if steps == 8 else d), num, i * pw, d * ph, pw, ph)
        Image.fromarray(sheet).save(f'{BASE}assets/graphics/grh{num}.png', optimize=True)
        if k == 'head':
            HD['entries'][str(n)]['head'] = [base + d for d in range(4)]
        elif k == 'swing':
            WA['entries'][str(n)]['swing'] = dict(grh=base, grip=[28, 16], tip=[int(np.nonzero(pics[0][0][0][..., 3].any(0))[0][-1]), 16])
        else:
            walk = [base + 32 + d for d in range(4)]
            for d, g in enumerate(walk):
                G['entries'][str(g)] = dict(num_frames=8, frames=[base + d * 8 + i for i in range(8)], speed=2, file_num=num, sx=0, sy=d * ph, pixel_width=pw, pixel_height=ph)
            e = (B if k == 'body' else WA if k == 'weapon' else SA)['entries'][str(n)]; e['walk'] = walk
            if k == 'body':
                e['head_offset_x'] = e['head_offset_y'] = 0
    G['count'] = len(G['entries'])
    for d in (WA, SA):
        d['entries']['2']['walk'] = [0, 0, 0, 0]                    # empty hands: the old pictures had stray dots
    write('grh_data', G, dict(separators=(',', ':'))); pretty = dict(indent=2)
    for f, d in (('bodies', B), ('heads', HD), ('weapon_anims', WA), ('shield_anims', SA)):
        write(f, d, pretty)
    print(len(cut), 'sheets; pixels cut off:', {k: v for k, v in cut.items() if v} or 'none')


if __name__ == '__main__':
    main()
