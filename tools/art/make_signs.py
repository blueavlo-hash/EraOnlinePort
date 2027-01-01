"""Paint every sign in the world: shop signs on their posts, notice boards, road
signs and milestones. Each keeps the size and file of the picture it replaces.

  python make_signs.py
"""
import json, os
import numpy as np
from PIL import Image, ImageDraw, ImageFont
from scipy.ndimage import gaussian_filter, binary_erosion, binary_dilation

B = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', '..', 'EraOnline', '')
G = json.load(open(B + 'data/grh_data.json'))['entries']
R = np.random.default_rng(11)
FONT = 'C:/Windows/Fonts/georgiab.ttf'

OAK, GREEN, BLUE, PURPLE, RED, SLATE = (146, 98, 54), (52, 88, 56), (44, 66, 112), (86, 54, 108), (122, 46, 40), (78, 84, 92)
SHOP = {400: ('Alchemist', PURPLE), 401: ('Animal Guild', BLUE), 402: ('Arena', RED), 403: ('Armorer', SLATE), 404: ('Assassins Guild', BLUE), 405: ('Bakery', GREEN), 406: ('Bank', RED),
        407: ('Barber', OAK), 408: ('Bard', OAK), 409: ('Church', PURPLE), 410: ('Barracks', RED), 411: ('Bath House', OAK), 412: ('Bowyer', OAK), 413: ('Black- smith', SLATE), 414: ('Butcher', GREEN),
        415: ('Carpenter', OAK), 416: ('Clerics Guild', BLUE), 417: ('Council Hall', RED), 418: ('Court Hall', RED), 419: ('Church', PURPLE), 420: ('Docks', OAK), 421: ('Fishers Guild', BLUE),
        422: ('Guard Post', RED), 423: ('Healer', PURPLE), 424: ('Hunters Guild', BLUE), 425: ('Inn', GREEN), 426: ('Jail', RED), 427: ('Jeweler', OAK), 428: ('Knights Guild', BLUE), 429: ('Library', PURPLE),
        430: ('Mages Guild', BLUE), 431: ('Magician', PURPLE), 432: ('Merchants Guild', BLUE), 433: ('Miners Guild', BLUE), 434: ('Museum', OAK), 435: ('News', OAK), 436: ('Park', GREEN), 437: ('Provi- sioner', GREEN),
        438: ('Real Estate', OAK), 439: ('Sailors Guild', BLUE), 440: ('Stables', OAK), 441: ('Ship- wright', OAK), 442: ('Tailor', OAK), 443: ('Tailors Guild', BLUE), 444: ('Tavern', GREEN), 445: ('Teleports', PURPLE),
        446: ('Theatre', RED), 447: ('Thieves Guild', BLUE), 448: ('Tinker', OAK), 449: ('Trading Post', GREEN), 450: ('Training', RED), 451: ('Voodoo', PURPLE), 452: ('Warriors Guild', BLUE)}
WELCOME = {453: 'CastleFall', 454: 'GreatHill', 455: 'WoodHill', 456: '', 457: 'ValenFall', 458: 'DarkRoam', 459: 'AngelMoor'}
GATE = {461: 'Valen', 462: 'Valenfall', 463: 'WoodHill'}
ROAD = {18: ('Village', 1), 19: ('Village', -1), 460: ('Docks', 1)}
STONE = {464: ('Tree Of Wisdom', 0), 465: ('CastleFall', 1), 466: ('Angelmoor', 1), 467: ('Valen', -1), 468: ('Angel Cry', 1), 469: ('Outskirts', 1)}
BOARD = {470: ('Bridge Of Bondage', 'This bridge goes all the way to the elven continent, to Valen', 1), 471: ('Beware!', 'This area is infested by cyclopses', 0), 472: ('Dark Elves Begone!', 'You are not wanted around this place', 0),
         473: ('Palace Menath', 'Home of his Majesty the Emperor of Menath. Criminals begone!', 0), 474: ('Fort Cabboth', 'Under control of the human army leader General Krumins', 0), 475: ('Dead Monkey', 'Ale and wine sold at ship', 0)}
POSTED = {482: ('Army Fort', 'up'), 483: ('CastleFall', 'down'), 484: ('CastleFall', 1), 485: ('CastleFall', 'up'), 486: ('Angelmoor', -1), 487: ('Angelmoor', 1), 488: ('Welcome to CastleFall', 'Protected by the royal army'), 489: ('Market', 1)}
NOTE = {779: 'Clans', 780: 'Info', 772: 'Notices'}


def wood(w, h, c, along=1, seed=0):
    """Planks with grain, lit from the top. Sizes in pixels."""
    a = R.standard_normal((h + 8, w + 8)); g = gaussian_filter(a, (.5, 5) if along else (5, .5))[4:-4, 4:-4]; g = g / g.std()
    k = gaussian_filter(R.standard_normal((h + 8, w + 8)), 3)[4:-4, 4:-4]; k = k / k.std()
    t = 1 + g * .07 + k * .035
    return np.clip(np.array(c, float)[None, None] * t[..., None], 8, 255)


def board(im, x, y, w, h, c, rim=(206, 164, 78), planks=True, cut=3):
    """A painted board with a raised rim. cut: how much the corners are cut off."""
    a = wood(w, h, c)
    yy, xx = np.mgrid[0:h, 0:w]
    if planks:
        for s in range(11, h - 5, 11):
            a[s] *= .68; a[min(s + 1, h - 1)] *= 1.12
    a *= (1.10 - .22 * yy / h)[..., None]
    m = np.minimum(xx, w - 1 - xx) + np.minimum(yy, h - 1 - yy) >= cut
    ring = m & ~binary_erosion(m, iterations=1, border_value=0); inner = binary_erosion(m, iterations=1) & ~binary_erosion(m, iterations=3)
    rr = np.array(rim, float)
    a[inner] = rr * (1.1 - .45 * ((xx[inner] + yy[inner]) / (w + h)))[:, None]
    groove = binary_erosion(m, iterations=3) & ~binary_erosion(m, iterations=4); a[groove] *= .55
    a[ring] = np.array([34, 22, 14])
    out = np.dstack([np.clip(a, 9, 255), m * 255.]).astype(np.uint8)
    im.alpha_composite(Image.fromarray(out), (x, y))


def post(im, x, y, w, h, c=(110, 72, 40)):
    a = wood(w, h, c, 0); s = np.linspace(1.25, .6, w)[None, :, None]; a = np.clip(a * s, 9, 255); a[:, 0] = a[:, -1] = (34, 22, 14)
    im.paste(Image.fromarray(a.astype(np.uint8)), (x, y))


def chain(im, x, y, n):
    p = im.load()
    for k in range(n):
        p[x, y + k] = ((176, 176, 184, 255), (74, 74, 82, 255))[k % 2]; p[x + 1, y + k] = ((96, 96, 104, 255), (44, 44, 50, 255))[k % 2]


def wrap(d, words, f, width):
    lines, cur = [], ''
    for w in words.split():
        t = (cur + ' ' + w).strip()
        if d.textlength(t, font=f) <= width or not cur: cur = t
        else: lines.append(cur); cur = w
    return lines + [cur]


def text(im, box, s, size, colour=(250, 236, 200), least=8, every=False, font=FONT, dark=(24, 14, 8)):
    """Write s centred in the box at the largest size that fits."""
    x0, y0, x1, y1 = box; d = ImageDraw.Draw(im)
    for z in range(size, least - 1, -1):
        f = ImageFont.truetype(font, z); L = s.split() if every else wrap(d, s, f, x1 - x0); lh = z + (1 if z < 12 else 2)
        if len(L) * lh <= y1 - y0 + 2 and max(d.textlength(l, font=f) for l in L) <= x1 - x0: break
    y = y0 + ((y1 - y0) - len(L) * lh) / 2
    for l in L:
        x = x0 + ((x1 - x0) - d.textlength(l, font=f)) / 2
        for o in ((1, 1), (0, 1), (1, 0)): d.text((round(x) + o[0], round(y) + o[1]), l, font=f, fill=dark)
        d.text((round(x), round(y)), l, font=f, fill=colour); y += lh


def arrow(im, cx, cy, n, way, c=(250, 236, 200)):
    d = ImageDraw.Draw(im)
    dx, dy = {1: (1, 0), -1: (-1, 0), 'up': (0, -1), 'down': (0, 1)}[way]
    for o, col in ((1, (24, 14, 8)), (0, c)):
        a, b = (cx - dx * n + o, cy - dy * n + o), (cx + dx * n + o, cy + dy * n + o); d.line([a, b], fill=col, width=3)
        d.polygon([(b[0] + dx * 7, b[1] + dy * 7), (b[0] - dy * 6, b[1] - dx * 6), (b[0] + dy * 6, b[1] + dx * 6)], fill=col)


def done(g, im):
    a = np.array(im); a[..., 3] = (a[..., 3] > 127) * 255; on = a[..., 3] > 0
    low = on & (a[..., :3].max(-1) < 9); a[low, :3] = 9; a[~on] = 0
    Image.fromarray(a).save(f"{B}assets/graphics/grh{G[str(g)]['file_num']}.png", optimize=True)


def main():
    new = lambda g: Image.new('RGBA', (G[str(g)]['pixel_width'], G[str(g)]['pixel_height']))
    for g, (s, c) in SHOP.items():
        im = new(g); two = ' ' in s                          # 63 x 90
        post(im, 28, 0, 7, 90); post(im, 27, 84, 9, 6, (84, 56, 32))
        beam = Image.new('RGBA', (58, 6)); a = np.clip(wood(58, 6, (116, 76, 42)) * np.linspace(1.3, .6, 6)[:, None, None], 9, 255); a[0] = a[-1] = a[:, 0] = a[:, -1] = (34, 22, 14); beam.paste(Image.fromarray(a.astype(np.uint8)))
        im.alpha_composite(beam, (2, 3)); chain(im, 8, 9, 6); chain(im, 53, 9, 6)
        board(im, 0, 14, 63, 34, c); text(im, (5, 18, 58, 44), s, 15, least=9, every=two)
        done(g, im)
    for g, s in WELCOME.items():
        im = new(g); post(im, 4, 2, 5, 38); post(im, 73, 2, 5, 38); board(im, 0, 4, 82, 27, OAK)
        if s: text(im, (4, 6, 78, 16), 'Welcome to', 8, (232, 206, 150)); text(im, (4, 14, 78, 29), s, 12)
        done(g, im)
    for g, s in GATE.items():
        im = new(g); post(im, 6, 4, 9, 141); post(im, 127, 4, 9, 141); board(im, 0, 10, 142, 40, GREEN); text(im, (6, 13, 136, 27), 'Welcome to', 11, (232, 206, 150)); text(im, (6, 24, 136, 48), s, 19); done(g, im)
    for g, (s, way) in ROAD.items():
        im = new(g); post(im, 32, 0, 6, 57); d = Image.new('RGBA', (70, 20)); board(d, 0, 0, 70, 20, OAK, planks=False, cut=2); a = np.array(d)
        for y in range(20):                                   # cut to a point on the side it shows
            n = int(abs(y - 9.5) * .9); a[y, (slice(70 - n, 70) if way > 0 else slice(0, n))] = 0
        im.alpha_composite(Image.fromarray(a), (0, 5)); text(im, (6, 6, 62, 23) if way > 0 else (9, 6, 66, 23), s, 13); done(g, im)
    for g, (s, way) in STONE.items():
        w, h = 115, 135; im = new(g); yy, xx = np.mgrid[0:h, 0:w]; n = gaussian_filter(R.standard_normal((h, w)), 5); n = n / n.std()
        r = np.hypot((xx - 57) / 42, np.minimum(yy - 52, 0) / 46) + n * .025; m = (r < 1) & (yy > 6) & (yy < 131 + n); z = gaussian_filter(m.astype(float), 5); gy, gx = np.gradient(z)
        f = gaussian_filter(R.standard_normal((h, w)), .8); f = f / f.std(); t = 1 + (gx + gy) * 6 + f * .06 + n * .05
        a = np.clip(np.array([138, 138, 132.]) * t[..., None], 12, 255); moss = (n > .9) & (yy > 60); a[moss] = a[moss] * .55 + np.array([62, 92, 42]) * .45
        edge = m & ~binary_erosion(m, iterations=2); a[edge] *= .4; im = Image.fromarray(np.dstack([np.clip(a, 10, 255), m * 255.]).astype(np.uint8))
        if way: text(im, (20, 26, 95, 44), 'To', 13, (240, 238, 228)); text(im, (18, 42, 97, 66), s, 17, (240, 238, 228)); arrow(im, 57, 86, 22, way, (240, 238, 228))
        else: text(im, (20, 26, 95, 100), s, 20, (240, 238, 228))
        done(g, im)
    for g, (t, s, way) in BOARD.items():
        im = new(g); w, h = im.size; board(im, 0, 0, w, h, OAK); cut = 24 if w < 90 or len(t) > 14 else 20
        text(im, (6, 5, w - 6, 5 + cut), t, 13, (255, 216, 120)); text(im, (6, 7 + cut, w - 6, h - (22 if way else 5)), s, 11, least=7)
        if way: arrow(im, w // 2 - 3, h - 14, 18, way)
        done(g, im)
    for g, (t, way) in POSTED.items():
        im = new(g); post(im, 6, 40, 9, 78); post(im, 86, 40, 9, 78); board(im, 0, 0, 101, 70, OAK)
        if g == 488: text(im, (6, 6, 95, 38), t, 14, (255, 216, 120)); text(im, (6, 38, 95, 66), way, 11)
        else: text(im, (6, 6, 95, 40 if ' ' in t else 34), t, 17); arrow(im, 50 - (4 if way == 1 else -4 if way == -1 else 0), 52, 20 if way in (1, -1) else 6, way)
        done(g, im)
    for g, s in NOTE.items():
        im = new(g); post(im, 3, 20, 5, 28); post(im, 28, 20, 5, 28); board(im, 0, 0, 36, 36, OAK, planks=False, cut=2); d = ImageDraw.Draw(im); d.rectangle([5, 5, 30, 30], fill=(226, 212, 178)); d.line([(5, 30), (30, 30), (30, 5)], fill=(160, 140, 104))
        text(im, (5, 5, 31, 17), s, 10, (92, 44, 24), least=6, dark=(214, 198, 160))
        for y in (19, 22, 25): d.line([(8, y), (27 - (y * 7) % 9, y)], fill=(146, 126, 98))
        d.point([(18, 4), (17, 4)], fill=(190, 40, 34)); done(g, im)


main()
