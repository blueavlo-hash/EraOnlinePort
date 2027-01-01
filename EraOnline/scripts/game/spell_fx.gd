class_name SpellFX
extends Node2D
## Everything magical you see: particles, lightning, runes on the ground.
##
## Light is drawn here, added onto the picture and above the darkness of night,
## so that spells glow. Smoke, scorch marks and rune circles are ordinary paint:
## the world draws them under people's feet with paint_ground(), and a child
## node draws what belongs above them.

## What each school of magic looks like: heart, body, edge, smoke.
const LOOK := {
	"fire": [Color(1.0, 0.95, 0.7), Color(1.0, 0.5, 0.12), Color(0.8, 0.12, 0.02), Color(0.12, 0.1, 0.1)],
	"frost": [Color(0.95, 1.0, 1.0), Color(0.45, 0.8, 1.0), Color(0.15, 0.35, 0.9), Color(0.75, 0.88, 1.0)],
	"storm": [Color(1.0, 1.0, 1.0), Color(0.6, 0.75, 1.0), Color(0.35, 0.3, 1.0), Color(0.3, 0.3, 0.4)],
	"arcane": [Color(1.0, 0.95, 1.0), Color(0.5, 0.55, 1.0), Color(0.45, 0.15, 0.95), Color(0.2, 0.15, 0.35)],
	"holy": [Color(1.0, 1.0, 0.9), Color(1.0, 0.85, 0.4), Color(0.4, 0.85, 0.35), Color(0.8, 0.8, 0.6)],
	"gold": [Color(1.0, 1.0, 0.85), Color(1.0, 0.8, 0.2), Color(0.85, 0.45, 0.05), Color(0.5, 0.4, 0.2)],
	"shadow": [Color(0.95, 0.75, 1.0), Color(0.65, 0.2, 0.95), Color(0.3, 0.03, 0.55), Color(0.1, 0.05, 0.15)],
	"death": [Color(0.9, 1.0, 0.85), Color(0.35, 0.95, 0.5), Color(0.05, 0.4, 0.25), Color(0.08, 0.14, 0.1)],
	"blood": [Color(1.0, 0.8, 0.7), Color(1.0, 0.18, 0.15), Color(0.5, 0.0, 0.05), Color(0.15, 0.04, 0.05)],
	"rift": [Color(0.9, 1.0, 1.0), Color(0.15, 0.95, 0.8), Color(0.05, 0.35, 0.65), Color(0.06, 0.16, 0.2)],
	"dream": [Color(1.0, 0.95, 1.0), Color(1.0, 0.5, 0.85), Color(0.5, 0.3, 1.0), Color(0.4, 0.3, 0.4)],
}
const SCHOOL := {1: "gold", 2: "holy", 3: "fire", 4: "gold", 5: "shadow", 6: "storm", 7: "holy", 8: "dream", 9: "dream",
	10: "dream", 11: "rift", 12: "holy", 13: "death", 14: "death", 15: "blood", 16: "fire", 17: "arcane", 18: "fire",
	19: "shadow", 20: "shadow", 21: "storm", 22: "frost", 23: "arcane", 24: "arcane", 25: "rift"}
const MOST := 900                    # particles at one time


class Bit:
	var at: Vector2
	var go: Vector2
	var pull := Vector2.ZERO         # falls or rises
	var drag := 0.0
	var age := 0.0
	var life := 1.0
	var size := Vector2(6, 0)        # when new, when old
	var tint: Color
	var fade: Color
	var tex: Texture2D
	var turn := 0.0
	var spin := 0.0
	var stretch := 0.0               # drawn out along its path
	var home := Callable()           # flies to what this returns


var place := Callable()              # id -> where they stand, in pixels
var _light: Array[Bit] = []
var _paint: Array[Bit] = []
var _acts: Array[Dictionary] = []    # effects under way: {t, dur, run, draw, ground}
var _over := Node2D.new()
var _glow: Texture2D
var _star: Texture2D
var _puff: Texture2D
var _shard: Texture2D


func _init() -> void:
	var m := CanvasItemMaterial.new()
	m.blend_mode = CanvasItemMaterial.BLEND_MODE_ADD
	material = m
	_over.draw.connect(_draw_over)
	_glow = _make(64, func(p: Vector2) -> float: return pow(maxf(0.0, 1.0 - p.length()), 2.2))
	_star = _make(32, func(p: Vector2) -> float:
		return clampf(0.045 / (absf(p.x * p.y) * 9.0 + 0.045) * pow(maxf(0.0, 1.0 - p.length()), 1.3), 0.0, 1.0))
	_shard = _make(32, func(p: Vector2) -> float:
		var d := absf(p.y) * 3.2 + absf(p.x)
		return 0.0 if d > 1.0 else 0.55 + 0.45 * (1.0 if p.y < 0.0 else 0.2))
	var n := FastNoiseLite.new()
	n.frequency = 0.06
	_puff = _make(64, func(p: Vector2) -> float:
		return clampf((1.0 - p.length()) * 1.6 + n.get_noise_2d(p.x * 32.0, p.y * 32.0) * 0.9 - 0.25, 0.0, 1.0))


## The node for smoke and arrows; the world keeps it above its people.
func overlay() -> Node2D:
	return _over


func _make(n: int, f: Callable) -> Texture2D:
	var im := Image.create(n, n, false, Image.FORMAT_RGBA8)
	for y in n:
		for x in n:
			im.set_pixel(x, y, Color(1, 1, 1, f.call((Vector2(x, y) + Vector2(0.5, 0.5)) / n * 2.0 - Vector2.ONE)))
	return ImageTexture.create_from_image(im)


static func look(spell: int) -> Array:
	return LOOK[SCHOOL.get(spell, "arcane")]


func clear() -> void:
	_light.clear()
	_paint.clear()
	_acts.clear()
	queue_redraw()
	_over.queue_redraw()


func busy() -> bool:
	return not (_light.is_empty() and _paint.is_empty() and _acts.is_empty())


func _process(dt: float) -> void:
	if not busy():
		return
	for a in _acts.duplicate():
		a["t"] += dt
		if a["t"] >= 0.0 and a.has("run"):
			(a["run"] as Callable).call(a["t"] / a["dur"], dt)
	_acts = _acts.filter(func(a: Dictionary) -> bool: return a["t"] < a["dur"])
	_step(_light, dt)
	_step(_paint, dt)
	queue_redraw()
	_over.queue_redraw()


func _step(bits: Array[Bit], dt: float) -> void:
	var kept := 0
	for b in bits:
		b.age += dt
		if b.age >= b.life:
			continue
		if b.home.is_valid():
			var f := b.age / b.life
			b.go = b.go.lerp(((b.home.call() as Vector2) - b.at) / maxf(b.life - b.age, 0.04), f * f)
		b.go = (b.go + b.pull * dt) * exp(-b.drag * dt)
		b.at += b.go * dt
		b.turn += b.spin * dt
		bits[kept] = b
		kept += 1
	bits.resize(kept)


func _bit(tex: Texture2D, at: Vector2, go: Vector2, life: float, size: Vector2, tint: Color, fade: Color, paint := false) -> Bit:
	var b := Bit.new()
	b.tex = tex
	b.at = at
	b.go = go
	b.life = life
	b.size = size
	b.tint = tint
	b.fade = fade
	var to := _paint if paint else _light
	if to.size() < MOST:
		to.append(b)
	return b


## An effect that lasts: run(how far along 0..1, dt) each frame, draw(how far) in light,
## ground(how far, canvas) as paint under people's feet.
func _act(dur: float, run := Callable(), draw_it := Callable(), ground := Callable(), wait := 0.0) -> void:
	var a := {"t": -wait, "dur": dur}
	if run.is_valid(): a["run"] = run
	if draw_it.is_valid(): a["draw"] = draw_it
	if ground.is_valid(): a["ground"] = ground
	_acts.append(a)


static func _way(a: float, n: float) -> Vector2:
	return Vector2(cos(a), sin(a)) * n


## Flat on the ground, a circle looks like this.
static func _flat(a: float, n: float) -> Vector2:
	return Vector2(cos(a), sin(a) * 0.62) * n


static func _with(c: Color, a: float) -> Color:
	return Color(c.r, c.g, c.b, a)


# --- drawing ---------------------------------------------------------------

func _put(on: CanvasItem, tex: Texture2D, at: Vector2, size: Vector2, col: Color, turn := 0.0) -> void:
	on.draw_set_transform(at, turn)
	on.draw_texture_rect(tex, Rect2(-size, size * 2.0), false, col)


func _put_bits(on: CanvasItem, bits: Array[Bit]) -> void:
	for b in bits:
		var f := b.age / b.life
		var s := lerpf(b.size.x, b.size.y, f)
		var c := b.tint.lerp(b.fade, f)
		c.a *= minf(1.0, (1.0 - f) * 2.0) * minf(1.0, b.age * 20.0)
		var size := Vector2(s, s)
		var turn := b.turn
		if b.stretch > 0.0:
			turn = b.go.angle()
			size.x += b.go.length() * b.stretch
		_put(on, b.tex, b.at, size, c, turn)
	on.draw_set_transform(Vector2.ZERO)


func _draw() -> void:
	for a in _acts:
		if a["t"] >= 0.0 and a.has("draw"):
			(a["draw"] as Callable).call(a["t"] / a["dur"])
			draw_set_transform(Vector2.ZERO)
	_put_bits(self, _light)


func _draw_over() -> void:
	_put_bits(_over, _paint)
	for a in _acts:
		if a["t"] >= 0.0 and a.has("over"):
			(a["over"] as Callable).call(a["t"] / a["dur"])
	_over.draw_set_transform(Vector2.ZERO)


## Called by the world between its floor and its people.
func paint_ground(on: CanvasItem) -> void:
	for a in _acts:
		if a["t"] >= 0.0 and a.has("ground"):
			(a["ground"] as Callable).call(a["t"] / a["dur"], on)
	on.draw_set_transform(Vector2.ZERO)


## A light on everything around.
func _flash(at: Vector2, size: float, col: Color) -> void:
	_put(self, _glow, at, Vector2(size, size * 0.8), col)


## A circle of runes lying on the ground.
func rune(on: CanvasItem, at: Vector2, r: float, col: Color, turn: float, points := 5) -> void:
	on.draw_set_transform(at, 0.0, Vector2(1.0, 0.62))
	on.draw_circle(Vector2.ZERO, r, _with(col, col.a * 0.13))
	on.draw_arc(Vector2.ZERO, r, 0, TAU, 56, col, 2.0, true)
	on.draw_arc(Vector2.ZERO, r * 0.8, 0, TAU, 48, _with(col, col.a * 0.75), 1.0, true)
	for i in points:
		on.draw_line(_way(turn + TAU * i / points, r * 0.8), _way(turn + TAU * (i + points / 2) / points, r * 0.8), _with(col, col.a * 0.8), 1.2, true)
	var marks := maxi(8, int(r / 5.0))
	for i in marks:
		var a := -turn * 0.7 + TAU * i / marks
		var side := _way(a + PI / 2, 2.4)
		var mid := _way(a, r * 0.9)
		var tall := _way(a, r * 0.055)
		on.draw_line(mid - tall, mid + tall, col, 1.2)
		if i % 3 != 0: on.draw_line(mid + tall, mid + side, col, 1.2)
		if i % 2 == 0: on.draw_line(mid - tall, mid - side, col, 1.2)
	on.draw_set_transform(Vector2.ZERO)


## A forked line of lightning. The same seed gives the same line.
func _lightning(a: Vector2, b: Vector2, col: Color, heart: Color, alpha: float, seed_: int, wide := 1.0, forks := 2) -> void:
	var rng := RandomNumberGenerator.new()
	rng.seed = seed_
	var pts := PackedVector2Array([a, b])
	var sway := minf(a.distance_to(b) * 0.2, 34.0)
	while pts.size() < 33 and sway > 0.8:
		var finer := PackedVector2Array()
		for i in pts.size() - 1:
			finer.append(pts[i])
			finer.append((pts[i] + pts[i + 1]) * 0.5 + (pts[i + 1] - pts[i]).orthogonal().normalized() * rng.randf_range(-sway, sway))
		finer.append(pts[-1])
		pts = finer
		sway *= 0.5
	draw_polyline(pts, _with(col, alpha * 0.25), 15.0 * wide)
	draw_polyline(pts, _with(col, alpha * 0.55), 7.0 * wide)
	draw_polyline(pts, _with(heart, alpha), 2.6 * wide)
	for k in forks:
		var i := rng.randi_range(1, maxi(1, pts.size() - 3))
		_lightning(pts[i], pts[i] + (b - a).normalized().rotated(rng.randf_range(-1.0, 1.0)) * rng.randf_range(14.0, 42.0), col, heart, alpha * 0.6, rng.randi(), wide * 0.55, 0)


# --- pieces ----------------------------------------------------------------

func _sparks(at: Vector2, n: int, speed: float, k: Array, life := 0.5, fall := 160.0) -> void:
	for i in n:
		var b := _bit(_glow, at, _way(randf() * TAU, speed * randf_range(0.3, 1.0)), life * randf_range(0.5, 1.0), Vector2(3.0, 0.8), k[0], k[1])
		b.pull = Vector2(0, fall)
		b.drag = 2.0
		b.stretch = 0.045


func _flames(at: Vector2, n: int, spread: float, k: Array, size := 13.0) -> void:
	for i in n:
		var b := _bit(_puff, at + _flat(randf() * TAU, spread * sqrt(randf())), Vector2(randf_range(-9, 9), randf_range(-60, -22)), randf_range(0.35, 0.75), Vector2(size, size * 0.3), k[1], k[2])
		b.turn = randf() * TAU
		b.spin = randf_range(-3, 3)


func _smoke(at: Vector2, n: int, spread: float, k: Array, strength := 0.4, size := 11.0) -> void:
	for i in n:
		var b := _bit(_puff, at + _flat(randf() * TAU, spread * sqrt(randf())), Vector2(randf_range(-14, 14), randf_range(-44, -14)), randf_range(0.9, 1.9), Vector2(size, size * 2.5), _with(k[3], strength), _with(k[3], 0.0), true)
		b.turn = randf() * TAU
		b.spin = randf_range(-1, 1)
		b.drag = 0.7


func _stars(at: Vector2, n: int, k: Array, wide := 20.0, rise := 42.0, life := 1.0) -> void:
	for i in n:
		var b := _bit(_star, at + Vector2(randf_range(-wide, wide), randf_range(-30, 14)), Vector2(randf_range(-6, 6), -rise * randf_range(0.4, 1.0)), life * randf_range(0.5, 1.0), Vector2(randf_range(4, 9), 1), k[0], k[1])
		b.spin = randf_range(-2, 2)


func _ring(at: Vector2, r: float, col: Color, dur: float, wide := 5.0) -> void:
	_act(dur, Callable(), func(f: float) -> void:
		var out := 1.0 - pow(1.0 - f, 2.5)
		draw_set_transform(at, 0.0, Vector2(1.0, 0.72))
		draw_arc(Vector2.ZERO, maxf(1.0, r * out), 0, TAU, 72, _with(col, (1.0 - f) * 0.8), wide * (1.0 - f) + 1.0, true)
		draw_arc(Vector2.ZERO, maxf(1.0, r * out * 0.93), 0, TAU, 72, _with(col, (1.0 - f) * 0.25), wide * 3.0 * (1.0 - f) + 1.0, true))


func _stain(at: Vector2, r: float, col: Color, dur: float) -> void:
	var bits := []
	for i in 9:
		bits.append([_flat(randf() * TAU, r * 0.5 * sqrt(randf())), r * randf_range(0.35, 0.6)])
	_act(dur, Callable(), Callable(), func(f: float, on: CanvasItem) -> void:
		for b in bits:
			_put(on, _puff, at + b[0], Vector2(b[1], b[1] * 0.7), _with(col, col.a * minf(1.0, (1.0 - f) * 1.6))))


# --- spells ----------------------------------------------------------------

## The caster gathers it: a ring of runes at their feet and sparks drawn in.
func gather(id: int, spell: int) -> void:
	var k := look(spell)
	var at: Vector2 = place.call(id)
	_act(0.55, func(f: float, _dt: float) -> void:
		if f < 0.5:
			var hand: Vector2 = place.call(id) + Vector2(0, -14)
			var b := _bit(_glow, hand + _way(randf() * TAU, randf_range(20, 34)), Vector2.ZERO, 0.25, Vector2(3.5, 1.5), k[0], k[1])
			b.home = func() -> Vector2: return place.call(id) + Vector2(0, -14),
	func(f: float) -> void:
		_flash(place.call(id) + Vector2(0, -12), 46.0, _with(k[1], sin(f * PI) * 0.6)),
	func(f: float, on: CanvasItem) -> void:
		rune(on, at + Vector2(0, 12), 24.0 * minf(1.0, 0.5 + f * 2.5), _with(k[1].lightened(0.25), sin(f * PI) * 0.95), f * 2.0))


## How long a bolt is in the air.
static func flight(a: Vector2, b: Vector2) -> float:
	return clampf(a.distance_to(b) / 620.0, 0.12, 0.5)


func bolt(from: Vector2, to: Vector2, spell: int) -> void:
	var school: String = SCHOOL.get(spell, "arcane")
	var k := look(spell)
	var a := from + Vector2(0, -14)
	var b := to + Vector2(0, -8)
	if school == "storm":
		strike([a, b], k)
		return
	var side := (b - a).orthogonal().normalized()
	var last := [a]
	var where := func(f: float) -> Vector2:
		var p := a.lerp(b, f)
		if school == "death": p += side * sin(f * TAU * 1.5) * 11.0 * (1.0 - f)
		return p
	_act(flight(from, to), func(f: float, _dt: float) -> void:
		var p: Vector2 = where.call(minf(f, 1.0))
		var steps := maxi(1, int((last[0] as Vector2).distance_to(p) / 5.0))
		for i in steps:
			var q: Vector2 = (last[0] as Vector2).lerp(p, float(i) / steps)
			match school:
				"fire":
					var s := _bit(_puff, q + _way(randf() * TAU, 3), _way(randf() * TAU, 14) + Vector2(0, -14), randf_range(0.2, 0.45), Vector2(9, 2), k[1], k[2])
					s.turn = randf() * TAU
					if randf() < 0.3: _smoke(q, 1, 3, k, 0.25, 6.0)
				"arcane":
					var turn := q.distance_to(a) * 0.14
					for s2 in [1.0, -1.0]:
						_bit(_glow, q + side * sin(turn) * 8.0 * s2, Vector2.ZERO, 0.34, Vector2(4.5, 1), k[1], k[2])
				_:
					_bit(_puff if school == "death" else _glow, q, _way(randf() * TAU, 12), randf_range(0.25, 0.5), Vector2(8, 3), k[1], k[2])
			if randf() < 0.25: _bit(_star, q + _way(randf() * TAU, 5), _way(randf() * TAU, 24), 0.4, Vector2(6, 1), k[0], k[1])
		last[0] = p,
	func(f: float) -> void:
		var p: Vector2 = where.call(f)
		var t := (b - a).angle()
		_flash(p, 70.0, _with(k[1], 0.45))
		_put(self, _glow, p, Vector2(24, 13), _with(k[1], 1.0), t)
		_put(self, _glow, p, Vector2(13, 7), k[0], t))


## Something lands. big is 1 for an ordinary hit.
func impact(at: Vector2, spell: int, big := 1.0, wait := 0.0) -> void:
	var k := look(spell)
	var p := at + Vector2(0, -8)
	var done := [false]
	_act(0.28, func(_f: float, _dt: float) -> void:
		if done[0]: return
		done[0] = true
		_sparks(p, int(14 * big), 170.0 * sqrt(big), k)
		match SCHOOL.get(spell, "arcane"):
			"fire":
				_flames(p, int(9 * big), 9, k, 11.0)
				_smoke(p, 3, 6, k, 0.3)
			"frost":
				for i in 7:
					var b := _bit(_shard, p, _way(randf() * TAU, randf_range(50, 130)), 0.5, Vector2(8, 3), k[0], k[1])
					b.drag = 3.0
					b.turn = b.go.angle()
			"holy", "gold", "dream": _stars(p, 7, k)
			_: _smoke(p, 3, 7, k, 0.35)
		_ring(p, 26.0 * big, k[1], 0.3, 3.0),
	func(f: float) -> void:
		_flash(p, 54.0 * big, _with(k[1], (1.0 - f) * 0.9))
		_put(self, _star, p, Vector2.ONE * 34.0 * big * (0.6 + f), _with(k[0], 1.0 - f), 0.4), Callable(), wait)


## Lightning through each of the points in turn.
func strike(points: Array, k: Array) -> void:
	for i in points.size() - 1:
		var a: Vector2 = points[i]
		var b: Vector2 = points[i + 1]
		var lit := [false]
		_act(0.5, func(_f: float, _dt: float) -> void:
			if lit[0]: return
			lit[0] = true
			_sparks(b, 16, 210.0, k, 0.45)
			_stain(b + Vector2(0, 18), 15.0, Color(0.05, 0.05, 0.08, 0.45), 2.5),
		func(f: float) -> void:
			var flicker := (1.0 - f * f) * (1.0 if int(f * 12.0) % 3 != 2 else 0.5)
			_lightning(a, b, k[1], k[0], flicker, hash(a) + int(f * 9.0) * 31, 1.0 + (1.0 - f) * 0.5)
			_flash(b, 64.0, _with(k[1], flicker * 0.7))
			_flash(a, 40.0, _with(k[1], flicker * 0.4)), Callable(), i * 0.07)


## Fire over an area. Hellfire also rains down.
func burst(at: Vector2, r: float, spell: int) -> void:
	var k := look(spell)
	var rain := spell == 16
	var blow := func(p: Vector2, size: float) -> void:
		_ring(p, size, k[1], 0.5, 7.0)
		_sparks(p, 26, 260.0, k, 0.8)
		_flames(p, 30, size * 0.4, k, 17.0)
		_smoke(p, 9, size * 0.5, k, 0.45, 14.0)
		_stain(p, size * 0.8, Color(0.06, 0.03, 0.02, 0.6), 5.0)
		for i in 22:
			var b := _bit(_puff, p, _flat(TAU * i / 22.0, size * 2.6), 0.5, Vector2(12, 20), k[1], k[2])
			b.drag = 3.0
			b.turn = randf() * TAU
		_act(0.35, Callable(), func(f: float) -> void:
			_flash(p, size * 2.2, _with(k[1], (1.0 - f) * (0.35 if rain else 0.8)))
			_flash(p, size * 0.9, _with(k[0], (1.0 - f) * (0.4 if rain else 0.9))))
	if not rain:
		blow.call(at, r)
	else:
		for i in 6:
			var land := at + (Vector2.ZERO if i == 0 else _flat(TAU * i / 5.0 + 0.4, r * 0.62))
			var high := land + Vector2(70, -230)
			var hit := [false]
			_act(0.3, func(f: float, _dt: float) -> void:
				var p := high.lerp(land, f * f)
				for j in 3:
					var b := _bit(_puff, p + _way(randf() * TAU, 4), Vector2(0, -20), randf_range(0.2, 0.4), Vector2(11, 3), k[1], k[2])
					b.turn = randf() * TAU
				if f >= 0.9 and not hit[0]:
					hit[0] = true
					blow.call(land, r * 0.5),
			func(f: float) -> void:
				var p := high.lerp(land, f * f)
				_flash(p, 50.0, _with(k[1], 0.6))
				_put(self, _glow, p, Vector2(30, 12), k[0], (land - high).angle()),
			func(f: float, on: CanvasItem) -> void:
				_put(on, _glow, land, Vector2(26, 15) * f, Color(0, 0, 0, 0.5 * f)), i * 0.09)
	_act(1.5, func(f: float, dt: float) -> void:
		if randf() < dt * 34.0 * (1.0 - f): _flames(at, 1, r * 0.7, k, 10.0)
		if randf() < dt * 40.0 * (1.0 - f):
			var b := _bit(_glow, at + _flat(randf() * TAU, r * 0.8 * sqrt(randf())), Vector2(randf_range(-10, 10), randf_range(-70, -30)), 1.1, Vector2(2.2, 0.8), k[0], k[2])
			b.pull = Vector2(randf_range(-20, 20), -10),
	func(f: float) -> void:
		_flash(at, r * 1.5, _with(k[2], (1.0 - f) * 0.45)), Callable(), 0.1)


## Ice leaps up in a ring around the caster.
func nova(at: Vector2, r: float, spell: int) -> void:
	var k := look(spell)
	var spikes := []
	for ring in 3:
		var n := 7 + ring * 6
		for i in n:
			spikes.append([at + _flat(TAU * i / n + ring * 0.3 + randf() * 0.2, r * (0.34 + ring * 0.3)), randf_range(14, 24) + ring * 4.0, randf_range(-0.3, 0.3), 0.04 + ring * 0.07])
	spikes.sort_custom(func(a: Array, b: Array) -> bool: return a[0].y < b[0].y)
	_ring(at, r * 1.05, k[1], 0.6, 8.0)
	_sparks(at, 20, 240.0, k, 0.6, 0.0)
	_stain(at, r * 1.1, Color(0.8, 0.93, 1.0, 0.5), 4.0)
	for i in 34:
		var b := _bit(_puff, at, _flat(TAU * i / 34.0, r * 2.4), 0.8, Vector2(8, 20), _with(k[1], 0.5), _with(k[2], 0.0))
		b.drag = 2.6
	for i in 26:
		var b := _bit(_star, at + _flat(randf() * TAU, r * sqrt(randf())), Vector2(randf_range(-12, 12), randf_range(-36, -8)), randf_range(0.7, 1.6), Vector2(5, 1.5), k[0], k[1])
		b.pull = Vector2(0, 26)
	_acts.append({"t": 0.0, "dur": 1.5,
		"draw": func(f: float) -> void: _flash(at, r * 1.8, _with(k[1], maxf(0.0, 1.0 - f * 3.0) * 0.8)),
		"over": func(f: float) -> void:
			var t := f * 1.5
			for s in spikes:
				var up := clampf((t - s[3]) / 0.09, 0.0, 1.0) * clampf((1.5 - t) / 0.35, 0.0, 1.0)
				if up <= 0.0: continue
				var foot: Vector2 = s[0]
				var tip: Vector2 = foot + Vector2(s[2] * s[1], -s[1]) * up
				var w: float = s[1] * 0.24
				var fade := clampf((1.5 - t) / 0.5, 0.0, 1.0)
				_over.draw_colored_polygon(PackedVector2Array([foot + Vector2(-w, 0), tip, foot + Vector2(w * 0.2, w * 0.5)]), Color(0.86, 0.97, 1.0, 0.92 * fade))
				_over.draw_colored_polygon(PackedVector2Array([foot + Vector2(w * 0.2, w * 0.5), tip, foot + Vector2(w, 0)]), Color(0.36, 0.66, 0.95, 0.9 * fade))
				_over.draw_line(foot + Vector2(w * 0.2, w * 0.5), tip, Color(1, 1, 1, 0.9 * fade), 1.0)})


## Bands of shadow that close around somebody and hold them.
func bind(id: int, spell: int) -> void:
	var k := look(spell)
	_act(1.5, func(f: float, dt: float) -> void:
		var p: Vector2 = place.call(id)
		if randf() < dt * 26.0 * (1.0 - f): _bit(_puff, p + _flat(randf() * TAU, 18) + Vector2(0, 12), Vector2(0, -34), 0.7, Vector2(8, 3), k[1], k[2]),
	func(f: float) -> void:
		var p: Vector2 = place.call(id)
		var shut := clampf(f * 5.0, 0.0, 1.0)
		var a := minf(1.0, (1.0 - f) * 3.0)
		_flash(p + Vector2(0, -8), 46.0, _with(k[1], a * 0.45))
		for band in 3:
			var c := p + Vector2(0, 10 - band * 15)
			var tilt := [0.25, -0.3, 0.2][band] as float
			var r := lerpf(44.0, 19.0, shut)
			for i in 14:
				var w := f * (9.0 if band % 2 == 0 else -9.0) + TAU * i / 14.0
				var q := c + Vector2(cos(w) * r, sin(w) * r * 0.36).rotated(tilt)
				var near := 0.55 + 0.45 * sin(w)
				_put(self, _shard, q, Vector2(6.5, 4.5), _with(k[1].lerp(k[0], near * 0.6), a * near), Vector2(-sin(w) * r, cos(w) * r * 0.36).rotated(tilt).angle())
				_put(self, _glow, q, Vector2(7, 7), _with(k[1], a * near * 0.5)),
	func(f: float, on: CanvasItem) -> void:
		rune(on, place.call(id) + Vector2(0, 13), 27.0, _with(k[1], minf(1.0, (1.0 - f) * 3.0) * 0.9), -f * 3.0, 7))


## Warm light from above.
func heal(id: int, spell: int) -> void:
	var k := look(spell)
	_act(1.25, func(f: float, dt: float) -> void:
		var p: Vector2 = place.call(id)
		if f < 0.75 and randf() < dt * 42.0: _stars(p + Vector2(0, 8), 1, k, 17.0, 62.0)
		if f < 0.75 and randf() < dt * 30.0:
			_bit(_glow, p + _flat(randf() * TAU, 20) + Vector2(0, 12), Vector2(0, randf_range(-80, -40)), 0.8, Vector2(4, 1), k[1], k[2]),
	func(f: float) -> void:
		var p: Vector2 = place.call(id)
		var a := sin(minf(f * 1.25, 1.0) * PI)
		for i in 5:
			var x := sin(f * 3.0 + i * 1.9) * 13.0
			_put(self, _glow, p + Vector2(x, -46), Vector2(7 + i % 3 * 4, 92), _with(k[1], a * 0.3))
		_flash(p, 52.0, _with(k[1], a * 0.55)),
	func(f: float, on: CanvasItem) -> void:
		rune(on, place.call(id) + Vector2(0, 13), 25.0 * minf(1.0, f * 5.0), _with(k[1].lightened(0.2), sin(f * PI)), f * 2.0, 6))


## Life or mana pulled out of one and into another.
func drain(from: int, to: int, spell: int) -> void:
	var k := look(spell)
	_act(0.75, func(_f: float, dt: float) -> void:
		var n := int(dt * 90.0) + (1 if randf() < fmod(dt * 90.0, 1.0) else 0)
		for i in n:
			var b := _bit(_glow, place.call(from) + Vector2(0, -8) + _way(randf() * TAU, 9), _way(randf() * TAU, randf_range(60, 190)), randf_range(0.4, 0.65), Vector2(7, 3), k[0], k[1])
			b.stretch = 0.03
			b.home = func() -> Vector2: return place.call(to) + Vector2(0, -12),
	func(f: float) -> void:
		var a := sin(f * PI)
		_flash(place.call(from) + Vector2(0, -8), 46.0, _with(k[2], a * 0.8))
		_flash(place.call(to) + Vector2(0, -12), 34.0 + 20.0 * f, _with(k[1], a * 0.6)))


## A wall of force.
func push(from: Vector2, at: Vector2, spell: int) -> void:
	var k := look(spell)
	var way := (at - from).normalized() if from != at else Vector2.RIGHT
	for i in 18:
		var b := _bit(_puff, at + Vector2(0, 14), way.rotated(randf_range(-0.7, 0.7)) * randf_range(60, 230), randf_range(0.4, 0.8), Vector2(7, 15), Color(0.72, 0.66, 0.55, 0.45), Color(0.72, 0.66, 0.55, 0.0), true)
		b.drag = 3.5
	_sparks(at, 16, 190.0, k, 0.4, 0.0)
	_act(0.45, Callable(), func(f: float) -> void:
		for i in 3:
			var g := clampf(f * 1.5 - i * 0.17, 0.0, 1.0)
			if g > 0.0:
				draw_arc(from + way * (20.0 + 110.0 * g), 20.0 + 46.0 * g, way.angle() - 0.9, way.angle() + 0.9, 26, _with(k[1], (1.0 - g) * 0.85), 8.0 * (1.0 - g) + 1.0, true)
		_flash(at, 60.0, _with(k[1], (1.0 - f) * 0.5)))


## Blessings and illusions: a shower of stars that circles them.
func shimmer(id: int, spell: int) -> void:
	var k := look(spell)
	_act(1.15, func(f: float, _dt: float) -> void:
		var p: Vector2 = place.call(id)
		for s in [0.0, PI]:
			var w: float = f * TAU * 2.0 + s
			_bit(_star, p + Vector2(cos(w) * 22.0, 14.0 - f * 62.0 + sin(w) * 8.0), Vector2(randf_range(-8, 8), 12), randf_range(0.35, 0.8), Vector2(7, 1), k[0], k[1]),
	func(f: float) -> void:
		_flash(place.call(id) + Vector2(0, -10), 44.0, _with(k[1], sin(f * PI) * 0.55)))


## Something comes through the ground.
func summon(at: Vector2, spell: int) -> void:
	var k := look(spell)
	_act(1.5, func(f: float, dt: float) -> void:
		if f < 0.7 and randf() < dt * 40.0: _smoke(at + Vector2(0, 8), 1, 22, k, 0.55, 9.0)
		if f < 0.7:
			var b := _bit(_glow, at + _flat(randf() * TAU, 32) + Vector2(0, 8), Vector2(0, randf_range(-90, -30)), 0.6, Vector2(3.5, 1), k[0], k[1])
			b.stretch = 0.05,
	func(f: float) -> void:
		var a := sin(f * PI)
		_put(self, _glow, at + Vector2(0, -36), Vector2(24, 86), _with(k[1], a * 0.6))
		_flash(at, 76.0, _with(k[2], a)),
	func(f: float, on: CanvasItem) -> void:
		_put(on, _glow, at + Vector2(0, 8), Vector2(40, 25), Color(0, 0, 0, sin(f * PI)))
		rune(on, at + Vector2(0, 8), 38.0 * minf(1.0, f * 4.0), _with(k[1].lightened(0.15), minf(1.0, (1.0 - f) * 3.0)), f * 5.0, 5))


## A tear in the air, turning.
func portal(at: Vector2, spell: int) -> void:
	var k := look(spell)
	var c := at + Vector2(0, -18)
	_acts.append({"t": 0.0, "dur": 1.9, "run": func(f: float, _dt: float) -> void:
			if f < 0.8:
				var w := randf() * TAU
				var b := _bit(_glow, c + Vector2(cos(w) * 46.0, sin(w) * 60.0), _way(w + PI * 0.6, 90), 0.5, Vector2(3.5, 1), k[0], k[1])
				b.stretch = 0.04
				b.home = func() -> Vector2: return c,
		"over": func(f: float) -> void:
			var s := clampf(f * 6.0, 0.0, 1.0) * clampf((1.0 - f) * 5.0, 0.0, 1.0)
			_put(_over, _glow, c, Vector2(40, 60) * s, Color(0.0, 0.03, 0.08, 0.95)),
		"draw": func(f: float) -> void:
			var s := clampf(f * 6.0, 0.0, 1.0) * clampf((1.0 - f) * 5.0, 0.0, 1.0)
			_flash(c, 110.0 * s + 1.0, _with(k[1], 0.45 * s))
			for arm in 5:
				var pts := PackedVector2Array()
				for i in 22:
					var g := i / 21.0
					var w := f * 15.0 + TAU * arm / 5.0 - g * 3.4
					pts.append(c + Vector2(cos(w) * 25.0, sin(w) * 42.0) * g * s)
				draw_polyline(pts, _with(k[1], 0.3 * s), 6.0)
				draw_polyline(pts, _with(k[0], 0.55 * s), 1.6)
			for i in 30:
				var w := TAU * i / 30.0 - f * 9.0
				_put(self, _glow, c + Vector2(cos(w) * 26.0, sin(w) * 44.0) * s, Vector2(9, 9) * (0.7 + 0.3 * sin(w * 3.0 + f * 20.0)), _with(k[1], 0.8 * s)),
		"ground": func(f: float, on: CanvasItem) -> void:
			rune(on, at + Vector2(0, 14), 34.0, _with(k[1], sin(f * PI) * 0.8), f * 4.0, 8)})


## Somebody gains a level.
func rise(id: int) -> void:
	heal(id, 1)
	shimmer(id, 1)
	_ring(place.call(id) + Vector2(0, 10), 70.0, LOOK["gold"][1], 0.7, 6.0)


## An arrow, or a crossbow's bolt.
func arrow(from: Vector2, to: Vector2, heavy: bool) -> void:
	var a := from + Vector2(0, -12)
	var b := to + Vector2(0, -8)
	var turn := (b - a).angle()
	var high := minf(a.distance_to(b) * 0.05, 10.0)
	_acts.append({"t": 0.0, "dur": clampf(a.distance_to(b) / 480.0, 0.12, 0.8), "over": func(f: float) -> void:
		_over.draw_set_transform(a.lerp(b, f) - Vector2(0, sin(f * PI) * high), turn)
		var n := 7.0 if heavy else 11.0
		_over.draw_line(Vector2(-n * 4.0, 0), Vector2(-n, 0), Color(1, 1, 1, 0.16), 2.0)
		_over.draw_line(Vector2(-n, 0), Vector2(n, 0), Color(0.22, 0.14, 0.08), 3.0)
		_over.draw_line(Vector2(-n, 0), Vector2(n, 0), Color(0.62, 0.44, 0.26), 1.4)
		_over.draw_colored_polygon(PackedVector2Array([Vector2(n + 5, 0), Vector2(n - 1, -2.6), Vector2(n - 1, 2.6)]), Color(0.82, 0.86, 0.92))
		for s in [-1, 1]:
			_over.draw_line(Vector2(-n + 1, 0), Vector2(-n - 3, 3 * s), Color(0.9, 0.9, 0.86), 1.5)})
