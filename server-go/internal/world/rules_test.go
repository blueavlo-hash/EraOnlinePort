package world

import (
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

var shipped *gamedata.GameData

// realWorld is an empty open field using the shipped items, spells and
// abilities. Map 20 is a field where players may fight; 21 is a safe one.
func realWorld(t *testing.T) *World {
	t.Helper()
	if shipped == nil {
		gd, err := gamedata.Load("../../../EraOnline/data")
		if err != nil {
			t.Fatal(err)
		}
		shipped = gd
	}
	gd := *shipped
	gd.World = nil
	gd.Maps = map[int]*gamedata.MapData{
		20: {ID: 20, Name: "Field", Tiles: grass(nil)},
		21: {ID: 21, Name: "Town", PKFree: true, Tiles: grass(nil)},
	}
	return New(Config{TickRateMS: 250, CombatTickMS: 4000, SpawnMap: 21, SpawnX: 50, SpawnY: 50},
		nil, &gd, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func hero(w *World, id int32, class, mapID, x, y int) *Player {
	p := &Player{sendKey: make([]byte, 16)}
	p.FromCharData(&db.CharData{Name: "P" + itoa(int(id)), MapID: mapID, PosX: x, PosY: y, ClassID: class, HP: 100, MaxHP: 100,
		MP: 500, MaxMP: 500, Stamina: 1000, MaxStamina: 1000, Level: 1, BodyIndex: 1}, uint64(id), id, make(chan []byte, 4096))
	p.grantBasics()
	w.players[id] = p
	w.refreshGear(p)
	w.showMove(p)
	w.sendMapContents(p)
	drain(p)
	return p
}

func monster(w *World, mapID, x, y, hp int) *NPC {
	return w.addNPC(&gamedata.NPCData{Index: 502, Name: "a skeleton", MinHP: hp, MaxHP: hp, MinDmg: 5, MaxDmg: 5, Hostile: true,
		Attackable: true, ExpReward: 10, Level: 1}, mapID, x, y)
}

func attack(w *World, p *Player, target int32, ability int) {
	p.CombatCooldown = 0
	p.abilityReady = map[int]time.Time{}
	wr := proto.NewWriter(5)
	wr.WriteI32(target)
	wr.WriteU8(uint8(ability))
	w.handleAttack(p, wr.Bytes())
}

func give(t *testing.T, w *World, p *Player, obj, n int) int {
	t.Helper()
	if !w.giveItem(p, obj, n) {
		t.Fatalf("no room for %d x %d", n, obj)
	}
	for i := len(p.Inventory) - 1; i >= 0; i-- {
		if p.Inventory[i] != nil && p.Inventory[i].ObjIndex == obj {
			return i
		}
	}
	return -1
}

func ticks(w *World, n int) {
	for i := 0; i < n; i++ {
		w.tick(0)
	}
}

func said(pkts []packet, text string) bool {
	for _, p := range pkts {
		if p.typ == proto.MsgSServerMsg && strings.Contains(string(p.payload), text) {
			return true
		}
	}
	return false
}

func objOf(t *testing.T, w *World, ok func(*gamedata.ObjectData) bool) *gamedata.ObjectData {
	t.Helper()
	var best *gamedata.ObjectData
	for _, o := range w.gameData.Objects {
		if ok(o) && (best == nil || o.Index < best.Index) {
			best = o
		}
	}
	if best == nil {
		t.Fatal("no such object")
	}
	return best
}

// ---------------------------------------------------------------- gear

func TestEquipSwapSplitAndRefuse(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	a, b := give(t, w, p, 33, 1), give(t, w, p, 32, 1)
	w.handleEquip(p, []byte{uint8(a)})
	w.handleEquip(p, []byte{uint8(b)})
	if p.Inventory[a].Equipped || !p.Inventory[b].Equipped || p.WeaponSlot != 32 {
		t.Fatal("swapping weapons left both or neither equipped")
	}
	if p.weaponAnim != w.gameData.GetObject(32).WeaponAnim {
		t.Fatal("weapon not visible")
	}
	arrows := objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == objTypeArrow })
	i := give(t, w, p, arrows.Index, 5)
	drain(p)
	w.handleEquip(p, []byte{uint8(i)})
	if p.Inventory[i].Equipped || count(drain(p), proto.MsgSInventory) != 1 {
		t.Fatal("arrows must be refused and the inventory resent")
	}
	// A pile saved by an older server.
	p.Inventory[10] = &db.InventorySlot{Slot: 10, ObjIndex: 33, Amount: 3}
	w.handleEquip(p, []byte{10})
	if p.Inventory[10].Amount != 1 || !p.Inventory[10].Equipped || p.countItem(33) != 3 {
		t.Fatalf("pile not split: %+v, %d loose", p.Inventory[10], p.countItem(33))
	}
	// Two items flagged as worn in one place.
	p.Inventory[b].Equipped = true
	w.refreshGear(p)
	if p.Inventory[b].Equipped == p.Inventory[10].Equipped {
		t.Fatal("two weapons still worn")
	}
	w.handleUnequip(p, []byte{10})
	w.handleUnequip(p, []byte{uint8(b)})
	if p.WeaponSlot != 0 || p.weaponAnim != 0 {
		t.Fatal("still armed")
	}
}

func TestEveryGearItemHasOnePlace(t *testing.T) {
	w := realWorld(t)
	n := map[gearSlot]int{}
	for _, o := range w.gameData.Objects {
		n[gearSlotOf(o)]++
	}
	for _, s := range []gearSlot{slotWeapon, slotShield, slotHelmet, slotArmour} {
		if n[s] < 5 {
			t.Errorf("slot %d has only %d items", s, n[s])
		}
	}
}

func TestGearChangesDamage(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level = 50
	bare, d0 := w.attackOf(p), w.defenceOf(p)
	w.handleEquip(p, []byte{uint8(give(t, w, p, 72, 1))})
	i := give(t, w, p, 59, 1)
	w.handleEquip(p, []byte{uint8(i)})
	armed, d1 := w.attackOf(p), w.defenceOf(p)
	if armed.max <= bare.max || d1.def <= d0.def {
		t.Fatalf("attack %v -> %v, defence %v -> %v", bare, armed, d0, d1)
	}
	p.Inventory[i].Enchant = 4
	if w.defenceOf(p).def != d1.def+4 {
		t.Fatal("enchantment ignored")
	}
}

// ---------------------------------------------------------------- combat

func TestAbilities(t *testing.T) {
	w := realWorld(t)
	for id, ab := range w.gameData.Abilities {
		p := hero(w, 1, ClassWarrior, 20, 50, 50)
		foe := monster(w, 20, 50, 51, 100000)
		drain(p)
		if id != basicAttackID && id != aimedShotID {
			attack(w, p, foe.InstanceID, id)
			if foe.HP != foe.MaxHP {
				t.Fatalf("%s used without learning it", ab.Name)
			}
		}
		if !p.knowsAbility(id) {
			p.Abilities = append(p.Abilities, id)
		}
		if ab.ReqSkillID == SkillArchery {
			attack(w, p, foe.InstanceID, id)
			if foe.HP != foe.MaxHP {
				t.Fatalf("%s used without a bow", ab.Name)
			}
			bow := objOf(t, w, func(o *gamedata.ObjectData) bool { return gearSlotOf(o) == slotWeapon && o.Category == "Archery" })
			arrows := objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == objTypeArrow })
			p.Level = 50
			w.handleEquip(p, []byte{uint8(give(t, w, p, bow.Index, 1))})
			give(t, w, p, arrows.Index, 200)
		}
		sta := p.Stamina
		for i := 0; i < 40; i++ {
			p.Stamina = p.MaxStamina
			sta = p.Stamina
			attack(w, p, foe.InstanceID, id)
			if p.Stamina != sta-ab.StaCost {
				t.Fatalf("%s cost %d stamina, want %d", ab.Name, sta-p.Stamina, ab.StaCost)
			}
		}
		if foe.HP == foe.MaxHP {
			t.Fatalf("%s never hurt anything", ab.Name)
		}
		want := map[string]int{"bleed": FXBleed, "root": FXRoot, "stagger": FXStun}[ab.Effect]
		if want != 0 && !foe.Effects.has(want) {
			t.Fatalf("%s left no effect", ab.Name)
		}
		// On cooldown now.
		if ab.Cooldown > 0 {
			hp := foe.HP
			p.CombatCooldown = 0
			wr := proto.NewWriter(5)
			wr.WriteI32(foe.InstanceID)
			wr.WriteU8(uint8(id))
			w.handleAttack(p, wr.Bytes())
			if foe.HP != hp {
				t.Fatalf("%s ignored its cooldown", ab.Name)
			}
		}
		w.removeNPC(foe)
		w.handleLeaveTest(p)
	}
}

func (w *World) handleLeaveTest(p *Player) {
	w.hideEntity(p.InstanceID)
	delete(w.players, p.InstanceID)
}

func TestPvPRules(t *testing.T) {
	w := realWorld(t)
	a, b := hero(w, 1, ClassWarrior, 21, 50, 50), hero(w, 2, ClassWarrior, 21, 50, 51)
	for i := 0; i < 20; i++ {
		attack(w, a, 2, 0)
	}
	if b.HP != 100 {
		t.Fatal("attacked in a safe zone")
	}
	w.relocate(a, 20, 50, 50)
	w.relocate(b, 20, 50, 51)
	b.HP, b.MaxHP, b.Bounty, b.Gold = 100000, 100000, 0, 70
	for i := 0; i < 20; i++ {
		attack(w, a, 2, 0)
	}
	if b.HP == b.MaxHP || a.criminalTicks == 0 || b.criminalTicks != 0 {
		t.Fatal("attacking an innocent must hurt them and make only the attacker a criminal")
	}
	a.HP, a.MaxHP = 100000, 100000
	for i := 0; i < 20; i++ {
		attack(w, b, 1, 0)
	}
	if b.criminalTicks != 0 {
		t.Fatal("defending yourself is not a crime")
	}
	// Killing the criminal is free; killing the innocent earns a bounty.
	a.HP = 1
	for i := 0; i < 50 && a.MapID == 20; i++ {
		attack(w, b, 1, 0)
	}
	if a.MapID != 21 || a.HP != a.MaxHP || b.Bounty != 0 || b.Karma != 0 {
		t.Fatalf("map %d hp %d bounty %d karma %d", a.MapID, a.HP, b.Bounty, b.Karma)
	}
	w.relocate(a, 20, 50, 50)
	b.HP = 1
	for i := 0; i < 50 && b.MapID == 20; i++ {
		attack(w, a, 2, 0)
	}
	if b.MapID != 21 || a.Bounty != 200 || a.Karma != KarmaPvPKillCost || b.Gold >= 70 {
		t.Fatalf("map %d bounty %d karma %d gold %d", b.MapID, a.Bounty, a.Karma, b.Gold)
	}
	found := false
	for _, gi := range w.groundItems {
		found = found || (gi.ObjIndex == goldObjIndex && gi.Amount >= 70)
	}
	if !found {
		t.Fatal("gold not dropped")
	}
}

func TestDuelInSafeZoneEndsWithoutDeath(t *testing.T) {
	w := realWorld(t)
	a, b := hero(w, 1, ClassWarrior, 21, 50, 50), hero(w, 2, ClassWarrior, 21, 50, 51)
	w.pendingDuels[1] = 2
	w.handleDuelRespond(b, []byte{1})
	if !a.InDuel || !b.InDuel {
		t.Fatal("no duel")
	}
	b.HP = 1
	for i := 0; i < 50 && b.InDuel; i++ {
		attack(w, a, 2, 0)
	}
	if a.InDuel || b.InDuel || b.HP != 25 || b.X != 50 || b.Y != 51 || a.criminalTicks != 0 {
		t.Fatalf("duel %v %v hp %d at %d,%d criminal %d", a.InDuel, b.InDuel, b.HP, b.X, b.Y, a.criminalTicks)
	}
}

func TestCombatLingersAndFlee(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	foe := monster(w, 20, 50, 51, 100000)
	attack(w, p, foe.InstanceID, 0)
	foe.Def.Hostile = false
	foe.Target = 0
	ticks(w, 20)
	if !p.InCombat {
		t.Fatal("combat ended between swings")
	}
	foe.Target = 0
	ticks(w, 20)
	if p.InCombat {
		t.Fatal("combat never ends")
	}
	attack(w, p, foe.InstanceID, 0)
	foe.Target = 1
	for i := 0; i < 200 && p.InCombat; i++ {
		p.fleeTicks = 0
		w.handleFlee(p)
	}
	if p.InCombat || foe.Target != 0 {
		t.Fatal("fleeing does not work")
	}
}

func TestMonsterChasesAroundWallsAndGoesHome(t *testing.T) {
	w := realWorld(t)
	m := w.gameData.GetMap(20)
	for x := 46; x <= 54; x++ {
		m.Tiles.Set(gamedata.Pos{X: x, Y: 52}, gamedata.MapTile{Blocked: true})
	}
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.HP, p.MaxHP = 100000, 100000
	foe := monster(w, 20, 50, 54, 100)
	other := monster(w, 20, 51, 54, 100)
	hurt := false
	for i := 0; i < 400 && !hurt; i++ {
		ticks(w, 1)
		if foe.X == other.X && foe.Y == other.Y {
			t.Fatal("monsters share a tile")
		}
		hurt = p.HP < p.MaxHP
	}
	if !hurt {
		t.Fatalf("monster stuck at %d,%d", foe.X, foe.Y)
	}
	w.relocate(p, 21, 50, 50)
	ticks(w, 200)
	if d := dist(foe.X, foe.Y, foe.SpawnX, foe.SpawnY); d > npcRoamRange {
		t.Fatalf("monster stayed %d tiles from home", d)
	}
}

func TestLeavingMeleeCostsAHit(t *testing.T) {
	w := realWorld(t)
	hits := 0
	for i := 0; i < 40; i++ {
		p := hero(w, 1, ClassWarrior, 20, 50, 50)
		foe := monster(w, 20, 50, 51, 100)
		foe.Target = 1
		w.enterCombat(p, foe.InstanceID)
		w.tryMove(p, 1)
		if p.Y != 49 {
			t.Fatal("step refused")
		}
		if p.HP < p.MaxHP {
			hits++
		}
		w.removeNPC(foe)
		w.handleLeaveTest(p)
	}
	if hits < 20 {
		t.Fatalf("only %d of 40 were hit", hits)
	}
}

func TestGuardsHuntCriminalsOnly(t *testing.T) {
	w := realWorld(t)
	a, b := hero(w, 1, ClassWarrior, 20, 50, 50), hero(w, 2, ClassWarrior, 20, 50, 52)
	g := w.addNPC(&gamedata.NPCData{Name: "a guard", NPCType: npcTypeGuard, MinHP: 100, MaxHP: 100, MinDmg: 10, MaxDmg: 20}, 20, 50, 51)
	ticks(w, 30)
	if g.Target != 0 {
		t.Fatal("guard attacked an innocent")
	}
	w.markCriminal(b, criminalTicks)
	ticks(w, 2)
	if g.Target != 2 {
		t.Fatal("guard ignored a criminal")
	}
	_ = a
}

func TestStarvationKills(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.HP, p.Hunger = 3, 0
	ticks(w, 90)
	if p.MapID != 21 || p.HP != p.MaxHP || p.Hunger < 49 {
		t.Fatalf("map %d hp %d hunger %v", p.MapID, p.HP, p.Hunger)
	}
}

func TestBossesAndInvasionsUseMonsters(t *testing.T) {
	w := realWorld(t)
	w.gameData.Maps, w.gameData.World = shipped.Maps, shipped.World
	for _, bd := range bossDefs {
		w.trySpawnBoss(bd)
		npc := w.npcs[w.bossInstances[bd.MapID]]
		if npc == nil || !npc.Def.Hostile || npc.HP != bd.HP || !w.isTileWalkable(npc.MapID, npc.X, npc.Y) {
			t.Fatalf("bad boss on map %d: %+v", bd.MapID, npc)
		}
		w.npcDied(nil, npc)
		if w.bossInstances[bd.MapID] != 0 || w.npcs[npc.InstanceID] != nil {
			t.Fatal("boss not cleared")
		}
	}
	for i := 0; i < 5; i++ {
		w.startWorldEvent()
		if len(w.worldEventNPCs) != 4 {
			t.Fatalf("%d invaders", len(w.worldEventNPCs))
		}
		for w.worldEventActive {
			npc := w.npcs[w.worldEventNPCs[0]]
			if !npc.Def.Hostile {
				t.Fatalf("%s is no invader", npc.Def.Name)
			}
			w.npcDied(nil, npc)
		}
	}
	if len(w.npcAt) != 0 {
		t.Fatalf("%d tiles still occupied", len(w.npcAt))
	}
}

// ---------------------------------------------------------------- view

func TestViewRange(t *testing.T) {
	w := realWorld(t)
	a := hero(w, 1, ClassWarrior, 20, 10, 50)
	b := hero(w, 2, ClassWarrior, 20, 60, 50)
	if a.seen[2] {
		t.Fatal("sees across the map")
	}
	for i := 0; i < 30; i++ {
		w.tryMove(b, 4)
	}
	pk := drain(a)
	if count(pk, proto.MsgSSetChar) != 1 || count(pk, proto.MsgSMoveChar) != b2i(a.seen[2])*(viewRange-20) {
		t.Fatalf("set %d move %d", count(pk, proto.MsgSSetChar), count(pk, proto.MsgSMoveChar))
	}
	b.hidden = true
	w.showMove(b)
	if count(drain(a), proto.MsgSRemoveChar) != 1 {
		t.Fatal("hidden player still shown")
	}
	w.reveal(b)
	if count(drain(a), proto.MsgSSetChar) != 1 {
		t.Fatal("revealed player not shown")
	}
	for i := 0; i < 15; i++ {
		w.tryMove(b, 2)
	}
	if count(drain(a), proto.MsgSRemoveChar) != 1 || a.seen[2] {
		t.Fatal("distant player not removed")
	}
}

func b2i(b bool) int { return int(b2u(b)) }

// ---------------------------------------------------------------- trade, bank, shop, items

func trade(w *World, a, b *Player) {
	w.pendingTrades[b.InstanceID] = a.InstanceID
	w.handleTradeRespond(b, []byte{1})
}

func total(w *World, obj int, ps ...*Player) (n int) {
	for _, p := range ps {
		for _, s := range append(p.Inventory[:], p.BankItems[:]...) {
			if s != nil && s.ObjIndex == obj {
				n += s.Amount
			}
		}
	}
	for _, gi := range w.groundItems {
		if gi.ObjIndex == obj {
			n += gi.Amount
		}
	}
	return n
}

func TestTradeCannotDuplicate(t *testing.T) {
	w := realWorld(t)
	a, b := hero(w, 1, ClassWarrior, 20, 50, 50), hero(w, 2, ClassWarrior, 20, 50, 51)
	i := give(t, w, a, 6, 10)
	trade(w, a, b)
	w.handleTradeOffer(a, []byte{uint8(i)})
	w.handleTradeOffer(a, []byte{uint8(i)}) // the same pile twice
	w.handleTradeConfirm(b, nil)
	w.handleTradeConfirm(a, nil)
	if total(w, 6, a, b) != 10 || b.countItem(6) != 10 {
		t.Fatalf("a has %d, b has %d", a.countItem(6), b.countItem(6))
	}
	// Offer, then drop the item before completing.
	j := give(t, w, b, 6, 0+1)
	trade(w, a, b)
	w.handleTradeOffer(b, []byte{uint8(j)})
	w.handleDrop(b, []byte{uint8(j), 5, 0})
	w.handleDrop(b, []byte{uint8(j), 0, 5})
	w.handleTradeConfirm(b, nil)
	w.handleTradeConfirm(a, nil)
	if total(w, 6, a, b) != 11 || a.activeTrade != nil || b.activeTrade != nil {
		t.Fatalf("total %d", total(w, 6, a, b))
	}
	// Changing an offer takes back the other side's agreement.
	trade(w, a, b)
	w.handleTradeConfirm(a, nil)
	w.handleTradeOffer(b, []byte{uint8(give(t, w, b, 95, 1))})
	if a.activeTrade.Confirmed {
		t.Fatal("still confirmed after the offer changed")
	}
	w.relocate(b, 21, 50, 50)
	if a.activeTrade != nil {
		t.Fatal("trade survived the partner leaving")
	}
}

func TestBankKeepsEnchantsAndNeedsBanker(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	i := give(t, w, p, 33, 1)
	p.Inventory[i].Enchant = 3
	w.handleBankDeposit(p, []byte{uint8(i)})
	if p.Inventory[i] == nil {
		t.Fatal("banked without a banker")
	}
	w.addNPC(&gamedata.NPCData{Name: "Banker", NPCType: npcTypeBanker}, 20, 52, 50)
	w.handleBankDeposit(p, []byte{uint8(i)})
	give(t, w, p, 33, 1)
	w.handleBankDeposit(p, []byte{0})
	if p.BankItems[0].Enchant != 3 || p.BankItems[1] == nil || p.BankItems[1].Enchant != 0 {
		t.Fatal("enchanted item merged or lost")
	}
	w.handleBankWithdraw(p, []byte{0})
	if p.Inventory[0] == nil || p.Inventory[0].Enchant != 3 {
		t.Fatal("enchantment lost")
	}
}

func TestShopPrices(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	i := give(t, w, p, 6, 10)
	npc := w.addNPC(&gamedata.NPCData{Name: "Shop", Vendor: true, ShopItems: [40]int{6}}, 20, 51, 50)
	wr := proto.NewWriter(8)
	wr.WriteI32(npc.InstanceID)
	wr.WriteU8(uint8(i))
	before := p.Gold
	want := sellPrice(p, w.gameData.GetObject(6)) * 10
	w.handleSell(p, wr.Bytes())
	if p.Gold-before != want || p.Inventory[i] != nil {
		t.Fatalf("got %d gold for ten, want %d", p.Gold-before, want)
	}
	// Buying and selling must never make money, however skilled.
	p.skill(SkillMerchant).Level, p.skill(SkillEtiquette).Level = 100, 100
	for _, o := range w.gameData.Objects {
		if o.Value > 3 && sellPrice(p, o) > buyPrice(p, o) {
			t.Fatalf("%s sells for %d and costs %d", o.Name, sellPrice(p, o), buyPrice(p, o))
		}
	}
}

func TestGoldPickup(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	w.dropItem(20, 50, 50, goldObjIndex, 90000, 0)
	for id := range w.groundItems {
		wr := proto.NewWriter(2)
		wr.WriteI16(id)
		w.handlePickup(p, wr.Bytes())
	}
	if p.Gold != 90000 || len(w.groundItems) != 0 {
		t.Fatalf("gold %d", p.Gold)
	}
}

// ---------------------------------------------------------------- spells

func cast(w *World, p *Player, spell int, target int32, x, y int) {
	p.MP = p.MaxMP
	p.spellReady = map[int]time.Time{}
	wr := proto.NewWriter(9)
	wr.WriteU8(uint8(spell))
	wr.WriteI32(target)
	wr.WriteI16(int16(x))
	wr.WriteI16(int16(y))
	w.handleCastSpell(p, wr.Bytes())
}

func TestEverySpellDoesSomething(t *testing.T) {
	w := realWorld(t)
	for id, sp := range w.gameData.Spells {
		p := hero(w, 1, ClassMage, 20, 50, 50)
		p.Spells = []int{id}
		p.HP, p.Hunger, p.Thirst, p.Level = 50, 40, 40, 50
		foe := monster(w, 20, 50, 53, 100000)
		foe.Target = 1
		p.Bounty = 0
		before := []any{p.HP, p.Hunger, p.Thirst, p.Gold, p.Exp, p.invisTicks, p.anchor != nil, len(w.npcs), foe.HP, len(foe.Effects), foe.Y}
		if sp.HealMP > 0 {
			p.MaxMP, p.MP = 5000, 5000
		}
		cast(w, p, id, foe.InstanceID, 50, 53)
		if sp.SpellType == SpellTargetSelfAOE && foe.HP == foe.MaxHP && dist(50, 50, 50, 53) > sp.AOERadius {
			w.placeNPC(foe, 20, 50, 51)
			cast(w, p, id, foe.InstanceID, 50, 50)
		}
		after := []any{p.HP, p.Hunger, p.Thirst, p.Gold, p.Exp, p.invisTicks, p.anchor != nil, len(w.npcs), foe.HP, len(foe.Effects), foe.Y}
		same := true
		for i := range before {
			same = same && before[i] == after[i]
		}
		if same && sp.HealMP == 0 && sp.DamageMP == 0 {
			t.Errorf("spell %d %s (type %d) did nothing", id, sp.Name, sp.SpellType)
		}
		w.reveal(p)
		w.removePets(p)
		w.removeNPC(foe)
		w.handleLeaveTest(p)
	}
}

func TestSpellsFollowPvPRules(t *testing.T) {
	w := realWorld(t)
	a, b := hero(w, 1, ClassMage, 21, 50, 50), hero(w, 2, ClassWarrior, 21, 50, 52)
	for id, sp := range w.gameData.Spells {
		a.Spells = append(a.Spells, id)
		if sp.DamageHP > 0 {
			cast(w, a, id, 2, 50, 52)
		}
	}
	if b.HP != 100 {
		t.Fatal("hurt by a spell in a safe zone")
	}
}

func TestSummonFightsAndLeaves(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassMage, 20, 50, 50)
	p.MaxHP, p.HP = 100000, 100000
	foe := monster(w, 20, 50, 54, 100000)
	pet := w.addPet(p, &gamedata.NPCData{Name: "Pet", MinHP: 100, MaxHP: 100, MinDmg: 5, MaxDmg: 9, Level: 5}, 20)
	ticks(w, 60)
	if foe.HP == foe.MaxHP {
		t.Fatal("pet does not fight")
	}
	ticks(w, 40)
	if w.npcs[pet.InstanceID] != nil {
		t.Fatal("pet never leaves")
	}
}

// ---------------------------------------------------------------- skills

func use(w *World, p *Player, skill, a, b int) {
	p.skillReady = map[int]time.Time{}
	p.InCombat = false
	wr := proto.NewWriter(5)
	wr.WriteU8(uint8(skill))
	wr.WriteI16(int16(a))
	wr.WriteI16(int16(b))
	w.handleUseSkill(p, wr.Bytes())
	if p.timedAction != nil {
		p.timedAction.ExpiresAt = time.Time{}
		w.tickSkillActions()
	}
}

func TestSkills(t *testing.T) {
	type tc struct {
		name  string
		skill int
		setup func(w *World, p *Player)
		a, b  int
		ok    func(w *World, p *Player) bool
	}
	put := func(w *World, tile gamedata.MapTile) {
		w.gameData.Maps[20].Tiles.Set(gamedata.Pos{X: 51, Y: 50}, tile)
	}
	station := func(w *World, types ...int) {
		for i, ty := range types {
			o := objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == ty })
			w.gameData.Maps[20].Tiles.Set(gamedata.Pos{X: 51, Y: 49 + i}, gamedata.MapTile{ObjIndex: o.Index})
		}
	}
	tool := func(w *World, p *Player, ty int) {
		give(t, w, p, objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == ty }).Index, 1)
	}
	folk := func(w *World, p *Player) {
		w.addNPC(&gamedata.NPCData{Name: "a farmer", MinHP: 10, MaxHP: 10}, 20, 51, 50)
	}
	for _, c := range []tc{
		{"chop", SkillLumberjacking, func(w *World, p *Player) { tool(w, p, objTypeAxe); put(w, gamedata.MapTile{Layers: [3]int{1, 17, 0}}) },
			0, 0, func(w *World, p *Player) bool { return p.countItem(logObj) > 0 }},
		{"mine", SkillMining, func(w *World, p *Player) {
			tool(w, p, objTypePickaxe)
			put(w, gamedata.MapTile{Layers: [3]int{1, 24, 0}})
		},
			0, 0, func(w *World, p *Player) bool { return p.countItem(oreObj) > 0 }},
		{"fish", SkillFishing, func(w *World, p *Player) {
			tool(w, p, objTypeFishingRod)
			put(w, gamedata.MapTile{Layers: [3]int{waterGrh, 0, 0}})
		},
			0, 0, func(w *World, p *Player) bool { return w.findType(p, objTypeRawFood) >= 0 }},
		{"cook", SkillCooking, func(w *World, p *Player) { give(t, w, p, rawMeatObj, 50); station(w, objTypeStove) },
			rawMeatObj, 0, func(w *World, p *Player) bool { return p.countItem(roastMeat) > 0 }},
		{"smelt", SkillBlacksmithing, func(w *World, p *Player) { give(t, w, p, oreObj, 200); station(w, objTypeForge, objTypeAnvil) },
			0, 0, func(w *World, p *Player) bool { return p.countItem(steelObj) == 4 }},
		{"planks", SkillCarpentry, func(w *World, p *Player) { give(t, w, p, logObj, 200); tool(w, p, objTypeSaw) },
			0, 0, func(w *World, p *Player) bool { return p.countItem(plankObj) == 4 }},
		{"cloth", SkillTailoring, func(w *World, p *Player) { give(t, w, p, hideObj, 200); tool(w, p, objTypeSewingKit) },
			0, 0, func(w *World, p *Player) bool { return p.countItem(clothObj) == 4 }},
		{"hide", SkillHiding, func(*World, *Player) {}, 0, 0, func(w *World, p *Player) bool { return p.hidden }},
		{"disguise", SkillDisguise, func(*World, *Player) {}, 0, 0, func(w *World, p *Player) bool { return p.disguiseTicks > 0 }},
		{"poison", SkillPoisoning, func(w *World, p *Player) {
			w.handleEquip(p, []byte{uint8(give(t, w, p, 33, 1))})
			give(t, w, p, venomSac, 200)
		}, 0, 0, func(w *World, p *Player) bool { return p.poisonBlows > 0 }},
		{"lockpick", SkillLockpicking, func(w *World, p *Player) { put(w, gamedata.MapTile{Locked: true}) },
			0, 0, func(w *World, p *Player) bool { return p.Gold > 0 }},
		{"pickpocket", SkillPickpocketing, folk, 51, 50, func(w *World, p *Player) bool { return p.Gold > 0 }},
		{"bandage", SkillHealing, func(w *World, p *Player) {
			p.HP = 10
			tool(w, p, objTypeBandage)
			p.Inventory[0].Amount = 50
		}, 0, 0, func(w *World, p *Player) bool {
			return p.HP > 10 && p.Inventory[0] != nil && p.Inventory[0].Amount == 49
		}},
		{"camp fire", SkillSurviving, func(w *World, p *Player) { give(t, w, p, logObj, 200) },
			0, 0, func(w *World, p *Player) bool { return w.atFire(p) }},
		{"meditate", SkillMeditating, func(w *World, p *Player) { p.MP = 0 }, 0, 0, func(w *World, p *Player) bool { return p.MP > 10 }},
		{"pray", SkillReligionLore, func(w *World, p *Player) { p.HP = 10; w.applyPoison(p, 1, 0) },
			0, 0, func(w *World, p *Player) bool { return p.HP > 10 && len(p.StatusEffects) == 0 }},
		{"tame", SkillAnimalTaming, func(w *World, p *Player) {
			p.skill(SkillAnimalTaming).Level = 30
			w.addNPC(&gamedata.NPCData{Name: "a dog", Tameable: true, Level: 3, MinHP: 20, MaxHP: 20, NPCType: 512}, 20, 51, 50)
		}, 51, 50, func(w *World, p *Player) bool { return p.petID != 0 && w.npcs[p.petID].OwnerID == p.InstanceID }},
		{"music", SkillMusicianship, func(w *World, p *Player) {
			give(t, w, p, objOf(t, w, func(o *gamedata.ObjectData) bool { return o.Category == "Instrument" }).Index, 1)
			monster(w, 20, 52, 50, 100).Target = p.InstanceID
		}, 0, 0, func(w *World, p *Player) bool {
			for _, n := range w.npcs {
				return n.Target == 0 && n.CalmTicks > 0
			}
			return false
		}},
		{"etiquette", SkillEtiquette, folk, 0, 0, func(w *World, p *Player) bool { return p.Karma > 0 }},
		{"streetwise", SkillStreetwise, folk, 0, 0, func(w *World, p *Player) bool { return said(drain(p), "whispers") }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := realWorld(t)
			p := hero(w, 1, ClassWarrior, 20, 50, 50)
			p.MaxHP = 500
			p.skill(c.skill)
			use(w, p, c.skill, c.a, c.b)
			if c.skill != SkillHiding && c.skill != SkillDisguise && c.skill != SkillMeditating && c.skill != SkillReligionLore && c.ok(w, p) {
				t.Fatal("worked without what it needs")
			}
			c.setup(w, p)
			for i := 0; i < 60; i++ {
				if c.ok(w, p) {
					sk := p.Skills[c.skill]
					if sk.Level == 0 && sk.XP == 0 {
						t.Fatal("no skill experience")
					}
					return
				}
				use(w, p, c.skill, c.a, c.b)
			}
			t.Fatalf("never worked: %q", drain(p))
		})
	}
}

// Every drawing in the game must be makeable by a master with the material.
func TestEveryDrawingCanBeMade(t *testing.T) {
	n := 0
	for _, c := range crafts {
		w := realWorld(t)
		for i, ty := range []int{objTypeForge, objTypeAnvil} {
			o := objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == ty })
			w.gameData.Maps[20].Tiles.Set(gamedata.Pos{X: 51, Y: 49 + i}, gamedata.MapTile{ObjIndex: o.Index})
		}
		for _, plan := range w.gameData.Objects {
			if plan.ObjType != c.drawing {
				continue
			}
			p := hero(w, 1, ClassWarrior, 20, 50, 50)
			p.skill(c.skill).Level = 100
			if c.tool != 0 {
				give(t, w, p, objOf(t, w, func(o *gamedata.ObjectData) bool { return o.ObjType == c.tool }).Index, 1)
			}
			give(t, w, p, c.made, 5000)
			give(t, w, p, plan.Index, 1)
			had := p.countItem(plan.MakeItem)
			for i := 0; i < 60 && p.countItem(plan.MakeItem) == had; i++ {
				use(w, p, c.skill, plan.Index, 0)
			}
			if p.countItem(plan.MakeItem) == had || p.countItem(plan.Index) != 0 {
				t.Errorf("%d %s (makes %d, needs skill %d): not made", plan.Index, plan.Name, plan.MakeItem, plan.ReqSkill)
			}
			if plan.ReqSkill > maxSkillLevel {
				t.Errorf("%s needs skill %d", plan.Name, plan.ReqSkill)
			}
			n++
			w.handleLeaveTest(p)
		}
	}
	t.Logf("%d drawings", n)
}

func TestMovingCancelsWork(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	give(t, w, p, logObj, 1)
	w.handleUseSkill(p, []byte{SkillSurviving})
	if p.timedAction == nil {
		t.Fatal("did not start")
	}
	w.tryMove(p, 1)
	if p.timedAction != nil {
		t.Fatal("still working while walking")
	}
}

func TestLearnFromTrainer(t *testing.T) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.Level, p.Gold = 50, 100000
	for i := 1; i <= 28; i++ {
		p.skill(i).Level = 100
	}
	learnable := 0
	for id, ab := range w.gameData.Abilities {
		w.handleLearnAbility(p, []byte{uint8(id)})
		if id != 0 && p.knowsAbility(id) {
			t.Fatal("learned with no trainer")
		}
		tr := w.addNPC(&gamedata.NPCData{Name: "Trainer", Abilities: []int{id}}, 20, 51, 50)
		w.handleLearnAbility(p, []byte{uint8(id)})
		if mine := ab.ClassMask&1 != 0; id != 0 && mine != p.knowsAbility(id) {
			t.Fatalf("%s: class mask %d, learned %v", ab.Name, ab.ClassMask, p.knowsAbility(id))
		} else if mine {
			learnable++
		}
		w.removeNPC(tr)
	}
	if learnable < 3 {
		t.Fatalf("warriors can learn only %d", learnable)
	}
}
