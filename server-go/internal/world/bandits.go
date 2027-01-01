package world

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Robbery, by brigands on the roads and by players. A wagon that is beaten down
// spills its packs; one left alone can be pried open; and people can be held up
// for their gold.

const (
	ambushGap    = 120 // steps before the next ambush can come
	ambushOdds   = 260 // then one step in this many
	holdupWait   = 25  // seconds to answer
	holdupAgain  = 1800
	robberBounty = 75
	robberTicks  = 1200 // 5 minutes as a criminal
)

// wagonFair: a wagon can be attacked where its owner could be.
func (w *World) wagonFair(g *Wagon) bool {
	return g.npc != nil && !w.pkFree(g.npc.MapID, g.npc.X, g.npc.Y)
}

// roadDanger may bring brigands down on a laden wagon.
func (w *World) roadDanger(p *Player, g *Wagon) {
	g.steps++
	if len(g.Packs) == 0 || g.steps < ambushGap || rand.Intn(ambushOdds) != 0 || !w.wagonFair(g) || p.InCombat {
		return
	}
	if f := w.factionOf(p); f != nil && f.Calling == callBrigands {
		return // their own kind
	}
	if l := w.landAt(p.MapID, p.X, p.Y); l != nil && l.town() {
		return
	}
	w.ambush(p, g)
}

func (w *World) ambush(p *Player, g *Wagon) int {
	g.steps = 0
	dx, dy := wanderDelta(p.Heading)
	n := 0
	for i := 0; i < 1+(len(g.Packs)+1)/2; i++ {
		level := imax(1, imin(45, p.Level-1+rand.Intn(3)))
		if npc := w.addSoldier(&soldier{side: sideBrigands, until: time.Now().Unix() + 180}, level, p.MapID, p.X+dx*8, p.Y+dy*8, 4); npc != nil {
			n++
		}
	}
	if n > 0 {
		w.say(p, fmt.Sprintf("Brigands! %d of them are after your wagon!", n))
	}
	return n
}

// whyNotAttackWagon explains why a player may not attack a wagon.
func (w *World) whyNotAttackWagon(p *Player, g *Wagon) string {
	switch {
	case g.Owner == p.charDBID:
		return "That is your own wagon."
	case g.Broken:
		return "It is a wreck already."
	case w.friends(w.realm.memberOf[g.Owner], w.realm.memberOf[p.charDBID]):
		return "That is a friend's wagon."
	case !w.wagonFair(g) || w.pkFree(p.MapID, p.X, p.Y):
		return "Nobody may be robbed here."
	}
	return ""
}

// robs marks someone who goes for another's wagon.
func (w *World) robs(p *Player, g *Wagon) {
	if f := w.factionOf(p); f != nil && f.atWar(w.realm.memberOf[g.Owner]) {
		return
	}
	w.markCriminal(p, robberTicks)
}

// wagonHit is called when a wagon takes damage.
func (w *World) wagonHit(g *Wagon, by *Player) {
	if by != nil {
		w.robs(by, g)
	}
	now := time.Now().Unix()
	if now-g.seen < 20 {
		return
	}
	g.seen = now
	for _, o := range w.players {
		if o.charDBID == g.Owner {
			w.say(o, "Your wagon is being attacked!")
			w.sendWagon(o)
		}
	}
}

// wagonBroken spills the load. The wagon itself can always be repaired.
func (w *World) wagonBroken(npc *NPC, by *Player) {
	g := npc.wagon
	mapID, x, y := npc.MapID, npc.X, npc.Y
	g.Broken, g.hitched, g.trail = true, false, nil
	w.scatter(g.Packs, mapID, x, y)
	lost := len(g.Packs)
	g.Packs = nil
	// Half of each kind of loose goods falls off. What is left stays aboard.
	for i := range g.Goods {
		s := &g.Goods[i]
		if n := s.N / 2; n > 0 && i < 12 {
			w.dropItem(mapID, x+rand.Intn(3)-1, y+rand.Intn(3)-1, s.Obj, n, s.Enchant)
			s.N -= n
		}
	}
	g.HP = 1
	g.npc.HP = 1
	g.npc.Dead = false
	w.standWagon(g, mapID, x, y)
	w.realm.wagonDirt[g.Owner] = true
	var owner *Player
	for _, o := range w.players {
		if o.charDBID == g.Owner {
			owner = o
		}
	}
	if by != nil {
		w.earnRenown(by, callBrigands, 10+10*lost)
		by.Bounty += robberBounty * (1 + lost)
		w.sendBounty(by)
	}
	if owner != nil {
		w.say(owner, "Your wagon is wrecked and the load is on the ground!")
		w.sendWagon(owner)
	}
	w.keep(owner)
}

func (w *World) sendBounty(p *Player) {
	wr := proto.NewWriter(16 + len(p.CharName))
	wr.WriteI32(p.InstanceID)
	wr.WriteStr(p.CharName)
	wr.WriteI32(int32(p.Bounty))
	w.toSeers(p.InstanceID, proto.MsgSBountyUpdate, wr.Bytes())
}

// pry takes one pack off a wagon that stands unguarded.
func (w *World) pry(p *Player, id int32) {
	npc := w.npcs[id]
	if npc == nil || npc.wagon == nil || !near(p, npc.MapID, npc.X, npc.Y, 2) {
		w.tell(p, false, "You are too far away.")
		return
	}
	g := npc.wagon
	if why := w.whyNotAttackWagon(p, g); why != "" {
		w.tell(p, false, why)
		return
	}
	switch {
	case len(g.Packs) == 0:
		w.tell(p, false, "There are no packs on it.")
		return
	case w.realm.backs[p.charDBID] != nil:
		w.tell(p, false, "You can carry one pack at a time.")
		return
	case p.InCombat:
		w.tell(p, false, "Not in the middle of a fight.")
		return
	}
	w.robs(p, g)
	w.wagonHit(g, nil)
	w.begin(p, SkillLockpicking, pryTime, "You work at the ropes...", func() {
		if g.npc == nil || len(g.Packs) == 0 || !near(p, g.npc.MapID, g.npc.X, g.npc.Y, 2) || w.realm.backs[p.charDBID] != nil {
			w.tell(p, false, "You did not get it.")
			return
		}
		k := g.Packs[len(g.Packs)-1]
		g.Packs = g.Packs[:len(g.Packs)-1]
		k.Stolen = true
		w.dismount(p, "")
		w.realm.backs[p.charDBID] = k
		w.realm.wagonDirt[g.Owner] = true
		p.Bounty += robberBounty
		w.sendBounty(p)
		w.earnRenown(p, callBrigands, 15)
		w.packsMoved(p, "You have a pack. Find a fence to sell it.")
		for _, o := range w.players {
			if o.charDBID == g.Owner {
				w.say(o, "Somebody has taken a pack off your wagon!")
				w.sendWagon(o)
			}
		}
	})
}

// ---------------------------------------------------------------------------
// Stand and deliver
// ---------------------------------------------------------------------------

type holdup struct {
	robber int32
	gold   int
	ends   int64
}

// holdUp demands gold from someone nearby.
func (w *World) holdUp(p *Player, id int32, gold int) {
	v := w.players[id]
	if v == nil || v == p || !near(p, v.MapID, v.X, v.Y, 3) || v.unseen() {
		w.tell(p, false, "They are too far away.")
		return
	}
	key := p.charDBID<<32 ^ v.charDBID
	now := time.Now().Unix()
	why := w.whyNotAttack(p, v)
	switch {
	case why != "":
	case w.friends(w.realm.memberOf[p.charDBID], w.realm.memberOf[v.charDBID]):
		why = "They are a friend."
	case v.Level < foundLevel:
		why = "They have nothing worth taking."
	case p.InCombat || v.InCombat:
		why = "Not in the middle of a fight."
	case w.realm.holdups[v.InstanceID] != nil:
		why = "Somebody is already holding them up."
	case now-w.realm.robbed[key] < holdupAgain:
		why = "You have robbed them already. Leave them be for a while."
	}
	if why != "" {
		w.tell(p, false, why)
		return
	}
	gold = imax(10, imin(gold, 100+v.Level*50)) // no one can be asked for everything they own
	w.realm.robbed[key] = now
	w.realm.holdups[v.InstanceID] = &holdup{p.InstanceID, gold, now + holdupWait}
	w.reveal(p)
	w.markCriminal(p, robberTicks)
	w.sayAloud(p, fmt.Sprintf("Stand and deliver! %d gold, or your life!", gold))
	w.sendRealm(v, ansHoldup, map[string]any{"who": p.CharName, "gold": gold, "secs": holdupWait})
}

func (w *World) answerHoldup(p *Player, pay bool) {
	h := w.realm.holdups[p.InstanceID]
	if h == nil {
		return
	}
	delete(w.realm.holdups, p.InstanceID)
	robber := w.players[h.robber]
	if robber == nil || !near(robber, p.MapID, p.X, p.Y, viewRange) {
		w.say(p, "The robber is gone.")
		return
	}
	if !pay {
		w.say(p, "You refuse. They are an outlaw now: you may defend yourself.")
		w.say(robber, p.CharName+" refuses to pay!")
		return
	}
	got := imin(h.gold, p.Gold)
	p.Gold -= got
	robber.Gold += got
	robber.Bounty += robberBounty
	w.sendBounty(robber)
	w.earnRenown(robber, callBrigands, imin(40, got/10))
	w.keep(p, robber)
	w.sendStats(p)
	w.sendStats(robber)
	w.say(p, fmt.Sprintf("You hand over %d gold.", got))
	w.say(robber, fmt.Sprintf("%s hands over %d gold.", p.CharName, got))
}

func (w *World) tickHoldups() {
	now := time.Now().Unix()
	for id, h := range w.realm.holdups {
		if now >= h.ends {
			if p := w.players[id]; p != nil {
				w.answerHoldup(p, false)
			} else {
				delete(w.realm.holdups, id)
			}
		}
	}
}
