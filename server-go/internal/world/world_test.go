package world

import (
	"context"
	"io"
	"log/slog"
	"math/rand"
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// fullWorld is the shipped game with a real database behind it.
func fullWorld(t *testing.T) *World {
	t.Helper()
	gd, err := gamedata.Load("../../../EraOnline/data")
	if err != nil {
		t.Fatal(err)
	}
	store, err := db.Open(t.TempDir()+"/t.db", 2)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	w := New(Config{TickRateMS: 250, CombatTickMS: 4000, SpawnMap: 81, SpawnX: 50, SpawnY: 49, DayLengthSeconds: 7200},
		store, gd, slog.New(slog.NewTextHandler(io.Discard, nil)))
	w.spawnAllNPCs()
	w.spawnHardcodedNPCs()
	w.initBossTimers()
	return w
}

func join(t *testing.T, w *World, conn uint64, name string, class, mapID, x, y int) *Player {
	t.Helper()
	ctx := context.Background()
	acc, err := w.db.VerifyAccount(ctx, name, "password1")
	if err != nil {
		if err = w.db.CreateAccount(ctx, name, "password1"); err != nil {
			t.Fatal(err)
		}
		if acc, err = w.db.VerifyAccount(ctx, name, "password1"); err != nil {
			t.Fatal(err)
		}
		if err = w.db.CreateChar(ctx, acc.ID, name, class, 1, 1, mapID, x, y); err != nil {
			t.Fatal(err)
		}
	}
	cd, err := w.db.LoadChar(ctx, acc.ID, name)
	if err != nil {
		t.Fatal(err)
	}
	ch := make(chan []byte, 4096)
	go func() {
		for range ch {
		}
	}()
	w.handleMsg(ClientMsg{ConnID: conn, JoinInfo: &JoinInfo{AccountID: acc.ID, Username: name, CharData: cd,
		SessionKey: make([]byte, 16), SendCh: ch}})
	return w.players[w.connToInstance[conn]]
}

func TestSaveAndRejoin(t *testing.T) {
	w := fullWorld(t)
	join(t, w, 9, "other", ClassMage, 81, 51, 49)
	p := join(t, w, 1, "saver", ClassWarrior, 81, 50, 49)
	sword := give(t, w, p, 3, 1)
	p.Inventory[sword].Enchant = 2
	p.BankItems[4] = &db.InventorySlot{Slot: 4, ObjIndex: 59, Amount: 1, Enchant: 3}
	p.Gold, p.BankGold = 1234, 777
	p.Skills[SkillMagery] = &db.SkillSlot{Level: 80}
	w.handleMsg(ClientMsg{ConnID: 1, MsgType: proto.MsgCUseItem, Payload: []byte{uint8(give(t, w, p, 327, 1))}})
	p.Skills[SkillMining] = &db.SkillSlot{Level: 33}
	mapID, x, y := w.gameData.Place(28, 60, 51)
	w.relocate(p, mapID, x, y)
	w.handleMsg(ClientMsg{ConnID: 1, LeaveConn: true})

	// The database keeps the original map numbers.
	acc, _ := w.db.VerifyAccount(context.Background(), "saver", "password1")
	if cd, err := w.db.LoadChar(context.Background(), acc.ID, "saver"); err != nil || cd.MapID != 28 || cd.PosX != 60 || cd.PosY != 51 {
		t.Fatalf("saved %+v, %v", cd, err)
	}
	p = join(t, w, 2, "saver", ClassWarrior, 0, 0, 0)
	if p.MapID != mapID || p.X != x || p.Y != y {
		t.Errorf("back at %d:%d,%d", p.MapID, p.X, p.Y)
	}
	if s := p.Inventory[sword]; s == nil || s.ObjIndex != 3 || s.Enchant != 2 {
		t.Errorf("sword: %+v", s)
	}
	if s := p.BankItems[4]; s == nil || s.ObjIndex != 59 || s.Enchant != 3 {
		t.Errorf("bank: %+v", s)
	}
	if p.Gold < 1234 || p.BankGold != 777 { // the daily reward may add to it
		t.Errorf("gold %d bank %d", p.Gold, p.BankGold)
	}
	if !p.knowsSpell(17) || !p.knowsAbility(basicAttackID) || p.getSkillLevel(SkillMining) != 33 {
		t.Errorf("spells %v abilities, mining %d", p.Spells, p.getSkillLevel(SkillMining))
	}
}

// Every outdoor map must be reachable on foot from where players start, and
// walking from one to the next must not be a map change.
func TestOneWorld(t *testing.T) {
	w := fullWorld(t)
	world := w.gameData.World
	if world == nil || len(world.Cells) != 172 {
		t.Fatal("no world")
	}
	for id := range world.Cells {
		m, x, y := w.gameData.Place(id, 1, 100)
		if a, b, c := w.gameData.Unplace(m, x, y); m != world.ID || a != id || b != 1 || c != 100 {
			t.Fatalf("map %d goes to %d:%d,%d and back to %d:%d,%d", id, m, x, y, a, b, c)
		}
	}
	type spot struct{ x, y int }
	start := spot{w.cfg.SpawnX, w.cfg.SpawnY}
	seen, queue := map[spot]bool{start: true}, []spot{start}
	zones := map[int]bool{}
	for i := 0; i < len(queue); i++ {
		at := queue[i]
		zones[w.gameData.Zone(world.ID, at.x, at.y).ID] = true
		for dir := uint8(1); dir <= 4; dir++ {
			dx, dy := wanderDelta(dir)
			n := spot{at.x + dx, at.y + dy}
			if !seen[n] && w.isTileWalkable(world.ID, n.x, n.y) {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	if len(zones) != len(world.Cells) {
		t.Errorf("only %d of %d maps can be walked to", len(zones), len(world.Cells))
	}

	p := join(t, w, 1, "walker", ClassWarrior, 28, 98, 51)
	fromX := p.X
	for i := 0; i < 5; i++ {
		w.tryMove(p, 2)
	}
	if p.MapID != world.ID || p.X != fromX+5 || p.zone != 30 {
		t.Errorf("walked to %d:%d,%d zone %d", p.MapID, p.X, p.Y, p.zone)
	}
}

// TestRandomMessages throws nonsense at a full world. Nothing may panic, and no
// player may end up with an impossible state.
func TestRandomMessages(t *testing.T) {
	w := fullWorld(t)
	rng := rand.New(rand.NewSource(7))
	spots := [][3]int{{81, 50, 49}, {81, 51, 49}, {3, 28, 45}, {3, 35, 25}, {100, 30, 46}, {80, 40, 46}, {28, 98, 51}, {28, 97, 51}}
	var ps []*Player
	for i, s := range spots {
		p := join(t, w, uint64(i+1), "fuzz"+string(rune('a'+i)), 1+i%4, s[0], s[1], s[2])
		p.Level, p.Gold = 30, 100000
		for _, o := range []int{32, 154, 181, 114, 28, 59, 23, 117, 286, 327} {
			w.giveItem(p, o, 40)
		}
		for a := range w.gameData.Abilities {
			p.Abilities = append(p.Abilities, a)
		}
		for sp := range w.gameData.Spells {
			p.Spells = append(p.Spells, sp)
		}
		ps = append(ps, p)
	}
	var npcs []int32
	for id := range w.npcs {
		npcs = append(npcs, id)
	}
	types := []uint16{}
	for m := uint16(0x0030); m < 0x0400; m++ {
		types = append(types, m)
	}
	started := time.Now()
	for n := 0; n < 150000 && time.Since(started) < 8*time.Second; n++ {
		p := ps[rng.Intn(len(ps))]
		wr := proto.NewWriter(32)
		for k := rng.Intn(5); k >= 0; k-- {
			switch rng.Intn(7) {
			case 0:
				wr.WriteI32(ps[rng.Intn(len(ps))].InstanceID)
			case 1:
				near := npcs[rng.Intn(len(npcs))]
				for id, npc := range w.npcs {
					if npc.MapID == p.MapID {
						near = id
						break
					}
				}
				wr.WriteI32(near)
			case 2:
				wr.WriteU8(uint8(rng.Intn(30)))
			case 3:
				wr.WriteI16(int16(rng.Intn(1 << 16)))
			case 4:
				wr.WriteI32(int32(rng.Uint32()))
			case 5:
				wr.WriteStr("fuzza")
			case 6:
				wr.WriteU8(uint8(rng.Intn(256)))
			}
		}
		w.handleMsg(ClientMsg{ConnID: p.ConnID, MsgType: types[rng.Intn(len(types))], Payload: wr.Bytes()})
		if n%40 == 0 {
			w.tick(1)
			for _, p := range ps {
				p.CombatCooldown = 0
				if p.Stamina < 50 {
					p.Stamina = 50
				}
			}
		}
		if p.Gold < 0 || p.BankGold < 0 || p.HP > p.MaxHP || p.HP < 0 || p.Stamina < 0 || p.MP < 0 {
			t.Fatalf("impossible state after %d: gold %d bank %d hp %d/%d sta %d mp %d", n, p.Gold, p.BankGold, p.HP, p.MaxHP, p.Stamina, p.MP)
		}
		if !w.isTileWalkable(p.MapID, p.X, p.Y) {
			t.Fatalf("%s standing in a wall at %d:%d,%d", p.CharName, p.MapID, p.X, p.Y)
		}
		for _, s := range p.Inventory {
			if s != nil && (s.Amount <= 0 || w.gameData.GetObject(s.ObjIndex) == nil) {
				t.Fatalf("impossible item %+v", *s)
			}
		}
	}
	for i := range ps {
		w.handleMsg(ClientMsg{ConnID: uint64(i + 1), LeaveConn: true})
	}
}

// BenchmarkTick is one world tick with 50 players spread over the game.
func BenchmarkTick(b *testing.B) {
	gd, err := gamedata.Load("../../../EraOnline/data")
	if err != nil {
		b.Fatal(err)
	}
	w := New(Config{TickRateMS: 250, CombatTickMS: 4000, SpawnMap: 81, SpawnX: 50, SpawnY: 49, DayLengthSeconds: 7200},
		nil, gd, slog.New(slog.NewTextHandler(io.Discard, nil)))
	w.spawnAllNPCs()
	for i := 0; i < 50; i++ {
		mapID, x, y := gd.Place([]int{81, 3, 28, 100, 80}[i%5], 40+i%20, 40+i%15)
		hero(w, int32(i+1), ClassWarrior, mapID, x, y)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.tick(1)
	}
}
