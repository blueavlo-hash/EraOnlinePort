"""Draw EraOnline/assets/world_map.png, one pixel per tile, from the map files and
world_layout.json. Run it again after changing an outdoor map."""
import json,os
from functools import lru_cache
from PIL import Image
B=os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','EraOnline','').replace('\\','/')
E=json.load(open(B+'data/grh_data.json'))['entries']
files={f.lower():f for f in os.listdir(B+'assets/graphics')}
@lru_cache(None)
def sheet(n):
    f=files.get(f'grh{n}.png'); return Image.open(B+'assets/graphics/'+f).convert('RGBA') if f else None
@lru_cache(None)
def spr(g):
    e=E.get(str(int(g)))
    if e and e['num_frames']>1: e=E.get(str(int(e['frames'][0])))
    if not e: return None
    s=sheet(int(e['file_num']))
    return s.crop((e['sx'],e['sy'],e['sx']+int(e['pixel_width']),e['sy']+int(e['pixel_height']))) if s else None
def mp(i): return json.load(open(f'{B}data/maps/map_{i}.json'))['tiles']
@lru_cache(None)
def avg(gr):
    s=spr(gr)
    if s is None: return None
    px=[p for p in s.getdata() if p[3]>12 and p[:3]!=(0,0,0)]
    if not px: return None
    n=len(px); return tuple(sum(p[i] for p in px)/n for i in range(3)),n/(s.width*s.height)
L=json.load(open(B+'data/world_layout.json')); sea=tuple(int(u*.55) for u in avg(3500)[0]); im=Image.new('RGB',(L['columns']*100,L['rows']*100),sea); P=im.load()
op={tuple(o) for o in L['open']}
for k,(cx,cy) in L['cells'].items():
    for key,t in mp(k).items():
        y,x=map(int,key.split(',')); la=t.get('layers',[0,0]); c=(46,66,36)
        a=avg(la[0]) if la and la[0]>0 else None
        if a and a[1]>.05: c=a[0]
        b=avg(la[1]) if len(la)>1 and la[1]>0 else None
        if b and b[1]>.5: c=tuple(u*.55+v*.45 for u,v in zip(c,b[0]))
        if t.get('blocked') and (int(k),x,y) not in op: c=tuple(u*.55 for u in c)
        P[cx*100+x-1,cy*100+y-1]=tuple(int(u) for u in c)
im.save(B+'assets/world_map.png',optimize=True)
