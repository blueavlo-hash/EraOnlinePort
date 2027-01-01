package world

import (
	"fmt"
	"math/rand"
	"sort"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Lands are places a faction can hold: outposts out in the wild, towns, and the
// old keep. Each has a banner. Whoever clears the guards and stands at the
// banner long enough takes it. An outpost can be attacked at any time; a town
// only in a siege, which is announced a day ahead.

const (
	bannerReach   = 6  // tiles from the banner that count as holding it
	guardReach    = 14 // guards this near must fall first
	outpostRadius = 25 // where taking part in the fight is no crime
	townRadius    = 45
	outpostHold   = 90 // seconds at the banner
	townHold      = 240
	truceTime     = 2 * 3600
	siegeCost     = 5000
	siegeNotice   = 20 * 3600 // at least this long before a player-held town is attacked
	siegeCrown    = 10 * 60   // the crown gets less
	siegeLasts    = 40 * 60
	stockMost     = 24 // hours of produce an outpost keeps
	guardWait     = 60 // seconds before a fallen guard is replaced
	guardCost     = 400
	maxGuards     = 8
	sideBrigands  = -1
	sideCrown     = 0
)

// Land is the state of one place. Holder 0 is the crown for a town, and the
// brigands for an outpost.
type Land struct {
	Holder  int           `json:"holder"`
	Since   int64         `json:"since"`
	Truce   int64         `json:"truce"`
	Stock   int           `json:"stock"`
	Hour    int           `json:"hour"`   // when its sieges begin, UTC
	Guards  int           `json:"guards"` // hired on top of the usual ones
	SiegeBy int           `json:"siege_by"`
	SiegeAt int64         `json:"siege_at"`
	Won     map[int]int64 `json:"won"` // when each faction last earned renown here

	def      *gamedata.LandDef
	mapID    int
	x, y     int
	taker    int // who is at the banner
	progress int
	foes     map[int]int64   // factions that attacked it lately
	foemen   map[int64]int64 // and people without one
	replace  int
	secs     int  // towards the next hour of produce
	begun    bool // the siege has been announced
	raidIn   int  // seconds to the next brigand raid
	dirty    bool
}

func newLand(w *World, def *gamedata.LandDef) *Land {
	l := &Land{def: def, Hour: 20, Won: map[int]int64{}, foes: map[int]int64{}, foemen: map[int64]int64{}, raidIn: 3600 + rand.Intn(5400)}
	l.mapID, l.x, l.y = w.gameData.Place(def.Map, def.X, def.Y)
	return l
}

func (l *Land) town() bool { return l.def.Kind == "town" || l.def.Kind == "keep" }

func (l *Land) radius() int {
	if l.town() {
		return townRadius
	}
	return outpostRadius
}

// side is who its guards fight for.
func (l *Land) side() int {
	if l.Holder == 0 && !l.town() {
		return sideBrigands
	}
	return l.Holder
}

func (l *Land) besieged() bool {
	now := time.Now().Unix()
	return l.SiegeBy != 0 && now >= l.SiegeAt && now < l.SiegeAt+siegeLasts
}

// contested: fighting over it is going on.
func (l *Land) contested() bool {
	if l.town() {
		return l.besieged()
	}
	if l.progress > 0 {
		return true
	}
	now := time.Now().Unix()
	for _, t := range l.foes {
		if now-t < 300 {
			return true
		}
	}
	return false
}

func (w *World) landAt(mapID, x, y int) *Land {
	for _, l := range w.realm.lands {
		if l.mapID == mapID && dist(x, y, l.x, l.y) <= l.radius() {
			return l
		}
	}
	return nil
}

func (w *World) holderName(l *Land) string {
	if f := w.realm.factions[l.Holder]; f != nil {
		return f.Name
	}
	if l.town() {
		return "the Crown"
	}
	return "brigands"
}

// fighting reports whether a and b are on opposite sides of a fight for land
// around them, so that it is neither forbidden nor a crime.
func (w *World) fighting(a, b *Player) bool {
	l := w.landAt(a.MapID, a.X, a.Y)
	if l == nil || l != w.landAt(b.MapID, b.X, b.Y) || !l.contested() {
		return false
	}
	return w.takesPart(l, a, b) || w.takesPart(l, b, a)
}

func (w *World) takesPart(l *Land, attacker, defender *Player) bool {
	af, df := w.realm.memberOf[attacker.charDBID], w.realm.memberOf[defender.charDBID]
	if af == 0 || df == 0 || w.friends(af, df) {
		return false
	}
	_, attacks := l.foes[af]
	if l.town() {
		attacks = w.friends(l.SiegeBy, af)
	}
	if !attacks {
		return false
	}
	_, rival := l.foes[df]
	return w.friends(l.Holder, df) || (rival && !l.town())
}

// openFoes: at war, or fighting over land. Harming each other is no crime.
func (w *World) openFoes(a, b *Player) bool {
	f := w.factionOf(a)
	return (f != nil && f.atWar(w.realm.memberOf[b.charDBID])) || w.fighting(a, b)
}

// ---------------------------------------------------------------------------
// Soldiers: guards, raiders and road brigands
// ---------------------------------------------------------------------------

type soldier struct {
	side  int
	land  *Land // where it belongs, nil for road brigands
	raid  bool  // comes to take the place
	foe   int32 // the soldier or wagon it fights
	until int64 // leaves after this, 0 = never
	look  int
	slain bool // its fall has been dealt with
}

// soldierDef makes fighters of about a given level.
func (w *World) soldierDef(side, level int) *gamedata.NPCData {
	index := 9 // a bandit
	if side != sideBrigands {
		index = 57
	}
	def := gamedata.NPCData{}
	if base := w.gameData.GetNPC(index); base != nil {
		def = *base
	}
	def.Name = "a brigand"
	def.Gold, def.LootChance = 8+3*level, 8
	if side != sideBrigands {
		def.Name, def.Gold, def.LootChance = "a crown soldier", 0, 1000
		def.ShopItems = [40]int{}
		if f := w.realm.factions[side]; f != nil {
			def.Name = "a guard of " + f.Name
		}
	}
	def.Index, def.NPCType = 0, 900
	def.Level = level
	def.MinHP, def.MaxHP = 45+9*level, 55+10*level
	def.MinDmg, def.MaxDmg = 3+level/3, 7+level/2
	def.Defense = level / 4
	def.ExpReward = 12 + 6*level
	def.Hostile, def.Attackable, def.Tameable, def.Vendor = true, true, false, false
	return &def
}

func (w *World) addSoldier(s *soldier, level, mapID, x, y, r int) *NPC {
	x, y, ok := w.openSpot(mapID, x, y, r)
	if !ok {
		return nil
	}
	npc := w.addNPC(w.soldierDef(s.side, level), mapID, x, y)
	npc.war = s
	return npc
}

// sideFoe: would a soldier fight this player?
func (w *World) sideFoe(s *soldier, p *Player) bool {
	if p.unseen() || p.Spectating || p.CarriedByID != 0 || p.HP <= 0 {
		return false
	}
	id := w.realm.memberOf[p.charDBID]
	f := w.realm.factions[id]
	if s.side == sideBrigands {
		return f == nil || f.Calling != callBrigands || (s.land != nil && s.land.foes[id] > 0)
	}
	if s.side > 0 && w.friends(s.side, id) {
		return false
	}
	now := time.Now().Unix()
	if s.land != nil {
		if now-s.land.foes[id] < 600 && id != 0 || now-s.land.foemen[p.charDBID] < 600 {
			return true
		}
		if s.land.besieged() && w.friends(s.land.SiegeBy, id) {
			return true
		}
	}
	return p.criminalTicks > 0 || (f != nil && f.atWar(s.side))
}

func (w *World) tickSoldier(npc *NPC, rooted bool) {
	s := npc.war
	if s.until > 0 && time.Now().Unix() > s.until && npc.Target == 0 {
		w.removeNPC(npc)
		return
	}
	if s.look--; s.look <= 0 {
		s.look = 4
		w.lookForFoe(npc)
	}
	if foe := w.npcs[s.foe]; foe != nil && !foe.Dead && foe.MapID == npc.MapID {
		if dist(foe.X, foe.Y, npc.X, npc.Y) > 1 {
			if !rooted {
				w.approach(npc, foe.X, foe.Y)
			}
		} else if npc.CombatCooldown == 0 {
			npc.CombatCooldown = npcSwingTicks
			w.face(npc, foe.X, foe.Y)
			w.swing(npc.InstanceID, foe.InstanceID, 0)
			dmg, evaded := resolveAttack(npc.Def.MinDmg, npc.Def.MaxDmg, npcLevel(npc.Def), foe.Def.Defense, npcLevel(foe.Def), 0.10)
			if evaded {
				w.toSeers(foe.InstanceID, proto.MsgSDamage, buildDamage(foe.InstanceID, 0, true))
			} else {
				w.hurtNPC(nil, foe, dmg)
				if foe.war != nil && foe.war.foe == 0 && foe.Target == 0 {
					foe.war.foe = npc.InstanceID
				}
			}
		}
		return
	}
	s.foe = 0
	if p := w.players[npc.Target]; p != nil && p.MapID == npc.MapID && w.sideFoe(s, p) && dist(p.X, p.Y, npc.X, npc.Y) <= npcGiveUpRange {
		if dist(p.X, p.Y, npc.X, npc.Y) > 1 {
			if !rooted {
				w.approach(npc, p.X, p.Y)
			}
		} else if npc.CombatCooldown == 0 {
			npc.CombatCooldown = npcSwingTicks
			w.face(npc, p.X, p.Y)
			w.swing(npc.InstanceID, p.InstanceID, 0)
			w.npcAttackPlayer(npc, p)
		}
		return
	}
	npc.Target = 0
	if rooted {
		return
	}
	hx, hy, reach := npc.SpawnX, npc.SpawnY, 2
	if s.raid && s.land != nil {
		hx, hy, reach = s.land.x, s.land.y, 3
	}
	if dist(npc.X, npc.Y, hx, hy) > reach {
		w.approach(npc, hx, hy)
	} else if npc.WanderTimer--; npc.WanderTimer <= 0 {
		npc.WanderTimer = 20 + rand.Intn(60)
		w.stepNPC(npc, wanderDirections[rand.Intn(4)])
		npc.HP = imin(npc.MaxHP, npc.HP+npc.MaxHP/20)
	}
}

// lookForFoe picks the nearest enemy a soldier can see, man or wagon.
func (w *World) lookForFoe(npc *NPC) {
	s := npc.war
	if s.land != nil && !s.raid && dist(npc.X, npc.Y, s.land.x, s.land.y) > guardReach+6 {
		npc.Target, s.foe = 0, 0 // back to the post
		return
	}
	best := npcSightRange + 1
	if s.raid || s.land == nil {
		best += 4
	}
	target, foe := int32(0), int32(0)
	for _, p := range w.players {
		if p.MapID == npc.MapID && w.sideFoe(s, p) {
			if d := dist(p.X, p.Y, npc.X, npc.Y); d < best {
				best, target = d, p.InstanceID
			}
		}
	}
	for _, o := range w.npcs {
		if o.Dead || o.MapID != npc.MapID || o == npc {
			continue
		}
		enemy := o.war != nil && o.war.side != s.side && !w.friends(o.war.side, s.side) && (o.war.raid || s.raid || o.war.side == sideBrigands || s.side == sideBrigands)
		if o.wagon != nil && s.side == sideBrigands && !o.wagon.Broken && w.wagonFair(o.wagon) {
			enemy = true
		}
		if enemy {
			if d := dist(o.X, o.Y, npc.X, npc.Y); d < best {
				best, target, foe = d, 0, o.InstanceID
			}
		}
	}
	npc.Target, s.foe = target, foe
}

// soldierHurt is called when a player strikes a soldier.
func (w *World) soldierHurt(npc *NPC, by *Player) {
	if l := npc.war.land; l != nil {
		now := time.Now().Unix()
		if id := w.realm.memberOf[by.charDBID]; id != 0 {
			if now-l.foes[id] > 300 && l.Holder > 0 {
				w.tellFaction(w.realm.factions[l.Holder], fmt.Sprintf("%s is under attack by %s!", l.def.Name, w.realm.factions[id].Name))
			}
			l.foes[id] = now
		} else {
			l.foemen[by.charDBID] = now
		}
	}
	if npc.Target == 0 && npc.war.foe == 0 {
		npc.Target = by.InstanceID
	}
}

// soldierDied: nobody respawns in place; the land sends someone new.
func (w *World) soldierDied(npc *NPC, killer *Player) {
	if killer != nil {
		w.earnRenown(killer, callArms, 2)
	}
	delete(w.npcs, npc.InstanceID)
}

// ---------------------------------------------------------------------------
// Time
// ---------------------------------------------------------------------------

// tickLands runs once a second.
func (w *World) tickLands() {
	guards, raiders := map[*Land]int{}, map[*Land]int{}
	for _, npc := range w.npcs {
		if s := npc.war; s != nil && s.land != nil && !npc.Dead {
			if s.raid {
				if dist(npc.X, npc.Y, s.land.x, s.land.y) <= bannerReach {
					raiders[s.land]++
				}
			} else {
				guards[s.land]++
			}
		}
	}
	changed := false
	for _, l := range w.realm.lands {
		if w.tickLand(l, guards[l], raiders[l]) {
			changed = true
		}
	}
	if changed {
		w.keep()
		for _, p := range w.players {
			w.sendLands(p)
		}
	}
}

func (w *World) tickLand(l *Land, guards, raiders int) (changed bool) {
	now := time.Now().Unix()
	holder := w.realm.factions[l.Holder]

	// A siege ends when its time is up.
	if l.SiegeBy != 0 {
		by := w.realm.factions[l.SiegeBy]
		switch {
		case by == nil || now >= l.SiegeAt+siegeLasts:
			w.proclaim(fmt.Sprintf("The siege of %s is over. It remains with %s.", l.def.Name, w.holderName(l)))
			if holder != nil {
				holder.Renown += 100
				holder.note("Held "+l.def.Name+" against a siege", 0)
			}
			l.SiegeBy, l.SiegeAt, l.progress, l.taker, l.dirty, l.begun = 0, 0, 0, 0, true, false
			w.dismissGuards(l)
			return true
		case now >= l.SiegeAt && !l.begun:
			l.begun = true
			w.proclaim(fmt.Sprintf("%s lays siege to %s! It lasts %d minutes.", by.Name, l.def.Name, siegeLasts/60))
			changed = true
		}
	}

	// Guards. A town only needs them when it is attacked.
	want := l.def.Guards + l.Guards
	if l.town() && !l.besieged() {
		want = 0
	}
	if guards < want && l.progress == 0 {
		if l.replace--; l.replace <= 0 {
			l.replace = guardWait
			if !l.contested() && !w.watched(l) {
				l.replace = 1 // nobody is looking
			}
			w.addSoldier(&soldier{side: l.side(), land: l}, l.def.Level, l.mapID, l.x, l.y, 5)
		}
	}

	if l.stand(w, guards, raiders) {
		changed = true
	}

	// Produce, and its share of gold for the holder.
	if l.Holder != 0 && !l.town() {
		if l.secs++; l.secs >= 3600 {
			l.secs = 0
			l.Stock = imin(stockMost, l.Stock+1)
			if holder != nil {
				holder.earn(l.def.Gold, "Dues from "+l.def.Name)
			}
			l.dirty = true
			changed = true
		}
		// Brigands want it back, but only when somebody is there to defend it.
		if holder != nil && len(w.membersOnline(holder)) > 0 {
			if l.raidIn--; l.raidIn <= 0 {
				l.raidIn = 7200 + rand.Intn(7200)
				w.raidLand(l)
			}
		}
	}
	return changed
}

func (w *World) watched(l *Land) bool {
	for _, p := range w.players {
		if near(p, l.mapID, l.x, l.y, viewRange) {
			return true
		}
	}
	return false
}

func (w *World) dismissGuards(l *Land) {
	for _, npc := range w.npcs {
		if npc.war != nil && npc.war.land == l && !npc.Dead {
			w.removeNPC(npc)
		}
	}
}

// stand works out who holds the banner this second.
func (l *Land) stand(w *World, guards, raiders int) bool {
	now := time.Now().Unix()
	if now < l.Truce || (l.town() && !l.besieged()) {
		l.progress, l.taker = 0, 0
		return false
	}
	defended, here := false, map[int]int{}
	for _, p := range w.players {
		if !near(p, l.mapID, l.x, l.y, bannerReach) || p.HP <= 0 || p.unseen() || p.Spectating {
			continue
		}
		id := w.realm.memberOf[p.charDBID]
		f := w.realm.factions[id]
		if l.Holder != 0 && w.friends(l.Holder, id) {
			defended = true
		} else if f != nil && (!l.town() || id == l.SiegeBy) && (l.town() || w.mayHold(f, l) == "") {
			if _, fought := l.foes[id]; fought || l.taker == id || guards == 0 {
				here[id]++
			}
		}
	}
	if raiders > 0 && l.Holder > 0 {
		here[sideBrigands] = raiders
	}
	if defended || guards > 0 || len(here) != 1 || (len(here) == 1 && l.taker != 0 && here[l.taker] == 0) {
		// Guards standing, or more than one side there: nobody gains.
		if l.progress = imax(0, l.progress-2); l.progress == 0 {
			l.taker = 0
		}
		return false
	}
	need := outpostHold
	if l.town() {
		need = townHold
	}
	for id := range here {
		if l.taker == 0 {
			l.taker, l.progress = id, 0
			who := "Brigands are"
			if f := w.realm.factions[id]; f != nil {
				who = f.Name + " is"
				l.foes[id] = now
				w.tellFaction(f, fmt.Sprintf("Hold the banner of %s for %d seconds!", l.def.Name, need))
			}
			w.tellFaction(w.realm.factions[l.Holder], who+" taking "+l.def.Name+"!")
		}
	}
	l.progress++
	if l.progress%15 == 0 && l.progress < need {
		w.sayNear(l.mapID, l.x, l.y, fmt.Sprintf("%s falls in %d seconds.", l.def.Name, need-l.progress))
	}
	if l.progress < need {
		return false
	}
	w.takeLand(l, l.taker)
	return true
}

// takeLand is a place won by force.
func (w *World) takeLand(l *Land, by int) {
	old, f := w.holderName(l), w.realm.factions[l.Holder]
	now := time.Now().Unix()
	if f != nil {
		f.note("Lost "+l.def.Name, 0)
	}
	name := "Brigands"
	if n := w.realm.factions[by]; n != nil {
		name = n.Name
		prize := 120
		if l.town() {
			prize = 1000
		}
		if now-l.Won[by] > 24*3600 { // not again for the same place on the same day
			l.Won[by] = now
			if n.Calling == callArms {
				prize += prize / 2
			}
			n.Renown += prize
		}
		n.note("Took "+l.def.Name, 0)
	} else {
		by = 0
	}
	w.giveLand(l, by)
	l.Truce = now + truceTime
	w.proclaim(fmt.Sprintf("%s has taken %s from %s!", name, l.def.Name, old))
	for _, p := range w.players {
		if w.realm.memberOf[p.charDBID] == by && by != 0 {
			w.sendFaction(p)
		}
	}
}

func (w *World) giveLand(l *Land, to int) {
	l.Holder, l.Since, l.Guards, l.Stock, l.secs = to, time.Now().Unix(), 0, 0, 0
	l.SiegeBy, l.SiegeAt, l.progress, l.taker, l.replace, l.begun = 0, 0, 0, 0, 0, false
	l.foes, l.foemen = map[int]int64{}, map[int64]int64{}
	l.dirty = true
	w.dismissGuards(l)
}

// raidLand sends brigands to take an outpost back.
func (w *World) raidLand(l *Land) {
	n := 0
	for _, off := range rand.Perm(4) {
		dx, dy := wanderDelta(wanderDirections[off])
		x, y, ok := w.openSpot(l.mapID, l.x+dx*20, l.y+dy*20, 4)
		if !ok {
			continue
		}
		for i := 0; i < l.def.Guards+l.Guards/2+1; i++ {
			if w.addSoldier(&soldier{side: sideBrigands, land: l, raid: true, until: time.Now().Unix() + 900}, l.def.Level, l.mapID, x, y, 4) != nil {
				n++
			}
		}
		break
	}
	if n > 0 {
		w.tellFaction(w.realm.factions[l.Holder], fmt.Sprintf("Brigands are marching on %s! %d of them.", l.def.Name, n))
	}
}

// ---------------------------------------------------------------------------
// Orders
// ---------------------------------------------------------------------------

// mayHold explains why a faction cannot hold one more place like l.
func (w *World) mayHold(f *Faction, l *Land) string {
	towns, outposts := 0, 0
	for _, o := range w.realm.lands {
		if o.Holder == f.ID {
			if o.town() {
				towns++
			} else {
				outposts++
			}
		}
	}
	t := tiers[f.Tier]
	switch {
	case l.def.Kind == "keep" && f.Tier < len(tiers)-1:
		return "Only a " + tiers[len(tiers)-1].Name + " can hold the keep."
	case l.town() && towns >= t.Towns:
		return fmt.Sprintf("A %s can hold %d towns.", t.Name, t.Towns)
	case !l.town() && outposts >= t.Outposts:
		return fmt.Sprintf("A %s can hold %d outposts.", t.Name, t.Outposts)
	}
	return ""
}

func (w *World) landRequest(p *Player, op int, id string, n int) {
	l := w.realm.lands[id]
	f := w.factionOf(p)
	if l == nil {
		return
	}
	if f == nil {
		w.tell(p, false, "You are not in a faction.")
		return
	}
	rank := w.rankOf(p)
	if op != rpSiege && l.Holder != f.ID {
		w.tell(p, false, l.def.Name+" is not yours.")
		return
	}
	now := time.Now().Unix()
	switch op {
	case rpCollect:
		if l.town() || rank < rankMember {
			return
		}
		if !near(p, l.mapID, l.x, l.y, bannerReach) {
			w.tell(p, false, "Collect it at the banner there.")
			return
		}
		if l.Stock == 0 {
			w.tell(p, false, "Nothing is ready yet. It makes a new load every hour.")
			return
		}
		obj := w.gameData.GetObject(l.def.Goods)
		amount := l.Stock * l.def.Amount
		if g := w.wagonBeside(p); g != nil && g.stow(l.def.Goods, 0, amount) {
			w.realm.wagonDirt[p.charDBID] = true
			w.sendWagon(p)
			w.tell(p, true, fmt.Sprintf("%d %s loaded on your wagon.", amount, obj.Name))
		} else if w.giveItem(p, l.def.Goods, amount) {
			w.sendInventory(p)
			w.tell(p, true, fmt.Sprintf("You collect %d %s.", amount, obj.Name))
		} else {
			w.tell(p, false, "You have no room for it. Bring a wagon.")
			return
		}
		l.Stock = 0
		f.note(fmt.Sprintf("%s collected %d %s", p.CharName, amount, obj.Name), 0)
	case rpGuards:
		if rank < rankOfficer {
			w.tell(p, false, "Your rank does not allow that.")
			return
		}
		if l.Guards >= maxGuards-l.def.Guards {
			w.tell(p, false, "There is no room for more guards.")
			return
		}
		if f.Gold < guardCost {
			w.tell(p, false, fmt.Sprintf("Another guard costs %d gold from the treasury.", guardCost))
			return
		}
		f.Gold -= guardCost
		l.Guards++
		f.note("A guard for "+l.def.Name, -guardCost)
		w.tell(p, true, fmt.Sprintf("Another guard for %s. It now has %d.", l.def.Name, l.def.Guards+l.Guards))
	case rpHour:
		if rank < rankLeader || n < 0 || n > 23 || !l.town() || l.SiegeBy != 0 {
			w.tell(p, false, "You cannot change that now.")
			return
		}
		l.Hour = n
		w.tell(p, true, fmt.Sprintf("Sieges of %s begin at %02d:00 UTC.", l.def.Name, n))
	case rpSiege:
		why := ""
		if !l.town() {
			w.tell(p, false, "An outpost needs no siege: beat the guards and stand at the banner.")
			return
		}
		near := false
		for _, o := range w.realm.lands {
			near = near || (o.Holder == f.ID && o.def.Near == l.def.ID)
		}
		switch {
		case rank < rankLeader:
			why = "Your rank does not allow that."
		case w.friends(l.Holder, f.ID):
			why = "It belongs to you or a friend."
		case f.Tier < tierNoble:
			why = "Only a " + tiers[tierNoble].Name + " can lay siege to a town."
		case !near:
			why = "First hold an outpost near " + l.def.Name + "."
		case l.SiegeBy != 0:
			why = "A siege is already on its way there."
		case now < l.Truce:
			why = "It has just changed hands. Wait a while."
		case f.Gold < siegeCost:
			why = fmt.Sprintf("A siege costs %d gold from the treasury.", siegeCost)
		default:
			why = w.mayHold(f, l)
		}
		if why != "" {
			w.tell(p, false, why)
			return
		}
		f.Gold -= siegeCost
		l.SiegeBy, l.SiegeAt = f.ID, now+siegeCrown
		if l.Holder > 0 {
			at := time.Unix(now+siegeNotice, 0).UTC()
			at = time.Date(at.Year(), at.Month(), at.Day(), l.Hour, 0, 0, 0, time.UTC)
			for at.Unix() < now+siegeNotice {
				at = at.Add(24 * time.Hour)
			}
			l.SiegeAt = at.Unix()
		}
		f.note("Siege of "+l.def.Name, -siegeCost)
		w.proclaim(fmt.Sprintf("%s will lay siege to %s, held by %s, in %s.", f.Name, l.def.Name, w.holderName(l), span(l.SiegeAt-now)))
	default:
		return
	}
	l.dirty = true
	w.keep(p)
	w.sendFaction(p)
	for _, o := range w.players {
		w.sendLands(o)
	}
}

func span(secs int64) string {
	if secs < 90*60 {
		return fmt.Sprintf("%d minutes", (secs+59)/60)
	}
	return fmt.Sprintf("%d hours", (secs+1800)/3600)
}

// toll pays the holder of a town its share of what is traded there.
func (w *World) toll(p *Player, amount int, why string) {
	l := w.landAt(p.MapID, p.X, p.Y)
	if l == nil {
		l = w.landInside(p)
	}
	if l == nil || !l.town() || amount < 20 {
		return
	}
	if f := w.realm.factions[l.Holder]; f != nil {
		f.earn(amount/20, why+" in "+l.def.Name)
	}
}

// landInside finds the town whose houses a player is in: the one they came from.
func (w *World) landInside(p *Player) *Land { return w.realm.lands[p.lastTown] }

// homeLand is where a player wakes up after falling: the nearest place their
// faction holds in peace, if that is nearer than the usual one.
func (w *World) homeLand(p *Player) *Land {
	var best *Land
	bestDist := 400
	for _, l := range w.realm.lands {
		if l.Holder != 0 && l.Holder == w.realm.memberOf[p.charDBID] && l.mapID == p.MapID && !l.contested() {
			if d := dist(l.x, l.y, p.X, p.Y); d < bestDist {
				best, bestDist = l, d
			}
		}
	}
	return best
}

func (w *World) sendLands(p *Player) {
	now := time.Now().Unix()
	type land struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Kind   string `json:"kind"`
		Map    int    `json:"map"`
		X      int    `json:"x"`
		Y      int    `json:"y"`
		R      int    `json:"r"`
		Holder int    `json:"holder"`
		Who    string `json:"who"`
		Tag    string `json:"tag"`
		Color  int    `json:"color"`
		Near   string `json:"near"`
		Goods  int    `json:"goods"`
		Amount int    `json:"amount"`
		Stock  int    `json:"stock"`
		Guards int    `json:"guards"`
		Level  int    `json:"level"`
		Truce  int64  `json:"truce"`
		Siege  int64  `json:"siege"` // seconds until it begins, negative while it runs
		By     string `json:"by"`
		Hour   int    `json:"hour"`
		Depot  bool   `json:"depot"`
	}
	out := []land{}
	for _, l := range w.realm.lands {
		e := land{ID: l.def.ID, Name: l.def.Name, Kind: l.def.Kind, Map: l.mapID, X: l.x, Y: l.y, R: l.radius(), Holder: l.Holder, Who: w.holderName(l), Color: -1,
			Near: l.def.Near, Goods: l.def.Goods, Amount: l.def.Amount, Guards: l.def.Guards + l.Guards, Level: l.def.Level, Truce: max(0, l.Truce-now), Hour: l.Hour}
		if f := w.realm.factions[l.Holder]; f != nil {
			e.Tag, e.Color = f.Tag, f.Color
			if f.ID == w.realm.memberOf[p.charDBID] {
				e.Stock = l.Stock
			}
		}
		if by := w.realm.factions[l.SiegeBy]; by != nil {
			e.By, e.Siege = by.Name, l.SiegeAt-now
			if e.Siege == 0 {
				e.Siege = -1
			}
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	w.sendRealm(p, ansLands, out)
}
