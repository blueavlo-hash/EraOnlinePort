package world

import (
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
)

// Every herb grows in the real world, in numbers that fit how rare it should be.
func TestOneWorldGrowsEveryHerb(t *testing.T) {
	w := fullWorld(t)
	start := time.Now()
	w.startPlants()
	took := time.Since(start)
	var count [7]int
	maps := [7]map[[2]int]bool{}
	for _, gi := range w.groundItems {
		if !isPlant(gi.ObjIndex) {
			continue
		}
		k := gi.ObjIndex - plantObj
		count[k]++
		if maps[k] == nil {
			maps[k] = map[[2]int]bool{}
		}
		maps[k][[2]int{gi.bed.column, gi.bed.row}] = true
		if tile, ok := w.gameData.GetMap(gi.MapID).Tile(gi.X, gi.Y); !ok || tile.Blocked {
			t.Fatalf("plant on a blocked tile %d,%d", gi.X, gi.Y)
		}
	}
	for k, n := range count {
		name := w.gameData.GetObject(sageObj + k).Name
		t.Logf("%-14s %4d plants on %3d maps", name, n, len(maps[k]))
		if n < 20 || len(maps[k]) < 4 {
			t.Errorf("too little %s", name)
		}
	}
	t.Logf("%d beds in %v", len(w.beds), took)
	if took > 5*time.Second {
		t.Errorf("growing took %v", took)
	}
}

func plantAt(w *World, herb, x, y int) *GroundItem {
	bed := &plantBed{mapID: 20}
	w.beds = []*plantBed{bed}
	gi := &GroundItem{MapID: 20, X: x, Y: y, ObjIndex: plantObj + herb, Amount: 1, Timeout: plantTime, bed: bed}
	w.putOnGround(gi)
	return gi
}

func TestPickingHerbs(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	q := hero(w, 2, ClassWarrior, 20, 50, 51)
	gi := plantAt(w, herbSage, 51, 50)

	// It is not something to pick up, only to pick.
	w.handlePickup(p, []byte{byte(gi.ID), byte(gi.ID >> 8)})
	w.handlePickup(p, []byte{byte(gi.ID >> 8), byte(gi.ID)})
	if w.groundItems[gi.ID] == nil || p.countItem(plantObj) != 0 {
		t.Fatal("picked the plant up whole")
	}

	// Two pick the same one: only the first gets it.
	w.useHerbalism(p, 51, 50)
	w.useHerbalism(q, 51, 50)
	if p.timedAction == nil || q.timedAction == nil {
		t.Fatal("not picking")
	}
	for _, x := range []*Player{p, q} {
		x.timedAction.hit = true
		w.endAction(x).Finish()
	}
	if p.countItem(sageObj) < 2 || q.countItem(sageObj) != 0 {
		t.Fatalf("p has %d, q has %d", p.countItem(sageObj), q.countItem(sageObj))
	}
	if len(gi.bed.again) != 1 || p.timedAction != nil {
		t.Fatalf("regrowth %v, still picking %v", gi.bed.again, p.timedAction)
	}

	// Rare herbs take skill.
	plantAt(w, herbFrostcap, 51, 50)
	if w.useHerbalism(p, 51, 50); p.timedAction != nil {
		t.Fatal("a beginner picks frostcap")
	}
	p.skill(SkillHerbalism).Level = 50
	if w.useHerbalism(p, 51, 50); p.timedAction == nil {
		t.Fatal("skill 50 cannot pick frostcap")
	}
}

func potion(t *testing.T, w *World, kind string) *gamedata.ObjectData {
	t.Helper()
	return objOf(t, w, func(o *gamedata.ObjectData) bool { return o.Potion == kind })
}

func TestPotions(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.MaxHP, p.HP, p.MP = 400, 100, 0
	drink := func(kind string) *gamedata.ObjectData {
		o := potion(t, w, kind)
		w.handleUseItem(p, []byte{uint8(give(t, w, p, o.Index, 1))})
		return o
	}
	heal := drink("heal")
	if p.HP != 100+400*heal.Power/100 {
		t.Fatalf("hp %d", p.HP)
	}
	if drink("mana"); p.MP != 0 {
		t.Fatal("no wait between potions")
	}
	p.potionReady = time.Time{}
	if drink("mana"); p.MP == 0 {
		t.Fatal("mana potion did nothing")
	}
	w.applyPoison(p, 3, 0)
	if drink("cure"); hasEffect(p, FXPoison) {
		t.Fatal("still poisoned")
	}

	// Elixirs: one at a time, and they end.
	plain := w.attackOf(p)
	drink("might")
	if got := w.attackOf(p); got.max <= plain.max {
		t.Fatalf("might: %v against %v", got, plain)
	}
	drink("stone")
	if got := w.attackOf(p); got.max != plain.max {
		t.Fatal("two elixirs at once")
	}
	hp := p.HP
	w.hurtPlayer(p, 100, nil, "a troll")
	if hp-p.HP != 92 {
		t.Fatalf("stone let %d through", hp-p.HP)
	}
	w.tickPlayerEffects(p, elixirTime+1)
	if p.elixirKind != "" || hasEffect(p, FXElixir) {
		t.Fatal("the elixir never ends")
	}
	drink("dragon")
	if p.elixir("might") != 10 || p.elixir("stone") != 10 || p.elixir("plenty") != 0 {
		t.Fatal("dragon elixir")
	}
}

func TestVenom(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassAssassin, 20, 50, 50)
	p.skill(SkillPoisoning).Level = 100
	p.WeaponSlot = 32
	weak, deadly := 0, 0
	for _, o := range w.gameData.Objects {
		if o.Potion == "venom" && o.Power == 1 {
			weak = o.Index
		}
		if o.Potion == "venom" && o.Power == 5 {
			deadly = o.Index
		}
	}
	give(t, w, p, weak, 40)
	give(t, w, p, deadly, 40)
	use := func(id int) {
		for i := 0; i < 40 && p.poisonBlows == 0; i++ {
			p.skillReady[SkillPoisoning] = time.Time{}
			w.usePoisoning(p, id)
		}
	}
	use(0)
	if p.venomPower != 5 || p.countItem(weak) != 40 {
		t.Fatalf("did not take the best venom: power %d", p.venomPower)
	}
	p.poisonBlows = 0
	use(weak)
	if p.venomPower != 1 || p.countItem(weak) == 40 {
		t.Fatalf("did not take the one asked for: power %d", p.venomPower)
	}
}

func TestFoodWaitsInFights(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	slot := give(t, w, p, 156, 5)
	eat := func() { w.handleUseItem(p, []byte{uint8(slot)}) }
	eat()
	eat()
	if p.countItem(156) != 3 {
		t.Fatal("cannot eat in peace")
	}
	p.InCombat = true
	eat()
	eat()
	if p.countItem(156) != 2 {
		t.Fatalf("%d left", p.countItem(156))
	}
}

// The new skills survive being saved.
func TestNewSkillsRejoin(t *testing.T) {
	w := fullWorld(t)
	p := join(t, w, 1, "herbalist", ClassWarrior, 81, 50, 49)
	p.Skills[SkillHerbalism] = &db.SkillSlot{SkillID: SkillHerbalism, Level: 40}
	p.Skills[SkillAlchemy] = &db.SkillSlot{SkillID: SkillAlchemy, Level: 30}
	p.Craft = SkillAlchemy
	w.handleMsg(ClientMsg{ConnID: 1, LeaveConn: true})
	p = join(t, w, 2, "herbalist", ClassWarrior, 81, 50, 49)
	if p.getSkillLevel(SkillHerbalism) != 40 || p.getSkillLevel(SkillAlchemy) != 30 || p.Craft != SkillAlchemy {
		t.Fatal("lost a skill")
	}
}
