package world

import (
	"fmt"
	"math/rand"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

const (
	npcSwingTicks  = 8  // 2 s
	npcSightRange  = 8  // hostile NPCs notice players this close
	npcLeashRange  = 25 // tiles from its spawn before an NPC gives up
	npcGiveUpRange = 14 // a target this far away has got away
	npcRoamRange   = 8
	folkRoamRange  = 3   // townsfolk stay near their own door
	npcRespawn     = 120 // 30 s

	npcTypeGuard   = 57
	npcTypeCaptain = 271
	npcTypeBanker  = 48
	npcTypeTrainer = 62
)

func (n *NPC) isGuard() bool {
	return n.Def.NPCType == npcTypeGuard || n.Def.NPCType == npcTypeCaptain
}

// addNPC puts a new NPC into the world and shows it to anyone nearby.
func (w *World) addNPC(def *gamedata.NPCData, mapID, x, y int) *NPC {
	npc := NewNPC(w.nextNPCID, def, mapID, x, y)
	w.nextNPCID++
	w.npcs[npc.InstanceID] = npc
	w.npcAt[[3]int{mapID, x, y}]++
	w.showMove(npc)
	return npc
}

// removeNPC takes an NPC out of the world for good.
func (w *World) removeNPC(npc *NPC) {
	if !npc.Dead {
		w.vacate(npc)
	}
	npc.Dead = true
	w.hideEntity(npc.InstanceID)
	delete(w.npcs, npc.InstanceID)
	if owner := w.players[npc.OwnerID]; owner != nil && owner.petID == npc.InstanceID {
		owner.petID = 0
	}
}

func (w *World) vacate(npc *NPC) {
	k := [3]int{npc.MapID, npc.X, npc.Y}
	if w.npcAt[k]--; w.npcAt[k] <= 0 {
		delete(w.npcAt, k)
	}
}

func (w *World) placeNPC(npc *NPC, mapID, x, y int) {
	w.vacate(npc)
	npc.MapID, npc.X, npc.Y = mapID, x, y
	w.npcAt[[3]int{mapID, x, y}]++
	w.showMove(npc)
}

// stepNPC moves an NPC one tile if nothing is in the way.
func (w *World) stepNPC(npc *NPC, dir uint8) bool {
	dx, dy := wanderDelta(dir)
	x, y := npc.X+dx, npc.Y+dy
	if (dx == 0 && dy == 0) || !w.isTileWalkable(npc.MapID, x, y) || w.npcAt[[3]int{npc.MapID, x, y}] > 0 {
		return false
	}
	npc.Heading = dir
	w.placeNPC(npc, npc.MapID, x, y)
	return true
}

// approach steps towards a spot: straight at it if possible, otherwise along a
// path around whatever is in the way.
func (w *World) approach(npc *NPC, tx, ty int) {
	if len(npc.path) > 0 {
		dir := npc.path[0]
		npc.path = npc.path[1:]
		if w.stepNPC(npc, dir) {
			return
		}
		npc.path = nil
	}
	dx, dy := tx-npc.X, ty-npc.Y
	horiz, vert := uint8(2), uint8(3)
	if dx < 0 {
		horiz = 4
	}
	if dy < 0 {
		vert = 1
	}
	first, second := horiz, vert
	if iabs(dy) > iabs(dx) {
		first, second = vert, horiz
	}
	if w.stepNPC(npc, first) || (dx != 0 && dy != 0 && w.stepNPC(npc, second)) {
		return
	}
	if npc.pathWait > 0 {
		npc.pathWait--
		return
	}
	npc.path = w.findPath(npc.MapID, npc.X, npc.Y, tx, ty)
	if npc.path == nil {
		npc.pathWait = 8 // no way through; look again in 2 seconds
	}
}

const pathRange = 16 // how far from its start a detour may lead

// findPath returns up to 12 steps of the shortest way from one tile to a tile
// next to another, or nil if there is none nearby.
func (w *World) findPath(mapID, x, y, tx, ty int) []uint8 {
	type spot struct{ x, y int }
	start := spot{x, y}
	came := map[spot]uint8{start: 0}
	queue := []spot{start}
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		if at != start && dist(at.x, at.y, tx, ty) <= 1 {
			var back []uint8
			for at != start {
				dir := came[at]
				back = append(back, dir)
				dx, dy := wanderDelta(dir)
				at = spot{at.x - dx, at.y - dy}
			}
			path := make([]uint8, 0, 12)
			for n := len(back) - 1; n >= 0 && len(path) < 12; n-- {
				path = append(path, back[n])
			}
			return path
		}
		for _, dir := range wanderDirections {
			dx, dy := wanderDelta(dir)
			next := spot{at.x + dx, at.y + dy}
			if _, seen := came[next]; seen || dist(next.x, next.y, x, y) > pathRange ||
				!w.isTileWalkable(mapID, next.x, next.y) || w.npcAt[[3]int{mapID, next.x, next.y}] > 0 {
				continue
			}
			came[next] = dir
			queue = append(queue, next)
		}
	}
	return nil
}

func (w *World) face(npc *NPC, x, y int) {
	if dir := headingTo(npc.X, npc.Y, x, y, npc.Heading); dir != npc.Heading {
		npc.Heading = dir
		w.toSeers(npc.InstanceID, proto.MsgSMoveChar, buildMoveChar(npc.InstanceID, npc.X, npc.Y, dir))
	}
}

// headingTo is the direction to look in to face a tile.
func headingTo(fromX, fromY, x, y int, dir uint8) uint8 {
	dx, dy := x-fromX, y-fromY
	switch {
	case iabs(dx) >= iabs(dy) && dx > 0:
		dir = 2
	case iabs(dx) >= iabs(dy) && dx < 0:
		dir = 4
	case dy > 0:
		dir = 3
	case dy < 0:
		dir = 1
	}
	return dir
}

// Weapon art for swinging a tool that is not equipped.
const (
	artAxe = 3
	artRod = 4
)

// swing shows an attack, or work with a tool, to everyone who can see it.
func (w *World) swing(id, target int32, art uint8) {
	wr := proto.NewWriter(9)
	wr.WriteI32(id)
	wr.WriteI32(target)
	wr.WriteU8(art)
	w.toSeers(id, proto.MsgSSwing, wr.Bytes())
}

// tickNPC runs one step of an NPC's behaviour.
func (w *World) tickNPC(npc *NPC, dt float64) {
	if npc.Dead {
		if npc.RespawnTicks > 0 {
			if npc.RespawnTicks--; npc.RespawnTicks == 0 {
				w.respawnNPC(npc)
			}
		}
		return
	}
	if npc.CombatCooldown > 0 {
		npc.CombatCooldown--
	}
	if npc.CalmTicks > 0 {
		npc.CalmTicks--
	}
	if len(npc.Effects) > 0 {
		hurt, _ := npc.Effects.advance(dt)
		for _, fx := range hurt {
			if w.hurtNPC(w.players[fx.SourceID], npc, fx.DmgPerTick) {
				return
			}
		}
	}
	if npc.Effects.has(FXStun) {
		return
	}
	rooted := npc.Effects.has(FXRoot)
	if npc.wagon != nil {
		return
	}
	if npc.war != nil {
		w.tickSoldier(npc, rooted)
		return
	}
	if npc.OwnerID != 0 {
		w.tickPet(npc, rooted)
		return
	}
	if w.fightPet(npc, rooted) {
		return
	}

	if npc.Target == 0 && npc.CalmTicks == 0 && (npc.Def.Hostile || npc.isGuard()) {
		npc.Target = w.pickTarget(npc)
	}
	if npc.Target != 0 {
		p := w.players[npc.Target]
		if p == nil || p.MapID != npc.MapID || p.unseen() || p.Spectating ||
			dist(p.X, p.Y, npc.X, npc.Y) > npcGiveUpRange ||
			dist(npc.X, npc.Y, npc.SpawnX, npc.SpawnY) > npcLeashRange {
			npc.Target = 0
			npc.CalmTicks = 20
			return
		}
		if dist(p.X, p.Y, npc.X, npc.Y) <= 1 {
			if npc.CombatCooldown == 0 {
				npc.CombatCooldown = npcSwingTicks
				w.face(npc, p.X, p.Y)
				w.swing(npc.InstanceID, p.InstanceID, 0)
				w.npcAttackPlayer(npc, p)
			}
		} else if !rooted {
			w.approach(npc, p.X, p.Y)
		}
		return
	}
	if rooted {
		return
	}

	// Nothing to fight: walk home, then roam near it.
	home := dist(npc.X, npc.Y, npc.SpawnX, npc.SpawnY)
	reach := npcRoamRange
	if npc.peaceful() {
		reach = folkRoamRange
	}
	if npc.WanderTimer--; npc.WanderTimer > 0 && home <= reach {
		return
	}
	if home > reach || (home > 0 && !roams(npc.Def)) {
		w.approach(npc, npc.SpawnX, npc.SpawnY)
		if npc.HP < npc.MaxHP {
			npc.HP = imin(npc.MaxHP, npc.HP+imax(1, npc.MaxHP/50))
		}
		return
	}
	npc.WanderTimer = 12 + rand.Intn(40)
	if npc.peaceful() {
		npc.WanderTimer *= 3
	}
	if roams(npc.Def) {
		w.stepNPC(npc, wanderDirections[rand.Intn(4)])
	} else if npc.peaceful() {
		w.face(npc, npc.X, npc.Y+1) // behind the counter, looking at the door
	}
}

// roams: movement 2, 3 and 7 are the wandering kinds in the original data. Kind 1
// stands still: shopkeepers, guildmasters, priests.
func roams(def *gamedata.NPCData) bool {
	return def.Movement == 2 || def.Movement == 3 || def.Movement == 7
}

// pickTarget finds the closest player an NPC wants to fight.
func (w *World) pickTarget(npc *NPC) int32 {
	best, bestDist := int32(0), npcSightRange+1
	for _, p := range w.players {
		if p.MapID != npc.MapID || p.unseen() || p.Spectating || p.CarriedByID != 0 {
			continue
		}
		if npc.isGuard() && !npc.Def.Hostile && p.criminalTicks == 0 {
			continue
		}
		if d := dist(p.X, p.Y, npc.X, npc.Y); d < bestDist {
			best, bestDist = p.InstanceID, d
		}
	}
	return best
}

// tickPet makes a tamed or summoned creature follow and defend its owner.
func (w *World) tickPet(npc *NPC, rooted bool) {
	owner := w.players[npc.OwnerID]
	npc.PetTicks--
	if owner == nil || (npc.PetTicks <= 0 && npc.pet == nil) || owner.MapID != npc.MapID {
		if owner != nil && npc.pet == nil {
			w.say(owner, fmt.Sprintf("%s has left you.", npc.Def.Name))
		}
		w.removeNPC(npc)
		return
	}
	pet := npc.pet
	away := dist(owner.X, owner.Y, npc.X, npc.Y)
	if pet != nil && pet.Stay {
		if away > 60 {
			pet.Stay = false // it comes looking for its owner
			w.sendPets(owner)
		}
		rooted = true
	}
	foe := w.npcs[owner.Target]
	if foe == nil || foe.Dead || foe.OwnerID != 0 || foe.MapID != npc.MapID || dist(foe.X, foe.Y, owner.X, owner.Y) > 10 ||
		w.whyNotAttackNPC(owner, foe) != "" {
		foe = nil
		bestDist := 7
		for _, other := range w.npcs {
			if other.Target == owner.InstanceID && !other.Dead && other.MapID == npc.MapID {
				if d := dist(other.X, other.Y, npc.X, npc.Y); d < bestDist {
					foe, bestDist = other, d
				}
			}
		}
	}
	if pet != nil && pet.Peaceful {
		foe = nil
	}
	if away == 0 && !rooted { // step aside, next to the foe if there is one
		dirs := rand.Perm(4)
		for _, near := range []bool{true, false} {
			for _, d := range dirs {
				dx, dy := wanderDelta(wanderDirections[d])
				if near && (foe == nil || dist(npc.X+dx, npc.Y+dy, foe.X, foe.Y) > 1) {
					continue
				}
				if w.stepNPC(npc, wanderDirections[d]) {
					return
				}
			}
		}
	}
	switch {
	case foe != nil && dist(foe.X, foe.Y, npc.X, npc.Y) <= 1:
		if npc.CombatCooldown == 0 {
			npc.CombatCooldown = npcSwingTicks
			w.face(npc, foe.X, foe.Y)
			w.swing(npc.InstanceID, foe.InstanceID, 0)
			dmg, evaded := resolveAttack(npc.Def.MinDmg, npc.Def.MaxDmg, npcLevel(npc.Def), foe.Def.Defense, npcLevel(foe.Def), 0.05)
			if !evaded {
				w.hurtNPC(owner, foe, dmg)
				if pet != nil {
					w.petEarns(owner, pet, 1+npcLevel(foe.Def)/4)
				}
				if !foe.Dead && foe.petFoeTicks == 0 && foe.Def.MaxDmg > 0 && rand.Float64() < 0.35 {
					foe.petFoe, foe.petFoeTicks = npc.InstanceID, petAngerTime
				}
			}
		}
	case rooted:
	case foe != nil:
		w.approach(npc, foe.X, foe.Y)
	case away > 12:
		w.placeNPC(npc, owner.MapID, owner.X, owner.Y)
	case away > 2:
		w.approach(npc, owner.X, owner.Y)
	}
}

// addPet gives a player a creature that fights for them.
func (w *World) addPet(p *Player, def *gamedata.NPCData, seconds int) *NPC {
	x, y := p.X, p.Y
	for _, d := range wanderDirections {
		dx, dy := wanderDelta(d)
		if w.isTileWalkable(p.MapID, p.X+dx, p.Y+dy) {
			x, y = p.X+dx, p.Y+dy
			break
		}
	}
	npc := w.addNPC(def, p.MapID, x, y)
	npc.OwnerID = p.InstanceID
	npc.PetTicks = seconds * 1000 / w.cfg.TickRateMS
	return npc
}

func (w *World) removePets(p *Player) {
	for _, npc := range w.npcs {
		if npc.OwnerID == p.InstanceID {
			w.removeNPC(npc)
		}
	}
}

func (w *World) respawnNPC(npc *NPC) {
	npc.HP = npc.MaxHP
	npc.MapID, npc.X, npc.Y = npc.SpawnMapID, npc.SpawnX, npc.SpawnY
	npc.Dead = false
	npc.Target = 0
	npc.Effects = nil
	w.npcAt[[3]int{npc.MapID, npc.X, npc.Y}]++
	w.showMove(npc)
}

// ---------------------------------------------------------------------------
// Death and loot
// ---------------------------------------------------------------------------

// hides is how much hide each animal gives, for tailoring.
var hides = map[int]int{509: 1, 512: 2, 513: 2, 514: 3, 515: 1, 517: 3, 518: 3, 528: 1, 531: 4, 532: 4, 500: 3}

const (
	hideObj       = 152
	objTypeCorpse = 40
)

// showCorpse leaves a body on the ground: picture grh, or if that is 0 a person
// with this body and head.
func (w *World) showCorpse(mapID, x, y, grh, body, head int) {
	wr := proto.NewWriter(10)
	for _, v := range []int{x, y, grh, body, head} {
		wr.WriteI16(int16(v))
	}
	w.broadcastNear(mapID, x, y, proto.MsgSCorpse, wr.Bytes())
}

func (w *World) npcDied(killer *Player, npc *NPC) {
	if npc.pet != nil {
		w.petBeaten(npc)
		return
	}
	if npc.wagon != nil {
		w.wagonBroken(npc, killer)
		return
	}
	w.vacate(npc)
	npc.Dead = true
	npc.RespawnTicks = npcRespawn
	npc.Target = 0
	npc.Effects = nil
	w.hideEntity(npc.InstanceID)

	if npc.OwnerID != 0 {
		if owner := w.players[npc.OwnerID]; owner != nil {
			w.say(owner, npc.Def.Name+" has died.")
		}
		w.removeNPC(npc)
		return
	}
	if npc.IsBoss {
		w.clearBossInstance(npc.InstanceID)
		by := "misfortune"
		if killer != nil {
			by = killer.CharName
		}
		w.broadcastAll(proto.MsgSServerMsg, buildServerMsg(npc.Def.Name+" has been defeated by "+by+"!"))
	}
	if npc.IsEventNPC {
		w.onEventNPCDied(npc.InstanceID)
	}
	if npc.IsBoss || npc.IsEventNPC {
		delete(w.npcs, npc.InstanceID)
	}
	if npc.war != nil {
		w.soldierDied(npc, killer)
	}

	// A corpse is only a picture; anything else listed there is a real drop.
	if obj := w.gameData.GetObject(npc.Def.DeathObj); obj != nil && obj.ObjType == objTypeCorpse {
		grh := obj.GrhIndex
		if npc.Def.Head > 0 {
			grh = 0 // a person: drawn lying down as they looked
		}
		w.showCorpse(npc.MapID, npc.X, npc.Y, grh, npc.Def.Body, npc.Def.Head)
	} else if obj != nil {
		w.dropItem(npc.MapID, npc.X, npc.Y, obj.Index, 1, 0)
	}
	// As in the original, one kill in LootChance yields the first four things the
	// monster carries.
	if n := int(npc.Def.LootChance); npc.Def.Hostile || npc.Def.NPCType >= 500 {
		if n <= 1 || rand.Intn(n) == 0 {
			for i, item := range npc.Def.ShopItems[:4] {
				if item != 0 {
					dx, dy := wanderDelta(uint8(i + 1))
					x, y := npc.X+dx, npc.Y+dy
					if !w.isTileWalkable(npc.MapID, x, y) {
						x, y = npc.X, npc.Y
					}
					w.dropItem(npc.MapID, x, y, item, 1, 0)
				}
			}
		}
	}
	if n := hides[npc.Def.Index]; n > 0 {
		w.dropItem(npc.MapID, npc.X, npc.Y, hideObj, n, 0)
	}
	w.npcDropEnchantedLoot(npc)

	if killer == nil {
		return
	}
	if killer.Target == npc.InstanceID {
		killer.Target = 0
	}
	if npc.Def.Gold > 0 {
		killer.Gold += npc.Def.Gold/2 + rand.Intn(npc.Def.Gold/2+1)
	}
	xp := npc.Def.ExpReward
	if xp == 0 {
		xp = npc.Def.MinHP / 2
	}
	xp += w.marryXPBonus(killer, xp)
	w.giveXP(killer, xp)
	w.onKillNPC(killer, npc.Def.Name)
}

func (w *World) giveXP(p *Player, xp int) {
	p.Exp += xp
	wr := proto.NewWriter(4)
	wr.WriteI32(int32(xp))
	w.sendTo(p, proto.MsgSXPGain, wr.Bytes())
	w.checkLevelUp(p)
}

// rollLootRarity: 75% common, 17% uncommon, 7% rare, 1% legendary.
func rollLootRarity() int {
	switch r := rand.Float64(); {
	case r < 0.01:
		return 3
	case r < 0.08:
		return 2
	case r < 0.25:
		return 1
	}
	return 0
}

var rarityNames = [4]string{"", " [Uncommon]", " [Rare]", " [LEGENDARY]"}

// dropItem leaves something on the ground.
func (w *World) dropItem(mapID, x, y, objIndex, amount, enchant int) {
	if amount <= 0 {
		return
	}
	gi := &GroundItem{MapID: mapID, X: x, Y: y, ObjIndex: objIndex, Amount: amount, Enchant: enchant, Timeout: 480}
	if enchant > 0 {
		gi.Timeout = 720
	}
	w.putOnGround(gi)
}

func (w *World) putOnGround(gi *GroundItem) {
	gi.ID = w.allocGroundID()
	w.groundItems[gi.ID] = gi
	for _, p := range w.players {
		w.updateItemFor(p, gi)
	}
}

// npcDropEnchantedLoot sometimes drops an enchanted piece of gear that suits the
// monster's level.
func (w *World) npcDropEnchantedLoot(npc *NPC) {
	rarity := rollLootRarity()
	if rarity == 0 || !npc.Def.Hostile {
		return
	}
	obj := w.pickEnchantableItem(npcLevel(npc.Def) + 5)
	if obj == nil {
		return
	}
	w.dropItem(npc.MapID, npc.X, npc.Y, obj.Index, 1, rarity)
	wr := proto.NewWriter(32)
	wr.WriteStr(obj.Name + rarityNames[rarity])
	wr.WriteU8(uint8(rarity))
	wr.WriteI16(int16(npc.X))
	wr.WriteI16(int16(npc.Y))
	w.broadcastNear(npc.MapID, npc.X, npc.Y, proto.MsgSRareDropNotify, wr.Bytes())
}

const gmSuitObj = 284

func (w *World) pickEnchantableItem(maxLevel int) *gamedata.ObjectData {
	var pool []*gamedata.ObjectData
	for _, obj := range w.gameData.Objects {
		if gearSlotOf(obj) != slotNone && (obj.MaxHit > 0 || obj.Defense > 0) && obj.Value > 0 &&
			obj.Level <= maxLevel && obj.Index != gmSuitObj {
			pool = append(pool, obj)
		}
	}
	if len(pool) == 0 {
		return nil
	}
	return pool[rand.Intn(len(pool))]
}
