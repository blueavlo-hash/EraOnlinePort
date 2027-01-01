class_name WorldMap
extends Node2D
## WorldMap - Core tile map renderer and character movement system.
## Mirrors VB6 Graphics.bas RenderScreen() and General.bas movement logic.
##
## Rendering passes (matches VB6 order):
##   Pass 1: Layer 1 - opaque ground tiles (no transparency, no centering)
##   Pass 2: Layer 2 (transparent, centered), Map Objects, Layer 3 (rain only),
##            Characters (head, body, shield, weapon in that order)
##
## Movement: delta-based smooth camera.
##   cam_tile     = logical player tile
##
## The outdoor maps are one big world (GameData.is_world). Its tiles are streamed
## into _tiles in 100x100 pieces around the player, see _stream_world().
##   _cam_target  = world pixel target (cam_tile * TILE)
##   _cam_pixel   = smooth float position sliding toward _cam_target at 240px/s
##   Camera2D.position = _cam_pixel each frame

const TILE            := 32       # World-space pixels per tile
const VIEW_W          := 20       # Viewport width in tiles
const VIEW_H          := 11       # Viewport height in tiles
const MOVE_PX_PER_SEC := 240.0    # 8px * 30fps — matches original VB6 speed

## Cardinal exit trigger zones — seamless edge-to-edge transitions.
## North: cam_tile.y <= EXIT_N  →  spawn at SPAWN_N on destination map
## South: cam_tile.y >= EXIT_S  →  spawn at SPAWN_S
## West:  cam_tile.x <= EXIT_W  →  spawn at SPAWN_W
## East:  cam_tile.x >= EXIT_E  →  spawn at SPAWN_E
const EXIT_N  := 1;   const SPAWN_N := 99
const EXIT_S  := 100; const SPAWN_S := 2
const EXIT_W  := 1;   const SPAWN_W := 99
const EXIT_E  := 100; const SPAWN_E := 2
## Preload neighbor map tiles this many tiles from the exit edge.
const NEIGHBOR_PRELOAD := 12

@onready var _camera: Camera2D = $Camera2D

## Player's current logical tile position (center of view).
var cam_tile: Vector2i = Vector2i(10, 10)
## Smooth camera world-pixel position (updated each frame toward _cam_target).
var _cam_pixel: Vector2 = Vector2.ZERO
## Camera destination in world pixels (cam_tile * TILE after each step).
var _cam_target: Vector2 = Vector2.ZERO

var cur_map_id: int = 3
## Sparse tile dictionary: "y,x" -> {layers, blocked, obj, ...}
var _tiles: Dictionary = {}
## Characters: char_index -> CharData
var _chars: Dictionary = {}
## Local player's char index (0 = player)
var _player_idx: int = 0
## Map-spawned NPCs: instance_id -> CharData (populated from tile npc_index at load time)
var _map_npcs: Dictionary = {}
## Extra NPC metadata for offline-mode vendors: npc_id → {npc_type, items, name}
var _map_npc_meta: Dictionary = {}
## Dropped ground items on the current map: id → {obj_index, amount, x, y}
var _ground_items: Dictionary = {}
## Pieces of the big world now in _tiles: cell -> {tiles, music}.
var _world_cells: Dictionary = {}
## Pieces being read on a worker thread: cell -> {task, result}.
var _world_jobs: Dictionary = {}
var _world_zone: Vector2i = Vector2i(-1, -1)   # cell the player is in
## Start reading a piece this many tiles before it can be needed, insist on having
## it when it is about to be visible, and drop it when it is far away.
const WORLD_LOAD := 45
const WORLD_NEED := 16
const WORLD_DROP := 80
const SEA_GRH := 3500

var raining: bool = false
var tex_cache: TextureCache

var _anim_acc:      float = 0.0
var _ground_art := GroundArt.new()
var _tile_anim_tick: int  = 0   # global tick counter for tile GRH animation

## Footstep counter — incremented each tile step; AudioManager rotates variants.
var _step_counter: int = 0

var _hud_ui: Node = null
var _inventory_ui: Node = null
var _chat_ui:   Node = null
var _minimap:   Node = null
var _spellbook_ui: Node = null
var _spell_hotbar_ui: Node = null
var _character_panel: Node = null
var _context_menu: ContextMenuUI = null
var _work_ui: WorkUI = null
var _craft_ui: CraftUI = null
var _market_ui: MarketUI = null
var _bits: Array = []                   # chips and sparks flying
var _approach: Array[Vector2i] = []     # steps left to what we want to work on
var _on_arrival := Callable()
var _pause_menu: PauseMenuUI = null
var _death_screen: DeathScreenUI = null
# Bank UI
var _bank_ui: BankUI = null
var _pets_ui: PetsUI = null
# Trade UI
var _trade_ui: TradeUI = null
# Quest UI
var _quest_ui: QuestUI = null
var _quest_dialog_ui: QuestDialogUI = null
## Respawn destination held while death screen is showing; applied on player confirm.
var _pending_respawn: Dictionary = {}
## Maps we have already switched to but the server has not confirmed yet, oldest
## first. While this is not empty, other characters' updates are about a map we
## have left, so they are ignored.
var _predicted_maps: Array[int] = []
## Steps sent but not yet acknowledged: {seq, heading}.
var _pending_moves: Array[Dictionary] = []
var _move_seq: int = 0
## Set after stepping onto a door: input waits for the server's answer to this move.
var _awaited_move: int = -1
## map_id -> bool, see _has_ground().
var _ground_cache: Dictionary = {}
## Pre-seed reverse neighbor after cardinal exit: {dir, map_id, tiles}.
var _pending_reverse_neighbor: Dictionary = {}
## SetChar packets buffered while the death screen is blocking _load_map_at.
var _pending_set_chars: Array = []
## Ground items received while the death screen is up, replayed after respawn.
var _pending_ground_items: Array = []
var _level_up_ui: Node = null

## Day/night lighting
var _time_of_day:     float = 8.0     # in-game hours 0-24, set by server
var _night_layer:     CanvasLayer    = null  # overlay between world (0) and HUD (10)
var _night_overlay:   ColorRect      = null
var _player_light:    PointLight2D   = null
var _light_tex:       ImageTexture   = null  # generated radial gradient

# Addiction-loop UIs
var _achievement_ui: Node = null
var _leaderboard_ui: Node = null
var _bounty_ui: Node = null
var _event_ui:  Node = null
var _enchanting_ui: Node = null

## Drunk visual overlay
var _drunk_layer: CanvasLayer = null
var _drunk_overlay: ColorRect = null
var _drunk_remaining: float = 0.0
var _drunk_duration: float = 0.0
var _drunk_time: float = 0.0   # running time for oscillation

const _FX_DRUNK := 5


## World-space damage floaters drawn via _draw() using draw_string().
## Each entry: {text, wx, wy, alpha, color, timer}
var _world_floaters: Array = []

## Corpse visuals drawn at death tile, auto-despawn after CORPSE_DURATION seconds.
## Each entry: {grh_index, x, y, timer}
const CORPSE_DURATION: float = 30.0
var _corpses: Array = []
var _tint := Color.WHITE             # what _blit colours pictures with

## Spell visual effects. Each entry is a Dictionary:
##   projectile: {type="proj",  from, to, timer, max_timer, color}
##   aoe ring:   {type="aoe",   center, timer, max_timer, max_r, color}
##   flash:      {type="flash", center, timer, max_timer, color}
##   chain:      {type="chain", points, timer, max_timer, color}
var _spell_effects: Array = []

## NPC id of the last shop we requested, so _on_shop_list can forward it.
var _last_shop_npc_id: int = 0

## Quest indicators: npc_instance_id (int) -> "!" or "?" string
var _quest_indicators: Dictionary = {}

## Training dummy (local combat test target, target_id -1 in CombatSystem)
var _dummy_tile: Vector2i = Vector2i.ZERO
var _dummy_char: CharData = null

## Seconds remaining for the player attack animation flash
## How long one swing takes, in seconds.
const SWING_TIME := 0.38
const HEADING_DIR := [Vector2(0, -1), Vector2(1, 0), Vector2(0, 1), Vector2(-1, 0)]

## AOE aim mode: spell_id > 0 means we're waiting for a right-click ground target
var _aoe_aim_spell: int = 0       # GROUND_AOE aim: left/right-click ground to fire
var _pending_cast_spell: int = 0  # SINGLE_ENEMY aim: left-click NPC to fire
var _pending_ability: int = 0     # Ranged ability aim: left-click NPC to fire

## Keyboard target (Tab cycling). 0 = none.
var _kb_target_id: int = 0

## Neighbor map tiles for seamless border rendering: direction → tiles dict.
var _neighbor_tiles: Dictionary = {}
## Neighbor map IDs currently loaded: direction → map_id.
var _neighbor_ids: Dictionary = {}

## ---------------------------------------------------------------------------
## Sound constants (VB6 snd{N}.wav numbering — see server/game_server.gd)
## ---------------------------------------------------------------------------
## Footstep sound — VB6 used SOUND_BUMP (1) for wall bumps, but there is no
## dedicated footstep in the original; we re-use the closest ambient clink.
## snd1 = BUMP, snd34 = SWORDSWING.  Footstep is intentionally silent (0)
## by default — replace with a WAV number once a suitable sound is added.
const SND_FOOTSTEP : int = 0   # 0 = disabled; set to a valid snd number to enable
const SND_UI_CLICK : int = 58  # snd58 = CLICK (used for inventory/UI opens in VB6)


## Per-character animation state (mirrors VB6 Char type).
class CharData:
	var active: bool = true
	var heading: int = 3        # SOUTH (VB6: NORTH=1 EAST=2 SOUTH=3 WEST=4)
	var tile_pos: Vector2i
	var move_offset: Vector2 = Vector2.ZERO  # Float pixels for smooth NPC slide
	var moving: bool = false
	var swing: float = -1.0       # 0..1 while swinging, otherwise -1
	var swing_art: int = 0        # weapon art being swung
	var work: int = 0             # skill being worked at, 0 = none
	var work_tile: Vector2i
	var work_t: float = 0.0       # seconds since it began
	var work_sign: float = 0.0    # a bite or a glint: seconds it still shows
	var body_idx: int = 1
	## Base body index before any armor/clothing override.
	## Preserved so that unequipping armor restores the original body sprite.
	var base_body_idx: int = 1
	var head_idx: int = 1
	var weapon_idx: int = 0
	var shield_idx: int = 0
	var hp: int = 0
	var max_hp: int = 0
	var body_anims: Array = []    # 4 x GrhAnimator [N, E, S, W]
	var weapon_anims: Array = []  # 4 x GrhAnimator
	var shield_anims: Array = []  # 4 x GrhAnimator
	var char_name: String = ""
	var is_criminal: bool = false
	var peaceful: bool = false   # not something to fight
	var mount: int = 0           # species being ridden
	var ride_t: float = 0.0      # seconds of its stride
	var stood: float = 0.0       # seconds since the last step


# ---------------------------------------------------------------------------
# Lifecycle
# ---------------------------------------------------------------------------

func _ready() -> void:
	texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	tex_cache = TextureCache.new()
	_camera.zoom = Vector2(2.0, 2.0)

	# Wire Network signals → WorldMap handlers
	Network.on_world_state.connect(_on_net_world_state)
	Network.on_set_char.connect(_on_net_set_char)
	Network.on_move_char.connect(_on_net_move_char)
	Network.on_remove_char.connect(_on_net_remove_char)
	Network.on_map_change.connect(_on_net_map_change)
	Network.on_move_ack.connect(_on_net_move_ack)
	Network.on_play_sound.connect(_on_net_play_sound)
	Network.on_chat.connect(_on_net_chat)
	Network.on_kicked.connect(_on_net_kicked)
	Network.on_damage.connect(_on_net_damage)
	Network.on_swing.connect(_start_swing)
	Network.on_work.connect(_on_work)
	Network.on_prompt.connect(func(_skill: int, ms: int) -> void:
		var me := _chars.get(_player_idx, null) as CharData
		if me != null and me.work != 0:
			me.work_sign = ms / 1000.0
			if me.work == 21 or me.work == 20:
				_chips(_work_spot(me), 9 if me.work == 21 else 20, 9)
			AudioManager.play_sound(SND_UI_CLICK))
	Network.on_craft_hit.connect(func(_blow: int, points: int) -> void:
		var me := _chars.get(_player_idx, null) as CharData
		if me != null and me.work != 0:
			me.work_t = WORK_BEAT * 0.46       # the next blow falls now
			_chips(_work_spot(me), me.work, 4 + points / 7, true))
	Network.on_combat_state.connect(_on_net_combat_state)
	Network.shop_list_received.connect(_on_shop_list)
	Network.on_ability_shop.connect(_on_ability_shop_received)
	Network.rain_changed.connect(_on_rain_changed)
	Network.on_ground_item_add.connect(_on_ground_item_add)
	Network.on_ground_item_remove.connect(_on_ground_item_remove)
	Network.on_corpse.connect(_on_net_corpse)
	Network.on_spell_cast.connect(_on_spell_cast_fx)
	Network.on_spell_hit.connect(_on_spell_hit_fx)
	Network.on_spell_chain.connect(_on_spell_chain_fx)
	Network.on_projectile.connect(_on_net_projectile)

	# Map transition fade overlay (CanvasLayer so it covers the whole screen)

	# HUD (always visible)
	_hud_ui = preload("res://scripts/ui/hud_ui.gd").new()
	add_child(_hud_ui)

	# Inventory (toggle with I)
	_inventory_ui = preload("res://scripts/ui/inventory_ui.gd").new()
	add_child(_inventory_ui)
	_inventory_ui.enchant_requested.connect(_on_enchant_requested)

	# Chat box (layer 8, below HUD)
	_chat_ui = preload("res://scripts/ui/chat_ui.gd").new()
	add_child(_chat_ui)

	# Minimap (layer 9, top-right, collapsible) — must be ready before _load_map
	_minimap = preload("res://scripts/ui/minimap_ui.gd").new()
	add_child(_minimap)
	_minimap.set_world(self)

	# Load the map — UI nodes must exist first so update_map fires correctly.
	if Network.state == Network.State.DISCONNECTED:
		# Offline / training dummy mode
		PlayerState.seed_offline_debug()
		_load_map(cur_map_id)
	elif Network.state == Network.State.CONNECTED and \
			not Network.last_world_state.is_empty():
		# World scene loaded after char select; server already sent S_WORLD_STATE.
		var ws := Network.last_world_state
		_load_map_at(ws["map_id"], Vector2i(ws["x"], ws["y"]))

	# Spellbook (layer 9, legacy — still toggled with B for power users)
	_spellbook_ui = preload("res://scripts/ui/spellbook_ui.gd").new()
	add_child(_spellbook_ui)

	# Spell hotbar (legacy visual hidden; kept only for spell shop panel)
	_spell_hotbar_ui = preload("res://scripts/ui/spell_hotbar_ui.gd").new()
	add_child(_spell_hotbar_ui)
	Network.on_spell_shop.connect(_on_spell_shop)

	# Unified character panel (layer 15, C key)
	_character_panel = preload("res://scripts/ui/character_panel_ui.gd").new()
	add_child(_character_panel)
	_character_panel.use_requested.connect(_use_from_list)
	_character_panel.quests_requested.connect(func() -> void: _quest_ui.open())
	_character_panel.pets_requested.connect(func() -> void: _pets_ui.open())

	# Wire unified HUD hotbar → slot routing
	if _hud_ui != null:
		(_hud_ui as HudUI).slot_activated.connect(_on_hotbar_slot_activated)

	# Right-click context menu
	_context_menu = ContextMenuUI.new()
	add_child(_context_menu)

	# Skill progress bar (layer 11 — above HUD)
	_work_ui = WorkUI.new()
	add_child(_work_ui)
	_craft_ui = CraftUI.new()
	add_child(_craft_ui)
	_craft_ui.work_requested.connect(_go_and_work)
	_craft_ui.craft_requested.connect(func(skill: int, recipe: int, gem: int) -> void:
		_go_and(_work_place(skill, false), func() -> void: Network.send_craft(recipe, gem)))
	_pets_ui = PetsUI.new()
	add_child(_pets_ui)
	_market_ui = MarketUI.new()
	add_child(_market_ui)
	Network.on_skill_progress.connect(_on_skill_progress)

	# Death screen (layer 19 — below pause menu)
	_death_screen = DeathScreenUI.new()
	add_child(_death_screen)
	_death_screen.respawn_confirmed.connect(_on_death_respawn_confirmed)
	Network.on_death.connect(_on_net_death)
	Network.disconnected_from_server.connect(_on_disconnected)

	# Level-up fanfare (layer 18 — above HUD, below death/pause)
	_level_up_ui = preload("res://scripts/ui/level_up_ui.gd").new()
	add_child(_level_up_ui)
	Network.on_xp_gain.connect(_on_net_xp_gain)
	Network.on_level_up.connect(_on_net_level_up)

	# Pause / ESC menu (layer 20 — topmost)
	_pause_menu = PauseMenuUI.new()
	add_child(_pause_menu)
	_pause_menu.resume_requested.connect(func() -> void: pass)
	_pause_menu.quit_to_menu_requested.connect(_on_quit_to_menu)

	# Bank UI
	_bank_ui = preload("res://scripts/ui/bank_ui.gd").new()
	add_child(_bank_ui)
	_bank_ui.market_requested.connect(func() -> void: _market_ui.open())

	# Trade UI
	_trade_ui = preload("res://scripts/ui/trade_ui.gd").new()
	add_child(_trade_ui)

	# Quest journal (layer 6, collapsible, Q key)
	_quest_ui = preload("res://scripts/ui/quest_ui.gd").new()
	_quest_ui.world = self
	add_child(_quest_ui)

	# Quest offer/turn-in dialog (layer 12, modal)
	_quest_dialog_ui = preload("res://scripts/ui/quest_dialog_ui.gd").new()
	add_child(_quest_dialog_ui)
	_quest_dialog_ui.accepted.connect(_on_quest_dialog_accepted)
	_quest_dialog_ui.turned_in.connect(_on_quest_dialog_turnin)

	# Achievement UI (A key)
	_achievement_ui = preload("res://scripts/ui/achievement_ui.gd").new()
	add_child(_achievement_ui)

	# Leaderboard UI (L key)
	_leaderboard_ui = preload("res://scripts/ui/leaderboard_ui.gd").new()
	add_child(_leaderboard_ui)

	# Bounty tracker (no panel — state only)
	_bounty_ui = preload("res://scripts/ui/bounty_ui.gd").new()
	add_child(_bounty_ui)

	# Duel UI (challenge popup, active HUD, spectator bets)
	var _duel_ui := preload("res://scripts/ui/duel_ui.gd").new()
	add_child(_duel_ui)

	# Event/tournament/login reward banners
	_event_ui = preload("res://scripts/ui/event_ui.gd").new()
	add_child(_event_ui)

	# Enchanting UI (opened from inventory right-click)
	_enchanting_ui = preload("res://scripts/ui/enchanting_ui.gd").new()
	add_child(_enchanting_ui)

	# Day/night lighting — dark overlay on layer 5 (above world=0, below HUD=10).
	# This guarantees the HUD is never dimmed regardless of Godot API version.
	_night_layer = CanvasLayer.new()
	_night_layer.layer = 5
	add_child(_night_layer)
	_night_overlay = ColorRect.new()
	_night_overlay.color = Color(0.0, 0.0, 0.0, 0.0)
	_night_layer.add_child(_night_overlay)
	_night_overlay.set_anchors_preset(Control.PRESET_FULL_RECT)

	# Player point light — visible at night, radius driven by gear/skill
	_light_tex = _make_light_texture(256)
	_player_light = PointLight2D.new()
	_player_light.texture = _light_tex
	_player_light.texture_scale = 1.0
	_player_light.energy = 1.5
	_player_light.shadow_enabled = false
	_player_light.visible = false
	add_child(_player_light)

	# Quest network signals
	Network.on_quest_offer.connect(_on_net_quest_offer)
	Network.on_quest_update.connect(_on_net_quest_update)
	Network.on_quest_complete.connect(_on_net_quest_complete)
	Network.on_quest_indicators.connect(_on_quest_indicators)
	Network.on_title_update.connect(_on_net_title_update)
	Network.on_time_of_day.connect(_on_net_time_of_day)
	Network.on_rare_drop.connect(_on_net_rare_drop)

	# Rebuild player visuals when equipment changes
	PlayerState.equipment_changed.connect(_on_equipment_changed)

	# Brief weapon animation when a skill fires
	CombatSystem.skill_used.connect(_on_skill_used)

	# Drunk screen overlay (CanvasLayer above everything — fades as you sober up)
	_drunk_layer = CanvasLayer.new()
	_drunk_layer.layer = 25
	add_child(_drunk_layer)
	_drunk_overlay = ColorRect.new()
	_drunk_overlay.color = Color(0.05, 0.55, 0.1, 0.0)
	_drunk_layer.add_child(_drunk_overlay)  # must be in tree before setting anchors
	_drunk_overlay.set_anchors_preset(Control.PRESET_FULL_RECT)
	_drunk_overlay.visible = false
	Network.on_status_applied.connect(_on_status_applied_fx)
	Network.on_status_removed.connect(_on_status_removed_fx)
	Network.world_ready()


func load_map(map_id: int) -> void:
	_load_map(map_id)


## Load map and place player at the map's default start position.
func _load_map(map_id: int) -> void:
	var spot := GameData.place(map_id, 50, 49)
	if GameData.is_world(spot["map"]):
		_load_map_at(spot["map"], Vector2i(spot["x"], spot["y"]))
		return
	var map := GameData.get_map(map_id)
	if map.is_empty():
		push_error("[WorldMap] Map %d not found - run tools/run_pipeline.py first" % map_id)
		return
	var sp: Dictionary = map.get("start_pos", {"x": 10, "y": 10})
	_load_map_at(map_id, Vector2i(sp.get("x", 10), sp.get("y", 10)))


## Load map and place player at a specific tile (used for exits and direct calls).
func _load_map_at(map_id: int, spawn: Vector2i) -> void:
	var map := GameData.get_map(map_id)
	if map.is_empty():
		push_error("[WorldMap] Map %d not found" % map_id)
		return

	# Preserve current player appearance before clearing
	var prev_player := _chars.get(_player_idx, null) as CharData
	var prev_body   := prev_player.body_idx   if prev_player != null else 1
	var prev_head   := prev_player.head_idx   if prev_player != null else 1
	var prev_wpn    := prev_player.weapon_idx if prev_player != null else 0
	var prev_shd    := prev_player.shield_idx if prev_player != null else 0
	var prev_head_v := prev_player.heading    if prev_player != null else 3

	if not GameData.is_world(map_id):
		_forget_world()
		_tiles = map.get("tiles", {})
	elif not GameData.is_world(cur_map_id) or _world_cells.is_empty():
		_forget_world()
		_tiles = {}
	cur_map_id = map_id
	if GameData.is_world(map_id):
		_stream_world(spawn)
	# Trust server-provided spawn directly — server validates walkability.
	# Only fall back to _safe_spawn for offline/debug mode.
	if Network.state == Network.State.CONNECTED:
		cam_tile = spawn
	else:
		cam_tile = _safe_spawn(spawn, _tiles)
	_cam_target = Vector2(cam_tile * TILE)
	_cam_pixel  = _cam_target        # snap camera instantly
	if is_inside_tree():
		_camera.position = _cam_pixel  # sync Camera2D immediately
	_world_floaters.clear()
	_spell_effects.clear()
	_neighbor_tiles.clear()
	_neighbor_ids.clear()
	# Pre-seed reverse neighbor: the map we just left renders behind us.
	if not _pending_reverse_neighbor.is_empty():
		var rdir: String = _pending_reverse_neighbor["dir"]
		_neighbor_tiles[rdir] = _pending_reverse_neighbor["tiles"]
		_neighbor_ids[rdir]   = _pending_reverse_neighbor["map_id"]
		_pending_reverse_neighbor = {}
	_chars.clear()
	_ground_items.clear()
	_corpses.clear()

	# Player placeholder — preserves appearance; overwritten by _on_net_set_char in online mode.
	_chars[_player_idx] = _make_char(prev_body, prev_head, prev_wpn, prev_shd, cam_tile, prev_head_v)

	if Network.state != Network.State.CONNECTED:
		# Offline / debug mode only — online NPCs come from server via S_SET_CHAR.
		_spawn_map_npcs()
		_spawn_training_dummy(spawn)
	else:
		_map_npcs.clear()  # Ensure no stale local NPCs bleed into online mode.

	# Play map music (music field is e.g. "3-1" — take the first number)
	var music_str: String = map.get("music", "0")
	var music_num := int(music_str.split("-")[0])
	if music_num > 0:
		AudioManager.play_music(music_num)

	_update_neighbors()

	if _minimap != null:
		var map_name: String = map.get("name", "")
		if GameData.is_world(map_id):
			_minimap.show_world()
		else:
			_minimap.update_map(_tiles, map_name)

	print("[WorldMap] Map %d loaded: %d tiles, %d NPCs, spawn %s" % [
		map_id, _tiles.size(), _map_npcs.size(), cam_tile])


## Keep the pieces of the big world around a tile loaded.
func _stream_world(center: Vector2i) -> void:
	for cell in _world_jobs.keys():
		if WorkerThreadPool.is_task_completed(_world_jobs[cell]["task"]):
			_finish_world_job(cell)
	for cell in _cells_near(center, WORLD_LOAD):
		if not _world_cells.has(cell) and not _world_jobs.has(cell):
			var job := {"task": 0, "result": {}}
			job["task"] = WorkerThreadPool.add_task(func(): job["result"] = GameData.load_world_cell(cell))
			_world_jobs[cell] = job
	for cell in _cells_near(center, WORLD_NEED):
		if _world_jobs.has(cell):
			_finish_world_job(cell)
	var keep := _cells_near(center, WORLD_DROP)
	for cell in _world_cells.keys():
		if cell not in keep:
			for key in _world_cells[cell]["tiles"]:
				_tiles.erase(key)
			_world_cells.erase(cell)
			break   # one at a time is plenty

	var zone := GameData.world_cell(center)
	if zone != _world_zone and _world_cells.has(zone):
		_world_zone = zone
		var music := int(str(_world_cells[zone]["music"]).split("-")[0])
		if music > 0:
			AudioManager.play_music(music)


## The land cells within r tiles of a tile.
func _cells_near(center: Vector2i, r: int) -> Array:
	var out: Array = []
	var a := GameData.world_cell(center - Vector2i(r, r))
	var b := GameData.world_cell(center + Vector2i(r, r))
	for y in range(a.y, b.y + 1):
		for x in range(a.x, b.x + 1):
			if GameData.world_map_at(Vector2i(x, y)) > 0:
				out.append(Vector2i(x, y))
	return out


func _finish_world_job(cell: Vector2i) -> void:
	WorkerThreadPool.wait_for_task_completion(_world_jobs[cell]["task"])
	_world_cells[cell] = _world_jobs[cell]["result"]
	_world_jobs.erase(cell)
	_tiles.merge(_world_cells[cell]["tiles"])


func _forget_world() -> void:
	for cell in _world_jobs:
		WorkerThreadPool.wait_for_task_completion(_world_jobs[cell]["task"])
	_world_jobs.clear()
	_world_cells.clear()
	_world_zone = Vector2i(-1, -1)


func _exit_tree() -> void:
	_forget_world()


## Whether a tile is on the current map at all.
func _on_map(t: Vector2i) -> bool:
	if GameData.is_world(cur_map_id):
		return GameData.world_map_at(GameData.world_cell(t)) > 0
	return t.x >= 1 and t.x <= 100 and t.y >= 1 and t.y <= 100


## Find the nearest walkable tile at or near the preferred spawn.
## Searches outward in rings so water/blocked spawns don't strand the player.
func _safe_spawn(preferred: Vector2i, tiles: Dictionary) -> Vector2i:
	if _spawn_tile_ok(preferred, tiles):
		return preferred
	for radius in range(1, 8):
		for ddx in range(-radius, radius + 1):
			for ddy in range(-radius, radius + 1):
				if abs(ddx) != radius and abs(ddy) != radius:
					continue  # Only perimeter of this ring
				var t: Vector2i = preferred + Vector2i(ddx, ddy)
				if _spawn_tile_ok(t, tiles):
					return t
	push_warning("[WorldMap] No walkable spawn near %s" % str(preferred))
	return preferred


func _spawn_tile_ok(t: Vector2i, tiles: Dictionary) -> bool:
	if is_same(tiles, _tiles):
		if not _on_map(t):
			return false
	elif t.x < 1 or t.x > 100 or t.y < 1 or t.y > 100:
		return false
	return tiles.get("%d,%d" % [t.y, t.x], {}).get("blocked", 0) == 0


## Load or unload adjacent map tile data for seamless border rendering.
## Called after each map load and each tile step.
func _update_neighbors() -> void:
	if GameData.is_world(cur_map_id):
		_stream_world(cam_tile)
		return
	var md := GameData.get_map(cur_map_id)
	# [direction, exit_key, distance_from_that_edge, exit_key of the way back]
	var checks := [
		["north", "north_exit", cam_tile.y, "south_exit"],
		["south", "south_exit", 101 - cam_tile.y, "north_exit"],
		["west",  "west_exit",  cam_tile.x, "east_exit"],
		["east",  "east_exit",  101 - cam_tile.x, "west_exit"],
	]
	for entry in checks:
		var dir: String  = entry[0]
		var key: String  = entry[1]
		var dist: int    = entry[2]
		var exit_id: int = md.get(key, 0)
		if dist <= NEIGHBOR_PRELOAD and _edge_open(cur_map_id, exit_id, entry[3]):
			if _neighbor_ids.get(dir, 0) != exit_id:
				var nm := GameData.get_map(exit_id)
				if not nm.is_empty():
					_neighbor_tiles[dir] = nm.get("tiles", {})
					_neighbor_ids[dir]   = exit_id
		else:
			_neighbor_tiles.erase(dir)
			_neighbor_ids.erase(dir)


## Populate _map_npcs from tile npc_index values on the current map.
func _spawn_map_npcs() -> void:
	_map_npcs.clear()
	_map_npc_meta.clear()
	var npc_id := 0
	for tile_key in _tiles:
		var tile: Dictionary = _tiles[tile_key]
		var npc_idx: int = tile.get("npc_index", 0)
		if npc_idx <= 0:
			continue
		var npc_data := GameData.get_npc(npc_idx)
		if npc_data.is_empty():
			continue
		var parts := str(tile_key).split(",")
		var ty := int(parts[0])
		var tx := int(parts[1])
		var c := _make_char(
			npc_data.get("body", 1),
			npc_data.get("head", 1),
			npc_data.get("weapon_anim", 0),
			npc_data.get("shield_anim", 0),
			Vector2i(tx, ty),
			npc_data.get("heading", 3)
		)
		c.char_name = npc_data.get("name", "")
		_map_npcs[npc_id] = c
		# Store vendor metadata for offline shop interaction
		var is_hostile: bool = npc_data.get("hostile", 0) != 0
		var attackable: bool = npc_data.get("attackable", 0) != 0
		var inventory: Array = npc_data.get("inventory", [])
		if (not is_hostile) and (not attackable) and inventory.size() >= 5:
			var shop_items: Array = []
			for inv_entry in inventory:
				var oi := int(inv_entry.get("obj_index", 0))
				if oi > 0:
					shop_items.append(oi)
			_map_npc_meta[npc_id] = {
				"npc_type": 2,
				"items": shop_items,
				"name": npc_data.get("name", ""),
			}
		npc_id += 1
	# Hardcoded vendors for specific maps (mirrors server's _spawn_hardcoded_npcs)
	_spawn_offline_vendors(npc_id)


## Spawn hardcoded vendors for offline mode (mirrors server's _spawn_hardcoded_npcs).
## Supports {"npc_index": N, "x": X, "y": Y} to load body/head/items from NPC.dat,
## or a fully-specified dict for custom NPCs.
func _spawn_offline_vendors(start_id: int) -> void:
	var pos_defs: Array = []
	match cur_map_id:
		1:
			pos_defs = [
				{"npc_index": 93, "x": 55, "y": 15},
				{"npc_index": 31, "x": 65, "y": 12},
			]
		3:
			pos_defs = [
				{"body": 22, "head": 13, "x": 14, "y": 9, "heading": 3,
				 "name": "Merchant Tim",
				 "items": [6, 19, 20, 21, 22, 8, 306, 7, 80, 185, 178, 153,
						   216, 244, 212, 57, 58, 59, 46, 43, 41]},
				{"body": 5, "head": 8, "x": 19, "y": 14, "heading": 3,
				 "name": "Sylvara the Arcanist", "npc_type": 3, "items": []},
				{"npc_index": 11, "x": 30, "y": 12},
				{"npc_index": 12, "x": 38, "y": 12},
				{"npc_index": 55, "x": 48, "y": 12},
				{"npc_index": 48, "x": 28, "y": 20},
				{"npc_index": 93, "x": 40, "y": 20},
				{"npc_index": 31, "x": 52, "y": 20},
			]
		18:
			pos_defs = [
				{"npc_index": 11, "x": 35, "y": 45},
				{"npc_index": 48, "x": 47, "y": 45},
				{"npc_index": 93, "x": 58, "y": 45},
				{"npc_index": 31, "x": 40, "y": 62},
			]
		80:
			pos_defs = [
				{"npc_index": 11, "x": 35, "y": 40},
				{"npc_index": 12, "x": 52, "y": 35},
				{"npc_index": 48, "x": 62, "y": 35},
				{"npc_index": 93, "x": 42, "y": 58},
				{"npc_index": 31, "x": 55, "y": 58},
			]
		115:
			pos_defs = [
				{"npc_index": 55, "x": 55, "y": 50},
				{"npc_index": 48, "x": 50, "y": 30},
				{"npc_index": 31, "x": 30, "y": 75},
				{"npc_index": 93, "x": 45, "y": 40},
			]
		140:
			pos_defs = [
				{"npc_index": 55, "x": 68, "y": 42},
				{"npc_index": 12, "x": 50, "y": 25},
				{"npc_index": 48, "x": 25, "y": 18},
				{"npc_index": 93, "x": 40, "y": 42},
				{"npc_index": 31, "x": 20, "y": 42},
			]
		142:
			pos_defs = [
				{"npc_index": 11, "x": 35, "y": 35},
				{"npc_index": 12, "x": 45, "y": 50},
				{"npc_index": 55, "x": 60, "y": 50},
				{"npc_index": 48, "x": 70, "y": 30},
				{"npc_index": 93, "x": 35, "y": 60},
				{"npc_index": 31, "x": 50, "y": 60},
			]

	var npc_id := start_id
	for d in pos_defs:
		var body: int
		var head: int
		var heading: int = 3
		var name_str: String
		var shop_items: Array = []
		var ntype: int = 0
		var npc_idx: int = d.get("npc_index", 0)

		if npc_idx > 0:
			var npc_data := GameData.get_npc(npc_idx)
			if npc_data.is_empty():
				continue
			body    = npc_data.get("body", 1)
			head    = npc_data.get("head", 1)
			heading = int(npc_data.get("heading", 3))
			if heading <= 0:
				heading = 3
			name_str = npc_data.get("name", "")
			var is_hostile: bool = npc_data.get("hostile", 0) != 0
			var attackable: bool = npc_data.get("attackable", 0) != 0
			var inventory: Array = npc_data.get("inventory", [])
			if (not is_hostile) and (not attackable) and inventory.size() >= 5:
				ntype = 2
				for inv_entry in inventory:
					var oi := int(inv_entry.get("obj_index", 0))
					if oi > 0:
						shop_items.append(oi)
		else:
			body     = d.get("body", 1)
			head     = d.get("head", 1)
			heading  = d.get("heading", 3)
			name_str = d.get("name", "")
			shop_items = d.get("items", [])
			ntype    = d.get("npc_type", 2)

		var c := _make_char(body, head, 0, 0, Vector2i(d["x"], d["y"]), heading)
		c.char_name = name_str
		_map_npcs[npc_id] = c
		_map_npc_meta[npc_id] = {
			"npc_type": ntype,
			"items":    shop_items,
			"name":     name_str,
		}
		npc_id += 1


## Place a training dummy near the spawn point for offline combat testing.
func _spawn_training_dummy(spawn: Vector2i) -> void:
	_dummy_char = null
	# Try offsets in order until we find a walkable tile
	var offsets: Array[Vector2i] = [Vector2i(3, 0), Vector2i(-3, 0), Vector2i(0, 3),
			Vector2i(0, -3), Vector2i(2, 0), Vector2i(0, 2)]
	for off in offsets:
		var t := spawn + off
		if _walkable(t):
			_dummy_tile = t
			_dummy_char = _make_char(1, 1, 0, 0, _dummy_tile, 3)
			CombatSystem.reset_dummy()   # ensure fresh HP on each map load
			_dummy_char.active = CombatSystem.dummy_alive
			return


# ---------------------------------------------------------------------------
# Character factory
# ---------------------------------------------------------------------------

func _make_char(body: int, head: int, weapon: int, shield: int,
		tile: Vector2i, heading: int, hp: int = 0, max_hp: int = 0) -> CharData:
	var c := CharData.new()
	c.body_idx      = body
	c.base_body_idx = body  # Preserve for armor unequip restoration
	c.head_idx      = head
	c.weapon_idx    = weapon
	c.shield_idx    = shield
	c.tile_pos      = tile
	c.heading       = heading
	c.hp            = hp
	c.max_hp        = max_hp
	_build_anims(c)
	return c


func _build_anims(c: CharData) -> void:
	c.body_anims.clear()
	c.weapon_anims.clear()
	c.shield_anims.clear()

	var bw: Array = GameData.get_body(c.body_idx).get("walk", [0, 0, 0, 0])
	var ww: Array = GameData.get_weapon_anim(c.weapon_idx).get("walk", [0, 0, 0, 0])
	var sw: Array = GameData.get_shield_anim(c.shield_idx).get("walk", [0, 0, 0, 0])

	for i in 4:
		var ba := GrhAnimator.new()
		ba.init(bw[i] if i < bw.size() else 0)
		var wa := GrhAnimator.new()
		wa.init(ww[i] if i < ww.size() else 0)
		var sa := GrhAnimator.new()
		sa.init(sw[i] if i < sw.size() else 0)
		c.body_anims.append(ba)
		c.weapon_anims.append(wa)
		c.shield_anims.append(sa)


# ---------------------------------------------------------------------------
# Public API (called by Network.gd in Phase 3+)
# ---------------------------------------------------------------------------

## Add or update a character received from the server.
func set_char(c_idx: int, body: int, head: int, weapon: int, shield: int,
		tile: Vector2i, heading: int, name_str: String = "", hp: int = 0, max_hp: int = 0,
		is_criminal: bool = false, peaceful: bool = false) -> void:
	var c := _make_char(body, head, weapon, shield, tile, heading, hp, max_hp)
	c.char_name = name_str
	c.is_criminal = is_criminal
	c.peaceful = peaceful
	c.mount = Network.mounts.get(c_idx, 0)
	var before := _chars.get(c_idx, null) as CharData
	if before != null:   # a change of looks must not cut a swing short
		c.ride_t = before.ride_t
		c.swing = before.swing
		c.swing_art = before.swing_art
		c.work = before.work
		c.work_tile = before.work_tile
		c.work_t = before.work_t
	_chars[c_idx] = c
	# Store combat classification so targeting can skip service/vendor NPCs.
	if c_idx >= 10001 and not name_str.is_empty():
		var npc_type := 0 if peaceful else 1   # 0 = never a combat target
		_map_npc_meta[c_idx] = {"npc_type": npc_type, "name": name_str, "items": []}


## Remove a character.
func remove_char(c_idx: int) -> void:
	_chars.erase(c_idx)


## Smoothly move a character to a new tile.
func move_char_to(c_idx: int, new_tile: Vector2i) -> void:
	if not _chars.has(c_idx):
		return
	var c: CharData = _chars[c_idx]
	var d := new_tile - c.tile_pos
	if d == Vector2i.ZERO:
		return
	c.move_offset = Vector2(-d.x * TILE, -d.y * TILE)
	c.moving      = true
	c.tile_pos    = new_tile
	if   d.x > 0: c.heading = 2   # EAST
	elif d.x < 0: c.heading = 4   # WEST
	elif d.y < 0: c.heading = 1   # NORTH
	else:         c.heading = 3   # SOUTH
	var di := _hidx(c.heading)
	for anims in [c.body_anims, c.weapon_anims, c.shield_anims]:
		if di < anims.size():
			(anims[di] as GrhAnimator).started = true


# ---------------------------------------------------------------------------
# Per-frame update
# ---------------------------------------------------------------------------

func _process(delta: float) -> void:
	if not GameData.is_loaded:
		return

	_handle_input()
	_advance_movement(delta)
	if not _world_jobs.is_empty():
		_stream_world(cam_tile)
	_update_lighting()

	for c in _chars.values() + [_dummy_char]:
		if c != null and c.swing >= 0.0:
			c.swing += delta / SWING_TIME
			if c.swing >= 1.0:
				c.swing = -1.0
		if c != null and c.work != 0:
			_advance_work(c, delta)
	_advance_bits(delta)

	# Tick walk animations + tile animations at ~30fps (original VB6 rate)
	_anim_acc += delta
	var ticks := int(_anim_acc * 30.0)
	if ticks > 0:
		_anim_acc -= float(ticks) / 30.0
		_tile_anim_tick += ticks
		for _i in ticks:
			_tick_anims()

	# Sync training dummy visibility to CombatSystem state
	if _dummy_char != null:
		_dummy_char.active = CombatSystem.dummy_alive

	# Tick world-space damage floaters
	if _world_floaters.size() > 0:
		for i in range(_world_floaters.size() - 1, -1, -1):
			var f: Dictionary = _world_floaters[i]
			f["timer"] -= delta
			f["wy"]    -= 24.0 * delta   # float upward in world space
			f["alpha"]  = clampf(f["timer"] / 0.8, 0.0, 1.0)
			if f["timer"] <= 0.0:
				_world_floaters.remove_at(i)
		queue_redraw()

	# Tick corpse despawn timers
	if _corpses.size() > 0:
		for i in range(_corpses.size() - 1, -1, -1):
			_corpses[i]["timer"] -= delta
			if _corpses[i]["timer"] <= 0.0:
				_corpses.remove_at(i)
		queue_redraw()

	# Tick spell visual effects
	if _spell_effects.size() > 0:
		for i in range(_spell_effects.size() - 1, -1, -1):
			_spell_effects[i]["timer"] -= delta
			if _spell_effects[i]["timer"] <= 0.0:
				_spell_effects.remove_at(i)
		queue_redraw()

	# Drunk camera tilt + green overlay — fades as sobriety returns
	if _drunk_remaining > 0.0:
		_drunk_remaining -= delta
		_drunk_time += delta
		var frac: float = clampf(_drunk_remaining / maxf(_drunk_duration, 0.001), 0.0, 1.0)
		var pulse: float = (sin(_drunk_time * 1.5) * 0.5 + 0.5) * 0.12 * frac
		_drunk_overlay.color.a = pulse
		_camera.rotation = sin(_drunk_time * 0.7) * 0.05 * frac
		if _drunk_remaining <= 0.0:
			_drunk_remaining = 0.0
			_drunk_overlay.visible = false
			_camera.rotation = 0.0

	_camera.position = _cam_pixel
	queue_redraw()


func _hidx(heading: int) -> int:
	## Convert VB6 heading (1-4) to array index (0-3).
	return clampi(heading - 1, 0, 3)


func _tick_anims() -> void:
	for c_idx in _chars:
		var c: CharData = _chars[c_idx]
		var di := _hidx(c.heading)
		if c.moving:
			# Walking: animate body + weapon + shield
			for anims in [c.body_anims, c.weapon_anims, c.shield_anims]:
				if di < anims.size():
					(anims[di] as GrhAnimator).tick()
	for npc_id in _map_npcs:
		var c: CharData = _map_npcs[npc_id]
		if not c.moving:
			continue
		var di := _hidx(c.heading)
		for anims in [c.body_anims, c.weapon_anims, c.shield_anims]:
			if di < anims.size():
				(anims[di] as GrhAnimator).tick()


## Slide camera and NPC offsets toward their targets at MOVE_PX_PER_SEC.
func _advance_movement(delta: float) -> void:
	for id in _chars:
		var r: CharData = _chars[id]
		if r.mount != 0:
			r.stood = 0.0 if r.moving else r.stood + delta
			r.ride_t = r.ride_t + delta if r.stood < 0.12 else 0.0
	var me := _chars.get(_player_idx, null) as CharData
	var step := _speed(me) * delta

	# Camera: detect the transition "was moving → just arrived".
	# cam_was_moving is evaluated after _handle_input may have set a new _cam_target,
	# so a newly-started move won't spuriously trigger _finish_player_move this frame.
	var cam_was_moving := (_cam_pixel != _cam_target)
	_cam_pixel = _cam_pixel.move_toward(_cam_target, step)
	if cam_was_moving and _cam_pixel == _cam_target:
		_finish_player_move()

	# NPC characters: slide move_offset toward zero, stop walk anim on arrival.
	for c_idx in _chars:
		if c_idx == _player_idx:
			continue
		var c: CharData = _chars[c_idx]
		if not c.moving:
			continue
		c.move_offset = c.move_offset.move_toward(Vector2.ZERO, _speed(c) * delta)
		if c.move_offset == Vector2.ZERO:
			c.moving = false
			_stop_walk_anims(c)
	for npc_id in _map_npcs:
		var c: CharData = _map_npcs[npc_id]
		if not c.moving:
			continue
		c.move_offset = c.move_offset.move_toward(Vector2.ZERO, step)
		if c.move_offset == Vector2.ZERO:
			c.moving = false
			_stop_walk_anims(c)


## Pixels per second on foot or in the saddle.
func _speed(c: CharData) -> float:
	if c == null or c.mount == 0:
		return MOVE_PX_PER_SEC
	return MOVE_PX_PER_SEC * (1.0 + float(GameData.pet_kind(c.mount).get("ride", {}).get("speed", 0)) / 100.0)


func _finish_player_move() -> void:
	var p: CharData = _chars.get(_player_idx, null)
	if p == null:
		return
	p.moving = false
	# Do NOT reset animation here — let it run continuously while walking.
	# _handle_input will stop and reset it when the player releases all keys.

	_step_counter += 1
	if _step_counter % 3 == 0:
		AudioManager.play_footstep()

	# Online, map changes are handled in _try_step and by the server.
	if Network.state != Network.State.CONNECTED:
		var door := _door_at(cam_tile)
		if not door.is_empty():
			door = GameData.place(int(door["map"]), int(door["x"]), int(door["y"]))
			_load_map_at(door["map"], Vector2i(door["x"], door["y"]))
			return

	# No exit — update neighbors for seamless rendering.
	_update_neighbors()


# ---------------------------------------------------------------------------
# Input (local player only — Phase 2 demo)
# ---------------------------------------------------------------------------

## Mouse input: left-click fires spell in aim mode; right-click shows context menu.
func _unhandled_input(event: InputEvent) -> void:
	if not event is InputEventMouseButton:
		return
	var mb := event as InputEventMouseButton
	if not mb.pressed:
		return
	if _chat_ui != null and _chat_ui.is_input_open():
		return

	# Compute world tile from mouse position (shared by all branches)
	var viewport_size: Vector2 = get_viewport().get_visible_rect().size
	var zoom: float = _camera.zoom.x if _camera != null else 2.0
	var world_offset: Vector2 = (mb.position - viewport_size * 0.5) / zoom
	var world_px: Vector2 = _cam_pixel + world_offset
	var tile := Vector2i((world_px / TILE).floor())
	if not GameData.is_world(cur_map_id):
		tile = tile.clamp(Vector2i(1, 1), Vector2i(100, 100))

	# --- Left-click handling ---
	if mb.button_index == MOUSE_BUTTON_LEFT:
		# GROUND_AOE aim mode: left-click fires at clicked tile
		if _aoe_aim_spell > 0:
			var sid := _aoe_aim_spell
			_aoe_aim_spell = 0
			_do_cast_spell(sid, 0, tile.x, tile.y)
			get_viewport().set_input_as_handled()
			return

		if _pending_cast_spell == 0:
			var who := _char_at(tile)
			var c := _chars.get(who, null) as CharData
			if who >= 10001 and (c.peaceful or _quest_indicators.has(who)):      # a shopkeeper: deal with them
				_kb_target_id = who
				(_person_entries(who)[0]["do"] as Callable).call()
				get_viewport().set_input_as_handled()
				return
			if who == 0 and _click_item(tile):
				get_viewport().set_input_as_handled()
				return

		# SINGLE_ENEMY pending cast: left-click on nearest NPC within range
		if _pending_cast_spell > 0:
			var sid := _pending_cast_spell
			_pending_cast_spell = 0
			var best_id := -1
			var best_dist := 999
			for char_id in _chars:
				if char_id == _player_idx:
					continue
				var c: CharData = _chars[char_id]
				if not c.active:
					continue
				# Skip service/vendor NPCs — only npc_type==1 (combat) are valid targets
				var cmeta: Dictionary = _map_npc_meta.get(char_id, {})
				if cmeta.get("npc_type", 1) != 1:
					continue
				var d := maxi(abs(c.tile_pos.x - tile.x), abs(c.tile_pos.y - tile.y))
				if d < best_dist:
					best_dist = d
					best_id = char_id
			for npc_id in _map_npcs:
				var c: CharData = _map_npcs[npc_id]
				if not c.active:
					continue
				var cmeta: Dictionary = _map_npc_meta.get(npc_id, {})
				if cmeta.get("npc_type", 1) != 1:
					continue
				var d := maxi(abs(c.tile_pos.x - tile.x), abs(c.tile_pos.y - tile.y))
				if d < best_dist:
					best_dist = d
					best_id = npc_id
			# Include training dummy (offline target id = -1)
			if _dummy_char != null and _dummy_char.active:
				var d := maxi(abs(_dummy_tile.x - tile.x), abs(_dummy_tile.y - tile.y))
				if d < best_dist:
					best_id = -1
			if best_id != _player_idx:
				_do_cast_spell(sid, best_id, 0, 0)
			get_viewport().set_input_as_handled()
			return

		# RANGED ABILITY aim: left-click fires at nearest NPC to clicked tile
		if _pending_ability > 0:
			var sid := _pending_ability
			_pending_ability = 0
			if _hud_ui != null:
				(_hud_ui as HudUI).hide_aim_mode()
			var best_id := -1
			var best_dist := 999
			for char_id in _chars:
				if char_id == _player_idx:
					continue
				var c: CharData = _chars[char_id]
				if not c.active:
					continue
				var d := maxi(abs(c.tile_pos.x - tile.x), abs(c.tile_pos.y - tile.y))
				if d < best_dist:
					best_dist = d
					best_id = char_id
			for npc_id in _map_npcs:
				var c: CharData = _map_npcs[npc_id]
				if not c.active:
					continue
				var d := maxi(abs(c.tile_pos.x - tile.x), abs(c.tile_pos.y - tile.y))
				if d < best_dist:
					best_dist = d
					best_id = npc_id
			if _dummy_char != null and _dummy_char.active:
				var d := maxi(abs(_dummy_tile.x - tile.x), abs(_dummy_tile.y - tile.y))
				if d < best_dist:
					best_id = -1
			if best_id != _player_idx:
				if Network.state == Network.State.CONNECTED:
					CombatSystem.use_skill(sid, best_id)
				else:
					CombatSystem.use_skill(sid, best_id)
			get_viewport().set_input_as_handled()
			return

		# Left-click on or near an NPC/player selects it as the keyboard target
		var lc_best_id := 0
		var lc_best_dist := 2  # within 2 tiles of click counts as "on" the target
		for char_id in _chars:
			if char_id == _player_idx:
				continue
			var c: CharData = _chars[char_id]
			if not c.active:
				continue
			var d := maxi(abs(c.tile_pos.x - tile.x), abs(c.tile_pos.y - tile.y))
			if d <= lc_best_dist:
				lc_best_dist = d
				lc_best_id = char_id
		for npc_id in _map_npcs:
			var c: CharData = _map_npcs[npc_id]
			if not c.active:
				continue
			var d := maxi(abs(c.tile_pos.x - tile.x), abs(c.tile_pos.y - tile.y))
			if d <= lc_best_dist:
				lc_best_dist = d
				lc_best_id = npc_id
		if _dummy_char != null and _dummy_char.active:
			var d := maxi(abs(_dummy_tile.x - tile.x), abs(_dummy_tile.y - tile.y))
			if d <= lc_best_dist:
				lc_best_id = -1
		if lc_best_id != 0:
			_kb_target_id = lc_best_id
			queue_redraw()
			get_viewport().set_input_as_handled()
			return
		# Deselect target if clicking empty ground
		if _kb_target_id != 0:
			_kb_target_id = 0
			queue_redraw()
		return

	# --- Right-click handling ---
	if mb.button_index != MOUSE_BUTTON_RIGHT:
		return

	# Right-click also fires GROUND_AOE aim mode
	if _aoe_aim_spell > 0:
		var sid := _aoe_aim_spell
		_aoe_aim_spell = 0
		_do_cast_spell(sid, 0, tile.x, tile.y)
		get_viewport().set_input_as_handled()
		return

	# Cancel SINGLE_ENEMY pending cast on right-click without firing
	if _pending_cast_spell > 0:
		_pending_cast_spell = 0
		if _spell_hotbar_ui != null and _spell_hotbar_ui.has_method("hide_aim_mode"):
			_spell_hotbar_ui.hide_aim_mode()
		get_viewport().set_input_as_handled()
		return

	# Cancel ranged ability aim on right-click
	if _pending_ability > 0:
		_pending_ability = 0
		if _hud_ui != null:
			(_hud_ui as HudUI).hide_aim_mode()
		get_viewport().set_input_as_handled()
		return

	_open_menu(tile, mb.global_position)
	get_viewport().set_input_as_handled()


# What can be worked on. The server has the same lists (actions.go).
const TREE_GRHS := [17, 78, 80, 82, 83, 84, 85, 86, 102, 103, 104, 124, 125, 193, 196, 197]
const ROCK_GRH  := 24
const WATER_GRH := 3500
const WORK_RANGE    := 2
const STATION_RANGE := 4
const FORGE_RANGE   := 6   # the forge may stand a little further off than the anvil
const COAL          := 336
const REACH         := 2   # how far away things can be picked up
const APPROACH      := 12  # how far we walk by ourselves to what we clicked


## The right-click menu: whoever was clicked first, then things on the ground,
## work that can be done here, and walking.
func _open_menu(tile: Vector2i, at: Vector2, who := 0) -> void:
	if who == 0:
		who = _char_at(tile)
	if who == 0:
		who = _nearest_char(tile, 1)
	var title := "On the ground"
	var under := ""
	var groups := []
	if who != 0:
		title = _who(who)
		under = _about(who)
		var all := _person_entries(who)
		groups.append({"title": "", "items": all.filter(func(e: Dictionary) -> bool: return not e.get("more", false))})
		groups.append({"title": "Other", "items": all.filter(func(e: Dictionary) -> bool: return e.get("more", false))})

	var items := []
	for id in _items_near(tile, 1).slice(0, 5):
		items.append({"text": "Pick up " + _item_text(_ground_items[id]), "do": _take.bind(id)})
	if items.size() > 1:
		items.append({"text": "Pick up everything", "do": func() -> void: _go_and(tile, _pick_up_near, 1)})
	groups.append({"title": "On the ground" if who != 0 else "", "items": items})

	var work := []
	for s in _skills_at(tile):
		work.append({"text": s["label"], "do": _go_and_work.bind(s["skill_id"], s["arg"])})
	groups.append({"title": "Work", "items": work})

	var others := []
	for id in _chars:
		if id != who and id != _player_idx and others.size() < 4 and (_chars[id] as CharData).active and _tiles_apart((_chars[id] as CharData).tile_pos, tile) <= 1:
			others.append({"text": _who(id) + " ...", "do": _open_menu.bind(tile, at, id)})
	groups.append({"title": "Also here", "items": others})

	if who == 0 and items.is_empty():
		title = "You" if tile == cam_tile else "Here"
		if work.is_empty():
			under = "%d, %d" % [tile.x, tile.y]
	if tile != cam_tile and _walkable(tile):
		groups.append({"title": "", "items": [{"text": "Walk here", "do": _on_context_walk.bind(tile)}]})
	_context_menu.show_menu(at, title, under, groups)


## What can be done with someone, the most likely thing first.
func _person_entries(id: int) -> Array:
	var c := _get_char(id)
	var out := []
	var add := func(text: String, do: Callable, tone := "", more := false) -> void:
		out.append({"text": text, "do": do, "tone": tone, "more": more})
	var near := func(then: Callable, reach: int) -> Callable:       # walk up to them first
		return func() -> void: _go_and(c.tile_pos, then, reach)
	var flags: int = Network.npc_flags.get(id, 0)
	if id < 10001:
		if c.is_criminal:
			add.call("Attack", near.call(_attack.bind(id), 1), "bad")
		add.call("Trade", near.call(_on_context_trade.bind(id), 2))
		if _carries(45):
			add.call("Bandage", near.call(_on_context_skill.bind(23, c.tile_pos), 1), "good")
		add.call("Challenge to a duel", near.call(_on_context_duel.bind(id), 2))
		add.call("Examine", _on_context_examine.bind(id))
		add.call("Carry", near.call(_on_context_carry.bind(id), 1), "", true)
		add.call("Propose marriage", near.call(_on_context_marry.bind(id), 1), "", true)
		if not c.is_criminal:
			add.call("Attack", near.call(_attack.bind(id), 1), "bad", true)
		add.call("Pickpocket", near.call(_on_context_pickpocket.bind(id), 1), "bad", true)
		return out
	if Network.owners.get(id, 0) != 0:
		if id == Network.pet_id:
			for i in Network.pets.size():
				var pet: Dictionary = Network.pets[i]
				if not pet["out"]:
					continue
				if GameData.pet_kind(pet["species"]).has("ride"):
					add.call("Ride", near.call(Network.send_pet.bind(Network.Pet.RIDE, i), 2), "good")
				add.call("Feed", Network.send_pet.bind(Network.Pet.FEED, i))
				add.call("Follow me" if pet["stay"] else "Wait here", Network.send_pet.bind(Network.Pet.STAY, i))
				add.call("Fight for me" if pet["peaceful"] else "Stay out of fights", Network.send_pet.bind(Network.Pet.PEACE, i))
				add.call("Rename", _pets_ui.open.bind(i), "", true)
				add.call("Send to rest", Network.send_pet.bind(Network.Pet.CALL, i), "", true)
		add.call("Examine", _on_context_examine.bind(id))
		return out
	var talk: Callable = near.call(_on_context_talk.bind(id), 3)
	var mark: String = _quest_indicators.get(id, "")
	if not c.peaceful and flags & Network.NPC_QUESTS:      # the guard
		add.call("Ask about work" if mark != "?" else "Hand in the quest", talk, "good" if mark != "" else "")
		add.call("Examine", _on_context_examine.bind(id))
		add.call("Attack", near.call(_attack.bind(id), 1), "bad", true)
		return out
	if not c.peaceful:
		add.call("Attack", near.call(_attack.bind(id), 1), "bad")
		if _tameable(c.char_name):
			add.call("Tame", near.call(_tame.bind(id), 2))
		add.call("Examine", _on_context_examine.bind(id))
		return out
	if mark != "":
		add.call("Ask about work" if mark == "!" else "Hand in the quest", talk, "good")
	if flags & Network.NPC_BANKER:
		add.call("Bank and market", near.call(func() -> void: _bank_ui.open(id), 3))
	elif flags & Network.NPC_TRAINER:
		add.call("See what they teach", near.call(_open_shop.bind(id), 3))
	elif flags & Network.NPC_VENDOR:
		add.call("Buy and sell", near.call(_open_shop.bind(id), 3))
	if mark == "" and flags & Network.NPC_QUESTS:
		add.call("Talk", talk)
	add.call("Examine", _on_context_examine.bind(id))
	if flags & ~3:       # pets have no pockets
		add.call("Pickpocket", near.call(_on_context_skill.bind(13, c.tile_pos), 1), "bad", true)
	return out


## Animals wander, so look where it is by the time we get there.
func _tame(id: int, tries := 4) -> void:
	var c := _get_char(id)
	if c == null:
		return
	if _tiles_apart(c.tile_pos, cam_tile) > 3 and tries > 0:
		_go_and(c.tile_pos, _tame.bind(id, tries - 1), 2)
	else:
		_on_context_skill(18, c.tile_pos)


func _open_shop(id: int) -> void:
	_last_shop_npc_id = id
	Network.send_shop_open(id)


func _attack(id: int) -> void:
	_kb_target_id = id
	_attack_kb_target()


func _carries(type: int) -> bool:
	return PlayerState.inventory.any(func(s: Dictionary) -> bool:
		return not s.is_empty() and int(GameData.get_object(int(s.get("obj_index", 0))).get("obj_type", 0)) == type)


func _get_char(id: int) -> CharData:
	return _chars.get(id, _map_npcs.get(id, null)) as CharData


func _who(id: int) -> String:
	var n := _get_char(id).char_name
	return n.left(1).to_upper() + n.substr(1) if n != "" else "Someone"


func _about(id: int) -> String:
	var c := _get_char(id)
	var flags: int = Network.npc_flags.get(id, 0)
	if id < 10001:
		return "An outlaw: anyone may attack." if c.is_criminal else "A fellow adventurer."
	var boss: int = Network.owners.get(id, 0)
	if boss != 0:
		if id == Network.pet_id:
			return "Yours. Press P for all your animals."
		return "Yours, for a while." if boss == Network.local_char_id else "Belongs to %s." % _who(boss) if _get_char(boss) != null else "Somebody's companion."
	if not c.peaceful and flags & Network.NPC_QUESTS:
		return "Keeps the peace, and has work now and then."
	if not c.peaceful:
		var left := float(c.hp) / maxf(1.0, c.max_hp)
		return "%d health, %s." % [c.max_hp, "unhurt" if left > 0.99 else "scratched" if left > 0.6 else "wounded" if left > 0.25 else "nearly dead"]
	if flags & Network.NPC_BANKER:
		return "Keeps your things and runs the market."
	if flags & Network.NPC_TRAINER:
		return "Teaches skills and fighting moves."
	if flags & Network.NPC_VENDOR:
		return "Buys and sells."
	return "Has work now and then." if flags & Network.NPC_QUESTS else "Lives here."


func _tiles_apart(a: Vector2i, b: Vector2i) -> int:
	return maxi(absi(a.x - b.x), absi(a.y - b.y))


## Who was clicked: on their tile, or on the head, which is drawn a tile higher.
func _char_at(tile: Vector2i) -> int:
	var head := 0
	for id in _chars:
		var c: CharData = _chars[id]
		if id == _player_idx or not c.active:
			continue
		if c.tile_pos == tile:
			return id
		if c.tile_pos == tile + Vector2i(0, 1):
			head = id
	return head


func _nearest_char(tile: Vector2i, reach: int) -> int:
	var best := 0
	for id in _chars:
		var c: CharData = _chars[id]
		if id != _player_idx and c.active and _tiles_apart(c.tile_pos, tile) <= reach and (best == 0
				or c.tile_pos.distance_squared_to(tile) < (_chars[best] as CharData).tile_pos.distance_squared_to(tile)):
			best = id
	return best


## Things lying within reach of a tile (not plants), nearest first.
func _items_near(tile: Vector2i, reach: int) -> Array:
	var ids := _ground_items.keys().filter(func(id: int) -> bool:
		var gi: Dictionary = _ground_items[id]
		return not _is_plant(gi) and _tiles_apart(Vector2i(gi["x"], gi["y"]), tile) <= reach)
	ids.sort_custom(func(a: int, b: int) -> bool:
		return Vector2i(_ground_items[a]["x"], _ground_items[a]["y"]).distance_squared_to(tile) \
				< Vector2i(_ground_items[b]["x"], _ground_items[b]["y"]).distance_squared_to(tile))
	return ids


func _item_text(gi: Dictionary) -> String:
	var n: String = GameData.get_object(gi["obj_index"]).get("name", "something")
	return n if int(gi["amount"]) <= 1 else "%d %s" % [gi["amount"], n]


## Walk to something on the ground and pick it up.
func _take(id: int) -> void:
	if _ground_items.has(id):
		_go_and(Vector2i(_ground_items[id]["x"], _ground_items[id]["y"]), func() -> void: Network.send_pickup(id), 1)


## A left click on or right next to a thing or a plant. False if there is none.
func _click_item(tile: Vector2i) -> bool:
	var ids := _items_near(tile, 1)
	var plant := _nearest_plant(tile, 0)
	if not plant.is_empty() and (ids.is_empty() or Vector2i(_ground_items[ids[0]]["x"], _ground_items[ids[0]]["y"]) != tile):
		_go_and_work(29, tile)
		return true
	if ids.is_empty():
		return false
	_take(ids[0])
	return true


## F: everything within reach, else the nearest plant, else walk to the nearest thing.
func _pick_up_near() -> void:
	var ids := _items_near(cam_tile, REACH)
	for id in ids.slice(0, 8):        # the server takes ten at a time
		Network.send_pickup(id)
	if not ids.is_empty():
		return
	var plant := _nearest_plant(cam_tile, 3)
	if not plant.is_empty():
		_go_and_work(29, Vector2i(plant["x"], plant["y"]))
		return
	ids = _items_near(cam_tile, 8)
	if not ids.is_empty():
		_take(ids[0])


func quest_marks() -> Array:
	return _quest_ui.marks() if _quest_ui != null else []


func _mouse_tile() -> Vector2i:
	var zoom: float = _camera.zoom.x if _camera != null else 2.0
	var view := get_viewport()
	return Vector2i(((_cam_pixel + (view.get_mouse_position() - view.get_visible_rect().size * 0.5) / zoom) / TILE).floor())


## Skill entries for the right-click menu: what the player has the tools, material
## and surroundings for. The server checks it all again.
func _skills_at(tile: Vector2i) -> Array:
	var out: Array = []
	var by_type: Dictionary = {}     # obj_type -> [obj_index, ...] carried
	var amount: Dictionary = {}      # obj_index -> amount carried
	var instrument := false
	for s in PlayerState.inventory:
		if (s as Dictionary).is_empty():
			continue
		var oi: int = int(s.get("obj_index", 0))
		var od: Dictionary = GameData.get_object(oi)
		var ot: int = int(od.get("obj_type", 0))
		if not by_type.has(ot):
			by_type[ot] = []
		if oi not in by_type[ot]:
			by_type[ot].append(oi)
		amount[oi] = amount.get(oi, 0) + int(s.get("amount", 1))
		instrument = instrument or od.get("category", "") == "Instrument"

	var near_tree := false
	var near_rock := false
	var near_water := false
	var stations: Dictionary = {}    # obj_type -> true
	for dy in range(-FORGE_RANGE, FORGE_RANGE + 1):
		for dx in range(-FORGE_RANGE, FORGE_RANGE + 1):
			var t: Dictionary = _tiles.get("%d,%d" % [cam_tile.y + dy, cam_tile.x + dx], {})
			var st: int = int(GameData.get_object(int(t.get("obj", {}).get("index", 0))).get("obj_type", 0))
			if st == 50 or maxi(absi(dx), absi(dy)) <= STATION_RANGE:
				stations[st] = true
			if maxi(absi(dx), absi(dy)) > WORK_RANGE:
				continue
			var layers: Array = t.get("layers", [])
			near_water = near_water or (layers.size() > 0 and int(layers[0]) == WATER_GRH)
			near_tree = near_tree or st == 20 or (layers.size() > 1 and int(layers[1]) in TREE_GRHS)
			near_rock = near_rock or st == 32 or (layers.size() > 1 and int(layers[1]) == ROCK_GRH)
	for gi in _ground_items.values():
		if gi["obj_index"] == 155 and maxi(absi(gi["x"] - cam_tile.x), absi(gi["y"] - cam_tile.y)) <= STATION_RANGE:
			stations[21] = true

	var add := func(label: String, skill: int, arg: Vector2i = Vector2i.ZERO) -> void:
		out.append({"label": label, "skill_id": skill, "arg": arg})

	if by_type.has(48) and near_rock:
		add.call("Mine", 21)
	if by_type.has(17) and near_tree:
		add.call("Chop Wood", 5)
	if by_type.has(16) and near_water:
		add.call("Fish", 20)
	if stations.has(21) or stations.has(34) or stations.has(52):
		for raw in by_type.get(39, []):
			add.call("Cook " + str(GameData.get_object(raw).get("name", "food")), 1, Vector2i(raw, 0))

	for craft in [
		[9, 154, "Smelt ore", stations.has(50) and stations.has(51)],
		[4, 114, "Saw planks", by_type.has(22)],
		[3, 152, "Prepare cloth", by_type.has(28)],
	]:
		if not craft[3]:
			continue
		if amount.get(craft[1], 0) >= 2:
			add.call(craft[2], craft[0])
			if craft[0] == 9 and amount.get(COAL, 0) > 0:
				add.call("Smelt ore with coal", 9, Vector2i(COAL, 0))
		add.call("Craft: %s..." % WorkUI.SKILL_NAMES[craft[0]], -int(craft[0]))
	if stations.has(21) or stations.has(34) or stations.has(52):
		add.call("Craft: Meals...", -1)
		if by_type.has(59):
			add.call("Craft: Potions...", -30)
	var plant := _nearest_plant(tile, 1)
	if not plant.is_empty():
		add.call("Pick " + str(GameData.get_object(plant["obj_index"]).get("name", "herb")), 29, Vector2i(plant["x"], plant["y"]))

	if tile == cam_tile:
		if by_type.has(45):
			add.call("Bandage yourself", 23, cam_tile)
		if instrument:
			add.call("Play music", 2)
		if amount.get(114, 0) > 0:
			add.call("Build a camp fire", 24)
	return out


func _tameable(npc_name: String) -> bool:
	for k in GameData.npcs:
		var nd: Dictionary = GameData.npcs[k]
		if nd.get("name", "") == npc_name:
			return int(nd.get("tameable", 0)) != 0
	return false


## F1 = Unstuck (online) / map-1 debug jump (offline). F2-F9 = debug map jumps.
func _input(event: InputEvent) -> void:
	if not event is InputEventKey or not event.pressed or event.echo:
		return
	if event.keycode == KEY_F1:
		if Network.state == Network.State.CONNECTED:
			Network.send_unstuck()
		else:
			_load_map(1)
		return
	var fkeys := [KEY_F2, KEY_F3, KEY_F4, KEY_F5, KEY_F6, KEY_F7, KEY_F8, KEY_F9]
	for i in fkeys.size():
		if event.keycode == fkeys[i]:
			_load_map(i + 2)
			return


## E: deal with the nearest person who has something to offer.
func _try_open_shop() -> void:
	var online := Network.state == Network.State.CONNECTED
	var best_id := -1
	var best := 5
	for id in (_chars if online else _map_npcs):
		var c: CharData = (_chars if online else _map_npcs)[id]
		var d := maxi(absi(cam_tile.x - c.tile_pos.x), absi(cam_tile.y - c.tile_pos.y))
		if d < best and c.active and (not online or (id >= 10001 and (c.peaceful or _quest_indicators.has(id)) and (_quest_indicators.has(id)
				or int(Network.npc_flags.get(id, 0)) & ~3 != 0))):
			best = d
			best_id = id
	if best_id < 0:
		return
	_last_shop_npc_id = best_id
	if online:
		(_person_entries(best_id)[0]["do"] as Callable).call()
		return

	# Offline: open the shop from the cached data
	if not online:
		var meta: Dictionary = _map_npc_meta.get(best_id, {})
		var npc_type: int = meta.get("npc_type", 0)
		var npc_name_lower: String = meta.get("name", "").to_lower()
		if npc_name_lower.contains("bank") or npc_name_lower.contains("banker"):
			_bank_ui.open(best_id)
		elif npc_type == 4:
			# Trainer NPC — build offline ability list from metadata
			var trainer_abilities: Array = meta.get("abilities", [])
			var offline_ab_list: Array = []
			for aid in trainer_abilities:
				var ab: Dictionary = GameData.get_ability(int(aid))
				if ab.is_empty():
					continue
				offline_ab_list.append({
					"id":            int(aid),
					"name":          ab.get("name", "?"),
					"gold_cost":     ab.get("gold_cost", 0),
					"req_level":     ab.get("req_level", 1),
					"req_skill_id":  ab.get("req_skill_id", 16),
					"req_skill_val": ab.get("req_skill_val", 0),
					"learned":       PlayerState.has_ability(int(aid)),
					"sta_cost":      ab.get("sta_cost", 0),
					"cooldown":      ab.get("cooldown", 0.0),
				})
			_on_ability_shop_received(offline_ab_list)
		elif npc_type == 2 and meta.get("items", []).size() > 0:
			_on_shop_list(meta.get("name", "Shop"), meta["items"])


## Routes a unified hotbar slot activation to the appropriate action.
func _on_hotbar_slot_activated(slot_idx: int) -> void:
	if _chat_ui != null and _chat_ui.is_input_open():
		return
	var slot = PlayerState.get_unified_hotbar_slot(slot_idx)
	if slot == null:
		return
	var stype: String = slot.get("type", "")
	var sid:   int    = slot.get("id",   0)
	match stype:
		"ability":
			_try_skill(sid)
		"spell":
			_try_cast_unified_spell(sid)


## Cast a spell from the unified hotbar — routes based on target type.
func _try_cast_unified_spell(spell_id: int) -> void:
	var sp: Dictionary = GameData.get_spell(spell_id)
	if sp.is_empty():
		return
	if not PlayerState.is_spell_ready(spell_id):
		return
	var tt: int = sp.get("target_type", 0)
	match tt:
		0, 4:  # SELF / SELF_AOE
			_do_cast_spell(spell_id, -1, 0, 0)
		1, 2:  # SINGLE_ENEMY / SINGLE_ALLY
			_on_single_aim_requested(spell_id)
		3:     # GROUND_AOE
			_on_aoe_aim_requested(spell_id)


## Use a combat ability. Ranged abilities enter aim mode; melee auto-targets.
func _try_skill(skill_id: int) -> void:
	var ab: Dictionary = GameData.get_ability(skill_id)
	if ab.is_empty():
		return
	# Ranged abilities require explicit target selection (aim mode)
	if ab.get("req_skill_id", 0) == 28:
		_pending_ability = skill_id
		var aname: String = ab.get("name", "Ability")
		if _hud_ui != null:
			(_hud_ui as HudUI).show_aim_mode("🏹  CLICK TARGET: " + aname)
		return
	# Melee / physical — fire immediately
	if Network.state == Network.State.CONNECTED:
		# The selected target if there is one, otherwise the nearest enemy.
		if _chars.has(_kb_target_id):
			CombatSystem.use_skill(skill_id, _kb_target_id)
			return
		var best_id := -1
		var best_dist := 999
		for char_id in _chars:
			if char_id == _player_idx:
				continue
			var c: CharData = _chars[char_id]
			if not c.active or c.peaceful or (char_id < 10001 and not c.is_criminal):
				continue
			var d := maxi(abs(c.tile_pos.x - cam_tile.x), abs(c.tile_pos.y - cam_tile.y))
			if d < best_dist:
				best_dist = d
				best_id = char_id
		if best_id >= 0:
			CombatSystem.use_skill(skill_id, best_id)
		return
	if _dummy_char == null or not _dummy_char.active:
		return
	var dist := maxi(abs(cam_tile.x - _dummy_tile.x), abs(cam_tile.y - _dummy_tile.y))
	if dist > 2:
		return
	CombatSystem.use_skill(skill_id, -1)


func _unhandled_key_input(event: InputEvent) -> void:
	if not event is InputEventKey:
		return
	var key := event as InputEventKey
	if not key.pressed or key.echo:
		return

	# Don't process game hotkeys while the chat input is open.
	if _chat_ui != null and _chat_ui.is_input_open():
		return

	if key.physical_keycode == KEY_ESCAPE and (_craft_ui.visible or _market_ui.visible):
		_craft_ui.close()
		_market_ui.close()
		return

	if key.physical_keycode == KEY_ESCAPE:
		# Cancel aim modes first; only open pause if nothing was cancelled.
		if _aoe_aim_spell != 0 or _pending_cast_spell != 0 or _pending_ability != 0:
			_aoe_aim_spell      = 0
			_pending_cast_spell = 0
			_pending_ability    = 0
			if _hud_ui != null:
				(_hud_ui as HudUI).hide_aim_mode()
			if _spell_hotbar_ui != null and _spell_hotbar_ui.has_method("hide_aim_mode"):
				_spell_hotbar_ui.hide_aim_mode()
			return
		# Toggle pause menu.
		if _pause_menu != null:
			if _pause_menu.is_open():
				_pause_menu.close()
			else:
				_pause_menu.open()
		return

	if event.is_action_pressed("ui_char"):
		# Unified character panel (C = Character)
		if _character_panel != null:
			(_character_panel as CharacterPanelUI).toggle()
			AudioManager.play_sound(SND_UI_CLICK)
	elif event.is_action_pressed("ui_inventory"):
		if _inventory_ui != null:
			_inventory_ui.toggle()
			AudioManager.play_sound(SND_UI_CLICK)
	elif event.is_action_pressed("ui_interact"):
		_try_open_shop()
	elif event.is_action_pressed("ui_pickup"):
		if Network.state == Network.State.CONNECTED:
			_pick_up_near()
	elif event.is_action_pressed("ui_flee"):
		if Network.state == Network.State.CONNECTED:
			Network.send_flee()
	elif event.is_action_pressed("ui_leaderboard"):
		if _leaderboard_ui != null:
			_leaderboard_ui.toggle()
			AudioManager.play_sound(SND_UI_CLICK)
	elif key.physical_keycode == KEY_K:
		_character_panel.toggle_tab(1)
	elif key.physical_keycode == KEY_M:
		if _minimap != null:
			_minimap.toggle_world_map()
	elif key.physical_keycode == KEY_TAB:
		_cycle_target()
		get_viewport().set_input_as_handled()
	elif key.physical_keycode == KEY_H:
		_drink_healing()
	elif key.physical_keycode == KEY_P:
		_pets_ui.toggle()
		AudioManager.play_sound(SND_UI_CLICK)
	elif key.physical_keycode == KEY_B:
		_craft_ui.toggle()
		AudioManager.play_sound(SND_UI_CLICK)
	elif key.physical_keycode == KEY_SPACE:
		if _work_ui.busy():
			_work_ui.press()
		else:
			_attack_kb_target()
		get_viewport().set_input_as_handled()


func _handle_input() -> void:
	if _awaited_move >= 0 or (_death_screen != null and _death_screen.is_open()):
		return
	# Block movement input while camera is still sliding to its target
	if _cam_pixel.distance_squared_to(_cam_target) > 1.0:
		return

	var dir := Vector2i.ZERO
	var heading := 0

	if Input.is_action_pressed("move_north"):
		dir = Vector2i(0, -1); heading = 1
	elif Input.is_action_pressed("move_south"):
		dir = Vector2i(0,  1); heading = 3
	elif Input.is_action_pressed("move_east"):
		dir = Vector2i( 1, 0); heading = 2
	elif Input.is_action_pressed("move_west"):
		dir = Vector2i(-1, 0); heading = 4

	var p: CharData = _chars.get(_player_idx, null)

	if dir != Vector2i.ZERO:
		_approach.clear()
		_on_arrival = Callable()
	elif not _approach.is_empty():
		dir = _approach.pop_front()
		heading = 2 if dir.x > 0 else 4 if dir.x < 0 else 3 if dir.y > 0 else 1
		if not _walkable(cam_tile + dir):    # someone stepped in the way
			_approach.clear()

	if dir == Vector2i.ZERO:
		if p != null:
			_stop_walk_anims(p)
		if _on_arrival.is_valid():
			var then := _on_arrival
			_on_arrival = Callable()
			then.call()
		return

	if not _walkable(cam_tile + dir):
		if p != null:
			p.heading = heading
			_stop_walk_anims(p)
		return

	_try_step(dir, heading)
	p = _chars.get(_player_idx, null)  # a map crossing replaces the character
	if p == null:
		return

	var prev_heading := p.heading
	p.tile_pos = cam_tile
	p.heading  = heading
	p.moving   = true

	# If direction changed, stop the old direction's anim so it doesn't keep
	# ticking invisibly, and reset the new direction's anim for a clean start.
	if heading != prev_heading:
		_stop_walk_anims(p)

	# Ensure the current direction's walk anim is running
	var di := _hidx(heading)
	for anims in [p.body_anims, p.weapon_anims, p.shield_anims]:
		if di < anims.size():
			(anims[di] as GrhAnimator).started = true


## Take one step we already know is walkable: move locally, and tell the server.
func _try_step(dir: Vector2i, heading: int) -> void:
	var online   := Network.state == Network.State.CONNECTED
	var from_map := cur_map_id
	var tile     := cam_tile + dir
	var door     := _door_at(tile)
	var edge     := _edge_exit(from_map, tile) if door.is_empty() else {}
	# A map whose edge leads back to itself cannot be told apart from staying put,
	# so leave that to the server, like a door. So is walking out into the big world.
	var predict: bool = not edge.is_empty() and int(edge["map"]) != from_map \
			and not GameData.is_world(GameData.place(int(edge["map"]), 1, 1)["map"])

	if online:
		_move_seq = (_move_seq + 1) & 0xFFFF
		Network.send_move(heading, _move_seq, from_map, int(edge["map"]) if predict else from_map)
		_pending_moves.append({"seq": _move_seq, "heading": heading})

	if not predict:
		cam_tile    = tile
		_cam_target = Vector2(cam_tile * TILE)
		if online and not (door.is_empty() and edge.is_empty()):
			_awaited_move = _move_seq
		return

	# Cross the edge. Keep the camera where it is in the world and let it slide on,
	# so the join is not visible.
	if online:
		_predicted_maps.append(int(edge["map"]))
	var slide_from := _cam_pixel - Vector2(dir * 100 * TILE)
	_pending_reverse_neighbor = {"dir": edge["back"], "map_id": from_map, "tiles": _tiles}
	_load_map_at(int(edge["map"]), edge["tile"])
	_cam_pixel = slide_from
	_camera.position = _cam_pixel


## The door on a tile, or {}. The original maps contain stray exits to (0,0),
## which the server ignores too.
func _door_at(tile: Vector2i) -> Dictionary:
	var e: Dictionary = _tiles.get("%d,%d" % [tile.y, tile.x], {}).get("exit", {})
	if e.is_empty() or e.get("map", 0) < 1 or e.get("x", 0) < 1 or e.get("y", 0) < 1:
		return {}
	return e


## Where stepping onto an edge tile leads: {map, tile, back}, or {}.
## Mirrors edgeExit() in server-go/internal/world/movement.go.
func _edge_exit(map_id: int, tile: Vector2i) -> Dictionary:
	if GameData.is_world(map_id):
		return {}   # one piece: nothing to cross
	var md := GameData.get_map(map_id)
	for s in [
		[tile.y <= EXIT_N, "north_exit", "south", Vector2i(tile.x, SPAWN_N)],
		[tile.y >= EXIT_S, "south_exit", "north", Vector2i(tile.x, SPAWN_S)],
		[tile.x <= EXIT_W, "west_exit",  "east",  Vector2i(SPAWN_W, tile.y)],
		[tile.x >= EXIT_E, "east_exit",  "west",  Vector2i(SPAWN_E, tile.y)],
	]:
		if not s[0]:
			continue
		var dest: int = md.get(s[1], 0)
		if _edge_open(map_id, dest, s[2] + "_exit") \
				and _spawn_tile_ok(s[3], GameData.get_map(dest).get("tiles", {})):
			return {"map": dest, "tile": s[3], "back": s[2]}
	return {}


## Whether an edge really leads to dest. Mirrors edgeOpen() on the server.
func _edge_open(map_id: int, dest: int, back_key: String) -> bool:
	if dest <= 0 or not _has_ground(dest):
		return false
	return dest != 1 or int(GameData.get_map(dest).get(back_key, 0)) == map_id


## False for the unfinished maps that contain no ground at all.
func _has_ground(map_id: int) -> bool:
	if not _ground_cache.has(map_id):
		var found := false
		var tiles: Dictionary = GameData.get_map(map_id).get("tiles", {})
		for key in tiles:
			var layers: Array = tiles[key].get("layers", [])
			if layers.size() > 0 and layers[0] > 0:
				found = true
				break
		_ground_cache[map_id] = found
	return _ground_cache[map_id]


## The server's answer to one of our steps: start from where it says we were and
## replay what it has not seen yet. Only a real disagreement moves the player.
func _on_net_move_ack(seq: int, map_id: int, x: int, y: int, _heading: int) -> void:
	while not _pending_moves.is_empty() and _seq_reached(seq, _pending_moves[0]["seq"]):
		_pending_moves.pop_front()
	if _awaited_move >= 0 and _seq_reached(seq, _awaited_move):
		_awaited_move = -1
	if not _predicted_maps.is_empty() or map_id != cur_map_id or not _pending_respawn.is_empty():
		return
	var tile := Vector2i(x, y)
	for m in _pending_moves:
		var next: Vector2i = tile + _heading_dir(m["heading"])
		if _spawn_tile_ok(next, _tiles):
			tile = next
	_correct_position(tile)


## True if acknowledging seq covers other (16-bit counter that wraps).
func _seq_reached(seq: int, other: int) -> bool:
	return ((seq - other) & 0xFFFF) < 0x8000


func _heading_dir(heading: int) -> Vector2i:
	match heading:
		1: return Vector2i(0, -1)
		2: return Vector2i(1, 0)
		3: return Vector2i(0, 1)
		4: return Vector2i(-1, 0)
	return Vector2i.ZERO


## Move the player to where the server says they are, sliding if it is close.
func _correct_position(tile: Vector2i) -> void:
	if tile == cam_tile:
		return
	var far := maxi(absi(tile.x - cam_tile.x), absi(tile.y - cam_tile.y)) > 3
	cam_tile    = tile
	_cam_target = Vector2(cam_tile * TILE)
	if far:
		_cam_pixel = _cam_target
		_update_neighbors()
	var p := _chars.get(_player_idx, null) as CharData
	if p != null:
		p.tile_pos = tile


## Forget every prediction: the server has just told us exactly where we are.
func _reset_prediction() -> void:
	_predicted_maps.clear()
	_pending_moves.clear()
	_awaited_move = -1


## Stop and reset walk animations for all four directions on a character.
func _stop_walk_anims(p: CharData) -> void:
	for anims in [p.body_anims, p.weapon_anims, p.shield_anims]:
		for a in anims:
			var ga := a as GrhAnimator
			ga.frame_counter = 1
			ga.started       = false
			ga.play_once     = false
			ga.play_reverse  = false


func _walkable(tile: Vector2i) -> bool:
	if not _on_map(tile):
		return false
	if _tiles.get("%d,%d" % [tile.y, tile.x], {}).get("blocked", 0) != 0:
		return false
	# Block movement into tiles occupied by any NPC (index != player)
	for idx in _chars:
		if idx == _player_idx:
			continue
		var c = _chars[idx]
		if c.tile_pos == tile:
			return false
	return true


# ---------------------------------------------------------------------------
# Rendering (_draw is called by queue_redraw each frame)
# ---------------------------------------------------------------------------

func _draw() -> void:
	var plants := {}          # tile -> picture
	var things := {}          # tile -> [what lies there]
	var bodies := {}          # tile -> [the dead]
	for gi in _ground_items.values():
		var on := Vector2i(gi["x"], gi["y"])
		if _is_plant(gi):
			plants[on] = int(GameData.get_object(gi["obj_index"]).get("grh_index", 0))
		else:
			things.get_or_add(on, []).append(gi)
	for corpse in _corpses:
		bodies.get_or_add(Vector2i(corpse["x"], corpse["y"]), []).append(corpse)
	draw_rect(Rect2(_cam_pixel - Vector2(30, 30) * TILE, Vector2(60, 60) * TILE), Color.BLACK)

	# Derive visible tile range from smooth camera pixel position
	var cx := int(_cam_pixel.x / TILE)
	var cy := int(_cam_pixel.y / TILE)

	# +margin covers the up-to-1-tile sub-pixel offset during movement
	var min_x := cx - 12
	var max_x := cx + 12
	var min_y := cy - 8
	var max_y := cy + 8
	var in_world := GameData.is_world(cur_map_id)
	if not in_world:
		min_x = clampi(min_x, 1, 100)
		max_x = clampi(max_x, 1, 100)
		min_y = clampi(min_y, 1, 100)
		max_y = clampi(max_y, 1, 100)

	# --- Pass 1: Layer 1 (opaque ground) — current map + neighbors ---
	# Neighbors drawn here so their ground appears under layer-2 of both maps.
	for ty in range(min_y, max_y + 1):
		for tx in range(min_x, max_x + 1):
			var t: Dictionary = _tiles.get("%d,%d" % [ty, tx], {})
			var layers: Array = t.get("layers", [])
			if layers.size() > 0 and layers[0] > 0:
				_draw_ground(layers[0], tx, ty)
				if layers.size() > 1 and _ground_art.has(layers[1]):
					_draw_ground(layers[1], tx, ty)
			elif in_world and t.is_empty():
				_draw_ground(SEA_GRH, tx, ty)
	if _neighbor_tiles.has("north"):
		_draw_neighbor_layer1(_neighbor_tiles["north"], 0, -100 * TILE)
	if _neighbor_tiles.has("south"):
		_draw_neighbor_layer1(_neighbor_tiles["south"], 0,  100 * TILE)
	if _neighbor_tiles.has("west"):
		_draw_neighbor_layer1(_neighbor_tiles["west"],  -100 * TILE, 0)
	if _neighbor_tiles.has("east"):
		_draw_neighbor_layer1(_neighbor_tiles["east"],   100 * TILE, 0)

	# --- Pass 2: Transparent layers + objects + characters ---
	# Neighbor layer-2 drawn before current-map characters so characters at the
	# boundary edge appear on top of the adjacent map's decorations.
	if _neighbor_tiles.has("north"):
		_draw_neighbor_layer2(_neighbor_tiles["north"], 0, -100 * TILE)
	if _neighbor_tiles.has("south"):
		_draw_neighbor_layer2(_neighbor_tiles["south"], 0,  100 * TILE)
	if _neighbor_tiles.has("west"):
		_draw_neighbor_layer2(_neighbor_tiles["west"],  -100 * TILE, 0)
	if _neighbor_tiles.has("east"):
		_draw_neighbor_layer2(_neighbor_tiles["east"],   100 * TILE, 0)
	for ty in range(min_y, max_y + 1):
		for tx in range(min_x, max_x + 1):
			var t: Dictionary = _tiles.get("%d,%d" % [ty, tx], {})
			var layers: Array = t.get("layers", [])
			var wx := tx * TILE
			var wy := ty * TILE

			# Layer 2 (walls/objects above floor, transparent, centered)
			if layers.size() > 1 and layers[1] > 0 and not _ground_art.has(layers[1]):
				_draw_grh(layers[1], wx, wy, true)

			# Object on this tile (dropped items, furniture)
			var obj: Dictionary = t.get("obj", {})
			if not obj.is_empty():
				var obj_grh: int = GameData.get_object(obj.get("index", 0)).get("grh_index", 0)
				if obj_grh > 0:
					_draw_grh(obj_grh, wx, wy, true)

			# Layer 3: only rendered during rain
			if raining and layers.size() > 2 and layers[2] > 0:
				_draw_grh(layers[2], wx, wy, true)

			if plants.has(Vector2i(tx, ty)):
				_draw_grh(plants[Vector2i(tx, ty)], wx, wy, true)
			for corpse in bodies.get(Vector2i(tx, ty), []):
				_draw_corpse(corpse)
			if things.has(Vector2i(tx, ty)):
				_draw_things(things[Vector2i(tx, ty)], wx, wy)

			# Characters at this tile (head, body, shield, weapon)
			_draw_chars_at(Vector2i(tx, ty), wx, wy)

	for gi in _ground_items.values():
		if _is_plant(gi):
			_draw_plant_name(gi)
	# What stands or lies behind something tall still shows, faintly.
	_tint = Color(1, 1, 1, 0.55)
	var me := _chars.get(_player_idx, null) as CharData
	if me != null and me.active and me.swing < 0.0 and me.work == 0:
		_draw_char(me, int(_cam_pixel.x), int(_cam_pixel.y))
	for on: Vector2i in things:
		if _tiles_apart(on, cam_tile) <= 9:
			_draw_things(things[on], on.x * TILE, on.y * TILE)
	_tint = Color.WHITE
	_draw_item_names(things)

	# --- Damage floaters (world-space, drawn on top of all tile content) ---
	for f in _world_floaters:
		if f["alpha"] <= 0.0:
			continue
		var col: Color = f["color"]
		col.a = f["alpha"]
		var fsz: int = f.get("font_size", 14)
		draw_string(ThemeDB.fallback_font, Vector2(f["wx"], f["wy"]), f["text"],
				HORIZONTAL_ALIGNMENT_CENTER, -1, fsz, col)

	# --- AOE aim mode cursor ---
	if _aoe_aim_spell > 0:
		var sp: Dictionary  = GameData.get_spell(_aoe_aim_spell)
		var radius: int     = sp.get("aoe_radius", 3)
		var col: Color      = _SPELL_COLORS.get(sp.get("effect_type", "aoe_burst"),
				Color(1.0, 0.5, 0.1))
		# Get mouse tile in world space
		var vp_sz: Vector2  = get_viewport().get_visible_rect().size
		var zm: float       = _camera.zoom.x if _camera != null else 2.0
		var mp: Vector2     = get_viewport().get_mouse_position()
		var wp: Vector2     = _cam_pixel + (mp - vp_sz * 0.5) / zm
		var mt: Vector2i    = Vector2i((wp / TILE).floor())
		var center: Vector2 = Vector2(mt.x * TILE + 16, mt.y * TILE + 16)
		var pulse: float    = 0.65 + 0.35 * sin(Time.get_ticks_msec() * 0.006)
		draw_arc(center, float(radius) * TILE + 8.0, 0.0, TAU, 32,
				Color(col.r, col.g, col.b, pulse), 2.5)
		draw_circle(center, 6.0, Color(col.r, col.g, col.b, pulse * 0.8))
		draw_string(ThemeDB.fallback_font,
				Vector2(center.x - 40, center.y - float(radius) * TILE - 16),
				sp.get("name", "Spell"), HORIZONTAL_ALIGNMENT_CENTER, 80, 11,
				Color(col.r, col.g, col.b, pulse))

	_draw_bits()

	# --- Spell visual effects ---
	for fx in _spell_effects:
		var t: float    = fx["timer"]
		var mt: float   = fx["max_timer"]
		var frac: float = clampf(t / mt, 0.0, 1.0)   # 1.0→0.0 over lifetime
		var alpha: float = frac
		var c: Color    = fx["color"]
		match fx["type"]:
			"proj":
				# Bolt with trailing glow circles
				var pos: Vector2 = fx["from"].lerp(fx["to"], 1.0 - frac)
				for i in range(6):
					var trail_t: float = float(i) / 6.0
					var tp: Vector2 = fx["from"].lerp(pos, trail_t)
					var ta: float = alpha * (1.0 - trail_t) * 0.55
					draw_circle(tp, maxf(1.5, 4.0 - trail_t * 2.5), Color(c.r, c.g, c.b, ta))
				draw_circle(pos, 5.5, Color(c.r, c.g, c.b, alpha))
				draw_circle(pos, 3.5, Color(1.0, 1.0, 1.0, alpha * 0.9))
			"aoe_burst":
				var ctr: Vector2  = fx["center"]
				var max_r: float  = fx["max_r"]
				var r: float      = max_r * (1.0 - frac)
				var r2: float     = r * 0.60
				var r3: float     = max_r * (1.0 - frac * 0.5)
				# Three expanding rings
				draw_arc(ctr, r,  0.0, TAU, 64, Color(c.r, c.g, c.b, alpha),       3.0)
				draw_arc(ctr, r2, 0.0, TAU, 48, Color(c.r, c.g, c.b, alpha * 0.7), 2.0)
				draw_arc(ctr, r3, 0.0, TAU, 40, Color(c.r, c.g, c.b, alpha * 0.35),1.5)
				# Radiating spokes
				for i in range(10):
					var angle: float = (TAU * i) / 10.0
					var dir := Vector2(cos(angle), sin(angle))
					draw_line(ctr, ctr + dir * r, Color(c.r, c.g, c.b, alpha * 0.80), 2.0)
				# Bright center flash
				draw_circle(ctr, r * 0.15 + 4.0, Color(c.r, c.g, c.b, alpha * 0.6))
			"nova":
				var ctr: Vector2  = fx["center"]
				var max_r: float  = fx["max_r"]
				var r: float      = max_r * (1.0 - frac)
				var spike_n := 20
				# Jagged spike polygon
				var pts: PackedVector2Array = PackedVector2Array()
				for i in range(spike_n * 2):
					var angle: float = (TAU * i) / (spike_n * 2)
					var rad: float   = r * (1.18 if (i % 2) == 0 else 0.88)
					pts.append(ctr + Vector2(cos(angle), sin(angle)) * rad)
				draw_polygon(pts, PackedColorArray([Color(c.r, c.g, c.b, alpha * 0.28)]))
				draw_polyline(pts, Color(c.r, c.g, c.b, alpha), 1.8)
				pts.append(pts[0])
				# Smooth outer ring
				draw_arc(ctr, r, 0.0, TAU, 96, Color(c.r, c.g, c.b, alpha), 2.5)
				draw_arc(ctr, r * 0.55, 0.0, TAU, 64, Color(c.r, c.g, c.b, alpha * 0.6), 1.8)
			"chain":
				var chain_pts: Array = fx["points"]
				for pi in range(chain_pts.size() - 1):
					var p1: Vector2 = chain_pts[pi]
					var p2: Vector2 = chain_pts[pi + 1]
					var dir: Vector2 = (p2 - p1).normalized()
					var perp: Vector2 = Vector2(-dir.y, dir.x)
					# Zigzag midpoints
					var seg: PackedVector2Array = PackedVector2Array()
					seg.append(p1)
					for j in range(1, 4):
						var mid: Vector2 = p1.lerp(p2, float(j) / 4.0)
						mid += perp * ((randf() - 0.5) * 8.0)
						seg.append(mid)
					seg.append(p2)
					draw_polyline(seg, Color(c.r, c.g, c.b, alpha), 3.0)
					draw_polyline(seg, Color(1.0, 1.0, 1.0, alpha * 0.6), 1.5)
					# Branch
					if seg.size() > 2:
						var branch_end: Vector2 = seg[2] + Vector2(randf() - 0.5, randf() - 0.5).normalized() * 22.0
						draw_line(seg[2], branch_end, Color(c.r, c.g, c.b, alpha * 0.55), 1.5)
			"status_fx":
				var ctr: Vector2 = fx["center"]
				var spin: float  = Time.get_ticks_msec() * 0.004
				var pulse: float = 0.65 + 0.35 * sin(Time.get_ticks_msec() * 0.007)
				# Pulsing center glow
				draw_circle(ctr, 7.0 * pulse, Color(c.r, c.g, c.b, alpha * 0.9))
				# Three orbiting dots
				for i in range(3):
					var phase: float  = spin + (TAU * i) / 3.0
					var orb: Vector2  = ctr + Vector2(cos(phase), sin(phase)) * 36.0
					var op: float     = 0.75 + 0.25 * sin(spin * 2.0 + phase)
					draw_circle(orb, 4.5 * op, Color(c.r, c.g, c.b, alpha * op))
					draw_circle(orb, 2.5 * op, Color(1.0, 1.0, 1.0, alpha * op * 0.7))
				draw_arc(ctr, 36.0, 0.0, TAU, 32, Color(c.r, c.g, c.b, alpha * 0.35), 1.5)
			"heal_fx":
				var ctr: Vector2   = fx["center"]
				var age: float     = mt - t
				var part_n := 10
				for i in range(part_n):
					var spawn_t: float = (float(i) / part_n) * mt * 0.6
					var a2: float      = age - spawn_t
					if a2 < 0.0:
						continue
					var af: float  = clampf(a2 / (mt - spawn_t), 0.0, 1.0)
					var drift_x    = sin(a2 * 3.0 + i * 1.7) * 14.0
					var pp: Vector2 = ctr + Vector2(drift_x, -72.0 * af)
					var pa: float  = alpha * (1.0 - af) * 0.95
					draw_circle(pp, maxf(1.0, 5.5 * (1.0 - af * 0.5)), Color(c.r, c.g, c.b, pa))
					draw_circle(pp, maxf(1.0, 3.0 * (1.0 - af * 0.5)), Color(1.0, 1.0, 1.0, pa * 0.7))
				# Swirling center
				var spin2: float = Time.get_ticks_msec() * 0.005
				for i in range(4):
					var a3: float = spin2 + (TAU * i / 4.0)
					var sp: Vector2 = ctr + Vector2(cos(a3), sin(a3)) * 18.0
					draw_circle(sp, 3.2, Color(c.r, c.g, c.b, alpha * 0.7))
			"drain_fx":
				var part_n := 14
				for i in range(part_n):
					var phase: float = frac + float(i) / part_n
					if phase > 1.0: phase -= 1.0
					var pp: Vector2  = fx["from"].lerp(fx["to"], 1.0 - phase)
					var dev_ang: float = atan2(fx["to"].y - fx["from"].y, fx["to"].x - fx["from"].x) + PI * 0.5
					pp += Vector2(cos(dev_ang), sin(dev_ang)) * sin(phase * TAU) * 9.0
					var pa: float    = alpha * sin(phase * PI)
					draw_circle(pp, 4.0, Color(c.r, c.g, c.b, pa))
					draw_circle(pp, 2.5, Color(1.0, 0.8, 1.0, pa * 0.8))
			"push_fx":
				var ctr: Vector2    = fx["center"]
				var expand: float   = 110.0 * (1.0 - frac)
				for i in range(14):
					var angle: float = (TAU * i) / 14.0
					var dir := Vector2(cos(angle), sin(angle))
					var inner: Vector2 = ctr + dir * expand * 0.2
					var outer: Vector2 = ctr + dir * expand
					draw_line(inner, outer, Color(c.r, c.g, c.b, alpha), 2.5)
				draw_circle(ctr, 9.0, Color(c.r, c.g, c.b, alpha * 0.75))
				draw_arc(ctr, 9.0, 0.0, TAU, 18, Color(1.0, 1.0, 1.0, alpha), 2.0)
			"shimmer_fx":
				var ctr: Vector2 = fx["center"]
				var spin3: float = Time.get_ticks_msec() * 0.003
				for i in range(9):
					var angle: float = (TAU * i) / 9.0 + spin3
					var dist: float  = 22.0 + 16.0 * sin(float(i) * 1.3)
					var sp: Vector2  = ctr + Vector2(cos(angle), sin(angle)) * dist
					var tw: float    = abs(sin(spin3 * 2.0 + float(i)))
					draw_circle(sp, 3.5 * tw + 1.0, Color(c.r, c.g, c.b, alpha * tw))
					draw_circle(sp, (3.5 * tw + 1.0) * 0.5, Color(1.0, 1.0, 1.0, alpha * tw * 0.7))
				draw_circle(ctr, 6.0, Color(c.r, c.g, c.b, alpha * 0.6))
			"summon_fx":
				var ctr: Vector2 = fx["center"]
				var rot: float   = Time.get_ticks_msec() * 0.004 * (1.0 + (1.0 - frac) * 2.0)
				# Wavy concentric rings (3)
				for ring_i in range(3):
					var rr: float = 22.0 + ring_i * 18.0
					var ring_pts: PackedVector2Array = PackedVector2Array()
					for j in range(64):
						var ang: float = (TAU * j) / 64.0
						var wave: float = sin(ang * 3.0 + rot) * 3.5
						ring_pts.append(ctr + Vector2(cos(ang), sin(ang)) * (rr + wave))
					draw_polyline(ring_pts, Color(c.r, c.g, c.b, alpha * (1.0 - ring_i * 0.28)), 2.0)
				# Orbiting dots
				for i in range(10):
					var phase: float = rot * 0.7 + (TAU * i) / 10.0
					var orb: Vector2 = ctr + Vector2(cos(phase), sin(phase)) * 42.0
					var op: float    = 0.65 + 0.35 * sin(rot + phase)
					draw_circle(orb, 3.5 * op, Color(c.r, c.g, c.b, alpha * op))
					draw_circle(orb, 2.0 * op, Color(1.0, 1.0, 1.0, alpha * op * 0.6))
			"portal_fx":
				var ctr: Vector2   = fx["center"]
				var tgt_r: float   = fx.get("target_r", 80.0)
				var phase_f: float = 1.0 - (t / mt)
				var cur_r: float
				if phase_f < 0.25:
					cur_r = tgt_r * (phase_f / 0.25)
				else:
					cur_r = tgt_r * (0.93 + 0.07 * sin((phase_f - 0.25) * TAU * 2.5))
				draw_arc(ctr, cur_r, 0.0, TAU, 128, Color(c.r, c.g, c.b, alpha),       3.5)
				draw_arc(ctr, cur_r * 0.93, 0.0, TAU, 112, Color(c.r, c.g, c.b, alpha * 0.7), 2.0)
				draw_arc(ctr, cur_r * 0.65, 0.0, TAU, 80,  Color(c.r, c.g, c.b, alpha * 0.4), 1.5)
				draw_circle(ctr, cur_r * 0.55, Color(c.r, c.g, c.b, alpha * 0.08))
				# Cardinal sparkles
				var spin4: float = Time.get_ticks_msec() * 0.005
				for i in range(4):
					var ang: float = (TAU * i) / 4.0 + spin4
					var sp: Vector2 = ctr + Vector2(cos(ang), sin(ang)) * (cur_r + 12.0)
					var sp2: float  = 0.55 + 0.45 * sin(spin4 * 3.0 + ang)
					draw_circle(sp, 3.0 * sp2, Color(1.0, 1.0, 1.0, alpha * sp2))
			"hit_flash":
				var ctr: Vector2   = fx["center"]
				var fs: float      = fx.get("flash_size", 22.0)
				draw_circle(ctr, fs, Color(c.r, c.g, c.b, alpha * 0.75))
				draw_circle(ctr, fs * 0.65, Color(1.0, 1.0, 1.0, alpha))
				var ring_r: float  = fs * (1.0 - frac * 0.6)
				draw_arc(ctr, ring_r, 0.0, TAU, 24, Color(c.r, c.g, c.b, alpha), 2.5)
				var ring_r2: float = fs * 0.55 * (1.0 - frac * 0.6)
				draw_arc(ctr, ring_r2, 0.0, TAU, 18, Color(1.0, 1.0, 1.0, alpha * 0.5), 1.5)

	# --- Pass 3: Name labels and HP bars above all visible characters ---
	# Drawn last so they appear on top of all tile/sprite content.
	# Clip: skip characters outside viewport + 64px margin.
	var p3_font := ThemeDB.fallback_font
	var p3_font_sz: int = 9
	var p3_bar_w: int = 24
	var p3_bar_h: int = 4
	var p3_clip_x: float = 160.0 + 64.0
	var p3_clip_y: float = 88.0 + 64.0

	# _chars: local player + server NPCs (id >= 10001) + other players.
	for p3_idx in _chars:
		var p3c: CharData = _chars[p3_idx]
		if not p3c.active or p3c.char_name == "":
			continue
		var p3x: int
		var p3y: int
		if p3_idx == _player_idx:
			p3x = int(_cam_pixel.x)
			p3y = int(_cam_pixel.y)
		else:
			p3x = p3c.tile_pos.x * TILE + int(p3c.move_offset.x)
			p3y = p3c.tile_pos.y * TILE + int(p3c.move_offset.y)
		if abs(float(p3x) - _cam_pixel.x) > p3_clip_x:
			continue
		if abs(float(p3y) - _cam_pixel.y) > p3_clip_y:
			continue
		var p3_is_npc: bool = (p3_idx >= 10001)
		var p3_col: Color
		if p3_idx == _player_idx:
			p3_col = Color(1.0, 0.95, 0.4, 1.0)
		elif p3_is_npc:
			p3_col = Color(0.55, 0.92, 0.70) if Network.owners.get(p3_idx, 0) == Network.local_char_id \
					else Color(0.96, 0.88, 0.70) if p3c.peaceful else Color(1.0, 0.62, 0.50)
		elif p3c.is_criminal:
			p3_col = Color(1.0, 0.2, 0.2, 1.0)   # red for criminals
		else:
			p3_col = Color(1.0, 1.0, 1.0, 1.0)
		var p3_ly: int = p3y - _label_height(p3c)
		if p3_idx != _player_idx and p3c.max_hp > 0 and p3c.hp < p3c.max_hp:
			var p3_frac := clampf(float(p3c.hp) / float(p3c.max_hp), 0.0, 1.0)
			var p3_bx: int = p3x - p3_bar_w / 2 + 16
			var p3_by: int = p3_ly - p3_bar_h - 3
			draw_rect(Rect2(float(p3_bx - 1), float(p3_by - 1), float(p3_bar_w + 2), float(p3_bar_h + 2)), Color(0.0, 0.0, 0.0, 0.75))
			draw_rect(Rect2(float(p3_bx), float(p3_by), float(p3_bar_w), float(p3_bar_h)), Color(0.30, 0.02, 0.02, 0.95))
			var p3_fc: Color
			if p3_frac > 0.5:
				p3_fc = Color(0.15, 0.85, 0.10, 1.0).lerp(Color(1.0, 1.0, 0.0, 1.0), (p3_frac - 0.5) * 2.0)
			else:
				p3_fc = Color(0.95, 0.10, 0.05, 1.0).lerp(Color(1.0, 0.85, 0.0, 1.0), p3_frac * 2.0)
			draw_rect(Rect2(float(p3_bx), float(p3_by), float(p3_bar_w) * p3_frac, float(p3_bar_h)), p3_fc)
		var p3_nw: float = p3_font.get_string_size(p3c.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz).x
		var p3_nx: int = p3x + 16 - int(p3_nw * 0.5)
		draw_string_outline(p3_font, Vector2(float(p3_nx), float(p3_ly)), p3c.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz, 3, Color(0.0, 0.0, 0.0, 0.8))
		draw_string(p3_font, Vector2(float(p3_nx), float(p3_ly)), p3c.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz, p3_col)
		# Draw "WANTED" indicator above other players with bounties
		if not p3_is_npc and p3_idx != _player_idx and _bounty_ui != null and _bounty_ui.is_wanted(p3_idx):
			var p3_w_txt := "WANTED"
			var p3_w_col := Color(1.0, 0.15, 0.10, 0.95)
			var p3_w_sz: int = 9
			var p3_w_font: Font = ThemeDB.fallback_font
			var p3_w_width: float = p3_w_font.get_string_size(p3_w_txt, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_w_sz).x
			var p3_w_x: int = p3x + 16 - int(p3_w_width * 0.5)
			var p3_w_y: int = p3_ly - p3_font_sz - 2
			draw_string(p3_w_font, Vector2(float(p3_w_x) - 1.0, float(p3_w_y) + 1.0), p3_w_txt, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_w_sz, Color(0.0, 0.0, 0.0, 0.7))
			draw_string(p3_w_font, Vector2(float(p3_w_x), float(p3_w_y)), p3_w_txt, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_w_sz, p3_w_col)
		# Draw quest indicator (! or ?) above nameplate for NPCs with quests
		if p3_is_npc and _quest_indicators.has(p3_idx):
			var p3_ind: String = _quest_indicators[p3_idx]
			var p3_ind_col: Color = Color(1.0, 0.9, 0.0, 1.0) if p3_ind == "!" else Color(0.3, 0.9, 0.3, 1.0)
			var p3_ind_sz: int = 14
			var p3_ind_font: Font = ThemeDB.fallback_font
			var p3_ind_w: float = p3_ind_font.get_string_size(p3_ind, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_ind_sz).x
			var p3_ind_x: int = p3x + 16 - int(p3_ind_w * 0.5)
			var p3_ind_y: int = p3_ly - p3_ind_sz - 2
			draw_string(p3_ind_font, Vector2(float(p3_ind_x) - 1.0, float(p3_ind_y) + 1.0), p3_ind, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_ind_sz, Color(0.0, 0.0, 0.0, 0.7))
			draw_string(p3_ind_font, Vector2(float(p3_ind_x), float(p3_ind_y)), p3_ind, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_ind_sz, p3_ind_col)

	# _map_npcs: offline-mode map-spawned NPCs.
	for p3_nid in _map_npcs:
		var p3c: CharData = _map_npcs[p3_nid]
		if not p3c.active or p3c.char_name == "":
			continue
		var p3x: int = p3c.tile_pos.x * TILE + int(p3c.move_offset.x)
		var p3y: int = p3c.tile_pos.y * TILE + int(p3c.move_offset.y)
		if abs(float(p3x) - _cam_pixel.x) > p3_clip_x:
			continue
		if abs(float(p3y) - _cam_pixel.y) > p3_clip_y:
			continue
		var p3_ly: int = p3y - _label_height(p3c)
		if p3c.max_hp > 0 and p3c.hp < p3c.max_hp:
			var p3_frac := clampf(float(p3c.hp) / float(p3c.max_hp), 0.0, 1.0)
			var p3_bx: int = p3x - p3_bar_w / 2 + 16
			var p3_by: int = p3_ly - p3_bar_h - 3
			draw_rect(Rect2(float(p3_bx - 1), float(p3_by - 1), float(p3_bar_w + 2), float(p3_bar_h + 2)), Color(0.0, 0.0, 0.0, 0.75))
			draw_rect(Rect2(float(p3_bx), float(p3_by), float(p3_bar_w), float(p3_bar_h)), Color(0.30, 0.02, 0.02, 0.95))
			var p3_fc: Color
			if p3_frac > 0.5:
				p3_fc = Color(0.15, 0.85, 0.10, 1.0).lerp(Color(1.0, 1.0, 0.0, 1.0), (p3_frac - 0.5) * 2.0)
			else:
				p3_fc = Color(0.95, 0.10, 0.05, 1.0).lerp(Color(1.0, 0.85, 0.0, 1.0), p3_frac * 2.0)
			draw_rect(Rect2(float(p3_bx), float(p3_by), float(p3_bar_w) * p3_frac, float(p3_bar_h)), p3_fc)
		var p3_nw: float = p3_font.get_string_size(p3c.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz).x
		var p3_nx: int = p3x + 16 - int(p3_nw * 0.5)
		draw_string(p3_font, Vector2(float(p3_nx) - 1.0, float(p3_ly) + 1.0), p3c.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz, Color(0.0, 0.0, 0.0, 0.75))
		draw_string(p3_font, Vector2(float(p3_nx), float(p3_ly)), p3c.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz, Color(0.80, 0.70, 0.52, 0.95))

	# Training dummy.
	if _dummy_char != null and _dummy_char.active and _dummy_char.char_name != "":
		var p3x: int = _dummy_char.tile_pos.x * TILE
		var p3y: int = _dummy_char.tile_pos.y * TILE
		if abs(float(p3x) - _cam_pixel.x) <= p3_clip_x and abs(float(p3y) - _cam_pixel.y) <= p3_clip_y:
			var p3_ly: int = p3y - 42
			var p3_nw: float = p3_font.get_string_size(_dummy_char.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz).x
			var p3_nx: int = p3x + 16 - int(p3_nw * 0.5)
			draw_string(p3_font, Vector2(float(p3_nx) - 1.0, float(p3_ly) + 1.0), _dummy_char.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz, Color(0.0, 0.0, 0.0, 0.75))
			draw_string(p3_font, Vector2(float(p3_nx), float(p3_ly)), _dummy_char.char_name, HORIZONTAL_ALIGNMENT_LEFT, -1, p3_font_sz, Color(0.80, 0.70, 0.52, 0.95))

## How far above its tile a character's name goes: just over the head.
func _label_height(c: CharData) -> int:
	if c.mount != 0:
		return 42 - int(GameData.pet_kind(c.mount)["ride"]["seat"][_hidx(c.heading)][1])
	var body := GameData.get_body(c.body_idx)
	if not body.get("own_head", false):
		return 42
	var walk: Array = body.get("walk", [0, 0, 0, 0])
	return maxi(14, int(GameData.get_grh_frame(walk[2], 0).get("pixel_height", 0)) - 26)


func _draw_chars_at(map_tile: Vector2i, wx: int, wy: int) -> void:
	# Network characters (player + server-provided)
	for c_idx in _chars:
		var c: CharData = _chars[c_idx]
		if not c.active or c.tile_pos != map_tile:
			continue
		var dx: int
		var dy: int
		if c_idx == _player_idx:
			# Player always draws at camera center — world slides around them.
			dx = int(_cam_pixel.x)
			dy = int(_cam_pixel.y)
		else:
			dx = wx + int(c.move_offset.x)
			dy = wy + int(c.move_offset.y)
		_draw_char(c, dx, dy)
		if _kb_target_id != 0 and c_idx == _kb_target_id:
			_draw_target_bracket(dx, dy)

	# Map-spawned NPCs
	for npc_id in _map_npcs:
		var c: CharData = _map_npcs[npc_id]
		if not c.active or c.tile_pos != map_tile:
			continue
		var ndx := wx + int(c.move_offset.x)
		var ndy := wy + int(c.move_offset.y)
		_draw_char(c, ndx, ndy)
		if _kb_target_id != 0 and npc_id == _kb_target_id:
			_draw_target_bracket(ndx, ndy)

	# Training dummy (offline combat test target)
	if _dummy_char != null and _dummy_char.active and _dummy_char.tile_pos == map_tile:
		_draw_char(_dummy_char, wx, wy)
		_draw_dummy_hp_bar(wx, wy)
		if _kb_target_id == -1:
			_draw_target_bracket(wx, wy)


## Draw a single character at world pixel (dx, dy).
## Every layer of a person is the same size and already hidden where the body is in front.
func _draw_char(c: CharData, dx: int, dy: int) -> void:
	var di := _hidx(c.heading)
	if c.mount != 0:
		_draw_rider(c, di, dx, dy)
		return
	var body_d := GameData.get_body(c.body_idx)
	var hox: int = body_d.get("head_offset_x", 0)
	var hoy: int = body_d.get("head_offset_y", 0)
	var swinging := c.swing >= 0.0
	var tool := swinging and GameData.get_weapon_anim(c.swing_art).has("swing")
	var working := c.work != 0 and not swinging
	if working and di == 0:
		_draw_work(c, dx, dy)
	if swinging:
		# Step into the blow; lean back a little when loosing an arrow.
		var lean: Vector2 = HEADING_DIR[di] * sin(c.swing * PI) * (-2.0 if c.swing_art == 1 else 5.0)
		dx += roundi(lean.x)
		dy += roundi(lean.y)
		if tool and di == 0:
			_draw_swing(c, dx, dy)   # facing away: the weapon is behind the body

	# Animals and monsters are drawn whole, head included
	var hgrh := 0 if body_d.get("own_head", false) else GameData.get_head_grh(c.head_idx, di)
	if di < c.body_anims.size():
		_draw_animator(c.body_anims[di] as GrhAnimator, dx, dy)
	if hgrh > 0:
		_draw_grh(hgrh, dx + hox, dy + hoy, true)
	if di < c.shield_anims.size():
		_draw_animator(c.shield_anims[di] as GrhAnimator, dx, dy)
	if tool:
		if di != 0:
			_draw_swing(c, dx, dy)
	elif working:
		if di != 0:
			_draw_work(c, dx, dy)
	elif di < c.weapon_anims.size():
		_draw_animator(c.weapon_anims[di] as GrhAnimator, dx, dy)


const RIDER_CUT := 17    # the legs at the bottom of a person's picture; the mount's picture has its own

## Somebody in the saddle: the animal, the upper half of the person, then whatever of
## the animal and the legs is in front of them (tools/art/make_mounts.py).
func _draw_rider(c: CharData, di: int, dx: int, dy: int) -> void:
	var ride: Dictionary = GameData.pet_kind(c.mount)["ride"]
	var frame := int(c.ride_t * _speed(c) / 15.0) % 8
	_blit(GameData.get_grh_frame(int(ride["under"][di]), frame), dx, dy + int(ride["low"]), true)
	var at := Vector2i(dx + int(ride["seat"][di][0]), dy + int(ride["seat"][di][1]))
	var layers: Array = []
	for anims in [c.body_anims, c.shield_anims, c.weapon_anims]:
		layers.append((anims[di] as GrhAnimator).grh_index if di < anims.size() and anims[di] != null else 0)
	layers.insert(1, GameData.get_head_grh(c.head_idx, di))
	for grh in layers:
		if grh <= 0:
			continue
		var fd: Dictionary = GameData.get_grh_frame(grh, 0).duplicate()
		if int(fd.get("pixel_height", 0)) <= RIDER_CUT:
			continue
		fd["pixel_height"] = int(fd["pixel_height"]) - RIDER_CUT
		_blit(fd, at.x, at.y - RIDER_CUT, true)
	_blit(GameData.get_grh_frame(int(ride["over"][di]), frame), dx, dy + int(ride["low"]), true)


## Draw the weapon sweeping through an arc in front of the character.
func _draw_swing(c: CharData, dx: int, dy: int) -> void:
	var di := _hidx(c.heading)
	var facing: float = HEADING_DIR[di].angle()
	var side := -1.0 if di == 3 else 1.0          # always from above when seen from the side
	var sweep := smoothstep(0.15, 0.65, c.swing)  # a short wind-up, the blow, a follow-through
	var from := facing - side * 1.9
	var trail := maxf(0.0, sweep - 0.55) if sweep > 0.0 and c.swing < 0.9 else -1.0
	_draw_tool(c.swing_art, di, Vector2(dx, dy), from + side * 3.1 * sweep,
			from + side * 3.1 * trail if trail >= 0.0 else INF, 0.55 * (0.9 - c.swing))


## Draw a weapon or tool held out at an angle. trail is the angle its white trace
## starts at, INF for none. Returns where its tip is.
func _draw_tool(art_id: int, di: int, at: Vector2, angle: float, trail := INF, trail_alpha := 0.0, reach := 6.0, size_by := 1.15, shift := Vector2.ZERO) -> Vector2:
	var art: Dictionary = GameData.get_weapon_anim(art_id).get("swing", {})   # the weapon lying flat
	if art.is_empty():
		return at
	var fd := GameData.get_grh_frame(int(art["grh"]), 0)
	var tex: Texture2D = tex_cache.get_texture(fd.get("file_num", 0))
	if tex == null:
		return at
	var side := -1.0 if di == 3 else 1.0
	var grip := Vector2(art["grip"][0], art["grip"][1])
	var blade := Vector2(art["tip"][0], art["tip"][1]) - grip
	var hand: Vector2 = at + Vector2(16, 17) + HEADING_DIR[di] * reach + shift
	if trail != INF:
		draw_arc(hand, blade.length() * size_by, trail, angle, 12, Color(1.0, 1.0, 1.0, trail_alpha), 3.0)
	var t := Transform2D(angle, hand) \
			* Transform2D(0.0, Vector2(size_by, -size_by * side), 0.0, Vector2.ZERO) \
			* Transform2D(-blade.angle(), Vector2.ZERO) \
			* Transform2D(0.0, -grip)
	var size := Vector2(fd.get("pixel_width", 21), fd.get("pixel_height", 31))
	draw_set_transform_matrix(t)
	draw_texture_rect_region(tex, Rect2(Vector2.ZERO, size),
			Rect2(Vector2(fd.get("sx", 0), fd.get("sy", 0)), size))
	draw_set_transform_matrix(Transform2D.IDENTITY)
	return hand + Vector2.from_angle(angle) * blade.length() * size_by


# ---------------------------------------------------------------------------
# People at work
# ---------------------------------------------------------------------------

## Skill -> the tool in hand (weapon_anims.json; drawn by tools/art/make_tools.py).
const WORK_TOOL := {21: 13, 5: 3, 9: 14, 20: 16, 1: 15, 4: 17, 3: 18, 24: 15, 29: 19, 30: 20}
const WORK_BEAT := 1.05      # seconds from one blow to the next
const WORK_HIT := 0.60       # when in that time it lands


func _on_work(id: int, skill: int, tile: Vector2i) -> void:
	var c := _chars.get(_char_key(id), null) as CharData
	if c == null:
		return
	if skill == 0:
		c.work = 0
		return
	if c.work != skill or c.work_tile != tile:
		c.work_t = 0.0
	c.work = skill
	c.work_tile = tile
	c.work_sign = 0.0
	var d := tile - c.tile_pos
	if d == Vector2i.ZERO:
		c.heading = 3      # bench work: turn so the hands can be seen
		return
	if skill == 20 and _layer0(tile + d) == WATER_GRH:
		c.work_tile = tile + d      # a longer cast where there is room
	if absi(d.x) >= absi(d.y):
		c.heading = 2 if d.x > 0 else 4
	else:
		c.heading = 3 if d.y > 0 else 1


## Plants are ground items that can only be picked with Herbalism.
func _is_plant(gi: Dictionary) -> bool:
	return int(GameData.get_object(gi["obj_index"]).get("obj_type", 0)) == 58


func _nearest_plant(at: Vector2i, reach: int) -> Dictionary:
	var best := {}
	var best_d := 1 << 30
	for gi in _ground_items.values():
		var d := Vector2i(gi["x"], gi["y"]) - at
		if maxi(absi(d.x), absi(d.y)) <= reach and d.length_squared() < best_d and _is_plant(gi):
			best = gi
			best_d = d.length_squared()
	return best


## The dead: a picture for creatures; people lie there as they looked.
func _draw_corpse(corpse: Dictionary) -> void:
	_tint = Color(1, 1, 1, clampf(corpse["timer"] / 3.0, 0.0, 1.0))
	var x: int = corpse["x"] * TILE
	var y: int = corpse["y"] * TILE
	if corpse["grh_index"] > 0:
		_draw_grh(corpse["grh_index"], x, y, true)
	else:
		var b := GameData.get_body(corpse["body"])
		var south := _hidx(3)
		var walk: Array = b.get("walk", [0, 0, 0, 0])
		_tint = Color(0.78, 0.74, 0.74, _tint.a)
		var side := -1.0 if (corpse["x"] + corpse["y"]) % 2 == 0 else 1.0
		draw_set_transform(Vector2(x + 16, y + 20), 0.0, Vector2(1.0, 0.5))
		draw_circle(Vector2.ZERO, 20.0, Color(0.25, 0.02, 0.02, 0.45 * _tint.a))
		draw_set_transform(Vector2(x + 16, y + 18), side * 1.45, Vector2(0.95, 0.95))
		_draw_grh(int(walk[south]), -16, -12, true)
		_draw_grh(GameData.get_head_grh(corpse["head"], south), -16 + int(b.get("head_offset_x", 0)), -12 + int(b.get("head_offset_y", 0)), true)
		draw_set_transform_matrix(Transform2D.IDENTITY)
	_tint = Color.WHITE


## Things lying on one tile: their own pictures, a little smaller, in a small heap.
func _draw_things(here: Array, wx: int, wy: int) -> void:
	var at := Vector2(wx + 16, wy + 19)
	var lit := _tiles_apart(Vector2i(here[0]["x"], here[0]["y"]), _mouse_tile()) == 0
	var glow := 0.16 + 0.06 * sin(Time.get_ticks_msec() * 0.004)
	draw_set_transform(at + Vector2(0, 7), 0.0, Vector2(1.0, 0.5))
	draw_circle(Vector2.ZERO, 15.0, Color(1.0, 0.85, 0.35, (glow + (0.25 if lit else 0.0)) * _tint.a))
	draw_circle(Vector2.ZERO, 9.0, Color(0, 0, 0, 0.3 * _tint.a))
	draw_set_transform_matrix(Transform2D.IDENTITY)
	var n := mini(here.size(), 3)
	for i in range(n - 1, -1, -1):
		var fd := GameData.get_grh_frame(int(GameData.get_object(here[i]["obj_index"]).get("grh_index", 0)), 0)
		var tex: Texture2D = tex_cache.get_texture(int(fd.get("file_num", 0))) if not fd.is_empty() else null
		if tex == null:
			continue
		var size := Vector2(fd.get("pixel_width", TILE), fd.get("pixel_height", TILE))
		var big := size * minf(1.0, 24.0 / maxf(size.x, size.y))
		var off: Vector2 = Vector2.ZERO if n == 1 else [Vector2(0, 3), Vector2(-7, -3), Vector2(7, -4)][i]
		draw_texture_rect_region(tex, Rect2(at + off - big * 0.5, big), Rect2(Vector2(fd.get("sx", 0), fd.get("sy", 0)), size), _tint)


## Names of things close by, or under the mouse. One line for a heap.
func _draw_item_names(things: Dictionary) -> void:
	var mouse := _mouse_tile()
	for tile: Vector2i in things:
		var lit := tile == mouse
		if not lit and _tiles_apart(tile, cam_tile) > 5:
			continue
		var here: Array = things[tile]
		var text := _item_text(here[0]) + ("" if here.size() == 1 else " and %d more" % (here.size() - 1))
		var at := Vector2(tile.x * TILE - 48, tile.y * TILE + 42)
		draw_string_outline(ThemeDB.fallback_font, at, text, HORIZONTAL_ALIGNMENT_CENTER, 128, 10, 3, Color(0, 0, 0, 0.85))
		draw_string(ThemeDB.fallback_font, at, text, HORIZONTAL_ALIGNMENT_CENTER, 128, 10, Color.WHITE if lit else Color(1.0, 0.86, 0.48))


## Its name, once we are close, with the skill it takes if we lack it.
func _draw_plant_name(gi: Dictionary) -> void:
	var d := Vector2i(gi["x"], gi["y"]) - cam_tile
	if maxi(absi(d.x), absi(d.y)) > 4:
		return
	var o := GameData.get_object(gi["obj_index"])
	var need := int(o.get("skill", 0))
	var able := PlayerState.get_skill(29) >= need
	var text: String = str(o["name"]) if able else "%s (Herbalism %d)" % [o["name"], need]
	var at := Vector2(gi["x"] * TILE - 48, gi["y"] * TILE + 42)
	draw_string_outline(ThemeDB.fallback_font, at, text, HORIZONTAL_ALIGNMENT_CENTER, 128, 10, 3, Color(0, 0, 0, 0.8))
	draw_string(ThemeDB.fallback_font, at, text, HORIZONTAL_ALIGNMENT_CENTER, 128, 10, Color(0.75, 0.95, 0.65) if able else Color(0.8, 0.6, 0.5))


## H: the strongest healing potion we carry.
func _drink_healing() -> void:
	var best := -1
	var power := 0
	for i in PlayerState.inventory.size():
		var s: Dictionary = PlayerState.inventory[i]
		if s.is_empty():
			continue
		var o := GameData.get_object(int(s["obj_index"]))
		if o.get("potion", "") == "heal" and int(o["power"]) > power:
			best = i
			power = int(o["power"])
	if best >= 0:
		Network.send_use_item(best)


## The middle of what someone works on, no further than the tool reaches.
func _work_spot(c: CharData) -> Vector2:
	var at := Vector2(c.tile_pos * TILE) + Vector2(16, 16)
	var to := Vector2(c.work_tile * TILE) + Vector2(16, 12)
	if c.work == 20 or c.work == 1 or c.work == 30:
		return to
	if c.work_tile == c.tile_pos:
		return at + Vector2(0, 8)
	if c.work == 9 and _is_type(c.work_tile, 51):
		return to + Vector2(0, -14)        # the face of the anvil
	return at + (to - at).limit_length(28.0)


func _advance_work(c: CharData, delta: float) -> void:
	var before := c.work_t
	c.work_t += delta
	c.work_sign = maxf(0.0, c.work_sign - delta)
	match c.work:
		21, 5, 9:
			if fposmod(before / WORK_BEAT, 1.0) < WORK_HIT and fposmod(c.work_t / WORK_BEAT, 1.0) >= WORK_HIT:
				_chips(_work_spot(c), c.work, 7)
		29:
			if int(before * 2.0) != int(c.work_t * 2.0):
				_chips(_work_spot(c) + Vector2(0, 4), 29, 2)
		1, 24, 30:
			if int(before * 5.0) != int(c.work_t * 5.0):
				_chips(_work_spot(c) + Vector2(randf_range(-4, 4), -8), c.work, 1)
		4:
			if int(before * 6.0) != int(c.work_t * 6.0):
				_chips(_work_spot(c) + Vector2(0, 4), c.work, 1)


func _layer0(tile: Vector2i) -> int:
	var layers: Array = _tiles.get("%d,%d" % [tile.y, tile.x], {}).get("layers", [])
	return int(layers[0]) if not layers.is_empty() else 0


func _is_type(tile: Vector2i, type: int) -> bool:
	var t: Dictionary = _tiles.get("%d,%d" % [tile.y, tile.x], {})
	return int(GameData.get_object(int(t.get("obj", {}).get("index", 0))).get("obj_type", 0)) == type


## Bits flying off: rock, wood, sparks, smoke, sawdust.
func _chips(at: Vector2, skill: int, n: int, strong := false) -> void:
	if _bits.size() > 400:
		return
	for i in n:
		var b := {"pos": at, "vel": Vector2(randf_range(-55, 55), randf_range(-95, -25)), "life": randf_range(0.3, 0.6), "size": randf_range(1.2, 2.6), "fall": 260.0, "color": Color(0.62, 0.58, 0.54).darkened(randf() * 0.4)}
		match skill:
			5, 4:
				b["color"] = Color(0.80, 0.60, 0.36).darkened(randf() * 0.35)
				if skill == 4:
					b["vel"] *= 0.35
			9:
				b["color"] = Color(1.0, randf_range(0.55, 0.95), 0.25)
				b["vel"] *= 1.5 if strong else 1.1
				b["size"] = randf_range(0.8, 1.7)
			29:
				b["color"] = Color(0.45, 0.72, 0.30).darkened(randf() * 0.35)
				b["vel"] *= 0.45
			1, 24, 30:
				b["color"] = Color(0.82, 0.82, 0.82, 0.5) if skill != 30 else Color.from_hsv(0.28 + randf() * 0.5, 0.45, 0.9, 0.6)
				b["vel"] = Vector2(randf_range(-5, 5), randf_range(-22, -12))
				b["fall"] = -4.0
				b["life"] = randf_range(0.9, 1.5)
				b["size"] = randf_range(2.0, 3.6)
			20:
				b["color"] = Color(0.80, 0.92, 1.0, 0.9)
				b["vel"] *= 0.7
		b["life0"] = b["life"]
		_bits.append(b)


func _advance_bits(delta: float) -> void:
	for b in _bits:
		b["life"] -= delta
		b["vel"] += Vector2(0, float(b["fall"]) * delta)
		b["pos"] += b["vel"] * delta
	_bits = _bits.filter(func(b: Dictionary) -> bool: return b["life"] > 0.0)


func _draw_bits() -> void:
	for b in _bits:
		var c: Color = b["color"]
		c.a *= clampf(float(b["life"]) / float(b["life0"]) * 1.6, 0.0, 1.0)
		if b["fall"] < 0.0:
			draw_circle(b["pos"], float(b["size"]) * (1.6 - 0.6 * float(b["life"]) / float(b["life0"])), c)
		else:
			draw_rect(Rect2(b["pos"] - Vector2.ONE * float(b["size"]) * 0.5, Vector2.ONE * float(b["size"])), c)


func _draw_work(c: CharData, dx: int, dy: int) -> void:
	var di := _hidx(c.heading)
	var at := Vector2(dx, dy)
	var facing: float = HEADING_DIR[di].angle()
	var side := -1.0 if di == 3 else 1.0
	var tool: int = WORK_TOOL.get(c.work, 0)
	match c.work:
		21, 5, 9:
			# Lift, bring it down hard, and let it rest a moment.
			var p := fposmod(c.work_t / WORK_BEAT, 1.0)
			var down := smoothstep(0.44, WORK_HIT, p) if p > 0.44 else 1.0 - smoothstep(0.0, 0.38, p)
			# Up at an anvil, and out to the side when the body would hide it.
			var shift := Vector2(9 if di == 0 else 0, -10 if c.work == 9 and _is_type(c.work_tile, 51) else 0)
			var high := facing - side * 1.75
			var low := facing + side * 0.25
			var moving := p > 0.46 and p < WORK_HIT + 0.08
			_draw_tool(tool, di, at, lerpf(high, low, down), lerpf(high, low, maxf(0.0, down - 0.5)) if moving else INF, 0.4, 6.0, 1.25, shift)
		20:
			var cast := smoothstep(0.0, 0.5, c.work_t)
			var angle := lerpf(facing - side * 2.2, facing - side * 0.45, cast)
			if c.work_sign > 0.0:
				angle -= side * 0.3 * absf(sin(c.work_t * 22.0))
			var tip := _draw_tool(tool, di, at, angle, INF, 0.0, 6.0, 1.7)
			var float_at := tip.lerp(_work_spot(c), cast)
			var pull := 4.0 * absf(sin(c.work_t * 16.0)) if c.work_sign > 0.0 else 1.2 * sin(c.work_t * 2.4)
			float_at.y += pull
			if cast >= 1.0:
				var ring := fposmod(c.work_t * (1.6 if c.work_sign > 0.0 else 0.5), 1.0)
				draw_arc(float_at + Vector2(0, 2), 3.0 + 8.0 * ring, 0.0, TAU, 18, Color(0.88, 0.96, 1.0, 0.55 * (1.0 - ring)), 1.0)
			var sag := (tip + float_at) * 0.5 + Vector2(0, 7.0 if c.work_sign <= 0.0 else 0.0)
			draw_polyline(PackedVector2Array([tip, tip.lerp(sag, 0.55), sag, sag.lerp(float_at, 0.5), float_at]), Color(0.94, 0.94, 0.9, 0.75), 1.0)
			draw_circle(float_at, 2.6, Color(0.96, 0.94, 0.9))
			draw_circle(float_at + Vector2(0, -1.4), 1.9, Color(0.84, 0.18, 0.16))
		29:
			# Short strokes at the foot of the plant.
			_draw_tool(tool, di, at, facing + side * (0.45 + 0.5 * sin(c.work_t * 5.0)), INF, 0.0, 8.0, 1.25, Vector2(9 if di == 0 else 0, 3))
		30:
			# A bowl in one arm, the pestle going round in it.
			var bowl: Vector2 = at + Vector2(16, 14) + HEADING_DIR[di] * 5.0
			var stir := Vector2(2.6 * cos(c.work_t * 7.0), 1.2 * sin(c.work_t * 7.0))
			_draw_tool(tool, di, at, PI * 0.5 - side * 0.35, INF, 0.0, 0.0, 1.15, bowl - at - Vector2(16, 17) + stir + Vector2(side * 2.5, -11))
			var rim := PackedVector2Array()
			for k in 9:
				rim.append(bowl + Vector2(7.5 * cos(PI * k / 8.0), 8.0 * sin(PI * k / 8.0)))
			draw_colored_polygon(rim, Color(0.66, 0.64, 0.61))
			rim.append(rim[0])
			draw_polyline(rim, Color(0.28, 0.26, 0.24), 1.0)
		4:
			# A plank held across, and the saw going back and forth over it.
			var plank := Rect2(at + Vector2(-3, 19), Vector2(38, 6))
			draw_rect(plank, Color(0.66, 0.45, 0.22))
			draw_line(plank.position + Vector2(0, 2), plank.position + Vector2(38, 2), Color(0.80, 0.60, 0.34), 1.0)
			draw_rect(plank, Color(0.30, 0.18, 0.07), false, 1.0)
			_draw_tool(tool, di, at, 0.35, INF, 0.0, 0.0, 1.35, Vector2(-7.0 + 6.0 * sin(c.work_t * 9.0), -3.0 + 2.0 * sin(c.work_t * 9.0)))
		3:
			# Cloth over the arm, the needle going in and out, the thread after it.
			var cloth := PackedVector2Array([at + Vector2(5, 15), at + Vector2(25, 14), at + Vector2(28, 27), at + Vector2(17, 30), at + Vector2(3, 27)])
			draw_colored_polygon(cloth, Color(0.70, 0.20, 0.24))
			draw_line(at + Vector2(11, 17), at + Vector2(10, 28), Color(0.52, 0.12, 0.16), 1.0)
			draw_line(at + Vector2(19, 16), at + Vector2(21, 28), Color(0.84, 0.36, 0.38), 1.0)
			cloth.append(cloth[0])
			draw_polyline(cloth, Color(0.30, 0.06, 0.08), 1.0)
			var stitch := Vector2(4.0 * sin(c.work_t * 1.3), 3.0 - 9.0 * absf(sin(c.work_t * 3.5)))
			var hand := at + Vector2(16, 20) + stitch
			draw_line(at + Vector2(14, 23), hand, Color(0.96, 0.93, 0.85, 0.9), 1.0)
			_draw_tool(tool, di, at, 2.3, INF, 0.0, 0.0, 1.3, stitch + Vector2(8, -6))
		_:
			if tool > 0:       # held over the fire, turned now and then
				_draw_tool(tool, di, at, facing - side * (0.25 + 0.08 * sin(c.work_t * 2.0)), INF, 0.0, 7.0, 1.6, Vector2(9 if di == 0 else 0, 0))
	if c.work_sign > 0.0:
		var y := dy - 34 - int(3.0 * absf(sin(c.work_t * 9.0)))
		draw_string_outline(ThemeDB.fallback_font, Vector2(dx + 10, y), "!", HORIZONTAL_ALIGNMENT_CENTER, 12, 22, 5, Color(0, 0, 0, 0.9))
		draw_string(ThemeDB.fallback_font, Vector2(dx + 10, y), "!", HORIZONTAL_ALIGNMENT_CENTER, 12, 22, Color(1.0, 0.85, 0.25))


func _draw_hp_bar(c: CharData, wx: int, wy: int) -> void:
	if c.max_hp <= 0:
		return
	var frac := clampf(float(c.hp) / float(c.max_hp), 0.0, 1.0)
	const BAR_W := 28
	const BAR_H := 4
	var bx := wx - BAR_W / 2 + 16
	var by := wy - 28
	draw_rect(Rect2(float(bx - 1), float(by - 1), float(BAR_W + 2), float(BAR_H + 2)), Color(0.0, 0.0, 0.0, 0.75))
	draw_rect(Rect2(float(bx), float(by), float(BAR_W), float(BAR_H)), Color(0.18, 0.02, 0.02, 0.95))
	draw_rect(Rect2(float(bx), float(by), float(BAR_W) * frac, float(BAR_H)), Color(0.88, 0.12, 0.12, 1.0))


## Draw a selection bracket under the keyboard-targeted entity.
func _draw_target_bracket(wx: int, wy: int) -> void:
	const S := 6; const T := 2  # bracket size, thickness
	var col := Color(0.95, 0.80, 0.10, 0.90)
	var x := float(wx + 2); var y := float(wy + 4)
	# Four corner brackets
	draw_rect(Rect2(x,       y,       S, T),   col)
	draw_rect(Rect2(x,       y,       T, S),   col)
	draw_rect(Rect2(x+24,    y,       S, T),   col)
	draw_rect(Rect2(x+28-T,  y,       T, S),   col)
	draw_rect(Rect2(x,       y+24,    S, T),   col)
	draw_rect(Rect2(x,       y+20,    T, S),   col)
	draw_rect(Rect2(x+24,    y+24,    S, T),   col)
	draw_rect(Rect2(x+28-T,  y+20,    T, S),   col)


# ---------------------------------------------------------------------------
# Low-level draw helpers
# ---------------------------------------------------------------------------

## Draw a static GRH at world position (wx, wy).
func _draw_grh(grh_index: int, wx: int, wy: int, centered: bool) -> void:
	if grh_index <= 0:
		return
	var entry := GameData.get_grh(grh_index)
	if entry.is_empty():
		return
	var frame := 0
	var num_frames: int = entry.get("num_frames", 1)
	if num_frames > 1:
		var speed: int = max(1, entry.get("speed", 1) + 1)
		frame = (_tile_anim_tick / speed) % num_frames
	var fd := GameData.get_grh_frame(grh_index, frame)
	if fd.is_empty():
		return
	_blit(fd, wx, wy, centered)


## Draw one ground tile: from the large seamless pictures if there is one for it,
## otherwise the tile itself.
func _draw_ground(grh_index: int, tx: int, ty: int) -> void:
	var at := Rect2(tx * TILE, ty * TILE, TILE, TILE)
	var under: String = _ground_art.liquid(grh_index)
	if under != "":
		@warning_ignore("integer_division")
		draw_texture_rect_region(_ground_art.sheet(under), at,
				GroundArt.liquid_rect(tx, ty, _tile_anim_tick / GroundArt.LIQUID_SPEED))
	var tex: Texture2D = _ground_art.solid(grh_index)
	if tex != null:
		draw_texture_rect_region(tex, at, GroundArt.solid_rect(tx, ty))
	elif under == "":
		_draw_grh(grh_index, tx * TILE, ty * TILE, false)


## Draw the current frame of a GrhAnimator.
func _draw_animator(anim: GrhAnimator, wx: int, wy: int) -> void:
	if anim == null or anim.grh_index <= 0:
		return
	var fd := anim.get_frame_data()
	if fd.is_empty():
		return
	_blit(fd, wx, wy, true)


## Compute the visible tile range for a neighbor map given its world offset.
func _neighbor_range(offset_x: int, offset_y: int) -> Array:
	var cpx := int(_cam_pixel.x)
	var cpy := int(_cam_pixel.y)
	const HW := 13 * TILE
	const HH :=  9 * TILE
	return [
		clampi(int((cpx - HW - offset_x) / TILE),     1, 100),
		clampi(int((cpx + HW - offset_x) / TILE) + 1, 1, 100),
		clampi(int((cpy - HH - offset_y) / TILE),     1, 100),
		clampi(int((cpy + HH - offset_y) / TILE) + 1, 1, 100),
	]


## Render Layer 1 (opaque ground) of a neighbor map.
func _draw_neighbor_layer1(ntiles: Dictionary, offset_x: int, offset_y: int) -> void:
	var r := _neighbor_range(offset_x, offset_y)
	for ty in range(r[2], r[3] + 1):
		for tx in range(r[0], r[1] + 1):
			var layers: Array = ntiles.get("%d,%d" % [ty, tx], {}).get("layers", [])
			if layers.size() > 0 and layers[0] > 0:
				@warning_ignore("integer_division")
				_draw_ground(layers[0], tx + offset_x / TILE, ty + offset_y / TILE)
				if layers.size() > 1 and _ground_art.has(layers[1]):
					@warning_ignore("integer_division")
					_draw_ground(layers[1], tx + offset_x / TILE, ty + offset_y / TILE)


## Render Layer 2 + objects + layer-3 rain of a neighbor map (transparent, centered).
func _draw_neighbor_layer2(ntiles: Dictionary, offset_x: int, offset_y: int) -> void:
	var r := _neighbor_range(offset_x, offset_y)
	for ty in range(r[2], r[3] + 1):
		for tx in range(r[0], r[1] + 1):
			var t: Dictionary = ntiles.get("%d,%d" % [ty, tx], {})
			var layers: Array = t.get("layers", [])
			var wx := tx * TILE + offset_x
			var wy := ty * TILE + offset_y
			if layers.size() > 1 and layers[1] > 0 and not _ground_art.has(layers[1]):
				_draw_grh(layers[1], wx, wy, true)
			var obj: Dictionary = t.get("obj", {})
			if not obj.is_empty():
				var og: int = GameData.get_object(obj.get("index", 0)).get("grh_index", 0)
				if og > 0:
					_draw_grh(og, wx, wy, true)
			if raining and layers.size() > 2 and layers[2] > 0:
				_draw_grh(layers[2], wx, wy, true)


## Core blit: draw a GRH frame dict at (wx, wy) in world space.
## VB6 centering formula:
##   dx = wx - pixel_width/2 + 16   (centers wide sprites on tile anchor)
##   dy = wy - pixel_height  + 32   (aligns sprite bottom to tile bottom)
func _blit(fd: Dictionary, wx: int, wy: int, centered: bool) -> void:
	var file_num: int = fd.get("file_num", 0)
	if file_num <= 0:
		return
	var tex := tex_cache.get_texture(file_num)
	if tex == null:
		return

	var sx: int = fd.get("sx", 0)
	var sy: int = fd.get("sy", 0)
	var pw: int = fd.get("pixel_width",  TILE)
	var ph: int = fd.get("pixel_height", TILE)

	var dx := wx
	var dy := wy
	if centered:
		dx = wx - pw / 2 + 16
		dy = wy - ph + TILE

	draw_texture_rect_region(tex,
		Rect2(float(dx), float(dy), float(pw), float(ph)),
		Rect2(float(sx), float(sy), float(pw), float(ph)), _tint)


# ---------------------------------------------------------------------------
# World-space damage floaters
# ---------------------------------------------------------------------------

## Spawn a floating damage number at the world position of char_id.
## Uses draw_string() in _draw() so the floater moves with the camera naturally.
func spawn_damage_floater(char_id: int, amount: int, evaded: bool) -> void:
	# Resolve tile position for this character.
	var tile_pos := cam_tile  # fallback: player tile

	# Check player
	if char_id == Network.local_char_id or char_id == _player_idx:
		tile_pos = cam_tile
	else:
		# Other networked characters
		var c := _chars.get(char_id, null) as CharData
		if c != null:
			tile_pos = c.tile_pos
		else:
			# Map NPCs (instance IDs stored in _map_npcs keyed by npc_id int)
			var npc := _map_npcs.get(char_id, null) as CharData
			if npc != null:
				tile_pos = npc.tile_pos

	# World pixel center of the tile, slightly above the head
	var wx := float(tile_pos.x * TILE) + 16.0 + randf_range(-8.0, 8.0)
	var wy := float(tile_pos.y * TILE) - 10.0

	# Choose text and colour
	var text: String
	var col: Color
	if evaded:
		text = "Miss"
		col  = Color(0.85, 0.85, 0.35, 1.0)   # yellow
	else:
		text = "-%d" % amount
		# Brighter / more orange-red for big hits
		var intensity := minf(1.0, 0.5 + float(amount) / 20.0)
		col = Color(1.0, intensity * 0.35, 0.1, 1.0)

	_world_floaters.append({
		"text":  text,
		"wx":    wx,
		"wy":    wy,
		"alpha": 1.0,
		"color": col,
		"timer": 1.2,
	})


# ---------------------------------------------------------------------------
# Network signal handlers
# ---------------------------------------------------------------------------

## Server placed us on a map — load it and position the camera.
func _on_net_world_state(map_id: int, x: int, y: int) -> void:
	# If the death screen is visible, hold respawn data until player clicks Respawn.
	if _death_screen != null and _death_screen.is_open():
		_pending_respawn = {"map_id": map_id, "x": x, "y": y}
		_pending_set_chars.clear()  # discard any stale chars from a previous warp
		_pending_ground_items.clear()
		_reset_prediction()
		_death_screen.on_respawn_data_ready()
		return
	_pending_set_chars.clear()
	_reset_prediction()
	_load_map_at(map_id, Vector2i(x, y))


## Server sent full char data (spawn or update).
func _on_net_set_char(char_id: int, body: int, head: int, weapon: int, shield: int,
		x: int, y: int, heading: int, hp: int, max_hp: int, _char_name: String,
		_is_criminal: bool = false, _peaceful: bool = false) -> void:
	if char_id == Network.local_char_id:
		# This is us — update our CharData but don't move the camera;
		# camera is already positioned by local prediction.
		var p := _chars.get(_player_idx, null) as CharData
		if p != null:
			p.body_idx   = body
			p.head_idx   = head
			p.weapon_idx = weapon
			p.shield_idx = shield
			p.mount      = Network.mounts.get(char_id, 0)
			p.heading    = heading
			p.hp         = hp
			p.max_hp     = max_hp
			# Update base_body_idx when no armor/helmet is equipped
			# (server sends the unadorned base body in that case).
			var armor_eq: int = PlayerState.get_equipped("armor")
			var helmet_eq: int = PlayerState.get_equipped("helmet")
			if armor_eq == 0 and helmet_eq == 0:
				p.base_body_idx = body
			_build_anims(p)
	elif not _predicted_maps.is_empty():
		return
	elif _death_screen != null and _death_screen.is_open():
		# Death screen is blocking the map load — buffer this char for replay after respawn.
		_pending_set_chars.append([char_id, body, head, weapon, shield, x, y, heading, hp, max_hp, _char_name, _is_criminal, _peaceful])
	else:
		# Another player/NPC entering our visible area.
		set_char(char_id, body, head, weapon, shield, Vector2i(x, y), heading, _char_name, hp, max_hp, _is_criminal, _peaceful)


## Server moved a character to a new tile.
func _on_net_move_char(char_id: int, x: int, y: int, heading: int) -> void:
	if char_id == Network.local_char_id:
		# Our own steps are answered by S_MOVE_ACK; this is the server moving us
		# (thrown, or carried by someone).
		if _predicted_maps.is_empty() and _pending_respawn.is_empty():
			_reset_prediction()
			_correct_position(Vector2i(x, y))
	elif _predicted_maps.is_empty():
		for args in _pending_set_chars:
			if args[0] == char_id:
				args[5] = x
				args[6] = y
		move_char_to(char_id, Vector2i(x, y))
		# Update heading on the char
		var c := _chars.get(char_id, null) as CharData
		if c != null:
			c.heading = heading


## Server removed a character (logout, out of range, death).
func _on_net_remove_char(char_id: int) -> void:
	_pending_set_chars = _pending_set_chars.filter(func(a): return a[0] != char_id)
	if _kb_target_id == char_id:
		_kb_target_id = 0
		queue_redraw()
	remove_char(char_id)


## Context menu — social player actions
func _on_context_duel(char_id: int) -> void:
	Network.send_duel_request(char_id)

func _on_context_carry(char_id: int) -> void:
	Network.send_carry_request(char_id)

func _on_context_pickpocket(char_id: int) -> void:
	Network.send_pickpocket(char_id)

func _on_context_marry(char_id: int) -> void:
	Network.send_marry_propose(char_id)


## Drunk status effect visual (FXDrunk = 5)
func _on_status_applied_fx(char_id: int, status_id: int, duration_ms: int) -> void:
	if char_id != Network.local_char_id or status_id != _FX_DRUNK:
		return
	_drunk_duration = float(duration_ms) / 1000.0
	_drunk_remaining = _drunk_duration
	_drunk_time = 0.0
	_drunk_overlay.visible = true

func _on_status_removed_fx(char_id: int, status_id: int) -> void:
	if char_id != Network.local_char_id or status_id != _FX_DRUNK:
		return
	_drunk_remaining = 0.0
	_drunk_overlay.visible = false
	_camera.rotation = 0.0


## Auto-target the aggressor when an NPC enters combat with us.
func _on_net_combat_state(in_combat: bool, target_id: int, _swing_ms: int) -> void:
	if in_combat and target_id != 0 and _kb_target_id == 0:
		_kb_target_id = target_id
		queue_redraw()
	elif not in_combat:
		_kb_target_id = 0
		queue_redraw()


## Server warped us to a different map (tile exit, spell, GM warp).
func _on_net_map_change(map_id: int, x: int, y: int) -> void:
	# We are already there if we predicted this crossing.
	if not _predicted_maps.is_empty() and _predicted_maps[0] == map_id:
		_predicted_maps.pop_front()
		return
	_reset_prediction()
	_load_map_at(map_id, Vector2i(x, y))


## Server triggered a sound effect.
func _on_net_play_sound(sound_num: int) -> void:
	AudioManager.play_sound(sound_num)


func _on_rain_changed(is_raining: bool) -> void:
	raining = is_raining
	if is_raining:
		AudioManager.play_sound(43)   # snd43.wav — VB6 rain sound


## Chat message received — forwarded to ChatUI; keep console fallback.
func _on_net_chat(char_id: int, chat_type: int, message: String, char_name: String = "") -> void:
	print("[CHAT type=%d char=%d name=%s] %s" % [chat_type, char_id, char_name, message])
	# ChatUI connects to Network.on_chat directly, so no explicit forward needed.


## Server kicked us.
func _on_net_kicked(reason: String) -> void:
	push_warning("[WorldMap] Kicked: " + reason)
	_on_quit_to_menu()


## Player died — show the death overlay until S_WORLD_STATE fires.
func _on_net_death(killer_name: String) -> void:
	if _death_screen != null:
		_pending_respawn = {}
		_death_screen.show_death(killer_name)


## Player clicked Respawn on death screen — apply the held teleport data.
func _on_death_respawn_confirmed() -> void:
	if not _pending_respawn.is_empty():
		_load_map_at(_pending_respawn["map_id"],
				Vector2i(_pending_respawn["x"], _pending_respawn["y"]))
		_pending_respawn = {}
	for gi in _pending_ground_items:
		_ground_items[gi["id"]] = gi
	_pending_ground_items.clear()
	# Replay any SetChar packets that arrived while the death screen was blocking.
	for args in _pending_set_chars:
		set_char(args[0], args[1], args[2], args[3], args[4],
				Vector2i(args[5], args[6]), args[7], args[10], args[8], args[9],
				args[11], args[12])
	_pending_set_chars.clear()


## XP gained — spawn a green floater at the player's position.
func _on_net_xp_gain(amount: int) -> void:
	var wx := float(cam_tile.x * TILE)
	var wy := float(cam_tile.y * TILE - 16)
	_world_floaters.append({
		"text":  "+%d XP" % amount,
		"wx":    wx,
		"wy":    wy,
		"alpha": 1.0,
		"color": Color(0.4, 0.9, 0.4, 1.0),
		"timer": 2.0,
	})
	queue_redraw()


## Level gained — show the fanfare panel.
func _on_net_level_up(new_level: int) -> void:
	if _level_up_ui != null:
		_level_up_ui.show_level_up(new_level)


## Connection dropped unexpectedly — return to main menu.
func _on_disconnected(reason: String) -> void:
	push_warning("[WorldMap] Disconnected: " + reason)
	_on_quit_to_menu()


func _on_quit_to_menu() -> void:
	if Network.state != Network.State.DISCONNECTED:
		Network.disconnect_from_server()
	get_tree().change_scene_to_file("res://scenes/main/Main.tscn")


## Server sent damage event — spawn a world-space floater over the target.
func _on_net_damage(char_id: int, damage: int, evaded: bool) -> void:
	if not evaded:
		if char_id == Network.local_char_id:
			var p := _chars.get(_player_idx, null) as CharData
			if p != null:
				p.hp = maxi(0, p.hp - damage)
		else:
			var pc := _chars.get(char_id, null) as CharData
			if pc != null:
				pc.hp = maxi(0, pc.hp - damage)
			var npc := _map_npcs.get(char_id, null) as CharData
			if npc != null:
				npc.hp = maxi(0, npc.hp - damage)
	spawn_damage_floater(char_id, damage, evaded)


## Server responded to our shop_open request with the shop inventory.
func _on_shop_list(shop_name: String, items: Array) -> void:
	AudioManager.play_sound(SND_UI_CLICK)
	var shop := preload("res://scripts/ui/shop_ui.gd").new()
	add_child(shop)
	shop.open(shop_name, items, _last_shop_npc_id)


## Server sent a trainer ability shop — open the trainer UI.
func _on_ability_shop_received(_abilities: Array) -> void:
	AudioManager.play_sound(SND_UI_CLICK)
	var trainer := preload("res://scripts/ui/trainer_ui.gd").new()
	add_child(trainer)
	# trainer_ui wires on_ability_shop itself in _connect_signals/_ready,
	# but it was already emitted — call open directly since the signal already fired.
	# Re-emit approach: store abilities and open. The TrainerUI connects on _ready,
	# so we call populate directly after adding it.
	trainer._on_ability_shop(_abilities)


# ---------------------------------------------------------------------------
# Training dummy rendering
# ---------------------------------------------------------------------------

## Draw a small HP bar above the training dummy in world space.
func _draw_dummy_hp_bar(wx: int, wy: int) -> void:
	var frac := clampf(float(CombatSystem.dummy_hp) / float(CombatSystem.OFFLINE_DUMMY_HP), 0.0, 1.0)
	const BAR_W := 28
	const BAR_H := 4
	var bx := wx - BAR_W / 2 + 16
	var by := wy - 12
	draw_rect(Rect2(float(bx), float(by), float(BAR_W), float(BAR_H)), Color(0.2, 0.02, 0.02))
	draw_rect(Rect2(float(bx), float(by), float(BAR_W) * frac, float(BAR_H)), Color(0.85, 0.1, 0.1))
	# Label "DUMMY" in small text
	draw_string(ThemeDB.fallback_font, Vector2(bx - 2, by - 2), "DUMMY",
			HORIZONTAL_ALIGNMENT_LEFT, -1, 8, Color(0.9, 0.7, 0.4))


# ---------------------------------------------------------------------------
# Keyboard targeting (Tab / Space / F)
# ---------------------------------------------------------------------------

## Cycle to the next nearby combat-eligible entity (Tab key).
func _cycle_target() -> void:
	# Build sorted list of candidate IDs (players + NPCs, exclude self)
	var candidates: Array[int] = []
	var player_tile := cam_tile
	for cid in _chars:
		if cid == _player_idx:
			continue
		var c: CharData = _chars[cid]
		if not c.active:
			continue
		candidates.append(cid)
	for nid in _map_npcs:
		var c: CharData = _map_npcs[nid]
		if not c.active:
			continue
		var cmeta: Dictionary = _map_npc_meta.get(nid, {})
		if cmeta.get("npc_type", 1) != 1:
			continue
		candidates.append(nid)
	if _dummy_char != null and _dummy_char.active:
		candidates.append(-1)
	if candidates.is_empty():
		return
	# Sort by Chebyshev distance from player
	candidates.sort_custom(func(a: int, b: int) -> bool:
		var pa: Vector2i = _get_entity_tile(a)
		var pb: Vector2i = _get_entity_tile(b)
		var da := maxi(abs(pa.x - player_tile.x), abs(pa.y - player_tile.y))
		var db := maxi(abs(pb.x - player_tile.x), abs(pb.y - player_tile.y))
		return da < db)
	# Advance past current target
	var cur_idx := candidates.find(_kb_target_id)
	_kb_target_id = candidates[(cur_idx + 1) % candidates.size()]
	queue_redraw()


## Attack current keyboard target (Space key).
func _attack_kb_target() -> void:
	if _kb_target_id == 0:
		return
	if Network.state == Network.State.CONNECTED:
		Network.send_attack(_kb_target_id, 0)
	elif _kb_target_id == -1 and _dummy_char != null:
		CombatSystem.use_skill(0, -1)


func _get_entity_tile(entity_id: int) -> Vector2i:
	if entity_id == -1 and _dummy_char != null:
		return _dummy_tile
	if _chars.has(entity_id):
		return (_chars[entity_id] as CharData).tile_pos
	if _map_npcs.has(entity_id):
		return (_map_npcs[entity_id] as CharData).tile_pos
	return cam_tile


# ---------------------------------------------------------------------------
# Equipment changed handler
# ---------------------------------------------------------------------------

## Offline practice only: online, the server says when a swing really happened.
func _on_skill_used(_skill_id: int, target_id: int) -> void:
	if Network.state != Network.State.CONNECTED:
		_start_swing(_player_idx, target_id, 0)


## The server knows our own character by its id; _chars keeps it under _player_idx.
func _char_key(id: int) -> int:
	return _player_idx if id == Network.local_char_id else id


## Show a character attacking, or working with a tool.
func _start_swing(attacker_id: int, target_id: int, art: int) -> void:
	attacker_id = _char_key(attacker_id)
	var aimed := target_id != 0                  # the server sends 0 for work with a tool
	target_id = _char_key(target_id)
	var c := _chars.get(attacker_id, null) as CharData
	if c == null:
		return
	c.swing = 0.0
	c.swing_art = art if art > 0 else c.weapon_idx
	if not aimed or target_id == attacker_id or c.moving or not (_chars.has(target_id) or target_id == -1):
		return
	var d: Vector2i = _get_entity_tile(target_id) - c.tile_pos
	if d == Vector2i.ZERO:
		return
	if absi(d.x) >= absi(d.y):
		c.heading = 2 if d.x > 0 else 4
	else:
		c.heading = 3 if d.y > 0 else 1


## Rebuild player character animations when equipment changes (e.g. after equipping a weapon).
func _on_equipment_changed() -> void:
	var p := _chars.get(_player_idx, null) as CharData
	if p == null:
		return
	var wpn_idx := PlayerState.get_equipped("weapon")
	var shd_idx := PlayerState.get_equipped("shield")
	var armor_idx := PlayerState.get_equipped("armor")
	var helmet_idx := PlayerState.get_equipped("helmet")

	if wpn_idx > 0:
		p.weapon_idx = GameData.get_object(wpn_idx).get("weapon_anim", 0)
	else:
		p.weapon_idx = 0
	if shd_idx > 0:
		p.shield_idx = GameData.get_object(shd_idx).get("shield_anim", 0)
	else:
		p.shield_idx = 0

	# VB6 faithful: equipping armor or helmet changes the body sprite index to
	# the item's clothing_type, which is a direct index into body.dat.
	# Helmet takes priority over armor (matches VB6 OBJTYPE_HELMET case).
	# Start from base_body_idx so unequipping always reverts correctly.
	var new_body_idx: int = p.base_body_idx
	if armor_idx > 0:
		var armor_obj := GameData.get_object(armor_idx)
		var ct: int = armor_obj.get("clothing_type", 0)
		if ct > 0:
			new_body_idx = ct
	if helmet_idx > 0:
		var helmet_obj := GameData.get_object(helmet_idx)
		var ct: int = helmet_obj.get("clothing_type", 0)
		if ct > 0:
			new_body_idx = ct
	p.body_idx = new_body_idx

	_build_anims(p)


# ---------------------------------------------------------------------------
# Context menu signal handlers
# ---------------------------------------------------------------------------

## The argument for a skill used from the skills window: crafts and cooking choose
## for themselves, the rest work on whoever stands closest.
func _skill_arg(skill_id: int) -> Vector2i:
	return Vector2i.ZERO if skill_id in [1, 3, 4, 9] else cam_tile


## Use from the skills window: crafts open their window, the rest just start.
func _use_from_list(skill_id: int) -> void:
	if skill_id == 29:
		var plant := _nearest_plant(cam_tile, 12)
		_go_and_work(29, Vector2i(plant.get("x", 0), plant.get("y", 0)))
	elif skill_id in [1, 3, 4, 9, 30]:
		_go_and_work(-skill_id, Vector2i.ZERO)
	else:
		_go_and_work(skill_id, _skill_arg(skill_id))


## A negative skill opens the crafting window at that craft.
func _go_and_work(skill_id: int, arg: Vector2i) -> void:
	if skill_id < 0:
		_craft_ui.open(-skill_id)
		return
	_go_and(arg if skill_id == 29 and arg != Vector2i.ZERO else _work_place(skill_id, true), func() -> void: _on_context_skill(skill_id, arg))


## The nearest tile a skill is worked on, or our own if it has none.
func _work_place(skill: int, refining: bool) -> Vector2i:
	var best := cam_tile
	var best_d := 1 << 30
	var r := WORK_RANGE if skill in [5, 20, 21] else STATION_RANGE
	if skill in [1, 9, 30]:
		for gi in _ground_items.values():
			if skill != 9 and gi["obj_index"] == 155:
				var at := Vector2i(gi["x"], gi["y"])
				var gd := (at - cam_tile).length_squared()
				if gd > 0 and gd < best_d and gd <= r * r:
					best = at
					best_d = gd
	elif skill not in [5, 20, 21]:
		return cam_tile
	for dy in range(-r, r + 1):
		for dx in range(-r, r + 1):
			var t: Dictionary = _tiles.get("%d,%d" % [cam_tile.y + dy, cam_tile.x + dx], {})
			var st: int = int(GameData.get_object(int(t.get("obj", {}).get("index", 0))).get("obj_type", 0))
			var layers: Array = t.get("layers", [])
			var second: int = int(layers[1]) if layers.size() > 1 else 0
			var ok := false
			match skill:
				5: ok = st == 20 or second in TREE_GRHS
				21: ok = st == 32 or second == ROCK_GRH
				20: ok = layers.size() > 0 and int(layers[0]) == WATER_GRH
				9: ok = st == (50 if refining else 51)
				1, 30: ok = st in [21, 34, 52]
			var d := dx * dx + dy * dy
			if ok and d > 0 and d < best_d:
				best = cam_tile + Vector2i(dx, dy)
				best_d = d
	return best


## Walk up to a tile a few steps away, then do something. If there is no way to
## stand right next to it, do it from here.
func _go_and(place: Vector2i, then: Callable, reach := 0) -> void:
	# reach 0: stand next to it; more: within that many tiles; -1: on the spot itself.
	_approach.clear()
	_on_arrival = Callable()
	var beside := func(t: Vector2i) -> bool: return absi(t.x - place.x) + absi(t.y - place.y) == 1
	if reach < 0:
		beside = func(t: Vector2i) -> bool: return t == place
	elif reach > 0:
		beside = func(t: Vector2i) -> bool: return maxi(absi(t.x - place.x), absi(t.y - place.y)) <= reach
	elif _is_type(place, 51):       # an anvil is worked from its side if there is room
		for side in [Vector2i(-1, 0), Vector2i(1, 0)]:
			if cam_tile == place + side or _walkable(place + side):
				beside = func(t: Vector2i) -> bool: return t.y == place.y and absi(t.x - place.x) == 1
	if place == cam_tile or beside.call(cam_tile) or Network.state != Network.State.CONNECTED:
		then.call()
		return
	var came := {cam_tile: cam_tile}
	var queue: Array[Vector2i] = [cam_tile]
	while not queue.is_empty():
		var at: Vector2i = queue.pop_front()
		if beside.call(at):
			while at != cam_tile:
				_approach.push_front(at - came[at])
				at = came[at]
			_on_arrival = then
			return
		for step in [Vector2i(0, -1), Vector2i(1, 0), Vector2i(0, 1), Vector2i(-1, 0)]:
			var to: Vector2i = at + step
			if not came.has(to) and maxi(absi(to.x - cam_tile.x), absi(to.y - cam_tile.y)) <= APPROACH and _walkable(to) and _door_at(to).is_empty():
				came[to] = at
				queue.append(to)
	then.call()


func _on_context_skill(skill_id: int, tile: Vector2i) -> void:
	## Right-click skill use: send to server when online, or print to chat offline.
	if Network.state == Network.State.CONNECTED:
		Network.send_use_skill(skill_id, tile.x, tile.y)
	else:
		# Offline: show a message in chat (no local skill simulation yet)
		var msg := "Skill %d used at (%d,%d) [offline]" % [skill_id, tile.x, tile.y]
		if _chat_ui != null and _chat_ui.has_method("add_message"):
			_chat_ui.add_message(msg)
		else:
			print("[WorldMap] " + msg)


func _on_skill_progress(skill_id: int, duration_ms: int) -> void:
	## Server notified us of a skill progress update (start or cancel).
	_work_ui.start_progress(skill_id, duration_ms)


func _on_context_walk(tile: Vector2i) -> void:
	_go_and(tile, func() -> void: pass, -1)


func _on_context_examine(char_id: int) -> void:
	var c := _get_char(char_id)
	if c != null and _chat_ui != null:
		_chat_ui.add_message("%s. %s" % [_who(char_id), _about(char_id)])


func _on_context_trade(char_id: int) -> void:
	## Right-click trade: send a trade request to another player.
	if Network.state != Network.State.CONNECTED:
		if _chat_ui != null:
			_chat_ui.add_message("Trade requires an online connection.", 1)
		return
	Network.send_trade_request(char_id)


func _on_context_talk(char_id: int) -> void:
	## Right-click "Talk to" — sends quest talk request to server.
	if Network.state != Network.State.CONNECTED:
		if _chat_ui != null:
			_chat_ui.add_message("No quests available in offline mode.", 0)
		return
	Network.send_quest_talk(char_id)


func _on_net_quest_offer(mode: int, quest_id: int, npc_name: String, quest_name: String,
		desc: String, objectives: Array, rewards: Dictionary) -> void:
	## Server offers or requests turn-in — show the appropriate dialog.
	if mode == 1:
		# Turn-in mode
		_quest_dialog_ui.show_turnin(npc_name, quest_id, quest_name, rewards)
	else:
		# Offer mode
		_quest_dialog_ui.show_offer(npc_name, quest_id, quest_name, desc,
				objectives, rewards)


func _on_quest_dialog_accepted(quest_id: int) -> void:
	Network.send_quest_accept(quest_id)


func _on_quest_dialog_turnin(quest_id: int) -> void:
	Network.send_quest_turnin(quest_id)


func _on_net_quest_update(quest_id: int, progress: Dictionary) -> void:
	## Server pushed progress update — refresh the journal.
	var obj_str: String = progress.get("objectives_str", "")
	if _quest_ui != null:
		_quest_ui.update_quest(quest_id, progress.get("name", "Quest"), obj_str, false,
				progress.get("where", ""), progress)


func _on_net_quest_complete(quest_id: int, reward_gold: int, reward_xp: int) -> void:
	## Server signals quest is complete — update journal and show chat message.
	if _quest_ui != null:
		var entry: Dictionary = (_quest_ui._quests.get(quest_id, {}) as Dictionary)
		_quest_ui.update_quest(quest_id, entry.get("name", "Quest"), "", true)
	if _chat_ui != null:
		_chat_ui.add_message(
			"Quest complete! Reward: %d gold, %d XP." % [reward_gold, reward_xp], 0)


func _on_quest_indicators(indicators: Dictionary) -> void:
	## Server sent updated quest markers for NPCs on this map.
	_quest_indicators = indicators
	queue_redraw()


func _on_ground_item_add(id: int, obj_index: int, amount: int, x: int, y: int) -> void:
	if not _predicted_maps.is_empty():
		return
	if not _pending_respawn.is_empty():
		_pending_ground_items.append({"id": id, "obj_index": obj_index, "amount": amount, "x": x, "y": y})
		return
	_ground_items[id] = {"obj_index": obj_index, "amount": amount, "x": x, "y": y}
	queue_redraw()


func _on_ground_item_remove(id: int) -> void:
	_pending_ground_items = _pending_ground_items.filter(func(gi): return gi["id"] != id)
	_ground_items.erase(id)
	queue_redraw()


func _on_net_corpse(x: int, y: int, grh_index: int, body: int, head: int) -> void:
	_corpses.append({"grh_index": grh_index, "body": body, "head": head, "x": x, "y": y, "timer": CORPSE_DURATION})
	queue_redraw()


# ---------------------------------------------------------------------------
# Spell FX colors by effect_type
# ---------------------------------------------------------------------------
const _SPELL_COLORS: Dictionary = {
	"projectile": Color(0.35, 0.70, 1.00),   # cyan-blue bolt
	"aoe_burst":  Color(1.00, 0.45, 0.10),   # orange-red fire
	"nova":       Color(0.55, 0.92, 1.00),   # frost blue
	"chain":      Color(1.00, 0.95, 0.20),   # yellow lightning
	"status":     Color(0.75, 0.10, 0.95),   # bright purple
	"heal":       Color(0.20, 0.92, 0.38),   # green
	"drain":      Color(0.90, 0.20, 0.90),   # magenta-purple
	"push":       Color(0.92, 0.92, 1.00),   # near-white
	"shimmer":    Color(1.00, 0.80, 0.10),   # gold
	"summon":     Color(0.50, 0.20, 0.90),   # deep purple
	"portal":     Color(0.15, 0.90, 0.75),   # teal
	"warp":       Color(0.15, 0.90, 0.75),   # teal (alias for portal)
	"hit":        Color(1.00, 0.30, 0.10),   # red-orange
}

func _entity_world_pos(entity_id: int) -> Vector2:
	## Returns the center pixel position of a char/NPC by their ID.
	## Returns Vector2.ZERO if not found.
	if entity_id == -1 and _dummy_char != null and _dummy_char.active:
		return Vector2(_dummy_tile.x * TILE + 16, _dummy_tile.y * TILE + 16)
	if _chars.has(entity_id):
		var c: CharData = _chars[entity_id]
		return Vector2(c.tile_pos.x * TILE + 16, c.tile_pos.y * TILE + 16)
	if _map_npcs.has(entity_id):
		var c: CharData = _map_npcs[entity_id]
		return Vector2(c.tile_pos.x * TILE + 16, c.tile_pos.y * TILE + 16)
	return Vector2.ZERO


func _spell_color(spell_id: int) -> Color:
	var sp: Dictionary = GameData.get_spell(spell_id)
	var et: String = sp.get("effect_type", "hit")
	return _SPELL_COLORS.get(et, Color(0.5, 0.5, 1.0))


func _on_spell_cast_fx(caster_id: int, spell_id: int, target_id: int, tx: int, ty: int) -> void:
	var sp: Dictionary = GameData.get_spell(spell_id)
	var et: String     = sp.get("effect_type", "hit")
	var col: Color     = _SPELL_COLORS.get(et, Color(0.5, 0.5, 1.0))
	var from_pos: Vector2 = _entity_world_pos(caster_id)
	var aoe_r: float = float(sp.get("aoe_radius", 3)) * TILE + 32.0

	match et:
		"projectile", "hit":
			var to_pos: Vector2
			if target_id >= 10001 or _chars.has(target_id) or target_id == -1:
				to_pos = _entity_world_pos(target_id)
			else:
				to_pos = Vector2(tx * TILE + 16, ty * TILE + 16)
			if from_pos != Vector2.ZERO and to_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "proj", "from": from_pos, "to": to_pos,
					"timer": 0.35, "max_timer": 0.35, "color": col
				})
		"drain":
			var to_pos: Vector2 = _entity_world_pos(target_id)
			if from_pos != Vector2.ZERO and to_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "drain_fx", "from": to_pos, "to": from_pos,
					"timer": 0.65, "max_timer": 0.65, "color": col
				})
		"aoe_burst":
			var center := Vector2(tx * TILE + 16, ty * TILE + 16)
			_spell_effects.append({
				"type": "aoe_burst", "center": center,
				"timer": 0.65, "max_timer": 0.65,
				"max_r": aoe_r, "color": col
			})
		"nova":
			if from_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "nova", "center": from_pos,
					"timer": 0.70, "max_timer": 0.70,
					"max_r": aoe_r, "color": col
				})
		"status":
			var tgt_pos: Vector2 = _entity_world_pos(target_id)
			if tgt_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "status_fx", "center": tgt_pos,
					"timer": 1.40, "max_timer": 1.40, "color": col
				})
		"heal":
			var tgt_pos: Vector2 = _entity_world_pos(
				target_id if target_id != -1 else caster_id)
			if tgt_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "heal_fx", "center": tgt_pos,
					"timer": 0.90, "max_timer": 0.90, "color": col
				})
		"push":
			var tgt_pos: Vector2 = _entity_world_pos(target_id)
			if tgt_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "push_fx", "center": tgt_pos,
					"timer": 0.50, "max_timer": 0.50, "color": col
				})
		"shimmer":
			var tgt_pos: Vector2 = _entity_world_pos(
				target_id if target_id != -1 else caster_id)
			if tgt_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "shimmer_fx", "center": tgt_pos,
					"timer": 0.85, "max_timer": 0.85, "color": col
				})
		"summon":
			var center := Vector2(tx * TILE + 16, ty * TILE + 16)
			_spell_effects.append({
				"type": "summon_fx", "center": center,
				"timer": 1.20, "max_timer": 1.20, "color": col
			})
		"portal", "warp":
			var center := Vector2(tx * TILE + 16, ty * TILE + 16)
			if tx == 0 and ty == 0 and from_pos != Vector2.ZERO:
				center = from_pos
			_spell_effects.append({
				"type": "portal_fx", "center": center,
				"timer": 1.80, "max_timer": 1.80, "color": col,
				"target_r": 80.0
			})
		"chain":
			# Chain effects are handled separately in _on_spell_chain_fx
			# Just spawn a quick proj from caster to first target
			var to_pos: Vector2 = _entity_world_pos(target_id)
			if from_pos != Vector2.ZERO and to_pos != Vector2.ZERO:
				_spell_effects.append({
					"type": "proj", "from": from_pos, "to": to_pos,
					"timer": 0.25, "max_timer": 0.25, "color": col
				})


func _on_spell_hit_fx(target_id: int, spell_id: int, damage: int, heal: int, mana_drain: int) -> void:
	# Update target's HP bar client-side so it reflects spell damage
	if damage > 0 and target_id != -1:
		if target_id == Network.local_char_id:
			var p := _chars.get(_player_idx, null) as CharData
			if p != null:
				p.hp = maxi(0, p.hp - damage)
		else:
			var pc := _chars.get(target_id, null) as CharData
			if pc != null:
				pc.hp = maxi(0, pc.hp - damage)
	if heal > 0 and target_id != -1:
		if target_id == Network.local_char_id:
			var p := _chars.get(_player_idx, null) as CharData
			if p != null:
				p.hp = mini(p.max_hp, p.hp + heal)

	var tgt_pos: Vector2 = _entity_world_pos(target_id)
	if tgt_pos == Vector2.ZERO and target_id != -1:
		return
	if tgt_pos == Vector2.ZERO:
		tgt_pos = Vector2(cam_tile.x * TILE + 16.0, cam_tile.y * TILE + 16.0)

	var col: Color = _spell_color(spell_id)
	# Impact flash
	_spell_effects.append({
		"type": "hit_flash", "center": tgt_pos,
		"timer": 0.22, "max_timer": 0.22,
		"flash_size": 22.0 + minf(float(damage) / 5.0, 18.0),
		"color": col
	})

	# Damage/heal number floaters
	var jitter_x := randf_range(-10.0, 10.0)
	if damage > 0:
		_world_floaters.append({"text": "-%d" % damage,
			"wx": tgt_pos.x + jitter_x, "wy": tgt_pos.y - 14.0,
			"alpha": 1.0, "timer": 1.1, "color": Color(1.0, 0.30, 0.12)})
	if heal > 0:
		_world_floaters.append({"text": "+%d" % heal,
			"wx": tgt_pos.x + jitter_x, "wy": tgt_pos.y - 14.0,
			"alpha": 1.0, "timer": 1.1, "color": Color(0.22, 0.96, 0.42)})
	if mana_drain > 0:
		_world_floaters.append({"text": "-%dMP" % mana_drain,
			"wx": tgt_pos.x + jitter_x, "wy": tgt_pos.y - 26.0,
			"alpha": 1.0, "timer": 1.1, "color": Color(0.60, 0.20, 0.98)})


func _on_spell_chain_fx(_spell_id: int, target_ids: Array) -> void:
	if target_ids.size() < 1:
		return
	var col: Color = _SPELL_COLORS.get("chain", Color(1, 0.95, 0.2))
	# Collect positions
	var points: Array = []
	for tid in target_ids:
		var p: Vector2 = _entity_world_pos(tid)
		if p != Vector2.ZERO:
			points.append(p)
	if points.size() >= 2:
		_spell_effects.append({
			"type": "chain", "points": points,
			"timer": 0.50, "max_timer": 0.50, "color": col
		})
	# Flash on each target
	for p in points:
		_spell_effects.append({
			"type": "hit_flash", "center": p,
			"timer": 0.20, "max_timer": 0.20,
			"flash_size": 18.0, "color": col
		})


func _on_net_projectile(caster_id: int, target_id: int, proj_type: int) -> void:
	## Renders an incoming projectile from another player (or an NPC with ranged attacks).
	## proj_type: 0 = arrow (warm gold), 1 = crossbow bolt (steel blue)
	var from_pos: Vector2 = _entity_world_pos(caster_id)
	var to_pos: Vector2   = _entity_world_pos(target_id)
	if from_pos == Vector2.ZERO or to_pos == Vector2.ZERO:
		return
	var dist: float = from_pos.distance_to(to_pos)
	var flight_time: float = clampf(dist / (12.0 * TILE), 0.15, 0.9)
	var proj_col: Color
	match proj_type:
		1:    proj_col = Color(0.7, 0.75, 0.85)   # crossbow bolt: steel blue
		_:    proj_col = Color(0.85, 0.72, 0.30)  # arrow: warm gold
	_spell_effects.append({
		"type": "proj", "from": from_pos, "to": to_pos,
		"color": proj_col, "timer": flight_time, "max_timer": flight_time
	})


func _do_cast_spell(spell_id: int, target_id: int, tx: int, ty: int) -> void:
	## Forward spell cast to the server and apply optimistic client-side cooldown.
	Network.send_cast_spell(spell_id, target_id, tx, ty)
	# Apply cooldown immediately so the hotbar dims and further key presses are
	# blocked until the cooldown expires. The server will reject a duplicate cast
	# anyway, but this prevents the UI from appearing "ready" while waiting.
	var sp: Dictionary = GameData.get_spell(spell_id)
	var cd: float = sp.get("cooldown", 1.0)
	PlayerState.set_spell_cooldown(spell_id, cd)
	PlayerState.spell_cast_started.emit(spell_id)


func _on_aoe_aim_requested(spell_id: int) -> void:
	## Hotbar GROUND_AOE spell pressed — left/right-click ground to fire.
	_aoe_aim_spell = spell_id
	var sp := GameData.get_spell(spell_id)
	var sname: String = sp.get("name", "Spell")
	if _hud_ui != null:
		(_hud_ui as HudUI).show_aim_mode("◎  CLICK GROUND: " + sname)
	if _spell_hotbar_ui != null and _spell_hotbar_ui.has_method("show_aim_mode"):
		_spell_hotbar_ui.show_aim_mode(sname, "ground")


func _on_single_aim_requested(spell_id: int) -> void:
	## Hotbar SINGLE_ENEMY/ALLY spell pressed — left-click an NPC to fire.
	_pending_cast_spell = spell_id
	var sp := GameData.get_spell(spell_id)
	var sname: String = sp.get("name", "Spell")
	if _hud_ui != null:
		(_hud_ui as HudUI).show_aim_mode("✦  CLICK TARGET: " + sname)
	if _spell_hotbar_ui != null and _spell_hotbar_ui.has_method("show_aim_mode"):
		_spell_hotbar_ui.show_aim_mode(sname, "target")


func _on_context_spell_cast(spell_id: int, target_id: int) -> void:
	## Right-click context menu: cast SINGLE_ENEMY spell on a specific NPC.
	_do_cast_spell(spell_id, target_id, 0, 0)


func _on_spell_cast_requested(spell_id: int, target_id: int, tx: int, ty: int) -> void:
	## Forwarded from SpellHotbarUI for SELF / SELF_AOE spells.
	_do_cast_spell(spell_id, target_id, tx, ty)


func _on_spell_shop(spells: Array) -> void:
	## Received spell shop list from server (via Arcane Vendor interaction).
	if _spell_hotbar_ui != null and _spell_hotbar_ui.has_method("open_spell_shop"):
		_spell_hotbar_ui.open_spell_shop(_last_shop_npc_id, spells)


func _on_net_title_update(instance_id: int, title: String) -> void:
	## Server assigned a title to a character — update their CharData name display.
	## instance_id matches the peer_id (players) or NPC instance_id used in _chars.
	instance_id = _char_key(instance_id)
	if _chars.has(instance_id):
		var c: CharData = _chars[instance_id]
		if title.is_empty():
			var _old_prefix: String = _get_title_prefix(c.char_name)
			if not _old_prefix.is_empty():
				c.char_name = c.char_name.substr(_old_prefix.length())
		else:
			# Strip any existing title prefix then prepend new one
			var bare: String = _get_title_prefix(c.char_name)
			if bare.is_empty():
				c.char_name = "[" + title + "] " + c.char_name
			else:
				c.char_name = "[" + title + "] " + c.char_name.substr(bare.length())
		queue_redraw()


func _get_title_prefix(name: String) -> String:
	## Returns the "[Title] " prefix portion of a name, or "" if none.
	if name.begins_with("["):
		var end: int = name.find("] ")
		if end >= 0:
			return name.substr(0, end + 2)
	return ""


func _on_net_rare_drop(item_name: String, rarity: int, x: int, y: int) -> void:
	## Server notified us of a rare item drop — show colored chat + floating world text.
	var rarity_colors: Array = [
		Color.WHITE,
		Color(0.12, 0.85, 0.12),   # Uncommon — green
		Color(0.2,  0.5,  1.0),    # Rare — blue
		Color(1.0,  0.5,  0.0),    # Legendary — orange
	]
	var rarity_labels: Array = ["", "[Uncommon]", "[Rare]", "[LEGENDARY]"]
	var r: int = clampi(rarity, 0, 3)
	var col: Color = rarity_colors[r]
	var msg: String = "%s %s" % [rarity_labels[r], item_name]
	# Chat notification
	if _chat_ui != null and _chat_ui.has_method("add_message_colored"):
		_chat_ui.add_message_colored(msg + " dropped!", col)
	# Floating world text at the drop position
	_spawn_rare_floater(x, y, msg, col, 10 + r * 4)


func _spawn_rare_floater(tile_x: int, tile_y: int, text: String, col: Color, font_size: int = 14) -> void:
	## Spawns a floating text at a world tile position (for rare drops, events, etc.)
	var wx: float = float(tile_x * TILE + TILE / 2)
	var wy: float = float(tile_y * TILE - 8)
	_world_floaters.append({
		"text":  text,
		"wx":    wx,
		"wy":    wy,
		"alpha": 1.0,
		"color": col,
		"timer": 2.5,
		"font_size": font_size,
	})


func _on_enchant_requested(slot: int, item_name: String, enchant_level: int) -> void:
	if _enchanting_ui != null:
		_enchanting_ui.open(slot, item_name, enchant_level)


# ---------------------------------------------------------------------------
# Day / night lighting
# ---------------------------------------------------------------------------

func _on_net_time_of_day(hour: float) -> void:
	_time_of_day = hour


func _update_lighting() -> void:
	if _night_overlay == null:
		return

	# --- Compute darkness 0.0 (full day) to 1.0 (full night) ---
	# Day:   06:00–19:00  → 0.0
	# Dusk:  19:00–21:00  → 0.0→1.0
	# Night: 21:00–05:00  → 1.0
	# Dawn:  05:00–06:00  → 1.0→0.0
	var darkness: float = 0.0
	var t: float = _time_of_day
	if t >= 6.0 and t < 19.0:
		darkness = 0.0
	elif t >= 19.0 and t < 21.0:
		darkness = (t - 19.0) / 2.0          # dusk ramp 0→1
	elif t >= 21.0 or t < 5.0:
		darkness = 1.0
	elif t >= 5.0 and t < 6.0:
		darkness = 1.0 - (t - 5.0)           # dawn ramp 1→0

	# Night overlay: transparent at day, dark navy at full night.
	# Sits on layer 5 so it covers the world (0) but never touches HUD (10+).
	var night_ov := Color(0.0, 0.0, 0.13, 0.75)
	_night_overlay.color = Color(0.0, 0.0, 0.0, 0.0).lerp(night_ov, darkness)

	# Propagate darkness to minimap
	if _minimap != null and _minimap.has_method("set_darkness"):
		_minimap.set_darkness(darkness)

	# Player light — only visible when it's meaningfully dark
	if _player_light != null:
		var is_dark: bool = darkness > 0.15
		_player_light.visible = is_dark
		if is_dark:
			# Position at player's world-pixel centre
			var px: int = int(_cam_pixel.x)
			var py: int = int(_cam_pixel.y)
			_player_light.position = Vector2(float(px), float(py))

			# Radius from Night Sight stat (stored in PlayerState, updated on stat sync)
			var night_sight: int = PlayerState.stats.get("night_sight", 0)
			# base 3 tiles + 1 tile per night_sight point; scale drives radius
			var radius_tiles: float = 3.0 + float(night_sight)
			# texture is 256px wide; scale so it covers radius_tiles * TILE pixels
			_player_light.texture_scale = (radius_tiles * float(TILE)) / 128.0

			# Light dims as darkness deepens (full dark = full energy)
			_player_light.energy = lerpf(0.0, 1.8, darkness)


static func _make_light_texture(size: int) -> ImageTexture:
	## Generates a radial white→transparent gradient texture for PointLight2D.
	var img := Image.create(size, size, false, Image.FORMAT_RGBA8)
	var centre := Vector2(size * 0.5, size * 0.5)
	var r: float = size * 0.5
	for y in size:
		for x in size:
			var d: float = Vector2(x, y).distance_to(centre)
			var alpha: float = clampf(1.0 - (d / r), 0.0, 1.0)
			# Soften with a power curve so the edge fades smoothly
			alpha = pow(alpha, 1.8)
			img.set_pixel(x, y, Color(1.0, 1.0, 1.0, alpha))
	return ImageTexture.create_from_image(img)
