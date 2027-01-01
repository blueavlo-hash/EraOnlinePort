class_name WorkUI
extends CanvasLayer
## What you do while your hands are busy. Gathering and cooking give one moment to
## react (a bite, a glint). Crafting is a row of blows: a marker runs back and
## forth, and each press counts for how close it was to the bright zone.
## Space or a click on the panel. Doing nothing always works too, with plainer
## results.

## Skill names indexed from 1 (index 0 is unused placeholder).
const SKILL_NAMES: Array = [
	"",              # 0 — unused
	"Cooking",       # 1
	"Musicianship",  # 2
	"Tailoring",     # 3
	"Carpentry",     # 4
	"Lumberjacking", # 5
	"Tactics",       # 6
	"Disguise",      # 7
	"Merchant",      # 8
	"Blacksmithing", # 9
	"Hiding",        # 10
	"Magery",        # 11
	"Lockpicking",   # 12
	"Pickpocketing", # 13
	"Stealth",       # 14
	"Poisoning",     # 15
	"Swordsmanship", # 16
	"Parrying",      # 17
	"Animal Taming", # 18
	"Religion Lore", # 19
	"Fishing",       # 20
	"Mining",        # 21
	"Backstabbing",  # 22
	"Healing",       # 23
	"Surviving",     # 24
	"Etiquette",     # 25
	"Streetwise",    # 26
	"Meditating",    # 27
	"Archery",       # 28
	"Herbalism",     # 29
	"Alchemy",       # 30
]
const CALLS := {20: "A bite!", 21: "A glint in the rock!", 5: "The wood splits!", 1: "It is done!", 29: "A fine stem!"}
const HINTS := {20: "Wait for a bite, then press SPACE", 21: "Watch for a glint, then press SPACE", 5: "Watch for a split, then press SPACE", 1: "Press SPACE the moment it is done", 29: "Watch for a fine stem, then press SPACE"}
const BAR := Rect2(20, 34, 360, 26)

var _panel: Panel
var _skill := 0
var _total := 0.0
var _left := 0.0
var _window := 0.0          # the moment to react, while open
var _window_total := 1.0
var _missed := false

var _centres: Array = []    # crafting, out of 200
var _points: Array = []
var _width := 30
var _period := 1.5
var _clock := 0.0
var _what := ""
var _flash := 0.0


func _ready() -> void:
	layer = 11
	_panel = Panel.new()
	_panel.size = Vector2(400, 104)
	_panel.position = Vector2(440, 470)
	_panel.add_theme_stylebox_override("panel", UIKit.box(UIKit.BG, UIKit.BORDER, 2, 5))
	_panel.draw.connect(_draw_panel)
	_panel.gui_input.connect(func(e: InputEvent) -> void:
		if e is InputEventMouseButton and e.pressed and e.button_index == MOUSE_BUTTON_LEFT:
			press())
	add_child(_panel)
	_panel.visible = false
	Network.on_prompt.connect(func(_skill_id: int, ms: int) -> void:
		_window = ms / 1000.0
		_window_total = _window)
	Network.on_craft_start.connect(_on_craft_start)
	Network.on_craft_hit.connect(func(_blow: int, points: int) -> void:
		_points.append(points)
		_flash = 0.35)


func busy() -> bool:
	return _panel.visible and (_skill in CALLS or not _centres.is_empty())


func start_progress(skill: int, ms: int) -> void:
	_centres = []
	_points = []
	_window = 0.0
	_missed = false
	_skill = skill
	_total = ms / 1000.0
	_left = _total
	_panel.visible = ms > 0


func _on_craft_start(recipe: int, period_ms: int, width: int, centres: Array) -> void:
	_centres = centres
	_points = []
	_width = width
	_period = period_ms / 1000.0
	_clock = 0.0
	_what = GameData.item_name(int(GameData.get_object(recipe).get("make_item", 0)))


## Where the marker is, 0 to 200 and back.
func marker() -> float:
	return 200.0 * (1.0 - absf(2.0 * fposmod(_clock / _period, 1.0) - 1.0))


func press() -> void:
	if not busy():
		return
	if not _centres.is_empty():
		Network.send_work_hit(roundi(marker()))
	elif not _missed:
		_missed = _window <= 0.0
		_window = 0.0
		Network.send_work_hit(0)


func _process(delta: float) -> void:
	if not _panel.visible:
		return
	_left -= delta
	_clock += delta
	_flash = maxf(0.0, _flash - delta)
	if _window > 0.0:
		_window -= delta
		_missed = _window <= 0.0
	if _left < -2.0:
		_panel.visible = false
	_panel.queue_redraw()


func _write(text: String, y: float, color: Color, size := 14) -> void:
	_panel.draw_string(ThemeDB.fallback_font, Vector2(0, y), text, HORIZONTAL_ALIGNMENT_CENTER, _panel.size.x, size, color)


func _draw_panel() -> void:
	var time := clampf(_left / maxf(_total, 0.01), 0.0, 1.0)
	if _centres.is_empty():
		var title: String = SKILL_NAMES[_skill] if _skill < SKILL_NAMES.size() else "Working"
		if _window > 0.0:
			var f := _window / _window_total
			var glow := 0.5 + 0.5 * sin(_clock * 18.0)
			_panel.draw_rect(Rect2(Vector2.ZERO, _panel.size), Color(0.95, 0.72, 0.2, 0.16 + 0.14 * glow))
			_write("%s  Press SPACE!" % CALLS.get(_skill, "Now!"), 24, Color(1.0, 0.92, 0.55), 18)
			_panel.draw_rect(BAR, Color(0.1, 0.08, 0.05))
			_panel.draw_rect(Rect2(BAR.position, Vector2(BAR.size.x * f, BAR.size.y)), Color(0.98, 0.76, 0.22))
		else:
			_write(title, 23, UIKit.GOLD, 15)
			_panel.draw_rect(BAR, Color(0.1, 0.08, 0.05))
			_panel.draw_rect(Rect2(BAR.position, Vector2(BAR.size.x * (1.0 - time), BAR.size.y)), Color(0.52, 0.38, 0.14))
		_panel.draw_rect(BAR, UIKit.BORDER, false, 1.0)
		if _skill in HINTS:
			_write("Missed it" if _missed else HINTS[_skill], 80, UIKit.DIM, 12)
		return

	# Crafting
	_write(_what, 23, UIKit.GOLD, 15)
	var px := BAR.size.x / 200.0
	_panel.draw_rect(BAR, Color(0.1, 0.08, 0.05))
	var n := _points.size()
	if n < _centres.size():
		var at: float = BAR.position.x + float(_centres[n]) * px
		for z in [[2.0, Color(0.42, 0.30, 0.10)], [1.0, Color(0.80, 0.56, 0.16)], [0.34, Color(1.0, 0.92, 0.58)]]:
			var half: float = _width * 0.5 * float(z[0]) * px
			var from := maxf(BAR.position.x, at - half)
			var to := minf(BAR.end.x, at + half)
			_panel.draw_rect(Rect2(from, BAR.position.y, to - from, BAR.size.y), z[1])
		var m := BAR.position.x + marker() * px
		_panel.draw_rect(Rect2(m - 2, BAR.position.y - 5, 4, BAR.size.y + 10), Color(1, 1, 1))
	_panel.draw_rect(BAR, UIKit.BORDER, false, 1.0)
	for i in _centres.size():
		var c := Vector2(200 + (i - (_centres.size() - 1) * 0.5) * 26, 70)
		var col := Color(0.25, 0.21, 0.15)
		if i < n:
			var pt: int = _points[i]
			col = Color(1.0, 0.86, 0.38) if pt >= 100 else Color(0.62, 0.78, 0.36) if pt >= 75 else Color(0.66, 0.46, 0.2) if pt > 0 else Color(0.62, 0.2, 0.16)
		_panel.draw_circle(c, 7 + (4.0 * _flash / 0.35 if i == n - 1 else 0.0), col)
	_write("SPACE", 91, UIKit.DIM, 10)
	_panel.draw_rect(Rect2(0, _panel.size.y - 3, _panel.size.x * time, 3), Color(0.52, 0.38, 0.14))
