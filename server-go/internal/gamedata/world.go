package gamedata

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
)

// MapSize is the width and height of one map file, in tiles.
const MapSize = 100

// Pos is a tile position on a map, counted from 1.
type Pos struct{ X, Y int }

// Tiles holds the tiles of one 100x100 map. It is stored packed, because the
// game has over two million of them.
type Tiles struct{ at []packedTile }

type packedTile struct {
	layers              [3]int32
	objAmt              int32
	exitMap             int16
	exitX, exitY        int16
	npc, obj            int16
	set, blocked, locks bool
}

// NewTiles makes the tiles of one map.
func NewTiles(tiles map[Pos]MapTile) *Tiles {
	t := &Tiles{at: make([]packedTile, MapSize*MapSize)}
	for pos, tile := range tiles {
		t.Set(pos, tile)
	}
	return t
}

func inMap(x, y int) bool { return x >= 1 && x <= MapSize && y >= 1 && y <= MapSize }

func (t *Tiles) Set(pos Pos, tile MapTile) {
	if !inMap(pos.X, pos.Y) {
		return
	}
	small := func(n int) int16 { return int16(min(max(n, math.MinInt16), math.MaxInt16)) }
	t.at[(pos.Y-1)*MapSize+pos.X-1] = packedTile{
		layers:  [3]int32{int32(tile.Layers[0]), int32(tile.Layers[1]), int32(tile.Layers[2])},
		objAmt:  int32(tile.ObjAmt),
		exitMap: small(tile.ExitMap), exitX: small(tile.ExitX), exitY: small(tile.ExitY),
		npc: small(tile.NPCIndex), obj: small(tile.ObjIndex),
		set: true, blocked: tile.Blocked, locks: tile.Locked,
	}
}

func (t *Tiles) Get(x, y int) (MapTile, bool) {
	if t == nil || !inMap(x, y) {
		return MapTile{}, false
	}
	p := &t.at[(y-1)*MapSize+x-1]
	if !p.set {
		return MapTile{}, false
	}
	return MapTile{
		Layers:  [3]int{int(p.layers[0]), int(p.layers[1]), int(p.layers[2])},
		ObjAmt:  int(p.objAmt),
		ExitMap: int(p.exitMap), ExitX: int(p.exitX), ExitY: int(p.exitY),
		NPCIndex: int(p.npc), ObjIndex: int(p.obj),
		Blocked: p.blocked, Locked: p.locks,
	}, true
}

// Each calls fn for every tile the map has data for.
func (t *Tiles) Each(fn func(Pos, MapTile)) {
	for y := 1; y <= MapSize; y++ {
		for x := 1; x <= MapSize; x++ {
			if tile, ok := t.Get(x, y); ok {
				fn(Pos{x, y}, tile)
			}
		}
	}
}

// World is the layout of the big outdoor map. It is put together from many map
// files, listed in world_layout.json. Map files and the database keep using the
// original map numbers and 1-100 positions; Place and Unplace convert.
type World struct {
	ID      int            `json:"id"`
	Columns int            `json:"columns"`
	Rows    int            `json:"rows"`
	Cells   map[int][2]int `json:"cells"` // map ID -> column, row
	Alias   map[int]int    `json:"alias"` // map ID whose place is taken by another map
	Open    [][3]int       `json:"open"`  // map, x, y: blocked in the file, open here
	at      map[[2]int]*MapData
}

// loadWorld joins the outdoor maps together, if there is a layout file.
func (gd *GameData) loadWorld(dir string) error {
	path := filepath.Join(dir, "world_layout.json")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil
	}
	w := &World{at: map[[2]int]*MapData{}}
	if err := loadJSON(path, w); err != nil {
		return err
	}
	for id, cell := range w.Cells {
		m := gd.Maps[id]
		if m == nil || cell[0] < 0 || cell[0] >= w.Columns || cell[1] < 0 || cell[1] >= w.Rows || w.at[cell] != nil {
			return fmt.Errorf("bad cell for map %d", id)
		}
		w.at[cell] = m
	}
	for _, o := range w.Open {
		if tile, ok := gd.Maps[o[0]].Tile(o[1], o[2]); ok {
			tile.Blocked = false
			gd.Maps[o[0]].Tiles.Set(Pos{o[1], o[2]}, tile)
		}
	}
	gd.World = w
	gd.Maps[w.ID] = &MapData{ID: w.ID, world: w}

	// Doors and hand-placed NPCs lead to where those places are now.
	for _, m := range gd.Maps {
		if m.world != nil {
			continue
		}
		m.Tiles.Each(func(pos Pos, tile MapTile) {
			if tile.ExitMap > 0 {
				tile.ExitMap, tile.ExitX, tile.ExitY = gd.Place(tile.ExitMap, tile.ExitX, tile.ExitY)
				m.Tiles.Set(pos, tile)
			}
		})
	}
	return nil
}

// Place converts a position on an original map to where it is in the game.
func (gd *GameData) Place(mapID, x, y int) (int, int, int) {
	w := gd.World
	if w == nil {
		return mapID, x, y
	}
	if to := w.Alias[mapID]; to != 0 {
		mapID = to
	}
	if cell, ok := w.Cells[mapID]; ok {
		return w.ID, cell[0]*MapSize + x, cell[1]*MapSize + y
	}
	return mapID, x, y
}

// Unplace is the opposite of Place.
func (gd *GameData) Unplace(mapID, x, y int) (int, int, int) {
	if m := gd.Zone(mapID, x, y); m != nil && m.ID != mapID {
		return m.ID, (x-1)%MapSize + 1, (y-1)%MapSize + 1
	}
	return mapID, x, y
}

// Zone is the original map a position belongs to, or nil if there is none.
func (gd *GameData) Zone(mapID, x, y int) *MapData {
	m := gd.Maps[mapID]
	if m == nil || m.world == nil {
		return m
	}
	return m.world.zone(x, y)
}

func (w *World) zone(x, y int) *MapData {
	if x < 1 || y < 1 {
		return nil
	}
	return w.at[[2]int{(x - 1) / MapSize, (y - 1) / MapSize}]
}
