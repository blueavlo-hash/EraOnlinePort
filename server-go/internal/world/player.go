package world

import (
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Player is the in-world representation of a connected character.
type Player struct {
	// ConnID links back to the server.Conn.
	ConnID uint64
	// Send is the per-player outbound channel. The world goroutine writes here;
	// the conn goroutine reads and sends over TLS.
	Send chan []byte
	// sendKey is the session HMAC key for this player (derived during handshake).
	sendKey []byte
	// charDBID is the database character ID (for save operations).
	charDBID int64

	// Core identity.
	AccountID  int64
	Username   string
	CharName   string
	ClassID    int
	InstanceID int32 // unique in-world ID (peer_id equivalent, 1–9999)

	// Position.
	MapID   int
	X, Y    int
	Heading uint8

	// Stats.
	Level      int
	Exp        int
	HP         int
	MaxHP      int
	MP         int
	MaxMP      int
	Stamina    int
	MaxStamina int
	Gold       int

	// Appearance.
	HeadIndex  int
	BodyIndex  int
	WeaponSlot int // obj_index of equipped weapon
	ShieldSlot int
	HelmetSlot int
	ArmorSlot  int

	// Inventory (mirrors db.CharData.Inventory).
	Inventory [db.InvSlots]*db.InventorySlot
	// Skills (index 0 unused; skills start at 1).
	Skills [db.SkillCount + 1]*db.SkillSlot
	// Spells — unlocked spell IDs.
	Spells []int
	// Abilities — learned ability IDs.
	Abilities []int

	// Bank.
	BankItems [40]*db.InventorySlot
	BankGold  int

	// Combat.
	InCombat       bool
	CombatCooldown int   // ticks remaining until next attack
	Target         int32 // 0 = no target

	// Active status effects (bleed, stun, root, etc.).
	StatusEffects effects

	combatTicks   int // until the fight counts as over
	fleeTicks     int // until the next attempt to flee
	parryTicks    int // Riposte is at its strongest while this runs
	feint         bool
	poisonBlows   int // hits left on a poisoned weapon
	criminalTicks int // anyone may attack while this runs
	abilityReady  map[int]time.Time
	spellReady    map[int]time.Time
	skillReady    map[int]time.Time

	// Hiding and disguise.
	hidden        bool
	invisTicks    int
	disguiseTicks int

	petID  int32 // tamed companion
	Pets   []*db.PetData
	mount  int // species being ridden, 0 = on foot
	petFed time.Time
	anchor *anchorPoint
	zone   int // original map the player is on, see enterZone

	lastTown string // the town they were last in (lands.go)
	tag      string // short name of their faction, and its colour
	tagColor int
	pack     bool // has a trade pack on their back

	// What this player's client has been told about (see view.go).
	seen      map[int32]bool
	seenItems map[int16]bool

	// Looks, worked out from what is worn.
	weaponAnim, shieldAnim, wornBody int
	// Vitals (float for sub-tick decay).
	Hunger float64
	Thirst float64

	// Starvation tick counter.
	starveTick int

	// Crafting. fed is the strength of the meal still at work (see FXFed).
	Craft       int
	CraftChosen int64
	Recipes     map[int]bool
	fed         int

	// In-progress timed skill action.
	timedAction *TimedAction
	workRun     int // rounds of the same work in a row

	elixirKind  string // the elixir at work (see FXElixir)
	elixirPower int
	potionReady time.Time // when the next potion may be drunk
	foodReady   time.Time // and the next bite taken in a fight
	venomPower  int       // added to the poison on a coated weapon

	// Trade state (nil if not trading).
	activeTrade *TradeState

	// Quests.
	ActiveQuests    map[int]map[int]int // quest_id → {obj_idx → progress}
	CompletedQuests map[int]bool
	questMarks      map[int][2]int // quest -> the place last shown for it
	questMarkWait   int

	// Achievement tracking.
	AchievementIDs      []int
	AchievementProgress map[string]int
	VisitedMaps         map[int]bool

	// Gap 20: Titles unlocked by the player.
	TitleIDs []int

	// Active title string displayed before character name.
	ActiveTitle string

	// Bounty (gold on this player's head).
	Bounty int

	// Social / sandbox systems.
	Karma       int    // -1000..+1000; <-200 = Chaotic, >200 = Lawful
	MarriedTo   string // CharName of spouse; "" = single
	CarryingID  int32  // InstanceID of player being carried (0 = none)
	CarriedByID int32  // InstanceID of carrier (0 = none)
	InDuel      bool
	DuelTarget  int32 // InstanceID of duel opponent
	Disguised   bool  // true when wearing a disguise helm
	Spectating  bool  // true when on an arena spectator tile

	// Login streak (loaded from DB on join, not persisted on Player directly — see handleJoin).
	LoginStreak   int
	LastLoginDate string

	// Faction reputation.
	Reputation map[string]int

	// Sequence for outbound send (must only be written by world goroutine).
	SendSeq uint32
}

// FromCharData initialises a Player from a loaded database character.
func (p *Player) FromCharData(cd *db.CharData, connID uint64, instanceID int32, sendCh chan []byte) {
	p.ConnID = connID
	p.seen = make(map[int32]bool)
	p.seenItems = make(map[int16]bool)
	p.abilityReady = make(map[int]time.Time)
	p.spellReady = make(map[int]time.Time)
	p.skillReady = make(map[int]time.Time)
	p.Send = sendCh
	p.charDBID = cd.ID
	p.AccountID = cd.AccountID
	p.CharName = cd.Name
	p.ClassID = cd.ClassID
	p.InstanceID = instanceID
	p.MapID = cd.MapID
	p.X = cd.PosX
	p.Y = cd.PosY
	p.Heading = uint8(cd.Heading)
	p.Level = cd.Level
	p.Exp = cd.Exp
	p.HP = cd.HP
	p.MaxHP = cd.MaxHP
	p.MP = cd.MP
	p.MaxMP = cd.MaxMP
	p.Stamina = cd.Stamina
	p.MaxStamina = cd.MaxStamina
	p.Gold = cd.Gold
	p.HeadIndex = cd.HeadIndex
	p.BodyIndex = cd.BodyIndex
	p.WeaponSlot = cd.WeaponSlot
	p.ShieldSlot = cd.ShieldSlot
	p.HelmetSlot = cd.HelmetSlot
	p.ArmorSlot = cd.ArmorSlot
	p.Inventory = cd.Inventory
	p.Skills = cd.Skills
	p.Spells = cd.Spells
	p.Abilities = cd.Abilities
	// Treat 0 as full (100) — handles legacy rows created before the DEFAULT was fixed.
	if cd.Hunger == 0 {
		p.Hunger = 100
	} else {
		p.Hunger = float64(cd.Hunger)
	}
	if cd.Thirst == 0 {
		p.Thirst = 100
	} else {
		p.Thirst = float64(cd.Thirst)
	}
	// Bank.
	p.BankItems = cd.BankItems
	p.BankGold = cd.BankGold

	// Quests.
	if cd.QuestActive != nil {
		p.ActiveQuests = cd.QuestActive
	} else {
		p.ActiveQuests = make(map[int]map[int]int)
	}
	if cd.QuestCompleted != nil {
		p.CompletedQuests = cd.QuestCompleted
	} else {
		p.CompletedQuests = make(map[int]bool)
	}

	// Achievements.
	p.AchievementIDs = cd.AchievementIDs
	p.AchievementProgress = make(map[string]int)
	p.Reputation = make(map[string]int)
	p.VisitedMaps = make(map[int]bool)

	// Addiction loop fields.
	p.Bounty = cd.Bounty
	p.ActiveTitle = cd.ActiveTitle
	if p.ActiveTitle == "" {
		p.ActiveTitle = "Novice"
	}
	p.Karma = cd.Karma
	p.MarriedTo = cd.MarriedTo
	p.Craft, p.CraftChosen, p.Recipes = cd.Craft, cd.CraftChosen, cd.Recipes
	p.Pets = cd.Pets
	if p.Recipes == nil {
		p.Recipes = map[int]bool{}
	}
}

// ToCharData writes the in-world player state back to a db.CharData for saving.
func (p *Player) ToCharData() *db.CharData {
	return &db.CharData{
		ID:         0, // set by caller if needed
		AccountID:  p.AccountID,
		Name:       p.CharName,
		Level:      p.Level,
		Exp:        p.Exp,
		MapID:      p.MapID,
		PosX:       p.X,
		PosY:       p.Y,
		Heading:    int(p.Heading),
		HP:         p.HP,
		MaxHP:      p.MaxHP,
		MP:         p.MP,
		MaxMP:      p.MaxMP,
		Stamina:    p.Stamina,
		MaxStamina: p.MaxStamina,
		Gold:       p.Gold,
		HeadIndex:  p.HeadIndex,
		BodyIndex:  p.BodyIndex,
		WeaponSlot: p.WeaponSlot,
		ShieldSlot: p.ShieldSlot,
		HelmetSlot: p.HelmetSlot,
		ArmorSlot:  p.ArmorSlot,
		Inventory:  p.Inventory,
		Skills:     p.Skills,
		Spells:     p.Spells,
		Abilities:  p.Abilities,
		Hunger:     int(p.Hunger),
		Thirst:     int(p.Thirst),

		BankItems:      p.BankItems,
		BankGold:       p.BankGold,
		QuestActive:    p.ActiveQuests,
		QuestCompleted: p.CompletedQuests,
		AchievementIDs: p.AchievementIDs,
		Bounty:         p.Bounty,
		ActiveTitle:    p.ActiveTitle,
		Karma:          p.Karma,
		MarriedTo:      p.MarriedTo,
		Craft:          p.Craft,
		CraftChosen:    p.CraftChosen,
		Recipes:        p.Recipes,
		Pets:           p.Pets,
	}
}

// BuildSetChar builds the S_SET_CHAR packet payload for this player.
func (p *Player) BuildSetChar() []byte {
	return p.buildSetCharNamed(p.CharName)
}

func (p *Player) buildSetCharNamed(name string) []byte {
	w := proto.NewWriter(64)
	body := p.BodyIndex
	if p.wornBody > 0 {
		body = p.wornBody
	}
	w.WriteI32(p.InstanceID)
	w.WriteI16(int16(body))
	w.WriteI16(int16(p.HeadIndex))
	w.WriteI16(int16(p.weaponAnim))
	w.WriteI16(int16(p.shieldAnim))
	w.WriteI16(int16(p.X))
	w.WriteI16(int16(p.Y))
	w.WriteU8(p.Heading)
	w.WriteI16(int16(p.HP))
	w.WriteI16(int16(p.MaxHP))
	w.WriteStr(name)
	w.WriteU8(b2u(p.criminalTicks > 0))
	w.WriteStr(p.ActiveTitle)
	w.WriteI16(int16(p.mount))
	w.WriteI32(0) // owner
	w.WriteStr(p.tag)
	w.WriteU8(uint8(p.tagColor))
	w.WriteU8(b2u(p.pack))
	return w.Bytes()
}

// buildStats builds the S_STATS packet payload for this player.
func (world *World) buildStats(p *Player) []byte {
	w := proto.NewWriter(48)
	w.WriteU8(uint8(p.Level))
	w.WriteI16(int16(p.HP))
	w.WriteI16(int16(p.MaxHP))
	w.WriteI16(int16(p.MP))
	w.WriteI16(int16(p.MaxMP))
	w.WriteI16(int16(p.Stamina))
	w.WriteI16(int16(p.MaxStamina))
	w.WriteI32(int32(p.Exp))
	w.WriteI32(int32(xpToNextLevel(p.Level)))
	w.WriteI32(int32(p.Gold))
	a, d := world.attackOf(p), world.defenceOf(p)
	str, agi, wit := attributes(p.ClassID, p.Level)
	for _, n := range []int{a.min, a.max, d.def, str, agi, wit, int(d.evade*100 + 0.5), p.ClassID} {
		w.WriteI16(int16(n))
	}
	return w.Bytes()
}

// BuildInventory builds the S_INVENTORY packet payload.
func (p *Player) BuildInventory() []byte {
	w := proto.NewWriter(128)
	count := 0
	for _, slot := range p.Inventory {
		if slot != nil && slot.ObjIndex > 0 {
			count++
		}
	}
	w.WriteU8(uint8(count))
	for i, slot := range p.Inventory {
		if slot == nil || slot.ObjIndex == 0 {
			continue
		}
		eq := uint8(0)
		if slot.Equipped {
			eq = 1
		}
		w.WriteU8(uint8(i + 1)) // client expects 1-based slot numbers
		w.WriteI16(int16(slot.ObjIndex))
		w.WriteU16(uint16(imin(slot.Amount, 65535)))
		w.WriteU8(eq)
		w.WriteU8(uint8(slot.Enchant))
	}
	return w.Bytes()
}

// BuildSkills builds the S_SKILLS packet payload.
func (p *Player) BuildSkills() []byte {
	w := proto.NewWriter(64)
	count := 0
	for i := 1; i <= db.SkillCount; i++ {
		if p.Skills[i] != nil {
			count++
		}
	}
	w.WriteU8(uint8(count))
	for i := 1; i <= db.SkillCount; i++ {
		sk := p.Skills[i]
		if sk == nil {
			continue
		}
		w.WriteU8(uint8(i))
		w.WriteI16(int16(sk.Level))
		w.WriteI32(int32(sk.XP))
		w.WriteI32(int32(skillXPToNext(sk.Level + 1)))
	}
	return w.Bytes()
}

// BuildSpellbook builds the S_SPELLBOOK packet payload.
func (p *Player) BuildSpellbook() []byte {
	w := proto.NewWriter(8 + len(p.Spells))
	w.WriteU8(uint8(len(p.Spells)))
	for _, id := range p.Spells {
		w.WriteU8(uint8(id))
	}
	return w.Bytes()
}

// BuildAbilityList builds the S_ABILITY_LIST packet payload.
func (p *Player) BuildAbilityList() []byte {
	w := proto.NewWriter(8 + len(p.Abilities))
	w.WriteU8(uint8(len(p.Abilities)))
	for _, id := range p.Abilities {
		w.WriteU8(uint8(id))
	}
	return w.Bytes()
}
