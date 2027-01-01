class_name MarketUI
extends CanvasLayer
## The players' market, open at any banker: buy, bid, put up offers, sell, and
## collect what came in. The server holds all goods and gold (market.go).

enum { BUY, WANTED, SELL, MINE, BOX }
const TABS := ["For sale", "Wanted", "Sell", "My listings", "Collect"]
const GROUPS := ["Everything", "Weapons", "Armour", "Materials", "Food and potions", "Tools and the rest"]
const SORTS := ["Cheapest first", "Ending soonest", "Newest first"]
const HOURS := [[12, "12 hours"], [24, "1 day"], [48, "2 days"], [72, "3 days"]]

var _tab := BUY
var _tabs: HBoxContainer
var _tools: HBoxContainer
var _list: VBoxContainer
var _foot: HBoxContainer
var _status: Label
var _gold: Label
var _search: LineEdit
var _group := 0
var _sort := 0
var _page := 0
var _slot := -1              # what we are about to sell
var _want := 0               # what we are about to ask for
var _price_info: Label
var _found := 0
var _wait := 0.0


func _ready() -> void:
	layer = 13   # above the chat and the HUD
	visible = false
	var all := UIKit.window(self, "The Market", Vector2(940, 600), close)
	_tabs = HBoxContainer.new()
	_tabs.add_theme_constant_override("separation", 6)
	all.add_child(_tabs)
	_tools = HBoxContainer.new()
	_tools.add_theme_constant_override("separation", 8)
	all.add_child(_tools)
	_list = UIKit.scroller(all, Vector2(0, 400))
	_foot = HBoxContainer.new()
	_foot.add_theme_constant_override("separation", 8)
	all.add_child(_foot)
	var line := HBoxContainer.new()
	_status = UIKit.label("", 13)
	line.add_child(UIKit.wide(_status))
	_gold = UIKit.label("", 13, UIKit.GOLD)
	line.add_child(_gold)
	all.add_child(line)
	Network.on_market_list.connect(_on_list)
	Network.on_market_box.connect(_on_box)
	Network.on_market_price.connect(_on_price)
	Network.on_market_result.connect(func(ok: bool, message: String) -> void:
		_say(message, UIKit.GOOD if ok else UIKit.BAD)
		if ok and visible:
			_slot = -1
			_want = 0
			_show())
	PlayerState.stats_changed.connect(_show_gold)


func open() -> void:
	visible = true
	_tab = BUY
	_page = 0
	_say("", UIKit.TEXT)
	_show_gold()
	_show()


func close() -> void:
	visible = false


func _process(delta: float) -> void:
	if _wait > 0.0:              # search a moment after the last key
		_wait -= delta
		if _wait <= 0.0:
			_ask()


func _say(text: String, color: Color) -> void:
	_status.text = text
	_status.add_theme_color_override("font_color", color)


func _show_gold() -> void:
	_gold.text = "You have %s gold" % UIKit.gold(int(PlayerState.stats.get("gold", 0)))


func _go(tab: int) -> void:
	_tab = tab
	_page = 0
	_slot = -1
	_want = 0
	_say("", UIKit.TEXT)
	_show()


func _show() -> void:
	UIKit.clear(_tabs)
	for i in TABS.size():
		_tabs.add_child(UIKit.wide(UIKit.button(TABS[i], _go.bind(i), UIKit.GREEN if i == _tab else UIKit.BTN, 14)))
	for c in [_tools, _list, _foot]:
		UIKit.clear(c)
	match _tab:
		BUY, WANTED:
			_search = LineEdit.new()
			_search.placeholder_text = "Search"
			_search.custom_minimum_size = Vector2(220, 28)
			_search.text_changed.connect(func(_t: String) -> void:
				_page = 0
				_wait = 0.35)
			_tools.add_child(_search)
			_tools.add_child(_choice(GROUPS, _group, func(i: int) -> void:
				_group = i
				_page = 0
				_ask()))
			_tools.add_child(_choice(SORTS if _tab == BUY else ["Best paid first"] + SORTS.slice(1), _sort, func(i: int) -> void:
				_sort = i
				_page = 0
				_ask()))
			if _tab == WANTED:
				_tools.add_child(UIKit.button("Ask for something...", _show_ask, UIKit.GREEN, 13))
			_ask()
		MINE:
			_tools.add_child(UIKit.label("What you have up, and auctions where your bid is highest.", 13, UIKit.DIM))
			_ask()
		SELL:
			_show_sell()
		BOX:
			_tools.add_child(UIKit.wide(UIKit.label("Gold from sales, things you bought while your pack was full, and whatever did not sell.", 13, UIKit.DIM)))
			_tools.add_child(UIKit.button("Collect everything", _collect.bind(0), UIKit.GREEN, 13))
			Network.send_market(8)


func _choice(names: Array, at: int, chosen: Callable) -> OptionButton:
	var o := OptionButton.new()
	o.focus_mode = Control.FOCUS_NONE
	for n in names:
		o.add_item(n)
	o.select(at)
	o.item_selected.connect(chosen)
	return o


func _ask() -> void:
	var view: int = {BUY: 0, WANTED: 1, MINE: 2}.get(_tab, -1)
	if view < 0:
		return
	var text := _search.text if _tab != MINE and is_instance_valid(_search) else ""
	Network.send_market(1, func(w: NetProtocol.PacketWriter) -> void:
		w.write_u8(view)
		w.write_u8(_group if _tab != MINE else 0)
		w.write_str(text)
		w.write_u8(_sort)
		w.write_u8(_page))


static func left(seconds: int) -> String:
	if seconds >= 2 * 86400:
		return "%d days" % roundi(seconds / 86400.0)
	if seconds >= 2 * 3600:
		return "%d hours" % roundi(seconds / 3600.0)
	return "%d min" % maxi(1, ceili(seconds / 60.0))


func _on_list(view: int, page: int, pages: int, rows: Array) -> void:
	if not visible or {BUY: 0, WANTED: 1, MINE: 2}.get(_tab, -1) != view or _want == -1:
		return
	_page = page
	_found = rows.size()
	UIKit.clear(_list)
	UIKit.clear(_foot)
	for r in rows:
		_list.add_child(_row(r))
	if rows.is_empty():
		_list.add_child(UIKit.label({BUY: "Nothing for sale here yet. Be the first: the Sell tab.", WANTED: "Nobody is asking for anything here.", MINE: "You have nothing on the market."}[_tab], 14, UIKit.DIM))
	if pages > 1:
		_foot.add_child(UIKit.button("Back", _turn.bind(-1)))
		_foot.add_child(UIKit.label("Page %d of %d" % [page + 1, pages], 13, UIKit.DIM))
		_foot.add_child(UIKit.button("Next", _turn.bind(1)))


func _turn(by: int) -> void:
	_page = maxi(0, _page + by)
	_ask()


func _framed() -> Array:
	var p := PanelContainer.new()
	p.add_theme_stylebox_override("panel", UIKit.box(UIKit.ROW))
	var h := HBoxContainer.new()
	h.add_theme_constant_override("separation", 8)
	p.add_child(h)
	return [p, h]


func _row(r: Dictionary) -> Control:
	var f := _framed()
	var h: HBoxContainer = f[1]
	var id: int = r["id"]
	h.add_child(UIKit.icon(r["obj"], 30))
	var name_ := UIKit.label(("%d × " % r["amount"] if r["amount"] > 1 else "") + GameData.bare(GameData.item_name(r["obj"], r["enchant"])), 14, GameData.item_color(r["enchant"]))
	name_.clip_text = true
	var names := VBoxContainer.new()
	names.add_theme_constant_override("separation", -2)
	names.add_child(name_)
	var mine: bool = r["mine"] & 1
	var kind: String = ["sold by", "auction by", "wanted by"][r["kind"]]
	names.add_child(UIKit.label("%s %s, %s left" % [kind, "you" if mine else r["owner"], left(r["left"])], 11, UIKit.DIM))
	h.add_child(UIKit.wide(names))
	match int(r["kind"]):
		0:
			h.add_child(UIKit.label("%s gold%s" % [UIKit.gold(r["price"]), " each" if r["amount"] > 1 else ""], 14, UIKit.GOLD))
		1:
			h.add_child(UIKit.label("%s %s gold" % [("your bid" if r["mine"] & 2 else "bid") if r["bid"] else "starts at", UIKit.gold(r["price"])], 14, UIKit.GOLD))
		2:
			h.add_child(UIKit.label("pays %s gold each" % UIKit.gold(r["price"]), 14, UIKit.GOLD))
	if mine:
		var b := UIKit.button("Take back", func() -> void: Network.send_market(7, func(w: NetProtocol.PacketWriter) -> void: w.write_i32(id)))
		b.disabled = r["kind"] == 1 and r["bid"]
		h.add_child(b)
		return f[0]
	match int(r["kind"]):
		0:
			var n := UIKit.number(r["amount"], 1, r["amount"], 84)
			if r["amount"] > 1:
				h.add_child(n)
			var b := UIKit.button("", func() -> void:
				n.apply()
				_two(3, id, int(n.value)), UIKit.GREEN)
			var priced := func(v: float) -> void: b.text = "Buy for %s" % UIKit.gold(int(v) * int(r["price"]))
			n.value_changed.connect(priced)
			priced.call(n.value)
			h.add_child(b)
		1:
			if not (r["mine"] & 2):
				@warning_ignore("integer_division")
				var least: int = r["price"] + maxi(1, r["price"] / 20) if r["bid"] else r["price"]
				var n := UIKit.number(least, least, 1000000000, 110)
				h.add_child(n)
				h.add_child(UIKit.button("Bid", func() -> void:
					n.apply()
					Network.send_market(4, func(w: NetProtocol.PacketWriter) -> void:
						w.write_i32(id)
						w.write_i32(int(n.value)))))
			if r["buyout"] > 0:
				h.add_child(UIKit.button("Buy now for %s" % UIKit.gold(r["buyout"]), _two.bind(3, id, 1), UIKit.GREEN))
		2:
			var have := 0
			for s in PlayerState.inventory:
				if not s.is_empty() and s["obj_index"] == r["obj"] and int(s.get("enchant", 0)) == 0 and not s.get("equipped", false):
					have += int(s["amount"])
			var most := mini(have, r["amount"])
			var n := UIKit.number(most, 1, maxi(1, most), 84)
			var b := UIKit.button("Sell yours" if most > 0 else "You have none", func() -> void:
				n.apply()
				_two(6, id, int(n.value)), UIKit.GREEN)
			b.disabled = most == 0
			if most > 1:
				h.add_child(n)
			h.add_child(b)
	return f[0]


func _two(op: int, id: int, amount: int) -> void:
	Network.send_market(op, func(w: NetProtocol.PacketWriter) -> void:
		w.write_i32(id)
		w.write_u16(amount))


# --- Selling -----------------------------------------------------------------

func _show_sell() -> void:
	if _slot < 0 or PlayerState.inventory[_slot].is_empty():
		_tools.add_child(UIKit.label("Choose what to sell. Listing costs 1% of the price; the market keeps 2 to 5% of a sale (less with Merchant skill).", 13, UIKit.DIM))
		var any := false
		for i in PlayerState.inventory.size():
			var s: Dictionary = PlayerState.inventory[i]
			if s.is_empty() or s.get("equipped", false) or int(GameData.get_object(s["obj_index"]).get("obj_type", 0)) == 41:
				continue
			any = true
			var f := _framed()
			f[1].add_child(UIKit.icon(s["obj_index"], 30))
			f[1].add_child(UIKit.wide(UIKit.label(("%d × " % s["amount"] if s["amount"] > 1 else "") + GameData.bare(GameData.item_name(s["obj_index"], s.get("enchant", 0))), 14, GameData.item_color(s.get("enchant", 0)))))
			f[1].add_child(UIKit.button("Sell...", func() -> void:
				_slot = i
				_show()))
			_list.add_child(f[0])
		if not any:
			_list.add_child(UIKit.label("You carry nothing to sell.", 14, UIKit.DIM))
		return
	var item: Dictionary = PlayerState.inventory[_slot]
	var obj: int = item["obj_index"]
	var ench: int = item.get("enchant", 0)
	_item_head(obj, ench)
	var amount := UIKit.number(item["amount"], 1, item["amount"])
	var price := UIKit.number(maxi(1, int(GameData.get_object(obj).get("value", 1))), 1, 1000000000, 130)
	var buyout := UIKit.number(0, 0, 1000000000, 130)
	var how := _choice(["Fixed price", "Auction"], 0, Callable(self, "_ignore"))
	var hours := _choice(HOURS.map(func(h: Array) -> String: return h[1]), 1, Callable(self, "_ignore"))
	var each := UIKit.label("", 13)
	var first := UIKit.label("", 13)
	_line("How", how)
	if item["amount"] > 1:
		_line("How many", amount)
	_line("", price, first)
	var out_row := _line("Buy it now for (0 = no)", buyout)
	_line("For how long", hours)
	_list.add_child(each)
	var update := func(_v: Variant = null) -> void:
		var auction: bool = how.selected == 1
		first.text = "first bid, for the whole lot" if auction else "gold each" if item["amount"] > 1 else "gold"
		out_row.visible = auction
		var total: int = int(price.value) * (1 if auction else int(amount.value))
		@warning_ignore("integer_division")
		var fee: int = maxi(1, total / 100)
		var tax: int = 50 - mini(100, PlayerState.get_skill(8)) * 3 / 10
		@warning_ignore("integer_division")
		each.text = "Listing it costs %s gold now. At %s gold you receive %s after tax." % [UIKit.gold(fee), UIKit.gold(total), UIKit.gold(total - total * tax / 1000)]
	for c in [price, amount]:
		c.value_changed.connect(update)
	how.item_selected.connect(update)
	update.call()
	_foot.add_child(UIKit.button("Put it on the market", func() -> void:
		for c in [price, amount, buyout]:
			c.apply()
		Network.send_market(2, func(w: NetProtocol.PacketWriter) -> void:
			w.write_u8(_slot)
			w.write_u16(int(amount.value))
			w.write_u8(how.selected)
			w.write_i32(int(price.value))
			w.write_i32(int(buyout.value) if how.selected == 1 else 0)
			w.write_u8(HOURS[hours.selected][0])), UIKit.GREEN, 15))
	_foot.add_child(UIKit.button("Back", _go.bind(SELL)))


func _ignore(_i: int) -> void:
	pass


func _line(text: String, c: Control, after: Label = null) -> Control:
	var h := HBoxContainer.new()
	var l := UIKit.label(text if text != "" else "Price", 14)
	l.custom_minimum_size = Vector2(210, 30)
	h.add_child(l)
	h.add_child(c)
	if after != null:
		h.add_child(after)
	_list.add_child(h)
	return h


## Name, picture and what it has gone for lately.
func _item_head(obj: int, ench: int) -> void:
	var h := HBoxContainer.new()
	h.add_child(UIKit.icon(obj, 48))
	var v := VBoxContainer.new()
	v.add_child(UIKit.label(GameData.bare(GameData.item_name(obj, ench)), 17, GameData.item_color(ench)))
	_price_info = UIKit.label("...", 12, UIKit.DIM)
	v.add_child(_price_info)
	h.add_child(v)
	_list.add_child(h)
	Network.send_market(10, func(w: NetProtocol.PacketWriter) -> void:
		w.write_i16(obj)
		w.write_u8(ench))


func _on_price(p: Dictionary) -> void:
	if not is_instance_valid(_price_info):
		return
	var parts: Array = []
	parts.append("No sales yet" if p["deals"] == 0 else "Sold for about %s gold each lately" % UIKit.gold(p["average"]))
	if p["cheapest"] > 0:
		parts.append("cheapest on sale now: %s" % UIKit.gold(p["cheapest"]))
	if p["wanted"] > 0:
		parts.append("someone pays %s" % UIKit.gold(p["wanted"]))
	_price_info.text = ", ".join(parts)


# --- Asking ------------------------------------------------------------------

func _show_ask() -> void:
	for c in [_tools, _list, _foot]:
		UIKit.clear(c)
	if _want <= 0:
		_want = -1
		var box := LineEdit.new()
		box.placeholder_text = "What are you after?"
		box.custom_minimum_size = Vector2(300, 28)
		_tools.add_child(box)
		_tools.add_child(UIKit.button("Back", _go.bind(WANTED)))
		box.text_changed.connect(_find)
		box.grab_focus()
		_find("")
		return
	_item_head(_want, 0)
	var worth := maxi(1, int(GameData.get_object(_want).get("value", 1)))
	var amount := UIKit.number(clampi(int(PlayerState.stats.get("gold", 0)) / worth, 1, 10), 1, 60000)
	var price := UIKit.number(worth, 1, 1000000000, 130)
	_line("How many", amount)
	_line("", price, UIKit.label("gold for each", 13))
	var total := UIKit.label("", 13)
	_list.add_child(total)
	var update := func(_v: Variant = null) -> void:
		total.text = "The market holds your %s gold for 7 days, or until you take the offer back." % UIKit.gold(int(amount.value) * int(price.value))
	amount.value_changed.connect(update)
	price.value_changed.connect(update)
	update.call()
	var obj := _want
	_foot.add_child(UIKit.button("Ask for it", func() -> void:
		amount.apply()
		price.apply()
		Network.send_market(5, func(w: NetProtocol.PacketWriter) -> void:
			w.write_i16(obj)
			w.write_u16(int(amount.value))
			w.write_i32(int(price.value))), UIKit.GREEN, 15))
	_foot.add_child(UIKit.button("Back", _go.bind(WANTED)))


func _find(text: String) -> void:
	UIKit.clear(_list)
	var n := 0
	var ids := GameData.objects.keys()
	ids.sort_custom(func(a: String, b: String) -> bool: return int(a) > int(b))   # materials and parts are newest
	for k in ids:
		var o: Dictionary = GameData.objects[k]
		var name_ := str(o.get("name", ""))
		if int(o.get("pickable", 0)) == 0 or int(o.get("obj_type", 0)) == 41 or name_.begins_with("(") \
				or (text != "" and not name_.to_lower().contains(text.to_lower())) or (text == "" and int(o.get("obj_type", 0)) not in [32, 20, 29, 30, 31, 35, 54, 55, 56, 57, 60]):
			continue
		var f := _framed()
		f[1].add_child(UIKit.icon(int(k), 26))
		f[1].add_child(UIKit.wide(UIKit.label(name_, 14)))
		f[1].add_child(UIKit.button("Ask for this", func() -> void:
			_want = int(k)
			_show_ask()))
		_list.add_child(f[0])
		n += 1
		if n >= 120:
			break


# --- Collecting --------------------------------------------------------------

func _on_box(rows: Array) -> void:
	if _tab != BOX:
		return
	UIKit.clear(_list)
	for r in rows:
		var f := _framed()
		f[1].add_child(UIKit.icon(r["obj"] if r["obj"] > 0 else 31, 30))
		var what := ""
		if r["obj"] > 0:
			what = ("%d × " % r["amount"] if r["amount"] > 1 else "") + GameData.bare(GameData.item_name(r["obj"], r["enchant"]))
		if r["gold"] > 0:
			what = "%s gold" % UIKit.gold(r["gold"])
		var v := VBoxContainer.new()
		v.add_theme_constant_override("separation", -2)
		v.add_child(UIKit.label(what, 14, GameData.item_color(r["enchant"]) if r["obj"] > 0 else UIKit.GOLD))
		if r["note"] != "":
			v.add_child(UIKit.label(r["note"], 11, UIKit.DIM))
		f[1].add_child(UIKit.wide(v))
		f[1].add_child(UIKit.button("Collect", _collect.bind(int(r["id"]))))
		_list.add_child(f[0])
	if rows.is_empty():
		_list.add_child(UIKit.label("Nothing is waiting for you.", 14, UIKit.DIM))


func _collect(id: int) -> void:
	Network.send_market(9, func(w: NetProtocol.PacketWriter) -> void: w.write_i32(id))
