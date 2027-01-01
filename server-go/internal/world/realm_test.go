package world

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// ask sends C_REALM and returns what came back.
func ask(w *World, p *Player, op int, a, b string, n, m int) []packet {
	wr := proto.NewWriter(64)
	wr.WriteU8(uint8(op))
	wr.WriteStr(a)
	wr.WriteStr(b)
	wr.WriteI32(int32(n))
	wr.WriteI32(int32(m))
	drain(p)
	w.handleRealm(p, wr.Bytes())
	return drain(p)
}

// realmWorld is the open field with an outpost at 30,50, a town at 70,50 (both
// on map 20), two depots, and a database.
func realmWorld(t *testing.T, names ...string) (*World, []*Player) {
	t.Helper()
	w, ps := marketWorld(t, names...)
	w.gameData.Lands = []gamedata.LandDef{
		{ID: "mill", Name: "Old Mill", Kind: "outpost", Map: 20, X: 30, Y: 30, Level: 5, Guards: 2, Near: "town", Goods: plankObj, Amount: 10, Gold: 40},
		{ID: "town", Name: "Townsend", Kind: "town", Map: 20, X: 80, Y: 80, Level: 5, Guards: 2},
	}
	w.gameData.Depots = map[string]*gamedata.Depot{
		"a": {Name: "Aton", Map: 20, X: 50, Y: 50, Makes: []int{goodsMetal}},
		"b": {Name: "Beeham", Map: 20, X: 50, Y: 90, Wants: []int{goodsMetal}},
	}
	if err := w.openRealm(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, d := range w.gameData.Depots {
		def := *w.gameData.GetNPC(hawkerNPC)
		w.addNPC(&def, d.Map, d.X, d.Y)
	}
	for _, p := range ps {
		p.Level, p.MaxHP, p.HP = 20, 5000, 5000
		w.refreshGear(p)
	}
	return w, ps
}

func found(t *testing.T, w *World, p *Player, name, tag string, calling int) *Faction {
	t.Helper()
	ask(w, p, rpFound, name, tag, calling, 3)
	f := w.factionOf(p)
	if f == nil {
		t.Fatal("not founded: " + name)
	}
	return f
}

func put(w *World, p *Player, x, y int) { w.warpPlayer(p, 20, x, y); drain(p) }

func seconds(w *World, n int) {
	for i := 0; i < n; i++ {
		w.tickLands()
	}
}

func TestFactionLife(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Bob", "Cyd")
	a, b, c := ps[0], ps[1], ps[2]
	a.Level = 7
	if ask(w, a, rpFound, "Red Hand", "RED", callArms, 1); w.factionOf(a) != nil {
		t.Fatal("too young")
	}
	a.Level, a.Gold = 20, 2000
	if ask(w, a, rpFound, "Red Hand", "RED", callArms, 1); w.factionOf(a) != nil {
		t.Fatal("too poor")
	}
	a.Gold = 100000
	for _, bad := range [][2]string{{"x", "RED"}, {"Red Hand", "R"}, {"Red Hand", "R3D"}, {"Red <b>9", "RED"}} {
		if ask(w, a, rpFound, bad[0], bad[1], callArms, 1); w.factionOf(a) != nil {
			t.Fatal("accepted", bad)
		}
	}
	f := found(t, w, a, "red Hand", "red", callArms)
	if f.Name != "Red Hand" || f.Tag != "RED" || a.Gold != 100000-foundCost || a.tag != "RED" {
		t.Fatal(f.Name, f.Tag, a.Gold, a.tag)
	}
	if ask(w, b, rpFound, "Red hand", "XX", 0, 0); w.factionOf(b) != nil {
		t.Fatal("same name twice")
	}
	// Nobody gets in uninvited.
	if ask(w, b, rpJoin, "", "", 0, 0); w.factionOf(b) != nil {
		t.Fatal("joined uninvited")
	}
	ask(w, a, rpInvite, "", "", int(b.InstanceID), 0)
	ask(w, b, rpJoin, "", "", 0, 0)
	if w.factionOf(b) != f || b.tag != "RED" || w.rankOf(b) != rankRecruit {
		t.Fatal("did not join")
	}
	// Recruits may pay in, not take out, invite, send away or rise.
	ask(w, b, rpDeposit, "", "", 5000, 0)
	for _, op := range []int{rpWithdraw, rpInvite, rpKick, rpRank, rpRise, rpWar, rpMotto} {
		ask(w, b, op, "x", "", 100, 3)
	}
	if f.Gold != 5000 || b.Gold != 95000 || f.Motto != "" || len(f.Members) != 2 {
		t.Fatal("a recruit did too much", f.Gold, b.Gold)
	}
	for _, n := range []int{-5, 0, 1 << 30} {
		ask(w, b, rpDeposit, "", "", n, 0)
		ask(w, a, rpWithdraw, "", "", n, 0)
	}
	if f.Gold != 5000 {
		t.Fatal("odd sums of gold", f.Gold)
	}
	ask(w, a, rpWithdraw, "", "", 1000, 0)
	if f.Gold != 4000 || a.Gold != 100000-foundCost+1000 {
		t.Fatal("withdraw")
	}
	// Rising.
	if ask(w, a, rpRise, "", "", 0, 0); f.Tier != 0 {
		t.Fatal("rose without renown")
	}
	f.Renown = 500
	if ask(w, a, rpRise, "", "", 0, 0); f.Tier != 1 || f.Gold != 3000 {
		t.Fatal("did not rise", f.Tier, f.Gold)
	}
	// Handing over, leaving, and the last one out.
	if ask(w, a, rpLeave, "", "", 0, 0); w.factionOf(a) == nil {
		t.Fatal("the leader walked out")
	}
	ask(w, a, rpRank, "", "", int(b.charDBID), rankLeader)
	if w.rankOf(b) != rankLeader || w.rankOf(a) != rankOfficer {
		t.Fatal("not handed over")
	}
	if ask(w, a, rpKick, "", "", int(b.charDBID), 0); w.factionOf(b) == nil {
		t.Fatal("an officer sent the leader away")
	}
	ask(w, b, rpKick, "", "", int(a.charDBID), 0)
	if w.factionOf(a) != nil || a.tag != "" {
		t.Fatal("not sent away")
	}
	gold := b.Gold
	ask(w, b, rpLeave, "", "", 0, 0)
	if w.factionOf(b) != nil || len(w.realm.factions) != 0 || b.Gold != gold+3000 {
		t.Fatal("still there", len(w.realm.factions), b.Gold-gold)
	}
	found(t, w, c, "Red Hand", "RED", callMerchants) // the name is free again
}

func TestFactionsSurviveRestart(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Bob")
	a, b := ps[0], ps[1]
	f := found(t, w, a, "Red Hand", "RED", callArms)
	ask(w, a, rpInvite, "", "", int(b.InstanceID), 0)
	ask(w, b, rpJoin, "", "", 0, 0)
	ask(w, a, rpDeposit, "", "", 7000, 0)
	ask(w, a, rpMotto, "Hold fast", "", 0, 0)
	w.giveLand(w.realm.lands["mill"], f.ID)
	w.realm.lands["mill"].Stock = 3
	ask(w, a, rpBuyWagon, "", "", 1, 0)
	give(t, w, a, steelObj, 200)
	ask(w, a, rpPack, "", "", goodsMetal, 0)
	w.keep()
	if err := w.openRealm(context.Background()); err != nil {
		t.Fatal(err)
	}
	f = w.factionOf(a)
	g := w.realm.wagons[a.charDBID]
	l := w.realm.lands["mill"]
	if f == nil || f.Gold != 7000 || f.Motto != "Hold fast" || len(f.Members) != 2 || l.Holder != f.ID || l.Stock != 3 || g == nil || g.Kind != 1 || len(g.Packs) != 1 {
		t.Fatalf("lost something: %+v %+v %+v", f, l, g)
	}
	// A character that is deleted leaves, and the next in line leads.
	if err := w.db.DeleteChar(context.Background(), a.AccountID, "Ann"); err != nil {
		t.Fatal(err)
	}
	if err := w.openRealm(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f = w.factionOf(b); f == nil || len(f.Members) != 1 || w.rankOf(b) != rankLeader || w.realm.wagons[a.charDBID] != nil {
		t.Fatal("the dead still lead")
	}
}

func TestWarAndPeace(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Bob")
	a, b := ps[0], ps[1]
	f, o := found(t, w, a, "Red Hand", "RED", callArms), found(t, w, b, "Blue Moon", "BLU", callMerchants)
	f.Gold = 5000
	if ask(w, a, rpWar, "", "", o.ID, 0); len(f.Wars) != 0 {
		t.Fatal("a band went to war")
	}
	f.Tier = tierCharter
	ask(w, a, rpWar, "", "", o.ID, 0)
	if f.Gold != 4000 || f.Wars[o.ID] == nil || o.Wars[f.ID] == nil || f.atWar(o.ID) {
		t.Fatal("war should be declared, not begun")
	}
	f.Wars[o.ID].Start, o.Wars[f.ID].Start = time.Now().Unix()-1, time.Now().Unix()-1
	a.criminalTicks = 0
	b.HP, b.MaxHP = 1, 100
	for i := 0; i < 200 && b.Gold > 1000; i++ {
		b.HP = 1
		attack(w, a, b.InstanceID, 0)
	}
	if b.Gold > 1000 || a.criminalTicks > 0 || f.Wars[o.ID].Kills != 1 || f.Renown < 15 {
		t.Fatal("killing in war", b.Gold, a.criminalTicks, f.Wars[o.ID].Kills, f.Renown)
	}
	ask(w, a, rpPeace, "", "", o.ID, 0)
	if f.Wars[o.ID] == nil {
		t.Fatal("peace takes two")
	}
	ask(w, b, rpPeace, "", "", f.ID, 0)
	if f.Wars[o.ID] != nil || o.Wars[f.ID] != nil {
		t.Fatal("no peace")
	}
	ask(w, a, rpAlly, "", "", o.ID, 0)
	ask(w, b, rpAlly, "", "", f.ID, 0)
	if !w.friends(f.ID, o.ID) || w.whyNotAttack(a, b) == "" {
		t.Fatal("no alliance")
	}
}

func TestTakeOutpost(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Bob")
	a, b := ps[0], ps[1]
	f := found(t, w, a, "Red Hand", "RED", callArms)
	l := w.realm.lands["mill"]
	put(w, b, 10, 10)
	seconds(w, 200)
	guards := 0
	for _, n := range w.npcs {
		if n.war != nil && n.war.land == l {
			guards++
		}
	}
	if guards != 2 {
		t.Fatal("guards:", guards)
	}
	// A band cannot hold land, whatever it does.
	put(w, a, 30, 31)
	w.dismissGuards(l)
	l.replace = 10000
	if seconds(w, 200); l.Holder != 0 {
		t.Fatal("a band holds land")
	}
	f.Tier = tierCompany
	// Guards in the way.
	w.addSoldier(&soldier{side: sideBrigands, land: l}, 5, 20, 30, 30, 3)
	if seconds(w, 200); l.Holder != 0 {
		t.Fatal("taken past a guard")
	}
	for _, n := range w.npcs {
		if n.war != nil {
			put(w, a, n.X+1, n.Y)
			for i := 0; i < 500 && w.npcs[n.InstanceID] != nil; i++ {
				attack(w, a, n.InstanceID, 0)
			}
		}
	}
	put(w, a, 30, 31)
	l.replace = 10000
	seconds(w, outpostHold-5)
	if l.Holder != 0 {
		t.Fatal("too quick")
	}
	before := f.Renown
	seconds(w, 10)
	if l.Holder != f.ID || f.Renown != before+180 || l.Truce == 0 {
		t.Fatal("not taken", l.Holder, f.Renown-before, l.progress)
	}
	// It makes goods and gold by the hour, which are fetched there.
	seconds(w, 3601)
	if l.Stock != 1 || f.Gold != 40 {
		t.Fatal("produce", l.Stock, f.Gold)
	}
	put(w, a, 50, 50)
	if ask(w, a, rpCollect, "mill", "", 0, 0); l.Stock != 1 {
		t.Fatal("collected from afar")
	}
	put(w, a, 30, 31)
	if ask(w, a, rpCollect, "mill", "", 0, 0); l.Stock != 0 || total(w, plankObj, a) != 10 {
		t.Fatal("not collected", l.Stock)
	}
}

func TestSiege(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Bob")
	a, b := ps[0], ps[1]
	f, o := found(t, w, a, "Red Hand", "RED", callArms), found(t, w, b, "Blue Moon", "BLU", callMerchants)
	l := w.realm.lands["town"]
	f.Gold, f.Tier = 50000, tierNoble
	if ask(w, a, rpSiege, "town", "", 0, 0); l.SiegeBy != 0 {
		t.Fatal("no outpost near")
	}
	w.giveLand(w.realm.lands["mill"], f.ID)
	w.giveLand(l, o.ID)
	ask(w, a, rpSiege, "town", "", 0, 0)
	if wait := l.SiegeAt - time.Now().Unix(); l.SiegeBy != f.ID || wait < siegeNotice-5 || wait > siegeNotice+24*3600 || time.Unix(l.SiegeAt, 0).UTC().Hour() != l.Hour || f.Gold != 45000 {
		t.Fatal("siege", l.SiegeBy, wait, f.Gold)
	}
	put(w, a, 80, 81)
	put(w, b, 10, 10)
	if seconds(w, 300); l.Holder != o.ID {
		t.Fatal("fell before the siege")
	}
	if w.openFoes(a, b) {
		t.Fatal("no fighting yet")
	}
	l.SiegeAt = time.Now().Unix()
	l.replace = 100000
	put(w, b, 80, 82)
	if !w.openFoes(a, b) || !w.openFoes(b, a) {
		t.Fatal("they should be able to fight")
	}
	if seconds(w, 300); l.Holder != o.ID {
		t.Fatal("fell while a defender stood there")
	}
	put(w, b, 10, 10)
	seconds(w, townHold+5)
	if l.Holder != f.ID || l.SiegeBy != 0 {
		t.Fatal("did not fall", l.progress)
	}
	// Trade there now pays the new holder.
	gold := f.Gold
	put(w, b, 79, 80)
	w.toll(b, 1000, "Shops")
	if f.Gold != gold+50 {
		t.Fatal("toll", f.Gold-gold)
	}
	// A siege that fails leaves it where it was.
	l.Truce = 0
	l.SiegeBy, l.SiegeAt = o.ID, time.Now().Unix()-siegeLasts
	if seconds(w, 1); l.Holder != f.ID || l.SiegeBy != 0 {
		t.Fatal("failed siege")
	}
}

func TestBrigandsRaid(t *testing.T) {
	w, ps := realmWorld(t, "Ann")
	a := ps[0]
	f := found(t, w, a, "Red Hand", "RED", callMerchants)
	l := w.realm.lands["mill"]
	w.giveLand(l, f.ID)
	w.addSoldier(&soldier{side: f.ID, land: l}, 5, 20, 30, 30, 3)
	w.raidLand(l)
	raiders := 0
	for _, n := range w.npcs {
		if n.war != nil && n.war.raid {
			raiders++
		}
	}
	if raiders < 2 {
		t.Fatal("no raid", raiders)
	}
	l.replace = 1 << 30
	ticks(w, 4000) // they march in, beat the lone guard and hold the banner
	if l.Holder != 0 {
		t.Fatal("the raid came to nothing", l.progress, l.Holder)
	}
}

func TestWagonTrade(t *testing.T) {
	w, ps := realmWorld(t, "Ann")
	a := ps[0]
	a.Gold = 20000
	ask(w, a, rpBuyWagon, "", "", 2, 0)
	if w.realm.wagons[a.charDBID] != nil {
		t.Fatal("bought what it cannot afford")
	}
	ask(w, a, rpBuyWagon, "", "", 0, 0)
	g := w.realm.wagons[a.charDBID]
	if g == nil || a.Gold != 17500 {
		t.Fatal("no wagon", a.Gold)
	}
	slot := give(t, w, a, steelObj, 60)
	ask(w, a, rpLoad, "", "", slot, 1000)
	if a.Inventory[slot] != nil || len(g.Goods) != 1 || g.Goods[0].N != 60 {
		t.Fatal("not loaded", g.Goods)
	}
	ask(w, a, rpTake, "", "", 0, 10)
	if g.Goods[0].N != 50 || total(w, steelObj, a) != 10 {
		t.Fatal("not taken", g.Goods)
	}
	for _, n := range []int{-1, 7, 1 << 30} {
		ask(w, a, rpTake, "", "", n, 1)
		ask(w, a, rpLoad, "", "", n, 1)
		ask(w, a, rpPackDown, "", "", n, 1)
		ask(w, a, rpPack, "", "", n, 1)
		ask(w, a, rpBuyWagon, "", "", n, 1)
	}
	steel := func() int {
		n := total(w, steelObj, a)
		for _, s := range g.Goods {
			if s.Obj == steelObj {
				n += s.N
			}
		}
		return n
	}
	for steel() < 400 {
		give(t, w, a, steelObj, 50)
	}
	had := steel()
	ask(w, a, rpPack, "", "", goodsMetal, 0)
	if len(g.Packs) != 1 {
		t.Fatal("no pack")
	}
	used := float64(had-steel()) * goodsWorth(w.gameData.GetObject(steelObj))
	if used < packWorth || used > packWorth+goodsWorth(w.gameData.GetObject(steelObj)) {
		t.Fatal("a pack took", used)
	}
	ask(w, a, rpPack, "", "", goodsMetal, 0) // no room on the cart: on the back
	if w.realm.backs[a.charDBID] == nil || !a.pack {
		t.Fatal("no second pack")
	}
	// Not where it was packed.
	gold := a.Gold
	if ask(w, a, rpSellPacks, "", "", 0, 0); a.Gold != gold {
		t.Fatal("sold at home")
	}
	// The cart follows two steps behind, for the whole road.
	ask(w, a, rpHitch, "", "", 0, 0)
	if !g.hitched {
		t.Fatal("not hitched")
	}
	seq := 0
	for a.Y < 88 {
		if seq > 300 {
			t.Fatal("stuck at", a.X, a.Y)
		}
		y := a.Y
		move(w, a, 3, seq, 20, 20, false)
		if seq++; a.Y == y {
			move(w, a, 2, seq, 20, 20, false)
			seq++
		}
		if d := dist(g.npc.X, g.npc.Y, a.X, a.Y); d > wagonReach {
			t.Fatal("left behind", d)
		}
	}
	if d := dist(g.npc.X, g.npc.Y, a.X, a.Y); d != g.kind().Gap {
		t.Fatal("the gap is", d)
	}
	ask(w, a, rpSellPacks, "", "", 0, 0)
	if gain := a.Gold - gold; gain < 2*packWorth+80 || gain > 2*packWorth*3 || len(g.Packs) != 0 || w.realm.backs[a.charDBID] != nil {
		t.Fatal("paid", a.Gold-gold)
	}
	// Leading a wagon and riding do not go together, and neither does teleporting with a pack.
	w.realm.backs[a.charDBID] = &Pack{From: "a", Worth: 400, Maker: a.charDBID}
	a.anchor = &anchorPoint{20, 10, 10}
	if w.castTeleport(a); a.X == 10 {
		t.Fatal("teleported with a pack")
	}
	// A loaded wagon is not fetched from afar.
	delete(w.realm.backs, a.charDBID)
	g.Packs = []*Pack{{From: "a", Worth: 400}}
	g.hitched = false
	w.placeNPC(g.npc, 20, 10, 10)
	if ask(w, a, rpRepair, "", "", 0, 0); g.npc.X != 10 {
		t.Fatal("the load flew here")
	}
	g.Packs, g.Goods = nil, nil
	if ask(w, a, rpRepair, "", "", 0, 0); g.npc.X == 10 {
		t.Fatal("an empty one should be fetched")
	}
}

func TestWagonStandsAfterLogout(t *testing.T) {
	w, ps := realmWorld(t, "Ann")
	a := ps[0]
	ask(w, a, rpBuyWagon, "", "", 0, 0)
	g := w.realm.wagons[a.charDBID]
	w.wagonLeave(a)
	w.tickWagons()
	if g.npc == nil {
		t.Fatal("gone at once")
	}
	g.away -= wagonLinger + 5
	if w.tickWagons(); g.npc != nil {
		t.Fatal("still there")
	}
	if w.wagonJoin(a); g.npc == nil {
		t.Fatal("did not come back")
	}
}

func TestRobbery(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Rob", "Guy")
	a, r, c := ps[0], ps[1], ps[2]
	ask(w, a, rpBuyWagon, "", "", 1, 0)
	g := w.realm.wagons[a.charDBID]
	for i := 0; i < 3; i++ {
		g.Packs = append(g.Packs, &Pack{Kind: goodsMetal, Worth: 400, From: "a", Maker: a.charDBID, By: "Ann"})
	}
	g.Goods = []Stack{{steelObj, 0, 100}}
	w.placeNPC(g.npc, 20, 50, 30)
	found(t, w, r, "Night Owls", "OWL", callBrigands)
	// Pry one off.
	put(w, r, 51, 30)
	ask(w, r, rpPry, "", "", int(g.npc.InstanceID), 0)
	if r.timedAction == nil || r.criminalTicks == 0 {
		t.Fatal("not prying")
	}
	r.timedAction.ExpiresAt = time.Now().Add(-time.Second)
	ticks(w, 1)
	k := w.realm.backs[r.charDBID]
	if k == nil || !k.Stolen || len(g.Packs) != 2 || r.Bounty == 0 {
		t.Fatal("no loot", k, len(g.Packs))
	}
	// Beat it down.
	for i := 0; i < 3000 && !g.Broken; i++ {
		attack(w, r, g.npc.InstanceID, 0)
	}
	onGround := 0
	for _, gi := range w.groundItems {
		if gi.pack != nil {
			onGround++
		}
	}
	if !g.Broken || onGround != 2 || g.npc == nil || g.Goods[0].N != 50 || w.npcs[g.npc.InstanceID] == nil {
		t.Fatal("wreck", g.Broken, onGround, g.Goods)
	}
	if w.whyNotAttackNPC(r, g.npc) == "" {
		t.Fatal("it can be beaten for ever")
	}
	// An honest finder returns one; the factor pays little, the maker is made whole.
	for _, gi := range w.groundItems {
		if gi.pack != nil {
			w.pickPack(c, gi)
			break
		}
	}
	put(w, c, 50, 51)
	gold := c.Gold
	ask(w, c, rpSellPacks, "", "", 0, 0)
	if c.Gold != gold+100 || w.realm.backs[c.charDBID] != nil {
		t.Fatal("reward", c.Gold-gold)
	}
	if box, err := w.db.LoadBox(context.Background(), a.charDBID); err != nil || len(box) != 1 || box[0].Gold != 400 {
		t.Fatal("not made good", box, err)
	}
	// The fence takes stolen packs only.
	def := *w.gameData.GetNPC(fenceNPC)
	w.addNPC(&def, 20, 10, 90)
	put(w, r, 10, 91)
	gold = r.Gold
	ask(w, r, rpSellPacks, "", "", 0, 0)
	if r.Gold != gold+360 || w.factionOf(r).Renown == 0 {
		t.Fatal("fence", r.Gold-gold)
	}
	// Repairs at the depot bring it back.
	put(w, a, 50, 51)
	gold = a.Gold
	ask(w, a, rpRepair, "", "", 0, 0)
	if g.Broken || a.Gold != gold-3000 || g.npc.HP != 700 || dist(g.npc.X, g.npc.Y, 50, 50) > 6 {
		t.Fatal("repair", g.Broken, gold-a.Gold)
	}
}

func TestHoldup(t *testing.T) {
	w, ps := realmWorld(t, "Ann", "Rob")
	a, r := ps[0], ps[1]
	put(w, a, 50, 20)
	put(w, r, 51, 20)
	a.Level = 3
	if ask(w, r, rpHoldup, "", "", int(a.InstanceID), 500); len(w.realm.holdups) != 0 {
		t.Fatal("robbed a beginner")
	}
	a.Level = 10
	ask(w, r, rpHoldup, "", "", int(a.InstanceID), 1<<30)
	if h := w.realm.holdups[a.InstanceID]; h == nil || h.gold != 600 || r.criminalTicks == 0 {
		t.Fatal("holdup", w.realm.holdups)
	}
	ra, rr := a.Gold, r.Gold
	ask(w, a, rpAnswer, "", "", 1, 0)
	if a.Gold != ra-600 || r.Gold != rr+600 || r.Bounty == 0 {
		t.Fatal("paid", ra-a.Gold)
	}
	if ask(w, r, rpHoldup, "", "", int(a.InstanceID), 100); len(w.realm.holdups) != 0 {
		t.Fatal("again at once")
	}
	w.realm.robbed = map[int64]int64{}
	ask(w, r, rpHoldup, "", "", int(a.InstanceID), 100)
	w.realm.holdups[a.InstanceID].ends = 0
	ra = a.Gold
	w.tickHoldups()
	if len(w.realm.holdups) != 0 || a.Gold != ra {
		t.Fatal("silence is a no")
	}
	if w.whyNotAttack(a, r) != "" {
		t.Fatal("may not hit back")
	}
}

func TestAmbush(t *testing.T) {
	w, ps := realmWorld(t, "Ann")
	a := ps[0]
	ask(w, a, rpBuyWagon, "", "", 1, 0)
	g := w.realm.wagons[a.charDBID]
	g.Packs = []*Pack{{Worth: 400, From: "a", Maker: a.charDBID}}
	if n := w.ambush(a, g); n != 2 {
		t.Fatal("brigands:", n)
	}
	put(w, a, 5, 5) // left alone, the wagon is lost
	for i := 0; i < 8000 && !g.Broken; i++ {
		w.tick(0)
	}
	if !g.Broken {
		t.Fatal("they never got it", g.npc.HP)
	}
}

// Every place on the real map can be walked to, from the start of the game.
func TestOneWorldLandsCanBeReached(t *testing.T) {
	w := fullWorld(t)
	seen := map[[2]int]bool{}
	m, x, y := w.gameData.Place(81, 50, 49)
	if x2, y2, ok := w.openSpot(m, x, y, 6); ok {
		x, y = x2, y2
	}
	queue := [][2]int{{x, y}}
	seen[queue[0]] = true
	w.npcs = map[int32]*NPC{} // people are not walls here
	for i := 0; i < len(queue); i++ {
		for d := uint8(1); d <= 4; d++ {
			dx, dy := wanderDelta(d)
			n := [2]int{queue[i][0] + dx, queue[i][1] + dy}
			if !seen[n] && w.isTileWalkable(m, n[0], n[1]) {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	if len(w.realm.lands) < 20 || len(w.gameData.Depots) < 8 {
		t.Fatal("lands missing")
	}
	beside := func(x, y int) bool {
		return seen[[2]int{x, y}] || seen[[2]int{x + 1, y}] || seen[[2]int{x - 1, y}] || seen[[2]int{x, y + 1}] || seen[[2]int{x, y - 1}]
	}
	for id, l := range w.realm.lands {
		if l.mapID != m || !beside(l.x, l.y) {
			t.Errorf("%s cannot be walked to", id)
		}
		if l.def.Kind == "outpost" && (w.gameData.GetObject(l.def.Goods) == nil || w.realm.lands[l.def.Near] == nil) {
			t.Errorf("%s: goods or town", id)
		}
		if w.pkFree(l.mapID, l.x, l.y) {
			t.Errorf("%s is in a safe zone", id)
		}
	}
	for id, d := range w.gameData.Depots {
		dm, dx, dy := w.gameData.Place(d.Map, d.X, d.Y)
		if dm != m || !beside(dx, dy) {
			t.Errorf("depot %s cannot be walked to", id)
		}
	}
	// The prices across the real map.
	best, worst := 0, 1<<30
	for a := range w.gameData.Depots {
		for b := range w.gameData.Depots {
			if a != b {
				for k := 0; k < goodsKinds; k++ {
					n := w.packPrice(&Pack{Kind: k, Worth: packWorth, From: a}, b)
					best, worst = imax(best, n), imin(worst, n)
				}
			}
		}
	}
	t.Log("pack prices", worst, "to", best)
	if worst < packWorth+20 || best > packWorth*3 {
		t.Error("prices", worst, best)
	}
	if strings.TrimSpace(w.gameData.GetNPC(hawkerNPC).Name) == "" {
		t.Error("no factor")
	}
}
