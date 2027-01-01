package world

import (
	"math/rand"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Map edges: stepping onto an edge tile crosses to the neighbour, landing one
// tile in from its opposite edge. The client mirrors these rules in
// world_map.gd (_edge_exit); keep the two in step.
const (
	mapMin, mapMax           = 1, 100
	edgeSpawnLo, edgeSpawnHi = 2, 99
)

// unstuckRegionCap is how many tiles a player must be able to reach before we
// consider them not stuck.
const unstuckRegionCap = 40

// handleMove processes one C_MOVE: dir:u8, seq:u16, from_map:u16, to_map:u16.
//
// from_map is the map the client was on when it stepped and to_map the map it
// predicted it would end up on. Every numbered move is answered with
// S_MOVE_ACK, so a client can always reconcile its prediction.
func (w *World) handleMove(p *Player, payload []byte, throttled bool) {
	r := proto.NewReader(payload)
	dir, err := r.ReadU8()
	if err != nil {
		return
	}
	seq, err := r.ReadU16()
	if err != nil {
		return
	}
	from16, err := r.ReadU16()
	if err != nil {
		return
	}
	to16, err := r.ReadU16()
	if err != nil {
		return
	}
	fromMap, toMap := int(from16), int(to16)

	// A step taken on a map the player has since left (or never reached) must
	// not be replayed on this one.
	if fromMap == p.MapID {
		if !throttled && dir >= 1 && dir <= 4 {
			w.tryMove(p, dir)
		}
		// The client already switched maps but the crossing did not happen.
		if p.MapID == fromMap && toMap != fromMap {
			w.sendMapChange(p)
			w.sendMapContents(p)
		}
	}
	w.sendMoveAck(p, seq)
}

// tryMove applies one step if the rules allow it.
func (w *World) tryMove(p *Player, dir uint8) {
	if p.CarriedByID != 0 || hasEffect(p, FXRoot) || hasEffect(p, FXStun) {
		return
	}

	// Drunk: 40% chance to stumble in a random direction instead.
	if hasEffect(p, FXDrunk) && rand.Float64() < 0.40 {
		dir = uint8(1 + rand.Intn(4))
	}

	dx, dy := wanderDelta(dir)
	nx, ny := p.X+dx, p.Y+dy
	if !w.isTileWalkable(p.MapID, nx, ny) {
		return
	}
	p.Heading = dir
	w.cancelAction(p, "You stop what you were doing.")

	if m := w.gameData.GetMap(p.MapID); m != nil {
		if tile, ok := m.Tile(nx, ny); ok && tile.ExitMap > 0 {
			if w.warpPlayer(p, tile.ExitMap, tile.ExitX, tile.ExitY) {
				return
			}
		}
	}
	if dest, ex, ey, ok := w.edgeExit(p.MapID, nx, ny); ok && w.warpPlayer(p, dest, ex, ey) {
		return
	}

	oldX, oldY := p.X, p.Y
	p.X, p.Y = nx, ny
	w.sneak(p)
	w.showMove(p)
	w.pullWagon(p, oldX, oldY)
	w.lookAround(p)

	// If carrying someone, drag them along.
	if carried, ok := w.players[p.CarryingID]; ok && p.CarryingID != 0 {
		w.shift(carried, p.X, p.Y)
	}

	w.enterZone(p)
	w.partingBlow(p, oldX, oldY)
}

// enterZone notes which original map the player is on, for quests and achievements.
func (w *World) enterZone(p *Player) {
	if m := w.gameData.Zone(p.MapID, p.X, p.Y); m != nil && m.ID != p.zone {
		p.zone = m.ID
		w.enterTown(p)
		w.onExploreMap(p, m.ID)
	}
}

// shift moves a player within their map without their asking.
func (w *World) shift(p *Player, x, y int) {
	p.X, p.Y = x, y
	w.showMove(p)
	w.sendTo(p, proto.MsgSMoveChar, buildMoveChar(p.InstanceID, x, y, p.Heading))
	w.lookAround(p)
}

// edgeExit reports where stepping onto (x, y) crosses to, if anywhere.
func (w *World) edgeExit(mapID, x, y int) (dest, dx, dy int, ok bool) {
	m := w.gameData.GetMap(mapID)
	if m == nil {
		return 0, 0, 0, false
	}
	south := func(d *gamedata.MapData) int { return d.SouthExit }
	north := func(d *gamedata.MapData) int { return d.NorthExit }
	east := func(d *gamedata.MapData) int { return d.EastExit }
	west := func(d *gamedata.MapData) int { return d.WestExit }
	for _, s := range []struct {
		hit  bool
		dest int
		back func(*gamedata.MapData) int
		x, y int
	}{
		{y <= mapMin, m.NorthExit, south, x, edgeSpawnHi},
		{y >= mapMax, m.SouthExit, north, x, edgeSpawnLo},
		{x <= mapMin, m.WestExit, east, edgeSpawnHi, y},
		{x >= mapMax, m.EastExit, west, edgeSpawnLo, y},
	} {
		if s.hit && w.edgeOpen(mapID, s.dest, s.back) && w.isTileWalkable(s.dest, s.x, s.y) {
			dest, dx, dy = w.gameData.Place(s.dest, s.x, s.y)
			return dest, dx, dy, true
		}
	}
	return 0, 0, 0, false
}

// edgeOpen reports whether an edge really leads to dest. The original data uses
// 1 as a filler value for "no neighbour", so map 1 only counts when it points
// back. Edges into unfinished (empty) maps are closed.
func (w *World) edgeOpen(mapID, dest int, back func(*gamedata.MapData) int) bool {
	if dest <= 0 {
		return false
	}
	d := w.gameData.GetMap(dest)
	if d == nil || !d.HasGroundTiles() {
		return false
	}
	return dest != 1 || back(d) == mapID
}

// warpPlayer moves a player (and anyone they are carrying) to another position,
// normally on another map. It returns false and changes nothing if the
// destination is unusable.
func (w *World) warpPlayer(p *Player, mapID, x, y int) bool {
	dest := w.gameData.GetMap(mapID)
	if dest == nil || !dest.HasGroundTiles() || !w.isTileWalkable(mapID, x, y) {
		w.log.Warn("refused warp to unusable destination",
			"from", p.MapID, "map", mapID, "x", x, "y", y)
		return false
	}
	w.relocate(p, mapID, x, y)
	if p.CarryingID != 0 {
		if carried, ok := w.players[p.CarryingID]; ok {
			w.relocate(carried, mapID, x, y)
		}
	}
	return true
}

// relocate places one player and tells everyone concerned.
func (w *World) relocate(p *Player, mapID, x, y int) {
	w.cancelTrade(p, "The trade was cancelled.")
	w.cancelAction(p, "You stop what you were doing.")
	w.hideEntity(p.InstanceID)
	p.MapID, p.X, p.Y = mapID, x, y
	w.sendMapChange(p)
	w.showMove(p)
	for _, npc := range w.npcs {
		if npc.OwnerID == p.InstanceID && !npc.Dead {
			w.placeNPC(npc, mapID, x, y)
		}
	}
	w.sendMapContents(p)
	w.enterZone(p)
	if foe := w.players[p.DuelTarget]; p.InDuel && foe != nil && foe.MapID != p.MapID {
		w.cancelDuel(p)
	}
}

func (w *World) sendMapChange(p *Player) {
	wr := proto.NewWriter(8)
	wr.WriteI32(int32(p.MapID))
	wr.WriteI16(int16(p.X))
	wr.WriteI16(int16(p.Y))
	w.sendTo(p, proto.MsgSMapChange, wr.Bytes())
}

func (w *World) sendMoveAck(p *Player, seq uint16) {
	wr := proto.NewWriter(9)
	wr.WriteU16(seq)
	wr.WriteU16(uint16(p.MapID))
	wr.WriteI16(int16(p.X))
	wr.WriteI16(int16(p.Y))
	wr.WriteU8(p.Heading)
	w.sendTo(p, proto.MsgSMoveAck, wr.Bytes())
}

// sendMapContents sends everything in view afresh. Use it after a packet that
// makes the client forget what it was showing.
func (w *World) sendMapContents(p *Player) {
	p.seen = make(map[int32]bool)
	p.seenItems = make(map[int16]bool)
	w.lookAround(p)
	if m := w.gameData.GetMap(p.MapID); w.raining || (m != nil && m.Rain) {
		w.sendTo(p, proto.MsgSRainOn, nil)
	} else {
		w.sendTo(p, proto.MsgSRainOff, nil)
	}
	w.sendQuestIndicators(p)
	w.sendSignsForMap(p)
}

// handleUnstuck (F1) frees a player who is walled in. If they can already walk
// around, it only resends the map, which fixes a client that has lost sync.
func (w *World) handleUnstuck(p *Player) {
	if p.CarriedByID != 0 {
		return
	}
	if w.reachable(p.MapID, p.X, p.Y) >= unstuckRegionCap {
		w.sendMapChange(p)
		w.sendMapContents(p)
		return
	}
	for radius := 1; radius <= 10; radius++ {
		for dy := -radius; dy <= radius; dy++ {
			for dx := -radius; dx <= radius; dx++ {
				if iabs(dx) != radius && iabs(dy) != radius {
					continue // only the perimeter of each ring
				}
				nx, ny := p.X+dx, p.Y+dy
				if w.isTileWalkable(p.MapID, nx, ny) && w.reachable(p.MapID, nx, ny) >= unstuckRegionCap {
					w.warpPlayer(p, p.MapID, nx, ny)
					return
				}
			}
		}
	}
	w.sendTo(p, proto.MsgSServerMsg, buildServerMsg("Teleporting to spawn..."))
	w.loseLoad(p)
	w.warpPlayer(p, w.cfg.SpawnMap, w.cfg.SpawnX, w.cfg.SpawnY)
}

// reachable counts tiles that can be walked to from (x, y), up to unstuckRegionCap.
func (w *World) reachable(mapID, x, y int) int {
	seen := map[[2]int]bool{{x, y}: true}
	queue := [][2]int{{x, y}}
	for i := 0; i < len(queue) && len(queue) < unstuckRegionCap; i++ {
		for dir := uint8(1); dir <= 4; dir++ {
			dx, dy := wanderDelta(dir)
			n := [2]int{queue[i][0] + dx, queue[i][1] + dy}
			if !seen[n] && w.isTileWalkable(mapID, n[0], n[1]) {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return len(queue)
}
