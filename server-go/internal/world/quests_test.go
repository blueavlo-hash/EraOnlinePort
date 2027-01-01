package world

import (
	"testing"

	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Every quest can be found, done and handed in, in the world as it is.
func TestQuestsCanBeDone(t *testing.T) {
	w := fullWorld(t)
	found := func(ok func(*NPC) bool) bool {
		for _, n := range w.npcs {
			if ok(n) {
				return true
			}
		}
		return false
	}
	person := func(name string) bool {
		return found(func(n *NPC) bool { return !n.Def.Hostile && containsInsensitive(n.Def.Name, name) })
	}
	crafts := map[string]bool{"smelt": true, "forge": true, "planks": true, "cloth": true, "brew": true, "tame": true}
	ids := map[int]bool{}
	for i := range questDefs {
		q := &questDefs[i]
		if ids[q.ID] {
			t.Errorf("quest %d is there twice", q.ID)
		}
		ids[q.ID] = true
		if q.Where == "" || q.Desc == "" || q.CompletionMsg == "" || len(q.Objectives) == 0 {
			t.Errorf("%s: something is missing", q.Name)
		}
		if !person(q.GiverNameMatch) || !person(q.TurninNameMatch) {
			t.Errorf("%s: nobody gives it (%s) or takes it (%s)", q.Name, q.GiverNameMatch, q.TurninNameMatch)
		}
		for _, r := range q.RewardItems {
			if w.gameData.GetObject(r.ObjIndex) == nil || r.Amount < 1 {
				t.Errorf("%s: bad reward %v", q.Name, r)
			}
		}
		for _, pre := range q.Prereqs {
			if questDefByID(pre) == nil {
				t.Errorf("%s: needs quest %d, which does not exist", q.Name, pre)
			}
		}
		for _, o := range q.Objectives {
			switch o.Type {
			case QuestObjKillSpecific:
				if !found(func(n *NPC) bool { return !n.peaceful() && containsInsensitive(n.Def.Name, o.ParamStr) }) {
					t.Errorf("%s: there is no %q to kill", q.Name, o.ParamStr)
				}
			case QuestObjCraft:
				if !crafts[o.ParamStr] {
					t.Errorf("%s: nothing counts as %q", q.Name, o.ParamStr)
				}
			case QuestObjGather:
				if len(o.ObjTypes) == 0 {
					t.Errorf("%s: gather what?", q.Name)
				}
			}
		}
	}
}

// Quests can be given up, and wait for the right level.
func TestQuestAbandonAndLevel(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassMage, 21, 50, 50)
	take := func(id int) {
		wr := proto.NewWriter(2)
		wr.WriteU16(uint16(id))
		w.handleQuestAccept(p, wr.Bytes())
	}
	p.Level = 1
	if take(22); p.hasActiveQuest(22) {
		t.Error("took a level 8 quest at level 1")
	}
	if take(1); !p.hasActiveQuest(1) {
		t.Fatal("could not take the first quest")
	}
	wr := proto.NewWriter(2)
	wr.WriteU16(1)
	w.handleQuestAbandon(p, wr.Bytes())
	if p.hasActiveQuest(1) {
		t.Error("still on the quest after giving it up")
	}
}

// Shopkeepers stay where they were put; other townsfolk stay near.
func TestTownsfolkStayPut(t *testing.T) {
	w := fullWorld(t)
	join(t, w, 1, "walker", ClassMage, 81, 50, 49)
	for i := 0; i < 2000; i++ {
		w.tick(0)
	}
	folk, moved := 0, 0
	for _, n := range w.npcs {
		if !n.peaceful() || n.isGuard() || n.OwnerID != 0 || n.Dead {
			continue
		}
		folk++
		far := dist(n.X, n.Y, n.SpawnX, n.SpawnY)
		if far > 0 {
			moved++
		}
		if (!roams(n.Def) && far > 0) || far > folkRoamRange+1 {
			t.Errorf("%s is %d tiles from home", n.Def.Name, far)
		}
	}
	t.Logf("%d townsfolk, %d away from home", folk, moved)
}
