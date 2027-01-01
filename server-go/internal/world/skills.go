package world

import (
	"fmt"
	"math"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Skill IDs (1-indexed, matching the original EO3 game order exactly).
const (
	SkillCooking       = 1
	SkillMusicianship  = 2
	SkillTailoring     = 3
	SkillCarpentry     = 4
	SkillLumberjacking = 5
	SkillTactics       = 6
	SkillDisguise      = 7
	SkillMerchant      = 8
	SkillBlacksmithing = 9
	SkillHiding        = 10
	SkillMagery        = 11
	SkillLockpicking   = 12
	SkillPickpocketing = 13
	SkillStealth       = 14
	SkillPoisoning     = 15
	SkillSwordsmanship = 16
	SkillParrying      = 17
	SkillAnimalTaming  = 18
	SkillReligionLore  = 19
	SkillFishing       = 20
	SkillMining        = 21
	SkillBackstabbing  = 22
	SkillHealing       = 23
	SkillSurviving     = 24
	SkillEtiquette     = 25
	SkillStreetwise    = 26
	SkillMeditating    = 27
	SkillArchery       = 28
	SkillHerbalism     = 29
	SkillAlchemy       = 30
)

// skillXPToNext returns XP needed to raise a skill from level to level+1.
// Formula: 100 * 1.09^(level-1)
func skillXPToNext(level int) int {
	if level <= 0 {
		return 100
	}
	return int(math.Ceil(100.0 * math.Pow(1.09, float64(level-1))))
}

// skillSuccessChance returns the probability of a skill action succeeding.
// Formula: 30% + 0.6% per skill level, capped at 95%.
func skillSuccessChance(level int) float64 {
	chance := 0.30 + float64(level)*0.006
	if chance > 0.95 {
		chance = 0.95
	}
	return chance
}

// skillSpeedFactor returns the duration multiplier for a skill action.
// Formula: max(0.50, 1.0 - level * 0.005)
func skillSpeedFactor(level int) float64 {
	f := 1.0 - float64(level)*0.005
	if f < 0.50 {
		f = 0.50
	}
	return f
}

// skill returns a skill entry, creating it at level 0 if needed.
func (p *Player) skill(id int) *db.SkillSlot {
	if p.Skills[id] == nil {
		p.Skills[id] = &db.SkillSlot{SkillID: id}
	}
	return p.Skills[id]
}

const maxSkillLevel = 100

// awardSkillXP adds XP to a skill and handles level-up.
func (w *World) awardSkillXP(p *Player, skillID, xp int) {
	if skillID < 1 || skillID > db.SkillCount || xp <= 0 {
		return
	}
	sk := p.skill(skillID)
	top := maxSkillLevel
	if crafts[skillID] != nil && skillID != p.Craft {
		top = freeCraftLevel // see craft.go
	}
	if sk.Level >= top {
		return
	}
	sk.XP += xp
	for sk.Level < top && sk.XP >= skillXPToNext(sk.Level+1) {
		sk.XP -= skillXPToNext(sk.Level + 1)
		sk.Level++
		wr := proto.NewWriter(3)
		wr.WriteU8(uint8(skillID))
		wr.WriteI16(int16(sk.Level))
		w.sendTo(p, proto.MsgSSkillRaise, wr.Bytes())
		w.say(p, fmt.Sprintf("Your %s skill has increased to %d!", skillName(skillID), sk.Level))
	}
	if sk.Level == top {
		sk.XP = 0
	}
	wr := proto.NewWriter(10)
	wr.WriteU8(uint8(skillID))
	wr.WriteI32(int32(sk.XP))
	wr.WriteI32(int32(skillXPToNext(sk.Level + 1)))
	w.sendTo(p, proto.MsgSSkillXP, wr.Bytes())
}

// getSkillLevel returns the current level of a skill.
func (p *Player) getSkillLevel(skillID int) int {
	if skillID < 1 || skillID > db.SkillCount || p.Skills[skillID] == nil {
		return 0
	}
	return p.Skills[skillID].Level
}

func skillName(id int) string {
	names := map[int]string{
		1:  "Cooking",
		2:  "Musicianship",
		3:  "Tailoring",
		4:  "Carpenting",
		5:  "Lumberjacking",
		6:  "Tactics",
		7:  "Disguise",
		8:  "Merchant",
		9:  "Blacksmithing",
		10: "Hiding",
		11: "Magery",
		12: "Lockpicking",
		13: "Pickpocketing",
		14: "Stealth",
		15: "Poisoning",
		16: "Swordsmanship",
		17: "Parrying",
		18: "Animal Taming",
		19: "Religion Lore",
		20: "Fishing",
		21: "Mining",
		22: "Backstabbing",
		23: "Healing",
		24: "Surviving",
		25: "Etiquette",
		26: "Streetwise",
		27: "Meditating",
		28: "Archery",
		29: "Herbalism",
		30: "Alchemy",
	}
	if n, ok := names[id]; ok {
		return n
	}
	return "Unknown"
}
