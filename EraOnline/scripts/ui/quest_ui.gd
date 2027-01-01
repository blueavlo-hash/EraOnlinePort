class_name QuestUI
extends CanvasLayer
## The quest journal (Q) and the short list of quests kept on screen under the
## minimap, with how far away the next place is.

const WIDTH       := 220
const MARGIN      := 10
const TOP         := 240   # below the minimap
const TRACKED     := 3
const EVERY       := 0.4   # seconds between updates of the distances

## quest id -> {name, objectives_str, where, completed, ready, mark, desc, rewards}
var _quests: Dictionary = {}
var _untracked: Dictionary = {}      # quest id -> true
var _tracker: VBoxContainer = null
var _shade: PanelContainer = null    # behind the tracker, so it reads on any ground
var _journal: Control = null
var _dist: Dictionary = {}           # quest id -> its Label
var _wait := 0.0
var world: WorldMap = null


func _ready() -> void:
	layer = 6
	_tracker = VBoxContainer.new()
	_tracker.custom_minimum_size = Vector2(WIDTH, 0)
	_tracker.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tracker.add_theme_constant_override("separation", 1)
	_shade = PanelContainer.new()
	_shade.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_shade.visible = false
	var style := UIKit.box(Color(0.05, 0.04, 0.02, 0.62))
	style.content_margin_top = 4
	style.content_margin_bottom = 6
	_shade.add_theme_stylebox_override("panel", style)
	add_child(_shade)
	_shade.add_child(_tracker)
	_reposition()
	get_viewport().size_changed.connect(_reposition)


func _reposition() -> void:
	_shade.position = Vector2(get_viewport().get_visible_rect().size.x - WIDTH - 16 - MARGIN, TOP)


func _process(delta: float) -> void:
	_wait -= delta
	if _wait > 0.0 or world == null:
		return
	_wait = EVERY
	for id in _dist:
		(_dist[id] as Label).text = _way(_quests[id]["mark"])


func _input(event: InputEvent) -> void:
	if not (event is InputEventKey and event.pressed and not event.echo):
		return
	if event.keycode == KEY_ESCAPE and is_open():
		close()
		get_viewport().set_input_as_handled()
	elif event.keycode == KEY_Q and world != null and not world._chat_ui.is_input_open() \
			and not get_viewport().gui_get_focus_owner() is LineEdit:
		if is_open():
			close()
		else:
			open()
		get_viewport().set_input_as_handled()


func is_open() -> bool:
	return _journal != null


func open() -> void:
	close()
	layer = 13
	_journal = Control.new()
	_journal.set_anchors_preset(Control.PRESET_FULL_RECT)
	add_child(_journal)
	_fill()


func close() -> void:
	if _journal != null:
		_journal.queue_free()
		_journal = null
	layer = 6


## Add or change a quest.
func update_quest(quest_id: int, quest_name: String, objectives_str: String,
		completed: bool, where: String = "", more: Dictionary = {}) -> void:
	_quests[quest_id] = {
		"where": where, "name": quest_name, "objectives_str": objectives_str, "completed": completed,
		"ready": more.get("ready", false), "mark": more.get("mark", Vector2i.ZERO),
		"desc": more.get("desc", ""), "rewards": more.get("rewards", {}),
	}
	_refresh()


func clear_quests() -> void:
	_quests.clear()
	_refresh()


func _refresh() -> void:
	_rebuild_tracker()
	if is_open():
		_fill()


func _active() -> Array:
	return _quests.keys().filter(func(id: int) -> bool: return not _quests[id]["completed"])


## The quests kept on screen and on the map: [[name, place], ...]
func marks() -> Array:
	var out := []
	for id in _active():
		if not _untracked.has(id) and _quests[id]["mark"] != Vector2i.ZERO:
			out.append([_quests[id]["name"], _quests[id]["mark"]])
	return out


func _way(mark: Vector2i) -> String:
	if mark == Vector2i.ZERO or world == null:
		return ""
	var d := mark - world.cam_tile
	var far := maxi(absi(d.x), absi(d.y))
	if far <= 4:
		return "You are there"
	var names := ["east", "south-east", "south", "south-west", "west", "north-west", "north", "north-east"]
	return "%d steps %s" % [far, names[posmod(roundi(Vector2(d).angle() / (PI / 4.0)), 8)]]


func _rebuild_tracker() -> void:
	UIKit.clear(_tracker)
	_dist.clear()
	var ids := _active().filter(func(id: int) -> bool: return not _untracked.has(id))
	for id in ids.slice(0, TRACKED):
		var q: Dictionary = _quests[id]
		_track_line(q["name"], 13, UIKit.GOLD)
		_track_line(q["objectives_str"], 12, UIKit.GOOD if q["ready"] else Color(0.95, 0.95, 0.95))
		_track_line(q["where"], 11, Color(0.80, 0.80, 0.72))
		if q["mark"] != Vector2i.ZERO:
			_dist[id] = _track_line(_way(q["mark"]), 11, Color(0.55, 0.80, 1.0))
	if ids.size() > TRACKED:
		_track_line("and %d more (Q)" % (ids.size() - TRACKED), 11, UIKit.DIM)
	_shade.visible = not ids.is_empty()
	_shade.reset_size.call_deferred()


func _track_line(text: String, size: int, col: Color) -> Label:
	var l := UIKit.label(text, size, col)
	l.visible = text != ""
	l.custom_minimum_size = Vector2(WIDTH, 0)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	l.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_tracker.add_child(l)
	return l


# ---------------------------------------------------------------------------
# The journal
# ---------------------------------------------------------------------------

func _fill() -> void:
	UIKit.clear(_journal)
	var size := Vector2(600, 460)
	var layer_of := CanvasLayer.new()
	layer_of.layer = layer
	_journal.add_child(layer_of)
	var all := UIKit.window(layer_of, "Quest journal", size, close)
	var list := UIKit.scroller(all, Vector2(size.x - 30, size.y - 70))
	list.add_theme_constant_override("separation", 6)
	var ids := _active()
	if ids.is_empty():
		list.add_child(QuestDialogUI._text("You have no quests. Look for people with a yellow ! over their head: the Mayor by the fountain, the cook, the smith, and the guildmasters in their halls.", 14, UIKit.DIM))
	for id in ids:
		list.add_child(_card(id))
	var done := _quests.keys().filter(func(id: int) -> bool: return _quests[id]["completed"])
	if not done.is_empty():
		list.add_child(UIKit.label("Finished today", 12, UIKit.DIM))
		for id in done:
			list.add_child(UIKit.label("✓  " + str(_quests[id]["name"]), 13, UIKit.GOOD))


func _card(id: int) -> PanelContainer:
	var q: Dictionary = _quests[id]
	var p := PanelContainer.new()
	var style := UIKit.box(UIKit.ROW, UIKit.GOOD if q["ready"] else UIKit.BORDER, 1, 4)
	style.set_content_margin_all(10)
	p.add_theme_stylebox_override("panel", style)
	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 4)
	p.add_child(v)
	var head := HBoxContainer.new()
	head.add_theme_constant_override("separation", 6)
	head.add_child(UIKit.wide(UIKit.label(q["name"], 16, UIKit.GOLD)))
	head.add_child(UIKit.button("Hide" if not _untracked.has(id) else "Show on screen", func() -> void:
		if _untracked.has(id):
			_untracked.erase(id)
		else:
			_untracked[id] = true
		_refresh.call_deferred()))
	var drop := UIKit.button("Give up", Callable(self, "_ignore"))
	drop.pressed.connect(func() -> void:
		if drop.text == "Give up":
			drop.text = "Really?"
			return
		Network.send_quest_abandon(id)
		_quests.erase(id)
		_refresh.call_deferred())
	head.add_child(drop)
	v.add_child(head)
	if q["desc"] != "":
		v.add_child(_para(q["desc"], 13, UIKit.TEXT))
	v.add_child(_para(q["objectives_str"], 14, UIKit.GOOD if q["ready"] else Color.WHITE))
	var way := _way(q["mark"])
	v.add_child(_para(q["where"] + ("" if way == "" else "  (%s)" % way), 13, Color(0.62, 0.78, 0.92)))
	if not (q["rewards"] as Dictionary).is_empty():
		v.add_child(QuestDialogUI.reward_row(q["rewards"], 24))
	return p


func _ignore() -> void:
	pass


func _para(s: String, size: int, col: Color) -> Label:
	var l := UIKit.label(s, size, col)
	l.autowrap_mode = TextServer.AUTOWRAP_WORD_SMART
	return l
