extends Node
## Era Online - GameData Autoload
## Global data store. Loads all parsed JSON data files into memory.
## Access via GameData.objects, GameData.grh_data, etc.

const DATA_PATH := "res://data/"
const MAP_CACHE_LIMIT := 10

var grh_data: Dictionary = {}
var objects: Dictionary = {}
var npcs: Dictionary = {}
var spells: Dictionary = {}
var bodies: Dictionary = {}
var heads: Dictionary = {}
var weapon_anims: Dictionary = {}
var shield_anims: Dictionary = {}
var map_index: Array = []
var _ability_data: Dictionary = {}

var is_loaded: bool = false
var pets: Dictionary = {}       # the kinds of animal that can be kept, by NPC index
var _map_cache: Dictionary = {}
var _map_cache_order: Array = []  # LRU tracking

func _ready() -> void:
	_load_all_data()

func _load_all_data() -> void:
	print("[GameData] Loading game data...")
	var start := Time.get_ticks_msec()

	grh_data    = _load_json("grh_data.json").get("entries", {})
	objects     = _load_json("objects.json").get("entries", {})
	for obj in objects.values():
		obj["value"] = int(obj.get("value", 0))   # stored as text in the file
	npcs        = _load_json("npcs.json").get("entries", {})
	spells      = _load_json("spells.json").get("entries", {})
	bodies      = _load_json("bodies.json").get("entries", {})
	heads       = _load_json("heads.json").get("entries", {})
	weapon_anims = _load_json("weapon_anims.json").get("entries", {})
	shield_anims = _load_json("shield_anims.json").get("entries", {})

	world = _load_json("world_layout.json")
	for id in world.get("cells", {}):
		var c: Array = world["cells"][id]
		_world_at[Vector2i(c[0], c[1])] = int(id)
		_world_cells[int(id)] = Vector2i(c[0], c[1])

	pets = _load_json("pets.json").get("species", {})

	var idx := _load_json("maps/map_index.json")
	map_index = idx.get("maps", [])

	# Load combat abilities (string keys → int-keyed internal dict)
	var raw_abilities := _load_json("combat_abilities.json")
	_ability_data.clear()
	for key in raw_abilities:
		_ability_data[int(key)] = raw_abilities[key]

	is_loaded = true
	var elapsed := Time.get_ticks_msec() - start
	print("[GameData] Loaded in %dms | GRH:%d OBJ:%d NPC:%d SPL:%d ABL:%d Maps:%d" % [
		elapsed, grh_data.size(), objects.size(), npcs.size(), spells.size(), _ability_data.size(), map_index.size()
	])

# --- The big outdoor world ---
# Put together from many 100x100 map files, see world_layout.json. The server has
# the same rules (server-go/internal/gamedata/world.go).

const MAP_SIZE := 100

## Contents of world_layout.json.
var world: Dictionary = {}
var _world_at: Dictionary = {}      # cell -> map id
var _world_cells: Dictionary = {}   # map id -> cell


func pet_kind(species: int) -> Dictionary:
	return pets.get(str(species), {})


func is_world(map_id: int) -> bool:
	return map_id > 0 and map_id == int(world.get("id", 0))


## The world cell a tile is in.
func world_cell(tile: Vector2i) -> Vector2i:
	return Vector2i(floori((tile.x - 1) / float(MAP_SIZE)), floori((tile.y - 1) / float(MAP_SIZE)))


## The map file that fills a world cell, or 0 for open sea.
func world_map_at(cell: Vector2i) -> int:
	return _world_at.get(cell, 0)


## Where a position on an original map is in the game: {map, x, y}.
func place(map_id: int, x: int, y: int) -> Dictionary:
	map_id = int(world.get("alias", {}).get(str(map_id), map_id))
	if _world_cells.has(map_id):
		var c: Vector2i = _world_cells[map_id] * MAP_SIZE
		return {"map": int(world["id"]), "x": c.x + x, "y": c.y + y}
	return {"map": map_id, "x": x, "y": y}


## Read one piece of the world, keyed by world position: {tiles, music}.
## Runs on a worker thread, so it must not touch the caches.
func load_world_cell(cell: Vector2i) -> Dictionary:
	var id := world_map_at(cell)
	var data := _load_json("maps/map_%d.json" % id)
	var tiles: Dictionary = {}
	var source: Dictionary = data.get("tiles", {})
	var offset := cell * MAP_SIZE
	for key: String in source:
		var comma := key.find(",")
		tiles["%d,%d" % [int(key.left(comma)) + offset.y, int(key.substr(comma + 1)) + offset.x]] = source[key]
	for open in world.get("open", []):
		if int(open[0]) == id:
			var t: Dictionary = tiles.get("%d,%d" % [int(open[2]) + offset.y, int(open[1]) + offset.x], {})
			t["blocked"] = 0
	return {"tiles": tiles, "music": data.get("music", "0")}


# --- Map access (with LRU cache) ---

func get_map(map_id: int) -> Dictionary:
	if is_world(map_id):
		return {"id": map_id, "tiles": {}}   # streamed in pieces by world_map.gd
	if map_id in _map_cache:
		# Move to front of LRU
		_map_cache_order.erase(map_id)
		_map_cache_order.append(map_id)
		return _map_cache[map_id]

	var data := _load_json("maps/map_%d.json" % map_id)
	if data.is_empty():
		push_warning("[GameData] Map %d not found" % map_id)
		return {}

	if _map_cache.size() >= MAP_CACHE_LIMIT:
		var oldest: int = _map_cache_order.pop_front()
		_map_cache.erase(oldest)

	_map_cache[map_id] = data
	_map_cache_order.append(map_id)
	return data

func get_map_tile(map_id: int, x: int, y: int) -> Dictionary:
	var map := get_map(map_id)
	if map.is_empty():
		return {}
	return map.get("tiles", {}).get("%d,%d" % [y, x], {})

# --- Entity lookups ---

func get_grh(grh_index: int) -> Dictionary:
	return grh_data.get(str(grh_index), {})

func get_object(obj_index: int) -> Dictionary:
	return objects.get(str(obj_index), {})

const QUALITY_NAMES := ["", "Fine ", "Superior ", "Masterwork "]
const QUALITY_COLORS := [Color(0.90, 0.85, 0.72), Color(0.45, 0.85, 0.45), Color(0.45, 0.68, 1.0), Color(1.0, 0.66, 0.20)]


## Full item name. enchant packs the enchantment (low four bits) and how well the
## thing was made (above them), as on the server (craft.go).
func item_name(obj_index: int, enchant: int = 0) -> String:
	var plus := enchant & 15
	var base := str(get_object(obj_index).get("name", "?"))
	if int(get_object(obj_index).get("pet", 0)) != 0:   # an animal: its level less one
		return base + (" (level %d)" % (enchant + 1) if enchant > 0 else "")
	return QUALITY_NAMES[(enchant >> 4) & 3] + (bare(base) if enchant >= 16 else base) + (" +%d" % plus if plus > 0 else "")


## A name without the article some of them carry, for "20 x steel clump".
func bare(item: String) -> String:
	return item.trim_prefix("a ").trim_prefix("an ")


func item_color(enchant: int) -> Color:
	return QUALITY_COLORS[(enchant >> 4) & 3]


func get_npc(npc_index: int) -> Dictionary:
	return npcs.get(str(npc_index), {})

func get_spell(spell_index: int) -> Dictionary:
	return spells.get(str(spell_index), {})

func get_ability(ability_id: int) -> Dictionary:
	return _ability_data.get(ability_id, {})

func get_body(body_index: int) -> Dictionary:
	return bodies.get(str(body_index), {})

func get_head(head_index: int) -> Dictionary:
	return heads.get(str(head_index), {})

func get_weapon_anim(anim_index: int) -> Dictionary:
	return weapon_anims.get(str(anim_index), {})

func get_shield_anim(anim_index: int) -> Dictionary:
	return shield_anims.get(str(anim_index), {})

# --- GRH helpers ---

## Returns the resolved static GrhData for a given index and animation frame.
func get_grh_frame(grh_index: int, frame: int = 0) -> Dictionary:
	var entry := get_grh(grh_index)
	if entry.is_empty():
		return {}
	var num_frames: int = entry.get("num_frames", 1)
	if num_frames <= 1:
		return entry
	var frames: Array = entry.get("frames", [])
	if frames.is_empty():
		return entry
	var resolved: int = frames[frame % frames.size()]
	if resolved == grh_index:
		return entry
	return get_grh(resolved)

## Returns the source rect (in the bitmap) for a grh entry.
func get_grh_rect(grh_index: int, frame: int = 0) -> Rect2i:
	var entry := get_grh_frame(grh_index, frame)
	if entry.is_empty():
		return Rect2i()
	return Rect2i(
		entry.get("sx", 0),
		entry.get("sy", 0),
		entry.get("pixel_width", 32),
		entry.get("pixel_height", 32)
	)

## Returns the bitmap file number for a grh entry.
func get_grh_file_num(grh_index: int, frame: int = 0) -> int:
	return get_grh_frame(grh_index, frame).get("file_num", 0)

## Returns the walk animation GRH indices for a body+direction.
## direction: 0=North, 1=East, 2=South, 3=West
func get_body_walk_grh(body_index: int, direction: int) -> int:
	var body := get_body(body_index)
	if body.is_empty():
		return 0
	var walk: Array = body.get("walk", [0, 0, 0, 0])
	if direction < walk.size():
		return walk[direction]
	return 0

func get_head_grh(head_index: int, direction: int) -> int:
	var head := get_head(head_index)
	if head.is_empty():
		return 0
	var dirs: Array = head.get("head", [0, 0, 0, 0])
	if direction < dirs.size():
		return dirs[direction]
	return 0

func get_weapon_walk_grh(anim_index: int, direction: int) -> int:
	var anim := get_weapon_anim(anim_index)
	if anim.is_empty():
		return 0
	var walk: Array = anim.get("walk", [0, 0, 0, 0])
	if direction < walk.size():
		return walk[direction]
	return 0

func get_shield_walk_grh(anim_index: int, direction: int) -> int:
	var anim := get_shield_anim(anim_index)
	if anim.is_empty():
		return 0
	var walk: Array = anim.get("walk", [0, 0, 0, 0])
	if direction < walk.size():
		return walk[direction]
	return 0

# --- Internal ---

func _load_json(relative_path: String) -> Dictionary:
	var full_path := DATA_PATH + relative_path
	var file := FileAccess.open(full_path, FileAccess.READ)
	if file == null:
		push_warning("[GameData] Cannot open: " + full_path)
		return {}
	var text := file.get_as_text()
	file.close()
	var json := JSON.new()
	if json.parse(text) != OK:
		push_error("[GameData] JSON error in %s: %s" % [full_path, json.get_error_message()])
		return {}
	var data = json.get_data()
	if data is Dictionary:
		return data
	return {}
