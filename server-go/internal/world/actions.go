package world

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// TimedAction is something that takes a while: mining, forging, praying. It is
// lost if the player moves, fights or is hurt.
type TimedAction struct {
	SkillID   int
	ExpiresAt time.Time
	Finish    func()
	ticks     int
}

// toolArt is the tool people see working while a skill runs.
var toolArt = map[int]uint8{SkillLumberjacking: artAxe, SkillMining: artAxe, SkillBlacksmithing: artAxe, SkillFishing: artRod}

// Materials.
const (
	logObj      = 114
	plankObj    = 148
	clothObj    = 151
	steelObj    = 153
	oreObj      = 154
	campFireObj = 155
	roastMeat   = 156
	rawMeatObj  = 117
	roastFish   = 307
	smallFish   = 135
	venomSac    = 232 // spider legs
	snakeSkin   = 234
)

// Map graphics that count as something to work on. The client has the same
// lists (world_map.gd TREE_GRHS, ROCK_GRHS, WATER_GRH).
const waterGrh = 3500

var treeGrhs = map[int]bool{17: true, 78: true, 80: true, 82: true, 83: true, 84: true, 85: true, 86: true,
	102: true, 103: true, 104: true, 124: true, 125: true, 193: true, 196: true, 197: true}
var rockGrhs = map[int]bool{24: true}

const (
	workRange    = 2 // trees, rocks, water
	stationRange = 4 // forge, anvil, fire
)

// nearTile reports whether any tile within r of the player passes the test.
func (w *World) nearTile(p *Player, r int, test func(gamedata.MapTile) bool) bool {
	m := w.gameData.GetMap(p.MapID)
	if m == nil {
		return false
	}
	for y := p.Y - r; y <= p.Y+r; y++ {
		for x := p.X - r; x <= p.X+r; x++ {
			if t, ok := m.Tile(x, y); ok && test(t) {
				return true
			}
		}
	}
	return false
}

func (w *World) tileHasType(t gamedata.MapTile, types ...int) bool {
	obj := w.gameData.GetObject(t.ObjIndex)
	if obj == nil {
		return false
	}
	for _, id := range types {
		if obj.ObjType == id {
			return true
		}
	}
	return false
}

func (w *World) atStation(p *Player, types ...int) bool {
	return w.nearTile(p, stationRange, func(t gamedata.MapTile) bool { return w.tileHasType(t, types...) })
}

// atFire reports whether there is something to cook on, including a camp fire
// built by a player.
func (w *World) atFire(p *Player) bool {
	for _, gi := range w.groundItems {
		if gi.ObjIndex == campFireObj && near(p, gi.MapID, gi.X, gi.Y, stationRange) {
			return true
		}
	}
	return w.atStation(p, objTypeCampFire, objTypeCampFire2, objTypeStove)
}

func (w *World) hasTool(p *Player, objType int, need string) bool {
	if w.findType(p, objType) >= 0 {
		return true
	}
	w.say(p, "You need "+need+".")
	return false
}

// begin starts a timed action. Higher skill makes it up to twice as fast.
func (w *World) begin(p *Player, skillID int, seconds float64, msg string, finish func()) {
	d := time.Duration(seconds * skillSpeedFactor(p.getSkillLevel(skillID)) * float64(time.Second))
	p.timedAction = &TimedAction{SkillID: skillID, ExpiresAt: time.Now().Add(d), Finish: finish}
	w.sendProgress(p, skillID, int(d/time.Millisecond))
	w.say(p, msg)
}

func (w *World) sendProgress(p *Player, skillID, ms int) {
	wr := proto.NewWriter(3)
	wr.WriteU8(uint8(skillID))
	wr.WriteU16(uint16(ms))
	w.sendTo(p, proto.MsgSSkillProgress, wr.Bytes())
}

func (w *World) cancelAction(p *Player, msg string) {
	if p.timedAction == nil {
		return
	}
	w.sendProgress(p, p.timedAction.SkillID, 0)
	p.timedAction = nil
	w.say(p, msg)
}

func (w *World) tickSkillActions() {
	now := time.Now()
	for _, p := range w.players {
		ta := p.timedAction
		if ta == nil {
			continue
		}
		if art := toolArt[ta.SkillID]; art != 0 && ta.ticks%6 == 0 {
			w.swing(p.InstanceID, 0, art)
		}
		ta.ticks++
		if !now.Before(ta.ExpiresAt) {
			p.timedAction = nil
			w.sendProgress(p, ta.SkillID, 0)
			ta.Finish()
		}
	}
}

// try rolls a skill check. A failure still teaches a little.
func (w *World) try(p *Player, skillID int, chance float64, failure string) bool {
	if rand.Float64() < chance {
		return true
	}
	w.say(p, failure)
	w.awardSkillXP(p, skillID, 2)
	return false
}

func (w *World) tryBasic(p *Player, skillID int, failure string) bool {
	return w.try(p, skillID, skillSuccessChance(p.getSkillLevel(skillID)), failure)
}

// earn gives skill XP and a little character XP for useful work.
func (w *World) earn(p *Player, skillID, skillXP, charXP int) {
	w.awardSkillXP(p, skillID, skillXP)
	if charXP > 0 {
		w.giveXP(p, charXP)
	}
}

// ready enforces a pause between uses of an instant skill.
func (w *World) ready(p *Player, skillID, seconds int) bool {
	if left := time.Until(p.skillReady[skillID]); left > 0 {
		w.say(p, fmt.Sprintf("You must wait %d more seconds.", int(left/time.Second)+1))
		return false
	}
	p.skillReady[skillID] = time.Now().Add(time.Duration(seconds) * time.Second)
	return true
}

// handleUseSkill processes C_USE_SKILL: skill:u8, a:i16, b:i16. For cooking and
// crafting a is the object to work on (0 = let the server choose, which for a
// craft means turning raw material into planks, cloth or steel). For skills used
// on someone, a and b are the tile clicked.
func (w *World) handleUseSkill(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	id8, err := r.ReadU8()
	if err != nil {
		return
	}
	a16, _ := r.ReadI16()
	b16, _ := r.ReadI16()
	a, b := int(a16), int(b16)
	id := int(id8)
	switch {
	case p.timedAction != nil:
		w.say(p, "You are already busy.")
		return
	case p.Spectating || p.CarriedByID != 0 || hasEffect(p, FXStun):
		w.say(p, "You cannot do that now.")
		return
	case p.InCombat && id != SkillHealing && id != SkillMusicianship && id != SkillPoisoning:
		w.say(p, "You cannot do that while fighting.")
		return
	}
	if p.unseen() && id != SkillPickpocketing && id != SkillLockpicking {
		w.reveal(p)
	}
	switch id {
	case SkillCooking:
		w.useCooking(p, a)
	case SkillMusicianship:
		w.useMusic(p)
	case SkillTailoring, SkillCarpentry, SkillBlacksmithing:
		w.useCraft(p, crafts[id], a)
	case SkillLumberjacking:
		w.useLumberjacking(p)
	case SkillMining:
		w.useMining(p)
	case SkillFishing:
		w.useFishing(p)
	case SkillDisguise:
		w.useDisguise(p)
	case SkillHiding:
		w.useHiding(p)
	case SkillLockpicking:
		w.useLockpicking(p)
	case SkillPickpocketing:
		w.usePickpocket(p, a, b)
	case SkillPoisoning:
		w.usePoisoning(p)
	case SkillAnimalTaming:
		w.useTaming(p, a, b)
	case SkillReligionLore:
		w.usePrayer(p)
	case SkillHealing:
		w.useBandage(p, a, b)
	case SkillSurviving:
		w.useSurviving(p)
	case SkillEtiquette:
		w.useEtiquette(p)
	case SkillStreetwise:
		w.useStreetwise(p)
	case SkillMeditating:
		w.useMeditation(p)
	default:
		if note, ok := passiveSkills[id]; ok {
			w.say(p, skillName(id)+": "+note)
		}
	}
}

var passiveSkills = map[int]string{
	SkillTactics:       "raises all weapon damage. It improves as you fight.",
	SkillMerchant:      "gets you better prices. It improves as you buy and sell.",
	SkillMagery:        "makes spells stronger and cheaper. It improves as you cast.",
	SkillStealth:       "lets you walk while hidden. Hide first.",
	SkillSwordsmanship: "improves melee damage and accuracy. It improves as you fight.",
	SkillParrying:      "helps you avoid blows. It improves as you are attacked.",
	SkillBackstabbing:  "adds damage when you strike while hidden.",
	SkillArchery:       "improves bow damage and accuracy. It improves as you shoot.",
}

// ---------------------------------------------------------------------------
// Gathering
// ---------------------------------------------------------------------------

func (w *World) useLumberjacking(p *Player) {
	atTree := func() bool {
		return w.nearTile(p, workRange, func(t gamedata.MapTile) bool {
			return treeGrhs[t.Layers[1]] || w.tileHasType(t, objTypeLog)
		})
	}
	if !w.hasTool(p, objTypeAxe, "a lumberjack's axe") {
		return
	}
	if !atTree() {
		w.say(p, "There are no trees to chop nearby.")
		return
	}
	w.begin(p, SkillLumberjacking, 7, "You begin chopping wood...", func() {
		if w.tryBasic(p, SkillLumberjacking, "You fail to chop anything useful.") {
			n := 1 + rand.Intn(2) + p.getSkillLevel(SkillLumberjacking)/40
			w.giveOrDrop(p, logObj, n)
			w.sendInventory(p)
			w.say(p, fmt.Sprintf("You chop %d log(s).", n))
			w.earn(p, SkillLumberjacking, 12, 8)
			w.refreshGatherQuests(p)
		}
	})
}

func (w *World) useMining(p *Player) {
	if !w.hasTool(p, objTypePickaxe, "a pickaxe") {
		return
	}
	if !w.nearTile(p, workRange, func(t gamedata.MapTile) bool {
		return rockGrhs[t.Layers[1]] || w.tileHasType(t, objTypeOre)
	}) {
		w.say(p, "There is no rock to mine nearby.")
		return
	}
	w.begin(p, SkillMining, 7, "You begin mining for ore...", func() {
		if w.tryBasic(p, SkillMining, "You fail to find any ore.") {
			n := 1 + rand.Intn(3) + p.getSkillLevel(SkillMining)/40
			w.giveOrDrop(p, oreObj, n)
			w.sendInventory(p)
			w.say(p, fmt.Sprintf("You mine %d ore.", n))
			w.earn(p, SkillMining, 15, 10)
			w.refreshGatherQuests(p)
		}
	})
}

func (w *World) useFishing(p *Player) {
	if !w.hasTool(p, objTypeFishingRod, "a fishing rod") {
		return
	}
	if !w.nearTile(p, workRange, func(t gamedata.MapTile) bool { return t.Layers[0] == waterGrh }) {
		w.say(p, "You need to be near water to fish.")
		return
	}
	w.begin(p, SkillFishing, 9, "You cast your line...", func() {
		if !w.tryBasic(p, SkillFishing, "The fish got away.") {
			return
		}
		obj, kg := rollFish(p.getSkillLevel(SkillFishing))
		w.giveOrDrop(p, obj, 1)
		w.sendInventory(p)
		name := "a fish"
		if o := w.gameData.GetObject(obj); o != nil {
			name = o.Name
		}
		w.say(p, "You caught a "+name+"!")
		w.earn(p, SkillFishing, 8+kg, 6)
		w.checkAchievements(p, "fish_caught", 1)
		w.recordTourneyCatch(p, kg)
		w.refreshGatherQuests(p)
	})
}

// rollFish returns the fish caught and its weight. Objects 308 to 316 weigh 2 to
// 10 kg and 317 weighs 20. Each extra kilo is a further 60-80% roll.
func rollFish(level int) (obj, kg int) {
	kg = 1
	for kg < 11 && rand.Float64() < 0.60+float64(level)*0.002 {
		kg++
	}
	switch kg {
	case 1:
		return smallFish, 1
	case 11:
		return 317, 20
	}
	return 306 + kg, kg
}

// ---------------------------------------------------------------------------
// Cooking and crafting
// ---------------------------------------------------------------------------

func (w *World) useCooking(p *Player, want int) {
	if !w.atFire(p) {
		w.say(p, "You need to be near a camp fire or stove.")
		return
	}
	raw := 0
	for _, s := range p.Inventory {
		if s == nil {
			continue
		}
		if obj := w.gameData.GetObject(s.ObjIndex); obj != nil && obj.ObjType == objTypeRawFood && (want == 0 || want == s.ObjIndex) {
			raw = s.ObjIndex
			break
		}
	}
	if raw == 0 {
		w.say(p, "You have no raw food to cook.")
		return
	}
	w.begin(p, SkillCooking, 6, "You begin cooking...", func() {
		if !p.takeItem(raw, 1) {
			w.say(p, "The ingredient is gone.")
			return
		}
		defer w.sendInventory(p)
		if !w.tryBasic(p, SkillCooking, "You burn the food. It is ruined.") {
			return
		}
		cooked := roastFish
		if raw == rawMeatObj {
			cooked = roastMeat
		}
		w.giveOrDrop(p, cooked, 1)
		w.say(p, "You cook some "+w.gameData.GetObject(cooked).Name+".")
		w.onCookItem(p)
		w.earn(p, SkillCooking, 12, 5)
	})
}

// craft describes one crafting skill: what it refines, and what its drawings use.
type craft struct {
	skill       int
	drawing     int // obj_type of its drawings
	tool        int
	toolName    string
	raw, made   int // refining turns 2 raw into 4 made
	refineVerb  string
	refineQuest string
	need        func(*gamedata.ObjectData) int
	needName    string
	smithy      bool // needs a forge and an anvil
}

var crafts = map[int]*craft{
	SkillBlacksmithing: {SkillBlacksmithing, objTypeSmithing, 0, "", oreObj, steelObj, "smelting ore", "smelt",
		func(o *gamedata.ObjectData) int { return o.NeedSteel }, "steel", true},
	SkillCarpentry: {SkillCarpentry, objTypeCarpentry, objTypeSaw, "a carpenter's saw", logObj, plankObj, "sawing planks", "planks",
		func(o *gamedata.ObjectData) int { return o.NeedPlanks }, "planks", false},
	SkillTailoring: {SkillTailoring, objTypeTailoring, objTypeSewingKit, "a sewing kit", hideObj, clothObj, "preparing cloth", "cloth",
		func(o *gamedata.ObjectData) int { return o.NeedCloth }, "folded cloth", false},
}

func (w *World) useCraft(p *Player, c *craft, drawing int) {
	if c.tool != 0 && !w.hasTool(p, c.tool, c.toolName) {
		return
	}
	if c.smithy && !(w.atStation(p, objTypeForge) && w.atStation(p, objTypeAnvil)) {
		w.say(p, "You need to be near a forge and an anvil.")
		return
	}
	if drawing == 0 {
		if p.countItem(c.raw) < 2 {
			w.say(p, "You need at least 2 "+w.gameData.GetObject(c.raw).Name+".")
			return
		}
		w.begin(p, c.skill, 5, "You begin "+c.refineVerb+"...", func() {
			if !p.takeItem(c.raw, 2) {
				w.say(p, "You no longer have the material.")
				return
			}
			defer w.sendInventory(p)
			// Refining is the easy part; it fails less than half as often.
			chance := 1 - (1-skillSuccessChance(p.getSkillLevel(c.skill)))*0.45
			if w.try(p, c.skill, chance, "You make a mistake and ruin the material.") {
				w.giveOrDrop(p, c.made, 4)
				w.say(p, fmt.Sprintf("You make 4 %s.", c.needName))
				w.onCraftItem(p, c.refineQuest)
				w.earn(p, c.skill, 10, 5)
			}
		})
		return
	}

	plan := w.gameData.GetObject(drawing)
	if plan == nil || plan.ObjType != c.drawing || p.countItem(drawing) == 0 {
		w.say(p, "You do not have that drawing.")
		return
	}
	made := w.gameData.GetObject(plan.MakeItem)
	need := c.need(plan)
	switch {
	case made == nil || need == 0:
		w.say(p, "This drawing is incomplete.")
		return
	case p.getSkillLevel(c.skill) < plan.ReqSkill:
		w.say(p, fmt.Sprintf("You need %s %d to make %s.", skillName(c.skill), plan.ReqSkill, made.Name))
		return
	case p.countItem(c.made) < need:
		w.say(p, fmt.Sprintf("You need %d %s; you have %d.", need, c.needName, p.countItem(c.made)))
		return
	}
	w.begin(p, c.skill, 8, "You begin making "+made.Name+"...", func() {
		if p.countItem(drawing) == 0 || p.countItem(c.made) < need {
			w.say(p, "You no longer have the material.")
			return
		}
		defer w.sendInventory(p)
		chance := fmin(0.95, 0.60+float64(p.getSkillLevel(c.skill)-plan.ReqSkill)*0.02)
		if !w.try(p, c.skill, chance, "You botch it and waste half the material.") {
			p.takeItem(c.made, imax(1, need/2))
			return
		}
		p.takeItem(c.made, need)
		p.takeItem(drawing, 1)
		w.giveOrDrop(p, made.Index, 1)
		w.say(p, "You make "+made.Name+"!")
		w.onCraftItem(p, "forge")
		w.earn(p, c.skill, 25+need, 12+need/4)
	})
}

// ---------------------------------------------------------------------------
// Hiding and deceit
// ---------------------------------------------------------------------------

// unseen reports whether a player is invisible to everyone else.
func (p *Player) unseen() bool { return p.hidden || p.invisTicks > 0 }

const fxHidden = 8 // HUD icon

func (w *World) showHidden(p *Player) {
	wr := proto.NewWriter(8)
	wr.WriteI32(p.InstanceID)
	wr.WriteU8(fxHidden)
	if p.unseen() {
		wr.WriteU16(65535)
		w.sendTo(p, proto.MsgSStatusApplied, wr.Bytes())
	} else {
		w.sendTo(p, proto.MsgSStatusRemoved, wr.Bytes())
	}
}

// reveal ends hiding, invisibility and disguise.
func (w *World) reveal(p *Player) {
	if p.unseen() {
		p.hidden, p.invisTicks = false, 0
		w.showMove(p)
		w.showHidden(p)
		w.say(p, "You are visible again.")
	}
	if p.disguiseTicks > 0 {
		p.disguiseTicks = 0
		w.showLooks(p)
		w.say(p, "Your disguise is gone.")
	}
}

func (w *World) useHiding(p *Player) {
	w.begin(p, SkillHiding, 3, "You look for somewhere to hide...", func() {
		if p.InCombat {
			return
		}
		if w.tryBasic(p, SkillHiding, "You fail to hide.") {
			p.hidden = true
			w.showMove(p)
			w.showHidden(p)
			w.say(p, "You are hidden. Moving may give you away.")
			w.awardSkillXP(p, SkillHiding, 12)
		}
	})
}

// sneak is called on every step. Hidden players may be noticed.
func (w *World) sneak(p *Player) {
	if !p.hidden {
		return
	}
	if rand.Float64() > fmin(0.99, 0.80+float64(p.getSkillLevel(SkillStealth))*0.0025) {
		w.reveal(p)
		return
	}
	w.awardSkillXP(p, SkillStealth, 1)
}

func (w *World) useDisguise(p *Player) {
	w.begin(p, SkillDisguise, 5, "You put on a disguise...", func() {
		if w.tryBasic(p, SkillDisguise, "Nobody would be fooled by that.") {
			p.disguiseTicks = (60 + p.getSkillLevel(SkillDisguise)*3) * 1000 / w.cfg.TickRateMS
			w.showLooks(p)
			w.say(p, "Others now see you as a peasant.")
			w.awardSkillXP(p, SkillDisguise, 15)
		}
	})
}

func (w *World) usePoisoning(p *Player) {
	if p.WeaponSlot == 0 {
		w.say(p, "You need a weapon to coat.")
		return
	}
	if p.countItem(venomSac)+p.countItem(snakeSkin) == 0 {
		w.say(p, "You need spider legs or a snake skin to make poison.")
		return
	}
	if !w.ready(p, SkillPoisoning, 5) {
		return
	}
	if !p.takeItem(venomSac, 1) {
		p.takeItem(snakeSkin, 1)
	}
	w.sendInventory(p)
	if w.tryBasic(p, SkillPoisoning, "You spill the poison.") {
		p.poisonBlows = 3 + p.getSkillLevel(SkillPoisoning)/20
		w.say(p, fmt.Sprintf("Your next %d hits will poison.", p.poisonBlows))
		w.awardSkillXP(p, SkillPoisoning, 15)
	}
}

// useLockpicking opens the strongboxes marked in the original maps.
func (w *World) useLockpicking(p *Player) {
	m := w.gameData.GetMap(p.MapID)
	var key [3]int
	found := false
	for y := p.Y - 1; y <= p.Y+1 && m != nil; y++ {
		for x := p.X - 1; x <= p.X+1; x++ {
			if t, ok := m.Tile(x, y); ok && t.Locked {
				key, found = [3]int{p.MapID, x, y}, true
			}
		}
	}
	if !found {
		w.say(p, "There is nothing to pick here.")
		return
	}
	if time.Now().Before(w.opened[key]) {
		w.say(p, "It has already been emptied.")
		return
	}
	w.begin(p, SkillLockpicking, 6, "You work on the lock...", func() {
		if time.Now().Before(w.opened[key]) || !w.tryBasic(p, SkillLockpicking, "The lock holds.") {
			return
		}
		w.opened[key] = time.Now().Add(20 * time.Minute)
		gold := 20 + rand.Intn(40+p.getSkillLevel(SkillLockpicking)*3)
		p.Gold += gold
		w.sendStats(p)
		w.say(p, fmt.Sprintf("Click! You find %d gold.", gold))
		w.awardSkillXP(p, SkillLockpicking, 20)
	})
}

// npcAtTile finds the living NPC closest to a clicked tile, within 1 tile of it
// and reach tiles of the player.
func (w *World) npcAtTile(p *Player, x, y, reach int, ok func(*NPC) bool) *NPC {
	var best *NPC
	bestDist := 2
	for _, npc := range w.npcs {
		if !npc.Dead && near(p, npc.MapID, npc.X, npc.Y, reach) && ok(npc) {
			if d := dist(npc.X, npc.Y, x, y); d < bestDist {
				best, bestDist = npc, d
			}
		}
	}
	return best
}

func isTownsfolk(npc *NPC) bool {
	return !npc.Def.Hostile && npc.Def.NPCType < 500 && !npc.isGuard() && npc.Def.NPCType != npcTypeBountyBoard && npc.OwnerID == 0
}

func (w *World) usePickpocket(p *Player, x, y int) {
	npc := w.npcAtTile(p, x, y, 1, isTownsfolk)
	if npc == nil {
		w.say(p, "Stand next to someone and pick their pocket.")
		return
	}
	if time.Now().Before(npc.robbedUntil) {
		w.say(p, "Their pockets are empty.")
		return
	}
	if !w.ready(p, SkillPickpocketing, 3) {
		return
	}
	lv := p.getSkillLevel(SkillPickpocketing)
	chance := fmin(0.90, 0.30+float64(lv)*0.006)
	if p.unseen() {
		chance += 0.10
	}
	if rand.Float64() < chance {
		npc.robbedUntil = time.Now().Add(5 * time.Minute)
		gold := 3 + rand.Intn(10+lv/2)
		p.Gold += gold
		w.sendStats(p)
		w.say(p, fmt.Sprintf("You steal %d gold from %s.", gold, npc.Def.Name))
		w.awardSkillXP(p, SkillPickpocketing, 15)
		return
	}
	w.reveal(p)
	w.awardSkillXP(p, SkillPickpocketing, 3)
	w.sayNear(p.MapID, p.X, p.Y, fmt.Sprintf("%s shouts: Thief! %s tried to rob me!", npc.Def.Name, p.CharName))
	w.markCriminal(p, criminalTicks)
}

// ---------------------------------------------------------------------------
// Healing, nature and company
// ---------------------------------------------------------------------------

// useBandage heals the player on the clicked tile, or yourself.
func (w *World) useBandage(p *Player, x, y int) {
	slot := w.findType(p, objTypeBandage)
	if slot < 0 {
		w.say(p, "You need a bandage.")
		return
	}
	target := p
	for _, o := range w.players {
		if o != p && o.X == x && o.Y == y && near(p, o.MapID, o.X, o.Y, 2) && !o.unseen() && !o.InDuel {
			target = o
		}
	}
	if target.HP >= target.MaxHP && !hasEffect(target, FXBleed) {
		w.say(p, "They have no wounds to bandage.")
		return
	}
	if !w.ready(p, SkillHealing, 4) {
		return
	}
	base := w.gameData.GetObject(p.Inventory[slot].ObjIndex).HealHP
	p.takeFromSlot(slot)
	w.sendInventory(p)
	healed := w.heal(target, base+p.getSkillLevel(SkillHealing)/2)
	if hasEffect(target, FXBleed) {
		target.StatusEffects.remove(FXBleed)
		w.effectEnded(target, FXBleed)
	}
	w.sendHealth(target)
	w.say(p, fmt.Sprintf("The bandage restores %d health.", healed))
	if target != p {
		w.say(target, fmt.Sprintf("%s bandages you for %d health.", p.CharName, healed))
	}
	w.awardSkillXP(p, SkillHealing, 12)
}

func (w *World) useSurviving(p *Player) {
	if p.countItem(logObj) == 0 {
		w.say(p, "You need a log to build a camp fire.")
		return
	}
	w.begin(p, SkillSurviving, 4, "You try to light a fire...", func() {
		if !p.takeItem(logObj, 1) {
			return
		}
		w.sendInventory(p)
		if w.tryBasic(p, SkillSurviving, "The log smoulders and goes out.") {
			w.dropItem(p.MapID, p.X, p.Y, campFireObj, 1, 0)
			w.say(p, "You build a camp fire. Rest here to recover, or cook on it.")
			w.awardSkillXP(p, SkillSurviving, 15)
		}
	})
}

func (w *World) useMeditation(p *Player) {
	if p.MP >= p.MaxMP {
		w.say(p, "Your mind is already clear.")
		return
	}
	w.begin(p, SkillMeditating, 5, "You begin to meditate...", func() {
		if w.tryBasic(p, SkillMeditating, "You cannot concentrate.") {
			p.MP = imin(p.MaxMP, p.MP+10+p.MaxMP*(10+p.getSkillLevel(SkillMeditating)/3)/100)
			w.sendHealth(p)
			w.say(p, "Your mana returns.")
			w.awardSkillXP(p, SkillMeditating, 12)
		}
	})
}

func (w *World) usePrayer(p *Player) {
	if !w.ready(p, SkillReligionLore, 60) {
		return
	}
	w.begin(p, SkillReligionLore, 5, "You kneel and pray...", func() {
		if !w.tryBasic(p, SkillReligionLore, "Your prayer goes unanswered.") {
			return
		}
		w.clearEffects(p)
		w.heal(p, 10+p.getSkillLevel(SkillReligionLore))
		w.sendHealth(p)
		w.updateKarma(p, 1)
		w.say(p, "A warm light heals you and lifts all ailments.")
		w.awardSkillXP(p, SkillReligionLore, 25)
	})
}

func (w *World) useTaming(p *Player, x, y int) {
	npc := w.npcAtTile(p, x, y, 3, func(n *NPC) bool { return n.Def.Tameable && n.OwnerID == 0 })
	if npc == nil {
		w.say(p, "Get close to an animal you can tame.")
		return
	}
	if p.petID != 0 {
		w.say(p, "You already have a companion.")
		return
	}
	lv, need := p.getSkillLevel(SkillAnimalTaming), npcLevel(npc.Def)
	if lv < need {
		w.say(p, fmt.Sprintf("You need Animal Taming %d for %s.", need, npc.Def.Name))
		return
	}
	id := npc.InstanceID
	w.begin(p, SkillAnimalTaming, 5, "You try to calm "+npc.Def.Name+"...", func() {
		npc := w.npcs[id]
		if npc == nil || npc.Dead || !near(p, npc.MapID, npc.X, npc.Y, 6) || p.petID != 0 {
			w.say(p, "It got away.")
			return
		}
		if !w.try(p, SkillAnimalTaming, fmin(0.95, 0.35+float64(lv-need)*0.015), npc.Def.Name+" does not trust you.") {
			return
		}
		// The wild one leaves and comes back later; its double follows you.
		x, y, def := npc.X, npc.Y, npc.Def
		w.vacate(npc)
		npc.Dead, npc.RespawnTicks = true, npcRespawn*4
		w.hideEntity(npc.InstanceID)
		pet := w.addPet(p, def, 600+lv*12)
		w.placeNPC(pet, p.MapID, x, y)
		p.petID = pet.InstanceID
		w.say(p, def.Name+" now follows you and will fight for you.")
		w.awardSkillXP(p, SkillAnimalTaming, 20+need*3)
	})
}

func (w *World) useMusic(p *Player) {
	has := false
	for _, s := range p.Inventory {
		if s != nil {
			if obj := w.gameData.GetObject(s.ObjIndex); obj != nil && obj.Category == "Instrument" {
				has = true
			}
		}
	}
	if !has {
		w.say(p, "You need an instrument.")
		return
	}
	if !w.ready(p, SkillMusicianship, 12) || !w.tryBasic(p, SkillMusicianship, "You hit a wrong note.") {
		return
	}
	lv := p.getSkillLevel(SkillMusicianship)
	calmed := 0
	for _, npc := range w.npcs {
		if near(p, npc.MapID, npc.X, npc.Y, 7) && !npc.Dead && !npc.IsBoss && npc.OwnerID == 0 && npcLevel(npc.Def) <= lv+5 {
			if npc.Target != 0 || npc.Def.Hostile {
				npc.Target = 0
				npc.CalmTicks = 32 + lv
				calmed++
			}
		}
	}
	for _, o := range w.players {
		if near(o, p.MapID, p.X, p.Y, 7) {
			o.Stamina = imin(o.MaxStamina, o.Stamina+10+lv/2)
			w.sendHealth(o)
		}
	}
	w.sayNear(p.MapID, p.X, p.Y, p.CharName+" plays a soothing melody.")
	if calmed > 0 {
		w.leaveCombat(p)
	}
	w.awardSkillXP(p, SkillMusicianship, 12)
}

func (w *World) useEtiquette(p *Player) {
	npc := w.npcAtTile(p, p.X, p.Y, 1, isTownsfolk)
	if npc == nil {
		w.say(p, "Stand next to someone to greet them.")
		return
	}
	if !w.ready(p, SkillEtiquette, 10) {
		return
	}
	if w.tryBasic(p, SkillEtiquette, npc.Def.Name+" is not impressed.") {
		w.say(p, npc.Def.Name+" returns your bow. Good manners get you better prices.")
		w.updateKarma(p, 1)
		w.awardSkillXP(p, SkillEtiquette, 15)
	}
}

// useStreetwise asks around for news worth knowing.
func (w *World) useStreetwise(p *Player) {
	npc := w.npcAtTile(p, p.X, p.Y, 1, isTownsfolk)
	if npc == nil {
		w.say(p, "Stand next to someone to ask for rumours.")
		return
	}
	if !w.ready(p, SkillStreetwise, 15) || !w.tryBasic(p, SkillStreetwise, npc.Def.Name+" has nothing to say to you.") {
		return
	}
	var news []string
	for _, n := range w.npcs {
		if n.IsBoss && !n.Dead {
			news = append(news, n.Def.Name+" was seen "+w.whereIs(n.MapID, n.X, n.Y)+".")
		}
	}
	if w.worldEventActive {
		news = append(news, "Monsters are attacking the town "+w.worldEventAt+".")
	}
	for _, o := range w.players {
		if o != p && (o.criminalTicks > 0 || o.Bounty > 0) {
			news = append(news, fmt.Sprintf("%s is wanted for %d gold, last seen %s.", o.CharName, o.Bounty, w.whereIs(o.MapID, o.X, o.Y)))
		}
	}
	if len(news) == 0 {
		news = []string{"All is quiet, they say."}
	}
	w.say(p, npc.Def.Name+" whispers: "+strings.Join(news, " "))
	w.awardSkillXP(p, SkillStreetwise, 15)
}

// whereIs describes a position. The numbers are the ones players see on their map.
func (w *World) whereIs(mapID, x, y int) string {
	if w.gameData.World != nil && mapID == w.gameData.World.ID {
		return fmt.Sprintf("near %d, %d", x, y)
	}
	if m := w.gameData.GetMap(mapID); m != nil && m.Name != "" {
		return "in " + m.Name
	}
	return fmt.Sprintf("inside area %d", mapID)
}

// refreshGatherQuests pushes progress for quests that count carried items.
func (w *World) refreshGatherQuests(p *Player) {
	for id := range p.ActiveQuests {
		w.sendQuestUpdate(p, id)
	}
	w.sendQuestIndicators(p)
}
