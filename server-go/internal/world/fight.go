package world

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

const (
	combatLingerTicks = 32  // 8 s: how long you count as fighting after the last blow
	criminalTicks     = 480 // 2 min after attacking an innocent player
	murdererTicks     = 1200
	basicAttackID     = 0
	aimedShotID       = 7
)

func itoa(n int) string { return fmt.Sprint(n) }

// ---------------------------------------------------------------------------
// Numbers
// ---------------------------------------------------------------------------

type attackStats struct {
	min, max int
	rng      int
	weapon   *gamedata.ObjectData // nil when unarmed
	skill    int                  // skill trained by this weapon
	hit      float64              // reduces the target's chance to evade
}

func (a attackStats) ranged() bool { return a.weapon != nil && a.weapon.Category == "Archery" }

// attackOf works out a player's attack from class, level, weapon, enchantment
// and skills.
func (w *World) attackOf(p *Player) attackStats {
	a := attackStats{min: 1, max: 5, rng: 1, skill: SkillSwordsmanship}
	enchant, quality := 0, 0
	if inv, obj := w.equipped(p, slotWeapon); obj != nil {
		a.weapon, enchant, quality = obj, plusOf(inv.Enchant), qualityOf(inv.Enchant)
		if obj.MaxHit > 0 {
			a.min, a.max = obj.MinHit, imax(obj.MinHit, obj.MaxHit)
		}
		a.rng = imax(1, obj.Range)
		if obj.Category == "Archery" {
			a.skill = SkillArchery
		}
	}
	_, _, _, a.min, a.max, _, _, _ = recalcCombatStats(p.ClassID, p.Level, a.min, a.max, 0, 0, 0)
	lv := p.getSkillLevel(a.skill)
	a.hit = float64(lv) * 0.002
	tactics := 1 + float64(p.getSkillLevel(SkillTactics))*0.002
	a.min = int(float64(a.min+lv/5+enchant) * tactics)
	a.max = int(float64(a.max+lv/3+enchant*2) * tactics)
	if quality > 0 {
		a.min = (a.min*(100+8*quality) + 50) / 100
		a.max += imax(1, a.max*8*quality/100)
	}
	if p.fed > 0 {
		a.max += imax(1, a.max*2*p.fed/100)
	}
	if k := p.elixir(elixirMight); k > 0 {
		a.min += (a.min*k + 50) / 100
		a.max += imax(1, a.max*k/100)
	}
	if hasEffect(p, FXDrunk) {
		a.min = imax(1, a.min*85/100)
		a.max = imax(a.min, a.max*80/100)
	}
	return a
}

type defenceStats struct {
	def          int
	evade, parry float64
}

func (w *World) defenceOf(p *Player) defenceStats {
	var d defenceStats
	shield := false
	for _, slot := range []gearSlot{slotShield, slotHelmet, slotArmour, slotBoots, slotNecklace} {
		if inv, obj := w.equipped(p, slot); obj != nil {
			d.def += obj.Defense + plusOf(inv.Enchant) + (obj.Defense*qualityOf(inv.Enchant)+9)/10
			shield = shield || slot == slotShield
		}
	}
	d.def += (p.Level - 1) / 4
	_, _, _, _, _, _, agi, _ := recalcCombatStats(p.ClassID, p.Level, 0, 0, 0, 0, 0)
	d.evade = fmin(0.03+float64(agi)*0.003, 0.25)
	if shield || (p.WeaponSlot != 0 && !w.attackOf(p).ranged()) {
		d.parry = float64(p.getSkillLevel(SkillParrying)) * 0.002
		if shield {
			d.parry += 0.05
		}
	}
	return d
}

func npcLevel(def *gamedata.NPCData) int {
	if def.Level > 0 {
		return def.Level
	}
	return imin(50, imax(1, def.ExpReward/20))
}

// ---------------------------------------------------------------------------
// Who may be attacked
// ---------------------------------------------------------------------------

// whyNotAttack explains why p may not attack target, or returns "".
func (w *World) whyNotAttack(p, target *Player) string {
	if p == target {
		return "You cannot attack yourself."
	}
	if target.Spectating {
		return target.CharName + " is only watching."
	}
	if p.InDuel && p.DuelTarget == target.InstanceID && target.DuelTarget == p.InstanceID {
		return ""
	}
	if p.InDuel {
		return "You are in a duel!"
	}
	if target.InDuel {
		return target.CharName + " is in a duel."
	}
	if w.friends(w.realm.memberOf[p.charDBID], w.realm.memberOf[target.charDBID]) {
		return "They fight on your side."
	}
	if w.fighting(p, target) {
		return ""
	}
	if m := w.gameData.GetMap(p.MapID); m == nil || w.pkFree(p.MapID, p.X, p.Y) || w.pkFree(target.MapID, target.X, target.Y) {
		return "Players cannot be attacked here."
	}
	return ""
}

func (w *World) whyNotAttackNPC(p *Player, npc *NPC) string {
	if npc.wagon != nil {
		return w.whyNotAttackWagon(p, npc.wagon)
	}
	if npc.war != nil && npc.war.side > 0 && w.friends(npc.war.side, w.realm.memberOf[p.charDBID]) {
		return "They fight on your side."
	}
	if npc.OwnerID == p.InstanceID {
		return "That is your own companion."
	}
	if owner := w.players[npc.OwnerID]; owner != nil {
		return w.whyNotAttack(p, owner)
	}
	if !npc.Def.Attackable && !npc.Def.Hostile {
		return "You cannot attack " + npc.Def.Name + "."
	}
	return ""
}

func (w *World) pkFree(mapID, x, y int) bool {
	m := w.gameData.Zone(mapID, x, y)
	return m != nil && m.PKFree
}

func duelling(a, b *Player) bool {
	return a != nil && b != nil && a.InDuel && a.DuelTarget == b.InstanceID && b.DuelTarget == a.InstanceID
}

// markCriminal flags a player as fair game and shows their name in red.
func (w *World) markCriminal(p *Player, ticks int) {
	was := p.criminalTicks > 0
	p.criminalTicks = imax(p.criminalTicks, ticks)
	if !was {
		w.say(p, "You are now a criminal! Anyone may attack you.")
		w.showLooks(p)
	}
}

// enterCombat notes that p is fighting target.
func (w *World) enterCombat(p *Player, target int32) {
	p.InCombat = true
	p.combatTicks = combatLingerTicks
	if target != 0 {
		p.Target = target
	}
}

func (w *World) leaveCombat(p *Player) {
	if !p.InCombat && p.Target == 0 {
		return
	}
	p.InCombat = false
	p.combatTicks = 0
	p.Target = 0
	w.sendCombatState(p)
}

// ---------------------------------------------------------------------------
// Attacking
// ---------------------------------------------------------------------------

// handleAttack processes C_ATTACK: target:i32, ability:u8 (0 = basic attack).
func (w *World) handleAttack(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	targetID, err := r.ReadI32()
	if err != nil {
		return
	}
	abilityID, _ := r.ReadU8()
	ab := w.gameData.Abilities[int(abilityID)]
	if ab == nil {
		return
	}
	if !p.knowsAbility(ab.ID) {
		w.say(p, "You have not learned that.")
		return
	}
	switch {
	case p.Spectating:
		w.say(p, "You cannot fight while spectating.")
		return
	case hasEffect(p, FXStun):
		w.say(p, "You are stunned!")
		return
	case p.CarriedByID != 0:
		w.say(p, "You cannot fight while being carried.")
		return
	case p.CombatCooldown > 0:
		return // the client shows the swing timer
	case time.Now().Before(p.abilityReady[ab.ID]):
		w.say(p, ab.Name+" is not ready yet.")
		return
	case p.Stamina < ab.StaCost:
		w.say(p, "You are too tired.")
		return
	}

	w.dismount(p, "You dismount.")
	a := w.attackOf(p)
	if ab.ReqSkillID == SkillArchery && !a.ranged() {
		w.say(p, ab.Name+" needs a bow or crossbow.")
		return
	}
	if ab.ID != basicAttackID && ab.ReqSkillID != SkillArchery && a.ranged() {
		w.say(p, ab.Name+" cannot be used with a bow.")
		return
	}

	npc := w.npcs[targetID]
	target := w.players[targetID]
	var tMap, tx, ty int
	reason := ""
	switch {
	case npc != nil && !npc.Dead:
		tMap, tx, ty = npc.entityPos()
		reason = w.whyNotAttackNPC(p, npc)
	case target != nil && !target.unseen():
		tMap, tx, ty = target.entityPos()
		reason = w.whyNotAttack(p, target)
	default:
		return
	}
	if tMap != p.MapID || dist(p.X, p.Y, tx, ty) > imax(a.rng, ab.Range) {
		w.say(p, "You are too far away!")
		return
	}
	if reason != "" {
		w.say(p, reason)
		return
	}
	if a.ranged() {
		i := w.findType(p, objTypeArrow)
		if i < 0 {
			w.say(p, "You have no arrows!")
			return
		}
		p.takeFromSlot(i)
		w.sendInventory(p)
		kind := uint8(0)
		if containsInsensitive(a.weapon.Name, "crossbow") {
			kind = 1
		}
		w.sendProjectile(p, targetID, kind)
	}

	p.Stamina -= ab.StaCost
	p.CombatCooldown = w.swingTicks()
	if ab.Cooldown > 0 {
		p.abilityReady[ab.ID] = time.Now().Add(time.Duration(ab.Cooldown * float64(time.Second)))
	}
	w.sendHealth(p)

	mult := ab.DamageMult
	sure := p.feint // the blow after a feint cannot be dodged
	p.feint = false
	if p.unseen() || p.disguiseTicks > 0 {
		if p.unseen() {
			lv := p.getSkillLevel(SkillBackstabbing)
			mult *= 1.25 + float64(lv)*0.0125
			sure = true
			w.say(p, "You strike from the shadows!")
			w.awardSkillXP(p, SkillBackstabbing, 15)
		}
		w.reveal(p)
	}
	hits := 1
	switch ab.Effect {
	case "feint":
		p.feint = true
	case "triple":
		hits = 3
	case "five_hit":
		hits = 5
	case "riposte":
		if p.parryTicks > 0 {
			sure = true
			p.parryTicks = 0
		} else {
			mult = 1
			w.say(p, "Riposte is strongest straight after you parry or dodge.")
		}
	}

	var extra []*NPC // others caught by a sweeping blow
	if ab.Effect == "cleave" || ab.Effect == "aoe" {
		limit := 2
		if ab.Effect == "aoe" {
			limit = 8
		}
		for _, other := range w.npcs {
			if len(extra) < limit && other != npc && !other.Dead && other.MapID == p.MapID && other.OwnerID == 0 &&
				dist(p.X, p.Y, other.X, other.Y) <= 1 && (other.Def.Hostile || other.Target == p.InstanceID) {
				extra = append(extra, other)
			}
		}
	}

	p.Heading = headingTo(p.X, p.Y, tx, ty, p.Heading)
	w.swing(p.InstanceID, targetID, 0)
	w.enterCombat(p, targetID)
	for i := 0; i < hits; i++ {
		if npc != nil {
			if w.strikeNPC(p, npc, a, mult, ab, sure) {
				break
			}
		} else if w.strikePlayer(p, target, a, mult, ab, sure) {
			break
		}
	}
	for _, other := range extra {
		w.strikeNPC(p, other, a, mult, ab, sure)
	}
	w.sendCombatState(p)
}

func (w *World) swingTicks() int { return imax(1, w.cfg.CombatTickMS/w.cfg.TickRateMS) }

func (w *World) sendProjectile(p *Player, targetID int32, kind uint8) {
	wr := proto.NewWriter(9)
	wr.WriteI32(p.InstanceID)
	wr.WriteI32(targetID)
	wr.WriteU8(kind)
	w.toSeers(p.InstanceID, proto.MsgSProjectile, wr.Bytes())
}

// strikeNPC lands one blow and reports whether it killed.
func (w *World) strikeNPC(p *Player, npc *NPC, a attackStats, mult float64, ab *gamedata.AbilityData, sure bool) bool {
	evade := 0.05 - a.hit
	if sure {
		evade = 0
	}
	dmg, evaded := resolveAttack(a.min, a.max, p.Level, npc.Def.Defense, npcLevel(npc.Def), evade)
	w.trainWeapon(p, a)
	if evaded {
		w.toSeers(npc.InstanceID, proto.MsgSDamage, buildDamage(npc.InstanceID, 0, true))
		w.provoke(npc, p)
		return false
	}
	dmg = scaleBlow(dmg, mult, ab.Effect, npc.HP, npc.MaxHP)
	if w.hurtNPC(p, npc, dmg) {
		return true
	}
	switch ab.Effect {
	case "bleed":
		npc.Effects.add(FXBleed, 6, imax(1, dmg/4), p.InstanceID)
	case "root":
		npc.Effects.add(FXRoot, 3, 0, p.InstanceID)
	case "stagger":
		npc.Effects.add(FXStun, 2, 0, p.InstanceID)
	}
	if p.poisonBlows > 0 {
		p.poisonBlows--
		npc.Effects.add(FXPoison, 30, 1+p.getSkillLevel(SkillPoisoning)/15+p.venomPower, p.InstanceID)
	}
	return false
}

// strikePlayer lands one blow on a player and reports whether it killed or
// ended a duel.
func (w *World) strikePlayer(p, target *Player, a attackStats, mult float64, ab *gamedata.AbilityData, sure bool) bool {
	duel := duelling(p, target)
	if !duel && target.criminalTicks == 0 && !w.openFoes(p, target) {
		w.markCriminal(p, criminalTicks)
	}
	d := w.defenceOf(target)
	evade := d.evade + d.parry - a.hit
	if sure {
		evade = 0
	}
	dmg, evaded := resolveAttack(a.min, a.max, p.Level, d.def, target.Level, evade)
	w.trainWeapon(p, a)
	w.enterCombat(target, p.InstanceID)
	w.awardSkillXP(target, SkillParrying, 5)
	if evaded {
		target.parryTicks = 16
		w.toSeers(target.InstanceID, proto.MsgSDamage, buildDamage(target.InstanceID, 0, true))
		return false
	}
	dmg = scaleBlow(dmg, mult, ab.Effect, target.HP, target.MaxHP)
	if w.hurtPlayer(target, dmg, p, p.CharName) {
		return true
	}
	switch ab.Effect {
	case "bleed":
		w.applyEffect(target, FXBleed, 6, imax(1, dmg/4), p.InstanceID)
	case "root":
		w.applyEffect(target, FXRoot, 2, 0, p.InstanceID)
	case "stagger":
		w.applyEffect(target, FXStun, 1.5, 0, p.InstanceID)
	case "mortal":
		w.applyEffect(target, FXMortal, 10, 0, p.InstanceID)
	}
	if p.poisonBlows > 0 {
		p.poisonBlows--
		w.applyPoison(target, 1+p.getSkillLevel(SkillPoisoning)/25+p.venomPower/2, p.InstanceID)
	}
	return false
}

func scaleBlow(dmg int, mult float64, effect string, hp, maxHP int) int {
	if effect == "execute" && hp*10 < maxHP*3 {
		mult *= 2
	}
	return imax(1, int(float64(dmg)*mult+0.5))
}

func (w *World) trainWeapon(p *Player, a attackStats) {
	w.awardSkillXP(p, a.skill, 10)
	w.awardSkillXP(p, SkillTactics, 5)
}

// ---------------------------------------------------------------------------
// Damage
// ---------------------------------------------------------------------------

// hurtPlayer takes health from a player, whatever the cause, and deals with the
// consequences. by is the player responsible, or nil. It reports whether the
// player died or lost a duel.
func (w *World) hurtPlayer(p *Player, dmg int, by *Player, cause string) bool {
	if p.HP <= 0 {
		return true
	}
	if k := p.elixir("stone"); k > 0 && cause != "poison" && cause != "bleeding" && cause != "starvation" {
		dmg = imax(1, dmg-(dmg*k+50)/100)
	}
	p.HP = imax(0, p.HP-dmg)
	w.toSeers(p.InstanceID, proto.MsgSDamage, buildDamage(p.InstanceID, int16(imin(dmg, 32767)), false))
	w.sendHealth(p)
	if p.timedAction != nil && p.timedAction.SkillID != SkillAnimalTaming { // others in the pack may bite
		w.cancelAction(p, "You are interrupted!")
	}
	if p.mount != 0 && dmg*10 > p.MaxHP {
		w.dismount(p, "The blow knocks you from the saddle!")
	}
	if p.unseen() {
		w.reveal(p)
	}
	if p.HP > 0 {
		return false
	}
	if duelling(by, p) {
		w.resolveDuel(by.InstanceID)
		return true
	}
	if by != nil && by != p {
		w.playerKilled(by, p)
	}
	w.playerDied(p, cause)
	w.checkAchievements(p, "deaths", 1)
	return true
}

// playerKilled handles bounty, karma and criminal status for a player kill.
func (w *World) playerKilled(killer, victim *Player) {
	w.checkAchievements(killer, "player_kills", 1)
	if victim.Bounty > 0 {
		killer.Gold += victim.Bounty
		w.say(killer, fmt.Sprintf("You collected a bounty of %d gold!", victim.Bounty))
		w.sendStats(killer)
		w.checkAchievements(killer, "bounties_collected", 1)
		victim.Bounty = 0
	}
	w.warKill(killer, victim)
	if victim.criminalTicks > 0 || w.openFoes(killer, victim) {
		return // killing a criminal is not a crime, and nor is war
	}
	w.markCriminal(killer, murdererTicks)
	killer.Bounty += 200
	wr := proto.NewWriter(16 + len(killer.CharName))
	wr.WriteI32(killer.InstanceID)
	wr.WriteStr(killer.CharName)
	wr.WriteI32(int32(killer.Bounty))
	w.toSeers(killer.InstanceID, proto.MsgSBountyUpdate, wr.Bytes())
	w.sayNear(killer.MapID, killer.X, killer.Y, fmt.Sprintf("WARNING: %s is now wanted! Bounty: %d gold.", killer.CharName, killer.Bounty))
	w.updateKarma(killer, KarmaPvPKillCost)
}

// hurtNPC takes health from an NPC and reports whether it died.
func (w *World) hurtNPC(by *Player, npc *NPC, dmg int) bool {
	if npc.Dead {
		return true
	}
	npc.HP = imax(0, npc.HP-dmg)
	w.toSeers(npc.InstanceID, proto.MsgSDamage, buildDamage(npc.InstanceID, int16(imin(dmg, 32767)), false))
	if npc.HP == 0 {
		w.npcDied(by, npc)
		return true
	}
	if npc.wagon != nil {
		w.wagonHit(npc.wagon, by)
		return false
	}
	if npc.war != nil && by != nil {
		w.soldierHurt(npc, by)
		return false
	}
	w.provoke(npc, by)
	return false
}

// provoke makes an NPC fight back.
func (w *World) provoke(npc *NPC, by *Player) {
	if by != nil && npc.Target == 0 && npc.OwnerID == 0 && npc.Def.MaxDmg > 0 {
		npc.Target = by.InstanceID
	}
	if npc.CalmTicks > 0 {
		npc.CalmTicks = 0
	}
}

func (w *World) npcAttackPlayer(npc *NPC, p *Player) {
	d := w.defenceOf(p)
	dmg, evaded := resolveAttack(npc.Def.MinDmg, npc.Def.MaxDmg, npcLevel(npc.Def), d.def, p.Level, d.evade+d.parry)
	w.enterCombat(p, 0)
	if p.Target == 0 {
		p.Target = npc.InstanceID
	}
	w.sendCombatState(p)
	w.awardSkillXP(p, SkillParrying, 5)
	if evaded {
		p.parryTicks = 16
		w.toSeers(p.InstanceID, proto.MsgSDamage, buildDamage(p.InstanceID, 0, true))
		return
	}
	w.hurtPlayer(p, dmg, nil, npc.Def.Name)
}

// ---------------------------------------------------------------------------
// Fleeing
// ---------------------------------------------------------------------------

// handleFlee tries to break off from everything chasing the player. Walking
// away also works, but gives an adjacent enemy a free blow.
func (w *World) handleFlee(p *Player) {
	if !p.InCombat || p.fleeTicks > 0 {
		return
	}
	p.fleeTicks = 8 // 2 s between attempts
	level := p.Level
	if t := w.players[p.Target]; t != nil {
		level = t.Level
	} else if npc := w.npcs[p.Target]; npc != nil {
		level = npcLevel(npc.Def)
	}
	_, _, _, _, _, _, agi, _ := recalcCombatStats(p.ClassID, p.Level, 0, 0, 0, 0, 0)
	ok := rand.Float64() < fleeChance(p.Level, agi, level)
	wr := proto.NewWriter(1)
	wr.WriteU8(b2u(ok))
	w.sendTo(p, proto.MsgSFleeResult, wr.Bytes())
	if !ok {
		return
	}
	for _, npc := range w.npcs {
		if npc.Target == p.InstanceID {
			npc.Target = 0
			npc.CalmTicks = 20
		}
	}
	w.leaveCombat(p)
}

// partingBlow gives enemies next to a player a free hit when the player walks
// out of their reach.
func (w *World) partingBlow(p *Player, oldX, oldY int) {
	if !p.InCombat {
		return
	}
	for _, npc := range w.npcs {
		if npc.Target == p.InstanceID && !npc.Dead && npc.MapID == p.MapID && npc.CombatCooldown == 0 &&
			dist(npc.X, npc.Y, oldX, oldY) <= 1 && dist(npc.X, npc.Y, p.X, p.Y) > 1 && !npc.Effects.has(FXStun) {
			npc.CombatCooldown = npcSwingTicks
			w.npcAttackPlayer(npc, p)
			return
		}
	}
}

func (w *World) sendCombatState(p *Player) {
	wr := proto.NewWriter(7)
	wr.WriteU8(b2u(p.InCombat))
	wr.WriteI32(p.Target)
	wr.WriteU16(uint16(p.CombatCooldown * w.cfg.TickRateMS))
	w.sendTo(p, proto.MsgSCombatState, wr.Bytes())
}

// ---------------------------------------------------------------------------
// Abilities
// ---------------------------------------------------------------------------

// archetype is the original class (Warrior, Mage, Rogue or Archer) whose
// abilities a class can learn.
func archetype(classID int) int {
	switch classID {
	case ClassPaladin:
		return ClassWarrior
	case ClassDruid:
		return ClassMage
	case ClassBard, ClassAssassin:
		return ClassRogue
	}
	return classID
}

func (p *Player) knowsAbility(id int) bool {
	for _, a := range p.Abilities {
		if a == id {
			return true
		}
	}
	return false
}

// grantBasics gives what every character of a class starts with. Older
// characters were created without it.
func (p *Player) grantBasics() {
	if !p.knowsAbility(basicAttackID) {
		p.Abilities = append([]int{basicAttackID}, p.Abilities...)
	}
	if p.ClassID == ClassArcher && !p.knowsAbility(aimedShotID) {
		p.Abilities = append(p.Abilities, aimedShotID)
	}
	for id, level := range startSkills[p.ClassID] {
		p.skill(id)
		if sk := p.Skills[id]; sk.Level < level {
			sk.Level, sk.XP = level, 0
		}
	}
}

// startSkills are the skill levels each class starts with.
var startSkills = map[int]map[int]int{
	ClassWarrior: {SkillTactics: 10, SkillSwordsmanship: 20, SkillParrying: 15, SkillHealing: 10, SkillSurviving: 8},
	ClassMage:    {SkillTactics: 2, SkillMagery: 25, SkillReligionLore: 10, SkillHealing: 12, SkillMeditating: 20},
	ClassRogue: {SkillTactics: 8, SkillLockpicking: 15, SkillPickpocketing: 10, SkillStealth: 20, SkillHiding: 15,
		SkillPoisoning: 10, SkillBackstabbing: 20, SkillSwordsmanship: 5},
	ClassArcher:  {SkillTactics: 8, SkillDisguise: 5, SkillHiding: 15, SkillHealing: 10, SkillSurviving: 10, SkillArchery: 25},
	ClassBard:    {SkillMusicianship: 25, SkillMerchant: 10, SkillEtiquette: 10, SkillStreetwise: 10, SkillSwordsmanship: 5},
	ClassDruid:   {SkillMagery: 15, SkillAnimalTaming: 20, SkillHealing: 15, SkillMeditating: 15, SkillSurviving: 15},
	ClassPaladin: {SkillTactics: 8, SkillSwordsmanship: 15, SkillParrying: 20, SkillReligionLore: 15, SkillHealing: 15},
	ClassAssassin: {SkillTactics: 5, SkillSwordsmanship: 10, SkillHiding: 20, SkillStealth: 15, SkillPoisoning: 20,
		SkillBackstabbing: 20},
}

// trainerAt returns the ability trainer within reach, or nil.
func isTrainer(npc *NPC) bool {
	return len(npc.Def.Abilities) > 0 || npc.Def.NPCType == npcTypeTrainer
}

// basicTraining is what the professional trainers in every town teach.
var basicTraining = []int{1, 2, 3, 4, 7}

func trainerTeaches(npc *NPC) []int {
	if len(npc.Def.Abilities) > 0 {
		return npc.Def.Abilities
	}
	return basicTraining
}

func (w *World) handleLearnAbility(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	id, err := r.ReadU8()
	if err != nil {
		return
	}
	ab := w.gameData.Abilities[int(id)]
	if ab == nil {
		w.sendAbilityFail(p, "Unknown ability.")
		return
	}
	taught := false
	for _, npc := range w.npcs {
		if near(p, npc.MapID, npc.X, npc.Y, talkRange) && !npc.Dead && isTrainer(npc) {
			for _, t := range trainerTeaches(npc) {
				taught = taught || t == ab.ID
			}
		}
	}
	switch {
	case !taught:
		w.sendAbilityFail(p, "Nobody here can teach you that.")
	case p.knowsAbility(ab.ID):
		w.sendAbilityFail(p, "You already know that ability.")
	case ab.ClassMask&(1<<archetype(p.ClassID)) == 0:
		w.sendAbilityFail(p, "Your class cannot learn "+ab.Name+".")
	case p.Level < ab.ReqLevel:
		w.sendAbilityFail(p, fmt.Sprintf("You need level %d to learn %s.", ab.ReqLevel, ab.Name))
	case p.getSkillLevel(ab.ReqSkillID) < ab.ReqSkillVal:
		w.sendAbilityFail(p, fmt.Sprintf("You need %s %d to learn %s.", skillName(ab.ReqSkillID), ab.ReqSkillVal, ab.Name))
	case p.Gold < ab.GoldCost:
		w.sendAbilityFail(p, fmt.Sprintf("You need %d gold to learn %s.", ab.GoldCost, ab.Name))
	default:
		p.Gold -= ab.GoldCost
		p.Abilities = append(p.Abilities, ab.ID)
		w.persist(func() error { return w.db.LearnAbility(saveCtx(), p.charDBID, ab.ID) }, "ability", p)
		wr := proto.NewWriter(2)
		wr.WriteU8(id)
		w.sendTo(p, proto.MsgSAbilityLearned, wr.Bytes())
		w.sendTo(p, proto.MsgSAbilityList, p.BuildAbilityList())
		w.sendStats(p)
	}
}

func (w *World) sendAbilityShop(p *Player, npc *NPC) {
	var list []*gamedata.AbilityData
	for _, id := range trainerTeaches(npc) {
		if ab := w.gameData.Abilities[id]; ab != nil && ab.ClassMask&(1<<archetype(p.ClassID)) != 0 {
			list = append(list, ab)
		}
	}
	if len(list) == 0 {
		w.say(p, npc.Def.Name+" has nothing to teach your class.")
		return
	}
	wr := proto.NewWriter(4 + len(list)*32)
	wr.WriteU8(uint8(len(list)))
	for _, ab := range list {
		wr.WriteU8(uint8(ab.ID))
		wr.WriteStr(ab.Name)
		wr.WriteU16(uint16(ab.GoldCost))
		wr.WriteU8(uint8(ab.ReqLevel))
		wr.WriteU8(uint8(ab.ReqSkillID))
		wr.WriteU8(uint8(ab.ReqSkillVal))
		wr.WriteU8(b2u(p.knowsAbility(ab.ID)))
	}
	w.sendTo(p, proto.MsgSAbilityShop, wr.Bytes())
}

func (w *World) sendAbilityFail(p *Player, reason string) {
	wr := proto.NewWriter(4 + len(reason))
	wr.WriteStr(reason)
	w.sendTo(p, proto.MsgSAbilityFail, wr.Bytes())
}
