package world

import (
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

const (
	shopSellMult = 0.30 // players sell at 30% of base value, more with Merchant
	shopCeiling  = 3000 // the most a shop pays for one thing; better things are for the market
	talkRange    = 6    // how close you must be to deal with an NPC
)

// npcInReach returns a living NPC the player can talk to, or nil.
func (w *World) npcInReach(p *Player, id int32) *NPC {
	npc := w.npcs[id]
	if npc == nil || npc.Dead || !near(p, npc.MapID, npc.X, npc.Y, talkRange) {
		return nil
	}
	return npc
}

// buyPrice: up to 20% off with Merchant and another 10% with Etiquette.
func buyPrice(p *Player, obj *gamedata.ObjectData) int {
	off := imin(100, p.getSkillLevel(SkillMerchant))*2 + imin(100, p.getSkillLevel(SkillEtiquette))
	return obj.Value - obj.Value*off/1000
}

// sellPrice is what a shop pays for one: 30% of its value, up to 45% with
// Merchant, and no more than half the material cost of things players make. The client shows the same figure (shop_ui.gd).
func sellPrice(p *Player, obj *gamedata.ObjectData) int {
	price := imin(shopCeiling, int(float64(obj.Value)*(shopSellMult+float64(imin(100, p.getSkillLevel(SkillMerchant)))*0.0015)))
	if obj.ShopMax > 0 {
		price = imin(price, obj.ShopMax)
	}
	return imax(1, price)
}

func (w *World) trainMerchant(p *Player, total int) {
	w.awardSkillXP(p, SkillMerchant, imin(25, 1+total/50))
}

func (w *World) handleShopOpen(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	npcID, err := r.ReadI32()
	if err != nil {
		return
	}
	npc := w.npcInReach(p, npcID)
	if npc == nil {
		w.say(p, "They are too far away.")
		return
	}
	if isTrainer(npc) {
		w.sendAbilityShop(p, npc)
		return
	}
	if !npc.Def.Vendor {
		return
	}
	w.sendShopList(p, npc)
}

func (w *World) sendShopList(p *Player, npc *NPC) {
	// Build item list from NPC definition fields Obj1-40.
	var items []shopItem
	for i := 1; i <= 40; i++ {
		objIdx := npc.Def.ShopItems[i-1]
		if objIdx == 0 {
			continue
		}
		obj := w.gameData.GetObject(objIdx)
		if obj == nil {
			continue
		}
		items = append(items, shopItem{
			ObjIndex: objIdx,
			Price:    buyPrice(p, obj),
			Name:     obj.Name,
		})
	}

	wr := proto.NewWriter(256)
	wr.WriteStr(npc.Def.Name)
	wr.WriteU8(uint8(len(items)))
	for _, it := range items {
		wr.WriteI16(int16(it.ObjIndex))
		wr.WriteI32(int32(it.Price))
		wr.WriteStr(it.Name)
	}
	w.sendTo(p, proto.MsgSShopList, wr.Bytes())
}

type shopItem struct {
	ObjIndex int
	Price    int
	Name     string
}

func (w *World) handleBuy(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	npcID, err := r.ReadI32()
	if err != nil {
		return
	}
	objIndex, err := r.ReadI16()
	if err != nil {
		return
	}
	amount, err := r.ReadU16()
	if err != nil {
		return
	}
	if amount == 0 {
		amount = 1
	}

	npc := w.npcInReach(p, npcID)
	if npc == nil || !npc.Def.Vendor {
		w.sendBuyResult(p, false, "Vendor not found.")
		return
	}

	obj := w.gameData.GetObject(int(objIndex))
	if obj == nil {
		w.sendBuyResult(p, false, "Unknown item.")
		return
	}

	// Verify vendor sells this item.
	vendorSells := false
	for _, idx := range npc.Def.ShopItems {
		if idx == int(objIndex) {
			vendorSells = true
			break
		}
	}
	if !vendorSells {
		w.sendBuyResult(p, false, "Vendor does not sell this item.")
		return
	}

	totalCost := buyPrice(p, obj) * int(amount)
	if p.Gold < totalCost {
		w.sendBuyResult(p, false, "Not enough gold.")
		return
	}

	if !w.giveItem(p, int(objIndex), int(amount)) {
		w.sendBuyResult(p, false, "Inventory is full.")
		return
	}

	p.Gold -= totalCost
	w.trainMerchant(p, totalCost)
	w.toll(p, totalCost, "Shops")
	w.sendBuyResult(p, true, "")
	w.sendTo(p, proto.MsgSInventory, p.BuildInventory())
	w.sendTo(p, proto.MsgSStats, p.BuildStats())
}

func (w *World) sendBuyResult(p *Player, success bool, reason string) {
	wr := proto.NewWriter(16)
	if success {
		wr.WriteU8(1)
	} else {
		wr.WriteU8(0)
	}
	wr.WriteStr(reason)
	w.sendTo(p, proto.MsgSBuyResult, wr.Bytes())
}

func (w *World) handleSell(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	npcID, err := r.ReadI32()
	if err != nil {
		return
	}
	if npc := w.npcInReach(p, npcID); npc == nil || !npc.Def.Vendor {
		w.sendBuyResult(p, false, "Vendor not found.")
		return
	}
	invSlot, err := r.ReadU8()
	if err != nil || int(invSlot) >= 20 {
		return
	}
	item := p.Inventory[invSlot]
	if item == nil || item.ObjIndex == 0 {
		w.sendBuyResult(p, false, "No item in that slot.")
		return
	}
	if item.Equipped {
		w.sendBuyResult(p, false, "Unequip the item first.")
		return
	}

	obj := w.gameData.GetObject(item.ObjIndex)
	if obj == nil || obj.Value <= 0 {
		w.sendBuyResult(p, false, "That item cannot be sold.")
		return
	}

	// The whole pile is sold, enchantment adding 20% a level.
	// Shops do not care how well it is made; other players do.
	each := sellPrice(p, obj) * (5 + plusOf(item.Enchant)) / 5
	total := imin(each, shopCeiling) * item.Amount
	p.Inventory[invSlot] = nil
	p.Gold += total
	w.trainMerchant(p, total)

	w.sendBuyResult(p, true, "")
	w.sendTo(p, proto.MsgSInventory, p.BuildInventory())
	w.sendTo(p, proto.MsgSStats, p.BuildStats())
}
