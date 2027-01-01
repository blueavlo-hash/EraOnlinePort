class_name CraftUI
extends CanvasLayer
## Everything about making things: the five crafts, every recipe with what it
## needs and what you have, refining, breaking old gear up, and choosing the one
## craft you will master. B opens it. The rules are the server's (craft.go); the
## recipes come from objects.json.

signal work_requested(skill: int, arg: Vector2i)
signal craft_requested(skill: int, recipe: int, gem: int)

const CRAFTS := [[9, "Smithing", 26], [4, "Carpentry", 25], [3, "Tailoring", 27], [1, "Cooking", 53], [30, "Alchemy", 61]]
const REFINE := {9: ["Smelt ore into steel", 154], 4: ["Saw logs into planks", 114], 3: ["Work hides into cloth", 152]}
const PLACE := {9: "at a forge and anvil", 4: "anywhere, with a saw", 3: "anywhere, with a sewing kit", 1: "at a fire or stove", 30: "at a fire or stove, with a mortar and pestle"}
const COAL := 336
const GEMS := [337, 338, 339, 340]
const FREE := 20             # how far anyone gets in a craft they did not choose
const CHANGE_PRICE := 5000

var _skill := 9
var _recipe := 0
var _salvaging := false
var _tabs: HBoxContainer
var _head: HBoxContainer
var _list: VBoxContainer
var _side: VBoxContainer
var _sure := false


func _ready() -> void:
	layer = 13   # above the chat and the HUD
	visible = false
	var all := UIKit.window(self, "Crafting", Vector2(860, 560), close)
	_tabs = HBoxContainer.new()
	_tabs.add_theme_constant_override("separation", 6)
	all.add_child(_tabs)
	_head = HBoxContainer.new()
	_head.add_theme_constant_override("separation", 8)
	all.add_child(_head)
	var body := HBoxContainer.new()
	body.add_theme_constant_override("separation", 12)
	body.size_flags_vertical = Control.SIZE_EXPAND_FILL
	all.add_child(body)
	_list = UIKit.scroller(body, Vector2(470, 390))
	_side = UIKit.scroller(body, Vector2(340, 390))
	PlayerState.inventory_changed.connect(_refresh)
	PlayerState.skills_changed.connect(func(_a: int, _b: int) -> void: _refresh())
	Network.on_craft_book.connect(_refresh)


func toggle() -> void:
	if visible:
		close()
	else:
		open(_skill)


func open(skill: int) -> void:
	_skill = skill
	_salvaging = false
	_sure = false
	visible = true
	_recipe = 0
	_refresh()


func close() -> void:
	visible = false


# --- What we have and know ---------------------------------------------------

func _have(need: int) -> int:
	var n := 0
	for s in PlayerState.inventory:
		if s.is_empty() or s.get("equipped", false) or int(s.get("enchant", 0)) != 0:
			continue
		var oi := int(s["obj_index"])
		if oi == need or (need == -39 and oi != 117 and int(GameData.get_object(oi).get("obj_type", 0)) == 39):
			n += int(s["amount"])
	return n


static func need_name(need: int) -> String:
	return "raw fish" if need == -39 else GameData.bare(str(GameData.get_object(need).get("name", "?")))


## Our level in a craft as far as recipes go.
func _level(skill: int) -> int:
	var lv := PlayerState.get_skill(skill)
	return lv if Network.my_craft == skill else mini(lv, FREE)


func _known(id: int) -> bool:
	return int(GameData.get_object(id).get("known", 0)) != 0 or Network.known_recipes.has(id) or _have(id) > 0


func _can_make(id: int) -> bool:
	var o := GameData.get_object(id)
	if not _known(id) or _locked(o):
		return false
	for n in o["needs"]:
		if _have(int(n[0])) < int(n[1]):
			return false
	return true


func _locked(o: Dictionary) -> bool:
	var need := int(o.get("skill", 0))
	return _level(_skill) < need or (need >= FREE and Network.my_craft != _skill)


static func takes_quality(made: Dictionary) -> bool:
	return int(made.get("obj_type", 0)) in [3, 14, 15, 17, 24, 48] or made.get("category", "") in ["Weapon", "Archery"]


# --- Drawing -----------------------------------------------------------------

func _refresh() -> void:
	if not visible:
		return
	UIKit.clear(_tabs)
	for c in CRAFTS:
		var mine: bool = Network.my_craft == c[0]
		var b := UIKit.button("%s %s%d" % [c[1], "★ " if mine else "", PlayerState.get_skill(c[0])],
				func() -> void: open(c[0]), UIKit.GREEN if c[0] == _skill and not _salvaging else UIKit.BTN, 14)
		_tabs.add_child(UIKit.wide(b))
	_tabs.add_child(UIKit.button("Break up gear", func() -> void:
		_salvaging = true
		_recipe = 0
		_refresh(), UIKit.GREEN if _salvaging else UIKit.BTN, 14))
	UIKit.clear(_head)
	UIKit.clear(_list)
	if _salvaging:
		_show_salvage()
		return
	_show_standing()
	if REFINE.has(_skill):
		_show_refine()
	var type := 0
	for c in CRAFTS:
		if c[0] == _skill:
			type = c[2]
	var ids: Array = []
	for k in GameData.objects:
		var o: Dictionary = GameData.objects[k]
		if int(o.get("obj_type", 0)) == type and int(o.get("make_item", 0)) > 0:
			ids.append(int(k))
	ids.sort_custom(func(a: int, b: int) -> bool:
		var sa := int(GameData.get_object(a)["skill"])
		var sb := int(GameData.get_object(b)["skill"])
		return sa < sb if sa != sb else a < b)
	if _recipe == 0:            # the best thing we could make now, or the first
		for id in ids:
			if _recipe == 0 or _can_make(id):
				_recipe = id
	for id in ids:
		_list.add_child(_recipe_row(id))
	_show_recipe()


func _show_standing() -> void:
	var lv := PlayerState.get_skill(_skill)
	var mine := Network.my_craft == _skill
	var text := ""
	if mine:
		text = "This is your craft. You can take it all the way to 100."
	elif lv < FREE:
		text = "Anyone can learn a craft to 20. Beyond that you choose one. %s is done %s." % [_craft_name(_skill), PLACE[_skill]]
	elif Network.my_craft == 0:
		text = "You have learned what anyone can. Choose this craft to go further; the others will stop at 20."
	else:
		text = "Your craft is %s, so this one stays at 20. Trade for what it makes." % _craft_name(Network.my_craft)
	var l := UIKit.label(text, 13, UIKit.GOLD if mine else UIKit.TEXT)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD
	_head.add_child(UIKit.wide(l))
	if mine or lv < FREE:
		return
	var wait := Network.craft_change_at - Time.get_ticks_msec()
	if Network.my_craft != 0 and wait > 0:
		_head.add_child(UIKit.label("Can change in %d day(s)" % ceili(wait / 86400000.0), 12, UIKit.DIM))
		return
	var label := "Choose %s" % _craft_name(_skill) if Network.my_craft == 0 else "Change to this (%s gold)" % UIKit.gold(CHANGE_PRICE)
	_head.add_child(UIKit.button("Really? Click again" if _sure else label, func() -> void:
		if _sure:
			Network.send_choose_craft(_skill)
		_sure = not _sure
		_refresh(), UIKit.GREEN, 13))


static func _craft_name(skill: int) -> String:
	for c in CRAFTS:
		if c[0] == skill:
			return c[1]
	return "none"


func _show_refine() -> void:
	var r: Array = REFINE[_skill]
	var row := HBoxContainer.new()
	var have := _have(r[1])
	row.add_child(UIKit.icon(r[1], 28))
	row.add_child(UIKit.wide(UIKit.label("%s  (you have %d %s)" % [r[0], have, need_name(r[1])], 13, UIKit.TEXT if have >= 2 else UIKit.DIM)))
	var b := UIKit.button("Start", func() -> void:
		close()
		work_requested.emit(_skill, Vector2i.ZERO))
	b.disabled = have < 2
	row.add_child(b)
	if _skill == 9:
		var coal := UIKit.button("With coal (%d)" % _have(COAL), func() -> void:
			close()
			work_requested.emit(9, Vector2i(COAL, 0)))
		coal.tooltip_text = "Half as much steel again, and nothing is spoiled. One coal each time."
		coal.disabled = have < 2 or _have(COAL) < 1
		row.add_child(coal)
	_list.add_child(row)


func _recipe_row(id: int) -> Control:
	var o := GameData.get_object(id)
	var made := int(o["make_item"])
	var b := UIKit.button("", func() -> void:
		_recipe = id
		_refresh(), Color(0.24, 0.18, 0.07) if id == _recipe else UIKit.ROW)
	b.custom_minimum_size = Vector2(0, 34)
	var row := HBoxContainer.new()
	row.set_anchors_and_offsets_preset(Control.PRESET_FULL_RECT, Control.PRESET_MODE_MINSIZE, 4)
	row.mouse_filter = Control.MOUSE_FILTER_IGNORE
	b.add_child(row)
	var can := _can_make(id)
	var known := _known(id)
	row.add_child(UIKit.icon(made, 26))
	row.add_child(UIKit.wide(UIKit.label(need_name(made), 13, UIKit.GOOD if can else UIKit.TEXT if known and not _locked(o) else UIKit.DIM)))
	row.add_child(UIKit.label("can make" if can else "" if known else "no formula" if _skill == 30 else "no drawing", 11, UIKit.GOOD if can else UIKit.DIM))
	row.add_child(UIKit.label("  %3d" % int(o["skill"]), 13, UIKit.DIM if not _locked(o) else UIKit.BAD))
	return b


func _show_recipe() -> void:
	UIKit.clear(_side)
	if _recipe == 0:
		return
	var o := GameData.get_object(_recipe)
	var made_id := int(o["make_item"])
	var made := GameData.get_object(made_id)
	var top := HBoxContainer.new()
	top.add_child(UIKit.icon(made_id, 52))
	var names := VBoxContainer.new()
	var count := int(o.get("make_count", 1))
	names.add_child(UIKit.label(("%d × " % count if count > 1 else "") + need_name(made_id), 16, UIKit.GOLD))
	var what: Array = []
	if int(made.get("max_hit", 0)) > 0:
		what.append("Damage %d-%d" % [int(made["min_hit"]), int(made["max_hit"])])
	if int(made.get("def", 0)) > 0:
		what.append("Defence +%d" % int(made["def"]))
	if int(made.get("level", 0)) > 0:
		what.append("Level %d to use" % int(made["level"]))
	if int(made.get("meal", 0)) > 0:
		what.append("A proper meal")
	if made.has("about"):
		what.append(str(made["about"]))
	if int(made.get("obj_type", 0)) == 56:
		what.append("A part other crafts need")
	var about := UIKit.label(", ".join(what), 12, UIKit.DIM)
	about.autowrap_mode = TextServer.AUTOWRAP_WORD
	about.custom_minimum_size.x = 260
	names.add_child(about)
	top.add_child(names)
	_side.add_child(top)

	_side.add_child(UIKit.label("Needs %s %d" % [_craft_name(_skill), int(o["skill"])], 13, UIKit.BAD if _locked(o) else UIKit.GOOD))
	for n in o["needs"]:
		var have := _have(int(n[0]))
		var row := HBoxContainer.new()
		row.add_child(UIKit.icon(135 if int(n[0]) == -39 else int(n[0]), 24))
		row.add_child(UIKit.wide(UIKit.label(need_name(int(n[0])), 13)))
		row.add_child(UIKit.label("%d / %d" % [have, int(n[1])], 13, UIKit.GOOD if have >= int(n[1]) else UIKit.BAD))
		_side.add_child(row)
		if GameData.get_object(int(n[0])).has("about") and have < int(n[1]):
			_side.add_child(UIKit.label("      %s" % GameData.get_object(int(n[0]))["about"], 11, UIKit.DIM))
		var by := _maker_of(int(n[0]))
		if by != 0 and by != _skill:
			_side.add_child(UIKit.label("      made by: %s" % _craft_name(by), 11, UIKit.DIM))

	var gem := OptionButton.new()
	gem.focus_mode = Control.FOCUS_NONE
	gem.add_item("No gem", 0)
	if takes_quality(made):
		for g in GEMS:
			var spare := _have(g)
			for n in o["needs"]:
				if int(n[0]) == g:
					spare -= int(n[1])
			if spare > 0:
				gem.add_item("Set %s (%d)" % [need_name(g), spare], g)
		_side.add_child(gem)
		var tip := UIKit.label("Good blows, skill to spare and a gem make it Fine, Superior or Masterwork.", 12, UIKit.DIM)
		tip.autowrap_mode = TextServer.AUTOWRAP_WORD
		_side.add_child(tip)
	var go := UIKit.button("Make it", func() -> void:
		close()
		craft_requested.emit(_skill, _recipe, gem.get_selected_id()), UIKit.GREEN, 15)
	go.custom_minimum_size = Vector2(0, 34)
	go.disabled = not _can_make(_recipe)
	_side.add_child(go)
	var why := ""
	if not _known(_recipe):
		why = "You have no %s for this. %s sell them." % ["formula" if _skill == 30 else "drawing", {9: "Blacksmiths", 4: "Woodworkers", 3: "Tailors", 30: "Mages"}.get(_skill, "Shops")]
	elif _level(_skill) < int(o["skill"]) or _locked(o):
		why = "Only for those who chose this craft." if Network.my_craft != _skill and int(o["skill"]) >= FREE else "You need more skill."
	elif go.disabled:
		why = "You are short of material. Other players sell it on the market, at any banker."
	if why != "":
		var l := UIKit.label(why, 12, UIKit.DIM)
		l.autowrap_mode = TextServer.AUTOWRAP_WORD
		_side.add_child(l)


## The craft that makes a part, 0 for things nobody crafts.
func _maker_of(obj: int) -> int:
	if int(GameData.get_object(obj).get("obj_type", 0)) not in [56, 36]:
		return 0
	for k in GameData.objects:
		var o: Dictionary = GameData.objects[k]
		if int(o.get("make_item", 0)) == obj and o.has("needs"):
			for c in CRAFTS:
				if c[2] == int(o["obj_type"]):
					return c[0]
	return 0


func _show_salvage() -> void:
	UIKit.clear(_side)
	var l := UIKit.label("Break crafted gear up for up to half its material, next to the tools of its craft. Nothing else comes back: not the enchantment, not the gem.", 13)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD
	_head.add_child(UIKit.wide(l))
	var made := {}
	for k in GameData.objects:
		var o: Dictionary = GameData.objects[k]
		if o.has("needs"):
			made[int(o["make_item"])] = true
	var any := false
	for i in PlayerState.inventory.size():
		var s: Dictionary = PlayerState.inventory[i]
		if s.is_empty() or s.get("equipped", false) or not made.has(int(s["obj_index"])) or not takes_quality(GameData.get_object(int(s["obj_index"]))):
			continue
		any = true
		var row := HBoxContainer.new()
		row.add_child(UIKit.icon(int(s["obj_index"]), 28))
		row.add_child(UIKit.wide(UIKit.label(GameData.item_name(int(s["obj_index"]), int(s.get("enchant", 0))), 13, GameData.item_color(int(s.get("enchant", 0))))))
		row.add_child(UIKit.button("Break up", func() -> void: Network.send_salvage(i)))
		_list.add_child(row)
	if not any:
		_list.add_child(UIKit.label("You carry nothing that can be broken up.", 13, UIKit.DIM))
