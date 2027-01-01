package world

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
)

// Wagons follow whoever leads them and carry what will not fit in a bag: loose
// goods, and trade packs. A pack is a town's worth of one kind of goods; sold at
// another town it pays back what is in it and a gain that grows with the road
// and with how much the town lacks it. Anyone can own a wagon.

type wagonKind struct {
	Name         string
	Cost, HP     int
	Packs, Slots int
	Body         int
	Gap          int // tiles between the driver and the wagon
}

var wagonKinds = []wagonKind{
	{"Handcart", 2500, 250, 1, 8, 67, 1},
	{"Farm wagon", 15000, 700, 3, 20, 68, 2},
	{"Covered wagon", 50000, 1500, 6, 40, 69, 2},
}

const (
	packWorth    = 400 // goods that fill a pack
	wagonReach   = 4
	wagonLinger  = 300 // seconds a wagon stands about after its owner leaves the game
	packLies     = 2400
	tradePackObj = 453
	pryTime      = 15.0
	hawkerNPC    = 537 // the trade factor
	fenceNPC     = 538
	needLow      = 0.6
	needHigh     = 1.4
	needDrop     = 0.05
)

const (
	goodsMetal = iota
	goodsTimber
	goodsCloth
	goodsFood
	goodsHerbs
	goodsArms
	goodsKinds
)

var goodsNames = [goodsKinds]string{"metal", "timber", "cloth and hides", "victuals", "herbs and remedies", "arms and armour"}

// goodsKind is which pack a thing goes into, or -1.
func goodsKind(o *gamedata.ObjectData) int {
	if o == nil || o.Value <= 0 {
		return -1
	}
	switch o.ObjType {
	case 31, 32, 54, 55:
		return goodsMetal
	case 20, 35, 42:
		return goodsTimber
	case 29, 30, 44:
		if o.Index == 404 { // glass
			return goodsHerbs
		}
		return goodsCloth
	case 6, 7, 39:
		return goodsFood
	case 57, 60, 45:
		return goodsHerbs
	case 56:
		switch o.Index {
		case 341:
			return goodsMetal
		case 342:
			return goodsTimber
		case 343:
			return goodsCloth
		}
		return goodsHerbs
	case 2, 14, 24, 18:
		if gearSlotOf(o) != slotNone || o.ObjType == 18 {
			return goodsArms
		}
	case 15:
		if o.Category == "Clothing" {
			return goodsCloth
		}
		return goodsArms
	}
	return -1
}

// goodsWorth is what one counts for in a pack: about what a shop would give.
func goodsWorth(o *gamedata.ObjectData) float64 {
	v := float64(o.Value) * shopSellMult
	if o.ShopMax > 0 && v > float64(o.ShopMax) {
		v = float64(o.ShopMax)
	}
	return min(v, shopCeiling/10)
}

// Stack is loose goods on a wagon.
type Stack struct {
	Obj     int `json:"obj"`
	Enchant int `json:"enchant"`
	N       int `json:"n"`
}

// Pack is a trade pack, wherever it is.
type Pack struct {
	Kind    int    `json:"kind"`
	Worth   int    `json:"worth"`
	From    string `json:"from"` // the depot it was packed at
	Maker   int64  `json:"maker"`
	By      string `json:"by"`
	Faction int    `json:"faction"`
	Stolen  bool   `json:"stolen"`
}

// Wagon is one somebody owns.
type Wagon struct {
	Owner  int64   `json:"owner"`
	Name   string  `json:"name"` // of the owner
	Kind   int     `json:"kind"`
	HP     int     `json:"hp"`
	Broken bool    `json:"broken"`
	Goods  []Stack `json:"goods"`
	Packs  []*Pack `json:"packs"`
	Map    int     `json:"map"`
	X      int     `json:"x"`
	Y      int     `json:"y"`

	npc     *NPC
	hitched bool
	trail   [][2]int
	away    int64 // when its owner left
	steps   int   // since the last ambush
	seen    int64 // when its owner was last warned
}

func (g *Wagon) kind() wagonKind { return wagonKinds[imax(0, imin(len(wagonKinds)-1, g.Kind))] }

// stow puts goods on the wagon if there is room.
func (g *Wagon) stow(obj, enchant, n int) bool {
	for i := range g.Goods {
		if g.Goods[i].Obj == obj && g.Goods[i].Enchant == enchant {
			g.Goods[i].N += n
			return true
		}
	}
	if len(g.Goods) >= g.kind().Slots {
		return false
	}
	g.Goods = append(g.Goods, Stack{obj, enchant, n})
	return true
}

func (w *World) noteWagon(g *Wagon) {
	if g.npc != nil {
		g.Map, g.X, g.Y = w.gameData.Unplace(g.npc.MapID, g.npc.X, g.npc.Y)
		g.HP = g.npc.HP
	}
}

// standWagon puts a wagon in the world at a spot.
func (w *World) standWagon(g *Wagon, mapID, x, y int) {
	if g.npc != nil {
		w.noteWagon(g)
		w.removeNPC(g.npc)
	}
	k := g.kind()
	def := &gamedata.NPCData{Name: g.Name + "'s " + lowerFirst(k.Name), Body: k.Body, MinHP: k.HP, MaxHP: k.HP, Attackable: true, Level: 1, Movement: 1, Heading: 2, NPCType: 901}
	if g.Broken {
		def.Name = "the wreck of " + def.Name
	}
	g.npc = w.addNPC(def, mapID, x, y)
	g.npc.wagon = g
	g.npc.HP = imax(1, imin(k.HP, g.HP))
	w.showLooks(g.npc)
}

// wearColors notes what others see of a player's faction and load.
func (w *World) wearColors(p *Player) {
	p.tag, p.tagColor = "", 0
	if f := w.factionOf(p); f != nil {
		p.tag, p.tagColor = f.Tag, f.Color
	}
	p.pack = w.realm.backs[p.charDBID] != nil
}

// enterTown remembers the last town someone was in, for tolls inside its houses.
func (w *World) enterTown(p *Player) {
	if w.gameData.World != nil && p.MapID == w.gameData.World.ID {
		p.lastTown = ""
		if l := w.landAt(p.MapID, p.X, p.Y); l != nil && l.town() {
			p.lastTown = l.def.ID
		}
	}
}

// loseLoad is what falling does: the pack drops and the wagon stands.
func (w *World) loseLoad(p *Player) {
	if k := w.realm.backs[p.charDBID]; k != nil {
		w.dropPack(k, p.MapID, p.X, p.Y)
		delete(w.realm.backs, p.charDBID)
		w.realm.wagonDirt[p.charDBID] = true
	}
	if g := w.realm.wagons[p.charDBID]; g != nil && g.hitched {
		w.unhitch(p, g, "Your wagon stands where you fell.")
	}
	w.sendWagon(p)
}

// keepWagons saves every wagon, when the server stops.
func (w *World) keepWagons() {
	for id := range w.realm.wagons {
		w.realm.wagonDirt[id] = true
	}
	w.keep()
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return string(s[0]|32) + s[1:]
}

func (w *World) wagonJoin(p *Player) {
	g := w.realm.wagons[p.charDBID]
	if g != nil {
		g.Name, g.away = p.CharName, 0
		if g.npc == nil {
			mapID, x, y := w.gameData.Place(g.Map, g.X, g.Y)
			if !w.isTileWalkable(mapID, x, y) {
				mapID, x, y = p.MapID, p.X, p.Y
			}
			w.standWagon(g, mapID, x, y)
		}
	}
	w.sendWagon(p)
	if w.realm.backs[p.charDBID] != nil {
		w.say(p, "You carry a trade pack. Sell it to a trade factor in another town.")
	}
}

// wagonLeave leaves the wagon standing a while, so nobody can save a load from
// robbers by leaving the game.
func (w *World) wagonLeave(p *Player) {
	g := w.realm.wagons[p.charDBID]
	if g == nil {
		return
	}
	g.hitched, g.away = false, time.Now().Unix()
	w.realm.wagonDirt[p.charDBID] = true
}

// pullWagon moves the wagon after its driver has taken a step from ox, oy.
func (w *World) pullWagon(p *Player, ox, oy int) {
	g := w.realm.wagons[p.charDBID]
	if g == nil || !g.hitched || g.npc == nil {
		return
	}
	if g.npc.MapID != p.MapID || dist(g.npc.X, g.npc.Y, p.X, p.Y) > 8 {
		w.unhitch(p, g, "You have left your wagon behind.")
		return
	}
	g.trail = append(g.trail, [2]int{ox, oy})
	if len(g.trail) >= g.kind().Gap {
		to := g.trail[0]
		g.trail = g.trail[1:]
		if to != [2]int{g.npc.X, g.npc.Y} {
			g.npc.Heading = headingTo(g.npc.X, g.npc.Y, to[0], to[1], g.npc.Heading)
			w.placeNPC(g.npc, g.npc.MapID, to[0], to[1])
		}
	}
	w.roadDanger(p, g)
}

func (w *World) unhitch(p *Player, g *Wagon, msg string) {
	g.hitched, g.trail = false, nil
	w.realm.wagonDirt[g.Owner] = true
	if p != nil {
		w.say(p, msg)
		w.sendWagon(p)
	}
}

// hauling: leading a wagon or with a pack on the back. Neither goes with riding.
func (w *World) hauling(p *Player) bool {
	g := w.realm.wagons[p.charDBID]
	return w.realm.backs[p.charDBID] != nil || (g != nil && g.hitched)
}

func (w *World) wagonBeside(p *Player) *Wagon {
	g := w.realm.wagons[p.charDBID]
	if g != nil && g.npc != nil && !g.Broken && near(p, g.npc.MapID, g.npc.X, g.npc.Y, wagonReach) {
		return g
	}
	return nil
}

// tickWagons runs once a second.
func (w *World) tickWagons() {
	now := time.Now().Unix()
	for id, g := range w.realm.wagons {
		if g.away > 0 && now-g.away > wagonLinger && g.npc != nil {
			w.noteWagon(g)
			w.removeNPC(g.npc)
			g.npc = nil
			w.realm.wagonDirt[id] = true
		}
	}
	if now%60 == 0 { // towns use up what they were sold
		for k, n := range w.realm.need {
			if n += 0.004; n >= 1 {
				delete(w.realm.need, k)
			} else {
				w.realm.need[k] = n
			}
		}
	}
}

// ---------------------------------------------------------------------------
// Depots
// ---------------------------------------------------------------------------

// depotOf is the trade factor within reach, and the town they serve. The fence
// serves none.
func (w *World) depotOf(p *Player) (npc *NPC, town string) {
	for _, n := range w.npcs {
		if (n.DefIndex == hawkerNPC || n.DefIndex == fenceNPC) && !n.Dead && near(p, n.MapID, n.X, n.Y, talkRange) {
			if n.DefIndex == fenceNPC {
				return n, ""
			}
			for id, d := range w.gameData.Depots {
				m, x, y := w.gameData.Place(d.Map, d.X, d.Y)
				if m == n.MapID && dist(x, y, n.SpawnX, n.SpawnY) <= 3 {
					return n, id
				}
			}
		}
	}
	return nil, ""
}

// townNeed is how much a town wants a kind of goods, 0.6 to 1.4.
func (w *World) townNeed(town string, kind int) float64 {
	base := 1.0
	if d := w.gameData.Depots[town]; d != nil {
		for _, k := range d.Wants {
			if k == kind {
				base = needHigh
			}
		}
		for _, k := range d.Makes {
			if k == kind {
				base = needLow + 0.1
			}
		}
	}
	if n, ok := w.realm.need[fmt.Sprintf("%s/%d", town, kind)]; ok {
		base *= n
	}
	return max(needLow, base)
}

// packPrice is what a town pays for a pack: its worth, and a gain by distance
// and need.
func (w *World) packPrice(k *Pack, town string) int {
	a, b := w.gameData.Depots[k.From], w.gameData.Depots[town]
	if a == nil || b == nil {
		return k.Worth
	}
	_, ax, ay := w.gameData.Place(a.Map, a.X, a.Y)
	_, bx, by := w.gameData.Place(b.Map, b.X, b.Y)
	road := min(1.2, 0.1+float64(dist(ax, ay, bx, by))*0.0008)
	return k.Worth + int(float64(k.Worth)*road*w.townNeed(town, k.Kind))
}

// stolen: taken from someone who is not a friend of the seller.
func (w *World) stolenBy(k *Pack, p *Player) bool {
	return k.Stolen && k.Maker != p.charDBID && !w.friends(k.Faction, w.realm.memberOf[p.charDBID])
}

// fillPack works out what a player would put in a pack of a kind: the cheapest
// things first, from the bag and the wagon.
func (w *World) fillPack(p *Player, kind int) (worth float64, take func()) {
	type bit struct {
		worth float64
		n     int
		from  *int
	}
	var bits []bit
	for _, s := range p.Inventory {
		if s != nil && !s.Equipped && s.Enchant == 0 {
			if o := w.gameData.GetObject(s.ObjIndex); goodsKind(o) == kind {
				bits = append(bits, bit{goodsWorth(o), s.Amount, &s.Amount})
			}
		}
	}
	g := w.wagonBeside(p)
	if g != nil {
		for i := range g.Goods {
			if o := w.gameData.GetObject(g.Goods[i].Obj); g.Goods[i].Enchant == 0 && goodsKind(o) == kind {
				bits = append(bits, bit{goodsWorth(o), g.Goods[i].N, &g.Goods[i].N})
			}
		}
	}
	for i := range bits {
		for j := i + 1; j < len(bits); j++ {
			if bits[j].worth < bits[i].worth {
				bits[i], bits[j] = bits[j], bits[i]
			}
		}
	}
	type part struct {
		from *int
		n    int
	}
	var parts []part
	for _, b := range bits {
		if worth >= packWorth || b.worth <= 0 {
			continue
		}
		n := imin(b.n, int((packWorth-worth)/b.worth+0.999))
		worth += float64(n) * b.worth
		parts = append(parts, part{b.from, n})
	}
	return worth, func() {
		for _, q := range parts {
			*q.from -= q.n
		}
		for i, s := range p.Inventory {
			if s != nil && s.Amount <= 0 {
				p.Inventory[i] = nil
			}
		}
		if g != nil {
			g.sweep()
		}
	}
}

func (g *Wagon) sweep() {
	left := g.Goods[:0]
	for _, s := range g.Goods {
		if s.N > 0 {
			left = append(left, s)
		}
	}
	g.Goods = left
}

func (w *World) sendDepot(p *Player) {
	npc, town := w.depotOf(p)
	if npc == nil {
		w.tell(p, false, "They are too far away.")
		return
	}
	out := map[string]any{"town": "", "fence": town == ""}
	kinds := []map[string]any{}
	for _, k := range wagonKinds {
		kinds = append(kinds, map[string]any{"name": k.Name, "cost": k.Cost, "packs": k.Packs, "slots": k.Slots, "hp": k.HP})
	}
	out["wagons"] = kinds
	if g := w.realm.wagons[p.charDBID]; g != nil {
		out["repair"], out["resale"] = w.repairCost(g), g.kind().Cost*2/5
	}
	if town != "" {
		d := w.gameData.Depots[town]
		out["town"] = d.Name
		goods := []map[string]any{}
		for kind := 0; kind < goodsKinds; kind++ {
			worth, _ := w.fillPack(p, kind)
			pays := []map[string]any{}
			for id, o := range w.gameData.Depots {
				if id != town {
					pays = append(pays, map[string]any{"town": o.Name, "pays": w.packPrice(&Pack{Kind: kind, Worth: packWorth, From: town}, id)})
				}
			}
			for i := range pays { // best first
				for j := i + 1; j < len(pays); j++ {
					if pays[j]["pays"].(int) > pays[i]["pays"].(int) || (pays[j]["pays"] == pays[i]["pays"] && pays[j]["town"].(string) < pays[i]["town"].(string)) {
						pays[i], pays[j] = pays[j], pays[i]
					}
				}
			}
			goods = append(goods, map[string]any{"name": goodsNames[kind], "have": int(worth), "need": packWorth, "wants": w.townNeed(town, kind), "pays": pays[:imin(3, len(pays))]})
		}
		out["goods"] = goods
	}
	packs := []map[string]any{}
	each := func(k *Pack, where string) {
		pays, why := w.offerFor(p, k, town)
		packs = append(packs, map[string]any{"kind": goodsNames[k.Kind], "from": w.depotName(k.From), "where": where, "pays": pays, "why": why, "stolen": w.stolenBy(k, p)})
	}
	if k := w.realm.backs[p.charDBID]; k != nil {
		each(k, "on your back")
	}
	if g := w.wagonBeside(p); g != nil {
		for _, k := range g.Packs {
			each(k, "on your wagon")
		}
	}
	out["packs"] = packs
	w.sendRealm(p, ansDepot, out)
}

func (w *World) depotName(id string) string {
	if d := w.gameData.Depots[id]; d != nil {
		return d.Name
	}
	return "somewhere"
}

// offerFor is what the factor or fence here gives for a pack, or why nothing.
func (w *World) offerFor(p *Player, k *Pack, town string) (int, string) {
	hot := w.stolenBy(k, p)
	switch {
	case town == "" && !hot:
		return 0, "The fence only deals in what fell off a wagon."
	case town == "":
		return k.Worth * 9 / 10, ""
	case hot:
		return k.Worth / 4, "Stolen. You get a finder's reward, and it goes back." // honest people can do well too
	case k.From == town:
		return 0, "Packed here. Take it to another town."
	}
	return w.packPrice(k, town), ""
}

func (w *World) repairCost(g *Wagon) int {
	k := g.kind()
	w.noteWagon(g)
	if g.Broken {
		return k.Cost / 5
	}
	return (k.HP - g.HP) * k.Cost / k.HP / 10
}

func (w *World) sellPacks(p *Player) {
	npc, town := w.depotOf(p)
	if npc == nil {
		w.tell(p, false, "They are too far away.")
		return
	}
	total, gain, sold, loot, returned := 0, 0, 0, 0, 0
	sell := func(k *Pack) bool {
		pays, _ := w.offerFor(p, k, town)
		if pays == 0 {
			return false
		}
		total += pays
		sold++
		switch {
		case town == "":
			loot++
		case w.stolenBy(k, p):
			returned++
			w.makeGood(k)
		default:
			gain += pays - k.Worth
			key := fmt.Sprintf("%s/%d", town, k.Kind)
			n, ok := w.realm.need[key]
			if !ok {
				n = 1
			}
			w.realm.need[key] = max(0.45, n-needDrop)
		}
		return true
	}
	if k := w.realm.backs[p.charDBID]; k != nil && sell(k) {
		delete(w.realm.backs, p.charDBID)
	}
	if g := w.wagonBeside(p); g != nil {
		left := []*Pack{}
		for _, k := range g.Packs {
			if !sell(k) {
				left = append(left, k)
			}
		}
		g.Packs = left
	}
	if sold == 0 {
		w.tell(p, false, "Nothing here can be sold.")
		return
	}
	p.Gold += total
	w.realm.wagonDirt[p.charDBID] = true
	w.earnRenown(p, callMerchants, gain/10)
	w.earnRenown(p, callBrigands, loot*30)
	if returned > 0 {
		w.updateKarma(p, 5*returned)
	}
	w.trainMerchant(p, total)
	w.toll(p, total, "Trade packs")
	w.keep(p)
	w.sendStats(p)
	w.showLooks(p)
	w.sendWagon(p)
	w.tell(p, true, fmt.Sprintf("You are paid %d gold for %d %s.", total, sold, plural(sold, "pack", "packs")))
	w.sendDepot(p)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// makeGood gives the owner of a recovered pack what was in it, through the
// market's box.
func (w *World) makeGood(k *Pack) {
	if w.db == nil {
		return
	}
	w.payBox(k.Maker, k.Worth, "A stolen pack of yours was found.")
}

// ---------------------------------------------------------------------------
// Requests
// ---------------------------------------------------------------------------

func (w *World) wagonRequest(p *Player, op int, a string, n, m int) {
	g := w.realm.wagons[p.charDBID]
	back := w.realm.backs[p.charDBID]
	switch op {
	case rpWagon:
		w.sendWagon(p)
		return
	case rpDepot:
		w.sendDepot(p)
		return
	case rpSellPacks:
		w.sellPacks(p)
		return
	case rpPry:
		w.pry(p, int32(n))
		return
	case rpBuyWagon:
		w.buyWagon(p, g, n)
		return
	case rpPack:
		w.makePack(p, g, n)
		return
	case rpPackDrop:
		if back != nil {
			w.dropPack(back, p.MapID, p.X, p.Y)
			delete(w.realm.backs, p.charDBID)
			w.packsMoved(p, "You set the pack down.")
		}
		return
	case rpOpenPack:
		w.openPack(p, back)
		return
	}
	if g == nil {
		w.tell(p, false, "You have no wagon. Trade factors sell them.")
		return
	}
	if op == rpRepair || op == rpSellWagon {
		if npc, town := w.depotOf(p); npc == nil || town == "" {
			w.tell(p, false, "A trade factor sees to that.")
			return
		}
	}
	if op == rpRepair {
		cost := w.repairCost(g)
		if g.npc != nil && !g.Broken && len(g.Packs)+len(g.Goods) > 0 && !near(p, g.npc.MapID, g.npc.X, g.npc.Y, 40) {
			w.tell(p, false, "It is loaded. Bring it here by road.")
			return
		}
		if p.Gold < cost {
			w.tell(p, false, fmt.Sprintf("Repairs cost %d gold.", cost))
			return
		}
		p.Gold -= cost
		g.Broken, g.HP = false, g.kind().HP
		npc, _ := w.depotOf(p) // a wreck is fetched to the depot
		mapID, x, y := npc.MapID, npc.X, npc.Y
		if nx, ny, ok := w.openSpot(mapID, x, y, 5); ok {
			x, y = nx, ny
		}
		if g.npc != nil {
			w.removeNPC(g.npc)
			g.npc = nil
		}
		g.hitched, g.trail = false, nil
		w.standWagon(g, mapID, x, y)
		w.sendStats(p)
		w.packsMoved(p, "Your wagon is as good as new, and stands here.")
		w.sendDepot(p)
		return
	}
	if g.Broken {
		w.tell(p, false, "Your wagon is wrecked. Any trade factor can fetch and repair it.")
		return
	}
	if g.npc == nil || !near(p, g.npc.MapID, g.npc.X, g.npc.Y, wagonReach) {
		w.tell(p, false, "Your wagon is too far away.")
		return
	}
	switch op {
	case rpHitch:
		if g.hitched {
			w.unhitch(p, g, "You leave the wagon here.")
			return
		}
		if p.InDuel || p.CarryingID != 0 || p.CarriedByID != 0 {
			w.tell(p, false, "You cannot do that now.")
			return
		}
		w.dismount(p, "You dismount to lead the wagon.")
		g.hitched, g.trail = true, nil
		w.say(p, "The wagon follows you.")
		w.sendWagon(p)
	case rpLoad: // n: slot, m: how many
		if n < 0 || n >= len(p.Inventory) || p.Inventory[n] == nil {
			return
		}
		s := p.Inventory[n]
		if s.Equipped {
			w.tell(p, false, "Take it off first.")
			return
		}
		m = imin(s.Amount, imax(1, m))
		if !g.stow(s.ObjIndex, s.Enchant, m) {
			w.tell(p, false, "The wagon is full.")
			return
		}
		if s.Amount -= m; s.Amount <= 0 {
			p.Inventory[n] = nil
		}
		w.packsMoved(p, "")
	case rpTake: // n: place on the wagon, m: how many
		if n < 0 || n >= len(g.Goods) {
			return
		}
		s := &g.Goods[n]
		m = imin(s.N, imax(1, m))
		if !w.giveEnchantedItem(p, s.Obj, m, s.Enchant) {
			w.tell(p, false, "You have no room for that.")
			return
		}
		s.N -= m
		g.sweep()
		w.packsMoved(p, "")
	case rpPackUp: // from the back onto the wagon
		if back == nil {
			return
		}
		if len(g.Packs) >= g.kind().Packs {
			w.tell(p, false, "There is no room for another pack.")
			return
		}
		g.Packs = append(g.Packs, back)
		delete(w.realm.backs, p.charDBID)
		w.packsMoved(p, "You load the pack.")
	case rpPackDown: // from the wagon onto the back
		if back != nil || n < 0 || n >= len(g.Packs) {
			w.tell(p, false, "You can carry one pack at a time.")
			return
		}
		w.dismount(p, "You dismount.")
		w.realm.backs[p.charDBID] = g.Packs[n]
		g.Packs = append(g.Packs[:n], g.Packs[n+1:]...)
		w.packsMoved(p, "You take the pack on your back.")
	case rpSellWagon:
		if len(g.Goods) > 0 || len(g.Packs) > 0 {
			w.tell(p, false, "Empty it first.")
			return
		}
		p.Gold += g.kind().Cost * 2 / 5
		w.removeNPC(g.npc)
		delete(w.realm.wagons, p.charDBID)
		w.sendStats(p)
		w.packsMoved(p, "You sell your wagon.")
		w.sendDepot(p)
	}
}

// packsMoved saves and shows a change to a player's packs, wagon and bag.
func (w *World) packsMoved(p *Player, msg string) {
	w.realm.wagonDirt[p.charDBID] = true
	w.keep(p)
	w.sendInventory(p)
	w.sendWagon(p)
	w.showLooks(p)
	if msg != "" {
		w.tell(p, true, msg)
	}
}

func (w *World) buyWagon(p *Player, g *Wagon, n int) {
	npc, town := w.depotOf(p)
	switch {
	case npc == nil || town == "" || n < 0 || n >= len(wagonKinds):
		return
	case g != nil:
		w.tell(p, false, "You can look after one wagon. Sell the old one first.")
		return
	case p.Gold < wagonKinds[n].Cost:
		w.tell(p, false, fmt.Sprintf("That costs %d gold.", wagonKinds[n].Cost))
		return
	}
	p.Gold -= wagonKinds[n].Cost
	g = &Wagon{Owner: p.charDBID, Name: p.CharName, Kind: n, HP: wagonKinds[n].HP}
	w.realm.wagons[p.charDBID] = g
	x, y, ok := w.openSpot(npc.MapID, npc.X, npc.Y, 4)
	if !ok {
		x, y = p.X, p.Y
	}
	w.standWagon(g, npc.MapID, x, y)
	w.sendStats(p)
	w.packsMoved(p, "It is yours. Right-click it to lead it or load it.")
	w.sendDepot(p)
}

func (w *World) makePack(p *Player, g *Wagon, kind int) {
	_, town := w.depotOf(p)
	if town == "" || kind < 0 || kind >= goodsKinds {
		return
	}
	beside := w.wagonBeside(p)
	onWagon := beside != nil && len(beside.Packs) < beside.kind().Packs
	if !onWagon && w.realm.backs[p.charDBID] != nil {
		w.tell(p, false, "You have nowhere to put another pack.")
		return
	}
	worth, take := w.fillPack(p, kind)
	if worth < packWorth {
		w.tell(p, false, fmt.Sprintf("You have %d gold worth of %s. A pack takes %d.", int(worth), goodsNames[kind], packWorth))
		return
	}
	take()
	k := &Pack{Kind: kind, Worth: packWorth, From: town, Maker: p.charDBID, By: p.CharName, Faction: w.realm.memberOf[p.charDBID]}
	if onWagon {
		beside.Packs = append(beside.Packs, k)
	} else {
		w.dismount(p, "You dismount.")
		w.realm.backs[p.charDBID] = k
	}
	w.packsMoved(p, map[bool]string{true: "Packed and loaded on your wagon.", false: "You shoulder the pack. It slows you down."}[onWagon])
	w.sendDepot(p)
}

// dropPack leaves a pack on the ground for anyone.
func (w *World) dropPack(k *Pack, mapID, x, y int) {
	w.putOnGround(&GroundItem{MapID: mapID, X: x, Y: y, ObjIndex: tradePackObj, Amount: 1, Timeout: packLies, pack: k})
}

// pickPack takes a pack off the ground, onto the wagon if it is there.
func (w *World) pickPack(p *Player, gi *GroundItem) {
	k := gi.pack
	friend := k.Maker == p.charDBID || w.friends(k.Faction, w.realm.memberOf[p.charDBID])
	g := w.wagonBeside(p)
	switch {
	case g != nil && len(g.Packs) < g.kind().Packs:
		g.Packs = append(g.Packs, k)
	case w.realm.backs[p.charDBID] == nil:
		w.dismount(p, "You dismount.")
		w.realm.backs[p.charDBID] = k
	default:
		w.say(p, "You can carry one pack at a time.")
		return
	}
	k.Stolen = !friend
	w.removeGroundItem(gi.ID)
	msg := "You pick up the pack."
	if k.Stolen {
		msg = "This pack is " + k.By + "'s. A fence will buy it, or hand it to any trade factor for a reward."
	}
	w.packsMoved(p, msg)
}

// openPack breaks a pack open for half of what went into it.
func (w *World) openPack(p *Player, k *Pack) {
	if k == nil || p.InCombat {
		w.tell(p, false, "You cannot do that now.")
		return
	}
	stuff := [goodsKinds]int{steelObj, plankObj, clothObj, roastMeat, 391, steelObj}[k.Kind]
	o := w.gameData.GetObject(stuff)
	n := imax(1, int(float64(k.Worth)/2/goodsWorth(o)))
	w.begin(p, SkillMerchant, 8, "You cut the ropes...", func() {
		if w.realm.backs[p.charDBID] != k {
			return
		}
		if !w.giveItem(p, stuff, n) {
			w.tell(p, false, "You have no room for what is inside.")
			return
		}
		delete(w.realm.backs, p.charDBID)
		w.packsMoved(p, fmt.Sprintf("Inside you find %d %s.", n, o.Name))
	})
}

func (w *World) sendWagon(p *Player) {
	out := map[string]any{"has": false}
	if k := w.realm.backs[p.charDBID]; k != nil {
		out["back"] = map[string]any{"kind": goodsNames[k.Kind], "from": w.depotName(k.From), "stolen": w.stolenBy(k, p)}
	}
	if g := w.realm.wagons[p.charDBID]; g != nil {
		w.noteWagon(g)
		k := g.kind()
		out["has"], out["name"], out["kind"], out["hp"], out["max"], out["broken"], out["hitched"] = true, k.Name, g.Kind, g.HP, k.HP, g.Broken, g.hitched
		out["slots"], out["room"] = k.Slots, k.Packs
		if g.npc != nil {
			out["id"], out["map"], out["x"], out["y"] = g.npc.InstanceID, g.npc.MapID, g.npc.X, g.npc.Y
		}
		goods := g.Goods
		if goods == nil {
			goods = []Stack{}
		}
		out["goods"] = goods
		packs := []map[string]any{}
		for _, q := range g.Packs {
			packs = append(packs, map[string]any{"kind": goodsNames[q.Kind], "from": w.depotName(q.From), "stolen": w.stolenBy(q, p)})
		}
		out["packs"] = packs
	}
	w.sendRealm(p, ansWagon, out)
}

// scatter throws packs about a spot.
func (w *World) scatter(packs []*Pack, mapID, x, y int) {
	for _, k := range packs {
		px, py := x+rand.Intn(5)-2, y+rand.Intn(5)-2
		if !w.isTileWalkable(mapID, px, py) {
			px, py = x, y
		}
		w.dropPack(k, mapID, px, py)
	}
}
