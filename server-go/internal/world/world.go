// Package world implements the single-goroutine game world loop.
//
// All mutable game state lives here. Player conn goroutines communicate via
// the Inbox channel — no mutexes needed for game state access.
package world

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand"
	"runtime/debug"
	"sort"
	"sync/atomic"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// ---------------------------------------------------------------------------
// Addiction loop definitions
// ---------------------------------------------------------------------------

// A boss is a much stronger version of an ordinary monster.
type bossDef struct {
	MapID         int
	NPCIndex      int
	Name          string
	SpawnInterval float64 // seconds between spawns
	HP, Level     int
	Gold, XP      int
}

var bossDefs = []bossDef{
	{3, 525, "The Dark Stalker", 3600, 1500, 12, 600, 1500},
	{18, 500, "The Alpha Wolf", 4500, 1800, 15, 800, 2000},
	{80, 533, "The Iron Golem", 5400, 2200, 20, 1000, 2600},
	{115, 501, "The Serpent Queen", 6300, 2600, 22, 1200, 3200},
	{140, 511, "The Gremlin Warlord", 7200, 3000, 25, 1500, 4000},
}

// worldEventWaves maps map IDs to the monsters that attack during an invasion.
var worldEventWaves = map[int][]int{
	3:  {502, 502, 526, 526},
	18: {526, 526, 521, 502},
	80: {521, 521, 523, 526},
}

type tourneyScore struct {
	Name      string
	BestCatch int
}

const (
	worldEventInterval = 3600.0 // seconds between world events
	worldEventDuration = 300.0  // seconds an event lasts
	tourneyInterval    = 7200.0 // seconds between tournaments
	tourneyDuration    = 600.0  // seconds a tournament lasts
)

var tourneyPrizes = [3]int{1000, 500, 250}

// ClientMsg is a message from a connection goroutine to the world goroutine.
type ClientMsg struct {
	ConnID  uint64
	MsgType uint16
	Payload []byte
	// PlayerKey is non-nil only for the JoinMsg / LeaveMsg meta-messages.
	JoinInfo  *JoinInfo
	LeaveConn bool
	// Throttled marks a C_MOVE that exceeded the rate limit. It is not applied,
	// but the client still gets an ack so it can correct its position.
	Throttled bool
}

// JoinInfo carries all the data needed to bring a player into the world.
type JoinInfo struct {
	AccountID   int64
	Username    string
	CharData    *db.CharData
	SessionKey  []byte
	SendCh      chan []byte
	InitSendSeq uint32 // seq counter value after char-select phase; world continues from here
}

// Config holds world-level tunables.
type Config struct {
	TickRateMS       int
	CombatTickMS     int
	SpawnMap         int
	SpawnX, SpawnY   int
	NightBrightness  float64
	DayLengthSeconds int
	AutosaveInterval time.Duration
}

// World is the single-goroutine world state machine.
type World struct {
	market      map[int64]*db.Listing
	realm       realmState
	lastListing int64

	cfg      Config
	db       *db.DB
	gameData *gamedata.GameData
	log      *slog.Logger

	// Inbox receives messages from all conn goroutines.
	Inbox chan ClientMsg

	// players: instanceID → *Player (only alive, in-world players)
	players map[int32]*Player
	// connToInstance: connID → instanceID (for fast lookup on disconnect)
	connToInstance map[uint64]int32

	// NPCs: instanceID → *NPC
	npcs      map[int32]*NPC
	nextNPCID int32

	// Next player instance ID (1–9999, wraps).
	nextPlayerID int32

	// npcAt counts living NPCs on each {map, x, y}, so they do not stack up.
	npcAt map[[3]int]int

	// opened holds when a picked strongbox fills up again.
	opened map[[3]int]time.Time

	// Ground items.
	groundItems  map[int16]*GroundItem
	beds         []*plantBed
	nextGroundID int16

	// Day/night: minutes elapsed (0–1439) in the current in-game day.
	gameMinutes float64

	// Weather.
	raining      bool
	weatherTicks int

	// regenTicks counts world ticks; regen fires every 20 ticks (5 seconds).
	regenTicks int

	// tipTicks fires a gameplay tip every ~10 minutes (2400 ticks at 250ms/tick).
	tipTicks int

	// Pending trade requests: target_instance_id → requester_instance_id.
	pendingTrades map[int32]int32

	// playerCount is updated atomically so the HTTP API can read it safely.
	playerCount atomic.Int32

	// Social / sandbox systems.
	duels            map[int32]*DuelState  // challengerID → active duel
	pendingDuels     map[int32]int32       // challengerID → targetID
	signs            map[string]*WorldSign // "mapid:x:y" → sign
	pendingMarriages map[int32]int32       // proposerID → targetID

	// Boss spawn state: mapID → seconds until next spawn / current instance ID.
	bossTimers    map[int]float64
	bossInstances map[int]int32 // 0 = not spawned

	// World event state.
	worldEventActive bool
	worldEventAt     string
	worldEventNPCs   []int32
	worldEventEndAt  float64 // unix seconds
	worldEventAcc    float64 // accumulator in seconds

	// Fishing tournament state.
	tourneyActive bool
	tourneyScores map[int32]tourneyScore // instanceID → best catch
	tourneyEndAt  float64
	tourneyAcc    float64
}

// GroundItem is a dropped item lying on the ground.
type GroundItem struct {
	ID       int16
	MapID    int
	X, Y     int
	ObjIndex int
	Amount   int
	Timeout  int       // world ticks until auto-despawn
	Enchant  int       // pre-applied enchant level (0 = none); set on NPC rare drops
	bed      *plantBed // where a plant grows, nil for dropped things
	pack     *Pack     // a trade pack
}

// New creates a new World. Call Run() to start the game loop.
func New(cfg Config, database *db.DB, gd *gamedata.GameData, log *slog.Logger) *World {
	cfg.SpawnMap, cfg.SpawnX, cfg.SpawnY = gd.Place(cfg.SpawnMap, cfg.SpawnX, cfg.SpawnY)
	w := &World{
		cfg:              cfg,
		db:               database,
		gameData:         gd,
		log:              log,
		Inbox:            make(chan ClientMsg, 4096),
		players:          make(map[int32]*Player),
		connToInstance:   make(map[uint64]int32),
		npcs:             make(map[int32]*NPC),
		npcAt:            make(map[[3]int]int),
		opened:           make(map[[3]int]time.Time),
		nextNPCID:        npcInstanceBase,
		nextPlayerID:     1,
		groundItems:      make(map[int16]*GroundItem),
		pendingTrades:    make(map[int32]int32),
		duels:            make(map[int32]*DuelState),
		pendingDuels:     make(map[int32]int32),
		signs:            make(map[string]*WorldSign),
		pendingMarriages: make(map[int32]int32),
		gameMinutes:      480, // start at 8:00 AM so players don't spawn into darkness
		bossTimers:       make(map[int]float64),
		bossInstances:    make(map[int]int32),
		tourneyScores:    make(map[int32]tourneyScore),
	}
	w.resetRealm()
	return w
}

// Run starts the world loop. It blocks until ctx is cancelled and returns nil.
func (w *World) Run(ctx context.Context) error {
	tickDur := time.Duration(w.cfg.TickRateMS) * time.Millisecond
	ticker := time.NewTicker(tickDur)
	defer ticker.Stop()

	autosave := time.NewTicker(w.cfg.AutosaveInterval)
	defer autosave.Stop()

	timeIncPerTick := 1440.0 / float64(w.cfg.DayLengthSeconds*1000/w.cfg.TickRateMS)

	w.log.Info("world loop started", "tick_ms", w.cfg.TickRateMS)
	w.spawnAllNPCs()
	w.spawnHardcodedNPCs()
	w.initBossTimers()
	w.startPlants()
	if err := w.openMarket(ctx); err != nil {
		return err
	}
	if err := w.openRealm(ctx); err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			w.log.Info("world loop shutting down — saving all players")
			w.saveAll(context.Background())
			w.keepWagons()
			return nil

		case msg := <-w.Inbox:
			w.guard("message", func() { w.handleMsg(msg) })

		// Drain inbox before ticking — keeps latency low.
		case <-ticker.C:
			w.drainInbox()
			w.guard("tick", func() { w.tick(timeIncPerTick) })

		case <-autosave.C:
			w.saveAll(ctx)
		}
	}
}

// guard runs fn and logs a panic instead of letting one bad packet or tick take
// the whole server down.
func (w *World) guard(what string, fn func()) {
	defer func() {
		if r := recover(); r != nil {
			w.log.Error("recovered from panic", "in", what, "panic", r, "stack", string(debug.Stack()))
		}
	}()
	fn()
}

// drainInbox processes all pending messages without blocking.
func (w *World) drainInbox() {
	for {
		select {
		case msg := <-w.Inbox:
			w.guard("message", func() { w.handleMsg(msg) })
		default:
			return
		}
	}
}

// handleMsg dispatches one client message.
func (w *World) handleMsg(msg ClientMsg) {
	// Meta messages: join/leave.
	if msg.JoinInfo != nil {
		w.handleJoin(msg.ConnID, msg.JoinInfo)
		return
	}
	if msg.LeaveConn {
		w.handleLeave(msg.ConnID)
		return
	}

	// Game messages — look up player.
	instanceID, ok := w.connToInstance[msg.ConnID]
	if !ok {
		return // player already left
	}
	p, ok := w.players[instanceID]
	if !ok {
		return
	}

	switch msg.MsgType {
	case proto.MsgCMove:
		w.handleMove(p, msg.Payload, msg.Throttled)
	case proto.MsgCAttack:
		w.handleAttack(p, msg.Payload)
	case proto.MsgCFlee:
		w.handleFlee(p)
	case proto.MsgCUnstuck:
		w.handleUnstuck(p)
	case proto.MsgCChat:
		w.handleChat(p, msg.Payload)
	case proto.MsgCPickup:
		w.handlePickup(p, msg.Payload)
	case proto.MsgCDrop:
		w.handleDrop(p, msg.Payload)
	case proto.MsgCEquip:
		w.handleEquip(p, msg.Payload)
	case proto.MsgCUnequip:
		w.handleUnequip(p, msg.Payload)
	case proto.MsgCUseItem:
		w.handleUseItem(p, msg.Payload)
	case proto.MsgCShopOpen:
		w.handleShopOpen(p, msg.Payload)
	case proto.MsgCBuy:
		w.handleBuy(p, msg.Payload)
	case proto.MsgCSell:
		w.handleSell(p, msg.Payload)
	case proto.MsgCBankOpen:
		w.handleBankOpen(p, msg.Payload)
	case proto.MsgCBankDeposit:
		w.handleBankDeposit(p, msg.Payload)
	case proto.MsgCBankWithdraw:
		w.handleBankWithdraw(p, msg.Payload)
	case proto.MsgCBankDepositGold:
		w.handleBankDepositGold(p, msg.Payload)
	case proto.MsgCBankWithdrawGold:
		w.handleBankWithdrawGold(p, msg.Payload)
	case proto.MsgCCastSpell:
		w.handleCastSpell(p, msg.Payload)
	case proto.MsgCUseSkill:
		w.handleUseSkill(p, msg.Payload)
	case proto.MsgCTradeRequest:
		w.handleTradeRequest(p, msg.Payload)
	case proto.MsgCTradeRespond:
		w.handleTradeRespond(p, msg.Payload)
	case proto.MsgCTradeOffer:
		w.handleTradeOffer(p, msg.Payload)
	case proto.MsgCTradeRetract:
		w.handleTradeRetract(p, msg.Payload)
	case proto.MsgCTradeConfirm:
		w.handleTradeConfirm(p, msg.Payload)
	case proto.MsgCTradeCancel:
		w.handleTradeCancel(p, msg.Payload)
	case proto.MsgCQuestTalk:
		w.handleQuestTalk(p, msg.Payload)
	case proto.MsgCQuestAccept:
		w.handleQuestAccept(p, msg.Payload)
	case proto.MsgCQuestAbandon:
		w.handleQuestAbandon(p, msg.Payload)
	case proto.MsgCQuestTurnin:
		w.handleQuestTurnin(p, msg.Payload)
	case proto.MsgCWorkHit:
		w.handleWorkHit(p, msg.Payload)
	case proto.MsgCCraft:
		w.handleCraft(p, msg.Payload)
	case proto.MsgCChooseCraft:
		w.handleChooseCraft(p, msg.Payload)
	case proto.MsgCSalvage:
		w.handleSalvage(p, msg.Payload)
	case proto.MsgCMarket:
		w.handleMarket(p, msg.Payload)
	case proto.MsgCEnchant:
		w.handleEnchant(p, msg.Payload)
	case proto.MsgCLeaderboardReq:
		w.handleLeaderboardReq(p, msg.Payload)
	case proto.MsgCLearnAbility:
		w.handleLearnAbility(p, msg.Payload)
	case proto.MsgCSaveHotbar:
		w.handleSaveHotbar(p, msg.Payload)
	case proto.MsgCPing:
		// Echo pong.
		w.sendTo(p, proto.MsgSPong, msg.Payload)
	case proto.MsgCPenance:
		w.handlePenance(p, msg.Payload)
	// Social / sandbox
	case proto.MsgCDuelRequest:
		w.handleDuelRequest(p, msg.Payload)
	case proto.MsgCDuelRespond:
		w.handleDuelRespond(p, msg.Payload)
	case proto.MsgCDuelBet:
		w.handleDuelBet(p, msg.Payload)
	case proto.MsgCCarryRequest:
		w.handleCarryRequest(p, msg.Payload)
	case proto.MsgCThrow:
		w.handleThrow(p)
	case proto.MsgCDropCarried:
		w.handleDropCarried(p)
	case proto.MsgCBountyPost:
		w.handleBountyPost(p, msg.Payload)
	case proto.MsgCBountyList:
		w.handleBountyList(p)
	case proto.MsgCPickpocket:
		w.handlePickpocket(p, msg.Payload)
	case proto.MsgCPlaceSign:
		w.handlePlaceSign(p, msg.Payload)
	case proto.MsgCReadSign:
		w.handleReadSign(p, msg.Payload)
	case proto.MsgCMarryPropose:
		w.handleMarryPropose(p, msg.Payload)
	case proto.MsgCRealm:
		w.handleRealm(p, msg.Payload)
	case proto.MsgCPet:
		w.handlePet(p, msg.Payload)
	case proto.MsgCMarryRespond:
		w.handleMarryRespond(p, msg.Payload)
	}
}

// handleJoin adds a new player to the world and sends them world state.
func (w *World) handleJoin(connID uint64, info *JoinInfo) {
	cd := info.CharData
	cd.MapID, cd.PosX, cd.PosY = w.gameData.Place(cd.MapID, cd.PosX, cd.PosY)

	// Guard: redirect to spawn if saved map is empty.
	m := w.gameData.GetMap(cd.MapID)
	if m == nil || !m.HasGroundTiles() {
		w.log.Warn("redirecting player to spawn (empty map)",
			"char", cd.Name, "map", cd.MapID)
		cd.MapID = w.cfg.SpawnMap
		cd.PosX = w.cfg.SpawnX
		cd.PosY = w.cfg.SpawnY
	}

	instanceID := w.allocPlayerID()
	p := &Player{
		sendKey: info.SessionKey,
		SendSeq: info.InitSendSeq,
	}
	p.FromCharData(cd, connID, instanceID, info.SendCh)
	p.grantBasics()

	w.players[instanceID] = p
	w.connToInstance[connID] = instanceID
	w.playerCount.Store(int32(len(w.players)))

	w.log.Info("player joined world", "char", p.CharName, "map", cd.MapID, "instance", instanceID)

	// Send world state to the new player.
	{
		wr := proto.NewWriter(12)
		wr.WriteI32(int32(p.MapID))
		wr.WriteI16(int16(p.X))
		wr.WriteI16(int16(p.Y))
		wr.WriteI32(instanceID)
		w.sendTo(p, proto.MsgSWorldState, wr.Bytes())
	}

	w.refreshGear(p)
	w.wearColors(p)

	// Send their full stat set.
	w.sendTo(p, proto.MsgSStats, p.BuildStats())

	// Send inventory.
	w.sendTo(p, proto.MsgSInventory, p.BuildInventory())

	// Send skills.
	if skills := p.BuildSkills(); skills != nil {
		w.sendTo(p, proto.MsgSSkills, skills)
	}

	// Send spellbook.
	w.sendTo(p, proto.MsgSSpellbook, p.BuildSpellbook())

	// Send abilities.
	w.sendTo(p, proto.MsgSAbilityList, p.BuildAbilityList())

	// Send saved hotbar.
	if hotbarSlots, err := w.db.LoadHotbar(context.Background(), p.charDBID); err == nil && len(hotbarSlots) > 0 {
		wr := proto.NewWriter(4 + len(hotbarSlots)*3)
		wr.WriteU8(uint8(len(hotbarSlots)))
		for _, s := range hotbarSlots {
			wr.WriteU8(uint8(s.Slot))
			wr.WriteU8(uint8(s.ItemType))
			wr.WriteU8(uint8(s.ItemID))
		}
		w.sendTo(p, proto.MsgSHotbar, wr.Bytes())
	}

	// Send initial vitals (hunger/thirst).
	{
		wr := proto.NewWriter(2)
		wr.WriteU8(uint8(p.Hunger))
		wr.WriteU8(uint8(p.Thirst))
		w.sendTo(p, proto.MsgSVitals, wr.Bytes())
	}

	// Send time of day.
	{
		wr := proto.NewWriter(2)
		wr.WriteU16(uint16(w.gameMinutes))
		w.sendTo(p, proto.MsgSTimeOfDay, wr.Bytes())
	}

	w.showMove(p)
	w.sendMapContents(p)

	// Send karma state.
	w.sendKarmaUpdate(p)

	w.sendQuestLog(p)
	w.sendCraftBook(p)
	w.sendPets(p)
	w.greetFromMarket(p)
	w.realmJoin(p)

	// Daily login streak.
	w.checkDailyLogin(p)

	// Onboarding messages for new characters (level 1 entering for the first time).
	if p.Level == 1 {
		welcomeMsgs := []string{
			"Welcome to Era Online! You are " + p.CharName + ".",
			"Move with the arrow keys or WASD. Click a creature to attack it, F picks things up. C shows your character, I your inventory, M the map.",
			"Start here: click the Mayor, the one nearby with a yellow !. Right-click anyone to see what you can do.",
			"Survival: Keep your hunger and thirst above 0 or you will starve. Eat food and drink water you find.",
			"Tip: Press F1 if you ever get stuck on a tile.",
			"Your quests are listed under the small map. Good luck!",
		}
		for _, msg := range welcomeMsgs {
			w.sendTo(p, proto.MsgSServerMsg, buildServerMsg(msg))
		}
	}
}

// handleLeave removes a player from the world and persists their state.
func (w *World) handleLeave(connID uint64) {
	instanceID, ok := w.connToInstance[connID]
	if !ok {
		return
	}
	p, ok := w.players[instanceID]
	if !ok {
		return
	}

	w.log.Info("player left world", "char", p.CharName)

	// Clean up social state.
	w.cancelDuel(p)
	w.releaseCarry(p)
	w.cancelTrade(p, "The other player has left.")
	w.notePet(p)
	w.removePets(p)
	w.realmLeave(p)
	delete(w.pendingTrades, p.InstanceID)
	// Remove any pending challenge or proposal from this player.
	delete(w.pendingDuels, p.InstanceID)
	delete(w.pendingMarriages, p.InstanceID)

	// Persist.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.savePlayer(ctx, p); err != nil {
		w.log.Error("failed to save player on leave", "char", p.CharName, "err", err)
	}

	// Broadcast removal.
	w.hideEntity(instanceID)

	delete(w.players, instanceID)
	delete(w.connToInstance, connID)
	w.playerCount.Store(int32(len(w.players)))
}

// tick runs one world tick: NPC AI, regen, day/night.
func (w *World) tick(timeIncPerTick float64) {
	w.gameMinutes += timeIncPerTick
	if w.gameMinutes >= 1440 {
		w.gameMinutes -= 1440
	}

	// Broadcast time of day every minute of game time (approximately).
	// We send every tick for simplicity — clients can interpolate.
	{
		wr := proto.NewWriter(2)
		wr.WriteU16(uint16(w.gameMinutes))
		w.broadcastAll(proto.MsgSTimeOfDay, wr.Bytes())
	}

	deltaSec := float64(w.cfg.TickRateMS) / 1000.0

	// NPC AI tick.
	for _, npc := range w.npcs {
		w.tickNPC(npc, deltaSec)
	}

	// Periodic gameplay tips (~10 min real time = 2400 ticks at 250ms/tick).
	w.tipTicks++
	if w.tipTicks%2400 == 0 {
		tips := []string{
			"Stuck somewhere? Press F1 to teleport to the nearest walkable tile.",
			"Tip: Press F1 if you ever get stuck on a tile.",
			"Remember: F1 unstucks you if you're trapped anywhere on the map.",
		}
		tip := tips[(w.tipTicks/2400)%len(tips)]
		w.broadcastAll(proto.MsgSServerMsg, buildServerMsg(tip))
	}

	// Player vitals, regen, combat cooldown, status effects, and poison.
	w.regenTicks++
	runRegen := w.regenTicks%20 == 0 // every 5 seconds
	for _, p := range w.players {
		// Decrement combat cooldown; notify player when swing is ready.
		if p.CombatCooldown > 0 {
			p.CombatCooldown--
			if p.CombatCooldown == 0 {
				w.sendTo(p, proto.MsgSSwingReady, nil)
				w.sendCombatState(p)
			}
		}
		w.tickTimers(p)
		w.tickQuestMarks(p)
		w.tickPlayerEffects(p, deltaSec)
		w.tickVitals(p)
		if runRegen {
			w.tickPlayerRegen(p)
			w.tickPets(p)
		}
	}

	// Skill action timers.
	w.tickSkillActions()
	if runRegen {
		w.tickPlants()
	}

	// Ground item despawn.
	for id, gi := range w.groundItems {
		gi.Timeout--
		if gi.Timeout <= 0 {
			w.removeGroundItem(id)
		}
	}

	// Weather check (every WeatherCheckTicks ticks).
	w.weatherTicks++
	if w.weatherTicks >= WeatherCheckTicks {
		w.weatherTicks = 0
		w.tickWeather()
	}

	// Addiction loop timed systems.
	w.tickBosses(deltaSec)
	w.tickWorldEvent(deltaSec)
	w.tickTourney(deltaSec)
	w.tickMarket()
	if w.regenTicks%4 == 0 { // once a second
		w.tickLands()
		w.tickWagons()
		w.tickHoldups()
	}

	// Social systems.
	w.tickDuels(deltaSec)
}

// tickTimers counts down a player's temporary states.
func (w *World) tickTimers(p *Player) {
	for _, t := range []*int{&p.fleeTicks, &p.parryTicks} {
		if *t > 0 {
			*t--
		}
	}
	if p.InCombat {
		if p.combatTicks--; p.combatTicks <= 0 {
			w.leaveCombat(p)
		}
	}
	if p.criminalTicks > 0 {
		if p.criminalTicks--; p.criminalTicks == 0 {
			w.say(p, "You are no longer a criminal.")
			w.showLooks(p)
		}
	}
	if p.invisTicks > 0 {
		if p.invisTicks--; p.invisTicks == 0 && !p.hidden {
			w.showMove(p)
			w.showHidden(p)
			w.say(p, "You are visible again.")
		}
	}
	if p.disguiseTicks > 0 {
		if p.disguiseTicks--; p.disguiseTicks == 0 {
			w.showLooks(p)
			w.say(p, "Your disguise has worn off.")
		}
	}
}

// playerDied drops the player's gold and up to three carried items where they
// fell and returns them to the spawn point.
func (w *World) playerDied(p *Player, killerName string) {
	w.log.Info("player died", "char", p.CharName, "killer", killerName)

	wr := proto.NewWriter(4 + len(killerName))
	wr.WriteStr(killerName)
	w.sendTo(p, proto.MsgSDeath, wr.Bytes())

	w.cancelTrade(p, "The trade was cancelled.")
	w.cancelDuel(p)
	w.releaseCarry(p)
	p.mount = 0
	home := w.homeLand(p)
	w.loseLoad(p)
	w.notePet(p)
	w.removePets(p)
	w.clearEffects(p)
	w.reveal(p)
	w.cancelAction(p, "")
	p.poisonBlows, p.feint = 0, false
	p.criminalTicks = 0
	for _, npc := range w.npcs {
		if npc.Target == p.InstanceID {
			npc.Target = 0
		}
	}

	body := p.BodyIndex
	if p.wornBody > 0 {
		body = p.wornBody
	}
	w.showCorpse(p.MapID, p.X, p.Y, 0, body, p.HeadIndex)
	w.dropItem(p.MapID, p.X, p.Y, goldObjIndex, p.Gold, 0)
	p.Gold = 0
	var loose []int
	for i, s := range p.Inventory {
		if s != nil && !s.Equipped {
			loose = append(loose, i)
		}
	}
	rand.Shuffle(len(loose), func(i, j int) { loose[i], loose[j] = loose[j], loose[i] })
	for _, i := range loose[:imin(3, len(loose))] {
		s := p.Inventory[i]
		w.dropItem(p.MapID, p.X, p.Y, s.ObjIndex, s.Amount, s.Enchant)
		p.Inventory[i] = nil
	}

	w.hideEntity(p.InstanceID)
	p.MapID, p.X, p.Y = w.cfg.SpawnMap, w.cfg.SpawnX, w.cfg.SpawnY
	if home != nil {
		p.MapID, p.X, p.Y = home.mapID, home.x, home.y
		w.say(p, "You wake at "+home.def.Name+".")
	}
	p.HP, p.MP, p.Stamina = p.MaxHP, p.MaxMP, p.MaxStamina
	if p.Hunger < 50 {
		p.Hunger = 50
	}
	if p.Thirst < 50 {
		p.Thirst = 50
	}
	p.CombatCooldown = 0
	w.leaveCombat(p)

	st := proto.NewWriter(12)
	st.WriteI32(int32(p.MapID))
	st.WriteI16(int16(p.X))
	st.WriteI16(int16(p.Y))
	st.WriteI32(p.InstanceID)
	w.sendTo(p, proto.MsgSWorldState, st.Bytes())
	w.sendStats(p)
	w.sendInventory(p)
	w.sendVitals(p)
	w.showMove(p)
	w.sendMapContents(p)
}

func (w *World) spawnAllNPCs() {
	for _, m := range w.gameData.Maps {
		if m.Tiles == nil || w.replaced(m.ID) {
			continue
		}
		m.Tiles.Each(func(pos gamedata.Pos, tile gamedata.MapTile) {
			if def := w.gameData.GetNPC(tile.NPCIndex); def != nil {
				mapID, x, y := w.gameData.Place(m.ID, pos.X, pos.Y)
				w.addNPC(def, mapID, x, y)
			}
		})
	}
	w.log.Info("spawned NPCs", "count", len(w.npcs))
}

// replaced reports whether a map file is left out of the game because another
// map has its place in the world.
func (w *World) replaced(mapID int) bool {
	return w.gameData.World != nil && w.gameData.World.Alias[mapID] != 0
}

func (w *World) spawnHardcodedNPCs() {
	count := 0
	for mapID, spawns := range w.gameData.HardcodedSpawns {
		for _, s := range spawns {
			var def *gamedata.NPCData
			if s.Def != nil {
				def = s.Def
			} else if s.NpcIndex > 0 {
				def = w.gameData.GetNPC(s.NpcIndex)
			}
			if def == nil {
				continue
			}
			if !w.replaced(mapID) {
				at, x, y := w.gameData.Place(mapID, s.X, s.Y)
				w.addNPC(def, at, x, y)
				count++
			}
		}
	}
	w.log.Info("spawned hardcoded NPCs", "count", count)
}

func (w *World) isTileWalkable(mapID, x, y int) bool {
	m := w.gameData.GetMap(mapID)
	if m == nil || !m.Inside(x, y) {
		return false
	}
	tile, ok := m.Tile(x, y)
	if !ok {
		return true // no tile data = walkable
	}
	return !tile.Blocked
}

func (w *World) allocPlayerID() int32 {
	for {
		id := w.nextPlayerID
		w.nextPlayerID++
		if w.nextPlayerID >= 9999 {
			w.nextPlayerID = 1
		}
		if _, used := w.players[id]; !used {
			return id
		}
	}
}

func (w *World) allocGroundID() int16 {
	for {
		if w.nextGroundID++; w.nextGroundID <= 0 {
			w.nextGroundID = 1
		}
		if _, used := w.groundItems[w.nextGroundID]; !used {
			return w.nextGroundID
		}
	}
}

func (w *World) savePlayer(ctx context.Context, p *Player) error {
	return w.db.SaveChar(ctx, w.saveData(p))
}

// saveData is a player as the database keeps them.
func (w *World) saveData(p *Player) *db.CharData {
	w.notePet(p)
	cd := p.ToCharData()
	cd.ID = p.charDBID
	cd.MapID, cd.PosX, cd.PosY = w.gameData.Unplace(cd.MapID, cd.PosX, cd.PosY)
	return cd
}

func (w *World) saveAll(ctx context.Context) {
	for _, p := range w.players {
		if err := w.savePlayer(ctx, p); err != nil {
			w.log.Error("autosave failed", "char", p.CharName, "err", err)
		}
	}
	for id := range w.realm.wagons {
		w.realm.wagonDirt[id] = true
	}
	w.keep()
}

// PlayerCount returns the current number of players in the world.
// Safe to call from any goroutine.
func (w *World) PlayerCount() int32 {
	return w.playerCount.Load()
}

// ---------------------------------------------------------------------------
// Boss spawns
// ---------------------------------------------------------------------------

func (w *World) initBossTimers() {
	for _, bd := range bossDefs {
		// Stagger initial spawns at 30–70% of interval.
		delay := bd.SpawnInterval*0.3 + rand.Float64()*(bd.SpawnInterval*0.4)
		w.bossTimers[bd.MapID] = delay
		w.bossInstances[bd.MapID] = 0
	}
}

func (w *World) tickBosses(delta float64) {
	for _, bd := range bossDefs {
		if w.bossInstances[bd.MapID] != 0 {
			continue // already spawned
		}
		w.bossTimers[bd.MapID] -= delta
		if w.bossTimers[bd.MapID] <= 0 {
			w.trySpawnBoss(bd)
		}
	}
}

func (w *World) trySpawnBoss(bd bossDef) {
	base := w.gameData.GetNPC(bd.NPCIndex)
	mapID, cx, cy := w.gameData.Place(bd.MapID, 50, 50)
	x, y, ok := w.openSpot(mapID, cx, cy, 25)
	if base == nil || !ok {
		w.bossTimers[bd.MapID] = bd.SpawnInterval
		return
	}
	def := *base
	def.Name, def.Level = bd.Name, bd.Level
	def.MinHP, def.MaxHP = bd.HP, bd.HP
	def.MinDmg, def.MaxDmg = 8+bd.Level/2, 20+bd.Level
	def.Gold, def.ExpReward, def.LootChance = bd.Gold, bd.XP, 1
	def.Hostile, def.Attackable, def.Tameable = true, true, false
	npc := w.addNPC(&def, mapID, x, y)
	npc.IsBoss = true
	w.bossInstances[bd.MapID] = npc.InstanceID
	w.broadcastAll(proto.MsgSServerMsg, buildServerMsg(fmt.Sprintf("%s has appeared %s!", bd.Name, w.whereIs(mapID, x, y))))
}

// openSpot finds a random free tile within r of a point from which it is
// possible to walk around.
func (w *World) openSpot(mapID, cx, cy, r int) (x, y int, ok bool) {
	for i := 0; i < 200; i++ {
		x, y = cx-r+rand.Intn(2*r+1), cy-r+rand.Intn(2*r+1)
		if w.isTileWalkable(mapID, x, y) && w.npcAt[[3]int{mapID, x, y}] == 0 && w.reachable(mapID, x, y) >= unstuckRegionCap {
			return x, y, true
		}
	}
	return 0, 0, false
}

// clearBossInstance checks if a dying NPC is a boss and resets its slot.
// Returns true if it was a boss.
func (w *World) clearBossInstance(instanceID int32) bool {
	for mapID, nid := range w.bossInstances {
		if nid == instanceID {
			delete(w.bossInstances, mapID)
			// Reset the timer for the next spawn.
			for _, bd := range bossDefs {
				if bd.MapID == mapID {
					w.bossTimers[mapID] = bd.SpawnInterval
					break
				}
			}
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// World events / invasions
// ---------------------------------------------------------------------------

func (w *World) tickWorldEvent(delta float64) {
	if w.worldEventActive {
		if time.Now().Unix() >= int64(w.worldEventEndAt) {
			msg := "The invasion has been repelled!"
			if len(w.worldEventNPCs) > 0 {
				msg = "The monsters retreated into the darkness."
			}
			w.endWorldEvent(msg)
		}
		return
	}
	w.worldEventAcc += delta
	if w.worldEventAcc >= worldEventInterval {
		w.worldEventAcc = 0
		w.startWorldEvent()
	}
}

func (w *World) startWorldEvent() {
	towns := []int{3, 18, 80}
	town := towns[rand.Intn(len(towns))]
	wave := worldEventWaves[town]
	mapID, cx, cy := w.gameData.Place(town, 50, 50)
	if len(wave) == 0 {
		return
	}

	w.worldEventNPCs = w.worldEventNPCs[:0]
	for _, npcIdx := range wave {
		def := w.gameData.GetNPC(npcIdx)
		if def == nil {
			continue
		}
		x, y, ok := w.openSpot(mapID, cx, cy, 15)
		if !ok {
			continue
		}
		fighter := *def
		fighter.Hostile = true
		npc := w.addNPC(&fighter, mapID, x, y)
		npc.IsEventNPC = true
		w.worldEventNPCs = append(w.worldEventNPCs, npc.InstanceID)
	}
	if len(w.worldEventNPCs) == 0 {
		return
	}

	w.worldEventActive = true
	w.worldEventAt = w.whereIs(mapID, cx, cy)
	w.worldEventEndAt = float64(time.Now().Unix()) + worldEventDuration

	wr := proto.NewWriter(32)
	wr.WriteStr("Invasion!")
	wr.WriteStr(w.worldEventAt)
	w.broadcastAll(proto.MsgSWorldEventStart, wr.Bytes())

	msg := proto.NewWriter(64)
	msg.WriteStr(fmt.Sprintf("INVASION! Monsters are attacking the town %s! Defend it!", w.worldEventAt))
	w.broadcastAll(proto.MsgSServerMsg, msg.Bytes())
	w.log.Info("world event started", "map", town, "npcs", len(w.worldEventNPCs))
}

func (w *World) endWorldEvent(result string) {
	// Remove any surviving event NPCs.
	for _, nid := range w.worldEventNPCs {
		if npc := w.npcs[nid]; npc != nil {
			w.removeNPC(npc)
		}
	}
	w.worldEventNPCs = w.worldEventNPCs[:0]
	w.worldEventActive = false

	wr := proto.NewWriter(32)
	wr.WriteStr("Invasion")
	wr.WriteStr(result)
	w.broadcastAll(proto.MsgSWorldEventEnd, wr.Bytes())

	msg := proto.NewWriter(64)
	msg.WriteStr(result)
	w.broadcastAll(proto.MsgSServerMsg, msg.Bytes())
	w.log.Info("world event ended", "result", result)
}

// onEventNPCDied removes an event NPC from the tracking slice and ends the
// event early if all event NPCs have been killed.
func (w *World) onEventNPCDied(instanceID int32) {
	for i, nid := range w.worldEventNPCs {
		if nid == instanceID {
			w.worldEventNPCs = append(w.worldEventNPCs[:i], w.worldEventNPCs[i+1:]...)
			break
		}
	}
	if len(w.worldEventNPCs) == 0 && w.worldEventActive {
		w.endWorldEvent("The town defenders were victorious! All monsters slain!")
	}
}

// ---------------------------------------------------------------------------
// Fishing tournament
// ---------------------------------------------------------------------------

func (w *World) tickTourney(delta float64) {
	if w.tourneyActive {
		if time.Now().Unix() >= int64(w.tourneyEndAt) {
			w.endFishingTourney()
		}
		return
	}
	w.tourneyAcc += delta
	if w.tourneyAcc >= tourneyInterval {
		w.tourneyAcc = 0
		w.startFishingTourney()
	}
}

func (w *World) startFishingTourney() {
	w.tourneyActive = true
	w.tourneyScores = make(map[int32]tourneyScore)
	w.tourneyEndAt = float64(time.Now().Unix()) + tourneyDuration

	wr := proto.NewWriter(16)
	wr.WriteI32(int32(tourneyDuration))
	wr.WriteStr(fmt.Sprintf("Grand Fishing Trophy + %d gold!", tourneyPrizes[0]))
	w.broadcastAll(proto.MsgSTourneyStart, wr.Bytes())

	msg := proto.NewWriter(64)
	msg.WriteStr(fmt.Sprintf("FISHING TOURNAMENT STARTED! Best catch in 10 minutes wins %d gold!", tourneyPrizes[0]))
	w.broadcastAll(proto.MsgSServerMsg, msg.Bytes())
	w.log.Info("fishing tournament started")
}

func (w *World) recordTourneyCatch(p *Player, catchSize int) {
	if !w.tourneyActive {
		return
	}
	entry := w.tourneyScores[p.InstanceID]
	if catchSize > entry.BestCatch {
		entry.BestCatch = catchSize
		entry.Name = p.CharName
		w.tourneyScores[p.InstanceID] = entry
	}
	w.broadcastTourneyScores()
}

func (w *World) broadcastTourneyScores() {
	type pair struct {
		name  string
		score int
	}
	var scores []pair
	for _, e := range w.tourneyScores {
		scores = append(scores, pair{e.Name, e.BestCatch})
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].score > scores[j].score })
	top := 5
	if len(scores) < top {
		top = len(scores)
	}
	wr := proto.NewWriter(64)
	wr.WriteU8(uint8(top))
	for i := 0; i < top; i++ {
		wr.WriteStr(scores[i].name)
		wr.WriteI32(int32(scores[i].score))
	}
	w.broadcastAll(proto.MsgSTourneyScores, wr.Bytes())
}

func (w *World) endFishingTourney() {
	w.tourneyActive = false

	type entry struct {
		instanceID int32
		name       string
		score      int
	}
	var scores []entry
	for iid, e := range w.tourneyScores {
		scores = append(scores, entry{iid, e.Name, e.BestCatch})
	}
	sort.Slice(scores, func(i, j int) bool { return scores[i].score > scores[j].score })

	awardCount := len(tourneyPrizes)
	if len(scores) < awardCount {
		awardCount = len(scores)
	}

	wr := proto.NewWriter(64)
	wr.WriteU8(uint8(awardCount))
	var winnerMsgs []string
	places := []string{"1st", "2nd", "3rd"}
	for i := 0; i < awardCount; i++ {
		e := scores[i]
		prize := tourneyPrizes[i]
		wr.WriteStr(e.name)
		wr.WriteI32(int32(e.score))
		wr.WriteI32(int32(prize))
		winnerMsgs = append(winnerMsgs, fmt.Sprintf("%s: %s (%d)", places[i], e.name, e.score))
		// Award gold to online winner.
		if p, ok := w.players[e.instanceID]; ok {
			p.Gold += prize
			w.sendTo(p, proto.MsgSStats, p.BuildStats())
			w.sendTo(p, proto.MsgSServerMsg,
				buildServerMsg(fmt.Sprintf("You placed %s in the Fishing Tournament! Prize: %d gold!", places[i], prize)))
		}
	}
	w.broadcastAll(proto.MsgSTourneyEnd, wr.Bytes())

	result := "Fishing Tournament Over!"
	if len(winnerMsgs) > 0 {
		result += " " + winnerMsgs[0]
		for _, m := range winnerMsgs[1:] {
			result += ", " + m
		}
	} else {
		result += " No participants."
	}
	msg := proto.NewWriter(64)
	msg.WriteStr(result)
	w.broadcastAll(proto.MsgSServerMsg, msg.Bytes())

	w.tourneyScores = make(map[int32]tourneyScore)
	w.log.Info("fishing tournament ended")
}

// ---------------------------------------------------------------------------
// Daily login streak
// ---------------------------------------------------------------------------

func (w *World) checkDailyLogin(p *Player) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	today := time.Now().UTC().Format("2006-01-02")
	streak, lastDate, err := w.db.GetLoginStreak(ctx, p.AccountID)
	if err != nil {
		w.log.Warn("failed to load login streak", "char", p.CharName, "err", err)
		return
	}
	if lastDate == today {
		return // already rewarded today
	}

	yesterday := time.Now().UTC().AddDate(0, 0, -1).Format("2006-01-02")
	if lastDate != yesterday {
		streak = 0 // streak broken
	}
	streak++
	if streak > 7 {
		streak = 7
	}

	rewards := [7]struct {
		gold int
		msg  string
	}{
		{50, "Day 1 login bonus: 50 gold!"},
		{75, "Day 2 streak: 75 gold!"},
		{100, "Day 3 streak: 100 gold!"},
		{125, "Day 4 streak: 125 gold!"},
		{150, "Day 5 streak: 150 gold!"},
		{200, "Day 6 streak: 200 gold!"},
		{500, "7-DAY STREAK! 500 gold reward! Keep it up!"},
	}
	r := rewards[streak-1]
	p.Gold += r.gold

	wr := proto.NewWriter(32)
	wr.WriteU8(uint8(streak))
	wr.WriteI32(int32(r.gold))
	wr.WriteStr(r.msg)
	w.sendTo(p, proto.MsgSLoginReward, wr.Bytes())
	w.sendTo(p, proto.MsgSStats, p.BuildStats())

	if err := w.db.SetLoginStreak(ctx, p.AccountID, streak, today); err != nil {
		w.log.Warn("failed to save login streak", "char", p.CharName, "err", err)
	}
}
