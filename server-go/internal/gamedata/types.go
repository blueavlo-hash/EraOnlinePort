// Package gamedata loads static game data from the JSON files produced by the Python pipeline.
package gamedata

// GrhFrame holds one animation frame.
type GrhFrame struct {
	FileNum int     `json:"file_num"`
	SX      int     `json:"sx"`
	SY      int     `json:"sy"`
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
}

// Grh is either a static graphic or an animation.
type Grh struct {
	Index     int       `json:"index"`
	NumFrames int       `json:"num_frames"`
	Frames    []int     `json:"frames,omitempty"` // animated: frame GrhIndex references
	Speed     float64   `json:"speed,omitempty"`
	Frame     *GrhFrame `json:"frame,omitempty"` // static: single frame
}

// MapTile holds one tile's layer/NPC/object data.
type MapTile struct {
	Blocked  bool   `json:"blocked"`
	Layers   [3]int `json:"layers"` // [layer1, layer2, layer3] GrhIndex
	ExitMap  int    `json:"exit_map"`
	ExitX    int    `json:"exit_x"`
	ExitY    int    `json:"exit_y"`
	NPCIndex int    `json:"npc_index"`
	ObjIndex int    `json:"obj_index"`
	ObjAmt   int    `json:"obj_amount"`
	Locked   bool   `json:"locked"`
}

// Tile returns the tile at (x, y), if the map has data for it.
func (m *MapData) Tile(x, y int) (MapTile, bool) {
	if m.world != nil {
		if m = m.world.zone(x, y); m == nil {
			return MapTile{}, false
		}
		x, y = (x-1)%MapSize+1, (y-1)%MapSize+1
	}
	return m.Tiles.Get(x, y)
}

// Inside reports whether (x, y) is on the map at all.
func (m *MapData) Inside(x, y int) bool {
	if m.world != nil {
		return m.world.zone(x, y) != nil
	}
	return inMap(x, y)
}

// MapData is one game map: a map file, or the big world made of many.

type MapData struct {
	ID        int    `json:"id"`
	Name      string `json:"name"`
	MusicNum  int    `json:"music_num"`
	Rain      bool   `json:"rain"`
	PKFree    bool   `json:"pk_free_zone"` // players cannot attack each other here
	NorthExit int    `json:"north_exit"`
	SouthExit int    `json:"south_exit"`
	WestExit  int    `json:"west_exit"`
	EastExit  int    `json:"east_exit"`
	Tiles     *Tiles `json:"-"`
	world     *World
	ground    int // whether there is any ground: 0 not checked yet, 1 yes, 2 no
}

// HasGroundTiles returns true if the map has at least one layer-1 ground tile.
func (m *MapData) HasGroundTiles() bool {
	if m.world != nil {
		return true
	}
	if m.ground == 0 {
		m.ground = 2
		m.Tiles.Each(func(_ Pos, t MapTile) {
			if t.Layers[0] > 0 {
				m.ground = 1
			}
		})
	}
	return m.ground == 1
}

// NPCData holds one NPC definition.
type NPCData struct {
	Index      int     `json:"index"`
	Name       string  `json:"name"`
	Desc       string  `json:"desc"`
	Head       int     `json:"head"`
	Body       int     `json:"body"`
	Heading    int     `json:"heading"`
	Movement   int     `json:"movement"`
	NPCType    int     `json:"npc_type"`
	WeaponAnim int     `json:"weapon_anim"`
	ShieldAnim int     `json:"shield_anim"`
	Hostile    bool    `json:"hostile"`
	Attackable bool    `json:"attackable"`
	Tameable   bool    `json:"tameable"`
	DeathObj   int     `json:"death_obj"`
	LootChance float64 `json:"loot_chance"` // 0 = always drop (if DeathObj>0); 0.0<x<=1.0 = drop probability
	Gold       int     `json:"gold"`
	MinHP      int     `json:"min_hp"`
	MaxHP      int     `json:"max_hp"`
	MinDmg     int     `json:"min_dmg"`
	MaxDmg     int     `json:"max_dmg"`
	Defense    int     `json:"defense"`
	ExpReward  int     `json:"exp_reward"`
	Vendor     bool    `json:"vendor"`
	ShopName   string  `json:"shop_name"`
	Level      int     `json:"level"`
	Abilities  []int   `json:"abilities"`  // trainers: ability IDs taught
	ShopItems  [40]int `json:"shop_items"` // obj_index of each item for sale (0 = empty slot)
}

// ObjectData holds one item/object definition.
type ObjectData struct {
	Index        int      `json:"index"`
	Name         string   `json:"name"`
	GrhIndex     int      `json:"grh_index"`
	ObjType      int      `json:"obj_type"`
	MinHit       int      `json:"min_hit"`
	MaxHit       int      `json:"max_hit"`
	Defense      int      `json:"defense"`
	Value        int      `json:"value"` // buy price
	Pickable     bool     `json:"pickable"`
	Sellable     bool     `json:"sellable"`
	Food         int      `json:"food"`  // hunger restore
	Level        int      `json:"level"` // required level
	WeaponAnim   int      `json:"weapon_anim"`
	ShieldAnim   int      `json:"shield_anim"`
	ClothingType int      `json:"clothing_type"`
	Stackable    bool     `json:"stackable"`
	Weight       int      `json:"weight"`
	HealHP       int      `json:"heal_hp"` // HP restored when used (bandages, potions)
	Category     string   `json:"category"`
	ClassForbid  []string `json:"class_forbid"` // original professions that cannot use this
	SpellID      int      `json:"spell_type"`   // spell taught by a scroll (obj_type 23)
	MakeItem     int      `json:"make_item"`    // recipe: object made
	Needs        [][2]int `json:"needs"`        // recipe: object and how many; -39 = any raw fish
	MakeCount    int      `json:"make_count"`   // recipe: how many come out
	Known        bool     `json:"known"`        // recipe: needs no drawing
	Pet          int      `json:"pet"`          // animal on a lead: the NPC it is
	ShopMax      int      `json:"shop_max"`     // the most a shop pays for one, 0 = no limit of its own
	Meal         int      `json:"meal"`         // a proper meal: how well fed it leaves you
	Potion       string   `json:"potion"`       // what drinking it does; see world/herbs.go
	Power        int      `json:"power"`
	ReqSkill     int      `json:"skill"` // recipe: crafting skill needed
	Range        int      `json:"range"` // attack range in tiles; 0 or 1 = melee (1 tile), >1 = ranged
}

// SpellData holds one spell definition.
type SpellData struct {
	Index        int
	Name         string
	Desc         string
	TargetMsg    string
	SpellType    int // target type, see SpellTarget* in the world package
	MPCost       int
	Cooldown     int // ms
	Range        int
	AOERadius    int
	ChainCount   int
	DamageHP     int
	DamageMP     int
	HealHP       int
	HealMP       int
	GiveFood     int
	GiveDrink    int
	GiveMoney    int
	GiveExp      int
	Invisibility int // ms
	Teleport     bool
	Resurrect    bool
	Paralyze     bool
	StatusDur    float64 // seconds
	Push         bool

	SummonName  string
	SummonBody  int
	SummonHead  int
	SummonHP    int
	SummonDmg   int
	SummonCount int
}

// AbilityData is one combat ability from combat_abilities.json, the list the
// client also uses.
type AbilityData struct {
	ID          int     `json:"id"`
	Name        string  `json:"name"`
	StaCost     int     `json:"sta_cost"`
	Cooldown    float64 `json:"cooldown"` // seconds
	DamageMult  float64 `json:"damage_mult"`
	Effect      string  `json:"effect"`
	ReqLevel    int     `json:"req_level"`
	ReqSkillID  int     `json:"req_skill_id"`
	ReqSkillVal int     `json:"req_skill_val"`
	ClassMask   int     `json:"class_mask"`
	GoldCost    int     `json:"gold_cost"`
	Range       int     `json:"range"`
}
