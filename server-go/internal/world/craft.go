package world

import (
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/gamedata"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// How crafting works. Anyone can learn every craft to level 20. Going further
// means choosing one: that craft can reach 100, the others stay at 20. From
// there on recipes also need parts only the other crafts can make, more of them
// as the recipes get better, so crafters trade with each other. The recipes and
// all their numbers are in tools/data/make_recipes.py.

// ---------------------------------------------------------------------------
// Quality
// ---------------------------------------------------------------------------

// An item's Enchant holds two things: the enchantment (+0 to +4) in the low four
// bits, and how well it was made above them.
func plusOf(enchant int) int    { return enchant & 15 }
func qualityOf(enchant int) int { return enchant >> 4 }

const (
	qualityFine       = 1
	qualitySuperior   = 2
	qualityMasterwork = 3
)

var qualityNames = [...]string{"", "Fine ", "Superior ", "Masterwork "}

// itemName is an item's full name, such as "Fine Dagger +1".
func (w *World) itemName(obj, enchant int) string {
	name := "something"
	if o := w.gameData.GetObject(obj); o != nil {
		name = o.Name
	}
	if qualityOf(enchant) > 0 {
		name = qualityNames[qualityOf(enchant)&3] + bare(name)
	}
	if plusOf(enchant) > 0 {
		name += " +" + itoa(plusOf(enchant))
	}
	return name
}

// showsQuality reports whether an object can be made better than usual: gear,
// axes and pickaxes. Other crafts reward good work with an extra piece.
func showsQuality(obj *gamedata.ObjectData) bool {
	return gearSlotOf(obj) != slotNone || obj.ObjType == objTypeAxe || obj.ObjType == objTypePickaxe
}

// toolSpeed is the time factor of the best tool of a type: a tier of quality
// saves 7%.
func (w *World) toolSpeed(p *Player, objType int) float64 {
	best := 0
	for _, s := range p.Inventory {
		if s != nil {
			if obj := w.gameData.GetObject(s.ObjIndex); obj != nil && obj.ObjType == objType {
				best = imax(best, qualityOf(s.Enchant))
			}
		}
	}
	return 1 - 0.07*float64(best)
}

// ---------------------------------------------------------------------------
// Timed work
// ---------------------------------------------------------------------------

// TimedAction is something that takes a while: mining, forging, praying. It is
// lost if the player moves, fights or is hurt.
type TimedAction struct {
	SkillID   int
	ExpiresAt time.Time
	Finish    func()

	x, y int // the tile worked on
	show bool

	// A moment to react: a bite on the line, a glint in the rock.
	promptAt   time.Time // zero = none
	promptEnds time.Time // set once shown
	hit        bool

	craft *craftWork
}

// craftWork is a piece being made blow by blow.
type craftWork struct {
	plan    *gamedata.ObjectData
	gem     int
	centres []uint8
	width   int
	points  []int
	last    time.Time
}

const promptGrace = 350 * time.Millisecond // for the trip to the server and back

// begin starts a timed action. Higher skill makes it up to twice as fast.
func (w *World) begin(p *Player, skillID int, seconds float64, msg string, finish func()) {
	w.start(p, &TimedAction{SkillID: skillID, Finish: finish}, seconds*skillSpeedFactor(p.getSkillLevel(skillID)), msg)
}

// work starts a timed action on a tile, seen by everyone near. With moment set
// there is one chance to react during it, and finish is told if it was taken.
func (w *World) work(p *Player, skillID int, seconds float64, msg string, x, y int, moment bool, finish func(hit bool)) {
	ta := &TimedAction{SkillID: skillID, x: x, y: y, show: true}
	ta.Finish = func() { finish(ta.hit) }
	seconds *= skillSpeedFactor(p.getSkillLevel(skillID))
	if moment {
		ta.promptAt = time.Now().Add(time.Duration(seconds * (0.30 + 0.35*rand.Float64()) * float64(time.Second)))
	}
	if p.workRun > 0 {
		msg = ""
	}
	w.start(p, ta, seconds, msg)
}

func (w *World) start(p *Player, ta *TimedAction, seconds float64, msg string) {
	w.dismount(p, "You dismount.")
	d := time.Duration(seconds * float64(time.Second))
	ta.ExpiresAt = time.Now().Add(d)
	p.timedAction = ta
	if ta.show {
		w.toSeers(p.InstanceID, proto.MsgSWork, buildWork(p))
	}
	w.sendProgress(p, ta.SkillID, int(d/time.Millisecond))
	if msg != "" {
		w.say(p, msg)
	}
}

// again repeats work until the player moves. Without any sign of life it stops
// after limit rounds.
func (w *World) again(p *Player, limit int, next func()) {
	if p.timedAction != nil || p.InCombat {
		return
	}
	if p.workRun++; p.workRun >= limit {
		p.workRun = 0
		w.say(p, "You stop to catch your breath.")
		return
	}
	next()
}

func buildWork(p *Player) []byte {
	wr := proto.NewWriter(9)
	wr.WriteI32(p.InstanceID)
	if ta := p.timedAction; ta != nil && ta.show {
		wr.WriteU8(uint8(ta.SkillID))
		wr.WriteI16(int16(ta.x))
		wr.WriteI16(int16(ta.y))
	} else {
		wr.WriteU8(0)
		wr.WriteI32(0)
	}
	return wr.Bytes()
}

func (w *World) sendProgress(p *Player, skillID, ms int) {
	wr := proto.NewWriter(3)
	wr.WriteU8(uint8(skillID))
	wr.WriteU16(uint16(ms))
	w.sendTo(p, proto.MsgSSkillProgress, wr.Bytes())
}

// endAction clears the current action and returns it.
func (w *World) endAction(p *Player) *TimedAction {
	ta := p.timedAction
	p.timedAction = nil
	w.sendProgress(p, ta.SkillID, 0)
	if ta.show {
		w.toSeers(p.InstanceID, proto.MsgSWork, buildWork(p))
	}
	return ta
}

func (w *World) cancelAction(p *Player, msg string) {
	if p.timedAction == nil {
		return
	}
	w.endAction(p)
	if msg != "" {
		w.say(p, msg)
	}
}

// putDown ends gathering, refining or cooking so that something else can start.
// Nothing is lost: those only take their material when a round is done. A piece
// being made, or any other action, goes on.
func (w *World) putDown(p *Player) {
	if ta := p.timedAction; ta != nil && ta.show && ta.craft == nil {
		w.endAction(p)
	}
}

func (w *World) tickSkillActions() {
	now := time.Now()
	for _, p := range w.players {
		ta := p.timedAction
		if ta == nil {
			continue
		}
		if !now.Before(ta.ExpiresAt) {
			w.endAction(p).Finish()
			continue
		}
		if !ta.promptAt.IsZero() && ta.promptEnds.IsZero() && !now.Before(ta.promptAt) {
			window := 1200*time.Millisecond + time.Duration(p.getSkillLevel(ta.SkillID))*5*time.Millisecond
			ta.promptEnds = now.Add(window + promptGrace)
			wr := proto.NewWriter(3)
			wr.WriteU8(uint8(ta.SkillID))
			wr.WriteU16(uint16(window / time.Millisecond))
			w.sendTo(p, proto.MsgSPrompt, wr.Bytes())
		}
	}
}

// handleWorkHit processes C_WORK_HIT: pos:u8. The player pressed the key: a blow
// while crafting, a reaction to the moment while gathering.
func (w *World) handleWorkHit(p *Player, payload []byte) {
	ta := p.timedAction
	if ta == nil {
		return
	}
	now := time.Now()
	if ta.craft != nil {
		if pos, err := proto.NewReader(payload).ReadU8(); err == nil {
			w.craftBlow(p, ta, int(pos), now)
		}
		return
	}
	switch {
	case ta.promptAt.IsZero():
	case ta.promptEnds.IsZero():
		ta.promptAt = time.Time{}
		w.say(p, "Too soon!")
	case now.Before(ta.promptEnds):
		p.workRun = 0
		ta.hit = true
		w.endAction(p).Finish()
	default:
		ta.promptAt = time.Time{}
	}
}

// worked decides whether a round of work produced anything. A moment well taken
// always does.
func (w *World) worked(p *Player, skillID int, hit bool, failure string) bool {
	return hit || w.tryBasic(p, skillID, failure)
}

// gatherXP is the skill experience for one round of gathering at a level:
// between 8 and about 100 rounds to the next.
func gatherXP(level int) int { return imax(12, skillXPToNext(level+1)/(8+level)) }

// ---------------------------------------------------------------------------
// The crafts
// ---------------------------------------------------------------------------

const (
	freeCraftLevel   = 20 // how far anyone gets in a craft they have not chosen
	changeCraftPrice = 5000
	changeCraftDays  = 7
	anyFish          = -39 // in a recipe: any raw fish
)

// craft describes one crafting skill: where it is done and what it refines.
type craft struct {
	skill       int
	drawing     int // obj_type of its drawings
	tool        int
	toolName    string
	raw, made   int // refining turns 2 raw into 4 made; 0 = refines nothing
	refineVerb  string
	refineQuest string
	madeName    string
}

var crafts = map[int]*craft{
	SkillBlacksmithing: {SkillBlacksmithing, objTypeSmithing, 0, "", oreObj, steelObj, "smelting ore", "smelt", "steel"},
	SkillCarpentry:     {SkillCarpentry, objTypeCarpentry, objTypeSaw, "a carpenter's saw", logObj, plankObj, "sawing planks", "planks", "planks"},
	SkillTailoring:     {SkillTailoring, objTypeTailoring, objTypeSewingKit, "a sewing kit", hideObj, clothObj, "preparing cloth", "cloth", "folded cloth"},
	SkillCooking:       {SkillCooking, objTypeMeals, 0, "", 0, 0, "", "", ""},
	SkillAlchemy:       {SkillAlchemy, objTypeFormula, objTypeMortar, "a mortar and pestle", 0, 0, "", "", ""},
}

func (w *World) craftOfDrawing(obj *gamedata.ObjectData) *craft {
	if obj != nil && obj.MakeItem != 0 && len(obj.Needs) > 0 {
		for _, c := range crafts {
			if c.drawing == obj.ObjType {
				return c
			}
		}
	}
	return nil
}

// craftLevel is how good p counts as in a craft: no better than 20 unless it is
// the one they chose.
func (p *Player) craftLevel(skill int) int {
	if skill == p.Craft {
		return p.getSkillLevel(skill)
	}
	return imin(freeCraftLevel, p.getSkillLevel(skill))
}

// workplace finds where a craft is done, or says what is missing.
func (w *World) workplace(p *Player, c *craft) (x, y int, ok bool) {
	if c.tool != 0 && !w.hasTool(p, c.tool, c.toolName) {
		return 0, 0, false
	}
	switch c.skill {
	case SkillBlacksmithing:
		if _, _, ok = w.station(p, objTypeForge); ok {
			x, y, ok = w.station(p, objTypeAnvil)
		}
		if !ok {
			w.say(p, "You need to be near a forge and an anvil.")
		}
	case SkillCooking, SkillAlchemy:
		if x, y, ok = w.fire(p); !ok {
			w.say(p, "You need to be near a camp fire or stove.")
		}
	default:
		dx, dy := [5]int{0, 0, 1, 0, -1}, [5]int{0, -1, 0, 1, 0}
		h := p.Heading % 5
		x, y, ok = p.X+dx[h], p.Y+dy[h], true
	}
	return
}

// useRefine turns raw material into steel, planks or cloth. Coal makes ore go
// further.
func (w *World) useRefine(p *Player, c *craft, coal bool) {
	x, y, ok := w.workplace(p, c)
	if !ok {
		return
	}
	coal = coal && c.skill == SkillBlacksmithing
	if p.countItem(c.raw) < 2 {
		if p.workRun == 0 {
			w.say(p, "You need at least 2 "+w.gameData.GetObject(c.raw).Name+".")
		}
		return
	}
	if coal && p.countItem(coalObj) == 0 {
		w.say(p, "You have no more coal.")
		return
	}
	if c.skill == SkillBlacksmithing {
		x, y, _ = w.station(p, objTypeForge)
	}
	w.work(p, c.skill, 5, "You begin "+c.refineVerb+"...", x, y, false, func(bool) {
		defer w.again(p, 40, func() { w.useRefine(p, c, coal) })
		lv := p.craftLevel(c.skill)
		batch := imin(1+lv/20, p.countItem(c.raw)/2) // better hands do more at a time
		if batch < 1 || !p.takeItem(c.raw, 2*batch) {
			w.say(p, "You no longer have the material.")
			return
		}
		defer w.sendInventory(p)
		n := 4
		// Refining is the easy part; it fails less than half as often.
		chance := 1 - (1-skillSuccessChance(lv))*0.45
		if coal && p.takeItem(coalObj, 1) {
			n, chance = 6, 1
		}
		if w.try(p, c.skill, chance, "You make a mistake and ruin the material.") {
			w.giveOrDrop(p, c.made, n*batch)
			w.say(p, fmt.Sprintf("You make %d %s.", n*batch, c.madeName))
			w.onCraftItem(p, c.refineQuest)
			w.earn(p, c.skill, imin(10+lv*2, 60), 5)
		}
	})
}

// fits reports whether an object counts as an ingredient.
func (w *World) fits(obj, need int) bool {
	if need != anyFish {
		return obj == need
	}
	o := w.gameData.GetObject(obj)
	return o != nil && o.ObjType == objTypeRawFood && obj != rawMeatObj
}

// has counts an ingredient. Well-made things are never used up as material.
func (w *World) has(p *Player, need int) (n int) {
	for _, s := range p.Inventory {
		if s != nil && !s.Equipped && s.Enchant == 0 && w.fits(s.ObjIndex, need) {
			n += s.Amount
		}
	}
	return n
}

func (w *World) use(p *Player, need, amount int) {
	for i, s := range p.Inventory {
		if amount > 0 && s != nil && !s.Equipped && s.Enchant == 0 && w.fits(s.ObjIndex, need) {
			n := imin(amount, s.Amount)
			amount -= n
			if s.Amount -= n; s.Amount <= 0 {
				p.Inventory[i] = nil
			}
		}
	}
}

func (w *World) needName(need int) string {
	if need == anyFish {
		return "raw fish"
	}
	return bare(w.gameData.GetObject(need).Name)
}

// bare drops the article some names carry, for "20 steel clump" and the like.
func bare(name string) string {
	return strings.TrimPrefix(strings.TrimPrefix(name, "a "), "an ")
}

// lacks says what is missing for a recipe, or returns "".
func (w *World) lacks(p *Player, plan *gamedata.ObjectData, gem int) string {
	for _, n := range plan.Needs {
		want := n[1]
		if n[0] == gem {
			want++
		}
		if have := w.has(p, n[0]); have < want {
			return fmt.Sprintf("You need %d %s; you have %d.", want, w.needName(n[0]), have)
		}
	}
	if gem != 0 && w.has(p, gem) == 0 {
		return "You do not have that gem."
	}
	return ""
}

// learnDrawing uses up a drawing and remembers it for good.
func (w *World) learnDrawing(p *Player, plan *gamedata.ObjectData) bool {
	name := w.gameData.GetObject(plan.MakeItem).Name
	if p.Recipes[plan.Index] {
		w.say(p, "You already know how to make "+name+".")
		return false
	}
	if !p.takeItem(plan.Index, 1) {
		return false
	}
	p.Recipes[plan.Index] = true
	w.say(p, "You study the drawing. From now on you know how to make "+name+".")
	w.sendCraftBook(p)
	return true
}

// handleCraft processes C_CRAFT: recipe:i16, gem:i16.
func (w *World) handleCraft(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	id, err := r.ReadI16()
	gem16, err2 := r.ReadI16()
	if err != nil || err2 != nil {
		return
	}
	w.putDown(p)
	switch {
	case p.timedAction != nil:
		w.say(p, "You are already busy.")
		return
	case p.InCombat || p.Spectating || p.CarriedByID != 0 || hasEffect(p, FXStun):
		w.say(p, "You cannot do that now.")
		return
	}
	p.workRun = 0
	w.craftItem(p, int(id), int(gem16))
}

func (w *World) craftItem(p *Player, recipe, gem int) {
	plan := w.gameData.GetObject(recipe)
	c := w.craftOfDrawing(plan)
	if c == nil {
		return
	}
	made := w.gameData.GetObject(plan.MakeItem)
	if !plan.Known && !p.Recipes[recipe] && p.countItem(recipe) == 0 {
		w.say(p, "You do not know how to make that. Blacksmiths, tailors and woodworkers sell drawings, mages sell formulas.")
		return
	}
	if g := w.gameData.GetObject(gem); gem != 0 && (g == nil || g.ObjType != objTypeGem || !showsQuality(made)) {
		gem = 0
	}
	lv := p.craftLevel(c.skill)
	switch {
	case lv < plan.ReqSkill && p.getSkillLevel(c.skill) >= plan.ReqSkill:
		w.say(p, fmt.Sprintf("Only those who chose %s as their craft can make that.", skillName(c.skill)))
		return
	case lv < plan.ReqSkill:
		w.say(p, fmt.Sprintf("You need %s %d to make %s.", skillName(c.skill), plan.ReqSkill, made.Name))
		return
	case plan.ReqSkill >= freeCraftLevel && p.Craft != c.skill:
		w.say(p, fmt.Sprintf("That is work for someone who chose %s as their craft.", skillName(c.skill)))
		return
	}
	if why := w.lacks(p, plan, gem); why != "" {
		w.say(p, why)
		return
	}
	x, y, ok := w.workplace(p, c)
	if !ok {
		return
	}
	w.reveal(p)
	if !plan.Known && !p.Recipes[recipe] {
		w.learnDrawing(p, plan)
		w.sendInventory(p)
	}

	// Harder pieces take more blows, a quicker hand and a better eye.
	n := 3 + plan.ReqSkill/30
	cw := &craftWork{plan: plan, gem: gem, width: clamp(44-plan.ReqSkill/4+(lv-plan.ReqSkill)/4, 18, 52)}
	period := 1700 - 6*plan.ReqSkill
	wr := proto.NewWriter(16)
	wr.WriteI16(int16(recipe))
	wr.WriteU16(uint16(period))
	wr.WriteU8(uint8(cw.width))
	wr.WriteU8(uint8(n))
	for i := 0; i < n; i++ {
		at := uint8(50 + rand.Intn(130)) // of 200, never at the turning points
		cw.centres = append(cw.centres, at)
		wr.WriteU8(at)
	}
	ta := &TimedAction{SkillID: c.skill, x: x, y: y, show: true, craft: cw}
	ta.Finish = func() { w.finishCraft(p, c, cw) }
	w.start(p, ta, 5+2*float64(n), "You begin making "+made.Name+"...")
	w.sendTo(p, proto.MsgSCraftStart, wr.Bytes())
}

func clamp(v, lo, hi int) int { return imax(lo, imin(hi, v)) }

// craftBlow scores one blow. The last one finishes the piece.
func (w *World) craftBlow(p *Player, ta *TimedAction, pos int, now time.Time) {
	cw := ta.craft
	if now.Sub(cw.last) < 200*time.Millisecond || len(cw.points) >= len(cw.centres) {
		return
	}
	cw.last = now
	off := iabs(pos - int(cw.centres[len(cw.points)]))
	points := 0
	switch half := cw.width / 2; {
	case off <= half/3:
		points = 100
	case off <= half:
		points = 75
	case off <= cw.width:
		points = 35
	}
	wr := proto.NewWriter(2)
	wr.WriteU8(uint8(len(cw.points)))
	wr.WriteU8(uint8(points))
	w.sendTo(p, proto.MsgSCraftHit, wr.Bytes())
	cw.points = append(cw.points, points)
	if len(cw.points) == len(cw.centres) {
		w.endAction(p).Finish()
	}
}

// score is the average of all blows, missed ones included, from 0 to 100.
func (cw *craftWork) score() (sum int) {
	for _, pt := range cw.points {
		sum += pt
	}
	return sum / len(cw.centres)
}

var gemWorth = map[int]int{rubyObj: 14, sapphireObj: 18, emeraldObj: 23, diamondObj: 30}

// rollQuality: good blows decide most of it, then how far your skill is past
// what the piece needs, then a gem, then luck.
func rollQuality(score, margin, gem int) int {
	switch v := score*6/10 + clamp(margin, 0, 35) + gemWorth[gem] + rand.Intn(21); {
	case v >= 108:
		return qualityMasterwork
	case v >= 82:
		return qualitySuperior
	case v >= 55:
		return qualityFine
	}
	return 0
}

// craftXP for a recipe: about 5 to 17 pieces at its own level make the next.
func craftXP(req int) int { return imax(20, skillXPToNext(req+1)/(5+req/8)) }

func (w *World) finishCraft(p *Player, c *craft, cw *craftWork) {
	plan := cw.plan
	if why := w.lacks(p, plan, cw.gem); why != "" {
		w.say(p, why)
		return
	}
	defer w.sendInventory(p)
	made := w.gameData.GetObject(plan.MakeItem)
	margin := p.craftLevel(c.skill) - plan.ReqSkill
	score := cw.score()
	// Good blows make up for lack of skill. A spoiled piece costs a quarter of the
	// main material and no parts.
	if !w.try(p, c.skill, fmin(1, 0.70+float64(margin)*0.01+float64(score)*0.004), "You spoil the piece and waste some of the material.") {
		w.use(p, plan.Needs[0][0], imax(1, plan.Needs[0][1]/4))
		return
	}
	for _, n := range plan.Needs {
		w.use(p, n[0], n[1])
	}
	count, quality := imax(1, plan.MakeCount), 0
	if showsQuality(made) {
		quality = rollQuality(score, margin, cw.gem)
		if cw.gem != 0 {
			w.use(p, cw.gem, 1)
		}
	} else if count > 1 && rand.Intn(140) < score {
		count++
	}
	if !w.giveEnchantedItem(p, made.Index, count, quality<<4) {
		w.dropItem(p.MapID, p.X, p.Y, made.Index, count, quality<<4)
		w.say(p, "Your inventory is full, so it fell to the ground.")
	}
	name := w.itemName(made.Index, quality<<4)
	if count > 1 {
		name = fmt.Sprintf("%d %s", count, bare(name))
	}
	w.say(p, "You make "+name+"!")
	if quality == qualityMasterwork {
		w.sayNear(p.MapID, p.X, p.Y, p.CharName+" has made a masterwork: "+made.Name+"!")
	}
	switch {
	case c.skill == SkillAlchemy:
		w.onCraftItem(p, "brew")
	case !plan.Known:
		w.onCraftItem(p, "forge")
	case c.skill == SkillCooking && made.Meal > 0:
		w.onCookItem(p)
	}
	w.earnRenown(p, callTradesmen, 1+plan.ReqSkill/10)
	xp := craftXP(plan.ReqSkill)
	w.earn(p, c.skill, xp+xp*score/300, 12+plan.ReqSkill)
}

// ---------------------------------------------------------------------------
// Choosing a craft
// ---------------------------------------------------------------------------

func (w *World) sendCraftBook(p *Player) {
	wait := 0
	if p.Craft != 0 {
		wait = imax(0, int(p.CraftChosen+changeCraftDays*86400-time.Now().Unix()))
	}
	wr := proto.NewWriter(8 + 2*len(p.Recipes))
	wr.WriteU8(uint8(p.Craft))
	wr.WriteI32(int32(wait))
	wr.WriteU16(uint16(len(p.Recipes)))
	for id := range p.Recipes {
		wr.WriteI16(int16(id))
	}
	w.sendTo(p, proto.MsgSCraftBook, wr.Bytes())
}

// handleChooseCraft processes C_CHOOSE_CRAFT: skill:u8. The first choice is
// free. Changing later costs gold and a week's wait; nothing learned is lost,
// but the old craft counts as 20 until it is chosen again.
func (w *World) handleChooseCraft(p *Player, payload []byte) {
	id, err := proto.NewReader(payload).ReadU8()
	skill := int(id)
	if err != nil || crafts[skill] == nil || skill == p.Craft {
		return
	}
	now := time.Now().Unix()
	switch {
	case p.getSkillLevel(skill) < freeCraftLevel:
		w.say(p, fmt.Sprintf("Reach %s %d first.", skillName(skill), freeCraftLevel))
		return
	case p.Craft != 0 && now < p.CraftChosen+changeCraftDays*86400:
		w.say(p, fmt.Sprintf("You can change your craft in %d day(s).", 1+(p.CraftChosen+changeCraftDays*86400-now)/86400))
		return
	case p.Craft != 0 && p.Gold < changeCraftPrice:
		w.say(p, fmt.Sprintf("Changing your craft costs %d gold.", changeCraftPrice))
		return
	}
	if p.Craft != 0 {
		p.Gold -= changeCraftPrice
		w.sendStats(p)
	}
	p.Craft, p.CraftChosen = skill, now
	w.say(p, skillName(skill)+" is now your craft. Only you and others who chose it can go past level 20.")
	w.sendCraftBook(p)
}

// ---------------------------------------------------------------------------
// Salvage and meals
// ---------------------------------------------------------------------------

// salvageOf returns what breaking an object up gives back: half of what went
// in, but never worth more than half its price, or shops would be cheap mines.
func (w *World) salvageOf(obj *gamedata.ObjectData) (c *craft, parts [][2]int) {
	for _, plan := range w.gameData.Objects {
		if plan.MakeItem != obj.Index || w.craftOfDrawing(plan) == nil || !showsQuality(obj) {
			continue
		}
		c = w.craftOfDrawing(plan)
		budget := obj.Value / 2
		for _, n := range plan.Needs {
			if mat := w.gameData.GetObject(n[0]); mat != nil && mat.Value > 0 && mat.ObjType != objTypeGem {
				if k := imin(n[1]/2, budget/mat.Value); k > 0 {
					parts = append(parts, [2]int{n[0], k})
					budget -= k * mat.Value
				}
			}
		}
		return c, parts
	}
	return nil, nil
}

// handleSalvage processes C_SALVAGE: slot:u8.
func (w *World) handleSalvage(p *Player, payload []byte) {
	slot, err := proto.NewReader(payload).ReadU8()
	if err != nil || int(slot) >= len(p.Inventory) || p.Inventory[slot] == nil || p.Inventory[slot].Equipped || p.timedAction != nil {
		return
	}
	item := p.Inventory[slot]
	c, parts := w.salvageOf(w.gameData.GetObject(item.ObjIndex))
	if len(parts) == 0 {
		w.say(p, "There is nothing useful to get from that.")
		return
	}
	if _, _, ok := w.workplace(p, c); !ok {
		return
	}
	name := w.itemName(item.ObjIndex, item.Enchant)
	p.takeFromSlot(int(slot))
	got := ""
	for i, n := range parts {
		w.giveOrDrop(p, n[0], n[1])
		if i > 0 {
			got += ", "
		}
		got += fmt.Sprintf("%d %s", n[1], w.needName(n[0]))
	}
	w.sendInventory(p)
	w.say(p, "You break up "+name+" and get "+got+".")
}

// feed gives the effect of a proper meal. A better meal replaces a lesser one.
func (w *World) feed(p *Player, strength int) {
	if strength < p.fed {
		w.say(p, "You are still full from a better meal.")
		return
	}
	p.Hunger = fmin(100, p.Hunger+20+10*float64(strength))
	p.fed = strength
	w.applyEffect(p, FXFed, 300+120*float64(strength), 0, 0)
	w.say(p, "A proper meal! You heal faster and hit harder for a while.")
}
