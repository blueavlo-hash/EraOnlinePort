class_name MinimapUI
extends CanvasLayer
## Era Online — Minimap (top-right, collapsible).
##
## Layout (1280×720 viewport):
##   Collapsed : 210 × 22 px  — header bar only, "Map" label + expand button
##   Expanded  : 210 × 228 px — header + 200×200 map image + entity dots
##
## World-map wires this up:
##   _minimap = MinimapUI.new()
##   add_child(_minimap)
##   _minimap.set_world(self)        ← gives us a reference for per-frame reads
##   _minimap.update_map(_tiles)     ← called after every _load_map()

# ---------------------------------------------------------------------------
# Constants
# ---------------------------------------------------------------------------

const VIEWPORT_W   := 1280
const MAP_PX       := 200       # display size of the map image in pixels
const MAP_IMG      := 200       # baked image size (2 px per tile → sharper paths)
const HEADER_H     := 22
const PANEL_W      := MAP_PX + 10
const PANEL_H_FULL := HEADER_H + MAP_PX + 4
const MARGIN       := 8

const C_PANEL  := Color(0.06, 0.05, 0.03, 0.88)
const C_BORDER := Color(0.40, 0.30, 0.12, 1.0)
const C_HEADER := Color(0.10, 0.08, 0.04, 1.0)
const C_OPEN   := Color(0.18, 0.26, 0.14, 1.0)
const C_BLOCK  := Color(0.10, 0.09, 0.08, 1.0)
const C_WATER  := Color(0.12, 0.18, 0.28, 1.0)
const C_PLAYER := Color(1.00, 0.95, 0.25, 1.0)
const C_ALLY   := Color(0.35, 0.65, 1.00, 1.0)
const C_FOLK   := Color(0.85, 0.80, 0.65, 1.0)
const C_ENEMY  := Color(1.00, 0.25, 0.25, 1.0)
const C_NPC    := Color(0.40, 0.90, 0.40, 1.0)

# ---------------------------------------------------------------------------
# State
# ---------------------------------------------------------------------------

var _world:    WorldMap        = null
var _expanded: bool            = true
var _map_tex:  ImageTexture    = null

var _panel:         Panel        = null
var _dots_layer:    Control      = null   # redraws entity dots every frame
## Picture of the whole outdoor world, one pixel per tile (tools/render_world_map.py).
var _world_tex:     Texture2D    = null
var _in_world:      bool         = false
var _big_map:       Control      = null   # the full world map, opened with M
var _map_rect:      TextureRect  = null
var _toggle_btn:    Button       = null
var _name_label:    Label        = null
var _night_overlay: ColorRect    = null   # tints minimap at night

## GRH index → averaged Color. Persists across map loads since GRH data is global.
var _grh_color_cache: Dictionary = {}
## Cached neighbor edge strips: direction → {map_id, tex}
var _neighbor_strip_cache: Dictionary = {}
## How many tiles of neighbor to show on each edge.
const NEIGHBOR_STRIP := 10

# ---------------------------------------------------------------------------
# Setup
# ---------------------------------------------------------------------------

func _ready() -> void:
	layer = 9
	_build_ui()


func set_world(world: WorldMap) -> void:
	_world = world


func set_darkness(darkness: float) -> void:
	## Called by world_map each time lighting updates. Tints the minimap navy at night.
	if _night_overlay == null:
		return
	_night_overlay.color = Color(0.0, 0.0, 0.05, darkness * 0.72)


func update_map(tiles: Dictionary, map_name: String = "") -> void:
	## Called by world_map after loading tile data. Bakes the static map image.
	## Averages a 3×3 pixel grid from each tile's GRH region and composites
	## layer2 on top so terrain, trees, and buildings all show through.
	_in_world = false
	_map_rect.visible = _expanded
	_name_label.text = map_name if not map_name.is_empty() else "Inside"
	if _big_map != null:
		_big_map.visible = false
	_neighbor_strip_cache.clear()  # regenerate neighbor strips for new map

	# 2 pixels per tile → paths that are 1 tile wide become 2px lines
	var img := Image.create(MAP_IMG, MAP_IMG, false, Image.FORMAT_RGB8)
	var px_per_tile: int = MAP_IMG / 100   # = 2

	# Per-call image cache: file_num → Image
	var img_cache: Dictionary = {}

	for y in range(1, 101):
		for x in range(1, 101):
			var col := _tile_color(tiles, x, y, img_cache)

			# Write a px_per_tile × px_per_tile block for this tile.
			var bx: int = (x - 1) * px_per_tile
			var by: int = (y - 1) * px_per_tile
			for dy in px_per_tile:
				for dx in px_per_tile:
					img.set_pixel(bx + dx, by + dy, col)

	_map_tex = ImageTexture.create_from_image(img)
	_map_rect.texture = _map_tex
	_dots_layer.queue_redraw()


## Outdoors the minimap is a window onto one picture of the whole world.
func show_world() -> void:
	if _world_tex == null:
		_world_tex = load("res://assets/world_map.png")
	_in_world = true
	_map_rect.visible = false
	_neighbor_strip_cache.clear()


## Open or close the map of the whole world.
func toggle_world_map() -> void:
	if not _in_world:
		return
	if _big_map == null:
		_big_map = Control.new()
		_big_map.visible = false
		_big_map.mouse_filter = Control.MOUSE_FILTER_IGNORE
		_big_map.set_anchors_preset(Control.PRESET_FULL_RECT)
		_big_map.draw.connect(_draw_big_map)
		add_child(_big_map)
	_big_map.visible = not _big_map.visible


func _draw_big_map() -> void:
	var size := _world_tex.get_size()
	# Leave room for the title above and the HUD bar below.
	var view := _big_map.size - Vector2(0, 90)
	var scale := minf((view.x - 40.0) / size.x, (view.y - 50.0) / size.y)
	var rect := Rect2((view - size * scale) * 0.5 + Vector2(0, 12), size * scale)
	var frame := rect.grow_individual(4, 26, 4, 4)
	_big_map.draw_rect(frame.grow(2), C_BORDER)
	_big_map.draw_rect(frame, C_PANEL)
	_big_map.draw_texture_rect(_world_tex, rect, false)
	_named.clear()
	for l: Dictionary in Network.lands:
		_banner(_big_map, rect.position + Vector2(int(l["x"]), int(l["y"])) * scale, l, true)
	var g: Dictionary = Network.wagon
	if g.get("has", false) and g.has("x") and GameData.is_world(int(g["map"])):
		var w := rect.position + Vector2(int(g["x"]), int(g["y"])) * scale
		_big_map.draw_rect(Rect2(w - Vector2(5, 4), Vector2(10, 8)), Color.BLACK)
		_big_map.draw_rect(Rect2(w - Vector2(4, 3), Vector2(8, 6)), Color(0.95, 0.75, 0.45))
		_big_map.draw_string_outline(ThemeDB.fallback_font, w + Vector2(8, 5), "your wagon", HORIZONTAL_ALIGNMENT_LEFT, -1, 11, 4, Color.BLACK)
		_big_map.draw_string(ThemeDB.fallback_font, w + Vector2(8, 5), "your wagon", HORIZONTAL_ALIGNMENT_LEFT, -1, 11, Color(0.95, 0.85, 0.65))
	for m in _world.quest_marks():
		var q := rect.position + Vector2(m[1]) * scale
		_diamond(_big_map, q, 7.0)
		_big_map.draw_string_outline(ThemeDB.fallback_font, q + Vector2(11, 5), m[0], HORIZONTAL_ALIGNMENT_LEFT, -1, 13, 5, Color.BLACK)
		_big_map.draw_string(ThemeDB.fallback_font, q + Vector2(11, 5), m[0], HORIZONTAL_ALIGNMENT_LEFT, -1, 13, Color(1.0, 0.85, 0.35))
	var at := rect.position + Vector2(_world.cam_tile) * scale
	var pulse := 5.0 + 2.0 * sin(Time.get_ticks_msec() / 200.0)
	_big_map.draw_circle(at, pulse + 2.0, Color.BLACK)
	_big_map.draw_circle(at, pulse, C_PLAYER)
	_big_map.draw_string(ThemeDB.fallback_font, rect.position + Vector2(4, -8),
			"World map   %d, %d   (M to close)" % [_world.cam_tile.x, _world.cam_tile.y],
			HORIZONTAL_ALIGNMENT_LEFT, -1, 14, C_PLAYER)


func _sample_grh(grh_index: int, img_cache: Dictionary) -> Color:
	## Returns the true average colour of a GRH tile region by summing every
	## non-transparent pixel.  Result is cached per grh_index so each unique
	## tile type is only computed once regardless of how many tiles share it.
	if _grh_color_cache.has(grh_index):
		return _grh_color_cache[grh_index]

	var fd: Dictionary = GameData.get_grh_frame(grh_index, 0)
	if fd.is_empty():
		_grh_color_cache[grh_index] = Color.TRANSPARENT
		return Color.TRANSPARENT
	var file_num: int = fd.get("file_num", 0)
	if file_num <= 0:
		_grh_color_cache[grh_index] = Color.TRANSPARENT
		return Color.TRANSPARENT

	if not img_cache.has(file_num):
		var tex: Texture2D = _world.tex_cache.get_texture(file_num)
		img_cache[file_num] = tex.get_image() if tex != null else null

	var src: Image = img_cache.get(file_num)
	if src == null:
		_grh_color_cache[grh_index] = Color.TRANSPARENT
		return Color.TRANSPARENT

	var sx: int = fd.get("sx", 0)
	var sy: int = fd.get("sy", 0)
	var pw: int = fd.get("pixel_width",  32)
	var ph: int = fd.get("pixel_height", 32)
	var iw: int = src.get_width()
	var ih: int = src.get_height()

	# Sum every pixel in the tile region — full average, not a sparse sample.
	var r := 0.0; var g := 0.0; var b := 0.0; var n := 0
	for py in range(sy, mini(sy + ph, ih)):
		for px in range(sx, mini(sx + pw, iw)):
			var c := src.get_pixel(px, py)
			if c.a > 0.05:
				r += c.r; g += c.g; b += c.b; n += 1

	var col := Color(r / n, g / n, b / n, float(n) / float(pw * ph)) if n > 0 else Color.TRANSPARENT
	_grh_color_cache[grh_index] = col
	return col


# ---------------------------------------------------------------------------
# Build
# ---------------------------------------------------------------------------

func _build_ui() -> void:
	var panel_x := VIEWPORT_W - PANEL_W - MARGIN

	# ── Outer panel ──────────────────────────────────────────────────────────
	_panel = Panel.new()
	_panel.position = Vector2(panel_x, MARGIN)
	_panel.size     = Vector2(PANEL_W, PANEL_H_FULL)
	_panel.add_theme_stylebox_override("panel", _make_box(C_PANEL, C_BORDER, 1))
	add_child(_panel)

	# ── Header bar ───────────────────────────────────────────────────────────
	var header := Panel.new()
	header.position = Vector2(0, 0)
	header.size     = Vector2(PANEL_W, HEADER_H)
	header.add_theme_stylebox_override("panel", _make_box(C_HEADER, C_BORDER, 1))
	header.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_panel.add_child(header)

	_name_label = Label.new()
	_name_label.text = "Map"
	_name_label.add_theme_font_size_override("font_size", 11)
	_name_label.add_theme_color_override("font_color", Color(0.85, 0.65, 0.15, 1.0))
	_name_label.position = Vector2(6, 3)
	_name_label.size     = Vector2(PANEL_W - 28, HEADER_H - 4)
	_name_label.mouse_filter = Control.MOUSE_FILTER_IGNORE
	header.add_child(_name_label)

	_toggle_btn = Button.new()
	_toggle_btn.text = "−"
	_toggle_btn.position = Vector2(PANEL_W - 22, 2)
	_toggle_btn.size     = Vector2(18, 18)
	_toggle_btn.add_theme_font_size_override("font_size", 12)
	_toggle_btn.add_theme_stylebox_override("normal",
			_make_box(Color(0.14, 0.10, 0.04, 1.0), C_BORDER, 1))
	_toggle_btn.add_theme_stylebox_override("hover",
			_make_box(Color(0.24, 0.18, 0.06, 1.0), Color(0.85, 0.65, 0.15, 1.0), 1))
	_toggle_btn.add_theme_stylebox_override("pressed",
			_make_box(Color(0.08, 0.06, 0.02, 1.0), C_BORDER, 1))
	_toggle_btn.add_theme_color_override("font_color", Color(0.85, 0.65, 0.15, 1.0))
	_toggle_btn.pressed.connect(_on_toggle)
	header.add_child(_toggle_btn)

	# ── Map texture rect ──────────────────────────────────────────────────────
	_map_rect = TextureRect.new()
	_map_rect.position             = Vector2(5, HEADER_H + 2)
	_map_rect.size                 = Vector2(MAP_PX, MAP_PX)
	_map_rect.expand_mode          = TextureRect.EXPAND_FIT_WIDTH_PROPORTIONAL
	_map_rect.stretch_mode         = TextureRect.STRETCH_SCALE
	_map_rect.texture_filter       = CanvasItem.TEXTURE_FILTER_LINEAR
	_map_rect.mouse_filter         = Control.MOUSE_FILTER_IGNORE
	_panel.add_child(_map_rect)

	# ── Entity dot overlay (redraws every frame via _MinimapDots inner node) ──
	_dots_layer = _MinimapDots.new(self)
	_dots_layer.position     = Vector2(5, HEADER_H + 2)
	_dots_layer.size         = Vector2(MAP_PX, MAP_PX)
	_dots_layer.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_panel.add_child(_dots_layer)

	# ── Night darkness overlay ────────────────────────────────────────────────
	_night_overlay = ColorRect.new()
	_night_overlay.position     = Vector2(5, HEADER_H + 2)
	_night_overlay.size         = Vector2(MAP_PX, MAP_PX)
	_night_overlay.color        = Color(0.0, 0.0, 0.05, 0.0)
	_night_overlay.mouse_filter = Control.MOUSE_FILTER_IGNORE
	_panel.add_child(_night_overlay)


# ---------------------------------------------------------------------------
# Per-frame dot drawing
# ---------------------------------------------------------------------------

func _process(_delta: float) -> void:
	if _expanded and _world != null:
		_dots_layer.queue_redraw()
	if _in_world and _world != null:
		_name_label.text = "%d, %d   (M: world map)" % [_world.cam_tile.x, _world.cam_tile.y]
	if _big_map != null and _big_map.visible:
		_big_map.queue_redraw()


func _draw_dots() -> void:
	## Called from _MinimapDots._draw() — drawing commands execute on that node's canvas.
	if _world == null:
		return

	# Top-left tile of the 100x100 tiles shown.
	var corner := Vector2.ONE
	if _in_world:
		var mid: Vector2 = _world._cam_pixel / WorldMap.TILE
		corner = mid - Vector2(50, 50)
		_dots_layer.draw_rect(Rect2(0, 0, MAP_PX, MAP_PX), C_WATER)
		_dots_layer.draw_texture_rect_region(_world_tex, Rect2(0, 0, MAP_PX, MAP_PX),
				Rect2(corner - Vector2.ONE, Vector2(100, 100)))
	else:
		# Neighbor edge strips, fading into the map edges.
		_draw_neighbor_strips()

	var chars: Dictionary = _world._chars
	var player_idx: int   = _world._player_idx
	var scale := float(MAP_PX) / 100.0

	for cid in chars:
		var c = chars[cid]
		if not c.active:
			continue
		var tp: Vector2i = c.tile_pos
		var px := (tp.x - corner.x) * scale
		var py := (tp.y - corner.y) * scale
		if px < 0 or py < 0 or px > MAP_PX or py > MAP_PX:
			continue

		var col: Color
		var dot_size: float
		if cid == player_idx:
			col      = C_PLAYER
			dot_size = 3.5
		elif cid >= 10001 and c.peaceful:
			col      = C_FOLK
			dot_size = 2.0
		elif cid >= 10001:
			# Server NPC instance IDs start at 10001
			col      = C_ENEMY
			dot_size = 2.0
		else:
			# Other players
			col      = C_ALLY
			dot_size = 2.5

		_dots_layer.draw_rect(
			Rect2(px - dot_size * 0.5, py - dot_size * 0.5, dot_size, dot_size),
			col
		)


	if _in_world:
		for l: Dictionary in Network.lands:
			var at := (Vector2(int(l["x"]), int(l["y"])) - corner) * scale
			if Rect2(8, 12, MAP_PX - 16, MAP_PX - 16).has_point(at):
				_banner(_dots_layer, at, l, false)
	# Where the quests lead, on the edge if it is further than the map shows.
	if _in_world:
		for m in _world.quest_marks():
			_diamond(_dots_layer, ((Vector2(m[1]) - corner) * scale).clamp(Vector2(6, 6), Vector2(MAP_PX - 6, MAP_PX - 6)), 5.0)


## A little flag in the holder's colour.
func _banner(on: Control, at: Vector2, l: Dictionary, named: bool) -> void:
	var col: Color = RealmUI.COLORS[int(l["color"]) if int(l["holder"]) > 0 else 12 if l["kind"] != "outpost" else 9]
	var big := 1.0 if l["kind"] == "outpost" else 1.4
	on.draw_line(at, at + Vector2(0, -13) * big, Color.BLACK, 3.0)
	on.draw_rect(Rect2(at + Vector2(0, -14) * big, Vector2(11, 8) * big), Color.BLACK)
	on.draw_rect(Rect2(at + Vector2(1, -13) * big, Vector2(9, 6) * big), col.lightened(0.12))
	if not named:
		return
	var hot: bool = l["by"] != ""
	var size := 11 if l["kind"] == "outpost" else 13
	var text: String = l["name"] + (" <%s>" % l["tag"] if l["tag"] != "" else "") + (" under siege" if hot and int(l["siege"]) < 0 else "")
	# A name that would lie across another goes above its banner.
	var wide := ThemeDB.fallback_font.get_string_size(text, HORIZONTAL_ALIGNMENT_LEFT, -1, size).x
	var lies := Rect2(at + Vector2(-wide * 0.5, 0), Vector2(wide, size))
	var up := 0.0
	if _named.any(func(o: Rect2) -> bool: return o.intersects(lies)):
		up = -31.0
		lies.position.y += up
	_named.append(lies)
	at.y += up
	on.draw_string_outline(ThemeDB.fallback_font, at + Vector2(-60, 12), text, HORIZONTAL_ALIGNMENT_CENTER, 120, size, 4, Color.BLACK)
	on.draw_string(ThemeDB.fallback_font, at + Vector2(-60, 12), text, HORIZONTAL_ALIGNMENT_CENTER, 120, size, Color(1, 0.5, 0.4) if hot else Color(0.95, 0.9, 0.78))


var _named: Array[Rect2] = []        # where names already lie on the map


func _diamond(on: Control, at: Vector2, r: float) -> void:
	for p: Array in [[r + 1.5, Color.BLACK], [r, Color(1.0, 0.78, 0.15)]]:
		var s: float = p[0]
		on.draw_colored_polygon(PackedVector2Array([at + Vector2(0, -s), at + Vector2(s, 0), at + Vector2(0, s), at + Vector2(-s, 0)]), p[1])


# ---------------------------------------------------------------------------
# Neighbor edge strips on minimap
# ---------------------------------------------------------------------------

func _draw_neighbor_strips() -> void:
	## Draw cached neighbor tile strips along the edges of the minimap.
	var neighbor_ids: Dictionary = _world._neighbor_ids
	var neighbor_tiles: Dictionary = _world._neighbor_tiles
	var scale := float(MAP_PX) / 100.0
	var strip_px := int(NEIGHBOR_STRIP * scale)

	for dir in ["north", "south", "west", "east"]:
		var nid: int = neighbor_ids.get(dir, 0)
		if nid <= 0:
			# No neighbor loaded — clear cache for this direction.
			_neighbor_strip_cache.erase(dir)
			continue

		# Rebuild strip texture if neighbor changed.
		var cached: Dictionary = _neighbor_strip_cache.get(dir, {})
		if cached.get("map_id", 0) != nid:
			var ntiles: Dictionary = neighbor_tiles.get(dir, {})
			var tex := _build_strip_tex(dir, ntiles)
			if tex != null:
				_neighbor_strip_cache[dir] = {"map_id": nid, "tex": tex}
			else:
				_neighbor_strip_cache.erase(dir)
				continue
			cached = _neighbor_strip_cache[dir]

		var tex: ImageTexture = cached.get("tex")
		if tex == null:
			continue

		# Position the strip along the correct edge.
		var rect: Rect2
		match dir:
			"north": rect = Rect2(0, -strip_px, MAP_PX, strip_px)
			"south": rect = Rect2(0, MAP_PX, MAP_PX, strip_px)
			"west":  rect = Rect2(-strip_px, 0, strip_px, MAP_PX)
			"east":  rect = Rect2(MAP_PX, 0, strip_px, MAP_PX)
		_dots_layer.draw_texture_rect(tex, rect, false)


func _build_strip_tex(dir: String, ntiles: Dictionary) -> ImageTexture:
	## Build a small image for the neighbor edge strip (with fade-out).
	var px_per_tile: int = MAP_IMG / 100
	var img_cache: Dictionary = {}
	var img: Image

	match dir:
		"north":
			# Bottom NEIGHBOR_STRIP rows of the north neighbor (tiles 101-STRIP..100)
			img = Image.create(MAP_IMG, NEIGHBOR_STRIP * px_per_tile, false, Image.FORMAT_RGBA8)
			for row in NEIGHBOR_STRIP:
				var ty := 100 - NEIGHBOR_STRIP + 1 + row  # map tiles near south edge
				var fade := float(row + 1) / float(NEIGHBOR_STRIP)  # 0→1 top to bottom
				for x in range(1, 101):
					var col := _tile_color(ntiles, x, ty, img_cache)
					col.a = fade
					var bx := (x - 1) * px_per_tile
					var by := row * px_per_tile
					for dy in px_per_tile:
						for dx in px_per_tile:
							img.set_pixel(bx + dx, by + dy, col)
		"south":
			# Top NEIGHBOR_STRIP rows of the south neighbor (tiles 1..STRIP)
			img = Image.create(MAP_IMG, NEIGHBOR_STRIP * px_per_tile, false, Image.FORMAT_RGBA8)
			for row in NEIGHBOR_STRIP:
				var ty := 1 + row
				var fade := 1.0 - float(row) / float(NEIGHBOR_STRIP)  # 1→0 top to bottom
				for x in range(1, 101):
					var col := _tile_color(ntiles, x, ty, img_cache)
					col.a = fade
					var bx := (x - 1) * px_per_tile
					var by := row * px_per_tile
					for dy in px_per_tile:
						for dx in px_per_tile:
							img.set_pixel(bx + dx, by + dy, col)
		"west":
			# Right NEIGHBOR_STRIP columns of the west neighbor (tiles 101-STRIP..100)
			img = Image.create(NEIGHBOR_STRIP * px_per_tile, MAP_IMG, false, Image.FORMAT_RGBA8)
			for col_idx in NEIGHBOR_STRIP:
				var tx := 100 - NEIGHBOR_STRIP + 1 + col_idx
				var fade := float(col_idx + 1) / float(NEIGHBOR_STRIP)
				for y in range(1, 101):
					var col := _tile_color(ntiles, tx, y, img_cache)
					col.a = fade
					var bx := col_idx * px_per_tile
					var by := (y - 1) * px_per_tile
					for dy in px_per_tile:
						for dx in px_per_tile:
							img.set_pixel(bx + dx, by + dy, col)
		"east":
			# Left NEIGHBOR_STRIP columns of the east neighbor (tiles 1..STRIP)
			img = Image.create(NEIGHBOR_STRIP * px_per_tile, MAP_IMG, false, Image.FORMAT_RGBA8)
			for col_idx in NEIGHBOR_STRIP:
				var tx := 1 + col_idx
				var fade := 1.0 - float(col_idx) / float(NEIGHBOR_STRIP)
				for y in range(1, 101):
					var col := _tile_color(ntiles, tx, y, img_cache)
					col.a = fade
					var bx := col_idx * px_per_tile
					var by := (y - 1) * px_per_tile
					for dy in px_per_tile:
						for dx in px_per_tile:
							img.set_pixel(bx + dx, by + dy, col)
		_:
			return null

	return ImageTexture.create_from_image(img)


func _tile_color(tiles: Dictionary, x: int, y: int, img_cache: Dictionary) -> Color:
	## Sample the color of a single tile from a tile dictionary. Shared by minimap + strips.
	var tile: Dictionary = tiles.get("%d,%d" % [y, x], {})
	var blocked: bool = tile.get("blocked", 0) != 0
	var col: Color = C_BLOCK if blocked else C_OPEN

	if _world != null:
		var layers: Array = tile.get("layers", [])
		var grh1: int = layers[0] if layers.size() > 0 else 0
		var grh2: int = layers[1] if layers.size() > 1 else 0
		if grh1 > 0:
			var c1 := _sample_grh(grh1, img_cache)
			if c1.a > 0.05:
				col = Color(c1.r, c1.g, c1.b, 1.0)
		if grh2 > 0:
			var c2 := _sample_grh(grh2, img_cache)
			if c2.a > 0.5:
				col = col.lerp(Color(c2.r, c2.g, c2.b, 1.0), 0.45)

	if blocked:
		col = col.darkened(0.45)
	return col


# ---------------------------------------------------------------------------
# Collapse / expand
# ---------------------------------------------------------------------------

func _on_toggle() -> void:
	_expanded = not _expanded
	_map_rect.visible      = _expanded and not _in_world
	_dots_layer.visible    = _expanded
	_toggle_btn.text       = "−" if _expanded else "+"
	_panel.size            = Vector2(PANEL_W,
			PANEL_H_FULL if _expanded else HEADER_H)


# ---------------------------------------------------------------------------
# Helpers
# ---------------------------------------------------------------------------

func _make_box(bg: Color, border: Color, bw: int) -> StyleBoxFlat:
	var s := StyleBoxFlat.new()
	s.bg_color     = bg
	s.border_color = border
	s.set_border_width_all(bw)
	s.corner_radius_top_left     = 3
	s.corner_radius_top_right    = 3
	s.corner_radius_bottom_left  = 3
	s.corner_radius_bottom_right = 3
	return s


# ---------------------------------------------------------------------------
# Inner class — draws entity dots via _draw() override
# ---------------------------------------------------------------------------

class _MinimapDots extends Control:
	var _minimap: MinimapUI

	func _init(owner: MinimapUI) -> void:
		_minimap = owner

	func _draw() -> void:
		_minimap._draw_dots()
