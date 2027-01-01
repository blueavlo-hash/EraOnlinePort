package world

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Spell target types, as in spells.json.
const (
	SpellTargetSelf        = 0
	SpellTargetSingleEnemy = 1
	SpellTargetSingleAlly  = 2
	SpellTargetGroundAOE   = 3
	SpellTargetSelfAOE     = 4
)

// anchorPoint is a spot remembered by the Teleport/Anchor spell.
type anchorPoint struct{ mapID, x, y int }

// spellMagery is the Magery needed to learn a spell from its scroll.
func spellMagery(spell *gamedata.SpellData) int { return imin(40, spell.MPCost/8) }

// spellCost is the mana a player pays: up to 30% less with Magery.
func spellCost(p *Player, spell *gamedata.SpellData) int {
	return spell.MPCost - spell.MPCost*imin(100, p.getSkillLevel(SkillMagery))*3/1000
}

// spellPower scales a spell's numbers with Magery: +1% per level.
func spellPower(p *Player, n int) int {
	return n + n*p.getSkillLevel(SkillMagery)/100
}

// handleCastSpell processes C_CAST_SPELL: spell:u8, target:i32, x:i16, y:i16.
// Nothing is spent unless the spell can really be cast.
func (w *World) handleCastSpell(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	id8, err := r.ReadU8()
	if err != nil {
		return
	}
	targetID, err := r.ReadI32()
	if err != nil {
		return
	}
	tx16, _ := r.ReadI16()
	ty16, _ := r.ReadI16()
	id, tx, ty := int(id8), int(tx16), int(ty16)

	spell := w.gameData.GetSpell(id)
	if spell == nil || !p.knowsSpell(id) {
		return
	}
	cost := spellCost(p, spell)
	switch {
	case p.Spectating:
		w.say(p, "You cannot cast while spectating.")
		return
	case hasEffect(p, FXStun):
		w.say(p, "You are stunned!")
		return
	case p.CarriedByID != 0:
		w.say(p, "You cannot cast while being carried.")
		return
	case time.Now().Before(p.spellReady[id]):
		w.say(p, "That spell is on cooldown.")
		return
	case p.MP < cost:
		w.say(p, "Not enough mana.")
		return
	}
	w.dismount(p, "You dismount.")

	var npc *NPC
	var target *Player
	reach := imax(1, spell.Range)
	switch spell.SpellType {
	case SpellTargetSelf, SpellTargetSelfAOE:
		tx, ty = p.X, p.Y
		target = p
	case SpellTargetSingleAlly:
		target = w.players[targetID]
		if target == nil || target.MapID != p.MapID || target.unseen() {
			target = p
		}
		if dist(p.X, p.Y, target.X, target.Y) > reach {
			w.say(p, "You are too far away!")
			return
		}
		if target != p && p.InDuel != target.InDuel {
			w.say(p, "You cannot interfere in a duel.")
			return
		}
	case SpellTargetSingleEnemy:
		reason := ""
		if npc = w.npcs[targetID]; npc != nil && !npc.Dead && npc.MapID == p.MapID {
			tx, ty = npc.X, npc.Y
			reason = w.whyNotAttackNPC(p, npc)
		} else if target = w.players[targetID]; target != nil && target.MapID == p.MapID && !target.unseen() {
			npc = nil
			tx, ty = target.X, target.Y
			reason = w.whyNotAttack(p, target)
		} else {
			w.say(p, "You need a target.")
			return
		}
		if dist(p.X, p.Y, tx, ty) > reach {
			w.say(p, "You are too far away!")
			return
		}
		if reason != "" {
			w.say(p, reason)
			return
		}
	case SpellTargetGroundAOE:
		if dist(p.X, p.Y, tx, ty) > reach {
			w.say(p, "You are too far away!")
			return
		}
	}

	p.MP -= cost
	p.spellReady[id] = time.Now().Add(time.Duration(spell.Cooldown) * time.Millisecond)
	if spell.DamageHP > 0 || spell.DamageMP > 0 {
		w.reveal(p)
	}
	wr := proto.NewWriter(16)
	wr.WriteI32(p.InstanceID)
	wr.WriteU8(id8)
	wr.WriteI32(targetID)
	wr.WriteI16(int16(tx))
	wr.WriteI16(int16(ty))
	w.toSeers(p.InstanceID, proto.MsgSSpellCast, wr.Bytes())

	switch {
	case spell.SummonHP > 0:
		w.castSummon(p, spell)
	case spell.Teleport:
		w.castTeleport(p)
	case spell.SpellType == SpellTargetSingleEnemy && npc != nil:
		w.spellOnNPC(p, npc, spell)
		w.spellChain(p, npc, spell)
	case spell.SpellType == SpellTargetSingleEnemy:
		w.spellOnFoe(p, target, spell)
	case spell.SpellType == SpellTargetSelf || spell.SpellType == SpellTargetSingleAlly:
		w.spellOnFriend(p, target, spell)
	default:
		w.spellArea(p, tx, ty, spell)
	}
	w.awardSkillXP(p, SkillMagery, 5+spell.MPCost/20)
	w.sendHealth(p)
}

func (p *Player) knowsSpell(id int) bool {
	for _, s := range p.Spells {
		if s == id {
			return true
		}
	}
	return false
}

// showSpellHit plays a spell's impact. Damage numbers come from the damage
// packet that follows, so they are not repeated here.
func (w *World) showSpellHit(targetID int32, spell *gamedata.SpellData, heal, mana int) {
	wr := proto.NewWriter(12)
	wr.WriteI32(targetID)
	wr.WriteU8(uint8(spell.Index))
	wr.WriteI16(0)
	wr.WriteI16(int16(heal))
	wr.WriteI16(int16(mana))
	w.toSeers(targetID, proto.MsgSSpellHit, wr.Bytes())
}

func (w *World) spellOnFriend(p, target *Player, spell *gamedata.SpellData) {
	healed := 0
	if spell.HealHP > 0 {
		healed = w.heal(target, spellPower(p, spell.HealHP))
	}
	if spell.Resurrect {
		// The dead return on their own, so this restores someone still standing.
		w.clearEffects(target)
		healed = w.heal(target, target.MaxHP)
	}
	target.MP = imin(target.MaxMP, target.MP+spellPower(p, spell.HealMP))
	if spell.GiveFood > 0 || spell.GiveDrink > 0 {
		target.Hunger = fmin(100, target.Hunger+float64(spell.GiveFood))
		target.Thirst = fmin(100, target.Thirst+float64(spell.GiveDrink))
		w.sendVitals(target)
	}
	if spell.GiveMoney > 0 {
		target.Gold += spell.GiveMoney
		w.sendStats(target)
	}
	w.showSpellHit(target.InstanceID, spell, healed, 0)
	if spell.Invisibility > 0 {
		target.invisTicks = imax(target.invisTicks, spell.Invisibility/w.cfg.TickRateMS)
		w.showMove(target)
		w.showHidden(target)
	}
	if target != p && spell.TargetMsg != "" {
		w.say(target, spell.TargetMsg)
	}
	w.sendHealth(target)
	if spell.GiveExp > 0 {
		w.giveXP(target, spell.GiveExp)
	}
}

func (w *World) spellOnNPC(p *Player, npc *NPC, spell *gamedata.SpellData) bool {
	w.enterCombat(p, npc.InstanceID)
	w.sendCombatState(p)
	w.showSpellHit(npc.InstanceID, spell, 0, 0)
	p.MP = imin(p.MaxMP, p.MP+spell.HealMP)
	if spell.DamageHP > 0 && w.hurtNPC(p, npc, w.spellDamage(p, spell, npc.Def.Defense)) {
		return true
	}
	w.provoke(npc, p)
	if spell.Paralyze {
		npc.Effects.add(FXStun, spell.StatusDur, 0, p.InstanceID)
	}
	if spell.Push {
		dx, dy := pushDir(p.X, p.Y, npc.X, npc.Y)
		x, y := w.slide(npc.MapID, npc.X, npc.Y, dx, dy, 3)
		w.placeNPC(npc, npc.MapID, x, y)
	}
	return false
}

// spellDamage varies by 15% either way and grows 5% a level for casters; armour absorbs half as much as it does
// from weapons.
func (w *World) spellDamage(p *Player, spell *gamedata.SpellData, def int) int {
	dmg := float64(spellPower(p, spell.DamageHP)) * (0.85 + rand.Float64()*0.3)
	if archetype(p.ClassID) == ClassMage {
		dmg *= 1 + float64(p.Level-1)*0.05
	}
	d := float64(def) * 0.3
	return imax(1, int(dmg*(1-d/(d+30))+0.5))
}

func (w *World) spellOnFoe(p, target *Player, spell *gamedata.SpellData) {
	if !duelling(p, target) && target.criminalTicks == 0 {
		w.markCriminal(p, criminalTicks)
	}
	w.enterCombat(p, target.InstanceID)
	w.enterCombat(target, p.InstanceID)
	w.sendCombatState(p)
	stolen := imin(target.MP, spell.DamageMP)
	target.MP -= stolen
	p.MP = imin(p.MaxMP, p.MP+spell.HealMP)
	w.showSpellHit(target.InstanceID, spell, 0, stolen)
	if spell.TargetMsg != "" {
		w.say(target, spell.TargetMsg)
	}
	if spell.DamageHP > 0 && w.hurtPlayer(target, w.spellDamage(p, spell, w.defenceOf(target).def), p, p.CharName) {
		return
	}
	w.sendHealth(target)
	if stolen > 0 {
		w.applyEffect(target, FXMDrain, 1.5, 0, p.InstanceID)
	}
	if spell.Paralyze {
		w.applyEffect(target, FXStun, spell.StatusDur, 0, p.InstanceID)
	}
	if spell.Push {
		dx, dy := pushDir(p.X, p.Y, target.X, target.Y)
		if x, y := w.slide(target.MapID, target.X, target.Y, dx, dy, 3); x != target.X || y != target.Y {
			w.warpPlayer(target, target.MapID, x, y)
		}
	}
}

func pushDir(fx, fy, x, y int) (int, int) {
	sign := func(n int) int {
		switch {
		case n > 0:
			return 1
		case n < 0:
			return -1
		}
		return 0
	}
	return sign(x - fx), sign(y - fy)
}

// slide returns where something pushed up to n tiles ends up.
func (w *World) slide(mapID, x, y, dx, dy, n int) (int, int) {
	for ; n > 0 && w.isTileWalkable(mapID, x+dx, y+dy); n-- {
		x, y = x+dx, y+dy
	}
	return x, y
}

// spellChain jumps to further hostile monsters near the first one.
func (w *World) spellChain(p *Player, from *NPC, spell *gamedata.SpellData) {
	if spell.ChainCount == 0 {
		return
	}
	hit := map[int32]bool{from.InstanceID: true}
	ids := []int32{from.InstanceID}
	x, y := from.X, from.Y
	for n := 1; n < spell.ChainCount; n++ {
		var next *NPC
		best := spell.AOERadius + 1
		for _, npc := range w.npcs {
			if d := dist(npc.X, npc.Y, x, y); !hit[npc.InstanceID] && w.isFoe(p, npc) && d < best {
				next, best = npc, d
			}
		}
		if next == nil {
			break
		}
		hit[next.InstanceID] = true
		ids = append(ids, next.InstanceID)
		x, y = next.X, next.Y
		w.spellOnNPC(p, next, spell)
	}
	if len(ids) > 1 {
		wr := proto.NewWriter(4 + len(ids)*4)
		wr.WriteU8(uint8(spell.Index))
		wr.WriteU8(uint8(len(ids)))
		for _, id := range ids {
			wr.WriteI32(id)
		}
		w.broadcastNear(p.MapID, p.X, p.Y, proto.MsgSSpellChain, wr.Bytes())
	}
}

// isFoe reports whether an area attack by p should hit this NPC. Peaceful
// creatures and townsfolk are spared unless they are already fighting p.
func (w *World) isFoe(p *Player, npc *NPC) bool {
	return !npc.Dead && npc.MapID == p.MapID && npc.OwnerID == 0 && (npc.Def.Hostile || npc.Target == p.InstanceID)
}

func (w *World) spellArea(p *Player, x, y int, spell *gamedata.SpellData) {
	radius := imax(1, spell.AOERadius)
	for _, npc := range w.npcs {
		if w.isFoe(p, npc) && dist(npc.X, npc.Y, x, y) <= radius {
			w.spellOnNPC(p, npc, spell)
		}
	}
	for _, t := range w.players {
		if t.MapID == p.MapID && dist(t.X, t.Y, x, y) <= radius && !t.unseen() && w.whyNotAttack(p, t) == "" &&
			(duelling(p, t) || t.criminalTicks > 0 || t.Target == p.InstanceID) {
			w.spellOnFoe(p, t, spell)
		}
	}
}

func (w *World) castSummon(p *Player, spell *gamedata.SpellData) {
	if pet := p.outPet(); pet != nil {
		w.notePet(p)
		pet.Out = false
		w.say(p, pet.Name+" makes way for it.")
	}
	w.removePets(p)
	w.sendPets(p)
	power := spellPower(p, 100)
	def := &gamedata.NPCData{
		Name: spell.SummonName, Body: spell.SummonBody, Head: spell.SummonHead, Heading: 3,
		MinHP: spell.SummonHP * power / 100, MaxHP: spell.SummonHP * power / 100,
		MinDmg: spell.SummonDmg * power / 100, MaxDmg: spell.SummonDmg * power * 3 / 200,
		Level: p.Level,
	}
	for i := 0; i < imax(1, spell.SummonCount); i++ {
		w.addPet(p, def, imax(10, int(spell.StatusDur)))
	}
	w.say(p, spell.SummonName+" answers your call.")
}

// castTeleport sets an anchor the first time and returns to it the next.
func (w *World) castTeleport(p *Player) {
	if p.InDuel {
		w.say(p, "You cannot teleport out of a duel.")
		return
	}
	if w.realm.backs[p.charDBID] != nil {
		w.say(p, "Not with a trade pack on your back.")
		return
	}
	if p.anchor == nil {
		p.anchor = &anchorPoint{p.MapID, p.X, p.Y}
		w.say(p, "You anchor yourself here. Cast again to return.")
		return
	}
	a := p.anchor
	p.anchor = nil
	w.leaveCombat(p)
	if w.warpPlayer(p, a.mapID, a.x, a.y) {
		w.say(p, "You return to your anchor.")
	}
}

// readScroll teaches the spell written on a scroll.
func (w *World) readScroll(p *Player, slot int, obj *gamedata.ObjectData) {
	spell := w.gameData.GetSpell(obj.SpellID)
	if spell == nil {
		w.say(p, "The writing has faded.")
		return
	}
	if p.knowsSpell(spell.Index) {
		w.say(p, "You already know that spell.")
		return
	}
	if need := spellMagery(spell); p.getSkillLevel(SkillMagery) < need {
		w.say(p, fmt.Sprintf("You need Magery %d to learn %s.", need, spell.Name))
		return
	}
	if !w.persist(func() error { return w.db.LearnSpell(saveCtx(), p.charDBID, spell.Index) }, "spell", p) {
		w.say(p, "You cannot make sense of it right now.")
		return
	}
	p.takeFromSlot(slot)
	p.Spells = append(p.Spells, spell.Index)
	w.sendInventory(p)
	wr := proto.NewWriter(2)
	wr.WriteU8(uint8(spell.Index))
	w.sendTo(p, proto.MsgSSpellUnlock, wr.Bytes())
	w.sendTo(p, proto.MsgSSpellbook, p.BuildSpellbook())
	w.say(p, "You learn "+spell.Name+"!")
}

func saveCtx() context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	time.AfterFunc(3*time.Second, cancel)
	return ctx
}

// persist runs one immediate database write, logging any failure.
func (w *World) persist(write func() error, what string, p *Player) bool {
	if w.db == nil {
		return true
	}
	if err := write(); err != nil {
		w.log.Warn("could not save "+what, "char", p.CharName, "err", err)
		return false
	}
	return true
}
