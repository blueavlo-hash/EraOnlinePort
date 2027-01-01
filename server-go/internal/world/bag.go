package world

import (
	"sort"
	"strings"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// The bag is the first db.BagSlots entries of Player.Inventory. After it comes
// one entry for each place something is worn, so what is worn takes no room in
// the bag and there can only be one thing in each place.

// wornAt is the inventory index of a place.
func wornAt(place gearSlot) int { return db.BagSlots + int(place) - 1 }

func (p *Player) put(i int, s *db.InventorySlot) {
	if s != nil {
		s.Slot, s.Equipped = i, i >= db.BagSlots
	}
	p.Inventory[i] = s
}

// settleWorn puts what older servers marked as worn in the bag where it belongs.
func (w *World) settleWorn(p *Player) {
	for i := 0; i < db.BagSlots; i++ {
		s := p.Inventory[i]
		if s == nil || !s.Equipped {
			continue
		}
		s.Equipped = false
		place := gearSlotOf(w.gameData.GetObject(s.ObjIndex))
		if place != slotNone && s.Amount == 1 && p.Inventory[wornAt(place)] == nil {
			p.put(i, nil)
			p.put(wornAt(place), s)
		}
	}
}

// mayWear says why p cannot wear obj, or "".
func (p *Player) mayWear(obj *gamedata.ObjectData) string {
	switch {
	case gearSlotOf(obj) == slotNone:
		return "You cannot wear or wield that."
	case p.Level < obj.Level:
		return "You need level " + itoa(obj.Level) + " to equip that."
	case !classMayUse(p.ClassID, obj):
		return "Your class cannot use that."
	}
	return ""
}

// wear puts on what is in a bag slot; what was worn there takes its place in the
// bag. It returns why it could not.
func (w *World) wear(p *Player, from int) string {
	s := p.Inventory[from]
	obj := w.gameData.GetObject(s.ObjIndex)
	if no := p.mayWear(obj); no != "" {
		return no
	}
	at := wornAt(gearSlotOf(obj))
	old := p.Inventory[at]
	if s.Amount > 1 { // a pile from an older server: wear one of it
		free := p.freeSlot()
		if old != nil && free < 0 {
			return "Your bag is full."
		}
		s.Amount--
		if old != nil {
			p.put(free, old)
		}
		s = &db.InventorySlot{ObjIndex: s.ObjIndex, Amount: 1, Enchant: s.Enchant}
	} else {
		p.put(from, old)
	}
	p.put(at, s)
	return ""
}

// takeOff moves something worn to a bag slot, or to the first free one if to is
// taken or -1. Onto something that is worn in the same place, they swap.
func (w *World) takeOff(p *Player, from, to int) string {
	s := p.Inventory[from]
	if to >= 0 && p.Inventory[to] != nil {
		if o := w.gameData.GetObject(p.Inventory[to].ObjIndex); gearSlotOf(o) != slotNone && wornAt(gearSlotOf(o)) == from {
			return w.wear(p, to)
		}
		to = -1
	}
	if to < 0 {
		to = p.freeSlot()
	}
	if to < 0 {
		return "Your bag is full."
	}
	p.put(from, nil)
	p.put(to, s)
	return ""
}

// moveItem moves amount (0 for all) from one slot to another: into an empty one,
// onto a pile of the same thing, or changing places with what is there.
func (w *World) moveItem(p *Player, from, to, amount int) string {
	if from == to || from < 0 || to < 0 || from >= len(p.Inventory) || to >= len(p.Inventory) || p.Inventory[from] == nil {
		return ""
	}
	a, b := p.Inventory[from], p.Inventory[to]
	switch {
	case to >= db.BagSlots && from >= db.BagSlots:
		return ""
	case to >= db.BagSlots:
		obj := w.gameData.GetObject(a.ObjIndex)
		if place := gearSlotOf(obj); place == slotNone || wornAt(place) != to {
			return "That does not go there."
		}
		return w.wear(p, from)
	case from >= db.BagSlots:
		return w.takeOff(p, from, to)
	}
	if amount <= 0 || amount > a.Amount {
		amount = a.Amount
	}
	piles := gearSlotOf(w.gameData.GetObject(a.ObjIndex)) == slotNone
	switch {
	case b != nil && piles && b.ObjIndex == a.ObjIndex && b.Enchant == a.Enchant:
		b.Amount += amount
		if a.Amount -= amount; a.Amount == 0 {
			p.put(from, nil)
		}
	case b == nil && amount < a.Amount:
		a.Amount -= amount
		p.put(to, &db.InventorySlot{ObjIndex: a.ObjIndex, Amount: amount, Enchant: a.Enchant})
	case amount == a.Amount:
		p.put(from, b)
		p.put(to, a)
	}
	return ""
}

// sortRank is the order of kinds in a sorted bag.
func sortRank(o *gamedata.ObjectData) int {
	if o == nil {
		return 99
	}
	if place := gearSlotOf(o); place != slotNone {
		return int(place)
	}
	_, food := foodRestore[o.Index]
	switch {
	case o.ObjType == objTypeArrow:
		return 10
	case o.Potion != "" || o.ObjType == objTypeBandage:
		return 11
	case food || o.Meal > 0 || o.Food > 0:
		return 12
	case o.SpellID > 0:
		return 13
	case o.Category == "Crafting":
		return 15
	}
	return 14
}

// sortBag joins piles of the same thing and puts the bag in order.
func (w *World) sortBag(p *Player) {
	var all []*db.InventorySlot
	for i, s := range p.Inventory[:db.BagSlots] {
		p.Inventory[i] = nil
		if s == nil {
			continue
		}
		if gearSlotOf(w.gameData.GetObject(s.ObjIndex)) == slotNone {
			if pile := stackOf(all, s.ObjIndex, s.Enchant); pile != nil {
				pile.Amount += s.Amount
				continue
			}
		}
		all = append(all, s)
	}
	sort.SliceStable(all, func(i, j int) bool {
		a, b := w.gameData.GetObject(all[i].ObjIndex), w.gameData.GetObject(all[j].ObjIndex)
		if ra, rb := sortRank(a), sortRank(b); ra != rb {
			return ra < rb
		}
		if a == nil || b == nil || a.Index == b.Index {
			return all[i].Enchant > all[j].Enchant
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		na, nb := strings.ToLower(bareName(a.Name)), strings.ToLower(bareName(b.Name))
		if na != nb {
			return na < nb
		}
		return a.Index < b.Index
	})
	for i, s := range all {
		p.put(i, s)
	}
}

func bareName(s string) string { return strings.TrimPrefix(strings.TrimPrefix(s, "a "), "an ") }

// ---------------------------------------------------------------- messages

// changeBag runs one change the player asked for and sends what came of it, also
// when it was refused, so that the client always ends up showing the truth.
func (w *World) changeBag(p *Player, do func() string) {
	no := ""
	if p.activeTrade != nil {
		no = "Finish the trade first."
	} else {
		no = do()
	}
	if no != "" {
		w.say(p, no)
	}
	w.refreshGear(p)
	w.sendInventory(p)
	w.sendStats(p)
	w.showLooks(p)
}

func (w *World) handleEquip(p *Player, payload []byte) {
	slot, err := proto.NewReader(payload).ReadU8()
	if err != nil || int(slot) >= db.BagSlots || p.Inventory[slot] == nil {
		return
	}
	w.changeBag(p, func() string { return w.wear(p, int(slot)) })
}

func (w *World) handleUnequip(p *Player, payload []byte) {
	slot, err := proto.NewReader(payload).ReadU8()
	if err != nil || int(slot) < db.BagSlots || int(slot) >= len(p.Inventory) || p.Inventory[slot] == nil {
		return
	}
	w.changeBag(p, func() string { return w.takeOff(p, int(slot), -1) })
}

// handleMoveItem processes C_MOVE_ITEM: from:u8, to:u8, amount:u16 (0 = all).
func (w *World) handleMoveItem(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	from, _ := r.ReadU8()
	to, _ := r.ReadU8()
	n, err := r.ReadU16()
	if err != nil {
		return
	}
	w.changeBag(p, func() string { return w.moveItem(p, int(from), int(to), int(n)) })
}
