class_name CharacterPanelUI
extends CanvasLayer
## The character window (C): who you are and what you wear, your skills (K),
## fighting moves, spells and achievements.

signal use_requested(skill_id: int)
signal quests_requested()
signal pets_requested()
signal faction_requested()
signal wagon_requested()

const SIZE := Vector2(760, 540)
const TABS := ["Character", "Skills", "Moves", "Spells", "Achievements"]

## [id, name] for each skill, by kind.
const SKILLS := [
	["Gathering", [[21, "Mining"], [5, "Lumberjacking"], [20, "Fishing"], [29, "Herbalism"]]],
	["Crafting", [[9, "Blacksmithing"], [4, "Carpentry"], [3, "Tailoring"], [1, "Cooking"], [30, "Alchemy"]]],
	["Combat", [[16, "Swordsmanship"], [6, "Tactics"], [17, "Parrying"], [28, "Archery"]]],
	["Magic", [[11, "Magery"], [19, "Religion Lore"], [23, "Healing"], [27, "Meditating"]]],
	["Thief", [[10, "Hiding"], [14, "Stealth"], [22, "Backstabbing"], [13, "Pickpocketing"], [12, "Lockpicking"], [15, "Poisoning"], [7, "Disguise"]]],
	["Social", [[8, "Merchant"], [2, "Musicianship"], [25, "Etiquette"], [26, "Streetwise"]]],
	["Ranger", [[18, "Animal Taming"], [24, "Surviving"]]],
]
## Skills that are used deliberately; the others work by themselves.
const USABLE := [1, 2, 3, 4, 5, 7, 9, 10, 12, 13, 15, 18, 19, 20, 21, 23, 24, 25, 26, 27, 29, 30]
const WORN := [["weapon", "Weapon"], ["shield", "Shield"], ["armor", "Armour"], ["helmet", "Helmet"], ["boots", "Boots"], ["necklace", "Necklace"]]

var _tab := 0
var _body: VBoxContainer = null
var _dirty := false


func _ready() -> void:
	layer = 15
	visible = false
	var soil := func(_a = null, _b = null) -> void: _dirty = true
	PlayerState.stats_changed.connect(soil)
	PlayerState.equipment_changed.connect(soil)
	PlayerState.skills_changed.connect(soil)
	PlayerState.spellbook_changed.connect(soil)
	PlayerState.unified_hotbar_changed.connect(soil)


func _process(_delta: float) -> void:
	if visible and _dirty:
		_build()


func _unhandled_key_input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed and event.physical_keycode == KEY_ESCAPE:
		hide()
		get_viewport().set_input_as_handled()


func toggle() -> void:
	if visible:
		hide()
	else:
		open_tab(_tab)


## Open a tab, or close the window if it is already showing that one.
func toggle_tab(idx: int) -> void:
	if visible and _tab == idx:
		hide()
	else:
		open_tab(idx)


func open_tab(idx: int) -> void:
	_tab = idx
	_build()
	show()


func _build() -> void:
	# Keep the place in the list when only numbers changed.
	var at := 0
	if _body != null and is_instance_valid(_body) and _body.get_meta("tab", -1) == _tab:
		at = (_body.get_parent() as ScrollContainer).scroll_vertical
	_dirty = false
	UIKit.clear(self)
	var all := UIKit.window(self, Network.char_name if Network.char_name != "" else "Character", SIZE, hide)
	var bar := HBoxContainer.new()
	bar.add_theme_constant_override("separation", 6)
	for i in TABS.size():
		bar.add_child(UIKit.wide(UIKit.button(TABS[i], open_tab.bind(i), UIKit.GREEN if i == _tab else UIKit.BTN, 13)))
	bar.add_child(UIKit.wide(UIKit.button("Quests", func() -> void:
		hide()
		quests_requested.emit(), UIKit.BTN, 13)))
	bar.add_child(UIKit.wide(UIKit.button("Animals", func() -> void:
		hide()
		pets_requested.emit(), UIKit.BTN, 13)))
	bar.add_child(UIKit.wide(UIKit.button("Faction", func() -> void:
		hide()
		faction_requested.emit(), UIKit.BTN, 13)))
	bar.add_child(UIKit.wide(UIKit.button("Wagon", func() -> void:
		hide()
		wagon_requested.emit(), UIKit.BTN, 13)))
	all.add_child(bar)
	_body = UIKit.scroller(all, Vector2(SIZE.x - 30, SIZE.y - 110))
	_body.set_meta("tab", _tab)
	_body.add_theme_constant_override("separation", 5)
	[_character, _skills, _moves, _spells, _achievements][_tab].call()
	if at > 0:
		var s := _body.get_parent() as ScrollContainer
		await get_tree().process_frame
		if is_instance_valid(s):
			s.scroll_vertical = at


func _card(into: Node, border := UIKit.BORDER) -> HBoxContainer:
	var p := PanelContainer.new()
	var style := UIKit.box(UIKit.ROW, Color(border, 0.6), 1, 4)
	style.content_margin_top = 5
	style.content_margin_bottom = 5
	p.add_theme_stylebox_override("panel", style)
	p.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 8)
	p.add_child(row)
	into.add_child(p)
	return row


func _bar(now: int, full: int, col: Color, width: float, high := 16.0) -> Control:
	var bg := Panel.new()
	bg.custom_minimum_size = Vector2(width, high)
	bg.size_flags_vertical = Control.SIZE_SHRINK_CENTER
	bg.add_theme_stylebox_override("panel", UIKit.box(Color(col.darkened(0.8), 1.0)))
	var fill := Panel.new()
	fill.size = Vector2(width * clampf(float(now) / maxf(1.0, full), 0.0, 1.0), high)
	fill.add_theme_stylebox_override("panel", UIKit.box(col))
	bg.add_child(fill)
	var l := UIKit.label("%s / %s" % [UIKit.gold(now), UIKit.gold(full)], 11, Color.WHITE)
	l.set_anchors_preset(Control.PRESET_FULL_RECT)
	l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	l.add_theme_color_override("font_outline_color", Color.BLACK)
	l.add_theme_constant_override("outline_size", 3)
	bg.add_child(l)
	return bg


func _fixed(text: String, width: float, size := 13, col := UIKit.TEXT) -> Label:
	var l := UIKit.label(text, size, col)
	l.custom_minimum_size = Vector2(width, 0)
	l.clip_text = true
	return l


# ---------------------------------------------------------------------------

func _character() -> void:
	var s: Dictionary = PlayerState.stats
	var halves := HBoxContainer.new()
	halves.add_theme_constant_override("separation", 18)
	_body.add_child(halves)
	var left := VBoxContainer.new()
	left.add_theme_constant_override("separation", 7)
	halves.add_child(left)
	left.add_child(UIKit.label("Level %d" % int(s.get("level", 1)), 17, UIKit.GOLD))
	for b: Array in [["Health", "hp", "max_hp", Color(0.80, 0.16, 0.12)], ["Mana", "mp", "max_mp", Color(0.20, 0.36, 0.86)],
			["Stamina", "sta", "max_sta", Color(0.20, 0.62, 0.24)], ["Experience", "exp", "next_exp", Color(0.55, 0.28, 0.74)]]:
		var row := HBoxContainer.new()
		row.add_child(_fixed(b[0], 84))
		row.add_child(_bar(int(s.get(b[1], 0)), int(s.get(b[2], 1)), b[3], 216))
		left.add_child(row)
	left.add_child(HSeparator.new())
	var grid := GridContainer.new()
	grid.columns = 4
	grid.add_theme_constant_override("v_separation", 6)
	for p: Array in [["Strength", s.get("str", 0)], ["Damage", "%d-%d" % [s.get("min_hit", 0), s.get("max_hit", 0)]], ["Agility", s.get("agi", 0)], ["Defence", s.get("def", 0)],
			["Intellect", s.get("int_", 0)], ["Food", "%d%%" % PlayerState.hunger], ["Evade", "%d%%" % s.get("evade", 0)], ["Water", "%d%%" % PlayerState.thirst]]:
		grid.add_child(_fixed(p[0], 84, 13, UIKit.DIM))
		grid.add_child(_fixed(str(p[1]), 66, 14))
	left.add_child(grid)
	left.add_child(HSeparator.new())
	left.add_child(UIKit.label(UIKit.gold(int(s.get("gold", 0))) + " gold", 15, UIKit.GOLD))

	var right := VBoxContainer.new()
	right.add_theme_constant_override("separation", 5)
	halves.add_child(UIKit.wide(right))
	right.add_child(UIKit.label("Worn and wielded", 15, UIKit.GOLD))
	for w: Array in WORN:
		var obj: int = PlayerState.equipment.get(w[0], 0)
		var row := _card(right)
		if obj <= 0:
			var gap := Control.new()
			gap.custom_minimum_size = Vector2(36, 36)
			row.add_child(gap)
			row.add_child(UIKit.wide(UIKit.label(w[1] + ": nothing", 13, UIKit.DIM)))
			continue
		var ench := PlayerState.worn_enchant(obj)
		row.add_child(UIKit.icon(obj, 36))
		var names := VBoxContainer.new()
		names.add_theme_constant_override("separation", 0)
		names.add_child(UIKit.label(GameData.item_name(obj, ench), 14, GameData.item_color(ench) if ench > 0 else UIKit.TEXT))
		var k := PlayerState.gear_numbers(obj, ench)
		names.add_child(UIKit.label("Damage %d to %d" % [k["min"], k["max"]] if w[0] == "weapon" else "Defence %d" % k["def"], 11, UIKit.DIM))
		row.add_child(UIKit.wide(names))
		row.add_child(UIKit.button("Take off", PlayerState.unequip_slot.bind(w[0])))


func _skills() -> void:
	_body.add_child(UIKit.label("Skills grow as you use them.", 12, UIKit.DIM))
	for kind: Array in SKILLS:
		_body.add_child(UIKit.label(kind[0], 15, UIKit.GOLD))
		var grid := GridContainer.new()
		grid.columns = 2
		grid.add_theme_constant_override("h_separation", 8)
		grid.add_theme_constant_override("v_separation", 4)
		_body.add_child(grid)
		for sk: Array in kind[1]:
			var id: int = sk[0]
			var row := _card(grid)
			row.add_child(_fixed(sk[1], 104))
			row.add_child(_fixed(str(PlayerState.get_skill(id)), 28, 16, UIKit.GOLD))
			row.add_child(_bar(PlayerState.skill_xp[id - 1], PlayerState.skill_xp_needed[id - 1], Color(0.55, 0.28, 0.74), 116, 15))
			if id in USABLE:
				row.add_child(UIKit.button("Use", func() -> void:
					hide()
					use_requested.emit(id)))


func _moves() -> void:
	_body.add_child(UIKit.label("Trainers teach these. Pick a number to put a move on that key.", 12, UIKit.DIM))
	for bow in [false, true]:
		_body.add_child(UIKit.label("With a bow" if bow else "Hand to hand", 15, UIKit.GOLD))
		for i in 40:
			var a := GameData.get_ability(i)
			if a.is_empty() or (int(a.get("req_skill_id", 0)) == 28) != bow:
				continue
			_action("ability", i, a, "%d stamina" % int(a.get("sta_cost", 0)), PlayerState.has_ability(i))


func _spells() -> void:
	if PlayerState.learned_spells.is_empty():
		_body.add_child(UIKit.label("You know no spells yet. The mages' guild teaches them, and scrolls do too.", 14, UIKit.DIM))
		return
	_body.add_child(UIKit.label("Pick a number to put a spell on that key.", 12, UIKit.DIM))
	for id in PlayerState.learned_spells:
		var s := GameData.get_spell(id)
		if not s.is_empty():
			_action("spell", id, s, "%d mana" % int(s.get("needs_mana", 0)), true)


func _action(type: String, id: int, d: Dictionary, cost: String, known: bool) -> void:
	var row := _card(_body)
	var names := VBoxContainer.new()
	names.add_theme_constant_override("separation", 0)
	names.add_child(UIKit.label("%s   (%s)" % [d.get("name", "?"), cost], 14, UIKit.TEXT if known else UIKit.DIM))
	var about := UIKit.label(str(d.get("desc", "")), 11, UIKit.DIM)
	about.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	names.add_child(about)
	row.add_child(UIKit.wide(names))
	if not known:
		var level := int(d.get("req_level", 0))
		var skill := int(d.get("req_skill_val", 0))
		var able: bool = int(PlayerState.stats.get("level", 1)) >= level and PlayerState.get_skill(int(d.get("req_skill_id", 0))) >= skill
		var needs := "Level %d" % level
		if skill > 0:
			needs += ", %s %d" % [skill_name(int(d["req_skill_id"])), skill]
		row.add_child(UIKit.label(needs, 12, UIKit.GOOD if able else UIKit.BAD))
		return
	for i in 10:
		var on = PlayerState.get_unified_hotbar_slot(i)
		var here: bool = on is Dictionary and on.get("type", "") == type and int(on.get("id", -1)) == id
		var b := UIKit.button(str((i + 1) % 10), func() -> void:
			if here:
				PlayerState.clear_unified_hotbar_slot(i)
			else:
				PlayerState.set_unified_hotbar_slot(i, type, id), UIKit.GREEN if here else UIKit.BTN)
		b.custom_minimum_size = Vector2(24, 24)
		b.size_flags_vertical = Control.SIZE_SHRINK_CENTER
		row.add_child(b)


static func skill_name(id: int) -> String:
	for kind: Array in SKILLS:
		for sk: Array in kind[1]:
			if sk[0] == id:
				return sk[1]
	return "Skill"


func _achievements() -> void:
	var a := get_parent().get_node_or_null("AchievementUI")
	var got: Array = a.get("_unlocked") if a != null else []
	if got.is_empty():
		_body.add_child(UIKit.label("None yet. Fighting, crafting and trading all earn them.", 14, UIKit.DIM))
	for one: Dictionary in got:
		var v := VBoxContainer.new()
		v.add_child(UIKit.label(str(one.get("name", "")), 14, UIKit.GOLD))
		v.add_child(UIKit.label(str(one.get("desc", "")), 12, UIKit.DIM))
		_card(_body).add_child(v)
