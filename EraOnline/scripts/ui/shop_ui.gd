class_name ShopUI
extends CanvasLayer
## A shop: what it sells, and what you can sell to it. Made for one visit; it is
## freed when closed.

const SIZE := Vector2(620, 540)

var _npc_id := 0
var _title := ""
var _items: Array = []          # {obj_index, price, name}
var _selling := false
var _search := ""
var _list: VBoxContainer = null
var _status: Label = null
var _gold: Label = null


func open(shop_name: String, items: Array, npc_id: int) -> void:
	_npc_id = npc_id
	_items = items
	_title = shop_name.left(1).to_upper() + shop_name.substr(1)
	_build()


func _ready() -> void:
	layer = 13
	Network.buy_result.connect(_on_result)
	PlayerState.inventory_changed.connect(_fill)
	PlayerState.stats_changed.connect(_fill)


func _unhandled_key_input(event: InputEvent) -> void:
	if event is InputEventKey and event.pressed and event.physical_keycode == KEY_ESCAPE:
		queue_free()
		get_viewport().set_input_as_handled()


func _build() -> void:
	UIKit.clear(self)
	var all := UIKit.window(self, _title, SIZE, queue_free)
	var bar := HBoxContainer.new()
	bar.add_theme_constant_override("separation", 6)
	for sell in [false, true]:
		var b := UIKit.button("Sell" if sell else "Buy", func() -> void:
			_selling = sell
			_build(), UIKit.GREEN if sell == _selling else UIKit.BTN, 14)
		b.custom_minimum_size = Vector2(90, 30)
		bar.add_child(b)
	var find := LineEdit.new()
	find.placeholder_text = "Search"
	find.text = _search
	find.text_changed.connect(func(t: String) -> void:
		_search = t
		_fill())
	bar.add_child(UIKit.wide(find))
	all.add_child(bar)
	_list = UIKit.scroller(all, Vector2(SIZE.x - 30, SIZE.y - 150))
	var foot := HBoxContainer.new()
	_gold = UIKit.label("", 15, UIKit.GOLD)
	foot.add_child(UIKit.wide(_gold))
	_status = UIKit.label("", 13)
	foot.add_child(_status)
	all.add_child(foot)
	_fill()


func _fill() -> void:
	if _list == null:
		return
	UIKit.clear(_list)
	var purse := int(PlayerState.stats.get("gold", 0))
	_gold.text = "You have %s gold" % UIKit.gold(purse)
	if not _selling:
		for it: Dictionary in _items:
			var price := int(it.get("price", 0))
			var obj := int(it.get("obj_index", 0))
			if not _wanted(str(it["name"])):
				continue
			var acts: Array = [[1, "Buy"]]
			if int(GameData.get_object(obj).get("obj_type", 0)) not in [2, 3, 4, 13, 14, 25, 26, 27, 53, 61]:      # things bought by the handful
				acts.append([10, "10"])
			_row(obj, str(it["name"]), "", price, acts.map(func(a: Array) -> Button:
				var b := UIKit.button(a[1], _buy.bind(obj, a[0]), UIKit.GREEN, 13)
				b.disabled = purse < price * a[0]
				return b))
	else:
		for i in PlayerState.inventory.size():
			var s: Dictionary = PlayerState.inventory[i]
			if s.is_empty() or s.get("equipped", false):
				continue
			var obj := int(s.get("obj_index", 0))
			var ench := int(s.get("enchant", 0))
			var label := GameData.item_name(obj, ench)
			if int(GameData.get_object(obj).get("value", 0)) <= 0 or not _wanted(label):
				continue
			var n := int(s.get("amount", 1))
			_row(obj, label, "x %d" % n if n > 1 else "", _worth(obj, ench) * n,
					[UIKit.button("Sell all" if n > 1 else "Sell", Network.send_sell.bind(_npc_id, i), UIKit.BTN, 13)])
	if _list.get_child_count() == 0:
		_list.add_child(UIKit.label("Nothing here." if _search == "" else "Nothing by that name.", 13, UIKit.DIM))


func _wanted(item: String) -> bool:
	return _search == "" or _search.to_lower() in item.to_lower()


## What the shop pays for one. The same sum as the server (shop.go): 30% of its
## value, more with Merchant skill.
func _worth(obj_index: int, ench: int) -> int:
	var o := GameData.get_object(obj_index)
	var each := mini(3000, int(float(o.get("value", 0)) * (0.3 + mini(100, PlayerState.get_skill(8)) * 0.0015)))
	if int(o.get("shop_max", 0)) > 0:      # things players make
		each = mini(each, int(o["shop_max"]))
	@warning_ignore("integer_division")
	return mini(3000, maxi(1, each) * (5 + (ench & 15)) / 5)


func _row(obj: int, title: String, count: String, price: int, buttons: Array) -> void:
	var p := PanelContainer.new()
	var style := UIKit.box(UIKit.ROW, Color(UIKit.BORDER, 0.5), 1, 4)
	style.content_margin_top = 4
	style.content_margin_bottom = 4
	p.add_theme_stylebox_override("panel", style)
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 8)
	p.add_child(row)
	var shown := int(GameData.get_object(obj).get("make_item", 0))      # a drawing: show what it makes
	row.add_child(UIKit.icon(shown if shown > 0 else obj, 34))
	var names := VBoxContainer.new()
	names.add_theme_constant_override("separation", 0)
	names.add_child(UIKit.label(title + ("  " + count if count != "" else ""), 14))
	var about := UIKit.stats(obj)
	if about != "":
		var l := UIKit.label(about, 11, UIKit.DIM)
		l.clip_text = true
		names.add_child(l)
	row.add_child(UIKit.wide(names))
	row.add_child(UIKit.label(UIKit.gold(price), 14, UIKit.GOLD))
	for b: Button in buttons:
		b.custom_minimum_size = Vector2(44, 28)
		b.size_flags_vertical = Control.SIZE_SHRINK_CENTER
		row.add_child(b)
	_list.add_child(p)


func _buy(obj: int, n: int) -> void:
	_status.text = ""
	Network.send_buy(_npc_id, obj, n)


func _on_result(success: bool, reason: String) -> void:
	if _status != null:
		_status.text = "Bought." if success else reason
		_status.add_theme_color_override("font_color", UIKit.GOOD if success else UIKit.BAD)
