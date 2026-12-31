package world

import (
	"encoding/binary"
	"io"
	"log/slog"
	"testing"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

type packet struct {
	typ     uint16
	payload []byte
}

func drain(p *Player) (out []packet) {
	for {
		select {
		case b := <-p.Send:
			out = append(out, packet{binary.BigEndian.Uint16(b[4:]), b[8 : len(b)-16]})
		default:
			return out
		}
	}
}

func count(pkts []packet, typ uint16) (n int) {
	for _, p := range pkts {
		if p.typ == typ {
			n++
		}
	}
	return n
}

func grass(tiles map[string]gamedata.MapTile) map[string]gamedata.MapTile {
	if tiles == nil {
		tiles = map[string]gamedata.MapTile{}
	}
	tiles["50,50"] = gamedata.MapTile{Layers: [3]int{1, 0, 0}}
	return tiles
}

// Map 10 (north) and 11 (south) are neighbours. 12 is empty. 13 is an interior
// with no exits of its own.
func testWorld() *World {
	gd := &gamedata.GameData{Maps: map[int]*gamedata.MapData{
		1: {ID: 1, EastExit: 10, Tiles: grass(nil)},
		10: {ID: 10, SouthExit: 11, EastExit: 12, WestExit: 1, Tiles: grass(map[string]gamedata.MapTile{
			"20,20": {ExitMap: 13, ExitX: 5, ExitY: 6},
			"30,30": {Blocked: true},
		})},
		11: {ID: 11, NorthExit: 10, WestExit: 1, Tiles: grass(map[string]gamedata.MapTile{"2,77": {Blocked: true}})},
		12: {ID: 12, WestExit: 10, Tiles: map[string]gamedata.MapTile{}},
		13: {ID: 13, Tiles: grass(nil)},
	}}
	return New(Config{TickRateMS: 250, CombatTickMS: 4000, SpawnMap: 10, SpawnX: 50, SpawnY: 50},
		nil, gd, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func addPlayer(w *World, id int32, mapID, x, y int) *Player {
	p := &Player{sendKey: make([]byte, 16)}
	p.FromCharData(&db.CharData{MapID: mapID, PosX: x, PosY: y, HP: 100, MaxHP: 100, Level: 1},
		uint64(id), id, make(chan []byte, 256))
	w.players[id] = p
	return p
}

func move(w *World, p *Player, dir uint8, seq, from, to int, throttled bool) []packet {
	wr := proto.NewWriter(7)
	wr.WriteU8(dir)
	wr.WriteU16(uint16(seq))
	wr.WriteU16(uint16(from))
	wr.WriteU16(uint16(to))
	w.handleMove(p, wr.Bytes(), throttled)
	return drain(p)
}

func wantAt(t *testing.T, p *Player, mapID, x, y int) {
	t.Helper()
	if p.MapID != mapID || p.X != x || p.Y != y {
		t.Fatalf("player at map %d (%d,%d), want map %d (%d,%d)", p.MapID, p.X, p.Y, mapID, x, y)
	}
}

func wantAck(t *testing.T, pkts []packet, seq int, p *Player) {
	t.Helper()
	last := pkts[len(pkts)-1]
	r := proto.NewReader(last.payload)
	s, _ := r.ReadU16()
	m, _ := r.ReadU16()
	x, _ := r.ReadI16()
	y, _ := r.ReadI16()
	if last.typ != proto.MsgSMoveAck || int(s) != seq || int(m) != p.MapID || int(x) != p.X || int(y) != p.Y {
		t.Fatalf("bad ack: type %04X seq %d map %d (%d,%d)", last.typ, s, m, x, y)
	}
}

func TestMoveIsAlwaysAcked(t *testing.T) {
	w := testWorld()
	p := addPlayer(w, 1, 10, 30, 29)
	wantAck(t, move(w, p, 3, 1, 10, 10, false), 1, p) // blocked tile
	wantAt(t, p, 10, 30, 29)
	wantAck(t, move(w, p, 2, 2, 10, 10, false), 2, p)
	wantAt(t, p, 10, 31, 29)
	wantAck(t, move(w, p, 2, 3, 10, 10, true), 3, p) // over the rate limit
	wantAt(t, p, 10, 31, 29)
	applyStatusEffect(p, FXRoot, 2, 0)
	wantAck(t, move(w, p, 2, 4, 10, 10, false), 4, p)
	wantAt(t, p, 10, 31, 29)
}

func TestEdgeCrossing(t *testing.T) {
	w := testWorld()
	p := addPlayer(w, 1, 10, 40, 99)
	pkts := move(w, p, 3, 1, 10, 11, false)
	wantAt(t, p, 11, 40, 2)
	if count(pkts, proto.MsgSMapChange) != 1 {
		t.Fatal("want exactly one map change")
	}
	wantAck(t, pkts, 1, p)
}

// The client thinks it crossed but the server refuses: it must be sent home with
// the map contents, and steps it already took on the wrong map must be dropped.
func TestRefusedCrossingResyncsOnce(t *testing.T) {
	w := testWorld()
	addPlayer(w, 2, 10, 60, 60)
	p := addPlayer(w, 1, 10, 40, 99)
	pkts := move(w, p, 3, 1, 10, 11, true)
	wantAt(t, p, 10, 40, 99)
	if count(pkts, proto.MsgSMapChange) != 1 || count(pkts, proto.MsgSSetChar) != 1 {
		t.Fatal("want a map change and the other player")
	}
	pkts = move(w, p, 3, 2, 11, 11, false)
	wantAt(t, p, 10, 40, 99)
	if count(pkts, proto.MsgSMapChange) != 0 {
		t.Fatal("stale step caused another resync")
	}
	wantAck(t, pkts, 2, p)
}

func TestClosedEdges(t *testing.T) {
	w := testWorld()
	p := addPlayer(w, 1, 10, 99, 40)
	move(w, p, 2, 1, 10, 10, false) // east neighbour is an empty map
	wantAt(t, p, 10, 100, 40)

	p.X, p.Y = 77, 99
	move(w, p, 3, 2, 10, 10, false) // landing tile is blocked
	wantAt(t, p, 10, 77, 100)

	p.X, p.Y = 2, 40
	move(w, p, 4, 3, 10, 1, false) // map 1 points back, so this one is real
	wantAt(t, p, 1, 99, 40)

	p.MapID, p.X, p.Y = 11, 2, 40
	move(w, p, 4, 4, 11, 11, false) // map 1 as filler
	wantAt(t, p, 11, 1, 40)
}

func TestDoorIntoInteriorWithoutExits(t *testing.T) {
	w := testWorld()
	w.signs = nil
	p := addPlayer(w, 1, 10, 20, 19)
	carried := addPlayer(w, 2, 10, 20, 19)
	p.CarryingID, carried.CarriedByID = 2, 1
	w.spawnGroundItem(13, 7, 7, 1, 1)
	pkts := move(w, p, 3, 1, 10, 10, false)
	wantAt(t, p, 13, 5, 6)
	wantAt(t, carried, 13, 5, 6)
	if count(pkts, proto.MsgSGroundItemAdd) != 1 {
		t.Fatal("ground items not sent on arrival")
	}
}

func TestUnstuck(t *testing.T) {
	w := testWorld()
	p := addPlayer(w, 1, 10, 50, 50)
	w.handleUnstuck(p)
	wantAt(t, p, 10, 50, 50)
	if count(drain(p), proto.MsgSMapChange) != 1 {
		t.Fatal("want a resync")
	}
	for _, k := range []string{"49,50", "51,50", "50,49", "50,51"} {
		w.gameData.Maps[10].Tiles[k] = gamedata.MapTile{Blocked: true}
	}
	w.handleUnstuck(p)
	if w.reachable(p.MapID, p.X, p.Y) < unstuckRegionCap {
		t.Fatalf("still walled in at (%d,%d)", p.X, p.Y)
	}
}

func TestDroppedPacketKeepsSequence(t *testing.T) {
	w := testWorld()
	p := addPlayer(w, 1, 10, 50, 50)
	p.Send = make(chan []byte, 1)
	w.sendTo(p, proto.MsgSServerMsg, nil)
	w.sendTo(p, proto.MsgSServerMsg, nil)
	if p.SendSeq != 1 {
		t.Fatalf("SendSeq = %d after one delivered packet", p.SendSeq)
	}
}

// Execute and Mana Sap on an NPC used to dereference a nil target and take the
// server down.
func TestSkillsOnNPCDoNotPanic(t *testing.T) {
	for skill := range skillEffectMap {
		w := testWorld()
		p := addPlayer(w, 1, 10, 50, 50)
		p.MaxMP = 100
		npc := NewNPC(10001, &gamedata.NPCData{Name: "Rat", MinHP: 100000, MaxHP: 100000}, 10, 50, 51)
		w.npcs[10001] = npc
		for i := 0; i < 50; i++ {
			p.CombatCooldown = 0
			npc.HP = npc.MaxHP / 10
			wr := proto.NewWriter(5)
			wr.WriteI32(10001)
			wr.WriteU8(uint8(skill))
			w.handleAttack(p, wr.Bytes())
			drain(p)
		}
	}
	if _, _, bonus, _ := resolveSkillEffect("execute", 10, nil, targetVitals{HP: 20, MaxHP: 100}); bonus != 10 {
		t.Fatalf("execute bonus = %d, want 10", bonus)
	}
}

func TestGuardSurvivesPanic(t *testing.T) {
	testWorld().guard("test", func() { panic("boom") })
}

// Every door and edge in the shipped maps must land somewhere usable.
func TestShippedMapExits(t *testing.T) {
	gd, err := gamedata.Load("../../../EraOnline/data")
	if err != nil {
		t.Skip("game data not available: ", err)
	}
	w := New(Config{TickRateMS: 250, SpawnMap: 81, SpawnX: 50, SpawnY: 49}, nil, gd,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	doors := 0
	for id, m := range gd.Maps {
		for key, tile := range m.Tiles {
			if tile.ExitMap == 0 {
				continue
			}
			doors++
			d := gd.GetMap(tile.ExitMap)
			if d == nil || !d.HasGroundTiles() || !w.isTileWalkable(tile.ExitMap, tile.ExitX, tile.ExitY) {
				t.Errorf("map %d tile %s: unusable door to map %d (%d,%d)", id, key, tile.ExitMap, tile.ExitX, tile.ExitY)
			}
		}
	}
	if doors != 56 {
		t.Errorf("loaded %d doors, want 56", doors)
	}
}
