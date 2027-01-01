class_name InventoryUI
extends CanvasLayer
## The bag (I): you and what you wear on the left, what you carry on the right.
## Everything can be dragged: within the bag, onto you, onto the number keys at
## the bottom of the screen, or out of the window to drop it. A double click does
## the obvious thing and a right click lists the rest.

signal opened()
signal enchant_requested(slot: int, item_name: String, enchant_level: int)

const CELL := 60
const COLUMNS := 5
const PLACES := [["helmet", "Head"], ["armor", "Body"], ["boots", "Feet"], ["necklace", "Neck"], ["weapon", "Weapon"], ["shield", "Shield"]]
const ENCHANT_DUST := 9       # object type used for enchanting (handlers.go)

## Returns {body, head, weapon, shield} for the figure; set by the world.
var looks := Callable()

var _window: PanelContainer = null
var _cells: Array[Cell] = []
var _figure: Figure = null
var _numbers: Label = null
var _count: Label = null
var _gold: Label = null
var _menu: ContextMenuUI = null
var _tip: PanelContainer = null
var _tip_box: VBoxContainer = null
var _tip_slot := -1
var _ask: PanelContainer = null
var _moving := false
var _mouse := Vector2.ZERO
var _held := {}          # what is being dragged


## One place for a thing: in the bag, or worn.
class Cell extends Panel:
	var slot := 0
	var name_of_place := ""
	var ui: InventoryUI = null
	var icon: TextureRect = null
	var amount: Label = null
	var empty: Label = null
	var better: Label = null
	var hot := false

	func _init(owner_ui: InventoryUI, index: int, place := "") -> void:
		ui = owner_ui
		slot = index
		name_of_place = place
		custom_minimum_size = Vector2(CELL, CELL)
		mouse_filter = Control.MOUSE_FILTER_STOP
		empty = UIKit.label(place, 11, Color(UIKit.DIM, 0.65))
		empty.set_anchors_preset(Control.PRESET_FULL_RECT)
		empty.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
		empty.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
		icon = UIKit.icon(0, 0)
		amount = _corner(Control.PRESET_BOTTOM_WIDE, HORIZONTAL_ALIGNMENT_RIGHT, Color.WHITE)
		better = _corner(Control.PRESET_TOP_WIDE, HORIZONTAL_ALIGNMENT_RIGHT, UIKit.GOOD)
		for c: Control in [empty, icon, amount, better]:
			c.mouse_filter = Control.MOUSE_FILTER_IGNORE
			add_child(c)
		mouse_entered.connect(func() -> void:
			hot = true
			fill()
			ui.show_tip(slot))
		mouse_exited.connect(func() -> void:
			hot = false
			fill()
			ui.hide_tip())
		fill()

	func _corner(where: int, side: int, col: Color) -> Label:
		var l := UIKit.label("", 12, col)
		l.set_anchors_and_offsets_preset(where, Control.PRESET_MODE_MINSIZE, 3)
		l.grow_vertical = Control.GROW_DIRECTION_BEGIN if where == Control.PRESET_BOTTOM_WIDE else Control.GROW_DIRECTION_END
		l.horizontal_alignment = side
		l.add_theme_color_override("font_outline_color", Color.BLACK)
		l.add_theme_constant_override("outline_size", 4)
		return l

	func fill() -> void:
		var it: Dictionary = PlayerState.inventory[slot]
		empty.visible = it.is_empty()
		icon.visible = not it.is_empty()
		amount.text = ""
		better.text = ""
		var edge := Color(UIKit.BORDER, 0.55)
		var back := Color(0.04, 0.03, 0.02)
		if not it.is_empty():
			var obj: int = it["obj_index"]
			icon.texture = UIKit.picture(obj)
			if icon.texture != null:       # as large as fits, but small things stay smaller
				var real := icon.texture.get_size()
				icon.size = real * minf(2.0, (CELL - 14) / maxf(real.x, real.y))
				icon.position = ((Vector2(CELL, CELL) - icon.size) / 2).floor()
			if int(it["amount"]) > 1:
				amount.text = str(it["amount"]) if int(it["amount"]) < 10000 else "%dk" % (int(it["amount"]) / 1000)
			var made := int(it.get("enchant", 0))
			var gear := PlayerState.place_of(obj) != ""
			icon.modulate = Color.WHITE
			if gear and made > 0:
				edge = GameData.item_color(made) if made >= 16 else UIKit.GOLD
				back = Color(edge.darkened(0.8), 1)
				if made & 15 > 0:
					amount.text = "+%d" % (made & 15)
			if gear and slot < PlayerState.MAX_SLOTS:
				if PlayerState.cannot_wear(obj) != "":
					icon.modulate = Color(1, 0.55, 0.5, 0.75)
				elif PlayerState.worth_wearing(slot):
					better.text = "▲"
		if hot:
			edge = UIKit.GOLD
			back = back.lightened(0.10)
		add_theme_stylebox_override("panel", UIKit.box(back, edge, 2 if hot else 1, 4))

	func _gui_input(e: InputEvent) -> void:
		var mb := e as InputEventMouseButton
		if mb == null or not mb.pressed or PlayerState.inventory[slot].is_empty():
			return
		if mb.button_index == MOUSE_BUTTON_LEFT and mb.double_click:
			ui.hide_tip()
			ui.default_action(slot)
		elif mb.button_index == MOUSE_BUTTON_RIGHT:
			ui.hide_tip()
			ui.open_menu(slot, mb.global_position)

	func _get_drag_data(_at: Vector2) -> Variant:
		var it: Dictionary = PlayerState.inventory[slot]
		if it.is_empty():
			return null
		ui.hide_tip()
		var n := int(it["amount"])
		if Input.is_key_pressed(KEY_SHIFT) and n > 1:
			n = n / 2
		var held := Control.new()
		var pic := icon.duplicate() as TextureRect
		pic.position = -pic.size / 2
		held.add_child(pic)
		if n > 1:
			var l := UIKit.label(str(n), 12, Color.WHITE)
			l.position = Vector2(8, 8)
			held.add_child(l)
		set_drag_preview(held)
		ui._held = {"bag_slot": slot, "amount": n if n < int(it["amount"]) else 0, "obj": it["obj_index"]}
		return ui._held

	func _can_drop_data(_at: Vector2, data: Variant) -> bool:
		if not (data is Dictionary and data.has("bag_slot")):
			return false
		return slot < PlayerState.MAX_SLOTS or PlayerState.place_slot(PlayerState.place_of(data["obj"])) == slot

	func _drop_data(_at: Vector2, data: Variant) -> void:
		PlayerState.move_item(data["bag_slot"], slot, data["amount"])


## You, as others see you.
class Figure extends Control:
	var ui: InventoryUI = null

	func _init(owner_ui: InventoryUI) -> void:
		ui = owner_ui
		texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST

	func _draw() -> void:
		draw_style_box(UIKit.box(Color(0.10, 0.08, 0.05), Color(UIKit.BORDER, 0.5), 1, 4), Rect2(Vector2.ZERO, size))
		if not ui.looks.is_valid():
			return
		var l: Dictionary = ui.looks.call()
		if l.is_empty():
			return
		draw_set_transform(Vector2(size.x / 2, size.y - 22), 0, Vector2(3, 3))
		draw_circle(Vector2(0, -1), 9, Color(0, 0, 0, 0.25))
		var body := GameData.get_body(l["body"])
		_piece(GameData.get_body_walk_grh(l["body"], 2), Vector2.ZERO)
		if not body.get("own_head", false):
			_piece(GameData.get_head_grh(l["head"], 2), Vector2(body.get("head_offset_x", 0), body.get("head_offset_y", 0)))
		_piece(GameData.get_shield_walk_grh(l["shield"], 2), Vector2.ZERO)
		_piece(GameData.get_weapon_walk_grh(l["weapon"], 2), Vector2.ZERO)

	func _piece(grh: int, at: Vector2) -> void:
		var fd := GameData.get_grh_frame(grh, 0) if grh > 0 else {}
		if fd.is_empty():
			return
		var tex := UIKit._tex.get_texture(int(fd.get("file_num", 0)))
		if tex != null:
			var s := Vector2(fd.get("pixel_width", 32), fd.get("pixel_height", 32))
			draw_texture_rect_region(tex, Rect2(at + Vector2(-floorf(s.x / 2), -s.y), s), Rect2(Vector2(fd.get("sx", 0), fd.get("sy", 0)), s))


func _ready() -> void:
	layer = 20
	_build()
	_window.visible = false
	PlayerState.inventory_changed.connect(_refresh)
	PlayerState.stats_changed.connect(_refresh_numbers)


func _build() -> void:
	_window = PanelContainer.new()
	var style := UIKit.box(UIKit.BG, UIKit.BORDER, 2, 5)
	style.set_content_margin_all(12)
	style.shadow_color = Color(0, 0, 0, 0.45)
	style.shadow_size = 8
	_window.add_theme_stylebox_override("panel", style)
	_window.position = Vector2(330, 130)
	_window.mouse_filter = Control.MOUSE_FILTER_STOP
	add_child(_window)
	var all := VBoxContainer.new()
	all.add_theme_constant_override("separation", 10)
	_window.add_child(all)

	var head := HBoxContainer.new()
	head.mouse_default_cursor_shape = Control.CURSOR_MOVE
	head.gui_input.connect(_drag_window)
	head.add_child(UIKit.wide(UIKit.label("Inventory", 18, UIKit.GOLD)))
	head.add_child(UIKit.button(" Sort ", func() -> void: Network.send_sort_bag()))
	head.add_child(UIKit.button(" X ", toggle))
	all.add_child(head)

	var halves := HBoxContainer.new()
	halves.add_theme_constant_override("separation", 20)
	all.add_child(halves)
	_cells.resize(PlayerState.INV_SLOTS)

	# You.
	var you := VBoxContainer.new()
	you.add_theme_constant_override("separation", 8)
	halves.add_child(you)
	var doll := HBoxContainer.new()
	doll.add_theme_constant_override("separation", 8)
	you.add_child(doll)
	var left := VBoxContainer.new()
	var right := VBoxContainer.new()
	for i in PLACES.size():
		var at := PlayerState.place_slot(PLACES[i][0])
		_cells[at] = Cell.new(self, at, PLACES[i][1])
		(left if i < 3 else right).add_child(_cells[at])
	_figure = Figure.new(self)
	_figure.custom_minimum_size = Vector2(118, 0)
	doll.add_child(left)
	doll.add_child(_figure)
	doll.add_child(right)
	_numbers = UIKit.label("", 13)
	_numbers.add_theme_constant_override("line_spacing", 4)
	you.add_child(_numbers)

	# The bag.
	var bag := VBoxContainer.new()
	bag.add_theme_constant_override("separation", 8)
	halves.add_child(bag)
	var grid := GridContainer.new()
	grid.columns = COLUMNS
	grid.add_theme_constant_override("h_separation", 4)
	grid.add_theme_constant_override("v_separation", 4)
	for i in PlayerState.MAX_SLOTS:
		_cells[i] = Cell.new(self, i)
		grid.add_child(_cells[i])
	bag.add_child(grid)
	var foot := HBoxContainer.new()
	_gold = UIKit.label("", 14, UIKit.GOLD)
	foot.add_child(UIKit.wide(_gold))
	_count = UIKit.label("", 13, UIKit.DIM)
	foot.add_child(_count)
	bag.add_child(foot)
	all.add_child(UIKit.label("Double-click to use or wear. Drag out of the window to drop, or onto a number key. Hold Shift for half a pile.", 11, UIKit.DIM))

	_tip = PanelContainer.new()
	var ts := UIKit.box(Color(0.03, 0.025, 0.015, 0.98), UIKit.BORDER, 1, 4)
	ts.set_content_margin_all(9)
	_tip.add_theme_stylebox_override("panel", ts)
	_tip.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tip.visible = false
	_tip_box = VBoxContainer.new()
	_tip_box.add_theme_constant_override("separation", 1)
	_tip_box.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tip.add_child(_tip_box)
	add_child(_tip)

	_menu = ContextMenuUI.new()
	add_child(_menu)
	_menu.layer = 30


func close() -> void:
	if _window.visible:
		toggle()


func toggle() -> void:
	_window.visible = not _window.visible
	if _window.visible:
		opened.emit()
	hide_tip()
	_close_ask()
	_menu.visible = false
	if _window.visible:
		_refresh()


func _refresh() -> void:
	if not _window.visible:
		return
	for c in _cells:
		c.fill()
	var used := 0
	for i in PlayerState.MAX_SLOTS:
		used += int(not PlayerState.inventory[i].is_empty())
	_count.text = "%d of %d" % [used, PlayerState.MAX_SLOTS]
	_count.add_theme_color_override("font_color", UIKit.BAD if used == PlayerState.MAX_SLOTS else UIKit.DIM)
	_refresh_numbers()
	if _tip_slot >= 0:
		show_tip(_tip_slot)


func _refresh_numbers() -> void:
	if not _window.visible:
		return
	var s: Dictionary = PlayerState.stats
	_numbers.text = "Damage  %d to %d\nDefence  %d\nEvade  %d%%" % [s["min_hit"], s["max_hit"], s["def"], s.get("evade", 0)]
	_gold.text = UIKit.gold(int(s["gold"])) + " gold"
	_figure.queue_redraw.call_deferred()


func _drag_window(e: InputEvent) -> void:
	if e is InputEventMouseButton and e.button_index == MOUSE_BUTTON_LEFT:
		_moving = e.pressed
	elif e is InputEventMouseMotion and _moving:
		var room := get_viewport().get_visible_rect().size
		_window.position = (_window.position + e.relative).clamp(Vector2(-200, 0), room - Vector2(200, 60))


func _input(event: InputEvent) -> void:
	if event is InputEventMouse:
		_mouse = event.position


func _unhandled_key_input(event: InputEvent) -> void:
	if _window.visible and event.is_pressed() and event.physical_keycode == KEY_ESCAPE:
		if _ask != null:
			_close_ask()
		else:
			toggle()
		get_viewport().set_input_as_handled()


## Let go outside every window: drop it on the ground.
func _notification(what: int) -> void:
	if what != NOTIFICATION_DRAG_END or _window == null or not _window.visible:
		return
	var vp := get_viewport()
	var data := _held
	_held = {}
	if data.is_empty() or vp.gui_is_drag_successful():
		return
	var at := _mouse
	if _window.get_global_rect().has_point(at) or at.y > vp.get_visible_rect().size.y - 84:
		return
	_drop(data["bag_slot"], data["amount"])


# ---------------------------------------------------------------- what can be done

## What a double click does.
func default_action(slot: int) -> void:
	if _trading() and slot < PlayerState.MAX_SLOTS:
		Network.send_trade_offer(slot)
		return
	PlayerState.use_slot(slot)


func _trading() -> bool:
	var t := get_parent().get("_trade_ui") as CanvasLayer
	return t != null and t.visible


func open_menu(slot: int, at: Vector2) -> void:
	var it: Dictionary = PlayerState.inventory[slot]
	var obj: int = it["obj_index"]
	var made := int(it.get("enchant", 0))
	var n := int(it["amount"])
	var gear := PlayerState.place_of(obj) != ""
	var first := []
	if slot >= PlayerState.MAX_SLOTS:
		first.append({"text": "Take off", "do": PlayerState.use_slot.bind(slot)})
	else:
		if _trading():
			first.append({"text": "Offer in the trade", "tone": "good", "do": Network.send_trade_offer.bind(slot)})
		if gear and PlayerState.cannot_wear(obj) == "":
			first.append({"text": "Wield" if PlayerState.place_of(obj) == "weapon" else "Wear", "do": PlayerState.use_slot.bind(slot)})
		elif PlayerState.use_word(obj) != "":
			first.append({"text": PlayerState.use_word(obj), "do": PlayerState.use_slot.bind(slot)})
	var more := []
	if gear and (made & 15) < 4 and _carries_dust():
		more.append({"text": "Enchant ...", "do": func() -> void: enchant_requested.emit(slot, GameData.item_name(obj, made), made & 15)})
	if gear or PlayerState.use_word(obj) != "":
		more.append({"text": "Put on a number key ...", "do": _pick_key.bind(obj, at)})
	var last := []
	if slot < PlayerState.MAX_SLOTS:
		if n > 1:
			if PlayerState.free_slot() >= 0:
				more.append({"text": "Split ...", "do": _how_many.bind("Split off", n - 1, n / 2, func(k: int) -> void:
					PlayerState.move_item(slot, PlayerState.free_slot(), k))})
			last.append({"text": "Drop some ...", "do": _how_many.bind("Drop", n, 1, func(k: int) -> void: _drop(slot, k))})
		last.append({"text": "Drop" if n == 1 else "Drop all %d" % n, "tone": "bad", "do": _drop.bind(slot, 0)})
	_menu.show_menu(at, GameData.item_name(obj, made), "", [{"title": "", "items": first}, {"title": "", "items": more}, {"title": "", "items": last}])


func _carries_dust() -> bool:
	return PlayerState.inventory.any(func(s: Dictionary) -> bool:
		return not s.is_empty() and int(GameData.get_object(s["obj_index"]).get("obj_type", 0)) == ENCHANT_DUST)


func _pick_key(obj: int, at: Vector2) -> void:
	var keys := []
	for i in 10:
		var on = PlayerState.get_unified_hotbar_slot(i)
		keys.append({"text": "%d   %s" % [(i + 1) % 10, PlayerState.hotbar_name(on)], "do": PlayerState.set_unified_hotbar_slot.bind(i, "item", obj)})
	_menu.show_menu(at, "Which key?", "", [{"title": "", "items": keys}])


## Drop things, asking first about anything somebody took trouble over.
func _drop(slot: int, amount: int) -> void:
	var it: Dictionary = PlayerState.inventory[slot]
	if it.is_empty():
		return
	if slot >= PlayerState.MAX_SLOTS:
		Network.on_server_msg.emit("Take it off first.")
		return
	var go := Network.send_drop.bind(slot, mini(amount if amount > 0 else int(it["amount"]), 65535))
	if int(it.get("enchant", 0)) > 0:
		_menu.show_menu(_mouse, "Drop it here?", "Anybody can pick it up.",
				[{"title": "", "items": [{"text": "Keep it", "do": func() -> void: pass}, {"text": "Drop " + GameData.item_name(it["obj_index"], it["enchant"]), "tone": "bad", "do": go}]}])
	else:
		go.call()


func _how_many(what: String, most: int, first: int, then: Callable) -> void:
	_close_ask()
	_ask = PanelContainer.new()
	var st := UIKit.box(UIKit.BG, UIKit.GOLD, 2, 5)
	st.set_content_margin_all(10)
	_ask.add_theme_stylebox_override("panel", st)
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 8)
	_ask.add_child(row)
	row.add_child(UIKit.label(what, 14, UIKit.GOLD))
	var box := UIKit.number(maxi(1, first), 1, most)
	row.add_child(box)
	row.add_child(UIKit.label("of %d" % most, 12, UIKit.DIM))
	var ok := func(_t := "") -> void:
		box.apply()
		var k := int(box.value)
		_close_ask()
		then.call(k)
	row.add_child(UIKit.button("OK", ok, UIKit.GREEN))
	row.add_child(UIKit.button("Cancel", _close_ask))
	add_child(_ask)
	_ask.position = _window.position + (_window.size - _ask.get_combined_minimum_size()) / 2
	box.get_line_edit().text_submitted.connect(ok, CONNECT_DEFERRED)
	box.get_line_edit().grab_focus()
	box.get_line_edit().select_all()


func _close_ask() -> void:
	if _ask != null:
		_ask.queue_free()
		_ask = null


# ---------------------------------------------------------------- what a thing is

func hide_tip() -> void:
	_tip_slot = -1
	_tip.visible = false


func show_tip(slot: int) -> void:
	var it: Dictionary = PlayerState.inventory[slot]
	if it.is_empty() or get_viewport().gui_is_dragging() or _menu.visible:
		hide_tip()
		return
	_tip_slot = slot
	UIKit.clear(_tip_box)
	var obj: int = it["obj_index"]
	var made := int(it.get("enchant", 0))
	var o := GameData.get_object(obj)
	var place := PlayerState.place_of(obj)
	_line(UIKit.cap(GameData.item_name(obj, made)), 15, GameData.item_color(made) if place != "" and made >= 16 else UIKit.GOLD)
	var worn: Dictionary = PlayerState.inventory[PlayerState.place_slot(place)] if place != "" else {}
	var beside := slot < PlayerState.MAX_SLOTS and not worn.is_empty()
	if place != "":
		_line({"weapon": "Weapon", "shield": "Shield", "helmet": "Worn on the head", "armor": "Worn on the body", "boots": "Worn on the feet", "necklace": "Worn round the neck"}[place], 11, UIKit.DIM)
		var a := PlayerState.gear_numbers(obj, made)
		var b := PlayerState.gear_numbers(worn["obj_index"], int(worn.get("enchant", 0))) if beside else {"min": 0, "max": 0, "def": 0}
		if int(a["max"]) > 0:
			_compare("Damage %d to %d" % [a["min"], a["max"]], int(a["min"]) + int(a["max"]) - int(b["min"]) - int(b["max"]), beside, 0.5)
		if int(a["def"]) > 0 or int(b["def"]) > 0:
			_compare("Defence %d" % a["def"], int(a["def"]) - int(b["def"]), beside)
		if int(o.get("range", 0)) > 1:
			_line("Reaches %d steps" % int(o["range"]), 12)
		if int(o.get("night_sight", 0)) > 0:
			_line("See further at night", 12)
		if int(o.get("level", 0)) > 1:
			_line("Level %d" % int(o["level"]), 12, UIKit.DIM if int(PlayerState.stats["level"]) >= int(o["level"]) else UIKit.BAD)
		if not PlayerState.class_may_use(o):
			_line("Your class cannot use this", 12, UIKit.BAD)
	else:
		var what := UIKit.stats(obj)
		if what != "":
			_line(what, 12)
	if int(it["amount"]) > 1:
		_line("%d of them" % int(it["amount"]), 12, UIKit.DIM)
	if int(o.get("value", 0)) > 0:
		_line("Worth %s gold" % UIKit.gold(int(o["value"])), 12, UIKit.DIM)
	if beside:
		_line("Wearing: " + GameData.item_name(worn["obj_index"], int(worn.get("enchant", 0))), 11, UIKit.DIM)
	_tip.visible = true
	_tip.reset_size()
	var size := _tip.get_combined_minimum_size()
	var cell := _cells[slot].get_global_rect()
	var room := get_viewport().get_visible_rect().size
	var x := cell.end.x + 8
	if x + size.x > room.x:
		x = cell.position.x - size.x - 8
	_tip.position = Vector2(x, clampf(cell.position.y, 4, room.y - size.y - 4))


func _line(text: String, size := 12, col := UIKit.TEXT) -> void:
	var l := UIKit.label(text, size, col)
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	if text.length() > 40:
		l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
		l.custom_minimum_size = Vector2(260, 0)
	_tip_box.add_child(l)


func _compare(text: String, diff: int, beside: bool, unit := 1.0) -> void:
	if beside and diff != 0:
		var d := diff * unit
		text += "   (%s%s)" % ["+" if d > 0 else "", str(int(d)) if d == floorf(d) else "%.1f" % d]
	_line(text, 13, UIKit.TEXT if not beside or diff == 0 else UIKit.GOOD if diff > 0 else UIKit.BAD)
