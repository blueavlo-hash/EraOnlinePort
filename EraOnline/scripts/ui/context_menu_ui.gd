class_name ContextMenuUI
extends CanvasLayer
## The menu on a right click. The world says what is in it: a title, a line under
## it, and groups of entries {text, do, tone}. The first entry is what a left
## click would do.

const WIDTH := 210.0

var _panel: PanelContainer = null
var _list: VBoxContainer = null


func _ready() -> void:
	layer = 12
	visible = false
	var catcher := Control.new()
	catcher.set_anchors_preset(Control.PRESET_FULL_RECT)
	add_child(catcher)
	catcher.gui_input.connect(func(e: InputEvent) -> void:
		if e is InputEventMouseButton and e.pressed:
			visible = false)
	_panel = PanelContainer.new()
	var style := UIKit.box(UIKit.BG, UIKit.BORDER, 2, 5)
	style.set_content_margin_all(6)
	style.shadow_color = Color(0, 0, 0, 0.45)
	style.shadow_size = 6
	_panel.add_theme_stylebox_override("panel", style)
	add_child(_panel)
	_list = VBoxContainer.new()
	_list.custom_minimum_size = Vector2(WIDTH, 0)
	_list.add_theme_constant_override("separation", 0)
	_panel.add_child(_list)


func show_menu(at: Vector2, title: String, under: String, groups: Array) -> void:
	UIKit.clear(_list)
	_list.add_child(_pad(UIKit.label(title, 15, UIKit.GOLD)))
	if under != "":
		_list.add_child(_pad(UIKit.label(under, 11, UIKit.DIM)))
	var first := true
	for g: Dictionary in groups:
		if (g["items"] as Array).is_empty():
			continue
		var line := HSeparator.new()
		line.add_theme_constant_override("separation", 7)
		_list.add_child(line)
		if g["title"] != "":
			_list.add_child(_pad(UIKit.label(g["title"], 10, UIKit.DIM)))
		for it: Dictionary in g["items"]:
			_list.add_child(_entry(it, first))
			first = false
	visible = true
	_panel.reset_size()
	var size := _panel.get_combined_minimum_size()
	var room := get_viewport().get_visible_rect().size
	_panel.position = at.clamp(Vector2(4, 4), (room - size - Vector2(4, 4)).max(Vector2(4, 4)))


func _pad(l: Label) -> MarginContainer:
	var m := MarginContainer.new()
	m.add_theme_constant_override("margin_left", 8)
	m.add_child(l)
	return m


func _entry(it: Dictionary, main: bool) -> Button:
	var b := Button.new()
	b.text = it["text"]
	b.alignment = HORIZONTAL_ALIGNMENT_LEFT
	b.focus_mode = Control.FOCUS_NONE
	b.custom_minimum_size = Vector2(0, 25)
	b.clip_text = true
	b.add_theme_font_size_override("font_size", 13)
	var col: Color = {"bad": UIKit.BAD, "good": UIKit.GOOD}.get(it.get("tone", ""), UIKit.GOLD if main else UIKit.TEXT)
	b.add_theme_color_override("font_color", col)
	b.add_theme_color_override("font_hover_color", col.lightened(0.3))
	b.add_theme_stylebox_override("normal", UIKit.box(Color(0, 0, 0, 0)))
	b.add_theme_stylebox_override("hover", UIKit.box(Color(0.30, 0.22, 0.08, 0.9)))
	b.add_theme_stylebox_override("pressed", UIKit.box(Color(0.20, 0.15, 0.05, 0.9)))
	b.pressed.connect(func() -> void:
		visible = false
		(it["do"] as Callable).call())
	return b


func _input(event: InputEvent) -> void:
	if visible and event is InputEventKey and event.pressed:
		visible = false
		if event.keycode == KEY_ESCAPE:
			get_viewport().set_input_as_handled()
