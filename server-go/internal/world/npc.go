package world

import (
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

const npcInstanceBase = 10001 // NPC instance IDs start here (players are 1-9999)

// NPC is one spawned NPC instance in the world.
type NPC struct {
	InstanceID int32
	DefIndex   int // index into GameData.NPCs
	Def        *gamedata.NPCData

	MapID   int
	X, Y    int
	Heading uint8

	HP    int
	MaxHP int

	// Respawn tracking.
	SpawnX, SpawnY int
	SpawnMapID     int
	Dead           bool
	RespawnTicks   int // ticks until respawn (0 = alive)

	// Combat.
	CombatCooldown int   // ticks remaining
	Target         int32 // player instance ID (0=none)

	Effects   effects
	CalmTicks int // will not pick a fight until this runs out

	// Movement.
	WanderTimer int
	path        []uint8 // steps left of a way round an obstacle
	pathWait    int     // before looking for a way round again

	// Companions: tamed or summoned creatures.
	OwnerID  int32
	PetTicks int         // ticks until it leaves
	pet      *db.PetData // set if it is one the owner keeps
	wagon    *Wagon      // set if it is a wagon
	war      *soldier    // set if it is a soldier (lands.go)

	petFoe      int32 // the pet it has turned on
	petFoeTicks int

	robbedUntil time.Time

	// Addiction loop flags.
	IsBoss     bool // spawned by boss timer
	IsEventNPC bool // spawned by world event
}

// NewNPC creates an NPC instance.
func NewNPC(instanceID int32, def *gamedata.NPCData, mapID, x, y int) *NPC {
	hp := def.MinHP + rand.Intn(max(1, def.MaxHP-def.MinHP+1))
	return &NPC{
		InstanceID: instanceID,
		DefIndex:   def.Index,
		Def:        def,
		MapID:      mapID,
		X:          x,
		Y:          y,
		Heading:    uint8(def.Heading),
		HP:         hp,
		MaxHP:      hp,
		SpawnX:     x,
		SpawnY:     y,
		SpawnMapID: mapID,
	}
}

// peaceful: townsfolk, not something to fight.
func (n *NPC) peaceful() bool { return !(n.Def.Attackable || n.Def.Hostile) }

// BuildSetChar builds the S_SET_CHAR payload for this NPC.
func (n *NPC) BuildSetChar() []byte {
	w := proto.NewWriter(64)
	w.WriteI32(n.InstanceID)
	w.WriteI16(int16(n.Def.Body))
	w.WriteI16(int16(n.Def.Head))
	w.WriteI16(int16(n.Def.WeaponAnim))
	w.WriteI16(int16(n.Def.ShieldAnim))
	w.WriteI16(int16(n.X))
	w.WriteI16(int16(n.Y))
	w.WriteU8(n.Heading)
	w.WriteI16(int16(n.HP))
	w.WriteI16(int16(n.MaxHP))
	w.WriteStr(n.Def.Name)
	// Flags: 1 = criminal, 2 = not something to fight, 4 = sells things,
	// 8 = banker, 16 = trainer, 32 = has quests.
	flags := b2u(n.OwnerID != 0 || n.peaceful()) * 2
	if n.OwnerID == 0 && n.peaceful() {
		flags |= b2u(n.Def.Vendor)*4 | b2u(isBanker(n))*8 | b2u(isTrainer(n))*16
	}
	if n.OwnerID == 0 && !n.Def.Hostile && len(questsForNPCByName(n.Def.Name)) > 0 { // guards too
		flags |= 32
	}
	if n.DefIndex == hawkerNPC || n.DefIndex == fenceNPC {
		flags |= 128
	}
	if n.wagon != nil {
		flags = 64
	}
	w.WriteU8(flags)
	w.WriteStr("") // title
	w.WriteI16(0)  // mount
	w.WriteI32(n.OwnerID)
	w.WriteStr("") // faction
	w.WriteU8(0)
	w.WriteU8(0)
	return w.Bytes()
}

// wanderDirections for random NPC movement.
var wanderDirections = []uint8{1, 2, 3, 4} // N E S W

// wanderDelta returns (dx, dy) for a direction code.
func wanderDelta(dir uint8) (int, int) {
	switch dir {
	case 1:
		return 0, -1 // N
	case 2:
		return 1, 0 // E
	case 3:
		return 0, 1 // S
	case 4:
		return -1, 0 // W
	}
	return 0, 0
}
