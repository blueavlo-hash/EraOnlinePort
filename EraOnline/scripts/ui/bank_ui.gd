class_name BankUI
extends CanvasLayer
## The bank: your pack on the left, the vault on the right, gold below.

signal market_requested

const SIZE := Vector2(760, 540)

var _npc_id := 0
var _vault: Array = []          # {slot, obj_index, amount, enchant}
var _bank_gold := 0
var _pack: VBoxContainer = null
var _store: VBoxContainer = null
var _purse: Label = null
var _sum: LineEdit = null


func _ready() -> void:
	layer = 13   # above the chat and the HUD
	visible = false
	Network.on_bank_contents.connect(func(items: Array, gold: int) -> void:
		_vault = items
		_bank_gold = gold
		_fill())
	PlayerState.inventory_changed.connect(_fill)
	PlayerState.stats_changed.connect(_fill)


func open(npc_id: int) -> void:
	_npc_id = npc_id
	UIKit.clear(self)
	var all := UIKit.window(self, "Bank of Andoria", SIZE, _close)
	var market := UIKit.button("  To the market", func() -> void:
		_close()
		market_requested.emit(), UIKit.GREEN, 14)
	var head := all.get_child(0)
	head.add_child(market)
	head.move_child(market, 1)
	var halves := HBoxContainer.new()
	halves.add_theme_constant_override("separation", 14)
	halves.size_flags_vertical = Control.SIZE_EXPAND_FILL
	all.add_child(halves)
	for side in 2:
		var v := VBoxContainer.new()
		v.add_child(UIKit.label(["Your pack", "In the vault"][side], 14, UIKit.GOLD))
		halves.add_child(UIKit.wide(v))
		var list := UIKit.scroller(v, Vector2(SIZE.x / 2.0 - 30, SIZE.y - 160))
		if side == 0:
			_pack = list
		else:
			_store = list
	var foot := HBoxContainer.new()
	foot.add_theme_constant_override("separation", 8)
	_purse = UIKit.label("", 14, UIKit.GOLD)
	foot.add_child(UIKit.wide(_purse))
	_sum = LineEdit.new()
	_sum.placeholder_text = "Gold"
	_sum.custom_minimum_size = Vector2(90, 30)
	foot.add_child(_sum)
	foot.add_child(UIKit.button("Put in", _gold.bind(true), UIKit.GREEN, 13))
	foot.add_child(UIKit.button("Take out", _gold.bind(false), UIKit.BTN, 13))
	all.add_child(foot)
	visible = true
	_fill()
	Network.send_bank_open(npc_id)


func _unhandled_key_input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed and event.physical_keycode == KEY_ESCAPE:
		_close()
		get_viewport().set_input_as_handled()


func _close() -> void:
	visible = false


func _fill() -> void:
	if not visible or _pack == null:
		return
	_purse.text = "You carry %s gold, the bank keeps %s" % [UIKit.gold(int(PlayerState.stats.get("gold", 0))), UIKit.gold(_bank_gold)]
	UIKit.clear(_pack)
	for i in PlayerState.inventory.size():
		var s: Dictionary = PlayerState.inventory[i]
		if not s.is_empty() and not s.get("equipped", false):
			_row(_pack, s).add_child(UIKit.button("Put in", Network.send_bank_deposit.bind(i), UIKit.GREEN))
	UIKit.clear(_store)
	for s: Dictionary in _vault:
		var row := _row(_store, s)
		var n := int(s.get("amount", 1))
		var slot := int(s.get("slot", 0))
		if n > 1:
			var many := UIKit.number(n, 1, n, 74)
			row.add_child(many)
			row.add_child(UIKit.button("Take", func() -> void: Network.send_bank_withdraw(slot, int(many.value))))
		else:
			row.add_child(UIKit.button("Take", Network.send_bank_withdraw.bind(slot, 1)))
	if _vault.is_empty():
		_store.add_child(UIKit.label("The vault is empty. What you put here is safe if you die.", 12, UIKit.DIM))


func _row(into: VBoxContainer, s: Dictionary) -> HBoxContainer:
	var obj := int(s.get("obj_index", 0))
	var ench := int(s.get("enchant", 0))
	var p := PanelContainer.new()
	p.add_theme_stylebox_override("panel", UIKit.box(UIKit.ROW))
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 6)
	p.add_child(row)
	row.add_child(UIKit.icon(obj, 30))
	var n := int(s.get("amount", 1))
	var l := UIKit.label(GameData.item_name(obj, ench) + ("  x %d" % n if n > 1 else ""), 13, GameData.item_color(ench) if ench > 0 else UIKit.TEXT)
	l.clip_text = true
	row.add_child(UIKit.wide(l))
	into.add_child(p)
	return row


func _gold(put: bool) -> void:
	var n := int(_sum.text) if _sum.text.is_valid_int() else 0
	if n <= 0:
		return
	if put:
		Network.send_bank_deposit_gold(n)
	else:
		Network.send_bank_withdraw_gold(n)
	_sum.text = ""
