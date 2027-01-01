class_name PetsUI
extends CanvasLayer
## The animals you keep: names, health, training, and what to tell them.

const SIZE := Vector2(620, 500)
const FREE_COLOR := Color(0.42, 0.14, 0.12)

var _list: VBoxContainer = null
var _sure := -1          # the one you are asked about before it is set free
var _naming := -1


func _ready() -> void:
	layer = 13
	visible = false
	Network.on_pets.connect(func() -> void:
		if visible and _naming < 0:
			_fill())


func toggle() -> void:
	if visible:
		close()
	else:
		open()


func open(naming := -1) -> void:
	_sure = -1
	_naming = naming
	UIKit.clear(self)
	var all := UIKit.window(self, "Your animals", SIZE, close)
	_list = UIKit.scroller(all, Vector2(SIZE.x - 30, SIZE.y - 90))
	_list.add_theme_constant_override("separation", 10)
	visible = true
	_fill()


func close() -> void:
	visible = false
	_naming = -1


func _unhandled_key_input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed and event.physical_keycode == KEY_ESCAPE:
		close()
		get_viewport().set_input_as_handled()


func _fill() -> void:
	UIKit.clear(_list)
	for i in Network.pets.size():
		_list.add_child(_row(i, Network.pets[i]))
	var left: int = Network.pet_room - Network.pets.size()
	var hint := "You have room for %d more. " % left if left > 0 else "You have no room for more. "
	hint += "Right-click an animal and choose Tame, or buy one from the stable keeper outside the west gate."
	var l := UIKit.label(hint, 13, UIKit.DIM)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	_list.add_child(l)


func _row(i: int, pet: Dictionary) -> Control:
	var kind: Dictionary = GameData.pet_kind(pet["species"])
	var card := PanelContainer.new()
	card.add_theme_stylebox_override("panel", UIKit.box(Color(0.10, 0.09, 0.08, 0.9), UIKit.BORDER, 1, 4))
	var line := HBoxContainer.new()
	line.add_theme_constant_override("separation", 12)
	card.add_child(line)
	line.add_child(UIKit.icon(int(kind.get("obj", 0)), 56))
	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 5)
	line.add_child(UIKit.wide(v))

	var top := HBoxContainer.new()
	top.add_theme_constant_override("separation", 6)
	v.add_child(top)
	if _naming == i:
		var box := LineEdit.new()
		box.text = pet["name"]
		box.max_length = 16
		box.custom_minimum_size = Vector2(200, 28)
		top.add_child(box)
		var save := func(_t := "") -> void:
			Network.send_pet(Network.Pet.RENAME, i, box.text)
			_naming = -1
			_fill()
		box.text_submitted.connect(save)
		top.add_child(UIKit.button("Save", func() -> void: save.call(), UIKit.GREEN, 13))
		box.ready.connect(func() -> void:
			box.grab_focus()
			box.select_all())
	else:
		top.add_child(UIKit.label(pet["name"], 16, UIKit.GOLD))
		top.add_child(UIKit.button("Rename", func() -> void:
			_naming = i
			_fill(), UIKit.BTN, 11))
	var what: String = "%s, level %d" % [kind.get("name", "Animal"), pet["level"]]
	var spare := UIKit.wide(UIKit.label(what, 13))
	(spare as Label).horizontal_alignment = HORIZONTAL_ALIGNMENT_RIGHT
	top.add_child(spare)

	var secs := int((int(pet["down"]) - Time.get_ticks_msec()) / 1000.0)
	var hurt := secs > 0
	v.add_child(_bar(pet["hp"], pet["max_hp"], Color(0.62, 0.16, 0.13), "Recovering, about %d min" % ceili(secs / 60.0) if hurt else "Health %d / %d" % [pet["hp"], pet["max_hp"]]))
	if pet["level"] < 20:
		v.add_child(_bar(pet["xp"], pet["need"], Color(0.45, 0.36, 0.12), "Training %d / %d" % [pet["xp"], pet["need"]]))

	var does := HFlowContainer.new()
	does.add_theme_constant_override("h_separation", 5)
	does.add_theme_constant_override("v_separation", 5)
	v.add_child(does)
	if _sure == i:
		does.add_child(UIKit.label("Set %s free for good?" % pet["name"], 13))
		does.add_child(UIKit.button("Yes, let it go", func() -> void:
			_sure = -1
			Network.send_pet(Network.Pet.FREE, i), FREE_COLOR))
		does.add_child(UIKit.button("No, keep it", func() -> void:
			_sure = -1
			_fill(), UIKit.GREEN))
		return card
	var order := func(text: String, command: int, color := UIKit.BTN) -> void:
		does.add_child(UIKit.button(text, func() -> void: Network.send_pet(command, i), color))
	if not hurt:
		if kind.has("ride"):
			order.call("Dismount" if pet["riding"] else "Ride", Network.Pet.RIDE, UIKit.GREEN)
		if not pet["riding"]:
			order.call("Send to rest" if pet["out"] else "Call", Network.Pet.CALL, UIKit.BTN if pet["out"] else UIKit.GREEN)
		order.call("Feed", Network.Pet.FEED)
	order.call("Follow me" if pet["stay"] else "Wait here", Network.Pet.STAY)
	order.call("Fight for me" if pet["peaceful"] else "Stay out of fights", Network.Pet.PEACE)
	if not hurt:
		order.call("Put on a lead", Network.Pet.LEAD)
	does.add_child(UIKit.button("Set free", func() -> void:
		_sure = i
		_fill(), FREE_COLOR))
	return card


func _bar(value: int, most: int, color: Color, text: String) -> Control:
	var b := ProgressBar.new()
	b.max_value = maxi(1, most)
	b.value = value
	b.show_percentage = false
	b.custom_minimum_size = Vector2(0, 17)
	b.add_theme_stylebox_override("background", UIKit.box(Color(0.04, 0.04, 0.04), UIKit.BORDER, 1, 2))
	b.add_theme_stylebox_override("fill", UIKit.box(color, Color(0, 0, 0, 0), 0, 2))
	var l := UIKit.label(text, 11)
	l.set_anchors_preset(Control.PRESET_FULL_RECT)
	l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	b.add_child(l)
	return b
