package world

import (
	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Gap 16: Bank slots = 20 (original EO3 value).
const maxBankSlots = 20

// atBank reports whether a banker is within reach, and says so if not.
func (w *World) atBank(p *Player) bool {
	for _, npc := range w.npcs {
		if !npc.Dead && near(p, npc.MapID, npc.X, npc.Y, talkRange) &&
			isBanker(npc) {
			return true
		}
	}
	w.say(p, "You need to be at a banker.")
	return false
}

func (w *World) handleBankOpen(p *Player, _ []byte) {
	if w.atBank(p) {
		w.sendBankContents(p)
	}
}

// containsInsensitive reports whether s contains sub (ASCII case-insensitive).
func containsInsensitive(s, sub string) bool {
	if len(sub) == 0 {
		return true
	}
	ls := toLower(s)
	lsub := toLower(sub)
	return searchStr(ls, lsub)
}

func toLower(s string) string {
	b := make([]byte, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		b[i] = c
	}
	return string(b)
}

func searchStr(s, sub string) bool {
	for i := 0; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func (w *World) sendBankContents(p *Player) {
	wr := proto.NewWriter(128)
	count := 0
	for _, slot := range p.BankItems {
		if slot != nil && slot.ObjIndex > 0 {
			count++
		}
	}
	wr.WriteU8(uint8(count))
	for i, slot := range p.BankItems {
		if slot == nil || slot.ObjIndex == 0 {
			continue
		}
		wr.WriteU8(uint8(i))
		wr.WriteI16(int16(slot.ObjIndex))
		wr.WriteU16(uint16(slot.Amount))
		wr.WriteU8(uint8(slot.Enchant))
	}
	wr.WriteI32(int32(p.BankGold))
	w.sendTo(p, proto.MsgSBankContents, wr.Bytes())
}

func (w *World) handleBankDeposit(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	invSlot, err := r.ReadU8()
	if err != nil || int(invSlot) >= len(p.Inventory) || !w.atBank(p) {
		return
	}
	item := p.Inventory[invSlot]
	if item == nil || item.Equipped {
		w.say(p, "Cannot deposit that item.")
		return
	}
	if s := stackOf(p.BankItems[:], item.ObjIndex, item.Enchant); s != nil {
		s.Amount += item.Amount
	} else {
		free := -1
		for i := 0; i < maxBankSlots; i++ {
			if p.BankItems[i] == nil {
				free = i
				break
			}
		}
		if free < 0 {
			w.say(p, "Bank is full.")
			return
		}
		p.BankItems[free] = &db.InventorySlot{Slot: free, ObjIndex: item.ObjIndex, Amount: item.Amount, Enchant: item.Enchant}
	}
	p.Inventory[invSlot] = nil
	w.sendInventory(p)
	w.sendBankContents(p)
}

func (w *World) handleBankWithdraw(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	bankSlot, err := r.ReadU8()
	if err != nil || int(bankSlot) >= len(p.BankItems) || !w.atBank(p) {
		return
	}
	item := p.BankItems[bankSlot]
	if item == nil {
		return
	}
	// Gear does not pile up, so a stored pile may only partly fit.
	n := item.Amount
	if gearSlotOf(w.gameData.GetObject(item.ObjIndex)) != slotNone {
		n = imin(n, p.freeSlots())
	}
	if n == 0 || !w.giveEnchantedItem(p, item.ObjIndex, n, item.Enchant) {
		w.say(p, "Inventory is full.")
		return
	}
	if item.Amount -= n; item.Amount <= 0 {
		p.BankItems[bankSlot] = nil
	}
	w.sendInventory(p)
	w.sendBankContents(p)
}

func (w *World) handleBankDepositGold(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	amount, err := r.ReadI32()
	if err != nil || amount <= 0 || !w.atBank(p) {
		return
	}
	actual := imin(int(amount), p.Gold)
	if actual <= 0 {
		return
	}
	p.Gold -= actual
	p.BankGold += actual
	w.sendTo(p, proto.MsgSStats, p.BuildStats())
	w.sendBankContents(p)
}

func (w *World) handleBankWithdrawGold(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	amount, err := r.ReadI32()
	if err != nil || amount <= 0 || !w.atBank(p) {
		return
	}
	actual := imin(int(amount), p.BankGold)
	if actual <= 0 {
		return
	}
	p.BankGold -= actual
	p.Gold += actual
	w.sendTo(p, proto.MsgSStats, p.BuildStats())
	w.sendBankContents(p)
}

func isBanker(npc *NPC) bool {
	return npc.Def.NPCType == npcTypeBanker || containsInsensitive(npc.Def.Name, "bank")
}
