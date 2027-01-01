package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// ErrCharNameTaken is returned when a character name is already in use.
var ErrCharNameTaken = errors.New("character name already taken")

// ErrCharNotFound is returned when the requested character doesn't exist.
var ErrCharNotFound = errors.New("character not found")

// ErrTooManyChars is returned when an account already has 3 characters.
var ErrTooManyChars = errors.New("character limit reached (max 3)")

// CharSummary is used for the character list screen.
type CharSummary struct {
	Name    string
	Level   int
	ClassID int
	Body    int
	Head    int
}

// CharData is the full character state loaded on world entry.
type CharData struct {
	ID         int64
	AccountID  int64
	Name       string
	ClassID    int
	Level      int
	Exp        int
	MapID      int
	PosX       int
	PosY       int
	Heading    int
	HP         int
	MaxHP      int
	MP         int
	MaxMP      int
	Stamina    int
	MaxStamina int
	Gold       int
	HeadIndex  int
	BodyIndex  int
	WeaponSlot int
	ShieldSlot int
	HelmetSlot int
	ArmorSlot  int
	Hunger     int
	Thirst     int

	Inventory [InvSlots]*InventorySlot
	Skills    [SkillCount + 1]*SkillSlot // index 0 unused
	Spells    []int
	Abilities []int

	// Bank
	BankItems [40]*InventorySlot
	BankGold  int

	// Quests
	QuestActive    map[int]map[int]int // quest_id → {obj_idx → progress}
	QuestCompleted map[int]bool

	// Achievements
	AchievementIDs []int

	// Addiction loop persistence.
	Bounty      int
	ActiveTitle string

	// Social systems.
	Karma     int
	MarriedTo string

	// Crafting.
	Craft       int   // skill id of the craft mastered, 0 = none yet
	CraftChosen int64 // unix time of that choice
	Recipes     map[int]bool

	Pets []*PetData
}

// InventorySlot represents one character inventory entry.
type InventorySlot struct {
	Slot     int
	ObjIndex int
	Amount   int
	Equipped bool
	Enchant  int // enchantment level (0 = unenchanted)
}

// SkillSlot represents one skill entry.
type SkillSlot struct {
	SkillID int
	Level   int
	XP      int
}

// ListChars returns character summaries for an account (for the char select screen).
func (db *DB) ListChars(ctx context.Context, accountID int64) ([]CharSummary, error) {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT name, level, class_id, body_index, head_index
		 FROM characters WHERE account_id = ? ORDER BY id`,
		accountID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chars []CharSummary
	for rows.Next() {
		var c CharSummary
		if err := rows.Scan(&c.Name, &c.Level, &c.ClassID, &c.Body, &c.Head); err != nil {
			return nil, err
		}
		chars = append(chars, c)
	}
	return chars, rows.Err()
}

// Class ID constants — 0-indexed to match the client.
const (
	dbClassWarrior  = 0
	dbClassMage     = 1
	dbClassRogue    = 2
	dbClassArcher   = 3
	dbClassBard     = 4
	dbClassDruid    = 5
	dbClassPaladin  = 6
	dbClassAssassin = 7
)

// startItem is one item given to a newly created character.
type startItem struct {
	ObjIndex int
	Amount   int
	Equipped bool
}

// startStats holds the base HP/MP/Stamina for a class at level 1.
// Must stay in sync with classStats in world/combat.go.
type startStats struct{ hp, mp, sta int }

var classStartStats = map[int]startStats{
	dbClassWarrior:  {150, 30, 150},
	dbClassMage:     {100, 120, 100},
	dbClassRogue:    {115, 60, 120},
	dbClassArcher:   {110, 80, 110},
	dbClassBard:     {85, 80, 70},
	dbClassDruid:    {95, 90, 75},
	dbClassPaladin:  {110, 60, 75},
	dbClassAssassin: {85, 50, 85},
}

// classStartWeapon maps each class to the obj_index of its starting weapon (0 = none).
var classStartWeapon = map[int]int{
	dbClassWarrior:  3,  // Sword
	dbClassMage:     61, // Staff
	dbClassRogue:    32, // Dagger
	dbClassArcher:   23, // Hunter's Bow
	dbClassBard:     39, // Harp (instrument, obj_type=2, usable as weapon)
	dbClassDruid:    61, // Staff (shared with Mage; nature caster)
	dbClassPaladin:  51, // Iron Mace (holy warrior's blunt weapon)
	dbClassAssassin: 32, // Dagger
}

// classStartItems defines per-class starting inventory.
var classStartItems = map[int][]startItem{
	dbClassWarrior: {
		{ObjIndex: 3, Amount: 1, Equipped: true},   // Sword
	},
	dbClassMage: {
		{ObjIndex: 61, Amount: 1, Equipped: true},  // Staff
	},
	dbClassRogue: {
		{ObjIndex: 32, Amount: 1, Equipped: true},  // Dagger
	},
	dbClassArcher: {
		{ObjIndex: 23, Amount: 1, Equipped: true},  // Hunter's Bow
		{ObjIndex: 87, Amount: 50, Equipped: false}, // Pile of Arrows
	},
	dbClassBard: {
		{ObjIndex: 39, Amount: 1, Equipped: true},  // Harp
	},
	dbClassDruid: {
		{ObjIndex: 61, Amount: 1, Equipped: true},  // Staff
	},
	dbClassPaladin: {
		{ObjIndex: 51, Amount: 1, Equipped: true},  // Iron Mace
	},
	dbClassAssassin: {
		{ObjIndex: 32, Amount: 1, Equipped: true},  // Dagger
	},
}

// classStartSpells maps class IDs to their starting spell IDs (empty = no spells).
var classStartSpells = map[int][]int{
	dbClassMage: {3}, // Inner Flame
}

// CreateChar creates a new character for the given account.
func (db *DB) CreateChar(ctx context.Context, accountID int64, name string, classID, head, body, spawnMap, spawnX, spawnY int) error {
	// Enforce 3-char limit.
	var count int
	err := db.sql.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM characters WHERE account_id = ?`, accountID,
	).Scan(&count)
	if err != nil {
		return err
	}
	if count >= 3 {
		return ErrTooManyChars
	}

	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	// Determine weapon_slot and starting HP/MP/STA for this class.
	weaponSlot := classStartWeapon[classID] // 0 if class has no starting weapon

	ss, ok := classStartStats[classID]
	if !ok {
		ss = startStats{100, 50, 100} // fallback defaults
	}

	res, err := tx.ExecContext(ctx,
		// Gap 7: starting hunger and thirst = 80 (not 100).
		`INSERT INTO characters (account_id, name, class_id, head_index, body_index, gold, hunger, thirst, weapon_slot, hp, max_hp, mp, max_mp, stamina, max_stamina, map_id, pos_x, pos_y)
		 VALUES (?, ?, ?, ?, ?, 500, 80, 80, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		accountID, name, classID, head, body, weaponSlot,
		ss.hp, ss.hp, ss.mp, ss.mp, ss.sta, ss.sta,
		spawnMap, spawnX, spawnY,
	)
	if err != nil {
		if isConstraintErr(err) {
			return ErrCharNameTaken
		}
		return fmt.Errorf("create char: %w", err)
	}

	charID, err := res.LastInsertId()
	if err != nil {
		return err
	}

	// Give class-specific starting items.
	if items, ok := classStartItems[classID]; ok {
		for slot, si := range items {
			eq := 0
			if si.Equipped {
				eq = 1
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO inventory (character_id, slot, obj_index, amount, equipped, enchant) VALUES (?,?,?,?,?,0)`,
				charID, slot, si.ObjIndex, si.Amount, eq,
			); err != nil {
				return fmt.Errorf("create char starting inventory: %w", err)
			}
		}
	}

	// Give class-specific starting spells.
	for _, spellID := range classStartSpells[classID] {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO spells (character_id, spell_id) VALUES (?, ?)`,
			charID, spellID,
		); err != nil {
			return fmt.Errorf("create char starting spell: %w", err)
		}
	}

	return tx.Commit()
}

// LoadChar loads a full character by name, verifying it belongs to accountID.
func (db *DB) LoadChar(ctx context.Context, accountID int64, name string) (*CharData, error) {
	var c CharData
	err := db.sql.QueryRowContext(ctx, `
		SELECT id, account_id, name, class_id, level, exp,
		       map_id, pos_x, pos_y, heading,
		       hp, max_hp, mp, max_mp, stamina, max_stamina,
		       gold, head_index, body_index,
		       weapon_slot, shield_slot, helmet_slot, armor_slot,
		       hunger, thirst, bounty, active_title, karma, married_to, craft, craft_chosen
		FROM characters
		WHERE name = ? COLLATE NOCASE AND account_id = ?`,
		name, accountID,
	).Scan(
		&c.ID, &c.AccountID, &c.Name, &c.ClassID, &c.Level, &c.Exp,
		&c.MapID, &c.PosX, &c.PosY, &c.Heading,
		&c.HP, &c.MaxHP, &c.MP, &c.MaxMP, &c.Stamina, &c.MaxStamina,
		&c.Gold, &c.HeadIndex, &c.BodyIndex,
		&c.WeaponSlot, &c.ShieldSlot, &c.HelmetSlot, &c.ArmorSlot,
		&c.Hunger, &c.Thirst, &c.Bounty, &c.ActiveTitle, &c.Karma, &c.MarriedTo, &c.Craft, &c.CraftChosen,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCharNotFound
	}
	if err != nil {
		return nil, err
	}

	// Load inventory.
	if err := db.loadInventory(ctx, &c); err != nil {
		return nil, err
	}
	// Load skills.
	if err := db.loadSkills(ctx, &c); err != nil {
		return nil, err
	}
	// Load spells.
	if err := db.loadSpells(ctx, &c); err != nil {
		return nil, err
	}
	// Load abilities.
	if err := db.loadAbilities(ctx, &c); err != nil {
		return nil, err
	}
	// Load bank.
	if err := db.loadBank(ctx, &c); err != nil {
		return nil, err
	}
	// Load quests.
	if err := db.loadQuests(ctx, &c); err != nil {
		return nil, err
	}
	// Load achievements.
	if err := db.loadAchievements(ctx, &c); err != nil {
		return nil, err
	}

	if err := db.loadPets(ctx, &c); err != nil {
		return nil, err
	}
	if err := db.loadRecipes(ctx, &c); err != nil {
		return nil, err
	}

	return &c, nil
}

func (db *DB) loadInventory(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT slot, obj_index, amount, equipped, enchant FROM inventory WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s InventorySlot
		var eq int
		if err := rows.Scan(&s.Slot, &s.ObjIndex, &s.Amount, &eq, &s.Enchant); err != nil {
			return err
		}
		s.Equipped = eq != 0
		if s.Slot >= 0 && s.Slot < BagSlots {
			c.Inventory[s.Slot] = &s
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	worn, err := db.sql.QueryContext(ctx, `SELECT place, obj_index, enchant FROM worn WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer worn.Close()
	for worn.Next() {
		s := InventorySlot{Amount: 1, Equipped: true}
		if err := worn.Scan(&s.Slot, &s.ObjIndex, &s.Enchant); err != nil {
			return err
		}
		if s.Slot += BagSlots; s.Slot >= BagSlots && s.Slot < InvSlots {
			c.Inventory[s.Slot] = &s
		}
	}
	return worn.Err()
}

func (db *DB) loadSkills(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT skill_id, level, xp FROM skills WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s SkillSlot
		if err := rows.Scan(&s.SkillID, &s.Level, &s.XP); err != nil {
			return err
		}
		if s.SkillID >= 1 && s.SkillID <= SkillCount {
			c.Skills[s.SkillID] = &s
		}
	}
	return rows.Err()
}

func (db *DB) loadSpells(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT spell_id FROM spells WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return err
		}
		c.Spells = append(c.Spells, id)
	}
	return rows.Err()
}

func (db *DB) loadAbilities(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT ability_id FROM abilities WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return err
		}
		c.Abilities = append(c.Abilities, id)
	}
	return rows.Err()
}

func (db *DB) loadBank(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT slot, obj_index, amount, enchant FROM bank WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var s InventorySlot
		if err := rows.Scan(&s.Slot, &s.ObjIndex, &s.Amount, &s.Enchant); err != nil {
			return err
		}
		if s.Slot >= 0 && s.Slot < 40 {
			c.BankItems[s.Slot] = &s
		}
	}
	rows.Close() // free the connection before the next query
	if err := rows.Err(); err != nil {
		return err
	}
	// Bank gold.
	err = db.sql.QueryRowContext(ctx,
		`SELECT gold FROM bank_gold WHERE character_id = ?`, c.ID).Scan(&c.BankGold)
	if errors.Is(err, sql.ErrNoRows) {
		c.BankGold = 0
		return nil
	}
	return err
}

func (db *DB) loadQuests(ctx context.Context, c *CharData) error {
	c.QuestActive = make(map[int]map[int]int)
	c.QuestCompleted = make(map[int]bool)
	rows, err := db.sql.QueryContext(ctx,
		`SELECT quest_id, state, progress FROM quests WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var questID, state int
		var progJSON string
		if err := rows.Scan(&questID, &state, &progJSON); err != nil {
			return err
		}
		if state == 1 {
			c.QuestCompleted[questID] = true
		} else {
			var objMap map[int]int
			if err := json.Unmarshal([]byte(progJSON), &objMap); err != nil {
				objMap = make(map[int]int)
			}
			c.QuestActive[questID] = objMap
		}
	}
	return rows.Err()
}

func (db *DB) loadAchievements(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT achievement_id FROM achievements WHERE character_id = ?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return err
		}
		c.AchievementIDs = append(c.AchievementIDs, id)
	}
	return rows.Err()
}

// SaveChar persists a character's mutable state. Called on logout and periodic autosave.
func (db *DB) SaveChar(ctx context.Context, c *CharData) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if err := saveChar(ctx, tx, c); err != nil {
		return err
	}
	return tx.Commit()
}

func saveChar(ctx context.Context, tx *sql.Tx, c *CharData) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE characters SET
		    level=?, exp=?, map_id=?, pos_x=?, pos_y=?, heading=?,
		    hp=?, max_hp=?, mp=?, max_mp=?, stamina=?, max_stamina=?,
		    gold=?, weapon_slot=?, shield_slot=?, helmet_slot=?, armor_slot=?,
		    hunger=?, thirst=?, bounty=?, active_title=?, karma=?, married_to=?, craft=?, craft_chosen=?, last_saved=unixepoch()
		WHERE id=?`,
		c.Level, c.Exp, c.MapID, c.PosX, c.PosY, c.Heading,
		c.HP, c.MaxHP, c.MP, c.MaxMP, c.Stamina, c.MaxStamina,
		c.Gold, c.WeaponSlot, c.ShieldSlot, c.HelmetSlot, c.ArmorSlot,
		c.Hunger, c.Thirst, c.Bounty, c.ActiveTitle, c.Karma, c.MarriedTo, c.Craft, c.CraftChosen, c.ID,
	)
	if err != nil {
		return err
	}

	// Re-save inventory (delete + insert approach for simplicity).
	if _, err := tx.ExecContext(ctx, `DELETE FROM inventory WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM worn WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	for i, slot := range c.Inventory {
		if slot == nil || slot.ObjIndex == 0 {
			continue
		}
		if i >= BagSlots {
			if _, err := tx.ExecContext(ctx, `INSERT INTO worn (character_id, place, obj_index, enchant) VALUES (?,?,?,?)`,
				c.ID, i-BagSlots, slot.ObjIndex, slot.Enchant); err != nil {
				return err
			}
			continue
		}
		eq := 0
		if slot.Equipped {
			eq = 1
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO inventory (character_id, slot, obj_index, amount, equipped, enchant) VALUES (?,?,?,?,?,?)`,
			c.ID, i, slot.ObjIndex, slot.Amount, eq, slot.Enchant,
		); err != nil {
			return err
		}
	}

	// Re-save skills.
	if _, err := tx.ExecContext(ctx, `DELETE FROM skills WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	for i, sk := range c.Skills {
		if sk == nil || i == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT OR REPLACE INTO skills (character_id, skill_id, level, xp) VALUES (?,?,?,?)`,
			c.ID, i, sk.Level, sk.XP,
		); err != nil {
			return err
		}
	}

	// Re-save bank items.
	if _, err := tx.ExecContext(ctx, `DELETE FROM bank WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	for _, slot := range c.BankItems {
		if slot == nil || slot.ObjIndex == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO bank (character_id, slot, obj_index, amount, enchant) VALUES (?,?,?,?,?)`,
			c.ID, slot.Slot, slot.ObjIndex, slot.Amount, slot.Enchant,
		); err != nil {
			return err
		}
	}

	// Bank gold (upsert).
	if _, err := tx.ExecContext(ctx,
		`INSERT OR REPLACE INTO bank_gold (character_id, gold) VALUES (?,?)`,
		c.ID, c.BankGold,
	); err != nil {
		return err
	}

	// Re-save quests.
	if _, err := tx.ExecContext(ctx, `DELETE FROM quests WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	// Insert completed quests first.
	for questID := range c.QuestCompleted {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO quests (character_id, quest_id, state, progress) VALUES (?,?,1,'{}')`,
			c.ID, questID,
		); err != nil {
			return err
		}
	}
	// Insert active quests, skipping any that are also in QuestCompleted (completed takes precedence).
	for questID, objMap := range c.QuestActive {
		if c.QuestCompleted[questID] {
			continue // already saved as completed above
		}
		progJSON, _ := json.Marshal(objMap)
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO quests (character_id, quest_id, state, progress) VALUES (?,?,0,?)`,
			c.ID, questID, string(progJSON),
		); err != nil {
			return err
		}
	}

	// Re-save achievements.
	if _, err := tx.ExecContext(ctx, `DELETE FROM achievements WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	for _, achID := range c.AchievementIDs {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO achievements (character_id, achievement_id) VALUES (?,?)`,
			c.ID, achID,
		); err != nil {
			return err
		}
	}

	if err := savePets(ctx, tx, c); err != nil {
		return err
	}

	// Recipes are only ever learned, never forgotten.
	for id := range c.Recipes {
		if _, err := tx.ExecContext(ctx, `INSERT OR IGNORE INTO recipes (character_id, recipe) VALUES (?,?)`, c.ID, id); err != nil {
			return err
		}
	}
	return nil
}

// GetLoginStreak returns the login streak and last reward date (YYYY-MM-DD) for an account.
func (db *DB) GetLoginStreak(ctx context.Context, accountID int64) (streak int, lastDate string, err error) {
	err = db.sql.QueryRowContext(ctx,
		`SELECT streak, last_reward FROM login_streaks WHERE account_id = ?`, accountID,
	).Scan(&streak, &lastDate)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	return streak, lastDate, err
}

// SetLoginStreak upserts the login streak for an account.
func (db *DB) SetLoginStreak(ctx context.Context, accountID int64, streak int, date string) error {
	_, err := db.sql.ExecContext(ctx,
		`INSERT INTO login_streaks (account_id, streak, last_reward) VALUES (?,?,?)
		 ON CONFLICT(account_id) DO UPDATE SET streak=excluded.streak, last_reward=excluded.last_reward`,
		accountID, streak, date,
	)
	return err
}

// LeaderboardEntry is one row in a leaderboard response.
type LeaderboardEntry struct {
	Name  string
	Score int
}

// GetLeaderboard returns the top characters sorted by level then exp.
func (db *DB) GetLeaderboard(ctx context.Context, limit int) ([]LeaderboardEntry, error) {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT name, level FROM characters ORDER BY level DESC, exp DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []LeaderboardEntry
	for rows.Next() {
		var e LeaderboardEntry
		if err := rows.Scan(&e.Name, &e.Score); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// A character has a bag of BagSlots, followed by one slot for each place where
// something is worn: weapon, shield, helmet, armour, boots, necklace.
const (
	BagSlots = 20
	InvSlots = BagSlots + 6
)

// HotbarSlot is one slot in the hotbar.
type HotbarSlot struct {
	Slot     int
	ItemType int // 0=ability, 1=spell, 2=item
	ItemID   int
}

// SaveHotbar replaces all hotbar slots for a character.
func (db *DB) SaveHotbar(ctx context.Context, charID int64, slots []HotbarSlot) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if _, err := tx.ExecContext(ctx, `DELETE FROM hotbar WHERE character_id=?`, charID); err != nil {
		return err
	}
	for _, s := range slots {
		if s.Slot < 0 || s.Slot > 9 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO hotbar (character_id, slot, item_type, item_id) VALUES (?,?,?,?)`,
			charID, s.Slot, s.ItemType, s.ItemID,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadHotbar returns all saved hotbar slots for a character.
func (db *DB) LoadHotbar(ctx context.Context, charID int64) ([]HotbarSlot, error) {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT slot, item_type, item_id FROM hotbar WHERE character_id=? ORDER BY slot`,
		charID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []HotbarSlot
	for rows.Next() {
		var s HotbarSlot
		if err := rows.Scan(&s.Slot, &s.ItemType, &s.ItemID); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// LearnAbility persists a newly learned ability for a character.
func (db *DB) LearnAbility(ctx context.Context, charID int64, abilityID int) error {
	_, err := db.sql.ExecContext(ctx,
		`INSERT OR IGNORE INTO abilities (character_id, ability_id) VALUES (?,?)`,
		charID, abilityID,
	)
	return err
}

// LearnSpell persists a newly learned spell for a character.
func (db *DB) LearnSpell(ctx context.Context, charID int64, spellID int) error {
	_, err := db.sql.ExecContext(ctx,
		`INSERT INTO spells (character_id, spell_id)
		 SELECT ?, ? WHERE NOT EXISTS (SELECT 1 FROM spells WHERE character_id = ? AND spell_id = ?)`,
		charID, spellID, charID, spellID,
	)
	return err
}

// DeleteChar removes a character by name, verifying ownership.
func (db *DB) DeleteChar(ctx context.Context, accountID int64, name string) error {
	res, err := db.sql.ExecContext(ctx,
		`DELETE FROM characters WHERE name = ? COLLATE NOCASE AND account_id = ?`,
		name, accountID,
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrCharNotFound
	}
	return nil
}
