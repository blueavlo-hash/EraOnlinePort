class_name RealmUI
extends CanvasLayer
## Your faction, its treasury, the lands, and everybody else's factions (G).

const SIZE := Vector2(780, 580)
const RED := Color(0.42, 0.14, 0.12)
## The twelve colours, and the Crown's (tools/art/make_wagons.py).
const COLORS: Array[Color] = [Color8(190, 40, 40), Color8(38, 82, 180), Color8(36, 130, 60), Color8(226, 180, 44), Color8(116, 52, 150), Color8(226, 116, 32),
		Color8(34, 148, 156), Color8(214, 104, 150), Color8(232, 228, 216), Color8(44, 44, 52), Color8(122, 76, 42), Color8(150, 196, 60), Color8(150, 24, 44)]
const CALLINGS: Array = [["Merchants", "Haul trade packs between towns."], ["Tradesmen", "Craft and make things."],
		["Men-at-arms", "Take and defend land, and win wars."], ["Brigands", "Rob wagons and travellers."]]

var _tab := "Faction"
var _body: VBoxContainer = null
var _tabs: HBoxContainer = null
var _note: Label = null
var _sure := ""                      # what is being asked about twice
var _form := {"name": "", "tag": "", "calling": 0, "color": 0}


func _ready() -> void:
	layer = 13
	visible = false
	Network.on_realm.connect(func(kind: int) -> void:
		if not visible:
			return
		if kind == Network.Realm.NOTE:
			_say(Network.realm_note)
		elif kind in [Network.Realm.FACTION, Network.Realm.LANDS] and not _typing():
			_fill())


func toggle() -> void:
	if visible:
		close()
	else:
		open()


func open(tab := "Faction") -> void:
	_tab = tab
	_sure = ""
	UIKit.clear(self)
	var all := UIKit.window(self, "Factions", SIZE, close)
	_tabs = HBoxContainer.new()
	_tabs.add_theme_constant_override("separation", 6)
	all.add_child(_tabs)
	_body = VBoxContainer.new()
	_body.add_theme_constant_override("separation", 7)
	_body.size_flags_vertical = Control.SIZE_EXPAND_FILL
	all.add_child(_body)
	_note = UIKit.label("", 13, UIKit.GOOD)
	_note.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	all.add_child(_note)
	visible = true
	Network.send_realm(Network.Realm.VIEW)
	_fill()


func close() -> void:
	visible = false


func _unhandled_key_input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed and event.physical_keycode == KEY_ESCAPE:
		close()
		get_viewport().set_input_as_handled()


func _typing() -> bool:
	return get_viewport().gui_get_focus_owner() is LineEdit


func _say(n: Dictionary) -> void:
	_note.text = n.get("text", "")
	_note.add_theme_color_override("font_color", UIKit.GOOD if n.get("ok", false) else UIKit.BAD)


func _mine() -> Dictionary:
	return Network.realm.get("mine", {})


func _fill() -> void:
	UIKit.clear(_tabs)
	var tabs := ["Faction", "Treasury", "Lands", "All factions"] if not _mine().is_empty() else ["Faction", "Lands", "All factions"]
	for t: String in tabs:
		_tabs.add_child(UIKit.button("  %s  " % t, func() -> void:
			_tab = t
			_sure = ""
			_fill(), UIKit.GREEN if t == _tab else UIKit.BTN, 13))
	var at := 0
	for c in _body.find_children("*", "ScrollContainer", true, false):
		at = (c as ScrollContainer).scroll_vertical
	UIKit.clear(_body)
	match _tab:
		"Treasury": _treasury()
		"Lands": _lands()
		"All factions": _others()
		_:
			if _mine().is_empty():
				_found()
			else:
				_faction()
	var scrolls := _body.find_children("*", "ScrollContainer", true, false)
	if at > 0 and not scrolls.is_empty():
		await get_tree().process_frame
		if is_instance_valid(scrolls[0]):
			(scrolls[0] as ScrollContainer).scroll_vertical = at


func _text(into: Control, text: String, size := 13, color := UIKit.TEXT) -> Label:
	var l := UIKit.label(text, size, color)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	l.custom_minimum_size.x = 60
	into.add_child(UIKit.wide(l))
	return l


func _line(into: Control) -> HBoxContainer:
	var card := PanelContainer.new()
	var style := UIKit.box(UIKit.ROW, Color(UIKit.BORDER, 0.5), 1)
	style.content_margin_top = 4
	style.content_margin_bottom = 4
	card.add_theme_stylebox_override("panel", style)
	into.add_child(card)
	var h := HBoxContainer.new()
	h.add_theme_constant_override("separation", 8)
	card.add_child(h)
	return h


static func swatch(color: int, size := Vector2(12, 20)) -> ColorRect:
	var r := ColorRect.new()
	r.color = COLORS[color] if color >= 0 and color < COLORS.size() else Color(0.35, 0.3, 0.25)
	r.custom_minimum_size = size
	r.size_flags_vertical = Control.SIZE_SHRINK_CENTER
	r.mouse_filter = Control.MOUSE_FILTER_IGNORE
	return r


# Asks a second time before doing something that cannot be undone.
func _careful(key: String, text: String, really: String, do: Callable) -> Button:
	if _sure == key:
		return UIKit.button(really, func() -> void:
			_sure = ""
			do.call(), RED)
	return UIKit.button(text, func() -> void:
		_sure = key
		_fill())


func _found() -> void:
	var inv: Dictionary = Network.realm.get("invite", {})
	if not inv.is_empty():
		var h := _line(_body)
		_text(h, "%s, a %s of %s, asks you to join." % [inv["name"], str(inv["tier"]).to_lower(), str(CALLINGS[int(inv["calling"])][0]).to_lower()], 15, UIKit.GOLD)
		h.add_child(UIKit.button("Join them", Network.send_realm.bind(Network.Realm.JOIN), UIKit.GREEN, 14))
		h.add_child(UIKit.button("No, thank you", func() -> void:
			Network.send_realm(Network.Realm.REFUSE)
			Network.realm.erase("invite")
			_fill(), RED, 14))
	_text(_body, "Found a faction of your own and work your way up: from a band to a company that holds outposts, and in the end to a noble house that rules towns and takes a share of everything traded there.", 14)
	var grid := GridContainer.new()
	grid.columns = 2
	grid.add_theme_constant_override("h_separation", 12)
	grid.add_theme_constant_override("v_separation", 10)
	_body.add_child(grid)
	for f: Array in [["Name", "name", 24, 300], ["Short name, 2 to 4 letters", "tag", 4, 90]]:
		grid.add_child(UIKit.label(f[0], 14))
		var e := LineEdit.new()
		e.text = _form[f[1]]
		e.max_length = f[2]
		e.custom_minimum_size = Vector2(f[3], 30)
		e.size_flags_horizontal = Control.SIZE_SHRINK_BEGIN
		e.text_changed.connect(func(t: String) -> void: _form[f[1]] = t)
		grid.add_child(e)
	grid.add_child(UIKit.label("Calling", 14))
	var v := VBoxContainer.new()
	grid.add_child(v)
	for i in CALLINGS.size():
		v.add_child(UIKit.button("%s:  %s" % CALLINGS[i], func() -> void:
			_form["calling"] = i
			_fill(), UIKit.GREEN if _form["calling"] == i else UIKit.BTN, 13))
	grid.add_child(UIKit.label("Colour", 14))
	var h2 := HBoxContainer.new()
	grid.add_child(h2)
	for i in 12:
		var b := UIKit.button("", func() -> void:
			_form["color"] = i
			_fill())
		b.custom_minimum_size = Vector2(32, 28)
		var on: bool = _form["color"] == i
		for s in ["normal", "hover", "pressed"]:
			b.add_theme_stylebox_override(s, UIKit.box(COLORS[i], Color.WHITE if on else Color.BLACK, 3 if on else 1))
		h2.add_child(b)
	_text(_body, "Work in your calling earns renown half as fast again, and the other kinds count too. Anyone can use wagons, in a faction or not.", 13, UIKit.DIM)
	var cost := int(Network.realm.get("cost", 2500))
	var level := int(Network.realm.get("level", 8))
	var b := UIKit.button("  Found it for %s gold  " % UIKit.gold(cost), func() -> void:
		Network.send_realm(Network.Realm.FOUND, _form["name"], _form["tag"], _form["calling"], _form["color"]), UIKit.GREEN, 15)
	b.size_flags_horizontal = Control.SIZE_SHRINK_BEGIN
	_body.add_child(b)
	if int(PlayerState.stats.get("level", 1)) < level:
		b.disabled = true
		_text(_body, "You must be level %d first." % level, 13, UIKit.BAD)


func _faction() -> void:
	var f := _mine()
	var h := _line(_body)
	var flag := TextureRect.new()
	flag.custom_minimum_size = Vector2(64, 96)
	flag.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	flag.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	var at := AtlasTexture.new()
	var fd := GameData.get_grh_frame(30200 + int(f["color"]) * 10)
	at.atlas = UIKit._tex.get_texture(int(fd.get("file_num", 0)))
	at.region = Rect2(fd.get("sx", 0), fd.get("sy", 0), 64, 96)
	flag.texture = at
	h.add_child(flag)
	var v := VBoxContainer.new()
	h.add_child(UIKit.wide(v))
	v.add_child(UIKit.label("%s  <%s>" % [f["name"], f["tag"]], 20, UIKit.GOLD))
	v.add_child(UIKit.label("%s of %s" % [f["tier_name"], str(CALLINGS[int(f["calling"])][0]).to_lower()], 14))
	var rank := int(f["rank"])
	if rank >= 2:
		var m := LineEdit.new()
		m.text = f["motto"]
		m.placeholder_text = "A motto or a message for everyone, Enter to save"
		m.max_length = 80
		m.text_submitted.connect(func(t: String) -> void:
			m.release_focus()
			Network.send_realm(Network.Realm.MOTTO, t))
		v.add_child(m)
	elif f["motto"] != "":
		_text(v, f["motto"], 13, UIKit.DIM)
	var next: Dictionary = f.get("next", {})
	if next.is_empty():
		v.add_child(UIKit.label("%s renown. There is nothing higher." % UIKit.gold(int(f["renown"])), 13))
	else:
		v.add_child(_bar(int(f["renown"]), int(next["renown"]), "Renown  %s / %s" % [UIKit.gold(int(f["renown"])), UIKit.gold(int(next["renown"]))]))
		v.add_child(_bar(int(f["gold"]), int(next["gold"]), "Treasury  %s / %s" % [UIKit.gold(int(f["gold"])), UIKit.gold(int(next["gold"]))]))
		var w := HBoxContainer.new()
		v.add_child(w)
		_text(w, "A %s has room for %d people, %s%s." % [next["name"], int(next["room"]), _count(int(next["outposts"]), "outpost"),
				" and " + _count(int(next["towns"]), "town") if int(next["towns"]) > 0 else ""], 12, UIKit.DIM)
		if rank == 3:
			var b := UIKit.button("Become a %s" % next["name"], Network.send_realm.bind(Network.Realm.RISE), UIKit.GREEN, 13)
			b.disabled = f["renown"] < next["renown"] or f["gold"] < next["gold"]
			w.add_child(b)
	_body.add_child(UIKit.label("People, %d of %d" % [f["people"].size(), int(f["room"])], 14, UIKit.GOLD))
	var list := UIKit.scroller(_body, Vector2(0, 150))
	for p: Dictionary in f["people"]:
		var row := _line(list)
		var dot := swatch(2 if p["online"] else -1, Vector2(9, 9))
		row.add_child(dot)
		var name := UIKit.label(p["name"], 14)
		name.custom_minimum_size.x = 150
		row.add_child(name)
		var title := UIKit.label(p["title"], 13, UIKit.GOLD)
		title.custom_minimum_size.x = 100
		row.add_child(title)
		row.add_child(UIKit.wide(UIKit.label("%s renown%s" % [UIKit.gold(int(p["given"])), "" if p["online"] else ", seen " + _ago(int(p["ago"]))], 12, UIKit.DIM)))
		var r := int(p["rank"])
		var me: bool = p["id"] == f["me"]
		if rank == 3 and not me:
			if r < 2:
				row.add_child(UIKit.button("Make %s" % f["titles"][r + 1], Network.send_realm.bind(Network.Realm.RANK, "", "", int(p["id"]), r + 1)))
			if r > 0:
				row.add_child(UIKit.button("Make %s" % f["titles"][r - 1], Network.send_realm.bind(Network.Realm.RANK, "", "", int(p["id"]), r - 1)))
			if r == 2:
				row.add_child(_careful("lead%d" % p["id"], "Hand over", "Yes, they lead now", Network.send_realm.bind(Network.Realm.RANK, "", "", int(p["id"]), 3)))
		if rank >= 2 and r < rank and not me:
			row.add_child(_careful("kick%d" % p["id"], "Send away", "Yes, send away", Network.send_realm.bind(Network.Realm.KICK, "", "", int(p["id"]))))
	var foot := HBoxContainer.new()
	_body.add_child(foot)
	_text(foot, "Right-click someone to invite them. Write /f and a message to talk to the whole faction.", 12, UIKit.DIM)
	foot.add_child(_careful("leave", "Leave", "Yes, leave", Network.send_realm.bind(Network.Realm.LEAVE)))


func _treasury() -> void:
	var f := _mine()
	if f.is_empty():
		return
	_body.add_child(UIKit.label("%s gold" % UIKit.gold(int(f["gold"])), 22, UIKit.GOLD))
	var h := HBoxContainer.new()
	h.add_theme_constant_override("separation", 8)
	_body.add_child(h)
	var n := UIKit.number(100, 1, 9999999, 120)
	h.add_child(n)
	h.add_child(UIKit.button("Pay in", func() -> void: Network.send_realm(Network.Realm.DEPOSIT, "", "", int(n.value)), UIKit.GREEN, 13))
	var out := UIKit.button("Take out", func() -> void: Network.send_realm(Network.Realm.WITHDRAW, "", "", int(n.value)), UIKit.BTN, 13)
	out.disabled = int(f["rank"]) < 2
	h.add_child(out)
	_text(h, "Everyone can pay in and read the ledger. Only %ss and up take out." % f["titles"][2], 12, UIKit.DIM)
	_body.add_child(UIKit.label("Ledger", 14, UIKit.GOLD))
	var list := UIKit.scroller(_body, Vector2(0, 200))
	for e: Dictionary in f["log"]:
		var row := _line(list)
		var when := UIKit.label(_ago(int(e["ago"])), 12, UIKit.DIM)
		when.custom_minimum_size.x = 100
		row.add_child(when)
		row.add_child(UIKit.wide(UIKit.label(e["text"], 13)))
		var gold := int(e["gold"])
		if gold != 0:
			row.add_child(UIKit.label(("+" if gold > 0 else "") + UIKit.gold(gold), 13, UIKit.GOOD if gold > 0 else UIKit.BAD))


func _lands() -> void:
	var f := _mine()
	var id := int(f.get("id", 0))
	if f.is_empty():
		_text(_body, "Factions fight over these. A Company can hold an outpost, a Noble House a town.", 13, UIKit.DIM)
	else:
		_text(_body, "You can hold %s and %s. To take an outpost, beat its guards and stand at the banner for 90 seconds. Towns fall only in a siege." % [
				_count(int(f["outposts"]), "outpost"), _count(int(f["towns"]), "town")], 13, UIKit.DIM)
	var list := UIKit.scroller(_body, Vector2(0, 300))
	var all: Array = Network.lands.duplicate()
	all.sort_custom(func(a: Dictionary, b: Dictionary) -> bool:
		var ka := [0 if int(a["holder"]) == id and id > 0 else 1, 0 if a["kind"] != "outpost" else 1, a["level"]]
		var kb := [0 if int(b["holder"]) == id and id > 0 else 1, 0 if b["kind"] != "outpost" else 1, b["level"]]
		return ka < kb)
	for l: Dictionary in all:
		_land(list, l, f)


func _land(list: Control, l: Dictionary, f: Dictionary) -> void:
	var mine: bool = not f.is_empty() and int(l["holder"]) == int(f["id"])
	var row := _line(list)
	row.add_child(swatch(int(l["color"]) if int(l["holder"]) > 0 else 12 if l["kind"] != "outpost" else -1, Vector2(14, 34)))
	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 1)
	row.add_child(UIKit.wide(v))
	v.add_child(UIKit.label("%s, %s" % [l["name"], {"outpost": "an outpost", "town": "a town", "keep": "the old keep"}[l["kind"]]], 15, UIKit.GOLD if mine else UIKit.TEXT))
	var about := "Held by %s. " % l["who"]
	about += "%d guards, level %d. " % [int(l["guards"]), int(l["level"])]
	if l["kind"] == "outpost":
		about += "Makes %d %s an hour. Opens the way to %s." % [int(l["amount"]), GameData.get_object(int(l["goods"])).get("name", "goods"), _place(l["near"])]
	else:
		about += "Takes 5% of everything traded there."
	_text(v, about, 12, UIKit.DIM)
	if int(l["truce"]) > 0:
		_text(v, "Under a truce for %s." % _span(int(l["truce"])), 12, UIKit.GOOD)
	if l["by"] != "":
		var s := int(l["siege"])
		_text(v, "Besieged by %s now!" % l["by"] if s < 0 else "%s will lay siege to it in %s." % [l["by"], _span(s)], 12, UIKit.BAD)
	if f.is_empty():
		return
	var rank := int(f["rank"])
	if mine:
		if l["kind"] == "outpost":
			if int(l["stock"]) > 0 and rank >= 1:
				row.add_child(UIKit.button("Collect %d" % (int(l["stock"]) * int(l["amount"])), Network.send_realm.bind(Network.Realm.COLLECT, l["id"]), UIKit.GREEN))
		elif rank == 3 and l["by"] == "":
			row.add_child(UIKit.label("Sieges at", 12, UIKit.DIM))
			var hour := UIKit.number(int(l["hour"]), 0, 23, 64)
			row.add_child(hour)
			row.add_child(UIKit.button("Set (UTC)", func() -> void: Network.send_realm(Network.Realm.HOUR, l["id"], "", int(hour.value))))
		if rank >= 2:
			row.add_child(UIKit.button("Hire a guard, 400", Network.send_realm.bind(Network.Realm.GUARDS, l["id"])))
	elif l["kind"] != "outpost" and rank == 3 and l["by"] == "" and int(f["towns"]) > 0:
		row.add_child(_careful("siege" + l["id"], "Lay siege", "Yes, for 5,000 gold", Network.send_realm.bind(Network.Realm.SIEGE, l["id"])))


func _others() -> void:
	var f := _mine()
	var lead: bool = not f.is_empty() and int(f["rank"]) == 3
	var list := UIKit.scroller(_body, Vector2(0, 360))
	var all: Array = Network.realm.get("all", [])
	if all.is_empty():
		_text(list, "There are none yet. Yours could be the first.", 14, UIKit.DIM)
	for o: Dictionary in all:
		var row := _line(list)
		row.add_child(swatch(int(o["color"]), Vector2(14, 34)))
		var v := VBoxContainer.new()
		v.add_theme_constant_override("separation", 1)
		row.add_child(UIKit.wide(v))
		v.add_child(UIKit.label("%s  <%s>" % [o["name"], o["tag"]], 15))
		_text(v, "%s of %s. %s, %s, %s renown." % [o["tier"], str(CALLINGS[int(o["calling"])][0]).to_lower(), _count(int(o["members"]), "member"),
				_count(int(o["lands"]), "holding"), UIKit.gold(int(o["renown"]))], 12, UIKit.DIM)
		if f.is_empty() or o["id"] == f["id"]:
			continue
		var war := int(o["war"])
		if war > 0:
			v.add_child(UIKit.label("War begins in %s." % _span(int(o["soon"])) if int(o["soon"]) > 0 else "At war, %s left." % _span(war), 12, UIKit.BAD))
		elif o["ally"]:
			v.add_child(UIKit.label("Your allies.", 12, UIKit.GOOD))
		if o["offer"] != "":
			v.add_child(UIKit.label("They offer peace." if o["offer"] == "peace" else "They offer an alliance.", 12, UIKit.GOLD))
		if not lead:
			continue
		if war > 0:
			row.add_child(UIKit.button("Agree to peace" if o["offer"] == "peace" else "Offer peace", Network.send_realm.bind(Network.Realm.PEACE, "", "", int(o["id"])), UIKit.GREEN))
		else:
			if not o["ally"]:
				row.add_child(UIKit.button("Agree" if o["offer"] == "ally" else "Offer alliance", Network.send_realm.bind(Network.Realm.ALLY, "", "", int(o["id"])), UIKit.GREEN if o["offer"] == "ally" else UIKit.BTN))
			row.add_child(_careful("war%d" % o["id"], "Break with them" if o["ally"] else "Declare war", "Yes, break with them" if o["ally"] else "Yes, for 1,000 gold",
					Network.send_realm.bind(Network.Realm.WAR, "", "", int(o["id"]))))


func _place(id: String) -> String:
	for l: Dictionary in Network.lands:
		if l["id"] == id:
			return l["name"]
	return "town"


static func _count(n: int, what: String) -> String:
	return "%s %s%s" % ["no" if n == 0 else str(n), what, "" if n == 1 else "s"]


static func _span(secs: int) -> String:
	if secs < 90 * 60:
		return "%d min" % ceili(secs / 60.0)
	return "%d hours" % roundi(secs / 3600.0) if secs < 48 * 3600 else "%d days" % roundi(secs / 86400.0)


static func _ago(secs: int) -> String:
	return "just now" if secs < 90 else _span(secs) + " ago"


func _bar(value: int, most: int, text: String) -> Control:
	var b := ProgressBar.new()
	b.max_value = maxi(1, most)
	b.value = value
	b.show_percentage = false
	b.custom_minimum_size = Vector2(0, 17)
	b.add_theme_stylebox_override("background", UIKit.box(Color(0.04, 0.04, 0.04), UIKit.BORDER, 1, 2))
	b.add_theme_stylebox_override("fill", UIKit.box(Color(0.45, 0.36, 0.12), Color(0, 0, 0, 0), 0, 2))
	var l := UIKit.label(text, 11)
	l.set_anchors_preset(Control.PRESET_FULL_RECT)
	l.horizontal_alignment = HORIZONTAL_ALIGNMENT_CENTER
	l.vertical_alignment = VERTICAL_ALIGNMENT_CENTER
	b.add_child(l)
	return b
