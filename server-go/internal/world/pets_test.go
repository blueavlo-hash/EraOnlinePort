package world

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

func petCmd(w *World, p *Player, cmd, which int, text string) []packet {
	wr := proto.NewWriter(32)
	wr.WriteU8(uint8(cmd))
	wr.WriteU8(uint8(which))
	wr.WriteStr(text)
	drain(p)
	w.handlePet(p, wr.Bytes())
	return drain(p)
}

func withPet(t *testing.T, species int) (*World, *Player, *db.PetData) {
	w := realWorld(t)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	p.MaxHP, p.HP = 1000, 1000
	pet := w.keepPet(p, species, 1)
	w.bringPet(p, pet)
	return w, p, pet
}

func TestPetData(t *testing.T) {
	w := realWorld(t)
	for id, k := range w.gameData.Pets {
		npc, obj := w.gameData.GetNPC(id), w.gameData.GetObject(k.Obj)
		if npc == nil || !npc.Tameable || obj == nil || obj.Pet != id || k.HP < 1 || len(k.Food) == 0 || k.Dmg[0] > k.Dmg[1] {
			t.Errorf("pet %d %s is not set up right", id, k.Name)
		}
		for _, f := range k.Food {
			if w.gameData.GetObject(f) == nil {
				t.Errorf("%s eats unknown object %d", k.Name, f)
			}
		}
	}
	for id, n := range w.gameData.NPCs {
		if n.Tameable && w.gameData.Pets[id] == nil {
			t.Errorf("%s can be tamed but not kept", n.Name)
		}
	}
}

func TestPetNames(t *testing.T) {
	for in, want := range map[string]string{"  silver  wind ": "Silver wind", "O'Malley": "O'Malley", "x": "", "--": "", "Bob<b>": "", "abcdefghijklmnopq": "", "Bob2": ""} {
		if got := petName(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
	w, p, pet := withPet(t, 518)
	petCmd(w, p, petRename, 0, "thunder")
	if pet.Name != "Thunder" || w.npcs[p.petID].Def.Name != "Thunder" || w.gameData.GetNPC(518).Name != "a horse" {
		t.Fatal("not renamed", pet.Name)
	}
}

func TestRiding(t *testing.T) {
	w, p, pet := withPet(t, 518)
	petCmd(w, p, petRide, 0, "")
	if p.mount != 518 || p.petID != 0 || !pet.Out {
		t.Fatal("not riding")
	}
	for i := 0; i < 5; i++ {
		w.tickPets(p)
	}
	if p.petID != 0 {
		t.Fatal("a second horse appeared")
	}
	x := p.X
	w.tryMove(p, 2)
	if p.X != x+1 || p.mount == 0 {
		t.Fatal("cannot ride about")
	}
	w.hurtPlayer(p, 50, nil, "x")
	if p.mount == 0 {
		t.Fatal("thrown by a scratch")
	}
	w.hurtPlayer(p, 150, nil, "x")
	if p.mount != 0 || w.npcs[p.petID] == nil || w.npcs[p.petID].pet != pet {
		t.Fatal("not thrown by a hard blow, or the horse is lost")
	}
	p.InCombat = true
	petCmd(w, p, petRide, 0, "")
	if p.mount != 0 {
		t.Fatal("mounted in a fight")
	}
	p.InCombat = false
	petCmd(w, p, petRide, 0, "")
	w.begin(p, SkillHiding, 3, "", func() {})
	if p.mount != 0 {
		t.Fatal("works from the saddle")
	}
	n := 0
	for _, npc := range w.npcs {
		n += int(b2u(npc.OwnerID == p.InstanceID))
	}
	if n != 1 {
		t.Fatal("horses:", n)
	}
	w2, p2, _ := withPet(t, 516)
	petCmd(w2, p2, petRide, 0, "")
	if p2.mount != 0 {
		t.Fatal("rode a chicken")
	}
}

func TestPetFightsLearnsAndRecovers(t *testing.T) {
	w, p, pet := withPet(t, 531)
	foe := monster(w, 20, 50, 53, 100000)
	foe.Target = p.InstanceID
	ticks(w, 200)
	if pet.Level == 1 && pet.XP == 0 || foe.HP == foe.MaxHP {
		t.Fatal("it does not fight or learn")
	}
	npc := w.npcs[p.petID]
	if npc == nil {
		t.Fatal("gone")
	}
	w.hurtNPC(nil, npc, 100000)
	if len(p.Pets) != 1 || p.petID != 0 || !down(pet) {
		t.Fatal("should be recovering")
	}
	w.tickPets(p)
	petCmd(w, p, petRide, 0, "")
	if p.petID != 0 || p.mount != 0 {
		t.Fatal("back too soon")
	}
	w.removeNPC(foe)
	p.InCombat = false
	pet.DownUntil = time.Now().Unix() - 1
	w.tickPets(p)
	if p.petID == 0 || pet.HP < petMaxHP(w.gameData.Pets[531], pet.Level)/2 {
		t.Fatal("does not come back", pet.HP)
	}
}

func TestMonstersTurnOnPets(t *testing.T) {
	w, p, _ := withPet(t, 531)
	foe := monster(w, 20, 50, 53, 100000)
	foe.Target = p.InstanceID
	for i := 0; i < 2000; i++ {
		ticks(w, 1)
		if npc := w.npcs[p.petID]; npc == nil || npc.HP < npc.MaxHP {
			return
		}
	}
	t.Fatal("nothing ever hits the pet")
}

func TestPetOrders(t *testing.T) {
	w, p, pet := withPet(t, 518)
	npc := w.npcs[p.petID]
	petCmd(w, p, petStay, 0, "")
	x, y := npc.X, npc.Y
	p.X += 8
	ticks(w, 30)
	if npc.X != x || npc.Y != y {
		t.Fatal("told to stay, but moved")
	}
	petCmd(w, p, petStay, 0, "")
	ticks(w, 60)
	if dist(npc.X, npc.Y, p.X, p.Y) > 3 {
		t.Fatal("does not follow")
	}
	petCmd(w, p, petPeace, 0, "")
	foe := monster(w, 20, p.X, p.Y+3, 100000)
	foe.Target = p.InstanceID
	ticks(w, 40)
	if foe.HP != foe.MaxHP {
		t.Fatal("told not to fight, but did")
	}
	w.removeNPC(foe)
	p.InCombat = false
	petCmd(w, p, petCall, 0, "")
	if pet.Out || p.petID != 0 {
		t.Fatal("still here")
	}
	petCmd(w, p, petCall, 0, "")
	if !pet.Out || p.petID == 0 {
		t.Fatal("does not come")
	}
	w.npcs[p.petID].HP = 10
	give(t, w, p, 99, 2)
	petCmd(w, p, petFeed, 0, "")
	petCmd(w, p, petFeed, 0, "")
	if pet.HP <= 10 || pet.XP != 5 || p.Inventory[0] == nil || p.Inventory[0].Amount != 1 {
		t.Fatal("feeding went wrong", pet.HP, pet.XP)
	}
	petCmd(w, p, petFree, 0, "")
	if len(p.Pets) != 0 || p.petID != 0 {
		t.Fatal("not set free")
	}
	for _, c := range []int{0, 1, 5, 9, 200} {
		petCmd(w, p, c, 3, "x") // nothing there
	}
}

func TestPetOnALead(t *testing.T) {
	w, p, pet := withPet(t, 518)
	pet.Level = 12
	petCmd(w, p, petRide, 0, "")
	petCmd(w, p, petLead, 0, "")
	if len(p.Pets) != 0 || p.mount != 0 || p.Inventory[0] == nil || p.Inventory[0].Enchant != 11 {
		t.Fatal("not on a lead")
	}
	p.InCombat = true
	w.handleUseItem(p, []byte{0})
	if len(p.Pets) != 0 || p.Inventory[0] == nil {
		t.Fatal("taken off the lead in a fight")
	}
	p.InCombat = false
	w.handleUseItem(p, []byte{0})
	if len(p.Pets) != 1 || p.Pets[0].Level != 12 || p.Inventory[0] != nil || p.petID == 0 {
		t.Fatal("not taken off it")
	}
	for i := 0; i < 4; i++ {
		give(t, w, p, w.gameData.Pets[516].Obj, 1)
	}
	for i := 0; i < 4; i++ {
		for j := range p.Inventory {
			if p.Inventory[j] != nil {
				w.handleUseItem(p, []byte{byte(j)})
				break
			}
		}
	}
	left := 0
	for _, s := range p.Inventory {
		if s != nil {
			left += s.Amount
		}
	}
	if len(p.Pets) != 3 || left != 2 {
		t.Fatal("room for three, has", len(p.Pets), "left over", left)
	}
	full := len(p.Pets)
	w.addNPC(w.gameData.GetNPC(516), 20, 51, 50)
	use(w, p, SkillAnimalTaming, 51, 50)
	if len(p.Pets) != full {
		t.Fatal("tamed one too many")
	}
}

func TestBuyingAHorse(t *testing.T) {
	w := realWorld(t)
	def := w.gameData.GetNPC(536)
	if def == nil || !def.Vendor {
		t.Fatal("no stable keeper")
	}
	obj := w.gameData.GetObject(w.gameData.Pets[518].Obj)
	p := hero(w, 1, ClassWarrior, 20, 50, 50)
	if buy, sell := obj.Value, sellPrice(p, obj); sell*3 > buy {
		t.Fatalf("a shop pays %d for a %d gold horse", sell, buy)
	}
}

func TestPetsAreSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.db")
	d, err := db.Open(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx := context.Background()
	if err := d.CreateAccount(ctx, "petkeeper", "secret"); err != nil {
		t.Fatal(err)
	}
	if err := d.CreateChar(ctx, 1, "Keeper", 1, 1, 1, 1, 5, 5); err != nil {
		t.Fatal(err)
	}
	c, err := d.LoadChar(ctx, 1, "Keeper")
	if err != nil {
		t.Fatal(err)
	}
	want := db.PetData{Species: 518, Name: "Thunder", Level: 7, XP: 33, HP: 80, Out: true, Stay: true, Peaceful: true, DownUntil: 99}
	c.Pets = []*db.PetData{&want, {Species: 516, Name: "Nugget", Level: 1, HP: 3}}
	for i := 0; i < 2; i++ {
		if err := d.SaveChar(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if c, err = d.LoadChar(ctx, 1, "Keeper"); err != nil || len(c.Pets) != 2 || *c.Pets[0] != want || c.Pets[1].Name != "Nugget" {
		t.Fatal("pets were not kept", err, c.Pets)
	}
}

func TestPetsStandBesideTheirOwner(t *testing.T) {
	w, p, _ := withPet(t, 531)
	npc := w.npcs[p.petID]
	w.placeNPC(npc, p.MapID, p.X, p.Y)
	foe := monster(w, 20, 50, 51, 100000)
	foe.Target = p.InstanceID
	ticks(w, 2)
	on := 0
	for i := 0; i < 60; i++ {
		ticks(w, 1)
		on += int(b2u(npc.X == p.X && npc.Y == p.Y))
	}
	if on > 3 { // passing through is fine, staying is not
		t.Fatal("standing on its owner for", on)
	}
	if foe.HP == foe.MaxHP {
		t.Fatal("does not fight from there")
	}
}
