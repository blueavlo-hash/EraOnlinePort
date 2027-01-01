package world

import (
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// workshop puts p next to everything any craft needs.
func workshop(t *testing.T, w *World, p *Player) {
	t.Helper()
	for i, ty := range []int{objTypeForge, objTypeAnvil, objTypeStove} {
		o := objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == ty })
		w.gameData.Maps[20].Tiles.Set(gamedata.Pos{X: 51, Y: 49 + i}, gamedata.MapTile{ObjIndex: o.Index})
	}
	for _, c := range crafts {
		if c.tool != 0 {
			give(t, w, p, objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == c.tool }).Index, 1)
		}
	}
}

func stock(t *testing.T, w *World, p *Player, plan *gamedata.ObjectData, times int) {
	t.Helper()
	for _, n := range plan.Needs {
		id := n[0]
		if id == anyFish {
			id = smallFish
		}
		give(t, w, p, id, n[1]*times)
	}
}

// make one item, striking every blow dead on, or none at all.
func makeOne(w *World, p *Player, recipe, gem int, play bool) {
	w.craftItem(p, recipe, gem)
	ta := p.timedAction
	if ta == nil {
		return
	}
	if play {
		for _, at := range ta.craft.centres {
			ta.craft.last = time.Time{}
			w.handleWorkHit(p, []byte{at})
		}
		return
	}
	ta.ExpiresAt = time.Time{}
	w.tickSkillActions()
}

func plans(w *World) (all []*gamedata.ObjectData) {
	for _, o := range w.gameData.Objects {
		if w.craftOfDrawing(o) != nil {
			all = append(all, o)
		}
	}
	return
}

// Every recipe can be made by someone with the skill, with and without playing.
func TestEveryRecipeCanBeMade(t *testing.T) {
	w := realWorld(t)
	all := plans(w)
	if len(all) < 70 {
		t.Fatalf("only %d recipes", len(all))
	}
	for _, plan := range all {
		for _, play := range []bool{true, false} {
			p := hero(w, 1, ClassWarrior, 20, 50, 50)
			workshop(t, w, p)
			c := w.craftOfDrawing(plan)
			p.skill(c.skill).Level, p.Craft = plan.ReqSkill, c.skill
			stock(t, w, p, plan, 5)
			if !plan.Known {
				give(t, w, p, plan.Index, 1)
			}
			had := p.countItem(plan.MakeItem)
			for i := 0; i < 12 && p.countItem(plan.MakeItem) == had; i++ {
				makeOne(w, p, plan.Index, 0, play)
			}
			if p.countItem(plan.MakeItem) == had {
				t.Errorf("%d %s (skill %d) not made, play=%v: %q", plan.Index, plan.Name, plan.ReqSkill, play, drain(p))
			}
			if !plan.Known && (!p.Recipes[plan.Index] || p.countItem(plan.Index) != 0) {
				t.Errorf("%s: drawing not learned", plan.Name)
			}
		}
	}
}

// From level 20 on a recipe takes parts of other crafts, and more as it gets
// better.
func TestBetterThingsNeedOtherCrafts(t *testing.T) {
	w := realWorld(t)
	makers := map[int]int{}
	for _, plan := range plans(w) {
		if plan.Known {
			makers[plan.MakeItem] = plan.ObjType
		}
	}
	for _, plan := range plans(w) {
		if plan.Known {
			continue
		}
		others, parts := map[int]bool{}, 0
		for _, n := range plan.Needs {
			if by := makers[n[0]]; by != 0 {
				if by == plan.ObjType {
					t.Errorf("%s needs a part of its own craft", plan.Name)
				}
				others[by], parts = true, parts+n[1]
			}
		}
		want := clamp(plan.ReqSkill/20, 0, 3)
		if len(others) != want || parts < want {
			t.Errorf("%s (skill %d) needs %d other crafts, want %d", plan.Name, plan.ReqSkill, len(others), want)
		}
	}
}

func TestOneCraft(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	workshop(t, w, p)
	smith, tailor := p.skill(SkillBlacksmithing), p.skill(SkillTailoring)
	smith.Level, tailor.Level = 19, 60 // 60 from before there was a limit
	smith.Level, smith.XP = 20, 0
	w.awardSkillXP(p, SkillBlacksmithing, 1e6)
	if smith.Level != 20 || smith.XP != 0 {
		t.Fatalf("went past 20 without choosing: %d", smith.Level)
	}
	w.handleChooseCraft(p, []byte{SkillCarpentry})
	if p.Craft != 0 {
		t.Fatal("chose a craft they do not know")
	}
	w.handleChooseCraft(p, []byte{SkillBlacksmithing})
	if p.Craft != SkillBlacksmithing || p.craftLevel(SkillTailoring) != 20 || tailor.Level != 60 {
		t.Fatal("choice not kept, or old skill lost")
	}
	w.awardSkillXP(p, SkillBlacksmithing, 1000)
	if smith.Level == 20 {
		t.Fatal("chosen craft does not grow")
	}
	p.Gold = 9000
	w.handleChooseCraft(p, []byte{SkillTailoring})
	if p.Craft != SkillBlacksmithing {
		t.Fatal("changed within a week")
	}
	p.CraftChosen -= changeCraftDays * 86400
	w.handleChooseCraft(p, []byte{SkillTailoring})
	if p.Craft != SkillTailoring || p.Gold != 4000 || p.craftLevel(SkillTailoring) != 60 {
		t.Fatalf("change failed: %d %d", p.Craft, p.Gold)
	}
}

// Nobody passes 20 by a single big reward either.
func TestUnchosenCraftStopsAtTwenty(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.skill(SkillTailoring).Level = 19
	w.awardSkillXP(p, SkillTailoring, 1e6)
	if got := p.Skills[SkillTailoring]; got.Level != freeCraftLevel || got.XP != 0 {
		t.Fatalf("level %d xp %d", got.Level, got.XP)
	}
}

func TestQualityComesFromPlaying(t *testing.T) {
	const n = 20000
	share := func(score, margin, gem, tier int) float64 {
		k := 0
		for i := 0; i < n; i++ {
			if rollQuality(score, margin, gem) >= tier {
				k++
			}
		}
		return float64(k) / n
	}
	for _, c := range []struct {
		name               string
		score, margin, gem int
		tier               int
		lo, hi             float64
	}{
		{"idle beginner never fine", 0, 0, 0, 1, 0, 0},
		{"idle master rarely superior", 0, 35, 0, 2, 0, 0},
		{"perfect beginner always fine", 100, 0, 0, 1, 1, 1},
		{"perfect beginner no masterwork", 100, 0, 0, 3, 0, 0},
		{"perfect master sometimes masterwork", 100, 35, 0, 3, 0.2, 0.6},
		{"with a diamond always", 100, 35, diamondObj, 3, 1, 1},
		{"idle with a diamond never masterwork", 0, 35, diamondObj, 3, 0, 0},
	} {
		if got := share(c.score, c.margin, c.gem, c.tier); got < c.lo || got > c.hi {
			t.Errorf("%s: %.2f", c.name, got)
		}
	}
}

func TestQualityMatters(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	i := give(t, w, p, 71, 1)
	w.handleEquip(p, []byte{uint8(i)})
	i = wornAt(slotWeapon)
	plain := w.attackOf(p)
	last := plain
	for q := 1; q <= 3; q++ {
		p.Inventory[i].Enchant = q << 4
		a := w.attackOf(p)
		if a.max <= last.max || a.max > plain.max*3/2+3 {
			t.Errorf("quality %d: max %d after %d", q, a.max, last.max)
		}
		last = a
	}
	p.Inventory[i].Enchant = 3<<4 | 2
	if w.itemName(71, p.Inventory[i].Enchant) != "Masterwork Warrior Sword +2" {
		t.Error(w.itemName(71, p.Inventory[i].Enchant))
	}
	// Enchanting a masterwork keeps it one.
	mat := give(t, w, p, objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == enchantMaterialObjType }).Index, 500)
	for k := 0; k < 50 && plusOf(p.Inventory[i].Enchant) == 2; k++ {
		w.handleEnchant(p, []byte{uint8(i), uint8(mat)})
		if p.Inventory[i] == nil {
			return // broke, which is fair
		}
	}
	if e := p.Inventory[i].Enchant; qualityOf(e) != 3 || plusOf(e) != 3 {
		t.Errorf("enchant made it %d", e)
	}
}

// A bite: too soon loses it, in time lands a fish at once, and the work goes on.
func TestMoment(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	give(t, w, p, objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == objTypeFishingRod }).Index, 1)
	w.gameData.Maps[20].Tiles.Set(gamedata.Pos{X: 51, Y: 50}, gamedata.MapTile{Layers: [3]int{waterGrh, 0, 0}})
	fish := func() (n int) { return w.has(p, anyFish) }
	w.handleUseSkill(p, []byte{SkillFishing, 0, 0, 0, 0})
	w.handleWorkHit(p, []byte{0})
	if p.timedAction == nil || fish() != 0 || !p.timedAction.promptAt.IsZero() {
		t.Fatal("pressing too soon should lose the bite")
	}
	w.cancelAction(p, "")
	for i := 0; i < 20; i++ {
		had := fish()
		if p.timedAction == nil {
			w.handleUseSkill(p, []byte{SkillFishing, 0, 0, 0, 0})
		}
		p.timedAction.promptAt = time.Now().Add(-time.Millisecond)
		drain(p)
		w.tickSkillActions()
		sent := false
		for _, pk := range drain(p) {
			sent = sent || pk.typ == proto.MsgSPrompt
		}
		if !sent {
			t.Fatal("no prompt")
		}
		w.handleWorkHit(p, []byte{0})
		if fish() != had+1 {
			t.Fatal("a good strike must land a fish")
		}
		if p.timedAction == nil {
			t.Fatal("fishing stopped by itself")
		}
	}
	// Left alone it stops.
	for i := 0; i < 30 && p.timedAction != nil; i++ {
		p.timedAction.ExpiresAt = time.Time{}
		w.tickSkillActions()
	}
	if p.timedAction != nil {
		t.Fatal("never stops")
	}
}

func TestSalvage(t *testing.T) {
	w := realWorld(t)
	for _, plan := range plans(w) {
		obj := w.gameData.GetObject(plan.MakeItem)
		_, parts := w.salvageOf(obj)
		worth := 0
		for _, n := range parts {
			worth += n[1] * w.gameData.GetObject(n[0]).Value
			for _, need := range plan.Needs {
				if need[0] == n[0] && n[1]*2 > need[1] {
					t.Errorf("%s gives back more than half", obj.Name)
				}
			}
		}
		if worth*2 > obj.Value {
			t.Errorf("%s costs %d and breaks up into %d", obj.Name, obj.Value, worth)
		}
	}
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	workshop(t, w, p)
	i := give(t, w, p, 71, 1)
	w.handleSalvage(p, []byte{uint8(i)})
	if p.Inventory[i] != nil && p.Inventory[i].ObjIndex == 71 || p.countItem(steelObj) != 55 {
		t.Fatalf("steel %d", p.countItem(steelObj))
	}
}

func TestMeal(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Hunger = 10
	w.handleUseItem(p, []byte{uint8(give(t, w, p, 348, 1))})
	if p.fed != 5 || !hasEffect(p, FXFed) || p.Hunger < 70 {
		t.Fatalf("fed %d hunger %f", p.fed, p.Hunger)
	}
	p.StatusEffects[0].Remaining = 0.1
	w.tickPlayerEffects(p, 1)
	if p.fed != 0 {
		t.Fatal("still fed")
	}
}

// How long each craft takes, played well, buying nothing: a sanity check on the
// numbers rather than a rule. Run with -v.
func TestCraftPace(t *testing.T) {
	w := realWorld(t)
	for _, c := range crafts {
		for from := 0; from < 100; from += 20 {
			items, main := 0, 0
			for lv := from; lv < from+20; lv++ {
				var best *gamedata.ObjectData
				for _, plan := range plans(w) {
					if plan.ObjType == c.drawing && plan.ReqSkill <= lv && (best == nil || plan.ReqSkill > best.ReqSkill) {
						best = plan
					}
				}
				if best == nil {
					continue
				}
				n := 1 + skillXPToNext(lv+1)*3/(craftXP(best.ReqSkill)*4)
				if n > 120 {
					t.Errorf("%s %d takes %d pieces", skillName(c.skill), lv, n)
				}
				items += n
				main += n * best.Needs[0][1]
			}
			t.Logf("%-14s %3d-%3d: %4d pieces, %6d main material", skillName(c.skill), from, from+20, items, main)
		}
	}
}

// Starting a craft puts routine work down at no cost; a piece being made stays.
func TestSwitchingWork(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	workshop(t, w, p)
	plan := plans(w)[0]
	c := w.craftOfDrawing(plan)
	p.skill(c.skill).Level, p.Craft = plan.ReqSkill, c.skill
	p.Recipes[plan.Index] = true
	stock(t, w, p, plan, 2)
	give(t, w, p, 154, 10)
	use := func(id uint8) { w.handleUseSkill(p, []byte{id, 0, 0, 0, 0}) }
	use(SkillBlacksmithing)
	if p.timedAction == nil || p.timedAction.craft != nil {
		t.Fatal("not smelting")
	}
	wr := proto.NewWriter(4)
	wr.WriteI16(int16(plan.Index))
	wr.WriteI16(0)
	w.handleCraft(p, wr.Bytes())
	piece := p.timedAction
	if piece == nil || piece.craft == nil || p.countItem(154) != 10 {
		t.Fatalf("did not switch to the piece: %+v, ore %d", piece, p.countItem(154))
	}
	use(SkillFishing)
	w.handleCraft(p, wr.Bytes())
	if p.timedAction != piece {
		t.Fatal("a piece being made was thrown away")
	}
}
