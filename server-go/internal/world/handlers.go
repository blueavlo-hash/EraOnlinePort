package world

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// ---------------------------------------------------------------------------
// Combat
// ---------------------------------------------------------------------------

// ---------------------------------------------------------------------------
// Chat
// ---------------------------------------------------------------------------

func (w *World) handleChat(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	msg, err := r.ReadStr()
	if err != nil || len(msg) == 0 {
		return
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}

	// Slash commands.
	if strings.HasPrefix(msg, "/") {
		w.handleChatCommand(p, msg)
		return
	}

	// Drunk: mangle chat.
	if hasEffect(p, FXDrunk) {
		msg = drunkMangleText(msg)
	}

	w.sayAloud(p, msg)
}

// handleChatCommand processes "/" commands typed in chat.
func (w *World) handleChatCommand(p *Player, msg string) {
	parts := strings.SplitN(msg, " ", 2)
	cmd := strings.ToLower(parts[0])
	arg := ""
	if len(parts) > 1 {
		arg = strings.TrimSpace(parts[1])
	}

	switch cmd {
	case "/spectate":
		w.setSpectating(p, !p.Spectating)
	case "/sign":
		if arg == "" {
			w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("Usage: /sign <text>"))
			return
		}
		w.handlePlaceSign(p, func() []byte {
			wr := proto.NewWriter(4 + len(arg))
			wr.WriteStr(arg)
			return wr.Bytes()
		}())
	case "/f":
		w.factionSay(p, arg)
	case "/divorce":
		if p.MarriedTo == "" {
			w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("You are not married."))
			return
		}
		spouse := p.MarriedTo
		p.MarriedTo = ""
		// If spouse is online, clear their MarriedTo too.
		for _, other := range w.players {
			if other.CharName == spouse {
				other.MarriedTo = ""
				wr := proto.NewWriter(4)
				wr.WriteU8(2) // divorced
				wr.WriteStr("")
				w.sendTo(other, proto.MsgSMarryResult, wr.Bytes())
				w.sendTo(other, proto.MsgSServerMsg, buildServerMsg(fmt.Sprintf("%s divorced you.", p.CharName)))
				break
			}
		}
		wr := proto.NewWriter(4)
		wr.WriteU8(2) // divorced
		wr.WriteStr("")
		w.sendTo(p, proto.MsgSMarryResult, wr.Bytes())
		w.sendTo(p, proto.MsgSServerMsg, buildServerMsg(fmt.Sprintf("You are now divorced from %s.", spouse)))
	default:
		// Unknown command — echo back as normal chat so player isn't confused.
		w.sayAloud(p, msg)
	}
}

// earshot is how many tiles away normal speech is heard.
const earshot = 50

// sayAloud shows a line of speech to everyone who can hear it, under the name
// they see.
func (w *World) sayAloud(p *Player, msg string) {
	name := p.CharName
	switch {
	case p.Disguised:
		name = "???"
	case p.disguiseTicks > 0:
		name = "a peasant"
	}
	pkt := buildChat(p.InstanceID, proto.ChatNormal, msg, name)
	for _, o := range w.players {
		if near(o, p.MapID, p.X, p.Y, earshot) {
			w.sendTo(o, proto.MsgSChat, pkt)
		}
	}
}

// ---------------------------------------------------------------------------
// Inventory
// ---------------------------------------------------------------------------

func (w *World) handlePickup(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	itemID, err := r.ReadI16()
	if err != nil {
		return
	}
	gi, ok := w.groundItems[itemID]
	if !ok || gi.MapID != p.MapID || gi.bed != nil {
		return
	}
	dx := gi.X - p.X
	dy := gi.Y - p.Y
	if dx*dx+dy*dy > 8 {
		w.say(p, "That is too far away.")
		return
	}

	if gi.pack != nil {
		w.pickPack(p, gi)
		return
	}
	if obj := w.gameData.GetObject(gi.ObjIndex); obj != nil && obj.ObjType == objTypeCoins {
		p.Gold += gi.Amount
		w.say(p, fmt.Sprintf("You pick up %d gold.", gi.Amount))
		w.sendStats(p)
	} else if !w.giveEnchantedItem(p, gi.ObjIndex, gi.Amount, gi.Enchant) {
		w.say(p, "Inventory full.")
		return
	}
	if obj := w.gameData.GetObject(gi.ObjIndex); obj != nil && obj.ObjType != objTypeCoins {
		if gi.Amount > 1 {
			w.say(p, fmt.Sprintf("You pick up %d %s.", gi.Amount, obj.Name))
		} else {
			w.say(p, "You pick up "+obj.Name+".")
		}
	}
	w.removeGroundItem(itemID)
	w.sendInventory(p)
	w.refreshGatherQuests(p)
}

func (w *World) handleDrop(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	slot, err := r.ReadU8()
	if err != nil {
		return
	}
	amount16, err := r.ReadU16()
	if err != nil || amount16 == 0 || int(slot) >= len(p.Inventory) || p.Inventory[slot] == nil {
		return
	}
	inv := p.Inventory[slot]
	if inv.Equipped {
		w.say(p, "Take it off first.")
		return
	}
	amount := imin(int(amount16), inv.Amount)
	if inv.Amount -= amount; inv.Amount <= 0 {
		p.Inventory[slot] = nil
	}
	w.sendInventory(p)
	w.dropItem(p.MapID, p.X, p.Y, inv.ObjIndex, amount, inv.Enchant)
}

// foodRestore defines hunger and thirst restoration per item index.
// Matches original EO3 FOOD_RESTORE table.
var foodRestore = map[int][2]int{ // [hunger, thirst]
	6:   {15, 0},  // Apple
	19:  {0, 25},  // Snake Wine
	20:  {0, 20},  // Cyclop Blood Ale
	21:  {5, 30},  // Grape Juice
	22:  {0, 35},  // Water Flask
	29:  {40, 15}, // Bowl of Stew
	95:  {25, 0},  // Bread
	99:  {20, 0},  // Carrots
	117: {0, 0},   // Meat (raw — no nutrition, poisons you)
	135: {0, 0},   // 1kg fish (raw — no nutrition, poisons you)
	156: {30, 0},  // Roasted meat
	220: {20, 10}, // Rations of Shimmer
	307: {30, 5},  // Roasted fish
	308: {0, 0},   // 2kg fish (raw — no nutrition, poisons you)
	309: {0, 0},   // 3kg fish (raw — no nutrition, poisons you)
	310: {0, 0},   // 4kg fish (raw — no nutrition, poisons you)
	311: {0, 0},   // 5kg fish (raw — no nutrition, poisons you)
	312: {0, 0},   // 6kg fish (raw — no nutrition, poisons you)
	313: {0, 0},   // 7kg fish (raw — no nutrition, poisons you)
	314: {0, 0},   // 8kg fish (raw — no nutrition, poisons you)
	315: {0, 0},   // 9kg fish (raw — no nutrition, poisons you)
	316: {0, 0},   // 10kg fish (raw — no nutrition, poisons you)
	317: {0, 0},   // 20kg fish (raw — no nutrition, poisons you)
}

// goldSackObjIndex is the test-merchant item that gives 1000 gold on use.
const goldSackObjIndex = 326

func (w *World) handleUseItem(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	slot8, err := r.ReadU8()
	slot := int(slot8)
	if err != nil || slot >= len(p.Inventory) || p.Inventory[slot] == nil {
		return
	}
	objIndex := p.Inventory[slot].ObjIndex
	obj := w.gameData.GetObject(objIndex)
	if obj == nil {
		return
	}
	switch {
	case w.craftOfDrawing(obj) != nil:
		w.learnDrawing(p, obj)
		w.sendInventory(p)
	case objIndex == goldSackObjIndex:
		p.takeFromSlot(slot)
		p.Gold += 1000
		w.sendInventory(p)
		w.sendStats(p)
		w.say(p, "You received 1000 gold!")
	case obj.ObjType == objTypeCoins:
		p.Gold += p.Inventory[slot].Amount
		p.Inventory[slot] = nil
		w.sendInventory(p)
		w.sendStats(p)
	case obj.ObjType == objTypeBandage:
		w.useBandage(p, p.X, p.Y)
	case obj.ObjType == objTypeScroll && obj.SpellID > 0:
		w.readScroll(p, slot, obj)
	case obj.Pet != 0:
		w.useLead(p, slot, obj)
	case obj.Potion != "":
		w.drink(p, slot, obj)
	default:
		w.consume(p, slot, obj)
	}
}

// consume eats or drinks something, if it can be.
func (w *World) consume(p *Player, slot int, obj *gamedata.ObjectData) {
	restore, isFood := foodRestore[obj.Index]
	if !isFood && obj.Food <= 0 && obj.HealHP <= 0 && obj.Meal == 0 {
		return
	}
	if p.InCombat {
		if left := time.Until(p.foodReady); left > 0 {
			w.say(p, fmt.Sprintf("You are still chewing. Wait %d more seconds.", int(left/time.Second)+1))
			return
		}
		p.foodReady = time.Now().Add(foodWait)
	}
	p.takeFromSlot(slot)
	name := strings.ToLower(obj.Name)
	for _, drink := range []string{" ale", "beer", "wine", "brew", "spirits", "mead"} {
		if strings.Contains(name, drink) {
			w.applyEffect(p, FXDrunk, 60, 0, 0)
			w.say(p, "You feel a bit woozy... *hic*")
			break
		}
	}
	w.heal(p, imax(0, obj.Food)+imax(0, obj.HealHP))
	if obj.Meal > 0 {
		w.feed(p, obj.Meal)
	}
	p.Hunger = fmin(100, p.Hunger+float64(restore[0]))
	p.Thirst = fmin(100, p.Thirst+float64(restore[1]))
	w.sendInventory(p)
	w.sendVitals(p)
	w.sendHealth(p)
	if obj.ObjType == objTypeRawFood {
		w.applyPoison(p, 1, 0)
		w.say(p, "You feel sick from eating raw food!")
	}
}

// ---------------------------------------------------------------------------
// Enchanting
// ---------------------------------------------------------------------------

// enchantMaterialObjType is the obj_type value for enchanting reagents.
const enchantMaterialObjType = 9

// enchantLevel defines one tier of the enchanting system (Gap 15).
type enchantLevelDef struct {
	Materials   int     // materials consumed per attempt
	SuccessRate float64 // probability of success (0.0–1.0)
	BreakChance float64 // probability the item is destroyed on failure
}

// enchantLevels defines the 4 enchant tiers (index 0 = upgrading to +1, etc.).
// Gap 15: Level 1: 2 mats 90% / 0% break; Level 2: 5 mats 70% / 5%; Level 3: 10 mats 45% / 15%; Level 4: 20 mats 20% / 35%.
var enchantLevels = [4]enchantLevelDef{
	{Materials: 2, SuccessRate: 0.90, BreakChance: 0.00},  // +1
	{Materials: 5, SuccessRate: 0.70, BreakChance: 0.05},  // +2
	{Materials: 10, SuccessRate: 0.45, BreakChance: 0.15}, // +3
	{Materials: 20, SuccessRate: 0.20, BreakChance: 0.35}, // +4
}

func (w *World) handleEnchant(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	itemSlot, err := r.ReadU8()
	if err != nil {
		return
	}
	matSlot, err := r.ReadU8()
	if err != nil {
		return
	}
	if int(itemSlot) >= len(p.Inventory) || int(matSlot) >= db.BagSlots {
		return
	}
	item := p.Inventory[itemSlot]
	mat := p.Inventory[matSlot]
	if item == nil || mat == nil {
		w.sendEnchantResult(p, false, 0, "Invalid slot.")
		return
	}
	if itemSlot == matSlot {
		w.sendEnchantResult(p, false, 0, "Cannot enchant with itself.")
		return
	}

	// Validate item is a weapon or armor.
	itemObj := w.gameData.GetObject(item.ObjIndex)
	if gearSlotOf(itemObj) == slotNone || item.Amount != 1 {
		w.sendEnchantResult(p, false, 0, "That item cannot be enchanted.")
		return
	}

	// Validate material.
	matObj := w.gameData.GetObject(mat.ObjIndex)
	if matObj == nil || matObj.ObjType != enchantMaterialObjType {
		w.sendEnchantResult(p, false, 0, "Invalid enchanting material.")
		return
	}

	// Cap enchant level at 4 (Gap 15: only 4 levels).
	plus := plusOf(item.Enchant)
	if plus >= 4 {
		w.sendEnchantResult(p, false, plus, "This item is already at maximum enchantment (+4).")
		return
	}

	// Get the tier definition for the NEXT enchant level.
	tier := enchantLevels[plus] // item.Enchant is 0-based: enchant 0 → try for +1 = index 0

	// Check material count.
	if mat.Amount < tier.Materials {
		w.sendEnchantResult(p, false, plus,
			fmt.Sprintf("You need %d materials to attempt this enchantment (you have %d).", tier.Materials, mat.Amount))
		return
	}

	// Consume materials.
	mat.Amount -= tier.Materials
	if mat.Amount <= 0 {
		p.Inventory[matSlot] = nil
	}

	roll := randSource.Float64()
	if roll < tier.SuccessRate {
		// Success.
		item.Enchant++
		plus++
		w.sendEnchantResult(p, true, plus, fmt.Sprintf("+%d enchantment applied!", plus))
		// Track achievement for reaching +3.
		if plus >= 3 {
			w.checkAchievementsNew(p, "enchant_3_achieved", 1)
		}
	} else if tier.BreakChance > 0 && (roll-tier.SuccessRate)/(1.0-tier.SuccessRate) < tier.BreakChance {
		// Item destroyed on failure.
		p.Inventory[itemSlot] = nil
		w.refreshGear(p)
		w.showLooks(p)
		w.sendEnchantResult(p, false, 0, "Enchantment failed! The item was destroyed!")
	} else {
		// Failure, item preserved.
		w.sendEnchantResult(p, false, plus, "Enchantment failed! The materials were consumed.")
	}
	w.sendTo(p, proto.MsgSInventory, p.BuildInventory())
}

func (w *World) sendEnchantResult(p *Player, success bool, newLevel int, msg string) {
	wr := proto.NewWriter(32)
	if success {
		wr.WriteU8(1)
	} else {
		wr.WriteU8(0)
	}
	wr.WriteU8(uint8(newLevel))
	wr.WriteStr(msg)
	w.sendTo(p, proto.MsgSEnchantResult, wr.Bytes())
}

// ---------------------------------------------------------------------------
// Leaderboard
// ---------------------------------------------------------------------------

func (w *World) handleLeaderboardReq(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	lbType, _ := r.ReadU8() // 0=level, 1=gold (future expansion)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	entries, err := w.db.GetLeaderboard(ctx, 10)
	if err != nil {
		w.log.Warn("leaderboard query failed", "err", err)
		return
	}

	wr := proto.NewWriter(4 + len(entries)*32)
	wr.WriteU8(lbType)
	wr.WriteU8(uint8(len(entries)))
	for _, e := range entries {
		wr.WriteStr(e.Name)
		wr.WriteI32(int32(e.Score))
	}
	w.sendTo(p, proto.MsgSLeaderboardData, wr.Bytes())
}

// ---------------------------------------------------------------------------
// Hotbar
// ---------------------------------------------------------------------------

func (w *World) handleSaveHotbar(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	count, err := r.ReadU8()
	if err != nil {
		return
	}
	if int(count) > 10 {
		count = 10
	}

	var slots []db.HotbarSlot
	for i := 0; i < int(count); i++ {
		slot, err := r.ReadU8()
		if err != nil {
			break
		}
		itype, err := r.ReadU8()
		if err != nil {
			break
		}
		id, err := r.ReadU16()
		if err != nil {
			break
		}
		slots = append(slots, db.HotbarSlot{
			Slot:     int(slot),
			ItemType: int(itype),
			ItemID:   int(id),
		})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := w.db.SaveHotbar(ctx, p.charDBID, slots); err != nil {
		w.log.Warn("failed to save hotbar", "char", p.CharName, "err", err)
	}

	w.sendHotbar(p, slots) // so the client stays in step
}

func (w *World) sendHotbar(p *Player, slots []db.HotbarSlot) {
	wr := proto.NewWriter(4 + len(slots)*4)
	wr.WriteU8(uint8(len(slots)))
	for _, s := range slots {
		wr.WriteU8(uint8(s.Slot))
		wr.WriteU8(uint8(s.ItemType))
		wr.WriteU16(uint16(s.ItemID))
	}
	w.sendTo(p, proto.MsgSHotbar, wr.Bytes())
}

// ---------------------------------------------------------------------------
// Penance (faction reputation)
// ---------------------------------------------------------------------------

// Gap 17: Penance costs a flat 500 gold and grants +75 reputation.
const (
	penanceFlatCost = 500
	penanceRepGain  = 75
)

func (w *World) handlePenance(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	faction, err := r.ReadStr()
	if err != nil || faction == "" {
		return
	}
	faction = strings.TrimSpace(faction)

	rep, ok := p.Reputation[faction]
	if !ok || rep >= 0 {
		w.sendTo(p, proto.MsgSRepRefused, buildServerMsg(faction))
		w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("You have no debt with the "+faction+"."))
		return
	}

	// Gap 17: flat 500 gold cost.
	if p.Gold < penanceFlatCost {
		w.sendTo(p, proto.MsgSServerMsg, buildServerMsg(
			fmt.Sprintf("Penance costs %d gold (you have %d).", penanceFlatCost, p.Gold)))
		return
	}

	p.Gold -= penanceFlatCost
	// Gap 17: +75 reputation.
	p.Reputation[faction] += penanceRepGain
	if p.Reputation[faction] > 100 {
		p.Reputation[faction] = 100
	}

	w.sendStats(p)
	w.sendTo(p, proto.MsgSServerMsg, buildServerMsg(
		fmt.Sprintf("Your sins with %s have been forgiven. (+%d reputation)", faction, penanceRepGain)))
}
