package world

import (
	"testing"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// winRate fights a monster many times with plain swings and the class's first
// weapon, and returns how often the player lives.
func winRate(t *testing.T, w *World, class, level, npcIndex int) float64 {
	t.Helper()
	weapon := map[int]int{ClassWarrior: 3, ClassMage: 61, ClassRogue: 32, ClassArcher: 23}[class]
	p := hero(w, int32(1000+class*100+level), class, 20, 50, 50)
	defer delete(w.players, p.InstanceID)
	p.Level = level
	wr := proto.NewWriter(1)
	wr.WriteU8(uint8(give(t, w, p, weapon, 1)))
	w.handleEquip(p, wr.Bytes())
	n := w.gameData.GetNPC(npcIndex)
	a, d := w.attackOf(p), w.defenceOf(p)
	maxHP, _, _, _, _, _, _, _ := recalcCombatStats(class, level, 0, 0, 0, 0, 0)
	wins := 0
	const fights = 1000
	for i := 0; i < fights; i++ {
		hp, foe := maxHP, n.MaxHP
		for tick := 1; hp > 0 && foe > 0; tick++ {
			if tick%w.swingTicks() == 0 {
				dmg, _ := resolveAttack(a.min, a.max, level, n.Defense, npcLevel(n), 0.05-a.hit)
				foe -= dmg
			}
			if foe > 0 && tick%npcSwingTicks == 0 {
				dmg, _ := resolveAttack(n.MinDmg, n.MaxDmg, npcLevel(n), d.def, level, d.evade+d.parry)
				hp -= dmg
			}
		}
		if hp > 0 {
			wins++
		}
	}
	return float64(wins) / fights
}

// Every class can beat ordinary monsters of its own level one at a time, and
// nobody can walk over monsters far above it.
func TestEveryClassCanFightItsLevel(t *testing.T) {
	w := realWorld(t)
	for class := ClassWarrior; class <= ClassArcher; class++ {
		for _, c := range []struct {
			level, npc int
			min, max   float64
		}{
			{1, 509, 0.95, 1}, {1, 528, 0.95, 1}, // snakes
			{5, 9, 0.95, 1}, {6, 502, 0.95, 1}, // bandit, skeleton
			{8, 523, 0.9, 1}, {10, 521, 0.95, 1}, {12, 501, 0.9, 1}, // troll, orc, serpent man
			{20, 525, 0.8, 1}, {20, 56, 0.9, 1}, // wraith, necromancer
			{5, 525, 0, 0.1}, {5, 56, 0, 0.1}, {10, 505, 0, 0.01}, // far too strong
		} {
			if got := winRate(t, w, class, c.level, c.npc); got < c.min || got > c.max {
				t.Errorf("class %d level %d against %s: wins %.0f%%, want %.0f-%.0f%%", class, c.level,
					w.gameData.GetNPC(c.npc).Name, got*100, c.min*100, c.max*100)
			}
		}
	}
}

func TestXPCurveRises(t *testing.T) {
	if xpToNextLevel(1) != 150 || xpToNextLevel(10) != 11175 {
		t.Errorf("level 1 needs %d, level 10 needs %d", xpToNextLevel(1), xpToNextLevel(10))
	}
	for l := 1; l < 50; l++ {
		if xpToNextLevel(l+1) <= xpToNextLevel(l) {
			t.Errorf("level %d needs no more than level %d", l+1, l)
		}
	}
}

// The first quests, from the Mayor to the blacksmith.
func TestStarterQuests(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassMage, 21, 50, 50)
	at := func(index int) *NPC { return w.addNPC(w.gameData.GetNPC(index), 21, 51, 50) }
	mayor, cook := at(32), at(20)
	smith := w.addNPC(&gamedata.NPCData{Name: "Master Blacksmith Aldric", MaxHP: 1, MinHP: 1}, 21, 50, 51)
	talk := func(npc *NPC) (quest int, turnin bool) {
		drain(p)
		wr := proto.NewWriter(4)
		wr.WriteI32(npc.InstanceID)
		w.handleQuestTalk(p, wr.Bytes())
		for _, pkt := range drain(p) {
			if pkt.typ == proto.MsgSQuestOffer {
				r := proto.NewReader(pkt.payload)
				mode, _ := r.ReadU8()
				id, _ := r.ReadU16()
				return int(id), mode == 1
			}
		}
		return 0, false
	}
	do := func(npc *NPC, id int, turnin bool) {
		t.Helper()
		if got, in := talk(npc); got != id || in != turnin {
			t.Fatalf("%s offered quest %d (hand in %v), want %d (%v)", npc.Def.Name, got, in, id, turnin)
		}
		wr := proto.NewWriter(2)
		wr.WriteU16(uint16(id))
		if turnin {
			w.handleQuestTurnin(p, wr.Bytes())
		} else {
			w.handleQuestAccept(p, wr.Bytes())
		}
	}
	do(mayor, 1, false)
	for i := 0; i < 5; i++ {
		w.onKillNPC(p, "a chicken")
	}
	do(mayor, 1, true)
	if p.Level < 2 || w.findType(p, objTypeAxe) < 0 {
		t.Errorf("after the first quest: level %d, axe in slot %d", p.Level, w.findType(p, objTypeAxe))
	}
	do(mayor, 21, false)
	do(cook, 21, true)
	if p.countItem(rawMeatObj) < 3 {
		t.Error("the cook gave too little meat for the cooking quest")
	}
	do(cook, 3, false)
	for i := 0; i < 3; i++ {
		w.onCookItem(p)
	}
	do(cook, 3, true)
	do(mayor, 2, false)
	give(t, w, p, logObj, 5)
	do(mayor, 2, true)
	if w.findType(p, objTypePickaxe) < 0 {
		t.Error("no pickaxe for the ore quests")
	}
	do(mayor, 4, false)
	do(smith, 4, true)
	do(smith, 7, false)
}

// A player who logs back in is told which quests they were on.
func TestQuestLogOnJoin(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassMage, 21, 50, 50)
	p.ActiveQuests[1] = map[int]int{0: 2}
	drain(p)
	w.sendQuestLog(p)
	pkts := drain(p)
	if len(pkts) != 1 || pkts[0].typ != proto.MsgSQuestUpdate {
		t.Fatalf("got %d packets", len(pkts))
	}
	r := proto.NewReader(pkts[0].payload)
	r.ReadU16()
	progress, _ := r.ReadStr()
	name, _ := r.ReadStr()
	where, _ := r.ReadStr()
	if progress != "Defeat creatures: 2/5" || name != "A Warrior's Beginning" || where == "" {
		t.Errorf("got %q, %q, %q", progress, name, where)
	}
}
