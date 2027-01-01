package world

import (
	"fmt"
	"strings"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Pets are animals a player keeps for good. They have a name, learn as they
// fight, and some carry their owner. One is out at a time; the others wait and
// heal. What each kind is like is in data/pets.json.

const (
	petMaxLevel  = 20
	petDownTime  = 180 // seconds before a beaten pet is back on its feet
	petFeedWait  = 30 * time.Second
	petAngerTime = 16 // ticks a monster turns on the pet that hurt it
	petCombatDef = 2

	petCall, petRide, petStay, petPeace, petRename, petFeed, petLead, petFree = 1, 2, 3, 4, 5, 6, 7, 8
)

func petNeed(level int) int { return 40 * level }

func petMaxHP(k *gamedata.PetKind, level int) int { return k.HP * (94 + 6*level) / 100 }

// petSlots: how many animals a player can keep.
func petSlots(p *Player) int {
	lv := p.getSkillLevel(SkillAnimalTaming)
	return 3 + int(b2u(lv >= 50)) + int(b2u(lv >= 90))
}

// outPet is the pet that should be at the player's side, if any.
func (p *Player) outPet() *db.PetData {
	for _, pet := range p.Pets {
		if pet.Out {
			return pet
		}
	}
	return nil
}

func down(pet *db.PetData) bool { return pet.DownUntil > time.Now().Unix() }

// petDef is the creature a pet appears as.
func (w *World) petDef(pet *db.PetData) *gamedata.NPCData {
	k := w.gameData.Pets[pet.Species]
	def := gamedata.NPCData{}
	if base := w.gameData.GetNPC(pet.Species); base != nil {
		def = *base
	}
	def.Name = pet.Name
	def.MinHP = petMaxHP(k, pet.Level)
	def.MaxHP = def.MinHP
	def.MinDmg, def.MaxDmg = k.Dmg[0]*(95+5*pet.Level)/100, k.Dmg[1]*(95+5*pet.Level)/100
	def.Level = k.Need/3 + pet.Level
	def.Defense = petCombatDef + pet.Level/4
	def.Hostile, def.Attackable, def.Tameable = false, true, false
	return &def
}

// keepPet makes an animal a player's own. The caller checks there is room.
func (w *World) keepPet(p *Player, species, level int) *db.PetData {
	k := w.gameData.Pets[species]
	pet := &db.PetData{Species: species, Name: k.Name, Level: imax(1, imin(petMaxLevel, level))}
	pet.HP = petMaxHP(k, pet.Level)
	p.Pets = append(p.Pets, pet)
	return pet
}

// bringPet puts a pet beside its owner.
func (w *World) bringPet(p *Player, pet *db.PetData) {
	w.removePets(p)
	for _, other := range p.Pets {
		other.Out = other == pet
	}
	if down(pet) {
		return
	}
	npc := w.addPet(p, w.petDef(pet), 0)
	npc.pet = pet
	npc.HP = imax(1, imin(pet.HP, npc.MaxHP))
	p.petID = npc.InstanceID
	w.showLooks(npc)
}

// notePet writes the health of the pet that is out into what is saved.
func (w *World) notePet(p *Player) {
	if npc := w.npcs[p.petID]; npc != nil && npc.pet != nil {
		npc.pet.HP = npc.HP
	}
}

func (w *World) sendPets(p *Player) {
	w.notePet(p)
	wr := proto.NewWriter(64)
	wr.WriteU8(uint8(petSlots(p)))
	wr.WriteI32(p.petID)
	wr.WriteU8(uint8(len(p.Pets)))
	now := time.Now().Unix()
	for _, pet := range p.Pets {
		k := w.gameData.Pets[pet.Species]
		wr.WriteU16(uint16(pet.Species))
		wr.WriteStr(pet.Name)
		wr.WriteU8(uint8(pet.Level))
		wr.WriteU16(uint16(pet.XP))
		wr.WriteU16(uint16(petNeed(pet.Level)))
		wr.WriteU16(uint16(pet.HP))
		wr.WriteU16(uint16(petMaxHP(k, pet.Level)))
		wr.WriteU8(b2u(pet.Out) | b2u(pet.Stay)*2 | b2u(pet.Peaceful)*4 | b2u(pet.Out && p.mount != 0)*8)
		wr.WriteU16(uint16(imax(0, int(pet.DownUntil-now))))
	}
	w.sendTo(p, proto.MsgSPets, wr.Bytes())
}

// tickPets runs every 5 seconds: pets heal, and the one that should be out comes
// back after its owner logged in, died, or it was beaten.
func (w *World) tickPets(p *Player) {
	if len(p.Pets) == 0 {
		return
	}
	w.notePet(p)
	changed := false
	for _, pet := range p.Pets {
		max := petMaxHP(w.gameData.Pets[pet.Species], pet.Level)
		switch {
		case down(pet):
		case pet.HP <= 0:
			pet.HP, changed = max/2, true
			w.say(p, pet.Name+" is back on its feet.")
		case pet.HP < max && !(pet.Out && p.InCombat):
			pet.HP, changed = imin(max, pet.HP+imax(1, max/30)), true
			if npc := w.npcs[p.petID]; npc != nil && npc.pet == pet {
				npc.HP = pet.HP
				w.showLooks(npc)
			}
		}
	}
	if pet := p.outPet(); pet != nil && p.petID == 0 && p.mount == 0 && !down(pet) && p.HP > 0 && !p.Spectating {
		w.bringPet(p, pet)
		changed = true
	}
	if changed {
		w.sendPets(p)
	}
}

func (w *World) petEarns(p *Player, pet *db.PetData, xp int) {
	if pet.Level >= petMaxLevel {
		return
	}
	pet.XP += xp
	if need := petNeed(pet.Level); pet.XP >= need {
		pet.XP -= need
		pet.Level++
		if npc := w.npcs[p.petID]; npc != nil && npc.pet == pet {
			def := w.petDef(pet)
			npc.HP += def.MaxHP - npc.MaxHP
			npc.Def, npc.MaxHP = def, def.MaxHP
			w.showLooks(npc)
		}
		w.say(p, fmt.Sprintf("%s is now level %d!", pet.Name, pet.Level))
	}
	w.sendPets(p)
}

// petBeaten: a pet never dies for good, it limps off to recover.
func (w *World) petBeaten(npc *NPC) {
	npc.pet.HP = 0
	npc.pet.DownUntil = time.Now().Unix() + petDownTime
	owner := w.players[npc.OwnerID]
	w.removeNPC(npc)
	if owner != nil {
		w.say(owner, npc.pet.Name+" is badly hurt and limps away. It will be back in three minutes.")
		w.sendPets(owner)
	}
}

// fightPet lets a monster that is angry at a pet deal with it, and reports
// whether it is busy doing so.
func (w *World) fightPet(npc *NPC, rooted bool) bool {
	if npc.petFoeTicks <= 0 {
		return false
	}
	npc.petFoeTicks--
	pet := w.npcs[npc.petFoe]
	if pet == nil || pet.Dead || pet.MapID != npc.MapID || dist(pet.X, pet.Y, npc.X, npc.Y) > 3 {
		npc.petFoeTicks = 0
		return false
	}
	if dist(pet.X, pet.Y, npc.X, npc.Y) > 1 {
		if !rooted {
			w.approach(npc, pet.X, pet.Y)
		}
		return true
	}
	if npc.CombatCooldown == 0 {
		npc.CombatCooldown = npcSwingTicks
		w.face(npc, pet.X, pet.Y)
		w.swing(npc.InstanceID, pet.InstanceID, 0)
		dmg, evaded := resolveAttack(npc.Def.MinDmg, npc.Def.MaxDmg, npcLevel(npc.Def), pet.Def.Defense, npcLevel(pet.Def), 0.10)
		if evaded {
			w.toSeers(pet.InstanceID, proto.MsgSDamage, buildDamage(pet.InstanceID, 0, true))
		} else {
			w.hurtNPC(nil, pet, dmg)
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// Riding
// ---------------------------------------------------------------------------

func (w *World) mountUp(p *Player, pet *db.PetData) {
	k := w.gameData.Pets[pet.Species]
	npc := w.npcs[p.petID]
	switch {
	case k.Ride == nil:
		w.say(p, pet.Name+" cannot carry you.")
	case down(pet):
		w.say(p, pet.Name+" is still recovering.")
	case p.InCombat || p.InDuel:
		w.say(p, "You cannot mount while fighting.")
	case w.hauling(p):
		w.say(p, "Not while you lead a wagon or carry a pack.")
	case p.Spectating || p.CarriedByID != 0 || p.CarryingID != 0 || hasEffect(p, FXStun) || hasEffect(p, FXRoot):
		w.say(p, "You cannot do that now.")
	case pet.Out && npc != nil && npc.pet == pet && !near(p, npc.MapID, npc.X, npc.Y, 4):
		w.say(p, pet.Name+" is too far away.")
	default:
		w.cancelAction(p, "You stop what you were doing.")
		w.reveal(p)
		w.notePet(p)
		w.removePets(p)
		for _, other := range p.Pets {
			other.Out = other == pet
		}
		p.mount = pet.Species
		w.showLooks(p)
		w.sendPets(p)
	}
}

// dismount puts the player back on their feet, with the animal beside them.
func (w *World) dismount(p *Player, msg string) {
	if p.mount == 0 {
		return
	}
	p.mount = 0
	w.showLooks(p)
	if msg != "" {
		w.say(p, msg)
	}
	if pet := p.outPet(); pet != nil && p.HP > 0 {
		w.bringPet(p, pet)
	}
	w.sendPets(p)
}

// ---------------------------------------------------------------------------
// Commands
// ---------------------------------------------------------------------------

// petName tidies a name, or returns "" if it will not do.
func petName(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	letters := 0
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			letters++
		case c != ' ' && c != '\'' && c != '-':
			return ""
		}
	}
	if letters < 2 || len(s) > 16 {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// handlePet processes C_PET: command:u8, which:u8, text:str.
func (w *World) handlePet(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	cmd, _ := r.ReadU8()
	which, err := r.ReadU8()
	if err != nil || int(which) >= len(p.Pets) {
		return
	}
	text, _ := r.ReadStr()
	pet := p.Pets[which]
	npc := w.npcs[p.petID]
	if npc != nil && npc.pet != pet {
		npc = nil
	}
	riding := p.mount != 0 && pet.Out
	switch cmd {
	case petCall:
		switch {
		case p.InCombat || p.InDuel:
			w.say(p, "Not in the middle of a fight.")
		case riding:
			w.dismount(p, "")
		case pet.Out:
			w.notePet(p)
			w.removePets(p)
			pet.Out = false
			w.say(p, pet.Name+" goes off to rest.")
		case down(pet):
			w.say(p, pet.Name+" is still recovering.")
		default:
			w.dismount(p, "")
			w.notePet(p)
			w.bringPet(p, pet)
			w.say(p, pet.Name+" comes to you.")
		}
	case petRide:
		if riding {
			w.dismount(p, "")
			return
		}
		if p.mount != 0 {
			w.dismount(p, "")
		}
		w.mountUp(p, pet)
		return
	case petStay:
		pet.Stay = !pet.Stay
		w.say(p, pet.Name+map[bool]string{true: " will wait here.", false: " follows you."}[pet.Stay])
	case petPeace:
		pet.Peaceful = !pet.Peaceful
		w.say(p, pet.Name+map[bool]string{true: " will keep out of fights.", false: " will fight for you."}[pet.Peaceful])
	case petRename:
		name := petName(text)
		if name == "" {
			w.say(p, "A name is 2 to 16 letters. Spaces, ' and - are fine too.")
			return
		}
		pet.Name = name
		if npc != nil {
			npc.Def = w.petDef(pet)
			w.showLooks(npc)
		}
		w.say(p, "You name it "+name+".")
	case petFeed:
		w.feedPet(p, pet, npc)
	case petLead, petFree:
		if p.InCombat || p.InDuel || down(pet) {
			w.say(p, "Not while it is hurt or you are fighting.")
			return
		}
		if cmd == petLead {
			if !w.giveEnchantedItem(p, w.gameData.Pets[pet.Species].Obj, 1, pet.Level-1) {
				w.say(p, "You have no room to carry the lead.")
				return
			}
			w.sendInventory(p)
			w.say(p, pet.Name+" is on a lead. Whoever uses it will be its new owner.")
		} else {
			w.say(p, pet.Name+" looks back once, and is gone.")
		}
		if riding {
			p.mount = 0
			w.showLooks(p)
		}
		if pet.Out {
			w.removePets(p)
		}
		p.Pets = append(p.Pets[:which], p.Pets[which+1:]...)
	}
	w.sendPets(p)
}

func (w *World) feedPet(p *Player, pet *db.PetData, npc *NPC) {
	if left := time.Until(p.petFed); left > 0 {
		w.say(p, fmt.Sprintf("It is still eating. Wait %d more seconds.", int(left/time.Second)+1))
		return
	}
	if down(pet) {
		w.say(p, pet.Name+" is still recovering.")
		return
	}
	k := w.gameData.Pets[pet.Species]
	for _, food := range k.Food {
		for i, s := range p.Inventory {
			if s == nil || s.ObjIndex != food {
				continue
			}
			w.notePet(p)
			max := petMaxHP(k, pet.Level)
			p.takeFromSlot(i)
			p.petFed = time.Now().Add(petFeedWait)
			pet.HP = imin(max, pet.HP+max/3)
			if npc != nil {
				npc.HP = pet.HP
				w.showLooks(npc)
			}
			w.sendInventory(p)
			w.say(p, pet.Name+" enjoys the "+strings.ToLower(w.gameData.GetObject(food).Name)+".")
			w.petEarns(p, pet, 5)
			return
		}
	}
	w.say(p, "You carry nothing it likes. It eats "+k.Eats+".")
}

// useLead turns an animal on a lead into the player's own.
func (w *World) useLead(p *Player, slot int, obj *gamedata.ObjectData) {
	k := w.gameData.Pets[obj.Pet]
	if k == nil {
		return
	}
	if p.InCombat || p.InDuel {
		w.say(p, "Not in the middle of a fight.")
		return
	}
	if len(p.Pets) >= petSlots(p) {
		w.say(p, fmt.Sprintf("You cannot look after more than %d animals.", petSlots(p)))
		return
	}
	if need := k.Need / 2; k.Need >= 35 && p.getSkillLevel(SkillAnimalTaming) < need {
		w.say(p, fmt.Sprintf("You need Animal Taming %d to handle one of these.", need))
		return
	}
	pet := w.keepPet(p, obj.Pet, p.Inventory[slot].Enchant+1)
	p.takeFromSlot(slot)
	w.sendInventory(p)
	if p.mount == 0 {
		w.bringPet(p, pet)
	}
	w.say(p, "The "+strings.ToLower(k.Name)+" is yours now. Press P to name it.")
	w.sendPets(p)
}
