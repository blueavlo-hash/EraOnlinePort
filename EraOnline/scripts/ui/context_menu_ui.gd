class_name ContextMenuUI
extends Node
## Era Online - Right-Click Context Menu
## Shows context-sensitive actions when the player right-clicks a world tile.

signal skill_requested(skill_id: int, tile: Vector2i)
signal examine_requested(char_id: int)
signal walk_requested(tile: Vector2i)
signal pickup_requested(item_id: int)
signal spell_cast_requested(spell_id: int, target_id: int)
signal trade_requested(char_id: int)
signal talk_requested(char_id: int)
signal duel_requested(char_id: int)
signal carry_requested(char_id: int)
signal pickpocket_requested(char_id: int)
signal marry_requested(char_id: int)

var _popup: PopupMenu = null
## Maps popup item index → action dictionary
var _item_actions: Dictionary = {}


func _ready() -> void:
	_popup = PopupMenu.new()
	add_child(_popup)
	_popup.id_pressed.connect(_on_id_pressed)


func show_menu(screen_pos: Vector2, context: Dictionary) -> void:
	_popup.clear()
	_item_actions.clear()

	var tile: Vector2i = context.get("tile", Vector2i.ZERO)
	var npc_ids: Array = context.get("npc_ids", [])
	var ground_item: Dictionary = context.get("ground_item", {})

	var idx := 0

	# Spell casting on nearby NPCs (SINGLE_ENEMY / SINGLE_ALLY spells)
	var target_spells: Array = context.get("target_spells", [])
	for char_id in npc_ids:
		var char_name: String = context.get("npc_names", {}).get(char_id, "NPC")
		for sp_entry in target_spells:
			_popup.add_item("Cast %s on %s" % [sp_entry["name"], char_name], idx)
			_item_actions[idx] = {"action": "cast_spell", "spell_id": sp_entry["id"], "target_id": char_id}
			idx += 1

	# Examine nearby characters
	for char_id in npc_ids:
		var char_name: String = context.get("npc_names", {}).get(char_id, "NPC")
		_popup.add_item("Examine " + char_name, idx)
		_item_actions[idx] = {"action": "examine", "char_id": char_id}
		idx += 1

	# Talk to server NPCs (quest / dialogue)
	for char_id in npc_ids:
		if char_id < 10001:
			continue  # Only server NPCs can be talked to
		var npc_talk_name: String = context.get("npc_names", {}).get(char_id, "NPC")
		_popup.add_item("Talk to " + npc_talk_name, idx)
		_item_actions[idx] = {"action": "talk", "char_id": char_id}
		idx += 1

	# Trade with nearby players (player IDs < 10001, not self)
	var local_id: int = context.get("local_char_id", -1)
	for char_id in npc_ids:
		if char_id >= 10001 or char_id == local_id:
			continue
		var char_name: String = context.get("npc_names", {}).get(char_id, "Player")
		_popup.add_item("Trade with " + char_name, idx)
		_item_actions[idx] = {"action": "trade", "char_id": char_id}
		idx += 1

	# Social actions for nearby players (not self, not NPCs)
	for char_id in npc_ids:
		if char_id >= 10001 or char_id == local_id:
			continue
		var char_name: String = context.get("npc_names", {}).get(char_id, "Player")
		_popup.add_item("Duel " + char_name, idx)
		_item_actions[idx] = {"action": "duel", "char_id": char_id}
		idx += 1
		_popup.add_item("Carry " + char_name, idx)
		_item_actions[idx] = {"action": "carry", "char_id": char_id}
		idx += 1
		_popup.add_item("Pickpocket " + char_name, idx)
		_item_actions[idx] = {"action": "pickpocket", "char_id": char_id}
		idx += 1
		_popup.add_item("Propose to " + char_name, idx)
		_item_actions[idx] = {"action": "marry", "char_id": char_id}
		idx += 1

	# Pick up ground item
	if not ground_item.is_empty():
		var item_name: String = ground_item.get("name", "Item")
		_popup.add_item("Pick Up " + item_name, idx)
		_item_actions[idx] = {"action": "pickup", "tile": tile, "item_id": ground_item.get("id", -1)}
		idx += 1

	# Skills that make sense here: [{label, skill_id, arg}]
	for entry in context.get("skills", []):
		_popup.add_item(entry["label"], idx)
		_item_actions[idx] = {"action": "skill", "skill_id": entry["skill_id"], "tile": entry["arg"]}
		idx += 1

	# Walk Here (always last)
	_popup.add_separator()
	_popup.add_item("Walk Here", idx)
	_item_actions[idx] = {"action": "walk", "tile": tile}

	_popup.popup(Rect2i(int(screen_pos.x), int(screen_pos.y), 0, 0))


func _on_id_pressed(id: int) -> void:
	if not _item_actions.has(id):
		return
	var action: Dictionary = _item_actions[id]
	match action.get("action", ""):
		"examine":
			examine_requested.emit(action["char_id"])
		"skill":
			var tile: Vector2i = action["tile"]
			skill_requested.emit(action["skill_id"], tile)
		"walk":
			walk_requested.emit(action["tile"])
		"pickup":
			pickup_requested.emit(action["item_id"])
		"cast_spell":
			spell_cast_requested.emit(action["spell_id"], action["target_id"])
		"trade":
			trade_requested.emit(action["char_id"])
		"talk":
			talk_requested.emit(action["char_id"])
		"duel":
			duel_requested.emit(action["char_id"])
		"carry":
			carry_requested.emit(action["char_id"])
		"pickpocket":
			pickpocket_requested.emit(action["char_id"])
		"marry":
			marry_requested.emit(action["char_id"])
