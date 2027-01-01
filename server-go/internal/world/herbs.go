package world

import (
	"fmt"
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
)

// Herbalism and what alchemists brew. Plants lie in the world like dropped
// items, so everyone sees the same ones and whoever gets there first has it. A
// picked plant comes back after a while somewhere else on the same map. The
// herbs, potions and formulas are in tools/data/make_recipes.py.

const (
	sageObj    = 390 // the seven herbs follow each other, as do their plants
	plantObj   = 397
	plantsHere = 16 // on each 100x100 map
	plantTime  = 1 << 40

	snowGrh, sandGrh, grassGrh, rockGrh = 52, 118, 10, 110
)

const (
	herbSage = iota
	herbSilverleaf
	herbReedroot
	herbSunpetal
	herbFrostcap
	herbNightshade
	herbDragonroot
)

type plantBed struct {
	mapID, column, row int
	lairs              [][3]int    // x, y and level of the monsters living here
	again              []time.Time // when picked plants come back
}

// startPlants grows the first plants on every map of the big world.
func (w *World) startPlants() {
	land := w.gameData.World
	if land == nil {
		return
	}
	for _, cell := range land.Cells {
		bed := &plantBed{mapID: land.ID, column: cell[0], row: cell[1]}
		for _, npc := range w.npcs {
			if npc.MapID == land.ID && npc.Def.Hostile && !npc.IsBoss && (npc.SpawnX-1)/gamedata.MapSize == cell[0] && (npc.SpawnY-1)/gamedata.MapSize == cell[1] {
				bed.lairs = append(bed.lairs, [3]int{npc.SpawnX, npc.SpawnY, npcLevel(npc.Def)})
			}
		}
		w.beds = append(w.beds, bed)
		for i := 0; i < plantsHere; i++ {
			w.growPlant(bed)
		}
	}
}

func (w *World) tickPlants() {
	now := time.Now()
	for _, bed := range w.beds {
		kept := bed.again[:0]
		for _, at := range bed.again {
			if now.Before(at) {
				kept = append(kept, at)
			} else {
				w.growPlant(bed)
			}
		}
		bed.again = kept
	}
}

// growPlant puts one plant on a map: now and then a rare one if the map has a
// place for it, else whatever suits a random spot. Towns may have none.
func (w *World) growPlant(bed *plantBed) bool {
	m := w.gameData.GetMap(bed.mapID)
	plant := func(tries int, kinds ...int) bool {
		for i := 0; i < tries; i++ {
			x, y := bed.column*gamedata.MapSize+1+rand.Intn(gamedata.MapSize), bed.row*gamedata.MapSize+1+rand.Intn(gamedata.MapSize)
			t, ok := m.Tile(x, y)
			if !ok || t.Blocked || t.ObjIndex != 0 || t.ExitMap != 0 || t.Layers[1] != 0 {
				continue
			}
			for _, herb := range kinds {
				if bed.suits(m, herb, x, y, t.Layers[0]) && w.reachable(bed.mapID, x, y) >= unstuckRegionCap {
					w.putOnGround(&GroundItem{MapID: bed.mapID, X: x, Y: y, ObjIndex: plantObj + herb, Amount: 1, Timeout: plantTime, bed: bed})
					return true
				}
			}
		}
		return false
	}
	switch roll := rand.Intn(100); {
	case roll < 10 && plant(400, herbDragonroot):
		return true
	case roll < 25 && plant(400, herbNightshade):
		return true
	case roll < 45 && plant(400, herbReedroot):
		return true
	case roll < 58 && plant(60, herbSilverleaf):
		return true
	}
	return plant(40, herbSunpetal, herbFrostcap, herbSage)
}

// suits reports whether a herb grows on a tile.
func (bed *plantBed) suits(m *gamedata.MapData, herb, x, y, ground int) bool {
	around := func(r int, test func(gamedata.MapTile) bool) bool {
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if t, ok := m.Tile(x+dx, y+dy); ok && test(t) {
					return true
				}
			}
		}
		return false
	}
	danger := func(level int) bool {
		for _, h := range bed.lairs {
			if h[2] >= level && dist(h[0], h[1], x, y) <= 15 {
				return true
			}
		}
		return false
	}
	wild := ground == grassGrh || ground == sandGrh || ground == snowGrh
	switch herb {
	case herbSage:
		return ground == grassGrh
	case herbSilverleaf:
		return ground == grassGrh && around(3, func(t gamedata.MapTile) bool { return treeGrhs[t.Layers[1]] })
	case herbReedroot:
		return wild && around(4, func(t gamedata.MapTile) bool { return t.Layers[0] == waterGrh })
	case herbSunpetal:
		return ground == sandGrh
	case herbFrostcap:
		return ground == snowGrh
	case herbNightshade:
		return wild && danger(12)
	case herbDragonroot:
		return (wild || ground == rockGrh) && danger(25)
	}
	return false
}

func isPlant(obj int) bool { return obj >= plantObj && obj < plantObj+7 }

// plantNear returns the plant at a tile, or else the closest one in reach.
func (w *World) plantNear(p *Player, x, y int) *GroundItem {
	var best *GroundItem
	bestD := 1 << 30
	for _, gi := range w.groundItems {
		if !isPlant(gi.ObjIndex) || !near(p, gi.MapID, gi.X, gi.Y, workRange) {
			continue
		}
		d := (gi.X-p.X)*(gi.X-p.X) + (gi.Y-p.Y)*(gi.Y-p.Y)
		if gi.X == x && gi.Y == y {
			d = -1
		}
		if d < bestD || d == bestD && gi.ID < best.ID {
			best, bestD = gi, d
		}
	}
	return best
}

func (w *World) useHerbalism(p *Player, tx, ty int) {
	gi := w.plantNear(p, tx, ty)
	if gi == nil {
		if p.workRun == 0 {
			w.say(p, "There are no herbs to pick nearby.")
		}
		return
	}
	lv := p.getSkillLevel(SkillHerbalism)
	herb := w.gameData.GetObject(gi.ObjIndex - plantObj + sageObj)
	if lv < herb.ReqSkill {
		w.say(p, fmt.Sprintf("You would only ruin the %s. Picking it takes Herbalism %d.", herb.Name, herb.ReqSkill))
		return
	}
	w.work(p, SkillHerbalism, 4, "You begin picking "+herb.Name+"...", gi.X, gi.Y, true, func(hit bool) {
		if w.groundItems[gi.ID] != gi {
			w.say(p, "Someone else was quicker.")
			return
		}
		if w.worked(p, SkillHerbalism, hit, "You fumble, and have to start again.") {
			n := 1 + rand.Intn(2) + lv/40 + int(b2u(hit)) + w.plenty(p)
			w.removeGroundItem(gi.ID)
			w.giveOrDrop(p, herb.Index, n)
			w.sendInventory(p)
			w.say(p, fmt.Sprintf("You pick %d %s.", n, herb.Name))
			// Half again as much as mining, for the walking; less for plants that
			// have nothing left to teach.
			xp := gatherXP(lv) * 3 / 2
			if lv-herb.ReqSkill >= 35 {
				xp /= 2
			}
			w.earn(p, SkillHerbalism, xp, 10)
			w.refreshGatherQuests(p)
		}
		w.again(p, 10, func() { w.useHerbalism(p, 0, 0) })
	})
}

// ---------------------------------------------------------------------------
// Potions
// ---------------------------------------------------------------------------

const (
	potionWait  = 30 * time.Second // between healing, mana and stamina potions
	foodWait    = 10 * time.Second // between bites during a fight
	elixirTime  = 600              // seconds
	elixirMight = "might"
)

// elixir is the strength of a kind of elixir at work on p, 0 if it is not.
func (p *Player) elixir(kind string) int {
	if p.elixirKind == kind || p.elixirKind == "dragon" && (kind == elixirMight || kind == "stone") {
		return p.elixirPower
	}
	return 0
}

// plenty is one more of whatever is being gathered, now and then.
func (w *World) plenty(p *Player) int {
	if rand.Intn(100) < p.elixir("plenty") {
		return 1
	}
	return 0
}

func (w *World) drink(p *Player, slot int, obj *gamedata.ObjectData) {
	share := func(most int) int { return imax(1, most*obj.Power/100) }
	now := time.Now()
	switch obj.Potion {
	case "venom":
		w.usePoisoning(p, obj.Index)
		return
	case "heal", "mana", "stamina":
		full := map[string]bool{"heal": p.HP >= p.MaxHP, "mana": p.MP >= p.MaxMP, "stamina": p.Stamina >= p.MaxStamina}
		if full[obj.Potion] {
			w.say(p, "You do not need that now.")
			return
		}
		if left := p.potionReady.Sub(now); left > 0 {
			w.say(p, fmt.Sprintf("You must wait %d more seconds before another potion.", int(left/time.Second)+1))
			return
		}
		p.potionReady = now.Add(potionWait)
	case "cure":
		if !hasEffect(p, FXPoison) && !hasEffect(p, FXBleed) {
			w.say(p, "You are neither poisoned nor bleeding.")
			return
		}
	}
	p.takeFromSlot(slot)
	switch obj.Potion {
	case "heal":
		w.say(p, fmt.Sprintf("The potion restores %d health.", w.heal(p, share(p.MaxHP))))
	case "mana":
		p.MP = imin(p.MaxMP, p.MP+share(p.MaxMP))
		w.say(p, "Your mind clears.")
	case "stamina":
		p.Stamina = imin(p.MaxStamina, p.Stamina+share(p.MaxStamina))
		w.say(p, "Your strength returns.")
	case "cure":
		for _, id := range []int{FXPoison, FXBleed} {
			if hasEffect(p, id) {
				p.StatusEffects.remove(id)
				w.effectEnded(p, id)
			}
		}
	default: // one elixir at a time
		p.StatusEffects.remove(FXElixir)
		p.elixirKind, p.elixirPower = obj.Potion, obj.Power
		w.applyEffect(p, FXElixir, elixirTime, 0, 0)
		w.say(p, "You drink the "+obj.Name+" and feel it work.")
	}
	w.sendInventory(p)
	w.sendHealth(p)
}
