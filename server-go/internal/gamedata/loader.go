package gamedata

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// GameData holds all loaded static game data.
type GameData struct {
	World   *World // nil if the maps are not joined
	Maps    map[int]*MapData
	NPCs    map[int]*NPCData
	Objects map[int]*ObjectData
	Spells  map[int]*SpellData
	// Abilities: combat abilities by ID.
	Abilities map[int]*AbilityData
	Pets      map[int]*PetKind // animals that can be kept, by NPC index
	Lands     []LandDef        // places factions can hold
	Depots    map[string]*Depot
	// HardcodedSpawns: map_id → list of extra NPC spawns from npc_spawns.json.
	HardcodedSpawns map[int][]HardcodedSpawn
}

// PetKind is an animal players can keep (data/pets.json).
type PetKind struct {
	Name string `json:"name"`
	Need int    `json:"need"` // Animal Taming needed to tame one
	HP   int    `json:"hp"`
	Dmg  [2]int `json:"dmg"`
	Food []int  `json:"food"`
	Eats string `json:"eats"`
	Obj  int    `json:"obj"` // the item it is traded as
	Ride *struct {
		Speed int `json:"speed"` // percent faster than walking
	} `json:"ride"`
}

// LandDef is a place a faction can hold (data/lands.json). Kind is outpost, town
// or keep. X, Y is its banner, on the original map.
type LandDef struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Map    int    `json:"map"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Level  int    `json:"level"` // of its guards
	Guards int    `json:"guards"`
	Near   string `json:"near"`  // outposts: the town it opens the way to
	Goods  int    `json:"goods"` // outposts: what it makes, and how much an hour
	Amount int    `json:"amount"`
	Gold   int    `json:"gold"` // an hour, for the treasury
}

// Depot is where a trade factor stands. Wants and Makes are kinds of goods.
type Depot struct {
	Name  string `json:"name"`
	Map   int    `json:"map"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
	Wants []int  `json:"wants"`
	Makes []int  `json:"makes"`
}

// HardcodedSpawn is one entry from npc_spawns.json.
// Either NpcIndex > 0 (reference existing NPC def) or Def is non-nil (inline def).
type HardcodedSpawn struct {
	X int
	Y int
	// One of these is set:
	NpcIndex int      // reference to existing NPCData
	Def      *NPCData // inline definition (custom NPC)
}

// Load reads all game data JSON files from the given directory.
// Expected files: maps/map_N.json, npcs.json, objects.json, spells.json
func Load(dir string) (*GameData, error) {
	gd := &GameData{
		Maps:            make(map[int]*MapData),
		NPCs:            make(map[int]*NPCData),
		Objects:         make(map[int]*ObjectData),
		Spells:          make(map[int]*SpellData),
		HardcodedSpawns: make(map[int][]HardcodedSpawn),
	}

	mapsDir := filepath.Join(dir, "maps")
	entries, err := os.ReadDir(mapsDir)
	if err != nil {
		return nil, fmt.Errorf("gamedata: read maps dir %s: %w", mapsDir, err)
	}
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		m, err := loadMap(filepath.Join(mapsDir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("gamedata: load map %s: %w", e.Name(), err)
		}
		base := e.Name()[:len(e.Name())-5]
		if len(base) > 4 {
			if idStr := base[4:]; idStr != "" {
				if id, err := strconv.Atoi(idStr); err == nil {
					m.ID = id
				}
			}
		}
		gd.Maps[m.ID] = m
	}

	if err := gd.loadWorld(dir); err != nil {
		return nil, fmt.Errorf("gamedata: world_layout.json: %w", err)
	}

	npcs, err := loadNPCs(filepath.Join(dir, "npcs.json"))
	if err != nil {
		return nil, fmt.Errorf("gamedata: load npcs.json: %w", err)
	}
	for i := range npcs {
		gd.NPCs[npcs[i].Index] = &npcs[i]
	}

	objects, err := loadObjects(filepath.Join(dir, "objects.json"))
	if err != nil {
		return nil, fmt.Errorf("gamedata: load objects.json: %w", err)
	}
	for i := range objects {
		gd.Objects[objects[i].Index] = &objects[i]
	}

	spells, err := loadSpells(filepath.Join(dir, "spells.json"))
	if err != nil {
		return nil, fmt.Errorf("gamedata: load spells.json: %w", err)
	}
	for i := range spells {
		gd.Spells[spells[i].Index] = &spells[i]
	}

	var pets struct {
		Species map[int]*PetKind `json:"species"`
	}
	if err := loadJSON(filepath.Join(dir, "pets.json"), &pets); err != nil {
		return nil, err
	}
	gd.Pets = pets.Species
	var lands struct {
		Lands  []LandDef         `json:"lands"`
		Depots map[string]*Depot `json:"depots"`
	}
	if err := loadJSON(filepath.Join(dir, "lands.json"), &lands); err != nil {
		return nil, fmt.Errorf("gamedata: load lands.json: %w", err)
	}
	gd.Lands, gd.Depots = lands.Lands, lands.Depots
	if err := loadJSON(filepath.Join(dir, "combat_abilities.json"), &gd.Abilities); err != nil {
		return nil, fmt.Errorf("gamedata: load combat_abilities.json: %w", err)
	}

	// Load npc_spawns.json (optional — missing file is not an error).
	spawnsPath := filepath.Join(dir, "npc_spawns.json")
	if _, statErr := os.Stat(spawnsPath); statErr == nil {
		hardcoded, loadErr := loadNPCSpawns(spawnsPath, gd.NPCs)
		if loadErr == nil {
			gd.HardcodedSpawns = hardcoded
		}
	}

	return gd, nil
}

// GetMap returns the MapData for the given map ID, or nil if not found.
func (gd *GameData) GetMap(id int) *MapData { return gd.Maps[id] }

// GetNPC returns the NPCData for the given NPC index, or nil if not found.
func (gd *GameData) GetNPC(index int) *NPCData { return gd.NPCs[index] }

// GetObject returns the ObjectData for the given object index, or nil.
func (gd *GameData) GetObject(index int) *ObjectData { return gd.Objects[index] }

// GetSpell returns the SpellData for the given spell index, or nil.
func (gd *GameData) GetSpell(index int) *SpellData { return gd.Spells[index] }

func loadJSON(path string, v any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(v)
}

type mapExport struct {
	Name       string                   `json:"name"`
	Music      string                   `json:"music"`
	PKFreeZone bool                     `json:"pk_free_zone"`
	NorthExit  float64                  `json:"north_exit"`
	SouthExit  float64                  `json:"south_exit"`
	WestExit   float64                  `json:"west_exit"`
	EastExit   float64                  `json:"east_exit"`
	Tiles      map[string]mapTileExport `json:"tiles"`
}

type exitExport struct {
	Map float64 `json:"map"`
	X   float64 `json:"x"`
	Y   float64 `json:"y"`
}

type tileExit struct{ Map, X, Y int }

// resolve returns the exit, or a zero value if there is none. The original maps
// contain stray exits to (0,0), which lead nowhere and are ignored.
func (e *exitExport) resolve() tileExit {
	if e == nil || e.Map < 1 || e.X < 1 || e.X > 100 || e.Y < 1 || e.Y > 100 {
		return tileExit{}
	}
	return tileExit{Map: int(e.Map), X: int(e.X), Y: int(e.Y)}
}

type mapTileExport struct {
	Blocked  any         `json:"blocked"`
	Layers   []float64   `json:"layers"`
	Exit     *exitExport `json:"exit"`
	NPCIndex float64     `json:"npc_index"`
	Obj      struct {
		Index  float64 `json:"index"`
		Amount float64 `json:"amount"`
	} `json:"obj"`
	Locked any `json:"locked"`
}

func loadMap(path string) (*MapData, error) {
	var raw mapExport
	if err := loadJSON(path, &raw); err != nil {
		return nil, err
	}

	m := &MapData{
		Name:      raw.Name,
		MusicNum:  parseLeadingInt(raw.Music),
		PKFree:    raw.PKFreeZone,
		NorthExit: int(raw.NorthExit),
		SouthExit: int(raw.SouthExit),
		WestExit:  int(raw.WestExit),
		EastExit:  int(raw.EastExit),
		Tiles:     NewTiles(nil),
	}
	for key, tile := range raw.Tiles {
		var layers [3]int
		for i := 0; i < len(tile.Layers) && i < len(layers); i++ {
			layers[i] = int(tile.Layers[i])
		}
		exit := tile.Exit.resolve()
		// Keys are "y,x", the loop order of the original files.
		var pos Pos
		if _, err := fmt.Sscanf(key, "%d,%d", &pos.Y, &pos.X); err != nil {
			return nil, fmt.Errorf("bad tile key %q: %w", key, err)
		}
		m.Tiles.Set(pos, MapTile{
			Blocked:  anyToBool(tile.Blocked),
			Layers:   layers,
			ExitMap:  exit.Map,
			ExitX:    exit.X,
			ExitY:    exit.Y,
			NPCIndex: int(tile.NPCIndex),
			ObjIndex: int(tile.Obj.Index),
			ObjAmt:   int(tile.Obj.Amount),
			Locked:   anyToBool(tile.Locked),
		})
	}
	return m, nil
}

type npcFileExport struct {
	Entries map[string]npcExport `json:"entries"`
}

type npcExport struct {
	Name       string          `json:"name"`
	Desc       string          `json:"desc"`
	Head       int             `json:"head"`
	Body       int             `json:"body"`
	Heading    int             `json:"heading"`
	Movement   int             `json:"movement"`
	NPCType    int             `json:"npc_type"`
	WeaponAnim int             `json:"weapon_anim"`
	ShieldAnim int             `json:"shield_anim"`
	Hostile    int             `json:"hostile"`
	Attackable int             `json:"attackable"`
	Tameable   int             `json:"tameable"`
	DeathObj   int             `json:"death_obj"`
	LootChance float64         `json:"loot_chance"`
	GiveGold   int             `json:"give_gld"`
	MinHP      int             `json:"min_hp"`
	MaxHP      int             `json:"max_hp"`
	MinHit     int             `json:"min_hit"`
	MaxHit     int             `json:"max_hit"`
	Defense    int             `json:"def"`
	GiveExp    int             `json:"give_exp"`
	Level      int             `json:"level"`
	Inventory  []npcItemExport `json:"inventory"`
}

type npcItemExport struct {
	ObjIndex int `json:"obj_index"`
}

func loadNPCs(path string) ([]NPCData, error) {
	var raw npcFileExport
	if err := loadJSON(path, &raw); err != nil {
		return nil, err
	}

	npcs := make([]NPCData, 0, len(raw.Entries))
	for key, entry := range raw.Entries {
		index, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		npc := NPCData{
			Index:      index,
			Name:       entry.Name,
			Desc:       entry.Desc,
			Head:       entry.Head,
			Body:       entry.Body,
			Heading:    entry.Heading,
			Movement:   entry.Movement,
			NPCType:    entry.NPCType,
			WeaponAnim: entry.WeaponAnim,
			ShieldAnim: entry.ShieldAnim,
			Hostile:    entry.Hostile != 0,
			Attackable: entry.Attackable != 0,
			Tameable:   entry.Tameable != 0,
			DeathObj:   entry.DeathObj,
			LootChance: entry.LootChance,
			Gold:       entry.GiveGold,
			MinHP:      entry.MinHP,
			MaxHP:      entry.MaxHP,
			MinDmg:     entry.MinHit,
			MaxDmg:     entry.MaxHit,
			Defense:    entry.Defense,
			ExpReward:  entry.GiveExp,
			Level:      entry.Level,
			// Monsters' inventories are loot, not stock.
			Vendor: len(entry.Inventory) > 0 && entry.Hostile == 0 && entry.NPCType < 500,
		}
		for i, item := range entry.Inventory {
			if i >= len(npc.ShopItems) {
				break
			}
			npc.ShopItems[i] = item.ObjIndex
		}
		npcs = append(npcs, npc)
	}
	return npcs, nil
}

type objectFileExport struct {
	Entries map[string]objectExport `json:"entries"`
}

type objectExport struct {
	Name         string `json:"name"`
	GrhIndex     int    `json:"grh_index"`
	ObjType      int    `json:"obj_type"`
	Value        string `json:"value"`
	Pickable     int    `json:"pickable"`
	Sellable     int    `json:"sellable"`
	Food         int    `json:"food"`
	Level        int    `json:"level"`
	MinHit       int    `json:"min_hit"`
	MaxHit       int    `json:"max_hit"`
	MinHP        int    `json:"min_hp"` // HP restored when used (bandages/potions)
	Defense      int    `json:"def"`
	ClothingType int    `json:"clothing_type"`
	WeaponAnim   int    `json:"weapon_anim"`
	ShieldAnim   int    `json:"shield_anim"`
	Range        int    `json:"range"`

	Category    string   `json:"category"`
	ClassForbid []string `json:"class_forbid"`
	SpellType   int      `json:"spell_type"`
	MakeItem    int      `json:"make_item"`
	Needs       [][2]int `json:"needs"`
	MakeCount   int      `json:"make_count"`
	Known       int      `json:"known"`
	ShopMax     int      `json:"shop_max"`
	Pet         int      `json:"pet"`
	Meal        int      `json:"meal"`
	Potion      string   `json:"potion"`
	Power       int      `json:"power"`
	Skill       int      `json:"skill"`
}

func loadObjects(path string) ([]ObjectData, error) {
	var raw objectFileExport
	if err := loadJSON(path, &raw); err != nil {
		return nil, err
	}

	objects := make([]ObjectData, 0, len(raw.Entries))
	for key, entry := range raw.Entries {
		index, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		r := entry.Range
		// Default range by weapon type. Explicit "range" in JSON overrides.
		// Bows/crossbows -> 5, staves -> 4, wands -> 3, all other weapons -> 1.
		if r == 0 && entry.MinHit > 0 {
			nameLower := strings.ToLower(entry.Name)
			switch {
			case strings.Contains(nameLower, "bow") || strings.Contains(nameLower, "crossbow"):
				r = 5
			case entry.WeaponAnim == 6 || entry.WeaponAnim == 10:
				r = 4 // staff/spear
			case strings.Contains(nameLower, "wand"):
				r = 3
			default:
				r = 1 // melee
			}
		}
		objects = append(objects, ObjectData{
			Index:        index,
			Name:         entry.Name,
			GrhIndex:     entry.GrhIndex,
			ObjType:      entry.ObjType,
			MinHit:       entry.MinHit,
			MaxHit:       entry.MaxHit,
			Defense:      entry.Defense,
			Value:        parseLeadingInt(entry.Value),
			Pickable:     entry.Pickable != 0,
			Sellable:     entry.Sellable != 0,
			Food:         entry.Food,
			HealHP:       entry.MinHP,
			Level:        entry.Level,
			WeaponAnim:   entry.WeaponAnim,
			ShieldAnim:   entry.ShieldAnim,
			ClothingType: entry.ClothingType,
			Range:        r,
			Category:     entry.Category,
			ClassForbid:  entry.ClassForbid,
			SpellID:      entry.SpellType,
			MakeItem:     entry.MakeItem,
			Needs:        entry.Needs,
			MakeCount:    entry.MakeCount,
			Known:        entry.Known != 0,
			ShopMax:      entry.ShopMax,
			Pet:          entry.Pet,
			Meal:         entry.Meal,
			Potion:       entry.Potion,
			Power:        entry.Power,
			ReqSkill:     entry.Skill,
		})
	}
	return objects, nil
}

type spellFileExport struct {
	Entries map[string]spellExport `json:"entries"`
}

type spellExport struct {
	Name         string  `json:"name"`
	Desc         string  `json:"desc"`
	TargetMsg    string  `json:"target_message"`
	TargetType   int     `json:"target_type"`
	NeedsMana    int     `json:"needs_mana"`
	Cooldown     float64 `json:"cooldown"`
	Range        int     `json:"range"`
	AOERadius    int     `json:"aoe_radius"`
	ChainCount   int     `json:"chain_count"`
	HealHP       int     `json:"heal_hp"`
	HealMan      int     `json:"heal_man"`
	DamageHP     int     `json:"damage_hp"`
	DamageMan    int     `json:"damage_man"`
	GiveFood     int     `json:"give_food"`
	GiveDrink    int     `json:"give_drink"`
	GiveMoney    int     `json:"give_money"`
	GiveExp      int     `json:"give_exp"`
	Invisibility int     `json:"invisibility"`
	Teleport     int     `json:"teleport"`
	Resurrection int     `json:"ressurection"`
	Paralyze     int     `json:"paralyze"`
	StatusID     int     `json:"status_id"`
	StatusDur    float64 `json:"status_dur"`
	EffectType   string  `json:"effect_type"`
	SummonName   string  `json:"summon_name"`
	SummonBody   int     `json:"summon_body"`
	SummonHead   int     `json:"summon_head"`
	SummonHP     int     `json:"summon_hp"`
	SummonDmg    int     `json:"summon_dmg"`
	SummonCount  int     `json:"summon_count"`
}

func loadSpells(path string) ([]SpellData, error) {
	var raw spellFileExport
	if err := loadJSON(path, &raw); err != nil {
		return nil, err
	}

	spells := make([]SpellData, 0, len(raw.Entries))
	for key, e := range raw.Entries {
		index, err := strconv.Atoi(key)
		if err != nil {
			continue
		}
		spells = append(spells, SpellData{
			Index:        index,
			Name:         e.Name,
			Desc:         e.Desc,
			TargetMsg:    e.TargetMsg,
			SpellType:    e.TargetType,
			MPCost:       e.NeedsMana,
			Cooldown:     int(e.Cooldown * 1000),
			Range:        e.Range,
			AOERadius:    e.AOERadius,
			ChainCount:   e.ChainCount,
			DamageHP:     e.DamageHP,
			DamageMP:     e.DamageMan,
			HealHP:       e.HealHP,
			HealMP:       e.HealMan,
			GiveFood:     e.GiveFood,
			GiveDrink:    e.GiveDrink,
			GiveMoney:    e.GiveMoney,
			GiveExp:      e.GiveExp,
			Invisibility: e.Invisibility,
			Teleport:     e.Teleport != 0,
			Resurrect:    e.Resurrection != 0,
			Paralyze:     e.Paralyze != 0 || e.StatusID > 0,
			StatusDur:    e.StatusDur,
			Push:         e.EffectType == "push",
			SummonName:   e.SummonName,
			SummonBody:   e.SummonBody,
			SummonHead:   e.SummonHead,
			SummonHP:     e.SummonHP,
			SummonDmg:    e.SummonDmg,
			SummonCount:  e.SummonCount,
		})
	}
	return spells, nil
}

func anyToBool(v any) bool {
	switch n := v.(type) {
	case bool:
		return n
	case float64:
		return n != 0
	case int:
		return n != 0
	default:
		return false
	}
}

func parseLeadingInt(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if i, err := strconv.Atoi(s); err == nil {
		return i
	}
	if dash := strings.IndexByte(s, '-'); dash > 0 {
		if i, err := strconv.Atoi(s[:dash]); err == nil {
			return i
		}
	}
	return 0
}

// npcSpawnRaw is one entry in npc_spawns.json.
// Fields for inline defs are parsed from float64 (JSON numbers).
type npcSpawnRaw struct {
	NpcIndex float64 `json:"npc_index"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	// Inline definition fields (only set when NpcIndex == 0).
	Name       string    `json:"name"`
	Body       float64   `json:"body"`
	Head       float64   `json:"head"`
	NPCType    float64   `json:"npc_type"`
	WeaponAnim float64   `json:"weapon_anim"`
	ShieldAnim float64   `json:"shield_anim"`
	Hostile    float64   `json:"hostile"`
	Attackable float64   `json:"attackable"`
	MaxHP      float64   `json:"max_hp"`
	Gold       float64   `json:"gold"`
	Movement   float64   `json:"movement"`
	Heading    float64   `json:"heading"`
	Items      []float64 `json:"items"`
	Abilities  []float64 `json:"abilities"`
}

// inlineNPCBaseIndex is the starting pseudo-index for inline NPC definitions
// (must not collide with real NPC indices, which top out at 535).
const inlineNPCBaseIndex = 10000

func loadNPCSpawns(path string, knownNPCs map[int]*NPCData) (map[int][]HardcodedSpawn, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var raw map[string][]npcSpawnRaw
	if err := json.NewDecoder(f).Decode(&raw); err != nil {
		return nil, fmt.Errorf("npc_spawns.json decode: %w", err)
	}

	result := make(map[int][]HardcodedSpawn)
	inlineIdx := inlineNPCBaseIndex

	for mapKey, entries := range raw {
		mapID, err := strconv.Atoi(mapKey)
		if err != nil {
			continue
		}
		for _, e := range entries {
			x := int(e.X)
			y := int(e.Y)
			if npcIdx := int(e.NpcIndex); npcIdx > 0 {
				// Reference to an existing NPC definition.
				if _, ok := knownNPCs[npcIdx]; ok {
					result[mapID] = append(result[mapID], HardcodedSpawn{
						X: x, Y: y, NpcIndex: npcIdx,
					})
				}
			} else if e.Name != "" {
				// Inline definition — build a synthetic NPCData.
				maxHP := int(e.MaxHP)
				if maxHP == 0 {
					maxHP = 100
				}
				var shopItems [40]int
				for i, item := range e.Items {
					if i >= 40 {
						break
					}
					shopItems[i] = int(item)
				}
				heading := int(e.Heading)
				if heading == 0 {
					heading = 3
				}
				def := &NPCData{
					Index:      inlineIdx,
					Name:       e.Name,
					Body:       int(e.Body),
					Head:       int(e.Head),
					Heading:    heading,
					NPCType:    int(e.NPCType),
					WeaponAnim: int(e.WeaponAnim),
					ShieldAnim: int(e.ShieldAnim),
					Hostile:    e.Hostile != 0,
					Attackable: e.Attackable != 0,
					Movement:   int(e.Movement),
					MinHP:      maxHP,
					MaxHP:      maxHP,
					Gold:       int(e.Gold),
					Vendor:     len(e.Items) > 0,
					ShopItems:  shopItems,
				}
				for _, id := range e.Abilities {
					def.Abilities = append(def.Abilities, int(id))
				}
				result[mapID] = append(result[mapID], HardcodedSpawn{
					X: x, Y: y, Def: def,
				})
				// Register inline NPC in the global NPC map so GetNPC works.
				knownNPCs[inlineIdx] = def
				inlineIdx++
			}
		}
	}
	return result, nil
}
