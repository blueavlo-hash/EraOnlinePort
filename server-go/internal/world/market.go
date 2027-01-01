package world

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// The market is open at every banker. Players sell at a fixed price, hold
// auctions, or offer gold for something they want. Goods and gold are held by
// the market, so it all works while people are offline; whatever they earn, win
// or get back waits in their box at any banker.
//
// Every deal is written to the database together with the character making it
// (db.SaveMarket). If that write fails, nothing has happened.

const (
	kindSale    = 0
	kindAuction = 1
	kindOrder   = 2

	marketPage      = 12
	maxListings     = 15
	maxMarketPrice  = 1_000_000_000
	orderDays       = 7
	lastMinute      = 120 // a late bid keeps an auction open this many seconds
	listingFeeShare = 100 // 1% of the asking price, kept by the market
)

// Client requests (first byte of C_MARKET).
const (
	opBrowse  = 1 // view:u8 (0 for sale, 1 wanted, 2 mine), group:u8, search:str, sort:u8, page:u8
	opSell    = 2 // slot:u8, amount:u16, kind:u8 (0 or 1), price:i32, buyout:i32, hours:u8
	opBuy     = 3 // id:i32, amount:u16
	opBid     = 4 // id:i32, gold:i32
	opOrder   = 5 // obj:i16, amount:u16, price:i32 each
	opFill    = 6 // id:i32, amount:u16
	opCancel  = 7 // id:i32
	opBox     = 8
	opCollect = 9  // id:i32 (0 = everything)
	opPrice   = 10 // obj:i16, enchant:u8
)

// Server answers (first byte of S_MARKET).
const (
	ansList   = 1 // view:u8, page:u8, pages:u8, n:u8, n x listing (see writeListing)
	ansBox    = 2 // n:u8, n x (id:i32, obj:i16, enchant:u8, amount:i32, gold:i32, note:str)
	ansPrice  = 3 // obj:i16, enchant:u8, average:i32, deals:u8, cheapest:i32, wanted:i32
	ansResult = 4 // ok:u8, message:str
)

// openMarket loads every listing when the server starts.
func (w *World) openMarket(ctx context.Context) error {
	w.market = map[int64]*db.Listing{}
	if w.db == nil {
		return nil
	}
	all, err := w.db.LoadMarket(ctx)
	if err != nil {
		return fmt.Errorf("load market: %w", err)
	}
	for _, l := range all {
		w.market[l.ID] = l
		w.lastListing = max(w.lastListing, l.ID)
	}
	w.log.Info("market open", "listings", len(all))
	return nil
}

func (w *World) marketSay(p *Player, ok bool, msg string) {
	wr := proto.NewWriter(64)
	wr.WriteU8(ansResult)
	wr.WriteU8(b2u(ok))
	wr.WriteStr(msg)
	w.sendTo(p, proto.MsgSMarket, wr.Bytes())
}

// deal is one change to the market, made by p (nil when time does it). do fills
// in the change and may alter p's pack and gold; it returns what to tell p, or
// an error for a refusal. Either everything is saved or nothing has changed.
func (w *World) deal(p *Player, do func(ch *db.MarketChange) (string, error)) bool {
	var inv [db.InvSlots]*db.InventorySlot
	var gold int
	if p != nil {
		gold = p.Gold
		for i, s := range p.Inventory {
			if s != nil {
				c := *s
				inv[i] = &c
			}
		}
	}
	undo := func() {
		if p != nil {
			p.Inventory, p.Gold = inv, gold
		}
	}
	ch := &db.MarketChange{}
	msg, err := do(ch)
	if err != nil {
		undo()
		w.marketSay(p, false, err.Error())
		return false
	}
	var cd *db.CharData
	if p != nil {
		cd = w.saveData(p)
	}
	if err := w.db.SaveMarket(saveCtx(), cd, ch); err != nil {
		undo()
		w.log.Error("market deal not saved", "err", err)
		if p != nil {
			w.marketSay(p, false, "The market is closed for a moment. Nothing was changed.")
		}
		return false
	}
	for _, l := range ch.Put {
		w.market[l.ID] = l
	}
	for _, id := range ch.Remove {
		delete(w.market, id)
	}
	if p != nil {
		w.sendInventory(p)
		w.sendStats(p)
		w.marketSay(p, true, msg)
	}
	for _, b := range ch.Box {
		for _, o := range w.players {
			if int64(o.charDBID) == b.CharID && b.Note != "" {
				w.say(o, "Market: "+b.Note+" Collect it at any banker.")
			}
		}
	}
	return true
}

func refuse(format string, a ...any) (string, error) { return "", fmt.Errorf(format, a...) }

func (w *World) handleMarket(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	op, err := r.ReadU8()
	if err != nil || w.db == nil || w.market == nil {
		return
	}
	if p.activeTrade != nil {
		w.marketSay(p, false, "Finish your trade first.")
		return
	}
	if !w.atBank(p) {
		return
	}
	switch op {
	case opBrowse:
		w.marketBrowse(p, r)
	case opSell:
		w.marketSell(p, r)
	case opBuy:
		w.marketBuy(p, r)
	case opBid:
		w.marketBid(p, r)
	case opOrder:
		w.marketOrder(p, r)
	case opFill:
		w.marketFill(p, r)
	case opCancel:
		w.marketCancel(p, r)
	case opBox:
		w.sendBox(p)
	case opCollect:
		w.marketCollect(p, r)
	case opPrice:
		w.marketPrice(p, r)
	}
}

// ---------------------------------------------------------------------------
// Looking
// ---------------------------------------------------------------------------

// marketGroup sorts objects into the client's tabs: 1 weapons, 2 armour,
// 3 materials, 4 food, 5 tools, drawings and the rest.
func marketGroup(obj *gamedata.ObjectData) int {
	switch gearSlotOf(obj) {
	case slotWeapon:
		return 1
	case slotShield, slotHelmet, slotArmour:
		return 2
	}
	switch obj.ObjType {
	case objTypeOre, objTypeLog, objTypeGem, objTypeHerb, 29, 30, 33, 35, 54, 56, enchantMaterialObjType:
		return 3
	case objTypeRawFood, objTypePotion, 6:
		return 4
	}
	if obj.Index == steelObj {
		return 3
	}
	return 5
}

func (w *World) marketBrowse(p *Player, r *proto.Reader) {
	view, _ := r.ReadU8()
	group, _ := r.ReadU8()
	search, _ := r.ReadStr()
	order, _ := r.ReadU8()
	page8, err := r.ReadU8()
	if err != nil {
		return
	}
	search = strings.ToLower(strings.TrimSpace(search))
	now := time.Now().Unix()
	me := int64(p.charDBID)
	var found []*db.Listing
	for _, l := range w.market {
		obj := w.gameData.GetObject(l.ObjIndex)
		switch {
		case obj == nil || l.Expires <= now:
		case view == 2 && l.OwnerID != me && l.BidderID != me:
		case view == 0 && l.Kind == kindOrder, view == 1 && l.Kind != kindOrder:
		case group != 0 && marketGroup(obj) != int(group):
		case search != "" && !strings.Contains(strings.ToLower(w.itemName(l.ObjIndex, l.Enchant)), search):
		default:
			found = append(found, l)
		}
	}
	each := func(l *db.Listing) int {
		if l.Kind == kindAuction {
			return l.Price / l.Amount
		}
		return l.Price
	}
	sort.Slice(found, func(i, j int) bool {
		a, b := found[i], found[j]
		switch order {
		case 1:
			if a.Expires != b.Expires {
				return a.Expires < b.Expires
			}
		case 2:
			if a.ID != b.ID {
				return a.ID > b.ID
			}
		}
		if x, y := each(a), each(b); x != y {
			return (x < y) != (view == 1) // best offers first
		}
		return a.ID < b.ID
	})
	pages := imin(255, imax(1, (len(found)+marketPage-1)/marketPage))
	page := imin(int(page8), pages-1)
	found = found[page*marketPage:]
	found = found[:imin(marketPage, len(found))]
	wr := proto.NewWriter(512)
	wr.WriteU8(ansList)
	wr.WriteU8(view)
	wr.WriteU8(uint8(page))
	wr.WriteU8(uint8(pages))
	wr.WriteU8(uint8(len(found)))
	for _, l := range found {
		wr.WriteI32(int32(l.ID))
		wr.WriteU8(uint8(l.Kind))
		wr.WriteU8(b2u(l.OwnerID == me) + 2*b2u(l.BidderID == me)) // whose
		wr.WriteI16(int16(l.ObjIndex))
		wr.WriteU8(uint8(l.Enchant))
		wr.WriteI32(int32(l.Amount))
		wr.WriteI32(int32(l.Price))
		wr.WriteI32(int32(l.Buyout))
		wr.WriteU8(b2u(l.BidderID != 0))
		wr.WriteI32(int32(l.Expires - now))
		wr.WriteStr(l.Owner)
	}
	w.sendTo(p, proto.MsgSMarket, wr.Bytes())
}

func (w *World) marketPrice(p *Player, r *proto.Reader) {
	obj, _ := r.ReadI16()
	ench, err := r.ReadU8()
	if err != nil {
		return
	}
	avg, deals, err := w.db.PriceHistory(saveCtx(), int(obj), int(ench))
	if err != nil {
		w.log.Warn("price history", "err", err)
	}
	cheapest, wanted := 0, 0
	for _, l := range w.market {
		if l.ObjIndex != int(obj) {
			continue
		}
		if l.Kind == kindSale && l.Enchant == int(ench) && (cheapest == 0 || l.Price < cheapest) {
			cheapest = l.Price
		}
		if l.Kind == kindOrder {
			wanted = imax(wanted, l.Price)
		}
	}
	wr := proto.NewWriter(20)
	wr.WriteU8(ansPrice)
	wr.WriteI16(obj)
	wr.WriteU8(ench)
	wr.WriteI32(int32(avg))
	wr.WriteU8(uint8(deals))
	wr.WriteI32(int32(cheapest))
	wr.WriteI32(int32(wanted))
	w.sendTo(p, proto.MsgSMarket, wr.Bytes())
}

// ---------------------------------------------------------------------------
// Dealing
// ---------------------------------------------------------------------------

// marketTax is the market's share of a sale in thousandths: 5%, down to 2% for
// a master merchant.
func marketTax(p *Player) int { return 50 - imin(100, p.getSkillLevel(SkillMerchant))*3/10 }

func afterTax(gold, tax int) int { return gold - gold*tax/1000 }

func (w *World) listingsOf(p *Player) (n int) {
	for _, l := range w.market {
		if l.OwnerID == int64(p.charDBID) {
			n++
		}
	}
	return n
}

func (w *World) newListing(p *Player, kind int) *db.Listing {
	w.lastListing++
	return &db.Listing{ID: w.lastListing, Kind: kind, OwnerID: int64(p.charDBID), Owner: p.CharName, Tax: marketTax(p)}
}

func (w *World) marketSell(p *Player, r *proto.Reader) {
	slot, _ := r.ReadU8()
	amount16, _ := r.ReadU16()
	kind, _ := r.ReadU8()
	price32, _ := r.ReadI32()
	buyout32, _ := r.ReadI32()
	hours, err := r.ReadU8()
	if err != nil {
		return
	}
	amount, price, buyout := int(amount16), int(price32), int(buyout32)
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		if int(slot) >= len(p.Inventory) || p.Inventory[slot] == nil || kind > kindAuction || amount < 1 {
			return refuse("Choose something to sell.")
		}
		item := p.Inventory[slot]
		obj := w.gameData.GetObject(item.ObjIndex)
		total := price
		if kind == kindSale {
			total = price * amount
			buyout = 0
		}
		switch {
		case item.Equipped:
			return refuse("Take it off first.")
		case amount > item.Amount:
			return refuse("You do not have that many.")
		case obj == nil || obj.ObjType == objTypeCoins || !obj.Pickable:
			return refuse("That cannot be sold here.")
		case price < 1 || total > maxMarketPrice || buyout < 0 || buyout > maxMarketPrice:
			return refuse("That is not a sensible price.")
		case buyout != 0 && buyout < price:
			return refuse("The price to buy it now must be at least the first bid.")
		case w.listingsOf(p) >= maxListings:
			return refuse("You can have %d things on the market at a time.", maxListings)
		}
		fee := imax(1, total/listingFeeShare)
		if p.Gold < fee {
			return refuse("Listing it costs %d gold.", fee)
		}
		p.Gold -= fee
		l := w.newListing(p, int(kind))
		l.ObjIndex, l.Enchant, l.Amount, l.Price, l.Buyout = item.ObjIndex, item.Enchant, amount, price, buyout
		l.Expires = time.Now().Unix() + int64(clamp(int(hours), 1, 72))*3600
		if item.Amount -= amount; item.Amount <= 0 {
			p.Inventory[slot] = nil
		}
		ch.Put = append(ch.Put, l)
		return fmt.Sprintf("Listed. The fee was %d gold.", fee), nil
	})
}

// pay puts a seller's money, less tax, in their box.
func (w *World) pay(ch *db.MarketChange, l *db.Listing, amount, gold int) {
	got := afterTax(gold, l.Tax)
	ch.Box = append(ch.Box, db.BoxItem{CharID: l.OwnerID, Gold: got,
		Note: fmt.Sprintf("%s sold for %d gold (%d after tax).", w.pile(l.ObjIndex, l.Enchant, amount), gold, got)})
	ch.Sales = append(ch.Sales, db.Sale{ObjIndex: l.ObjIndex, Enchant: l.Enchant, Amount: amount, Price: gold / amount})
}

func (w *World) pile(obj, enchant, amount int) string {
	if amount == 1 {
		return w.itemName(obj, enchant)
	}
	return fmt.Sprintf("%d %s", amount, bare(w.itemName(obj, enchant)))
}

// deliver gives goods to the player making the deal, or to their box.
func (w *World) deliver(ch *db.MarketChange, p *Player, obj, enchant, amount int) string {
	if w.giveEnchantedItem(p, obj, amount, enchant) {
		return "You bought " + w.pile(obj, enchant, amount) + "."
	}
	ch.Box = append(ch.Box, db.BoxItem{CharID: int64(p.charDBID), ObjIndex: obj, Enchant: enchant, Amount: amount})
	return "You bought " + w.pile(obj, enchant, amount) + ". Your pack is full, so it waits in your box."
}

// without returns a listing with amount taken from it, or removes it.
func without(ch *db.MarketChange, l *db.Listing, amount int) {
	if amount >= l.Amount {
		ch.Remove = append(ch.Remove, l.ID)
		return
	}
	left := *l
	left.Amount -= amount
	ch.Put = append(ch.Put, &left)
}

func (w *World) open(id int32) *db.Listing {
	if l := w.market[int64(id)]; l != nil && l.Expires > time.Now().Unix() {
		return l
	}
	return nil
}

func refund(ch *db.MarketChange, l *db.Listing, note string) {
	if l.BidderID != 0 {
		ch.Box = append(ch.Box, db.BoxItem{CharID: l.BidderID, Gold: l.Price, Note: note})
	}
}

func (w *World) marketBuy(p *Player, r *proto.Reader) {
	id, _ := r.ReadI32()
	amount16, err := r.ReadU16()
	if err != nil {
		return
	}
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		l := w.open(id)
		if l == nil || l.Kind == kindOrder || (l.Kind == kindAuction && l.Buyout == 0) {
			return refuse("That is no longer for sale.")
		}
		if l.OwnerID == int64(p.charDBID) {
			return refuse("That is your own.")
		}
		amount, cost := l.Amount, l.Buyout
		if l.Kind == kindSale {
			amount = imin(int(amount16), l.Amount)
			if amount < 1 {
				return refuse("How many?")
			}
			cost = amount * l.Price
		}
		mine := l.BidderID == int64(p.charDBID)
		if mine {
			p.Gold += l.Price // your own bid counts towards it
		}
		if p.Gold < cost {
			return refuse("That costs %d gold; you have %d.", cost, p.Gold)
		}
		p.Gold -= cost
		if !mine {
			refund(ch, l, "You were outbid on "+w.pile(l.ObjIndex, l.Enchant, l.Amount)+". Your gold is back.")
		}
		without(ch, l, amount)
		w.pay(ch, l, amount, cost)
		return w.deliver(ch, p, l.ObjIndex, l.Enchant, amount), nil
	})
}

// nextBid is the least that beats what is on the table.
func nextBid(l *db.Listing) int {
	if l.BidderID == 0 {
		return l.Price
	}
	return l.Price + imax(1, l.Price/20)
}

func (w *World) marketBid(p *Player, r *proto.Reader) {
	id, _ := r.ReadI32()
	gold32, err := r.ReadI32()
	if err != nil {
		return
	}
	gold := int(gold32)
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		l := w.open(id)
		switch {
		case l == nil || l.Kind != kindAuction:
			return refuse("That auction is over.")
		case l.OwnerID == int64(p.charDBID):
			return refuse("That is your own.")
		case l.BidderID == int64(p.charDBID):
			return refuse("You already have the highest bid.")
		case gold < nextBid(l):
			return refuse("You must bid at least %d gold.", nextBid(l))
		case l.Buyout != 0 && gold >= l.Buyout:
			return refuse("Buy it now for %d gold instead.", l.Buyout)
		case gold > maxMarketPrice || p.Gold < gold:
			return refuse("You do not have that much gold.")
		}
		p.Gold -= gold
		refund(ch, l, "You were outbid on "+w.pile(l.ObjIndex, l.Enchant, l.Amount)+". Your gold is back.")
		b := *l
		b.Price, b.BidderID, b.Bidder = gold, int64(p.charDBID), p.CharName
		b.Expires = max(b.Expires, time.Now().Unix()+lastMinute)
		ch.Put = append(ch.Put, &b)
		return fmt.Sprintf("Your bid of %d gold is the highest.", gold), nil
	})
}

func (w *World) marketOrder(p *Player, r *proto.Reader) {
	obj16, _ := r.ReadI16()
	amount16, _ := r.ReadU16()
	price32, err := r.ReadI32()
	if err != nil {
		return
	}
	amount, price := int(amount16), int(price32)
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		obj := w.gameData.GetObject(int(obj16))
		switch {
		case obj == nil || !obj.Pickable || obj.ObjType == objTypeCoins || strings.HasPrefix(obj.Name, "("):
			return refuse("Nobody can sell you that.")
		case amount < 1 || price < 1 || amount*price > maxMarketPrice:
			return refuse("That is not a sensible offer.")
		case p.Gold < amount*price:
			return refuse("You need %d gold for that; you have %d.", amount*price, p.Gold)
		case w.listingsOf(p) >= maxListings:
			return refuse("You can have %d things on the market at a time.", maxListings)
		}
		p.Gold -= amount * price
		l := w.newListing(p, kindOrder)
		l.ObjIndex, l.Amount, l.Price = obj.Index, amount, price
		l.Expires = time.Now().Unix() + orderDays*86400
		ch.Put = append(ch.Put, l)
		return fmt.Sprintf("Your offer is up, and the market holds your %d gold.", amount*price), nil
	})
}

func (w *World) marketFill(p *Player, r *proto.Reader) {
	id, _ := r.ReadI32()
	amount16, err := r.ReadU16()
	if err != nil {
		return
	}
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		l := w.open(id)
		if l == nil || l.Kind != kindOrder {
			return refuse("That offer is gone.")
		}
		if l.OwnerID == int64(p.charDBID) {
			return refuse("That is your own.")
		}
		// Plain ones first, so nobody gives away a masterwork by accident.
		have := w.has(p, l.ObjIndex)
		amount := imin(imin(int(amount16), l.Amount), have)
		if amount < 1 {
			return refuse("You have no plain %s to sell.", bare(w.itemName(l.ObjIndex, 0)))
		}
		w.use(p, l.ObjIndex, amount)
		gold := amount * l.Price
		got := afterTax(gold, marketTax(p))
		p.Gold += got
		without(ch, l, amount)
		ch.Box = append(ch.Box, db.BoxItem{CharID: l.OwnerID, ObjIndex: l.ObjIndex, Amount: amount,
			Note: "You bought " + w.pile(l.ObjIndex, 0, amount) + "."})
		ch.Sales = append(ch.Sales, db.Sale{ObjIndex: l.ObjIndex, Amount: amount, Price: l.Price})
		return fmt.Sprintf("You sold %s for %d gold after tax.", w.pile(l.ObjIndex, 0, amount), got), nil
	})
}

func (w *World) marketCancel(p *Player, r *proto.Reader) {
	id, err := r.ReadI32()
	if err != nil {
		return
	}
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		l := w.open(id)
		if l == nil || l.OwnerID != int64(p.charDBID) {
			return refuse("That is no longer yours to take back.")
		}
		if l.BidderID != 0 {
			return refuse("Someone has already bid on it.")
		}
		ch.Remove = append(ch.Remove, l.ID)
		if l.Kind == kindOrder {
			p.Gold += l.Amount * l.Price
			return fmt.Sprintf("Offer withdrawn. You have your %d gold back.", l.Amount*l.Price), nil
		}
		if !w.giveEnchantedItem(p, l.ObjIndex, l.Amount, l.Enchant) {
			ch.Box = append(ch.Box, db.BoxItem{CharID: l.OwnerID, ObjIndex: l.ObjIndex, Enchant: l.Enchant, Amount: l.Amount})
			return "Taken off the market. Your pack is full, so it waits in your box.", nil
		}
		return "Taken off the market.", nil
	})
}

// ---------------------------------------------------------------------------
// The box
// ---------------------------------------------------------------------------

func (w *World) sendBox(p *Player) {
	items, err := w.db.LoadBox(saveCtx(), int64(p.charDBID))
	if err != nil {
		w.log.Error("load market box", "err", err)
		return
	}
	items = items[:imin(len(items), 100)]
	wr := proto.NewWriter(64 * (1 + len(items)))
	wr.WriteU8(ansBox)
	wr.WriteU8(uint8(len(items)))
	for _, b := range items {
		wr.WriteI32(int32(b.ID))
		wr.WriteI16(int16(b.ObjIndex))
		wr.WriteU8(uint8(b.Enchant))
		wr.WriteI32(int32(b.Amount))
		wr.WriteI32(int32(b.Gold))
		wr.WriteStr(b.Note)
	}
	w.sendTo(p, proto.MsgSMarket, wr.Bytes())
}

func (w *World) marketCollect(p *Player, r *proto.Reader) {
	id, err := r.ReadI32()
	if err != nil {
		return
	}
	items, err := w.db.LoadBox(saveCtx(), int64(p.charDBID))
	if err != nil {
		w.log.Error("load market box", "err", err)
		return
	}
	w.deal(p, func(ch *db.MarketChange) (string, error) {
		gold, things, left := 0, 0, 0
		for _, b := range items {
			if id != 0 && b.ID != int64(id) {
				continue
			}
			if b.ObjIndex != 0 && !w.giveEnchantedItem(p, b.ObjIndex, b.Amount, b.Enchant) {
				left++
				continue
			}
			p.Gold += b.Gold
			gold += b.Gold
			things += b.Amount
			ch.Taken = append(ch.Taken, b.ID)
		}
		switch {
		case len(ch.Taken) == 0 && left > 0:
			return refuse("Your pack is full.")
		case len(ch.Taken) == 0:
			return refuse("There is nothing to collect.")
		}
		msg := fmt.Sprintf("You collect %d gold and %d item(s).", gold, things)
		if left > 0 {
			msg += " The rest did not fit."
		}
		return msg, nil
	})
	w.sendBox(p)
}

// greetFromMarket tells someone who just arrived what is waiting.
func (w *World) greetFromMarket(p *Player) {
	if w.db == nil {
		return
	}
	if items, err := w.db.LoadBox(saveCtx(), int64(p.charDBID)); err == nil && len(items) > 0 {
		w.say(p, fmt.Sprintf("%d thing(s) wait for you at the market. Visit any banker to collect.", len(items)))
	}
}

// tickMarket closes what has run out, every 5 seconds.
func (w *World) tickMarket() {
	if w.db == nil || w.regenTicks%20 != 0 {
		return
	}
	now := time.Now().Unix()
	for _, l := range w.market {
		if l.Expires > now {
			continue
		}
		name := w.pile(l.ObjIndex, l.Enchant, l.Amount)
		w.deal(nil, func(ch *db.MarketChange) (string, error) {
			ch.Remove = append(ch.Remove, l.ID)
			switch {
			case l.Kind == kindAuction && l.BidderID != 0:
				ch.Box = append(ch.Box, db.BoxItem{CharID: l.BidderID, ObjIndex: l.ObjIndex, Enchant: l.Enchant, Amount: l.Amount,
					Note: "You won the auction for " + name + "."})
				w.pay(ch, l, l.Amount, l.Price)
			case l.Kind == kindOrder:
				ch.Box = append(ch.Box, db.BoxItem{CharID: l.OwnerID, Gold: l.Amount * l.Price, Note: "Your offer for " + name + " ran out."})
			default:
				ch.Box = append(ch.Box, db.BoxItem{CharID: l.OwnerID, ObjIndex: l.ObjIndex, Enchant: l.Enchant, Amount: l.Amount,
					Note: name + " did not sell."})
			}
			return "", nil
		})
	}
}
