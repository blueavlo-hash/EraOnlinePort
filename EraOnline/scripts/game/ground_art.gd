class_name GroundArt
extends RefCounted
## Large seamless ground pictures, sampled by position in the world so that the
## pattern does not repeat on every tile. Made by tools/art/make_ground.py.
##
## data/ground.json says which grh uses which ground:
##   plain: grh -> ground
##   edges: grh -> [lower ground, upper ground, liquid underneath (optional)]
## An edge's shape is a strip of four 32x32 cells: where the lower ground shows,
## where it lies in shade, where the upper ground shows, and a picture on top.

const DIR := "res://assets/graphics/ground/"
const TILE := 32
const SOLID_TILES := 16    # a solid ground is 16x16 tiles
const LIQUID_TILES := 8    # a liquid frame is 8x8 tiles, 16 frames in a 4x4 grid
const LIQUID_SPEED := 5   # ticks of 1/30 s
const LIQUIDS := ["water", "lava"]
const SHADE := Color(0.0, 0.0, 0.0, 0.32)

var _plain: Dictionary = {}
var _edges: Dictionary = {}
var _sheets: Dictionary = {}   # ground name -> Texture2D
var _solids: Dictionary = {}   # grh -> Texture2D or null


func _init() -> void:
	var d = JSON.parse_string(FileAccess.get_file_as_string("res://data/ground.json"))
	if d is Dictionary:
		for g in d["plain"]:
			_plain[int(g)] = d["plain"][g]
		for g in d["edges"]:
			_edges[int(g)] = d["edges"][g]


static func solid_rect(tx: int, ty: int) -> Rect2:
	return Rect2(posmod(tx, SOLID_TILES) * TILE, posmod(ty, SOLID_TILES) * TILE, TILE, TILE)


static func liquid_rect(tx: int, ty: int, step: int) -> Rect2:
	var f := step % 16
	@warning_ignore("integer_division")
	return Rect2((f % 4 * LIQUID_TILES + posmod(tx, LIQUID_TILES)) * TILE,
			(f / 4 * LIQUID_TILES + posmod(ty, LIQUID_TILES)) * TILE, TILE, TILE)


func has(grh: int) -> bool:
	return _plain.has(grh) or _edges.has(grh)


## The liquid to draw for this grh, or "".
func liquid(grh: int) -> String:
	var n: String = _plain.get(grh, "")
	if n in LIQUIDS:
		return n
	var e: Array = _edges.get(grh, [])
	return e[2] if e.size() > 2 else ""


func sheet(ground: String) -> Texture2D:
	if not _sheets.has(ground):
		_sheets[ground] = load(DIR + ground + ".png")
	return _sheets[ground]


## The solid part of this grh, or null if it has none or is not one of ours.
func solid(grh: int) -> Texture2D:
	if _solids.has(grh):
		return _solids[grh]
	var tex: Texture2D = null
	if _edges.has(grh):
		tex = _join(grh)
	elif _plain.has(grh) and not _plain[grh] in LIQUIDS:
		tex = sheet(_plain[grh])
	_solids[grh] = tex
	return tex


func _pixels(path: String) -> Image:
	var img: Image = (load(DIR + path + ".png") as Texture2D).get_image()
	if img.is_compressed():
		img.decompress()
	img.convert(Image.FORMAT_RGBA8)
	return img


## Put two grounds together along the shape of an edge tile.
func _join(grh: int) -> Texture2D:
	var e: Array = _edges[grh]
	var px := SOLID_TILES * TILE
	var all := Rect2i(0, 0, px, px)
	var cells := _pixels("edge%d" % grh)
	var masks: Array = []
	for k in 4:
		var m := Image.create(px, px, false, Image.FORMAT_RGBA8)
		for y in SOLID_TILES:
			for x in SOLID_TILES:
				m.blit_rect(cells, Rect2i(k * TILE, 0, TILE, TILE), Vector2i(x, y) * TILE)
		masks.append(m)
	var low := _pixels(e[0])
	var dark := low.duplicate() as Image
	var shade := Image.create(px, px, false, Image.FORMAT_RGBA8)
	shade.fill(SHADE)
	dark.blend_rect(shade, all, Vector2i.ZERO)
	var out := Image.create(px, px, false, Image.FORMAT_RGBA8)
	out.blit_rect_mask(low, masks[0], all, Vector2i.ZERO)
	out.blit_rect_mask(dark, masks[1], all, Vector2i.ZERO)
	out.blit_rect_mask(_pixels(e[1]), masks[2], all, Vector2i.ZERO)
	out.blend_rect(masks[3], all, Vector2i.ZERO)
	return ImageTexture.create_from_image(out)
