package world

import (
	"encoding/binary"
	"math/rand"
	"testing"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
)

func shift(w *World, p *Player, from, to, n int) {
	w.handleMoveItem(p, binary.BigEndian.AppendUint16([]byte{uint8(from), uint8(to)}, uint16(n)))
}

func has(p *Player, i, obj, n int) bool {
	s := p.Inventory[i]
	return s != nil && s.ObjIndex == obj && s.Amount == n && s.Slot == i && s.Equipped == (i >= db.BagSlots)
}

func TestMoveSplitAndJoin(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	give(t, w, p, steelObj, 30)
	give(t, w, p, logObj, 5)
	shift(w, p, 0, 7, 0)
	if p.Inventory[0] != nil || !has(p, 7, steelObj, 30) {
		t.Fatal("move to an empty slot")
	}
	shift(w, p, 7, 1, 0)
	if !has(p, 1, steelObj, 30) || !has(p, 7, logObj, 5) {
		t.Fatal("swap")
	}
	shift(w, p, 1, 3, 12)
	if !has(p, 1, steelObj, 18) || !has(p, 3, steelObj, 12) {
		t.Fatal("split")
	}
	shift(w, p, 1, 7, 4) // part of a pile onto something else
	if !has(p, 1, steelObj, 18) || !has(p, 7, logObj, 5) {
		t.Fatal("part of a pile swapped")
	}
	shift(w, p, 3, 1, 2)
	shift(w, p, 3, 1, 999)
	if !has(p, 1, steelObj, 30) || p.Inventory[3] != nil {
		t.Fatal("join")
	}
	for _, bad := range [][3]int{{0, 1, 0}, {1, 1, 0}, {1, 26, 0}, {200, 1, 0}, {1, 20, 0}, {20, 21, 0}} {
		shift(w, p, bad[0], bad[1], bad[2])
	}
	if !has(p, 1, steelObj, 30) || !has(p, 7, logObj, 5) {
		t.Fatal("a bad move did something")
	}
}

func TestWearByMoving(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	hand, neck := wornAt(slotWeapon), wornAt(slotNecklace)
	give(t, w, p, 33, 1)  // 0
	give(t, w, p, 32, 1)  // 1
	give(t, w, p, 119, 1) // 2, a necklace
	give(t, w, p, 17, 1)  // 3, boots
	bare := w.defenceOf(p).def
	shift(w, p, 0, neck, 0)
	if !has(p, 0, 33, 1) || p.Inventory[neck] != nil {
		t.Fatal("a sword round the neck")
	}
	shift(w, p, 0, hand, 0)
	shift(w, p, 2, neck, 0)
	shift(w, p, 3, wornAt(slotBoots), 0)
	if !has(p, hand, 33, 1) || !has(p, neck, 119, 1) || w.defenceOf(p).def < bare+2 {
		t.Fatal("not worn, or boots and necklace do nothing")
	}
	shift(w, p, hand, 1, 0) // onto another weapon: they swap
	if !has(p, hand, 32, 1) || !has(p, 1, 33, 1) || p.WeaponSlot != 32 {
		t.Fatal("no swap")
	}
	shift(w, p, hand, 5, 0)
	if p.Inventory[hand] != nil || !has(p, 5, 32, 1) || p.WeaponSlot != 0 {
		t.Fatal("not taken off")
	}
	// Full bag: swapping works, taking off is refused and nothing is lost.
	shift(w, p, 5, hand, 0)
	for p.freeSlot() >= 0 {
		give(t, w, p, 32, 1)
	}
	drain(p)
	w.handleUnequip(p, []byte{uint8(hand)})
	if !has(p, hand, 32, 1) || !said(drain(p), "full") {
		t.Fatal("took it off into a full bag")
	}
	shift(w, p, 1, hand, 0)
	if !has(p, hand, 33, 1) || !has(p, 1, 32, 1) {
		t.Fatal("could not swap with a full bag")
	}
	p.Level = 1
	strong := objOf(t, w, func(o *gamedata.ObjectData) bool { return gearSlotOf(o) == slotHelmet && o.Level > 20 })
	p.put(0, &db.InventorySlot{ObjIndex: strong.Index, Amount: 1})
	shift(w, p, 0, wornAt(slotHelmet), 0)
	if !has(p, 0, strong.Index, 1) {
		t.Fatal("level ignored")
	}
}

// Whatever a client sends, nothing is made or lost.
func TestBagKeepsEverything(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	for _, g := range [][2]int{{33, 1}, {32, 1}, {33, 1}, {40, 1}, {42, 1}, {59, 1}, {216, 1}, {119, 1}, {17, 1}, {steelObj, 40}, {logObj, 9}, {29, 3}} {
		give(t, w, p, g[0], g[1])
	}
	p.Inventory[0].Enchant = 18
	sum := func() map[[2]int]int {
		m := map[[2]int]int{}
		for _, s := range p.Inventory {
			if s != nil {
				m[[2]int{s.ObjIndex, s.Enchant}] += s.Amount
			}
		}
		return m
	}
	want := sum()
	r := rand.New(rand.NewSource(7))
	for n := 0; n < 20000; n++ {
		switch r.Intn(12) {
		case 0:
			w.changeBag(p, func() string { w.sortBag(p); return "" })
		case 1:
			w.handleEquip(p, []byte{uint8(r.Intn(28))})
		case 2:
			w.handleUnequip(p, []byte{uint8(r.Intn(28))})
		default:
			shift(w, p, r.Intn(28), r.Intn(28), r.Intn(6))
		}
		drain(p)
		got := sum()
		if len(got) != len(want) {
			t.Fatalf("after %d: %v, want %v", n, got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("after %d: %v of %v, want %d", n, got[k], k, v)
			}
		}
		for i, s := range p.Inventory {
			if s != nil && (s.Slot != i || s.Equipped != (i >= db.BagSlots)) {
				t.Fatalf("slot %d holds %+v", i, s)
			}
		}
	}
}

func TestSortBag(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	p.put(3, &db.InventorySlot{ObjIndex: steelObj, Amount: 5})
	p.put(9, &db.InventorySlot{ObjIndex: steelObj, Amount: 7})
	p.put(12, &db.InventorySlot{ObjIndex: 33, Amount: 1})
	p.put(19, &db.InventorySlot{ObjIndex: 95, Amount: 2})
	p.put(wornAt(slotWeapon), &db.InventorySlot{ObjIndex: 32, Amount: 1})
	w.changeBag(p, func() string { w.sortBag(p); return "" })
	if !has(p, 0, 33, 1) || !has(p, 1, 95, 2) || !has(p, 2, steelObj, 12) || p.Inventory[3] != nil || p.WeaponSlot != 32 {
		t.Fatalf("%+v %+v %+v", p.Inventory[0], p.Inventory[1], p.Inventory[2])
	}
}

func TestNoBagChangesInATrade(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	give(t, w, p, steelObj, 5)
	p.activeTrade = &TradeState{}
	shift(w, p, 0, 4, 0)
	if !has(p, 0, steelObj, 5) || !said(drain(p), "trade") {
		t.Fatal("moved during a trade")
	}
}

func TestQuestsLeaveWornThingsAlone(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	w.handleEquip(p, []byte{uint8(give(t, w, p, 33, 1))})
	w.removeItemsFromInventoryByTypes(p, []int{w.gameData.GetObject(33).ObjType}, 1)
	if p.WeaponSlot != 33 || p.Inventory[wornAt(slotWeapon)] == nil {
		t.Fatal("a quest took the sword out of their hand")
	}
}

func TestStatsSayWhatFightingUses(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	b := w.buildStats(p)
	n := len(b) - 16
	if got := int(binary.BigEndian.Uint16(b[n+2:])); got != w.attackOf(p).max {
		t.Fatalf("max damage sent %d, used %d", got, w.attackOf(p).max)
	}
}
