class_name QuestDialogUI
extends CanvasLayer
## What a person says when they have work for you, or pay you for it.

signal accepted(quest_id: int)
signal turned_in(quest_id: int)
signal declined()

const WIDTH := 460.0

var _quest_id := 0
var _turnin := false


func _ready() -> void:
	layer = 12
	visible = false


func show_offer(npc_name: String, quest_id: int, quest_name: String,
		desc: String, objectives: Array, rewards: Dictionary) -> void:
	_turnin = false
	_show(npc_name, quest_id, quest_name, desc, objectives, rewards)


func show_turnin(npc_name: String, quest_id: int, quest_name: String, rewards: Dictionary) -> void:
	_turnin = true
	_show(npc_name, quest_id, quest_name, "You have done what was asked. Here is what you were promised.", [], rewards)


func _show(npc_name: String, quest_id: int, quest_name: String, desc: String, objectives: Array, rewards: Dictionary) -> void:
	_quest_id = quest_id
	UIKit.clear(self)
	var all := UIKit.window(self, quest_name, Vector2(WIDTH, 0), _refuse)
	all.add_child(UIKit.label(npc_name.left(1).to_upper() + npc_name.substr(1), 12, UIKit.DIM))
	all.add_child(_text("\"" + desc + "\"", 14, UIKit.TEXT))
	if not objectives.is_empty():
		all.add_child(UIKit.label("To do", 12, UIKit.GOLD))
		for o: Dictionary in objectives:
			var n := int(o.get("required", 1))
			all.add_child(_text("•  " + str(o.get("label", "")) + ("" if n <= 1 else "  (%d)" % n), 13, UIKit.TEXT))
	all.add_child(UIKit.label("Reward", 12, UIKit.GOLD))
	all.add_child(reward_row(rewards, 30))
	var row := HBoxContainer.new()
	row.alignment = BoxContainer.ALIGNMENT_END
	row.add_theme_constant_override("separation", 8)
	var no := UIKit.button("Later" if _turnin else "Not now", _refuse, UIKit.BTN, 14)
	var yes := UIKit.button("Take the reward" if _turnin else "I'll do it", _agree, UIKit.GREEN, 14)
	for b: Button in [no, yes]:
		b.custom_minimum_size = Vector2(130, 32)
		row.add_child(b)
	all.add_child(row)
	visible = true
	# The text has to wrap before the height is known.
	var panel := all.get_parent() as PanelContainer
	await get_tree().process_frame
	if is_instance_valid(panel):
		panel.reset_size()
		panel.position = ((get_viewport().get_visible_rect().size - panel.size) / 2.0 - Vector2(0, 20)).floor()


static func _text(s: String, size: int, col: Color) -> Label:
	var l := UIKit.label(s, size, col)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	l.custom_minimum_size = Vector2(WIDTH - 30, 0)
	return l


## Gold, experience and things, with their pictures.
static func reward_row(rewards: Dictionary, size := 26) -> HFlowContainer:
	var row := HFlowContainer.new()
	row.add_theme_constant_override("h_separation", 12)
	if int(rewards.get("gold", 0)) > 0:
		row.add_child(UIKit.label(UIKit.gold(int(rewards["gold"])) + " gold", 13, UIKit.GOLD))
	if int(rewards.get("xp", 0)) > 0:
		row.add_child(UIKit.label(UIKit.gold(int(rewards["xp"])) + " experience", 13, UIKit.GOOD))
	for it: Dictionary in rewards.get("items", []):
		var box := HBoxContainer.new()
		box.add_child(UIKit.icon(int(it["obj_index"]), size))
		var n := int(it.get("amount", 1))
		box.add_child(UIKit.label(("%d x " % n if n > 1 else "") + str(GameData.get_object(int(it["obj_index"])).get("name", "")), 13))
		row.add_child(box)
	return row


func hide_dialog() -> void:
	visible = false


func _agree() -> void:
	hide_dialog()
	if _turnin:
		turned_in.emit(_quest_id)
	else:
		accepted.emit(_quest_id)


func _refuse() -> void:
	hide_dialog()
	declined.emit()


func _input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed and event.keycode == KEY_ESCAPE:
		_refuse()
		get_viewport().set_input_as_handled()
