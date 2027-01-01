package world

import (
	"context"
	"math/rand"
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

func marketWorld(t *testing.T, names ...string) (*World, []*Player) {
	t.Helper()
	w := realWorld(t)
	d, err := db.Open(t.TempDir()+"/m.db", 4)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	w.db = d
	ctx := context.Background()
	if err := d.CreateAccount(ctx, "tester", "password1"); err != nil {
		t.Fatal(err)
	}
	account, err := d.VerifyAccount(ctx, "tester", "password1")
	if err != nil {
		t.Fatal(err)
	}
	acc := account.ID
	if err := w.openMarket(ctx); err != nil {
		t.Fatal(err)
	}
	w.addNPC(&gamedata.NPCData{Name: "a banker", MinHP: 10, MaxHP: 10}, 20, 51, 50)
	var ps []*Player
	for i, n := range names {
		if err := d.CreateChar(ctx, acc, n, ClassWarrior, 1, 1, 20, 50, 50); err != nil {
			t.Fatal(err)
		}
		cd, err := d.LoadChar(ctx, acc, n)
		if err != nil {
			t.Fatal(err)
		}
		p := hero(w, int32(i+1), ClassWarrior, 20, 50, 50)
		p.charDBID, p.AccountID, p.CharName, p.Gold = cd.ID, acc, n, 100000
		ps = append(ps, p)
	}
	return w, ps
}

func m(w *World, p *Player, f func(*proto.Writer)) {
	wr := proto.NewWriter(32)
	f(wr)
	w.handleMarket(p, wr.Bytes())
}

func sell(w *World, p *Player, slot, amount, kind, price, buyout int) {
	m(w, p, func(wr *proto.Writer) {
		wr.WriteU8(opSell)
		wr.WriteU8(uint8(slot))
		wr.WriteU16(uint16(amount))
		wr.WriteU8(uint8(kind))
		wr.WriteI32(int32(price))
		wr.WriteI32(int32(buyout))
		wr.WriteU8(24)
	})
}

func two(w *World, p *Player, op uint8, id int64, amount int) {
	m(w, p, func(wr *proto.Writer) {
		wr.WriteU8(op)
		wr.WriteI32(int32(id))
		wr.WriteU16(uint16(amount))
	})
}

func bid(w *World, p *Player, id int64, gold int) {
	m(w, p, func(wr *proto.Writer) { wr.WriteU8(opBid); wr.WriteI32(int32(id)); wr.WriteI32(int32(gold)) })
}

func order(w *World, p *Player, obj, amount, price int) {
	m(w, p, func(wr *proto.Writer) {
		wr.WriteU8(opOrder)
		wr.WriteI16(int16(obj))
		wr.WriteU16(uint16(amount))
		wr.WriteI32(int32(price))
	})
}

func collect(w *World, p *Player) {
	m(w, p, func(wr *proto.Writer) { wr.WriteU8(opCollect); wr.WriteI32(0) })
}

func expire(w *World) {
	for _, l := range w.market {
		l.Expires = time.Now().Unix() - 1
	}
	w.regenTicks = 0
	w.tickMarket()
}

func TestMarketSale(t *testing.T) {
	w, ps := marketWorld(t, "Ann", "Bob")
	a, b := ps[0], ps[1]
	sell(w, a, give(t, w, a, steelObj, 100), 80, kindSale, 10, 0)
	if a.countItem(steelObj) != 20 || a.Gold != 100000-8 || len(w.market) != 1 {
		t.Fatalf("listing: %d steel, %d gold, %d listed", a.countItem(steelObj), a.Gold, len(w.market))
	}
	two(w, a, opBuy, 1, 5)
	if a.countItem(steelObj) != 20 {
		t.Fatal("bought their own")
	}
	two(w, b, opBuy, 1, 30)
	if b.countItem(steelObj) != 30 || b.Gold != 99700 || w.market[1].Amount != 50 {
		t.Fatal("partial purchase")
	}
	two(w, b, opBuy, 1, 60000)
	if b.countItem(steelObj) != 80 || b.Gold != 99200 || len(w.market) != 0 {
		t.Fatal("rest of the purchase")
	}
	collect(w, a)
	collect(w, a) // nothing twice
	if a.Gold != 100000-8+285+475 {
		t.Fatalf("seller has %d", a.Gold)
	}
	if avg, n, _ := w.db.PriceHistory(context.Background(), steelObj, 0); avg != 10 || n != 2 {
		t.Fatalf("history %d %d", avg, n)
	}
}

func TestMarketAuction(t *testing.T) {
	w, ps := marketWorld(t, "Ann", "Bob", "Cid")
	a, b, c := ps[0], ps[1], ps[2]
	i := give(t, w, a, 71, 1)
	a.Inventory[i].Enchant = 3<<4 | 1
	sell(w, a, i, 1, kindAuction, 1000, 9000)
	bid(w, b, 1, 999)
	bid(w, b, 1, 1000)
	bid(w, c, 1, 1049) // 5% more is the least
	if b.Gold != 99000 || c.Gold != 100000 {
		t.Fatal("first bids")
	}
	bid(w, c, 1, 2000)
	collect(w, b)
	if b.Gold != 100000 || c.Gold != 98000 {
		t.Fatalf("outbid: %d %d", b.Gold, c.Gold)
	}
	two(w, a, opCancel, 1, 0)
	if len(w.market) != 1 {
		t.Fatal("took back an auction with a bid")
	}
	expire(w)
	collect(w, c)
	collect(w, a)
	got := false
	for _, s := range c.Inventory {
		got = got || s != nil && s.ObjIndex == 71 && s.Enchant == 3<<4|1
	}
	if !got || a.Gold != 100000-10+1900 || len(w.market) != 0 {
		t.Fatalf("end of auction: %v %d", got, a.Gold)
	}
	// Buying it outright with your own bid on it costs the difference.
	j := -1
	for k, s := range c.Inventory {
		if s != nil && s.ObjIndex == 71 {
			j = k
		}
	}
	sell(w, c, j, 1, kindAuction, 100, 500)
	bid(w, b, w.lastListing, 200)
	two(w, b, opBuy, w.lastListing, 1)
	if b.Gold != 99500 {
		t.Fatalf("buyout: %d", b.Gold)
	}
}

func TestMarketOffer(t *testing.T) {
	w, ps := marketWorld(t, "Ann", "Bob")
	a, b := ps[0], ps[1]
	order(w, a, oreObj, 50, 12)
	if a.Gold != 99400 {
		t.Fatal("gold not held")
	}
	give(t, w, b, oreObj, 20)
	two(w, b, opFill, 1, 50)
	if b.Gold != 100000+228 || b.countItem(oreObj) != 0 || w.market[1].Amount != 30 {
		t.Fatalf("fill: %d %d", b.Gold, w.market[1].Amount)
	}
	expire(w)
	collect(w, a)
	if a.Gold != 99400+360 || a.countItem(oreObj) != 20 {
		t.Fatalf("offer ran out: %d %d", a.Gold, a.countItem(oreObj))
	}
	order(w, a, oreObj, 65535, 1_000_000_000) // must not overflow
	order(w, a, oreObj, 5, -3)
	if a.Gold != 99760 || len(w.market) != 0 {
		t.Fatal("nonsense offer accepted")
	}
}

// A failed save must change nothing, in memory or on disk.
func TestMarketFailedSave(t *testing.T) {
	w, ps := marketWorld(t, "Ann")
	a := ps[0]
	i := give(t, w, a, steelObj, 50)
	w.db.Close()
	sell(w, a, i, 50, kindSale, 10, 0)
	if a.countItem(steelObj) != 50 || a.Gold != 100000 || len(w.market) != 0 {
		t.Fatal("half a deal happened")
	}
}

// Whatever people do in whatever order, the server restarting at any moment:
// steel is never made or lost, and gold only ever leaves as fees and tax.
func TestMarketNeverDuplicates(t *testing.T) {
	w, ps := marketWorld(t, "Ann", "Bob", "Cid")
	ctx := context.Background()
	for _, p := range ps {
		give(t, w, p, steelObj, 1000)
		if err := w.savePlayer(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	count := func() (steel, gold int) {
		all, err := w.db.LoadMarket(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range all {
			switch l.Kind {
			case kindOrder:
				gold += l.Amount * l.Price
			default:
				steel += l.Amount
				if l.BidderID != 0 {
					gold += l.Price
				}
			}
		}
		for _, p := range ps {
			cd, err := w.db.LoadChar(ctx, p.AccountID, p.CharName)
			if err != nil {
				t.Fatal(err)
			}
			gold += cd.Gold
			for _, s := range cd.Inventory {
				if s != nil && s.ObjIndex == steelObj {
					steel += s.Amount
				}
			}
			box, _ := w.db.LoadBox(ctx, p.charDBID)
			for _, b := range box {
				gold += b.Gold
				if b.ObjIndex == steelObj {
					steel += b.Amount
				}
			}
			if cd.Gold != p.Gold {
				t.Fatalf("%s: %d in memory, %d saved", p.CharName, p.Gold, cd.Gold)
			}
		}
		return
	}
	_, before := count()
	for i := 0; i < 600; i++ {
		p := ps[rand.Intn(3)]
		id := int64(rand.Intn(int(w.lastListing) + 1))
		slot := 0
		for k, s := range p.Inventory {
			if s != nil && s.ObjIndex == steelObj {
				slot = k
			}
		}
		switch rand.Intn(8) {
		case 0:
			sell(w, p, slot, 1+rand.Intn(200), kindSale, 1+rand.Intn(20), 0)
		case 1:
			sell(w, p, slot, 1+rand.Intn(200), kindAuction, 1+rand.Intn(900), rand.Intn(3000))
		case 2:
			order(w, p, steelObj, 1+rand.Intn(100), 1+rand.Intn(20))
		case 3:
			two(w, p, opBuy, id, 1+rand.Intn(200))
		case 4:
			bid(w, p, id, 1+rand.Intn(3000))
		case 5:
			two(w, p, opFill, id, 1+rand.Intn(200))
		case 6:
			two(w, p, opCancel, id, 0)
		case 7:
			collect(w, p)
		}
		if i%97 == 0 {
			expire(w)
		}
		if i%50 == 0 {
			steel, gold := count()
			if steel != 3000 || gold > before {
				t.Fatalf("step %d: %d steel, %d gold (was %d)", i, steel, gold, before)
			}
			before = gold
			if err := w.openMarket(ctx); err != nil { // as after a restart
				t.Fatal(err)
			}
		}
	}
	t.Logf("%d listings made, gold left after fees and tax: %d of 300000", w.lastListing, before)
}

func TestMarketNeedsABanker(t *testing.T) {
	w, ps := marketWorld(t, "Ann")
	a := ps[0]
	i := give(t, w, a, steelObj, 50)
	a.X = 10
	sell(w, a, i, 50, kindSale, 10, 0)
	if len(w.market) != 0 {
		t.Fatal("sold far from any banker")
	}
}

// Every list answer must be readable and sorted, however many there are.
func TestMarketBrowse(t *testing.T) {
	w, ps := marketWorld(t, "Ann", "Bob")
	for i := 0; i < 15; i++ {
		sell(w, ps[0], give(t, w, ps[0], steelObj, 1), 1, kindSale, 50-i, 0)
	}
	for page, want := range []int{12, 3} {
		drain(ps[1])
		m(w, ps[1], func(wr *proto.Writer) {
			wr.WriteU8(opBrowse)
			wr.WriteU8(0)
			wr.WriteU8(3)
			wr.WriteStr("STEEL")
			wr.WriteU8(0)
			wr.WriteU8(uint8(page))
		})
		for _, pk := range drain(ps[1]) {
			if pk.typ == proto.MsgSMarket && pk.payload[0] == ansList && int(pk.payload[4]) != want {
				t.Errorf("page %d has %d, want %d", page, pk.payload[4], want)
			}
		}
	}
}
