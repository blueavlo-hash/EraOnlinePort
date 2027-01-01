class_name HudUI
extends CanvasLayer
## Era Online - HUD UI (Unified Overhaul)
## Bottom bar: XP strip → stat bars (left), 10-slot action hotbar (centre), info (right).
## Unified hotbar handles melee abilities, magic spells, and ranged abilities on keys 1-0.

signal slot_activated(slot_idx: int)    ## Fired when a hotbar slot key is pressed or clicked.

# ---------------------------------------------------------------------------
# Palette
# ---------------------------------------------------------------------------
const C_PANEL_BG    := Color(0.18, 0.12, 0.05, 1.00)
const C_PANEL_EDGE  := Color(0.95, 0.75, 0.20, 1.00)
const C_SECTION_BG  := Color(0.24, 0.17, 0.07, 1.00)
const C_SECTION_EDG := Color(0.70, 0.52, 0.16, 1.00)
const C_GOLD        := Color(0.88, 0.68, 0.18, 1.00)
const C_GOLD_DIM    := Color(0.60, 0.45, 0.12, 1.00)
const C_TEXT        := Color(0.92, 0.86, 0.70, 1.00)
const C_TEXT_DIM    := Color(0.50, 0.44, 0.30, 1.00)

const C_HP_FILL  := Color(0.82, 0.14, 0.10, 1.00); const C_HP_SHINE  := Color(1.00, 0.45, 0.40, 0.22); const C_HP_BG  := Color(0.22, 0.04, 0.03, 1.00)
const C_MP_FILL  := Color(0.16, 0.32, 0.85, 1.00); const C_MP_SHINE  := Color(0.50, 0.65, 1.00, 0.22); const C_MP_BG  := Color(0.04, 0.07, 0.22, 1.00)
const C_STA_FILL := Color(0.18, 0.70, 0.22, 1.00); const C_STA_SHINE := Color(0.55, 1.00, 0.60, 0.22); const C_STA_BG := Color(0.03, 0.16, 0.04, 1.00)
const C_HNG_FILL := Color(0.85, 0.46, 0.10, 1.00); const C_HNG_BG   := Color(0.20, 0.09, 0.02, 1.00)
const C_THR_FILL := Color(0.14, 0.60, 0.92, 1.00); const C_THR_BG   := Color(0.02, 0.08, 0.20, 1.00)
const C_XP_FILL  := Color(0.62, 0.28, 0.82, 1.00); const C_XP_BG    := Color(0.12, 0.04, 0.18, 1.00)
const C_CD_FILL  := Color(0.06, 0.06, 0.06, 0.88)

## Hotbar slot border colours by content type
const C_SLOT_EMPTY    := Color(0.22, 0.16, 0.07, 1.00)
const C_SLOT_ABILITY  := Color(0.90, 0.55, 0.12, 1.00)   # orange-gold: melee/physical
const C_SLOT_SPELL    := Color(0.28, 0.45, 1.00, 1.00)   # blue: magic
const C_SLOT_RANGED   := Color(0.25, 0.72, 0.28, 1.00)   # green: ranged
const C_SLOT_ITEM     := Color(0.75, 0.72, 0.22, 1.00)   # yellow: item
const C_SLOT_BG_FULL  := Color(0.14, 0.10, 0.04, 1.00)   # slot bg when filled
const C_SLOT_BG_EMPTY := Color(0.09, 0.06, 0.02, 1.00)   # slot bg when empty
const C_SLOT_CD_BG    := Color(0.06, 0.06, 0.06, 0.70)   # cooldown overlay

## Aim mode
const C_AIM_TEXT  := Color(1.00, 0.82, 0.22, 1.00)
const C_AIM_BG    := Color(0.08, 0.06, 0.02, 0.90)

# ---------------------------------------------------------------------------
# Layout
# ---------------------------------------------------------------------------
const VW        := 1280.0
const VH        := 720.0
const HUD_H     := 82
const XP_H      := 5
const INNER_Y   := XP_H + 1

const BAR_LBL_W := 32; const BAR_W := 188; const BAR_H := 18; const BAR_GAP := 22
const LEFT_W    := 240

const SLOT_W    := 48; const SLOT_H := 62; const SLOT_GAP := 3
const SLOT_COUNT := 10

const MINI_W := 134; const MINI_H := 13
const RIGHT_W := 200

# ---------------------------------------------------------------------------
# State
# ---------------------------------------------------------------------------
var _hp_fill: ColorRect;  var _hp_label: Label
var _mp_fill: ColorRect;  var _mp_label: Label
var _sta_fill: ColorRect; var _sta_label: Label
var _xp_fill: ColorRect;  var _xp_label: Label

var _gold_label:   Label
var _level_label:  Label
var _hunger_fill:  ColorRect; var _hunger_label: Label; var _hunger_lbl_left: Label
var _thirst_fill:  ColorRect; var _thirst_label: Label; var _thirst_lbl_left: Label

## Per-slot display nodes
var _slot_panels:    Array[Panel]     = []
var _slot_name_lbls: Array[Label]     = []
var _slot_pics:      Array[TextureRect] = []
var _slot_cost_lbls: Array[Label]     = []
var _slot_cd_overs:  Array[ColorRect] = []
var _slot_cd_lbls:   Array[Label]     = []

## Aim mode label (shown above hotbar during spell targeting)
var _aim_label: Label = null

## Combat bar (shown when in combat)
var _combat_bar:      Panel     = null
var _combat_tgt_lbl:  Label     = null
var _swing_bg:        ColorRect = null
var _swing_fill:      ColorRect = null
var _swing_lbl:       Label     = null
var _status_icons:    Array[ColorRect] = []  # [bleed, stun, root, mdrain]
var _in_combat:       bool  = false
var _swing_cd_rem_ms: float = 0.0
var _swing_cd_tot_ms: float = 4000.0  # default, updated from server

const C_SWING_FILL  := Color(0.88, 0.55, 0.10, 1.00)
const C_SWING_RDY   := Color(0.20, 0.82, 0.22, 1.00)
const C_SWING_BG    := Color(0.10, 0.07, 0.02, 1.00)
const C_COMBAT_LBL  := Color(0.95, 0.30, 0.20, 1.00)

const FX_COLORS := [
	Color(0.85, 0.15, 0.10, 1.00),  # bleed  — red
	Color(0.90, 0.80, 0.10, 1.00),  # stun   — yellow
	Color(0.20, 0.55, 0.90, 1.00),  # root   — blue
	Color(0.55, 0.10, 0.85, 1.00),  # mdrain — purple
	Color(0.90, 0.62, 0.10, 1.00),  # drunk  — amber
	Color(0.25, 0.60, 0.12, 1.00),  # poison — green
	Color(0.60, 0.05, 0.25, 1.00),  # mortal — dark red
	Color(0.35, 0.38, 0.45, 1.00),  # hidden — grey
	Color(0.80, 0.52, 0.18, 1.00),  # fed    — brown
	Color(0.20, 0.62, 0.55, 1.00),  # elixir — teal
]
const FX_NAMES := ["BLEED", "STUN", "ROOT", "MANA", "DRUNK", "POISON", "WOUND", "HIDDEN", "FED", "ELIXIR"]

## Floating damage numbers
var _dmg_labels: Array[Node] = []

## Karma display
var _karma_label: Label = null

## Carry indicator (shown when carrying or being carried)
var _carry_label: Label = null

## Tooltip
var _tooltip: Panel        = null
var _tooltip_timer: float  = 0.0
var _tooltip_slot: int     = -1
const TOOLTIP_DELAY := 0.55


# ---------------------------------------------------------------------------
# Lifecycle
# ---------------------------------------------------------------------------

func _ready() -> void:
	layer = 10
	_build_hud()
	_build_combat_bar()
	PlayerState.stats_changed.connect(_refresh_bars)
	PlayerState.vitals_changed.connect(_refresh_vitals)
	PlayerState.unified_hotbar_changed.connect(_refresh_all_slots)
	PlayerState.spellbook_changed.connect(_refresh_all_slots)
	PlayerState.inventory_changed.connect(_refresh_all_slots)
	CombatSystem.damage_dealt.connect(_on_damage_dealt)
	CombatSystem.target_died.connect(_on_target_died)
	Network.on_combat_state.connect(_on_combat_state)
	Network.on_swing_ready.connect(_on_swing_ready)
	Network.on_flee_result.connect(_on_flee_result)
	Network.on_status_applied.connect(_on_status_applied_hud)
	Network.on_status_removed.connect(_on_status_removed_hud)
	Network.on_karma_update.connect(_on_karma_update)
	Network.on_carry_state.connect(_on_carry_state)
	_refresh_bars()
	_refresh_vitals()
	_refresh_all_slots()
	set_process(true)


func _process(delta: float) -> void:
	_update_cooldowns()
	_tick_damage_labels(delta)
	_tick_tooltip(delta)
	_tick_swing_bar(delta)


# ---------------------------------------------------------------------------
# Key input — 1-9 = slots 0-8, 0 = slot 9
# ---------------------------------------------------------------------------

func _unhandled_key_input(event: InputEvent) -> void:
	if not event is InputEventKey or not (event as InputEventKey).pressed or (event as InputEventKey).echo:
		return
	var kc: int = (event as InputEventKey).physical_keycode
	var slot: int = -1
	match kc:
		KEY_1: slot = 0
		KEY_2: slot = 1
		KEY_3: slot = 2
		KEY_4: slot = 3
		KEY_5: slot = 4
		KEY_6: slot = 5
		KEY_7: slot = 6
		KEY_8: slot = 7
		KEY_9: slot = 8
		KEY_0: slot = 9
	if slot >= 0:
		_activate_slot(slot)


func _activate_slot(idx: int) -> void:
	slot_activated.emit(idx)


# ---------------------------------------------------------------------------
# Build
# ---------------------------------------------------------------------------

func _build_hud() -> void:
	var hud := Panel.new()
	hud.size     = Vector2(VW, HUD_H)
	hud.position = Vector2(0, VH - HUD_H)
	hud.add_theme_stylebox_override("panel", _box(C_PANEL_BG, C_PANEL_EDGE, 3, 0))
	add_child(hud)

	# XP bar
	var xp_bg := ColorRect.new(); xp_bg.color = C_XP_BG
	xp_bg.size = Vector2(VW, XP_H); xp_bg.position = Vector2(0, 0)
	hud.add_child(xp_bg)
	_xp_fill = ColorRect.new(); _xp_fill.color = C_XP_FILL
	_xp_fill.size = Vector2(0, XP_H); _xp_fill.position = Vector2(0, 0)
	hud.add_child(_xp_fill)
	_xp_label = Label.new(); _xp_label.text = "XP: 0 / 300"
	_xp_label.add_theme_font_size_override("font_size", 12)
	_xp_label.add_theme_color_override("font_color", Color(0.90, 0.80, 1.0, 1.0))
	_xp_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_xp_label.add_theme_color_override("font_outline_color", Color.BLACK)
	_xp_label.add_theme_constant_override("outline_size", 3)
	_xp_label.size = Vector2(240, 16); _xp_label.position = Vector2(VW - 248, -20)
	hud.add_child(_xp_label)
	var sep := ColorRect.new(); sep.color = Color(C_PANEL_EDGE.r, C_PANEL_EDGE.g, C_PANEL_EDGE.b, 0.40)
	sep.size = Vector2(VW, 1); sep.position = Vector2(0, XP_H)
	hud.add_child(sep)

	var sy := INNER_Y + 3
	var sh := HUD_H - sy - 3

	# Left: vitals
	var left := _section(hud, 8, sy, LEFT_W, sh)
	_build_stat_bar(left, 6, 6,                "HP",  C_HP_FILL,  C_HP_SHINE,  C_HP_BG)
	_build_stat_bar(left, 6, 6 + BAR_GAP,     "MP",  C_MP_FILL,  C_MP_SHINE,  C_MP_BG)
	_build_stat_bar(left, 6, 6 + BAR_GAP * 2, "STA", C_STA_FILL, C_STA_SHINE, C_STA_BG)

	# Centre: unified hotbar
	var total_bar_w := SLOT_COUNT * SLOT_W + (SLOT_COUNT - 1) * SLOT_GAP
	var hb_x0       := int((VW - total_bar_w) / 2.0)
	var hb_y        := INNER_Y + int((HUD_H - INNER_Y - SLOT_H) / 2.0)
	_build_hotbar(hud, hb_x0, hb_y)

	# Aim mode label above hotbar (hidden by default)
	_aim_label = Label.new()
	_aim_label.text = ""
	_aim_label.visible = false
	_aim_label.add_theme_color_override("font_color", C_AIM_TEXT)
	_aim_label.add_theme_font_size_override("font_size", 12)
	_aim_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_aim_label.size     = Vector2(total_bar_w, 18)
	_aim_label.position = Vector2(hb_x0, VH - HUD_H - 22)
	add_child(_aim_label)

	# Right: level / gold / vitals
	var rx    := int(VW) - RIGHT_W - 8
	var right := _section(hud, rx, sy, RIGHT_W, sh)

	_level_label = Label.new(); _level_label.text = "Level  1"
	_level_label.add_theme_font_size_override("font_size", 14)
	_level_label.add_theme_color_override("font_color", C_GOLD)
	_level_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_level_label.size = Vector2(RIGHT_W - 12, 18); _level_label.position = Vector2(6, 0)
	right.add_child(_level_label)

	_gold_label = Label.new(); _gold_label.text = "Gold:  500"
	_gold_label.add_theme_font_size_override("font_size", 11)
	_gold_label.add_theme_color_override("font_color", C_GOLD_DIM)
	_gold_label.size = Vector2(90, 14); _gold_label.position = Vector2(8, 19)
	right.add_child(_gold_label)

	var div := ColorRect.new(); div.color = C_SECTION_EDG
	div.size = Vector2(RIGHT_W - 20, 1); div.position = Vector2(10, 37)
	right.add_child(div)

	_build_vital_bar(right, 6, 40,  "Food",  C_HNG_FILL, C_HNG_BG)
	_build_vital_bar(right, 6, 54,  "Water", C_THR_FILL, C_THR_BG)

	# Tooltip panel (hidden until hover)
	_tooltip = Panel.new()
	_tooltip.add_theme_stylebox_override("panel", _box(Color(0.08, 0.06, 0.03, 0.97), C_PANEL_EDGE, 1, 4))
	_tooltip.visible = false
	_tooltip.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_tooltip)

	# Karma, on the same line as the gold
	_karma_label = Label.new()
	_karma_label.text = "Neutral (0)"
	_karma_label.add_theme_font_size_override("font_size", 10)
	_karma_label.add_theme_color_override("font_color", C_TEXT_DIM)
	_karma_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	_karma_label.size     = Vector2(110, 14)
	_karma_label.position = Vector2(RIGHT_W - 118, 20)
	_karma_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	right.add_child(_karma_label)

	# Carry indicator — above HUD, centred
	_carry_label = Label.new()
	_carry_label.text = ""
	_carry_label.visible = false
	_carry_label.add_theme_font_size_override("font_size", 13)
	_carry_label.add_theme_color_override("font_color", Color(1.0, 0.85, 0.20, 1.0))
	_carry_label.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_carry_label.size     = Vector2(400, 20)
	_carry_label.position = Vector2(VW / 2.0 - 200, VH - HUD_H - 24)
	_carry_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	add_child(_carry_label)


func _build_hotbar(parent: Control, x0: int, y0: int) -> void:
	for i in SLOT_COUNT:
		var sx := x0 + i * (SLOT_W + SLOT_GAP)
		var slot := Panel.new()
		slot.size     = Vector2(SLOT_W, SLOT_H)
		slot.position = Vector2(sx, y0)
		slot.mouse_filter = Control.MOUSE_FILTER_STOP
		slot.add_theme_stylebox_override("panel", _box(C_SLOT_BG_EMPTY, C_SLOT_EMPTY, 1, 3))
		parent.add_child(slot)
		_slot_panels.append(slot)

		# Key number (top-left)
		var kn := Label.new()
		kn.text = str((i + 1) % 10)  # 1-9 then 0
		kn.add_theme_font_size_override("font_size", 9)
		kn.add_theme_color_override("font_color", C_GOLD_DIM)
		kn.size = Vector2(16, 12); kn.position = Vector2(2, 2)
		kn.mouse_filter = Control.MOUSE_FILTER_IGNORE
		slot.add_child(kn)

		# Name label (center)
		var nl := Label.new(); nl.text = "—"
		nl.add_theme_font_size_override("font_size", 10)
		nl.add_theme_color_override("font_color", C_TEXT_DIM)
		nl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		nl.clip_text = true
		nl.size = Vector2(SLOT_W - 2, SLOT_H - 24); nl.position = Vector2(1, 14)
		nl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		slot.add_child(nl)
		_slot_name_lbls.append(nl)

		# Cost label (bottom)
		var cl := Label.new(); cl.text = ""
		cl.add_theme_font_size_override("font_size", 9)
		cl.add_theme_color_override("font_color", C_MP_FILL)
		cl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		cl.size = Vector2(SLOT_W - 2, 12); cl.position = Vector2(1, SLOT_H - 13)
		cl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		slot.add_child(cl)
		_slot_cost_lbls.append(cl)

		# Cooldown overlay
		var cd_over := ColorRect.new()
		cd_over.color = C_SLOT_CD_BG
		cd_over.size  = Vector2(SLOT_W, 0); cd_over.position = Vector2(0, 0)
		cd_over.mouse_filter = Control.MOUSE_FILTER_IGNORE
		slot.add_child(cd_over)
		_slot_cd_overs.append(cd_over)

		# Cooldown label
		var cd_lbl := Label.new(); cd_lbl.text = ""
		cd_lbl.add_theme_font_size_override("font_size", 11)
		cd_lbl.add_theme_color_override("font_color", Color.WHITE)
		cd_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		cd_lbl.vertical_alignment   = VERTICAL_ALIGNMENT_CENTER
		cd_lbl.size = Vector2(SLOT_W, SLOT_H); cd_lbl.position = Vector2(0, 0)
		cd_lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		slot.add_child(cd_lbl)
		_slot_cd_lbls.append(cd_lbl)

		# Things can be dragged here from the bag.
		var pic := UIKit.icon(0, 0)
		pic.position = Vector2(8, 10)
		pic.size = Vector2(SLOT_W - 16, SLOT_H - 20)
		slot.add_child(pic)
		_slot_pics.append(pic)
		slot.set_drag_forwarding(Callable(), func(_at: Vector2, d: Variant) -> bool:
			return d is Dictionary and d.has("bag_slot") and (PlayerState.place_of(d["obj"]) != "" or PlayerState.use_word(d["obj"]) != ""),
			func(_at: Vector2, d: Variant) -> void: PlayerState.set_unified_hotbar_slot(i, "item", d["obj"]))

		# Click handler
		slot.gui_input.connect(_on_slot_input.bind(i))


func _section(parent: Control, x: int, y: int, w: int, h: int) -> Panel:
	var p := Panel.new()
	p.position = Vector2(x, y); p.size = Vector2(w, h)
	p.add_theme_stylebox_override("panel", _box(C_SECTION_BG, C_SECTION_EDG, 1, 3))
	parent.add_child(p)
	return p


func _build_stat_bar(parent: Control, x: int, y: int, lbl_text: String,
		fill_c: Color, shine_c: Color, bg_c: Color) -> void:
	var lbl := Label.new(); lbl.text = lbl_text
	lbl.add_theme_font_size_override("font_size", 10)
	lbl.add_theme_color_override("font_color", C_TEXT_DIM)
	lbl.size = Vector2(BAR_LBL_W, BAR_H); lbl.position = Vector2(x, y)
	lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	parent.add_child(lbl)
	var bx := x + BAR_LBL_W
	var bg_r := ColorRect.new(); bg_r.color = bg_c; bg_r.size = Vector2(BAR_W, BAR_H); bg_r.position = Vector2(bx, y); parent.add_child(bg_r)
	var fi_r := ColorRect.new(); fi_r.color = fill_c; fi_r.size = Vector2(BAR_W, BAR_H); fi_r.position = Vector2(bx, y); parent.add_child(fi_r)
	var sh_r := ColorRect.new(); sh_r.color = shine_c; sh_r.size = Vector2(BAR_W, int(BAR_H * 0.45)); sh_r.position = Vector2(bx, y); parent.add_child(sh_r)
	var bd := Panel.new(); bd.size = Vector2(BAR_W, BAR_H); bd.position = Vector2(bx, y)
	bd.add_theme_stylebox_override("panel", _box(Color(0,0,0,0), C_SECTION_EDG, 1, 2)); parent.add_child(bd)
	var vl := Label.new(); vl.text = "0 / 0"; vl.add_theme_font_size_override("font_size", 10)
	vl.add_theme_color_override("font_color", Color(1, 1, 1, 0.92))
	vl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER; vl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	vl.size = Vector2(BAR_W, BAR_H); vl.position = Vector2(bx, y - 2); parent.add_child(vl)
	match lbl_text:
		"HP":  _hp_fill  = fi_r; _hp_label  = vl
		"MP":  _mp_fill  = fi_r; _mp_label  = vl
		"STA": _sta_fill = fi_r; _sta_label = vl


func _build_vital_bar(parent: Control, x: int, y: int, lbl_text: String,
		fill_c: Color, bg_c: Color) -> void:
	var lbl := Label.new(); lbl.text = lbl_text
	lbl.add_theme_font_size_override("font_size", 9); lbl.add_theme_color_override("font_color", C_TEXT_DIM)
	lbl.size = Vector2(28, MINI_H); lbl.position = Vector2(x, y - 5); lbl.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	parent.add_child(lbl)
	var bx := x + 30
	var bg_r := ColorRect.new(); bg_r.color = bg_c; bg_r.size = Vector2(MINI_W, MINI_H); bg_r.position = Vector2(bx, y); parent.add_child(bg_r)
	var fi_r := ColorRect.new(); fi_r.color = fill_c; fi_r.size = Vector2(MINI_W, MINI_H); fi_r.position = Vector2(bx, y); parent.add_child(fi_r)
	var bd := Panel.new(); bd.size = Vector2(MINI_W, MINI_H); bd.position = Vector2(bx, y)
	bd.add_theme_stylebox_override("panel", _box(Color(0,0,0,0), C_SECTION_EDG, 1, 2)); parent.add_child(bd)
	var pct := Label.new(); pct.text = "100%"; pct.add_theme_font_size_override("font_size", 9)
	pct.add_theme_color_override("font_color", Color(1, 1, 1, 0.80))
	pct.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT; pct.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	pct.size = Vector2(MINI_W - 4, MINI_H); pct.position = Vector2(bx, y - 5); parent.add_child(pct)
	match lbl_text:
		"Food":  _hunger_fill = fi_r; _hunger_label = pct; _hunger_lbl_left = lbl
		"Water": _thirst_fill = fi_r; _thirst_label = pct; _thirst_lbl_left = lbl


# ---------------------------------------------------------------------------
# Slot display
# ---------------------------------------------------------------------------

func _refresh_all_slots() -> void:
	for i in SLOT_COUNT:
		_refresh_slot(i)


func _refresh_slot(i: int) -> void:
	var entry = PlayerState.get_unified_hotbar_slot(i)
	_slot_pics[i].visible = false
	if entry == null:
		_slot_name_lbls[i].text = "—"
		_slot_name_lbls[i].add_theme_color_override("font_color", C_TEXT_DIM)
		_slot_cost_lbls[i].text = ""
		_slot_panels[i].add_theme_stylebox_override("panel", _box(C_SLOT_BG_EMPTY, C_SLOT_EMPTY, 1, 3))
		return

	var stype: String = entry.get("type", "")
	var sid:   int    = entry.get("id", 0)

	match stype:
		"item":
			var n := PlayerState.count_kind(sid)
			_slot_pics[i].visible = true
			_slot_pics[i].texture = UIKit.picture(sid)
			_slot_pics[i].modulate = Color.WHITE if n > 0 else Color(0.5, 0.5, 0.5, 0.5)
			_slot_name_lbls[i].text = ""
			_slot_cost_lbls[i].text = str(n) if PlayerState.place_of(sid) == "" else ""
			_slot_cost_lbls[i].add_theme_color_override("font_color", C_TEXT if n > 0 else C_TEXT_DIM)
			var on := n > 0 and PlayerState.get_equipped(PlayerState.place_of(sid)) == sid
			_slot_panels[i].add_theme_stylebox_override("panel", _box(C_SLOT_BG_FULL, C_GOLD_DIM, 2 if on else 1, 3))

		"ability":
			var ab: Dictionary = GameData.get_ability(sid)
			var nm: String = ab.get("name", "Ability")
			_slot_name_lbls[i].text = nm.substr(0, 9) if nm.length() > 9 else nm
			_slot_name_lbls[i].add_theme_color_override("font_color", C_TEXT)
			var cost: int = ab.get("sta_cost", 0)
			if cost > 0:
				_slot_cost_lbls[i].text = "%dSTA" % cost
				_slot_cost_lbls[i].add_theme_color_override("font_color", C_STA_FILL)
			else:
				_slot_cost_lbls[i].text = ""
			# Border color: ranged ability vs melee
			var border_c: Color = C_SLOT_RANGED if ab.get("req_skill_id", 0) == 28 else C_SLOT_ABILITY
			_slot_panels[i].add_theme_stylebox_override("panel", _box(C_SLOT_BG_FULL, border_c, 2, 3))

		"spell":
			var sp: Dictionary = GameData.get_spell(sid)
			var nm: String = sp.get("name", "Spell")
			_slot_name_lbls[i].text = nm.substr(0, 9) if nm.length() > 9 else nm
			_slot_name_lbls[i].add_theme_color_override("font_color", C_TEXT)
			var cost: int = sp.get("needs_mana", 0)
			if cost > 0:
				_slot_cost_lbls[i].text = "%dMP" % cost
				_slot_cost_lbls[i].add_theme_color_override("font_color", C_MP_FILL)
			else:
				_slot_cost_lbls[i].text = ""
			_slot_panels[i].add_theme_stylebox_override("panel", _box(C_SLOT_BG_FULL, C_SLOT_SPELL, 2, 3))

		_:
			_slot_name_lbls[i].text = "—"
			_slot_name_lbls[i].add_theme_color_override("font_color", C_TEXT_DIM)
			_slot_cost_lbls[i].text = ""
			_slot_panels[i].add_theme_stylebox_override("panel", _box(C_SLOT_BG_EMPTY, C_SLOT_EMPTY, 1, 3))


# ---------------------------------------------------------------------------
# Cooldown updates
# ---------------------------------------------------------------------------

func _update_cooldowns() -> void:
	for i in SLOT_COUNT:
		var entry = PlayerState.get_unified_hotbar_slot(i)
		if entry == null:
			_set_cd_overlay(i, 0.0, "")
			continue

		var stype: String = entry.get("type", "")
		var sid:   int    = entry.get("id", 0)
		match stype:
			"ability":
				if CombatSystem.is_on_cooldown(sid):
					var frac  := CombatSystem.get_cooldown_fraction(sid)
					var rem_s := maxf(0.0, float(CombatSystem._cooldowns.get(sid, 0) - Time.get_ticks_msec()) / 1000.0)
					_set_cd_overlay(i, frac, "%.1f" % rem_s)
				else:
					_set_cd_overlay(i, 0.0, "")
			"spell":
				var rem := PlayerState.get_cooldown_remaining(sid)
				if rem > 0.0:
					var sp: Dictionary = GameData.get_spell(sid)
					var total: float = maxf(0.01, sp.get("cooldown", 1.0))
					_set_cd_overlay(i, minf(rem / total, 1.0), "%.1f" % rem)
				else:
					_set_cd_overlay(i, 0.0, "")
			_:
				_set_cd_overlay(i, 0.0, "")


func _set_cd_overlay(i: int, frac: float, txt: String) -> void:
	var over := _slot_cd_overs[i]
	var lbl  := _slot_cd_lbls[i]
	if frac <= 0.0:
		over.size.y = 0.0
		lbl.text    = ""
	else:
		over.size.y     = SLOT_H * frac
		over.position.y = 0.0
		lbl.text = txt


# ---------------------------------------------------------------------------
# Slot click
# ---------------------------------------------------------------------------

func _on_slot_input(event: InputEvent, slot_idx: int) -> void:
	if not event is InputEventMouseButton:
		return
	var mb := event as InputEventMouseButton
	if mb.pressed and mb.button_index == MOUSE_BUTTON_LEFT:
		_activate_slot(slot_idx)
	elif mb.pressed and mb.button_index == MOUSE_BUTTON_RIGHT:
		_hide_tooltip()
		PlayerState.clear_unified_hotbar_slot(slot_idx)


# ---------------------------------------------------------------------------
# Aim mode indicator (called by world_map)
# ---------------------------------------------------------------------------

func show_aim_mode(text: String) -> void:
	if _aim_label != null:
		_aim_label.text = text
		_aim_label.visible = true


func hide_aim_mode() -> void:
	if _aim_label != null:
		_aim_label.visible = false


# ---------------------------------------------------------------------------
# Combat bar (above HUD, visible only in combat)
# ---------------------------------------------------------------------------

const CB_W   := 420
const CB_H   := 46
const SW_W   := 180
const SW_H   := 14

func _build_combat_bar() -> void:
	var cx := int((VW - CB_W) / 2.0)
	var cy := int(VH - HUD_H - CB_H - 4)

	_combat_bar = Panel.new()
	_combat_bar.size     = Vector2(CB_W, CB_H)
	_combat_bar.position = Vector2(cx, cy)
	_combat_bar.add_theme_stylebox_override("panel", _box(Color(0.06, 0.02, 0.02, 0.93), Color(0.70, 0.15, 0.10, 1.0), 2, 4))
	_combat_bar.visible  = false
	add_child(_combat_bar)

	# "IN COMBAT" + target name
	_combat_tgt_lbl = Label.new()
	_combat_tgt_lbl.add_theme_font_size_override("font_size", 11)
	_combat_tgt_lbl.add_theme_color_override("font_color", C_COMBAT_LBL)
	_combat_tgt_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_combat_tgt_lbl.size     = Vector2(CB_W - 8, 16)
	_combat_tgt_lbl.position = Vector2(4, 4)
	_combat_bar.add_child(_combat_tgt_lbl)

	# Swing timer bar
	var sw_x := 8
	var sw_y := 24
	_swing_bg = ColorRect.new(); _swing_bg.color = C_SWING_BG
	_swing_bg.size = Vector2(SW_W, SW_H); _swing_bg.position = Vector2(sw_x, sw_y)
	_combat_bar.add_child(_swing_bg)
	_swing_fill = ColorRect.new(); _swing_fill.color = C_SWING_FILL
	_swing_fill.size = Vector2(SW_W, SW_H); _swing_fill.position = Vector2(sw_x, sw_y)
	_combat_bar.add_child(_swing_fill)
	_swing_lbl = Label.new(); _swing_lbl.text = "SWING"
	_swing_lbl.add_theme_font_size_override("font_size", 9)
	_swing_lbl.add_theme_color_override("font_color", C_TEXT)
	_swing_lbl.size = Vector2(SW_W, SW_H); _swing_lbl.position = Vector2(sw_x, sw_y)
	_swing_lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	_combat_bar.add_child(_swing_lbl)

	# Status effects: a row above the combat bar, shown in and out of combat.
	for i in FX_NAMES.size():
		var icon := ColorRect.new()
		icon.size     = Vector2(48, SW_H)
		icon.position = Vector2(cx + i * 53, cy - SW_H - 4)
		icon.color    = FX_COLORS[i]
		icon.visible  = false
		add_child(icon)
		var lbl := Label.new(); lbl.text = FX_NAMES[i]
		lbl.add_theme_font_size_override("font_size", 8)
		lbl.add_theme_color_override("font_color", Color(1, 1, 1, 1))
		lbl.size = Vector2(48, SW_H); lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		lbl.mouse_filter = Control.MOUSE_FILTER_IGNORE
		icon.add_child(lbl)
		_status_icons.append(icon)

	# Flee hint (right edge)
	var fl := Label.new(); fl.text = "[%s] Flee" % OS.get_keycode_string(GameSettings.keybindings.get("ui_flee", KEY_R))
	fl.add_theme_font_size_override("font_size", 10)
	fl.add_theme_color_override("font_color", Color(0.80, 0.65, 0.30, 1.0))
	fl.horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	fl.size     = Vector2(CB_W - 8, 16)
	fl.position = Vector2(4, 4)
	_combat_bar.add_child(fl)


func _tick_swing_bar(delta: float) -> void:
	if not _in_combat or _swing_cd_tot_ms <= 0:
		return
	if _swing_cd_rem_ms > 0:
		_swing_cd_rem_ms = maxf(0.0, _swing_cd_rem_ms - delta * 1000.0)
	var frac := 1.0 - clampf(_swing_cd_rem_ms / _swing_cd_tot_ms, 0.0, 1.0)
	_swing_fill.size.x = SW_W * frac
	_swing_fill.color  = C_SWING_RDY if _swing_cd_rem_ms <= 0 else C_SWING_FILL
	_swing_lbl.text    = "READY" if _swing_cd_rem_ms <= 0 else "SWING  %.1fs" % (_swing_cd_rem_ms / 1000.0)


func _on_combat_state(in_combat: bool, _target_id: int, swing_cd_ms: int) -> void:
	_in_combat = in_combat
	_combat_bar.visible = in_combat
	if in_combat:
		_swing_cd_rem_ms = float(swing_cd_ms)
		if swing_cd_ms > 0:
			_swing_cd_tot_ms = float(swing_cd_ms)
		_combat_tgt_lbl.text = "-- IN COMBAT --"
	else:
		_swing_cd_rem_ms = 0.0


func _on_swing_ready() -> void:
	_swing_cd_rem_ms = 0.0
	_swing_fill.size.x = SW_W
	_swing_fill.color  = C_SWING_RDY
	_swing_lbl.text    = "READY"


func _on_flee_result(success: bool) -> void:
	if success:
		_in_combat = false
		_combat_bar.visible = false
	else:
		# Flash combat label to indicate flee failed
		_combat_tgt_lbl.text = "-- FLEE FAILED --"
		get_tree().create_timer(1.2).timeout.connect(
			func() -> void:
				if _in_combat:
					_combat_tgt_lbl.text = "-- IN COMBAT --")


func _on_status_applied_hud(char_id: int, status_id: int, _duration_ms: int) -> void:
	if char_id != Network.local_char_id:
		return
	var idx := status_id - 1  # FX_BLEED=1 → idx 0, etc.
	if idx >= 0 and idx < _status_icons.size():
		_status_icons[idx].visible = true


func _on_status_removed_hud(char_id: int, status_id: int) -> void:
	if char_id != Network.local_char_id:
		return
	var idx := status_id - 1
	if idx >= 0 and idx < _status_icons.size():
		_status_icons[idx].visible = false


# ---------------------------------------------------------------------------
# Stat bar refresh
# ---------------------------------------------------------------------------

func _refresh_bars() -> void:
	var s := PlayerState.stats
	_set_bar(_hp_fill,  _hp_label,  s.get("hp",  0), s.get("max_hp",  1), BAR_W)
	_set_bar(_mp_fill,  _mp_label,  s.get("mp",  0), s.get("max_mp",  1), BAR_W)
	_set_bar(_sta_fill, _sta_label, s.get("sta", 0), s.get("max_sta", 1), BAR_W)
	_level_label.text = "Level  " + str(s.get("level", 1))
	_gold_label.text  = "Gold:  " + str(s.get("gold", 0))
	var xp: int = s.get("exp", 0); var need: int = s.get("next_exp", 300)
	if need > 0:
		_xp_fill.size.x = VW * clampf(float(xp) / float(need), 0.0, 1.0)
	_xp_label.text = "XP: %d / %d" % [xp, need]


func _refresh_vitals() -> void:
	if _hunger_fill == null or _thirst_fill == null:
		return
	var h: int = PlayerState.hunger; var t: int = PlayerState.thirst
	_hunger_fill.size.x = MINI_W * float(h) / 100.0; _hunger_label.text = str(h) + "%"
	_thirst_fill.size.x = MINI_W * float(t) / 100.0; _thirst_label.text = str(t) + "%"
	_hunger_fill.color = _vital_color(h); _thirst_fill.color = _vital_color(t)
	var hc := h < 30; var tc := t < 30
	_hunger_lbl_left.add_theme_color_override("font_color", Color(0.85, 0.2, 0.2) if hc else C_TEXT_DIM)
	_thirst_lbl_left.add_theme_color_override("font_color", Color(0.85, 0.2, 0.2) if tc else C_TEXT_DIM)


func _set_bar(fill: ColorRect, lbl: Label, cur: int, mx: int, w: float) -> void:
	if mx <= 0: return
	fill.size.x = w * clampf(float(cur) / float(mx), 0.0, 1.0)
	lbl.text    = "%d / %d" % [cur, mx]


# ---------------------------------------------------------------------------
# Tooltip
# ---------------------------------------------------------------------------

func _tick_tooltip(delta: float) -> void:
	var mp := get_viewport().get_mouse_position()
	var hud_y := VH - HUD_H
	if mp.y < hud_y:
		_hide_tooltip()
		_tooltip_slot = -1
		_tooltip_timer = 0.0
		return

	# Which slot is the mouse over?
	var hovered := -1
	for i in SLOT_COUNT:
		if not is_instance_valid(_slot_panels[i]):
			continue
		var gp: Vector2 = _slot_panels[i].get_global_rect().position
		var gs: Vector2 = _slot_panels[i].size
		var rect := Rect2(gp, gs)
		if rect.has_point(mp):
			hovered = i
			break

	if hovered < 0:
		_hide_tooltip()
		_tooltip_slot = -1
		_tooltip_timer = 0.0
		return

	if hovered != _tooltip_slot:
		_hide_tooltip()
		_tooltip_slot = hovered
		_tooltip_timer = 0.0

	_tooltip_timer += delta
	if _tooltip_timer >= TOOLTIP_DELAY:
		_show_tooltip(hovered, mp)


func _show_tooltip(idx: int, mouse_pos: Vector2) -> void:
	if _tooltip == null:
		return
	var entry = PlayerState.get_unified_hotbar_slot(idx)
	if entry == null:
		_hide_tooltip()
		return

	var stype: String = entry.get("type", "")
	var sid:   int    = entry.get("id", 0)
	var lines: Array[String] = []

	match stype:
		"item":
			lines.append(UIKit.cap(GameData.item_name(sid)))
			lines.append(UIKit.stats(sid))
			lines.append("You have %d" % PlayerState.count_kind(sid))
		"ability":
			var ab: Dictionary = GameData.get_ability(sid)
			lines.append(ab.get("name", "Ability"))
			lines.append(ab.get("desc", ""))
			var cost: int = ab.get("sta_cost", 0)
			var cd:   float = ab.get("cooldown", 0.0)
			if cost > 0:
				lines.append("Stamina: %d" % cost)
			if cd > 0.0:
				lines.append("Cooldown: %.1fs" % cd)
		"spell":
			var sp: Dictionary = GameData.get_spell(sid)
			lines.append(sp.get("name", "Spell"))
			lines.append(sp.get("description", ""))
			lines.append("Mana: %d" % sp.get("needs_mana", 0))
			var cd: float = sp.get("cooldown", 0.0)
			if cd > 0.0:
				lines.append("Cooldown: %.1fs" % cd)

	# Build tooltip panel content
	for ch in _tooltip.get_children():
		ch.queue_free()

	var max_w := 0.0
	var vbox := VBoxContainer.new()
	vbox.position = Vector2(8, 6)
	vbox.add_theme_constant_override("separation", 2)
	_tooltip.add_child(vbox)

	for li in lines.size():
		var lbl := Label.new()
		lbl.text = lines[li]
		lbl.add_theme_font_size_override("font_size", 11 if li == 0 else 10)
		lbl.add_theme_color_override("font_color", C_GOLD if li == 0 else C_TEXT_DIM)
		vbox.add_child(lbl)
		# Estimate width
		var w: float = float(lines[li].length()) * 6.8 + 16.0
		if w > max_w:
			max_w = w

	var panel_h := float(lines.size()) * 16.0 + 12.0
	_tooltip.size = Vector2(max_w, panel_h)
	var tx := clampf(mouse_pos.x - max_w / 2.0, 4.0, VW - max_w - 4.0)
	var ty := mouse_pos.y - panel_h - 10.0
	if ty < 4.0:
		ty = mouse_pos.y + 22.0
	_tooltip.position = Vector2(tx, ty)
	_tooltip.visible  = true


func _hide_tooltip() -> void:
	if _tooltip != null:
		_tooltip.visible = false


# ---------------------------------------------------------------------------
# Floating damage numbers
# ---------------------------------------------------------------------------

func _on_damage_dealt(target_id: int, amount: int, evaded: bool) -> void:
	var vp := get_viewport().get_visible_rect().size
	_spawn_dmg_label(Vector2(vp.x * 0.5, vp.y * 0.4), amount, evaded, target_id == -1)


func _on_target_died(_target_id: int) -> void:
	var vp := get_viewport().get_visible_rect().size
	_spawn_dmg_label(Vector2(vp.x * 0.5, vp.y * 0.38), 0, false, true, true)


func _spawn_dmg_label(pos: Vector2, amount: int, evaded: bool,
		_is_dummy: bool, died: bool = false) -> void:
	var lbl := Label.new()
	if died:
		lbl.text = "DEAD"
		lbl.add_theme_color_override("font_color", Color(1.0, 0.30, 0.10))
		lbl.add_theme_font_size_override("font_size", 22)
	elif evaded:
		lbl.text = "Miss"
		lbl.add_theme_color_override("font_color", Color(0.80, 0.80, 0.40))
		lbl.add_theme_font_size_override("font_size", 16)
	else:
		lbl.text = "-%d" % amount
		var bright := minf(1.0, 0.5 + amount / 20.0)
		lbl.add_theme_color_override("font_color", Color(1.0, bright * 0.4, 0.1))
		lbl.add_theme_font_size_override("font_size", 18 + mini(amount / 4 as int, 10))
	lbl.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	lbl.size     = Vector2(120, 32)
	lbl.position = pos + Vector2(randf_range(-28, 28), randf_range(-10, 10)) - Vector2(60, 16)
	add_child(lbl)
	_dmg_labels.append(lbl)


func _tick_damage_labels(delta: float) -> void:
	for child in _dmg_labels.duplicate():
		if not is_instance_valid(child):
			_dmg_labels.erase(child)
			continue
		child.position.y -= 42.0 * delta
		child.modulate.a  -= 1.1 * delta
		if child.modulate.a <= 0.0:
			child.queue_free()
			_dmg_labels.erase(child)


# ---------------------------------------------------------------------------
# Style helpers
# ---------------------------------------------------------------------------

func _vital_color(value: int) -> Color:
	if value > 60: return Color(0.3, 0.75, 0.3)
	elif value >= 30: return Color(0.85, 0.75, 0.1)
	else: return Color(0.85, 0.2, 0.2)


func _box(bg: Color, border: Color, bw: int, radius: int = 3) -> StyleBoxFlat:
	var s := StyleBoxFlat.new()
	s.bg_color = bg; s.border_color = border
	s.set_border_width_all(bw)
	s.corner_radius_top_left = radius; s.corner_radius_top_right = radius
	s.corner_radius_bottom_left = radius; s.corner_radius_bottom_right = radius
	return s


func _on_karma_update(karma: int, alignment: int) -> void:
	if _karma_label == null:
		return
	var strs: Array[String] = ["Neutral", "Lawful", "Chaotic"]
	var cols: Array[Color]  = [C_TEXT_DIM, Color(0.4, 0.8, 0.4, 1.0), Color(0.85, 0.25, 0.15, 1.0)]
	var idx: int = clampi(alignment, 0, 2)
	var align_str: String = strs[idx]
	var align_color: Color = cols[idx]
	_karma_label.text = "%s (%d)" % [align_str, karma]
	_karma_label.add_theme_color_override("font_color", align_color)


func _on_carry_state(carrier_id: int, carried_id: int) -> void:
	if _carry_label == null:
		return
	var local_id := Network.local_char_id
	if carrier_id == 0 and carried_id == 0:
		_carry_label.visible = false
		return
	if carrier_id == local_id:
		_carry_label.text = "Carrying a player — use /throw or /drop"
		_carry_label.visible = true
	elif carried_id == local_id:
		_carry_label.text = "Being carried! Type /drop to break free"
		_carry_label.visible = true
	else:
		_carry_label.visible = false
