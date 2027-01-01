class_name WagonUI
extends CanvasLayer
## Three small windows: what is on your wagon (J), a trade factor or fence, and
## a robber waiting for an answer.

const SIZE := Vector2(760, 560)
const RED := Color(0.42, 0.14, 0.12)

var _what := ""              # wagon, depot or holdup
var _body: VBoxContainer = null
var _note: Label = null
var _sure := false
var _clock: Label = null
var _ends := 0


func _ready() -> void:
	layer = 13
	visible = false
	Network.on_realm.connect(_on_realm)
	Network.on_inventory.connect(func(_items: Array) -> void:
		if visible and _what == "wagon":
			_fill.call_deferred())


func _on_realm(kind: int) -> void:
	match kind:
		Network.Realm.DEPOT_INFO:
			if not (visible and _what == "depot"):
				_open("depot", "Trade factor" if not Network.depot.get("fence", false) else "Fence")
			else:
				_fill()
		Network.Realm.WAGON_INFO:
			if visible and _what == "wagon":
				_fill()
		Network.Realm.HOLDUP:
			_open("holdup", "Stand and deliver!")
		Network.Realm.NOTE:
			if visible and _note != null:
				_note.text = Network.realm_note.get("text", "")
				_note.add_theme_color_override("font_color", UIKit.GOOD if Network.realm_note.get("ok", false) else UIKit.BAD)


func toggle() -> void:
	if visible:
		close()
	else:
		open()


func open() -> void:
	Network.send_realm(Network.Realm.WAGON)
	_open("wagon", "Your wagon")


func _open(what: String, title: String) -> void:
	_what = what
	_sure = false
	UIKit.clear(self)
	var size := SIZE if what != "holdup" else Vector2(420, 190)
	var all := UIKit.window(self, title, size, close)
	_body = VBoxContainer.new()
	_body.add_theme_constant_override("separation", 7)
	_body.size_flags_vertical = Control.SIZE_EXPAND_FILL
	all.add_child(_body)
	_note = UIKit.label("", 13, UIKit.GOOD)
	_note.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	all.add_child(_note)
	visible = true
	_fill()


func close() -> void:
	if _what == "holdup" and visible:
		Network.send_realm(Network.Realm.ANSWER, "", "", 0)
	visible = false


func _unhandled_key_input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed and event.physical_keycode == KEY_ESCAPE:
		close()
		get_viewport().set_input_as_handled()


func _process(_delta: float) -> void:
	if visible and _what == "holdup" and _clock != null:
		var left := ceili((_ends - Time.get_ticks_msec()) / 1000.0)
		_clock.text = "%d seconds to decide." % maxi(0, left)
		if left <= 0:
			visible = false


func _fill() -> void:
	var at := []
	for c in _body.find_children("*", "ScrollContainer", true, false):
		at.append((c as ScrollContainer).scroll_vertical)
	UIKit.clear(_body)
	match _what:
		"wagon": _wagon()
		"depot": _depot()
		"holdup": _holdup()
	await get_tree().process_frame
	var now := _body.find_children("*", "ScrollContainer", true, false)
	for i in mini(at.size(), now.size()):
		(now[i] as ScrollContainer).scroll_vertical = at[i]


func _text(into: Control, text: String, size := 13, color := UIKit.TEXT) -> Label:
	var l := UIKit.label(text, size, color)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	l.custom_minimum_size.x = 60
	into.add_child(UIKit.wide(l))
	return l


func _line(into: Control) -> HBoxContainer:
	var card := PanelContainer.new()
	card.add_theme_stylebox_override("panel", UIKit.box(UIKit.ROW, Color(UIKit.BORDER, 0.5), 1))
	into.add_child(card)
	var h := HBoxContainer.new()
	h.add_theme_constant_override("separation", 6)
	card.add_child(h)
	return h


func _holdup() -> void:
	var h: Dictionary = Network.holdup
	_ends = Time.get_ticks_msec() + int(h["secs"]) * 1000
	_text(_body, "%s wants %s gold, or a fight. Pay, or refuse: they are an outlaw now and you may strike first." % [h["who"], UIKit.gold(int(h["gold"]))], 14)
	_clock = UIKit.label("", 13, UIKit.BAD)
	_body.add_child(_clock)
	var row := HBoxContainer.new()
	row.add_theme_constant_override("separation", 10)
	_body.add_child(row)
	row.add_child(UIKit.button("  Pay %s  " % UIKit.gold(mini(int(h["gold"]), int(PlayerState.stats.get("gold", h["gold"])))), func() -> void:
		visible = false
		Network.send_realm(Network.Realm.ANSWER, "", "", 1), UIKit.BTN, 15))
	row.add_child(UIKit.button("  Refuse  ", close, RED, 15))


## A row for a trade pack and what can be done with it.
func _pack(into: Control, k: Dictionary, where := "") -> HBoxContainer:
	var h := _line(into)
	h.add_child(UIKit.icon(453, 30))
	var what := "Pack of %s from %s" % [k["kind"], k["from"]]
	if where != "":
		what += ", " + where
	if k["stolen"]:
		what += " (stolen)"
	_text(h, what, 13, UIKit.BAD if k["stolen"] else UIKit.TEXT)
	return h


func _wagon() -> void:
	var g: Dictionary = Network.wagon
	var back: Dictionary = g.get("back", {})
	if not back.is_empty():
		var h := _pack(_body, back, "on your back")
		if g["has"] and not g.get("broken", false):
			h.add_child(UIKit.button("Put on the wagon", Network.send_realm.bind(Network.Realm.PACK_UP), UIKit.GREEN))
		h.add_child(UIKit.button("Set down", Network.send_realm.bind(Network.Realm.PACK_DROP)))
		h.add_child(UIKit.button("Cut it open", Network.send_realm.bind(Network.Realm.OPEN_PACK)))
	if not g.get("has", false):
		_text(_body, "You have no wagon. Trade factors in every town sell them: a handcart for 2,500 gold, a farm wagon for 15,000, a covered wagon for 50,000. They carry trade packs, and materials that will not fit in your bag.", 14)
		_text(_body, "A wagon goes where you lead it. Brigands and robbers will be after a loaded one, so bring friends.", 13, UIKit.DIM)
		return
	var top := HBoxContainer.new()
	top.add_theme_constant_override("separation", 8)
	_body.add_child(top)
	var state := "%s, %d of %d health" % [g["name"], int(g["hp"]), int(g["max"])]
	if g["broken"]:
		state = "%s, wrecked. Any trade factor can fetch and repair it." % g["name"]
	_text(top, state, 15, UIKit.BAD if g["broken"] else UIKit.GOLD)
	if not g["broken"]:
		top.add_child(UIKit.button("Leave it here" if g["hitched"] else "Lead it", Network.send_realm.bind(Network.Realm.HITCH), UIKit.BTN if g["hitched"] else UIKit.GREEN, 14))
	_body.add_child(UIKit.label("Trade packs, %d of %d" % [g["packs"].size(), int(g["room"])], 14, UIKit.GOLD))
	var i := 0
	for k: Dictionary in g["packs"]:
		var h := _pack(_body, k)
		h.add_child(UIKit.button("Take on your back", Network.send_realm.bind(Network.Realm.PACK_DOWN, "", "", i)))
		i += 1
	var two := HBoxContainer.new()
	two.add_theme_constant_override("separation", 10)
	two.size_flags_vertical = Control.SIZE_EXPAND_FILL
	_body.add_child(two)
	var left := VBoxContainer.new()
	var right := VBoxContainer.new()
	two.add_child(UIKit.wide(left))
	two.add_child(UIKit.wide(right))
	left.add_child(UIKit.label("On the wagon, %d of %d" % [g["goods"].size(), int(g["slots"])], 14, UIKit.GOLD))
	right.add_child(UIKit.label("In your bag", 14, UIKit.GOLD))
	var a := UIKit.scroller(left, Vector2(0, 200))
	for n in g["goods"].size():
		var s: Dictionary = g["goods"][n]
		_goods(a, int(s["obj"]), int(s["n"]), int(s["enchant"]), "Take", Network.Realm.TAKE, n)
	if g["goods"].is_empty():
		_text(a, "Empty.", 13, UIKit.DIM)
	var b := UIKit.scroller(right, Vector2(0, 200))
	for n in PlayerState.inventory.size():
		var s: Dictionary = PlayerState.inventory[n]
		if s.is_empty() or int(s.get("obj_index", 0)) == 0 or int(s.get("equipped", 0)) != 0:
			continue
		_goods(b, int(s["obj_index"]), int(s["amount"]), int(s.get("enchant", 0)), "Load", Network.Realm.LOAD, int(s.get("slot", n)))


func _goods(into: Control, obj: int, n: int, enchant: int, verb: String, op: int, slot: int) -> void:
	var h := _line(into)
	h.add_child(UIKit.icon(obj, 24))
	var name: String = str(GameData.get_object(obj).get("name", "?"))
	if enchant & 15:
		name += " +%d" % (enchant & 15)
	_text(h, "%s%s" % [name, " x%d" % n if n > 1 else ""], 12)
	if n > 1:
		h.add_child(UIKit.button("1", Network.send_realm.bind(op, "", "", slot, 1)))
		if n > 10:
			h.add_child(UIKit.button("10", Network.send_realm.bind(op, "", "", slot, 10)))
	h.add_child(UIKit.button(verb + (" all" if n > 1 else ""), Network.send_realm.bind(op, "", "", slot, n), UIKit.GREEN))


func _depot() -> void:
	var d: Dictionary = Network.depot
	var list := UIKit.scroller(_body, Vector2(0, 430))
	list.add_theme_constant_override("separation", 6)
	if d["fence"]:
		_text(list, "No questions asked. Stolen packs only, for nine tenths of what is in them.", 14)
	else:
		_text(list, "%s. Fill a pack with goods here and sell it in another town: the further it goes, and the more they need it, the better it pays." % d["town"], 14)
	var packs: Array = d["packs"]
	if not packs.is_empty():
		list.add_child(UIKit.label("Your packs", 15, UIKit.GOLD))
		var total := 0
		for k: Dictionary in packs:
			var h := _pack(list, k, k["where"])
			total += int(k["pays"])
			if k["why"] != "":
				_text(h, k["why"], 12, UIKit.DIM)
			if int(k["pays"]) > 0:
				h.add_child(UIKit.label("%s gold" % UIKit.gold(int(k["pays"])), 14, UIKit.GOOD))
		if total > 0:
			var b := UIKit.button("  Sell for %s gold  " % UIKit.gold(total), Network.send_realm.bind(Network.Realm.SELL_PACKS), UIKit.GREEN, 15)
			b.size_flags_horizontal = Control.SIZE_SHRINK_BEGIN
			list.add_child(b)
	if d["fence"]:
		return
	list.add_child(UIKit.label("Make a pack, from your bag and a wagon standing near", 15, UIKit.GOLD))
	var n := 0
	for g: Dictionary in d["goods"]:
		var h := _line(list)
		var name := UIKit.label(UIKit.cap(str(g["name"])), 14)
		name.custom_minimum_size.x = 150
		h.add_child(name)
		var wants := float(g["wants"])
		var pays: Array = (g["pays"] as Array).map(func(p: Dictionary) -> String: return "%s %s" % [p["town"], UIKit.gold(int(p["pays"]))])
		var v := VBoxContainer.new()
		v.add_theme_constant_override("separation", 0)
		h.add_child(UIKit.wide(v))
		_text(v, "Best prices: " + ", ".join(pays), 12)
		_text(v, "You have %s of the %s it takes.%s" % [UIKit.gold(int(g["have"])), UIKit.gold(int(g["need"])), " This town needs it." if wants > 1.2 else " Made here." if wants < 0.8 else ""], 12, UIKit.DIM)
		var b := UIKit.button("Pack", Network.send_realm.bind(Network.Realm.PACK, "", "", n), UIKit.GREEN, 13)
		b.disabled = int(g["have"]) < int(g["need"])
		h.add_child(b)
		n += 1
	list.add_child(UIKit.label("Wagons", 15, UIKit.GOLD))
	if Network.wagon.get("has", false):
		var h := _line(list)
		_text(h, "You have a %s." % str(Network.wagon["name"]).to_lower(), 14)
		var cost := int(d.get("repair", 0))
		h.add_child(UIKit.button("Fetch it here" if cost == 0 else "Repair and fetch, %s gold" % UIKit.gold(cost), Network.send_realm.bind(Network.Realm.REPAIR), UIKit.GREEN if cost > 0 else UIKit.BTN, 13))
		if _sure:
			h.add_child(UIKit.button("Yes, sell it", func() -> void:
				_sure = false
				Network.send_realm(Network.Realm.SELL_WAGON), RED, 13))
		else:
			h.add_child(UIKit.button("Sell it for %s" % UIKit.gold(int(d.get("resale", 0))), func() -> void:
				_sure = true
				_fill(), UIKit.BTN, 13))
		return
	n = 0
	for k: Dictionary in d["wagons"]:
		var h := _line(list)
		h.custom_minimum_size.y = 62
		h.add_child(_picture(67 + n))
		_text(h, "%s. Holds %s and %d kinds of goods, any amount of each. %d health." % [k["name"], RealmUI._count(int(k["packs"]), "pack"), int(k["slots"]), int(k["hp"])], 13)
		var b := UIKit.button("Buy, %s gold" % UIKit.gold(int(k["cost"])), Network.send_realm.bind(Network.Realm.BUY_WAGON, "", "", n), UIKit.GREEN, 13)
		b.disabled = int(PlayerState.stats.get("gold", 0)) < int(k["cost"])
		h.add_child(b)
		n += 1


func _picture(body: int) -> TextureRect:
	var fd := GameData.get_grh_frame(int(GameData.get_body(body)["walk"][1]), 0)
	var at := AtlasTexture.new()
	at.atlas = UIKit._tex.get_texture(int(fd.get("file_num", 0)))
	at.region = Rect2(fd.get("sx", 0), fd.get("sy", 0), fd.get("pixel_width", 32), fd.get("pixel_height", 32))
	var t := TextureRect.new()
	t.texture = at
	t.custom_minimum_size = Vector2(110, 60)
	t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	t.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	return t
