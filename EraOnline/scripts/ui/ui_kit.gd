class_name UIKit
extends RefCounted
## The look shared by the crafting and market windows.

const BG := Color(0.06, 0.045, 0.03, 0.98)
const ROW := Color(0.11, 0.085, 0.045, 0.85)
const BORDER := Color(0.45, 0.33, 0.13)
const GOLD := Color(0.90, 0.70, 0.22)
const TEXT := Color(0.92, 0.86, 0.72)
const DIM := Color(0.60, 0.54, 0.42)
const GOOD := Color(0.50, 0.85, 0.42)
const BAD := Color(0.92, 0.42, 0.34)
const BTN := Color(0.16, 0.12, 0.05)
const GREEN := Color(0.17, 0.34, 0.12)

static var _tex := TextureCache.new()


static func box(bg: Color, border := Color(0, 0, 0, 0), width := 0, radius := 3) -> StyleBoxFlat:
	var s := StyleBoxFlat.new()
	s.bg_color = bg
	s.border_color = border
	s.set_border_width_all(width)
	s.set_corner_radius_all(radius)
	s.content_margin_left = 8
	s.content_margin_right = 8
	return s


static func label(text: String, size := 13, color := TEXT) -> Label:
	var l := Label.new()
	l.text = text
	l.add_theme_font_size_override("font_size", size)
	l.add_theme_color_override("font_color", color)
	return l


static func wide(c: Control) -> Control:
	c.size_flags_horizontal = Control.SIZE_EXPAND_FILL
	return c


static func button(text: String, pressed: Callable, bg := BTN, size := 12) -> Button:
	var b := Button.new()
	b.text = text
	b.focus_mode = Control.FOCUS_NONE       # so the space bar keeps working the hammer
	b.add_theme_font_size_override("font_size", size)
	b.add_theme_color_override("font_color", TEXT)
	b.add_theme_color_override("font_disabled_color", Color(DIM, 0.7))
	b.add_theme_stylebox_override("normal", box(bg, BORDER, 1))
	b.add_theme_stylebox_override("hover", box(bg.lightened(0.12), GOLD, 1))
	b.add_theme_stylebox_override("pressed", box(bg.darkened(0.2), GOLD, 1))
	b.add_theme_stylebox_override("disabled", box(Color(0.10, 0.09, 0.07), Color(BORDER, 0.4), 1))
	b.pressed.connect(pressed)
	return b


static func number(value: int, lo: int, hi: int, width := 90) -> SpinBox:
	var s := SpinBox.new()
	s.min_value = lo
	s.max_value = hi
	s.value = value
	s.custom_minimum_size = Vector2(width, 26)
	s.select_all_on_focus = true
	return s


static func icon(obj_index: int, size := 32) -> TextureRect:
	var t := TextureRect.new()
	t.custom_minimum_size = Vector2(size, size)
	t.expand_mode = TextureRect.EXPAND_IGNORE_SIZE
	t.stretch_mode = TextureRect.STRETCH_KEEP_ASPECT_CENTERED
	t.texture_filter = CanvasItem.TEXTURE_FILTER_NEAREST
	t.mouse_filter = Control.MOUSE_FILTER_IGNORE
	var fd := GameData.get_grh_frame(int(GameData.get_object(obj_index).get("grh_index", 0)))
	if not fd.is_empty():
		t.texture = _tex.get_texture(int(fd.get("file_num", 0)))
	return t


static var _cut := {}

## The picture of a thing without the empty space round it.
static func picture(obj_index: int) -> Texture2D:
	if not _cut.has(obj_index):
		var whole := icon(obj_index).texture
		_cut[obj_index] = whole
		var used := whole.get_image().get_used_rect() if whole != null else Rect2i()
		if used.has_area():
			var a := AtlasTexture.new()
			a.atlas = whole
			a.region = used
			_cut[obj_index] = a
	return _cut[obj_index]


## A framed window in the middle of the screen. Returns its content box.
static func window(layer: CanvasLayer, title: String, size: Vector2, closed: Callable) -> VBoxContainer:
	var shade := ColorRect.new()
	shade.color = Color(0, 0, 0, 0.35)
	shade.set_anchors_preset(Control.PRESET_FULL_RECT)
	layer.add_child(shade)
	shade.gui_input.connect(func(e: InputEvent) -> void:
		if e is InputEventMouseButton and e.pressed:
			closed.call())
	var p := PanelContainer.new()
	p.custom_minimum_size = size
	p.set_anchors_preset(Control.PRESET_CENTER)
	p.offset_left = -size.x / 2
	p.offset_top = -size.y / 2 - 20
	p.offset_right = size.x / 2
	p.offset_bottom = size.y / 2 - 20
	var style := box(BG, BORDER, 2, 5)
	style.set_content_margin_all(12)
	p.add_theme_stylebox_override("panel", style)
	layer.add_child(p)
	var all := VBoxContainer.new()
	all.add_theme_constant_override("separation", 8)
	p.add_child(all)
	var head := HBoxContainer.new()
	head.add_child(wide(label(title, 18, GOLD)))
	head.add_child(button(" X ", closed))
	all.add_child(head)
	return all


static func scroller(into: Control, min_size: Vector2) -> VBoxContainer:
	var s := ScrollContainer.new()
	s.custom_minimum_size = min_size
	s.size_flags_vertical = Control.SIZE_EXPAND_FILL
	s.horizontal_scroll_mode = ScrollContainer.SCROLL_MODE_DISABLED
	into.add_child(s)
	var v := VBoxContainer.new()
	v.add_theme_constant_override("separation", 3)
	s.add_child(wide(v))
	return v


## What a thing does, in a few words.
static func stats(obj_index: int) -> String:
	var o := GameData.get_object(obj_index)
	if int(o.get("make_item", 0)) > 0:
		return "Teaches you to make this. Needs skill %d" % int(o.get("skill", 0)) if int(o.get("skill", 0)) > 0 else "Teaches you to make this"
	var out: Array = []
	if int(o.get("max_hit", 0)) > 0:
		out.append("Damage %d-%d" % [int(o.get("min_hit", 0)), int(o["max_hit"])])
	if int(o.get("def", 0)) > 0:
		out.append("Defence +%d" % int(o["def"]))
	if int(o.get("level", 0)) > 1:
		out.append("Level %d to use" % int(o["level"]))
	if int(o.get("meal", 0)) > 0:
		out.append("A proper meal")
	if o.has("about"):
		out.append(str(o["about"]))
	return ", ".join(out)


static func clear(c: Node) -> void:
	for n in c.get_children():
		c.remove_child(n)
		n.queue_free()


static func cap(text: String) -> String:
	return text.left(1).to_upper() + text.substr(1)


static func gold(n: int) -> String:
	var s := str(absi(n))
	var out := ""
	while s.length() > 3:
		out = "," + s.right(3) + out
		s = s.left(-3)
	return ("-" if n < 0 else "") + s + out
