package world

import (
	"strings"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Object types used by the rules (OBJ.dat numbering).
const (
	objTypeArmour     = 3
	objTypeHelmet     = 14
	objTypeClothing   = 15
	objTypeFishingRod = 16
	objTypeAxe        = 17
	objTypeArrow      = 18
	objTypeLog        = 20
	objTypeCampFire   = 21
	objTypeSaw        = 22
	objTypeScroll     = 23
	objTypeShield     = 24
	objTypeCarpentry  = 25 // drawing
	objTypeSmithing   = 26 // drawing
	objTypeTailoring  = 27 // drawing
	objTypeSewingKit  = 28
	objTypeOre        = 32
	objTypeCampFire2  = 34
	objTypeRawFood    = 39
	objTypeCoins      = 41
	objTypeBandage    = 45
	objTypePickaxe    = 48
	objTypeForge      = 50
	objTypeAnvil      = 51
	objTypeStove      = 52
	objTypeMeals      = 53 // recipe, never an item
	objTypeHerb       = 57
	objTypeMortar     = 59
	objTypePotion     = 60
	objTypeFormula    = 61 // an alchemist's drawing
	objTypeGem        = 55
)

const goldObjIndex = 31 // gold lying on the ground

type gearSlot int

const (
	slotNone gearSlot = iota
	slotWeapon
	slotShield
	slotHelmet
	slotArmour
)

// gearSlotOf says where an object is worn. The client uses the same rule in
// player_state.gd (_get_equip_slot).
func gearSlotOf(obj *gamedata.ObjectData) gearSlot {
	if obj == nil {
		return slotNone
	}
	switch obj.ObjType {
	case objTypeShield:
		return slotShield
	case objTypeHelmet:
		return slotHelmet
	case objTypeArmour, objTypeClothing:
		return slotArmour
	case objTypeArrow:
		return slotNone
	}
	if obj.Category == "Weapon" || obj.Category == "Archery" || (obj.Category == "Instrument" && obj.ObjType == 2) {
		return slotWeapon
	}
	return slotNone
}

// professions maps our classes to the original professions listed in the item
// data's class_forbid. Classes with no original counterpart are not restricted.
var professions = map[int]string{
	ClassWarrior:  "Warrior",
	ClassMage:     "Mage",
	ClassRogue:    "Thief",
	ClassDruid:    "Cleric",
	ClassPaladin:  "Paladin",
	ClassAssassin: "Assasin", // spelled this way in the data
}

func classMayUse(classID int, obj *gamedata.ObjectData) bool {
	prof := professions[classID]
	for _, f := range obj.ClassForbid {
		if f == prof {
			return false
		}
	}
	return true
}

// equipped returns the inventory entry worn in a slot and its object, or nil.
func (w *World) equipped(p *Player, slot gearSlot) (*db.InventorySlot, *gamedata.ObjectData) {
	for _, inv := range p.Inventory {
		if inv != nil && inv.Equipped {
			if obj := w.gameData.GetObject(inv.ObjIndex); gearSlotOf(obj) == slot {
				return inv, obj
			}
		}
	}
	return nil, nil
}

// refreshGear recomputes everything that depends on what is worn. It also
// repairs characters saved by older servers, which left several items marked as
// worn in the same place.
func (w *World) refreshGear(p *Player) {
	p.WeaponSlot, p.ShieldSlot, p.HelmetSlot, p.ArmorSlot = 0, 0, 0, 0
	p.weaponAnim, p.shieldAnim, p.wornBody = 0, 0, 0
	helmetBody := 0
	disguised := false
	for _, inv := range p.Inventory {
		if inv == nil || !inv.Equipped {
			continue
		}
		obj := w.gameData.GetObject(inv.ObjIndex)
		var worn *int
		switch gearSlotOf(obj) {
		case slotWeapon:
			worn = &p.WeaponSlot
		case slotShield:
			worn = &p.ShieldSlot
		case slotHelmet:
			worn = &p.HelmetSlot
		case slotArmour:
			worn = &p.ArmorSlot
		}
		if worn == nil || *worn != 0 {
			inv.Equipped = false
			continue
		}
		*worn = obj.Index
		switch gearSlotOf(obj) {
		case slotWeapon:
			p.weaponAnim = obj.WeaponAnim
		case slotShield:
			p.shieldAnim = obj.ShieldAnim
		case slotHelmet:
			helmetBody = obj.ClothingType
			n := strings.ToLower(obj.Name)
			disguised = strings.Contains(n, "mask") || strings.Contains(n, "disguise")
		case slotArmour:
			p.wornBody = obj.ClothingType
		}
	}
	if helmetBody > 0 {
		p.wornBody = helmetBody
	}
	if disguised != p.Disguised {
		p.Disguised = disguised
		wr := proto.NewWriter(1)
		wr.WriteU8(b2u(disguised))
		w.sendTo(p, proto.MsgSDisguiseState, wr.Bytes())
	}
}

func b2u(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func (w *World) sendInventory(p *Player) { w.sendTo(p, proto.MsgSInventory, p.BuildInventory()) }
func (w *World) sendStats(p *Player)     { w.sendTo(p, proto.MsgSStats, p.BuildStats()) }
func (w *World) sendHealth(p *Player) {
	w.sendTo(p, proto.MsgSHealth, buildHealth(p.HP, p.MP, p.Stamina))
}

func (w *World) handleEquip(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	slot, err := r.ReadU8()
	if err != nil || int(slot) >= len(p.Inventory) || p.Inventory[slot] == nil {
		return
	}
	inv := p.Inventory[slot]
	// The client shows the item as worn straight away, so every refusal is
	// followed by the real inventory.
	defer func() {
		w.sendInventory(p)
		w.showLooks(p)
	}()
	obj := w.gameData.GetObject(inv.ObjIndex)
	place := gearSlotOf(obj)
	switch {
	case place == slotNone:
		w.say(p, "You cannot wear or wield that.")
		return
	case p.Level < obj.Level:
		w.say(p, "You need level "+itoa(obj.Level)+" to equip that.")
		return
	case !classMayUse(p.ClassID, obj):
		w.say(p, "Your class cannot use that.")
		return
	}
	if inv.Amount > 1 {
		// Wear one of a pile and keep the rest separate.
		free := p.freeSlot()
		if free < 0 {
			w.say(p, "You need a free inventory slot to split that pile.")
			return
		}
		p.Inventory[free] = &db.InventorySlot{Slot: free, ObjIndex: inv.ObjIndex, Amount: inv.Amount - 1, Enchant: inv.Enchant}
		inv.Amount = 1
	}
	if old, _ := w.equipped(p, place); old != nil {
		old.Equipped = false
	}
	inv.Equipped = true
	w.refreshGear(p)
}

func (w *World) handleUnequip(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	slot, err := r.ReadU8()
	if err != nil || int(slot) >= len(p.Inventory) || p.Inventory[slot] == nil {
		return
	}
	p.Inventory[slot].Equipped = false
	w.refreshGear(p)
	w.sendInventory(p)
	w.showLooks(p)
}

// ---------------------------------------------------------------------------
// Inventory
// ---------------------------------------------------------------------------

func (p *Player) freeSlot() int {
	for i, s := range p.Inventory {
		if s == nil || s.ObjIndex == 0 {
			return i
		}
	}
	return -1
}

func (p *Player) freeSlots() (n int) {
	for _, s := range p.Inventory {
		if s == nil || s.ObjIndex == 0 {
			n++
		}
	}
	return n
}

// stackOf returns a pile that more of objIndex can be added to.
func stackOf(items []*db.InventorySlot, objIndex, enchant int) *db.InventorySlot {
	for _, s := range items {
		if s != nil && s.ObjIndex == objIndex && s.Enchant == enchant && !s.Equipped {
			return s
		}
	}
	return nil
}

// giveEnchantedItem adds items to the inventory. Things that are worn never
// pile up; everything else does. It gives all of them or none.
func (w *World) giveEnchantedItem(p *Player, objIndex, amount, enchant int) bool {
	if amount <= 0 || objIndex <= 0 {
		return false
	}
	if gearSlotOf(w.gameData.GetObject(objIndex)) != slotNone {
		if p.freeSlots() < amount {
			return false
		}
		for ; amount > 0; amount-- {
			i := p.freeSlot()
			p.Inventory[i] = &db.InventorySlot{Slot: i, ObjIndex: objIndex, Amount: 1, Enchant: enchant}
		}
		return true
	}
	if s := stackOf(p.Inventory[:], objIndex, enchant); s != nil {
		s.Amount += amount
		return true
	}
	i := p.freeSlot()
	if i < 0 {
		return false
	}
	p.Inventory[i] = &db.InventorySlot{Slot: i, ObjIndex: objIndex, Amount: amount, Enchant: enchant}
	return true
}

func (w *World) giveItem(p *Player, objIndex, amount int) bool {
	return w.giveEnchantedItem(p, objIndex, amount, 0)
}

// giveOrDrop gives items, or leaves them on the ground if there is no room.
func (w *World) giveOrDrop(p *Player, objIndex, amount int) {
	if !w.giveItem(p, objIndex, amount) {
		w.dropItem(p.MapID, p.X, p.Y, objIndex, amount, 0)
		w.say(p, "Your inventory is full, so it fell to the ground.")
	}
}

// countItem counts how many of objIndex a player carries and is not wearing.
func (p *Player) countItem(objIndex int) (n int) {
	for _, s := range p.Inventory {
		if s != nil && s.ObjIndex == objIndex && !s.Equipped {
			n += s.Amount
		}
	}
	return n
}

// takeItem removes amount of objIndex, or nothing if there is not enough.
func (p *Player) takeItem(objIndex, amount int) bool {
	if p.countItem(objIndex) < amount {
		return false
	}
	for i, s := range p.Inventory {
		if s == nil || s.ObjIndex != objIndex || s.Equipped {
			continue
		}
		n := imin(amount, s.Amount)
		s.Amount -= n
		amount -= n
		if s.Amount <= 0 {
			p.Inventory[i] = nil
		}
		if amount == 0 {
			break
		}
	}
	return true
}

// takeFromSlot removes one item from an inventory slot.
func (p *Player) takeFromSlot(i int) {
	if s := p.Inventory[i]; s != nil {
		s.Amount--
		if s.Amount <= 0 {
			p.Inventory[i] = nil
		}
	}
}

// findType returns the slot of the first carried object of a type, or -1.
func (w *World) findType(p *Player, objType int) int {
	for i, s := range p.Inventory {
		if s != nil {
			if obj := w.gameData.GetObject(s.ObjIndex); obj != nil && obj.ObjType == objType {
				return i
			}
		}
	}
	return -1
}
