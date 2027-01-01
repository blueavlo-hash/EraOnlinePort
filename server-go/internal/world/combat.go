package world

import (
	"math"
	"math/rand"
)

// Class IDs — 0-indexed to match the client (Warrior=0, Mage=1, Rogue=2, Archer=3).
const (
	ClassWarrior  = 0
	ClassMage     = 1
	ClassRogue    = 2
	ClassArcher   = 3
	ClassBard     = 4
	ClassDruid    = 5
	ClassPaladin  = 6
	ClassAssassin = 7
)

// statBlock holds derived base stats for a class at level 1.
type statBlock struct {
	hp, mp, sta, str_, agi, int_, con int
}

var classStats = map[int]statBlock{
	// Original EO3 base stats (level 1).
	ClassWarrior:  {150, 30, 150, 18, 10, 8, 10},
	ClassMage:     {100, 120, 100, 8, 10, 18, 5},
	ClassRogue:    {115, 60, 120, 14, 18, 10, 7},
	ClassArcher:   {110, 80, 110, 12, 16, 12, 8},
	ClassBard:     {85, 80, 70, 7, 9, 11, 6},
	ClassDruid:    {95, 90, 75, 8, 8, 12, 8},
	ClassPaladin:  {110, 60, 75, 11, 7, 8, 11},
	ClassAssassin: {85, 50, 85, 10, 13, 6, 7},
}

// levelGain holds the fixed stat gains per level-up per class.
type levelGain struct {
	hp, mp, sta int
	// primary stat gain: str for Warrior, int_ for Mage, agi for Rogue/Archer.
	primaryStat int // which stat: 1=str, 2=agi, 3=int_
}

var classLevelGains = map[int]levelGain{
	ClassWarrior:  {15, 2, 12, 1}, // +1 STR, +2 MP/level (enough for skills at high level)
	ClassMage:     {9, 8, 7, 3},   // +1 INT
	ClassRogue:    {12, 4, 10, 2},  // +1 AGI
	ClassArcher:   {11, 6, 8, 2},   // +1 AGI
	ClassBard:     {6, 5, 7, 3},
	ClassDruid:    {7, 6, 7, 3},
	ClassPaladin:  {10, 3, 9, 1},
	ClassAssassin: {7, 4, 9, 2},
}

// baseStats returns the stat block for a class (defaults to Warrior).
func baseStats(classID int) statBlock {
	if s, ok := classStats[classID]; ok {
		return s
	}
	return classStats[ClassWarrior]
}

// resolveAttack rolls one blow and returns the damage, or that it was evaded.
// Armour absorbs def*0.6/(def*0.6+30) of the damage, and each level of
// difference changes it by 4%, up to 20%.
func resolveAttack(minDmg, maxDmg, atkLevel, def, defLevel int, evade float64) (damage int, evaded bool) {
	if rand.Float64() < evade {
		return 0, true
	}
	raw := float64(minDmg + rand.Intn(imax(1, maxDmg-minDmg+1)))
	d := float64(def) * 0.6
	diff := imax(-5, imin(5, atkLevel-defLevel))
	return imax(1, int(math.Round(raw*(1-d/(d+30))*(1+float64(diff)*0.04)))), false
}

// xpToNextLevel returns XP required to reach the next level.
// 1500 * 1.25^(level-1), with the first nine levels discounted: level 1 costs a
// tenth of that, level 2 two tenths and so on.
func xpToNextLevel(level int) int {
	return int(1500.0 * math.Pow(1.25, float64(level-1)) * fmin(1, float64(level)/10))
}

// attributes are strength, agility and intellect; the one the class trains grows
// by one a level.
func attributes(classID, level int) (str, agi, wit int) {
	s := baseStats(classID)
	str, agi, wit = s.str_, s.agi, s.int_
	gains, ok := classLevelGains[classID]
	if !ok {
		gains = classLevelGains[ClassWarrior]
	}
	up := imax(0, level-1)
	switch gains.primaryStat {
	case 1:
		str += up
	case 2:
		agi += up
	case 3:
		wit += up
	}
	return
}

// recalcCombatStats recomputes a player's derived combat stats using fixed
// per-level gains matching the original EO3 VB6 server.
// Returns (maxHP, maxMP, maxSTA, minDmg, maxDmg, defense, agi, str_).
func recalcCombatStats(classID, level, weaponMinHit, weaponMaxHit, weaponDef, shieldDef, armorDef int) (maxHP, maxMP, maxSTA, minDmg, maxDmg, defense, agi, str_ int) {
	s := baseStats(classID)
	gains, ok := classLevelGains[classID]
	if !ok {
		gains = classLevelGains[ClassWarrior] // default fallback
	}
	if level < 1 {
		level = 1
	}
	levelsGained := level - 1
	maxHP = s.hp + levelsGained*gains.hp
	maxMP = s.mp + levelsGained*gains.mp
	maxSTA = s.sta + levelsGained*gains.sta

	var int_ int
	str_, agi, int_ = attributes(classID, level)

	// Each class hits with the stat it trains.
	power := imax(str_, imax(agi, int_))
	minDmg = power + weaponMinHit + levelsGained/3
	maxDmg = power + weaponMaxHit + levelsGained/3
	defense = weaponDef + shieldDef + armorDef + levelsGained/4
	return
}

const FleeBaseChance = 0.35

// fleeChance returns the probability of a flee attempt succeeding.
// 35% base + 0.5% per AGI - 2% per level diff (pursuer higher), clamped 10-80%.
func fleeChance(fleeingLevel, fleeingAGI, pursuerLevel int) float64 {
	base := FleeBaseChance + float64(fleeingAGI)*0.005
	base -= float64(pursuerLevel-fleeingLevel) * 0.02
	if base < 0.10 {
		return 0.10
	}
	if base > 0.80 {
		return 0.80
	}
	return base
}

func imax(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func imin(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func fmin(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
