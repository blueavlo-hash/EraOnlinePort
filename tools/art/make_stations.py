"""Draw the crafting stations. See README.md."""
import json,sys,os
from functools import lru_cache
from PIL import Image
B=os.path.join(os.path.dirname(os.path.abspath(__file__)),'..','..','EraOnline','').replace('\\','/')
E=json.load(open(B+'data/grh_data.json'))['entries']
files={f.lower():f for f in os.listdir(B+'assets/graphics')}
@lru_cache(None)
def sheet(n):
    f=files.get(f'grh{n}.png'); return Image.open(B+'assets/graphics/'+f).convert('RGBA') if f else None
from PIL import ImageDraw
import math,random
from PIL import ImageFilter,ImageChops,ImageEnhance
K=4
def tex(f,w,h,bright=1.0,col=1.0,scale=1.0,off=(0,0)):
    t=sheet(f).convert('RGB')
    if scale!=1: t=t.resize((max(1,int(t.width*scale)),max(1,int(t.height*scale))),Image.LANCZOS)
    o=Image.new('RGB',(w,h))
    for y in range(-off[1],h,t.height):
        for x in range(-off[0],w,t.width): o.paste(t,(x,y))
    return ImageEnhance.Brightness(ImageEnhance.Color(o).enhance(col)).enhance(bright)
def mask(w,h,fn):
    m=Image.new('L',(w*K,h*K),0); fn(ImageDraw.Draw(m)); return m.resize((w,h),Image.LANCZOS)
def poly(w,h,pts): return mask(w,h,lambda d:d.polygon([(x*K,y*K) for x,y in pts],fill=255))
def grad(w,h,f):
    g=Image.new('L',(w,h)); p=g.load()
    for y in range(h):
        for x in range(w): p[x,y]=max(0,min(255,int(f(x,y))))
    return g
def shade(img,f):           # f: 1 = unchanged
    w,h=img.size; g=grad(w,h,lambda x,y:f(x,y)*128); px=img.load(); q=g.load()
    for y in range(h):
        for x in range(w): px[x,y]=tuple(min(255,int(c*q[x,y]/128)) for c in px[x,y][:3])
    return img
def put(im,src,m): im.paste(src.convert('RGBA'),(0,0),m)
def line(im,pts,c,w=1): ImageDraw.Draw(im).line(pts,fill=c+(255,),width=w)
def finish(im):             # hard edges, dark outline, no pure black (the game reads that as see-through)
    a=im.getchannel('A').point(lambda v:255 if v>110 else 0); o=ImageChops.subtract(a,a.filter(ImageFilter.MinFilter(3)))
    px=im.load(); A=a.load(); O=o.load()
    for y in range(im.height):
        for x in range(im.width):
            r,g,b,_=px[x,y]
            if not A[x,y]: px[x,y]=(0,0,0,0); continue
            if O[x,y] or x in(0,im.width-1) or y in(0,im.height-1): r,g,b=int(r*.45),int(g*.45),int(b*.45)
            px[x,y]=(max(r,6),max(g,5),max(b,5),255)
    return im
fl=sheet(287)
def flame(n,w,h):            # four tongues that sway, four colours deep
    im=Image.new('RGBA',(w,h)); t=n*math.pi/2
    tong=[(.24,.58,.17,0),(.42,.95,.21,1.3),(.62,.82,.20,2.9),(.79,.52,.15,4.2)]
    for lay,(c,k,a) in enumerate([((176,34,10),1,235),((238,92,16),.80,255),((255,176,40),.57,255),((255,240,150),.32,255)]):
        def f(d):
            for cx,ht,wd,ph in tong:
                H=ht*k*h*(1+.13*math.sin(t+ph)); sw=w*.07*math.sin(t+ph*1.7); W=wd*w*(k*.55+.45)*(1 if k>.4 else .8); X=cx*w; L=[];R=[]
                for q in range(13):
                    u=q/12; r=W*(math.sin(math.pi*min(1,.38+u*.62))**.9)*(1-u**3); x=X+sw*u*u+w*.03*math.sin(u*6+t+ph); y=h-1-H*u
                    L.append(((x-r)*K,y*K)); R.append(((x+r)*K,y*K))
                d.polygon(L+R[::-1],fill=255)
            d.ellipse([w*(.5-.36*k)*K,(h-h*.3*k)*K,w*(.5+.36*k)*K,(h+h*.1)*K],fill=255)
        m=mask(w,h,f).point(lambda v,a=a:v*a//255); im.paste(Image.new('RGBA',(w,h),c+(255,)),(0,0),m) if lay else im.paste(Image.new('RGBA',(w,h),c+(255,)),(0,0),m)
    return im
def glowing(im,box,m,n,fw,fh,fx,fy):  # fire inside an opening
    x0,y0,x1,y1=box; w,h=im.size; cx=(x0+x1)/2; k=(1,1.12,.95,1.06)[n]
    g=Image.new('RGB',(w,h)); p=g.load()
    for y in range(h):
        for x in range(w):
            d=max(0,1-math.hypot((x-cx)/((x1-x0)*.62),(y-y1)/((y1-y0)*1.05)))*k
            p[x,y]=(int(28+215*d),int(12+95*d*d),int(8+20*d*d))
    put(im,g,m)
    f=Image.new('RGBA',(w,h)); f.alpha_composite(flame(n,fw,fh),(fx,fy)); f.putalpha(ImageChops.multiply(f.getchannel('A'),m)); im.alpha_composite(f)
    r=random.Random(5)
    for _ in range((x1-x0)*2):   # coals
        x,y=r.randint(x0+1,x1-2),r.randint(y1-4,y1-1)
        if m.getpixel((x,y))>200: im.putpixel((x,y),r.choice([(70,20,10,255),(200,70,15,255),(255,150,40,255),(40,14,10,255)]))
def forge(n):
    w,h=76,96; im=Image.new('RGBA',(w,h))
    round_=lambda x0,x1:lambda x,y:1.12-.55*abs((x-(x0+x1)/2)/((x1-x0)/2))**2
    st=lambda b,s=.55,off=(0,0):tex(41,w,h,b,.55,s,off)
    put(im,shade(st(1.0),round_(27,49)),poly(w,h,[(27,4),(49,4),(49,34),(27,34)]))            # chimney
    put(im,st(1.25,.55,(3,2)),poly(w,h,[(24,2),(52,2),(52,8),(24,8)])); line(im,[(24,9),(51,9)],(50,50,44))
    put(im,tex(247,w,h,.16,0),poly(w,h,[(29,0),(47,0),(47,3),(29,3)]))
    put(im,shade(st(.95,.55,(5,4)),lambda x,y:1.15-.5*abs((x-38)/30)**2-.12*(y-30)/18),poly(w,h,[(27,28),(49,28),(67,50),(9,50)]))   # hood
    put(im,shade(st(1.0,.7,(0,3)),lambda x,y:1.05-.28*abs((x-38)/36)**2-.25*(y-56)/40),poly(w,h,[(3,54),(73,54),(73,95),(3,95)]))    # hearth
    put(im,st(1.45,.6),poly(w,h,[(6,48),(70,48),(74,56),(2,56)])); line(im,[(2,57),(73,57)],(44,44,38))          # ledge
    arch=lambda a,b,t,bt:(lambda d:(d.pieslice([a*K,t*K,b*K,(t+(b-a))*K],180,360,fill=255),d.rectangle([a*K,(t+(b-a)/2)*K,b*K,bt*K],fill=255)))
    put(im,tex(81,w,h,.95,.8,.6),mask(w,h,arch(18,58,58,92)))                                     # brick surround
    for q in range(9):
        t=math.pi*(1+q/8); line(im,[(38+15*math.cos(t),78+15*math.sin(t)),(38+20*math.cos(t),78+20*math.sin(t))],(48,26,18))
    m=mask(w,h,arch(23,53,63,91)); glowing(im,(23,63,53,91),m,n,28,25,24,65)
    line(im,[(18,92),(58,92)],(150,148,134)); line(im,[(18,93),(58,93)],(60,58,50))
    return finish(im)
def steel(w,h,c=(112,116,124)): return Image.new('RGB',(w,h),c)
def anvil():
    w,h=46,46; im=Image.new('RGBA',(w,h));
    bark=Image.new('RGB',(w,h)); p=bark.load(); r=random.Random(2); col=[r.uniform(.72,1.1) for _ in range(w)]
    for y in range(h):
        for x in range(w): k=col[x]*(1.12-.55*abs((x-22)/14)**2)*r.uniform(.93,1.05); p[x,y]=(int(128*k),int(84*k),int(44*k))
    put(im,bark,mask(w,h,lambda d:(d.rectangle([10*K,29*K,35*K,41*K],fill=255),d.ellipse([10*K,37*K,35*K,45*K],fill=255))))
    top=Image.new('RGB',(w,h),(186,140,84)); d=ImageDraw.Draw(top)
    for q in(10,7,4,2): d.ellipse([22.5-q,28-q*.28,22.5+q,28+q*.28],outline=(140,98,54))
    put(im,top,mask(w,h,lambda d:d.ellipse([10*K,24*K,35*K,33*K],fill=255)))
    line(im,[(11,38),(34,38)],(70,72,78),2); line(im,[(11,37),(34,37)],(150,152,158))               # iron band
    body=shade(steel(w,h,(92,96,106)),lambda x,y:1.2-.035*(y-10)-.35*abs((x-23)/22)**2)
    put(im,body,poly(w,h,[(13,12),(36,12),(36,17),(29,19),(28,24),(33,27),(34,30),(12,30),(13,27),(18,24),(17,19),(13,17)]))  # waist and foot
    put(im,shade(steel(w,h,(104,108,118)),lambda x,y:1.15-.05*(y-9)),poly(w,h,[(14,9),(14,17),(8,15.5),(3,12.5),(1,9.5)]))     # horn
    put(im,shade(steel(w,h,(104,108,118)),lambda x,y:1.1-.04*(y-9)),poly(w,h,[(14,10),(43,10),(43,16),(14,16)]))
    put(im,shade(steel(w,h,(190,196,206)),lambda x,y:.92+.2*((x+y)%9==0)+.006*x),poly(w,h,[(16,5),(43,5),(43,11),(1,10.5),(5,8),(12,7)]))   # bright face
    d=ImageDraw.Draw(im); d.rectangle([37,7,39,8],fill=(50,52,58,255))
    return finish(im)
def stove(n):
    w,h=70,82; im=Image.new('RGBA',(w,h)); d=ImageDraw.Draw(im)
    put(im,shade(steel(w,h,(74,76,84)),lambda x,y:1.45-.95*abs((x-54)/6)**1.5),poly(w,h,[(49,2),(59,2),(59,38),(49,38)]))       # flue
    for y in(3,18,31): d.rectangle([48,y,60,y+2],fill=(120,122,132,255)); d.line([(48,y+3),(60,y+3)],fill=(40,42,48,255))
    br=lambda b,o=(0,0):tex(81,w,h,b,.85,.62,o)
    put(im,shade(br(1.15),lambda x,y:1.08-.3*abs((x-35)/34)**2-.2*(y-50)/30),poly(w,h,[(2,46),(68,46),(68,81),(2,81)]))         # brick range
    put(im,shade(steel(w,h,(66,68,76)),lambda x,y:1.25-.03*(y-34)),poly(w,h,[(6,34),(64,34),(69,47),(1,47)]))                # iron top
    d.line([(1,48),(68,48)],fill=(132,134,144,255)); d.line([(1,49),(68,49)],fill=(34,34,40,255))
    for cx in(20,48): d.ellipse([cx-9,37,cx+9,45],fill=(40,40,46,255),outline=(104,106,116,255)); 
    hot=(1,.8,1.1,.9)[n]; d.ellipse([41,38,55,44],fill=(int(150*hot),int(46*hot),18,255))
    cop=shade(Image.new('RGB',(w,h),(176,96,48)),lambda x,y:1.35-.75*abs((x-17)/12)**1.6)                                     # copper pot
    put(im,cop,mask(w,h,lambda q:(q.rectangle([9*K,25*K,30*K,37*K],fill=255),q.ellipse([9*K,32*K,30*K,42*K],fill=255))))
    d.ellipse([8,21,31,29],fill=(206,124,70,255),outline=(112,58,26,255)); d.ellipse([11,22,28,27],fill=(120,70,34,255))
    for x,y in((14,24),(19,23),(23,25),(17,25)): d.point((x+n%2,y),fill=(226,180,110,255))
    d.rectangle([5,27,8,29],fill=(112,58,26,255)); d.rectangle([31,27,34,29],fill=(112,58,26,255))
    for x0,x1 in((7,31),(39,63)):                                                                                             # doors
        d.rectangle([x0-1,53,x1+1,76],fill=(50,50,57,255),outline=(112,114,124,255))
        if x0==7:
            m=mask(w,h,lambda q:q.rounded_rectangle([(x0+3)*K,56*K,(x1-3)*K,72*K],3*K,fill=255)); glowing(im,(x0+3,56,x1-3,72),m,n,18,15,10,57); d=ImageDraw.Draw(im)
            for x in range(x0+6,x1-3,4): d.line([(x,56),(x,72)],fill=(44,44,50,255))
        else:
            d.rectangle([x0+2,56,x1-2,73],fill=(62,63,71,255),outline=(36,36,42,255)); d.rectangle([x0+6,63,x1-6,65],fill=(168,140,70,255)); d.line([(x0+6,66),(x1-6,66)],fill=(84,66,30,255))
    return finish(im)
def camp(n):
    w,h=40,42; im=Image.new('RGBA',(w,h)); d=ImageDraw.Draw(im); r=random.Random(4)
    ring=[(20+16*math.cos(t),33+7*math.sin(t)) for t in [i*math.pi/5+.2 for i in range(10)]]
    def rock(x,y):
        c=r.randint(104,138); d.ellipse([x-4,y-3,x+4,y+4],fill=(c//2,c//2,c//2,255)); d.ellipse([x-4,y-4,x+3,y+2],fill=(c,c,c-6,255)); d.line([(x-2,y-3),(x+1,y-3)],fill=(c+45,c+45,c+38,255))
    for x,y in sorted(ring,key=lambda p:p[1]):
        if y<33: rock(x,y)
    d.ellipse([8,28,32,38],fill=(44,32,26,255))
    lg=sheet(911).convert('RGBA'); p=lg.load()
    for y in range(32):
        for x in range(32):
            if p[x,y][:3]==(0,0,0): p[x,y]=(0,0,0,0)
    lg=lg.resize((26,20),Image.LANCZOS); im.alpha_composite(lg,(7,20)); im.alpha_composite(flame(n,24,30),(8,3)); d=ImageDraw.Draw(im)
    for x,y in sorted(ring,key=lambda p:p[1]):
        if y>=33: rock(x,y)
    return finish(im)
def strip(fs):
    o=Image.new('RGBA',(sum(f.width for f in fs),fs[0].height)); x=0
    for f in fs: o.paste(f,(x,0)); x+=f.width
    return o
ART={2023:[forge(n) for n in range(4)],2024:[anvil()],2025:[stove(n) for n in range(4)],2026:[camp(n) for n in range(4)]}
if __name__=='__main__':
    for k,fs in ART.items(): strip(fs).save(f'{B}assets/graphics/grh{k}.png',optimize=True)
