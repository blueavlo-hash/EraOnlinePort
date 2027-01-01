package world

import (
	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

const tradeRange = 8

// TradeOffer is one inventory slot put up for trade, as it was when offered.
type TradeOffer struct {
	InvSlot  int
	ObjIndex int
	Amount   int
	Enchant  int
}

// TradeState is the active trade for one participant.
type TradeState struct {
	PartnerID int32
	MyItems   []TradeOffer
	Confirmed bool
}

func (w *World) handleTradeRequest(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	targetID, err := r.ReadI32()
	if err != nil {
		return
	}
	target := w.players[targetID]
	switch {
	case target == nil || target == p || !near(p, target.MapID, target.X, target.Y, tradeRange):
		w.say(p, "They are too far away to trade.")
	case p.activeTrade != nil || target.activeTrade != nil:
		w.say(p, "A trade is already in progress.")
	default:
		w.pendingTrades[targetID] = p.InstanceID
		wr := proto.NewWriter(32)
		wr.WriteI32(p.InstanceID)
		wr.WriteStr(p.CharName)
		w.sendTo(target, proto.MsgSTrade, wr.Bytes())
		w.say(p, "Trade request sent to "+target.CharName+".")
	}
}

func (w *World) handleTradeRespond(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	accept, err := r.ReadU8()
	if err != nil {
		return
	}
	requesterID, ok := w.pendingTrades[p.InstanceID]
	if !ok {
		w.say(p, "No pending trade request.")
		return
	}
	delete(w.pendingTrades, p.InstanceID)
	requester := w.players[requesterID]
	switch {
	case requester == nil:
		w.say(p, "The other player has disconnected.")
	case accept == 0:
		w.say(requester, p.CharName+" declined your trade request.")
		w.say(p, "You declined the trade request.")
	case p.activeTrade != nil || requester.activeTrade != nil:
		w.say(p, "A trade is already in progress.")
	case !near(p, requester.MapID, requester.X, requester.Y, tradeRange):
		w.say(p, "They are too far away to trade.")
	default:
		p.activeTrade = &TradeState{PartnerID: requesterID}
		requester.activeTrade = &TradeState{PartnerID: p.InstanceID}
		w.say(p, "Trade started with "+requester.CharName+". Click items to offer them.")
		w.say(requester, p.CharName+" accepted your trade.")
		w.broadcastTradeState(p, requester)
	}
}

// tradePartner returns the other side of p's trade, or nil after cancelling a
// trade that has no other side.
func (w *World) tradePartner(p *Player) *Player {
	if p.activeTrade == nil {
		return nil
	}
	partner := w.players[p.activeTrade.PartnerID]
	if partner == nil || partner.activeTrade == nil || partner.activeTrade.PartnerID != p.InstanceID {
		w.cancelTrade(p, "The trade was cancelled.")
		return nil
	}
	return partner
}

func (w *World) handleTradeOffer(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	slot, err := r.ReadU8()
	partner := w.tradePartner(p)
	if err != nil || partner == nil || int(slot) >= len(p.Inventory) {
		return
	}
	item := p.Inventory[slot]
	if item == nil || item.Equipped {
		return
	}
	for _, o := range p.activeTrade.MyItems {
		if o.InvSlot == int(slot) {
			return // already on the table
		}
	}
	p.activeTrade.MyItems = append(p.activeTrade.MyItems, TradeOffer{int(slot), item.ObjIndex, item.Amount, item.Enchant})
	w.offerChanged(p, partner)
}

func (w *World) handleTradeRetract(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	i, err := r.ReadU8()
	partner := w.tradePartner(p)
	if err != nil || partner == nil || int(i) >= len(p.activeTrade.MyItems) {
		return
	}
	items := p.activeTrade.MyItems
	p.activeTrade.MyItems = append(items[:i:i], items[i+1:]...)
	w.offerChanged(p, partner)
}

// offerChanged takes back both confirmations, so nobody agrees to something
// they have not seen.
func (w *World) offerChanged(p, partner *Player) {
	p.activeTrade.Confirmed = false
	partner.activeTrade.Confirmed = false
	w.broadcastTradeState(p, partner)
}

func (w *World) handleTradeConfirm(p *Player, _ []byte) {
	partner := w.tradePartner(p)
	if partner == nil {
		return
	}
	p.activeTrade.Confirmed = true
	w.broadcastTradeState(p, partner)
	if partner.activeTrade.Confirmed {
		w.completeTrade(p, partner)
	}
}

func (w *World) handleTradeCancel(p *Player, _ []byte) { w.cancelTrade(p, "Trade cancelled.") }

// cancelTrade ends p's trade, if any, for both sides.
func (w *World) cancelTrade(p *Player, reason string) {
	if p.activeTrade == nil {
		return
	}
	partner := w.players[p.activeTrade.PartnerID]
	for _, side := range []*Player{p, partner} {
		if side != nil && side.activeTrade != nil {
			side.activeTrade = nil
			wr := proto.NewWriter(32)
			wr.WriteStr(reason)
			w.sendTo(side, proto.MsgSTradeCancelled, wr.Bytes())
		}
	}
}

// stillThere reports whether every offered item is exactly as it was offered.
func (p *Player) stillThere(offers []TradeOffer) bool {
	for _, o := range offers {
		s := p.Inventory[o.InvSlot]
		if s == nil || s.Equipped || s.ObjIndex != o.ObjIndex || s.Amount != o.Amount || s.Enchant != o.Enchant {
			return false
		}
	}
	return true
}

func (w *World) completeTrade(a, b *Player) {
	aItems, bItems := a.activeTrade.MyItems, b.activeTrade.MyItems
	if !near(a, b.MapID, b.X, b.Y, tradeRange) {
		w.cancelTrade(a, "You are too far apart to trade.")
		return
	}
	if !a.stillThere(aItems) || !b.stillThere(bItems) {
		w.cancelTrade(a, "An offered item has changed. Trade cancelled.")
		return
	}
	aAfter, okA := w.swapped(a, aItems, bItems)
	bAfter, okB := w.swapped(b, bItems, aItems)
	if !okA || !okB {
		w.cancelTrade(a, "Not enough inventory space. Trade cancelled.")
		return
	}
	a.Inventory, b.Inventory = aAfter, bAfter
	for _, p := range []*Player{a, b} {
		p.activeTrade = nil
		w.sendTo(p, proto.MsgSTradeComplete, nil)
		w.sendInventory(p)
	}
}

// swapped works out a player's inventory after giving some items and receiving
// others, without touching the real one.
func (w *World) swapped(p *Player, giving, getting []TradeOffer) (inv [db.InvSlots]*db.InventorySlot, ok bool) {
	trial := &Player{}
	for i, s := range p.Inventory {
		if s != nil {
			c := *s
			trial.Inventory[i] = &c
		}
	}
	for _, o := range giving {
		trial.Inventory[o.InvSlot] = nil
	}
	for _, o := range getting {
		if !w.giveEnchantedItem(trial, o.ObjIndex, o.Amount, o.Enchant) {
			return inv, false
		}
	}
	return trial.Inventory, true
}

func (w *World) broadcastTradeState(a, b *Player) {
	for _, pair := range [][2]*Player{{a, b}, {b, a}} {
		wr := proto.NewWriter(128)
		for _, side := range pair {
			wr.WriteU8(uint8(len(side.activeTrade.MyItems)))
			for _, it := range side.activeTrade.MyItems {
				wr.WriteI16(int16(it.ObjIndex))
				wr.WriteU16(uint16(imin(it.Amount, 65535)))
				wr.WriteU8(uint8(it.Enchant))
			}
		}
		wr.WriteU8(b2u(pair[0].activeTrade.Confirmed))
		wr.WriteU8(b2u(pair[1].activeTrade.Confirmed))
		w.sendTo(pair[0], proto.MsgSTradeState, wr.Bytes())
	}
}
