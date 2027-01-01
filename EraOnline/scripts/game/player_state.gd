extends Node
## Era Online - PlayerState Autoload
## Authoritative local view of the player's inventory, equipment and stats.
## Online: mirrors server state via Network signals.
## Offline/debug: standalone with seeded test items.

signal inventory_changed()
signal equipment_changed()
signal stats_changed()
signal skills_changed(slot: int, value: int)
signal vitals_changed()
signal spellbook_changed()
signal spell_cast_started(spell_id: int)
signal hotbar_changed()
signal unified_hotbar_changed()

const MAX_SLOTS := 20                # the bag
## Where things are worn, in the order of the slots that follow the bag (gear.go).
const PLACES := ["weapon", "shield", "helmet", "armor", "boots", "necklace"]
const INV_SLOTS := 26
const SKILL_COUNT := 30

var hunger: int = 80
var thirst: int = 80

## Slots 0..19 are the bag, 20..25 what is worn. Each is {} (empty) or:
##   {obj_index:int, amount:int, equipped:bool, enchant:int}
var inventory: Array = []

## Skills: 30 values (0-indexed), but exposed 1-indexed via get_skill/set_skill.
var skills:          Array[int] = []
var skill_xp:        Array[int] = []   # XP within current level, 0-indexed
var skill_xp_needed: Array[int] = []   # XP needed for next level, 0-indexed

## Spells the player has learned (array of spell IDs, 1-based)
var learned_spells: Array[int] = []
## Combat abilities the player has learned (array of ability IDs, 0-based). Starts with Basic Attack.
var learned_abilities: Array[int] = [0]
## Hotbar spell assignments: 5 slots, each is a spell_id or 0 (empty)
var hotbar_spells: Array[int] = [0, 0, 0, 0, 0]
## Unified action hotbar: 10 slots. Each is null (empty) or
## {type: "ability"|"spell"|"item", id: int}
var unified_hotbar: Array = []
## Active status effects: status_id → expiry time (Time.get_ticks_msec() ms)
var active_statuses: Dictionary = {}
## Spell cooldowns: spell_id → expiry time (Time.get_ticks_msec() ms)
var spell_cooldowns: Dictionary = {}

## Named equipment slots → obj_index (0 = nothing equipped)
var equipment: Dictionary = {
	"weapon": 0,
	"shield": 0,
	"helmet": 0,
	"armor":  0,
	"boots":  0,
	"necklace": 0,
}

## Live stats, as the server counts them.
var stats: Dictionary = {
	"level":    1,
	"hp":       100, "max_hp":   100,
	"mp":       50,  "max_mp":   50,
	"sta":      100, "max_sta":  100,
	"exp":      0,   "next_exp": 300,
	"gold":     500,
	"str":      10,  "agi": 10, "int_": 10, "cha": 10,
	"min_hit":  1,   "max_hit":  5,
	"def":      0,
	"night_sight": 0,
}


# ---------------------------------------------------------------------------
# Lifecycle
# ---------------------------------------------------------------------------

func _ready() -> void:
	inventory.resize(INV_SLOTS)
	for i in INV_SLOTS:
		inventory[i] = {}

	skills.resize(SKILL_COUNT)
	skills.fill(0)
	skill_xp.resize(SKILL_COUNT)
	skill_xp.fill(0)
	skill_xp_needed.resize(SKILL_COUNT)
	skill_xp_needed.fill(100)

	unified_hotbar.resize(10)
	for i in 10:
		unified_hotbar[i] = null

	# Hook Network signals for online mode (safe even if server is down)
	Network.on_inventory.connect(_on_net_inventory)
	Network.on_stats.connect(_on_net_stats)
	Network.on_health.connect(_on_net_health)
	Network.on_skills_received.connect(_on_net_skills)
	Network.on_skill_raise.connect(_on_net_skill_raise)
	Network.on_skill_xp.connect(_on_net_skill_xp)
	Network.on_vitals.connect(_on_net_vitals)
	Network.on_spellbook.connect(_on_net_spellbook)
	Network.on_spell_unlock.connect(_on_net_spell_unlock)
	Network.on_status_applied.connect(_on_net_status_applied)
	Network.on_status_removed.connect(_on_net_status_removed)
	Network.on_ability_list.connect(_on_net_ability_list)
	Network.on_ability_learned.connect(_on_net_ability_learned)
	Network.on_hotbar.connect(_on_net_hotbar)

	# Online: inventory/skills come from server via signals.
	# Offline: world_map calls seed_offline_debug() after the map loads.


# ---------------------------------------------------------------------------
# Unified Hotbar
# ---------------------------------------------------------------------------

func get_unified_hotbar_slot(idx: int) -> Variant:
	if idx < 0 or idx >= unified_hotbar.size():
		return null
	return unified_hotbar[idx]


func set_unified_hotbar_slot(idx: int, slot_type: String, slot_id: int) -> void:
	if idx < 0 or idx >= unified_hotbar.size():
		return
	unified_hotbar[idx] = {"type": slot_type, "id": slot_id}
	unified_hotbar_changed.emit()
	if Network.state == Network.State.CONNECTED:
		Network.send_hotbar(unified_hotbar)


func hotbar_name(entry: Variant) -> String:
	if not entry is Dictionary:
		return "empty"
	match entry["type"]:
		"item": return GameData.bare(GameData.item_name(entry["id"]))
		"spell": return GameData.get_spell(entry["id"]).get("name", "?")
	return GameData.get_ability(entry["id"]).get("name", "?")


func clear_unified_hotbar_slot(idx: int) -> void:
	if idx < 0 or idx >= unified_hotbar.size():
		return
	unified_hotbar[idx] = null
	unified_hotbar_changed.emit()
	if Network.state == Network.State.CONNECTED:
		Network.send_hotbar(unified_hotbar)


func _on_net_hotbar(slots: Array) -> void:
	## Restore hotbar received from server on world entry.
	for i in 10:
		unified_hotbar[i] = null
	for entry in slots:
		var idx: int = entry.get("slot", -1)
		if idx >= 0 and idx < 10:
			unified_hotbar[idx] = {"type": entry.get("type", "ability"), "id": entry.get("id", 0)}
	unified_hotbar_changed.emit()


# ---------------------------------------------------------------------------
# Skills
# ---------------------------------------------------------------------------

## Return skill value for a 1-based slot (1-30). Returns 0 for invalid slots.
func get_skill(slot_1based: int) -> int:
	if slot_1based < 1 or slot_1based > SKILL_COUNT:
		return 0
	return skills[slot_1based - 1]


## Set skill value for a 1-based slot and emit skills_changed.
func set_skill(slot_1based: int, value: int) -> void:
	if slot_1based < 1 or slot_1based > SKILL_COUNT:
		return
	skills[slot_1based - 1] = value
	skills_changed.emit(slot_1based, value)


## XP needed to go from `lv` to `lv+1`. Must match the server formula.
static func skill_xp_to_next(lv: int) -> int:
	if lv <= 0:   return 100
	if lv >= 100: return 0
	return roundi(100.0 * pow(1.09, lv - 1))


func _on_net_skills(skill_array: Array) -> void:
	## Received full skills list from server (Array[{level,xp,xp_needed}]).
	for i in mini(skill_array.size(), SKILL_COUNT):
		var entry = skill_array[i]
		if entry is Dictionary:
			skills[i]          = entry.get("level",    0)
			skill_xp[i]        = entry.get("xp",       0)
			skill_xp_needed[i] = entry.get("xp_needed", 100)
		else:
			skills[i] = int(entry)
	skills_changed.emit(-1, 0)


func _on_net_skill_raise(slot: int, value: int) -> void:
	## Server confirmed a skill level-up. XP resets to 0 for the new level.
	set_skill(slot, value)
	if slot >= 1 and slot <= SKILL_COUNT:
		skill_xp[slot - 1]        = 0
		skill_xp_needed[slot - 1] = skill_xp_to_next(value)


func _on_net_skill_xp(slot: int, current_xp: int, xp_needed: int) -> void:
	if slot >= 1 and slot <= SKILL_COUNT:
		skill_xp[slot - 1]        = current_xp
		skill_xp_needed[slot - 1] = xp_needed
		skills_changed.emit(slot, skills[slot - 1])


# ---------------------------------------------------------------------------
# Inventory mutations
# ---------------------------------------------------------------------------

## Seed debug items for offline/training mode — called by world_map, not on startup.
func seed_offline_debug() -> void:
	give_item(64,  1)   # Silver Sword       (weapon, 6-8 dmg)
	give_item(3,   1)   # Sword              (weapon, 1-5 dmg)
	give_item(57,  1)   # Rusty Wooden Shield (shield, shield_anim=3)
	give_item(145, 1)   # brown pants & green shirt (clothing, clothing_type=1)
	give_item(146, 1)   # Full Paladin Armor  (armor, clothing_type=14, DEF=18)
	give_item(40,  1)   # Plate Helmet        (helmet, obj_type=14, DEF=5)
	give_item(306, 1)   # Pickaxe            (tool for Mining)
	give_item(7,   1)   # Lumberjack's Axe   (tool for Lumberjacking)
	give_item(80,  1)   # Fishing Rod        (tool for Fishing)
	give_item(38,  1)   # Hammer             (tool for Smelting/Blacksmithing)
	give_item(154, 10)  # Ore x10            (Smelting material)
	give_item(308, 3)   # 2kg fish x3        (Cooking test)
	give_item(153, 20)  # Steel Clumps x20   (Blacksmithing material)
	give_item(185, 1)   # Knife Drawing      (Blacksmithing blueprint, 5 steel, skill 1)
	# Starter spells for offline testing (IDs 1-16 = original, 17+ = purchasable)
	for sid: int in [1, 2, 3, 4, 5, 17, 18, 19, 21, 22]:
		if not has_spell(sid):
			learned_spells.append(sid)
	spellbook_changed.emit()
	# Populate hotbar slots 0-4 with a mix of spell types (legacy hotbar)
	assign_hotbar(0, 1)    # slot 4-key: original spell 1
	assign_hotbar(1, 17)   # Arcane Bolt  (SINGLE_ENEMY, projectile)
	assign_hotbar(2, 18)   # Fireburst    (GROUND_AOE)
	assign_hotbar(3, 21)   # Lightning Chain (chain)
	assign_hotbar(4, 22)   # Frost Nova   (SELF_AOE)
	# Starter combat abilities for offline testing
	learned_abilities = [0, 1, 3, 5]
	# Pre-populate unified hotbar: slots 1-5 = abilities, 6-10 = spells
	set_unified_hotbar_slot(0, "ability", 0)  # 1: Basic Attack
	set_unified_hotbar_slot(1, "ability", 1)  # 2: Lunge
	set_unified_hotbar_slot(2, "ability", 3)  # 3: Feint
	set_unified_hotbar_slot(3, "ability", 5)  # 4: Cleave
	set_unified_hotbar_slot(4, "spell",   1)  # 5: Spell 1
	set_unified_hotbar_slot(5, "spell",  17)  # 6: Arcane Bolt
	set_unified_hotbar_slot(6, "spell",  18)  # 7: Fireburst
	set_unified_hotbar_slot(7, "spell",  21)  # 8: Lightning Chain
	# Infinite mana for testing
	stats["mp"]     = 9999
	stats["max_mp"] = 9999


## Add items. Stacks if same obj_index exists, else uses first free slot.
## Returns true on success, false if inventory full.
func give_item(obj_index: int, amount: int) -> bool:
	for i in MAX_SLOTS:
		var s = inventory[i]
		if not s.is_empty() and s["obj_index"] == obj_index and not s.get("equipped", false):
			s["amount"] += amount
			inventory_changed.emit()
			return true
	for i in MAX_SLOTS:
		if inventory[i].is_empty():
			inventory[i] = {"obj_index": obj_index, "amount": amount, "equipped": false}
			inventory_changed.emit()
			return true
	return false


## Remove `amount` of the item in `slot`. Clears slot if count reaches 0.
func remove_item(slot: int, amount: int = 1) -> bool:
	if slot < 0 or slot >= MAX_SLOTS or inventory[slot].is_empty():
		return false
	var s = inventory[slot]
	s["amount"] -= amount
	if s["amount"] <= 0:
		inventory[slot] = {}
	inventory_changed.emit()
	return true


# ---------------------------------------------------------------------------
# Equipment
# ---------------------------------------------------------------------------

## The place a thing is worn, or "". The server uses the same rule (gear.go, gearSlotOf).
func place_of(obj_index: int) -> String:
	var o := GameData.get_object(obj_index)
	var type := int(o.get("obj_type", 0))
	match type:
		24: return "shield"
		14: return "helmet"
		3, 15: return "armor"
		44: return "boots"
		12: return "necklace"
		18: return ""            # arrows are used, not worn
	match o.get("category", ""):
		"Weapon", "Archery": return "weapon"
		"Instrument": return "weapon" if type == 2 else ""
	return ""


func place_slot(place: String) -> int:
	return MAX_SLOTS + PLACES.find(place) if place in PLACES else -1


func free_slot() -> int:
	for i in MAX_SLOTS:
		if inventory[i].is_empty():
			return i
	return -1


const PROFESSIONS := {0: "Warrior", 1: "Mage", 2: "Thief", 5: "Cleric", 6: "Paladin", 7: "Assasin"}   # gear.go

func class_may_use(o: Dictionary) -> bool:
	var prof: String = PROFESSIONS.get(int(stats.get("class", -1)), "")
	return prof == "" or not prof in o.get("class_forbid", [])


## Why we cannot wear it, or "".
func cannot_wear(obj_index: int) -> String:
	var o := GameData.get_object(obj_index)
	if int(stats["level"]) < int(o.get("level", 0)):
		return "You need level %d to equip that." % int(o["level"])
	return "" if class_may_use(o) else "Your class cannot use that."


## What a worn thing counts for with its enchantment and quality (fight.go).
func gear_numbers(obj_index: int, enchant: int) -> Dictionary:
	var o := GameData.get_object(obj_index)
	var plus := enchant & 15
	var q := enchant >> 4
	var out := {"min": 0, "max": 0, "def": 0}
	if place_of(obj_index) == "weapon":
		@warning_ignore("integer_division")
		out = {"min": (int(o.get("min_hit", 0)) + plus) * (100 + 8 * q) / 100, "max": (int(o.get("max_hit", 0)) + 2 * plus) * (100 + 8 * q) / 100, "def": 0}
	else:
		var d := int(o.get("def", 0))
		@warning_ignore("integer_division")
		out["def"] = d + plus + ((d * q + 9) / 10 if q > 0 else 0)
	return out


## Is this better than what we wear in its place?
func worth_wearing(slot: int) -> bool:
	var s: Dictionary = inventory[slot]
	var a := gear_numbers(s["obj_index"], int(s.get("enchant", 0)))
	var worn: Dictionary = inventory[place_slot(place_of(s["obj_index"]))]
	var b := gear_numbers(worn["obj_index"], int(worn.get("enchant", 0))) if not worn.is_empty() else {"min": 0, "max": 0, "def": 0}
	return a["min"] + a["max"] + 2 * a["def"] > b["min"] + b["max"] + 2 * b["def"]


## What using a thing is called, or "" if it cannot be used from the bag.
func use_word(obj_index: int) -> String:
	var o := GameData.get_object(obj_index)
	var type := int(o.get("obj_type", 0))
	if int(o.get("make_item", 0)) > 0:
		return "Learn it"
	if o.get("potion", "") != "":
		return "Drink"
	if int(o.get("pet", 0)) != 0:
		return "Let it out"
	if type == 45:
		return "Bandage yourself"
	if type == 23:
		return "Read"
	if type == 41 or obj_index == 326:
		return "Open"
	if o.get("category", "") == "Food" and type in [6, 7] or int(o.get("meal", 0)) > 0 or int(o.get("food", 0)) > 0:
		return "Drink" if type == 7 else "Eat"
	return ""


## Wear, take off or use what is in a slot, whichever makes sense.
func use_slot(slot: int) -> void:
	var s: Dictionary = inventory[slot]
	if s.is_empty():
		return
	var place := place_of(s["obj_index"])
	if slot >= MAX_SLOTS:
		if free_slot() < 0:
			Network.on_server_msg.emit("Your bag is full.")
		else:
			move_item(slot, free_slot())
	elif place != "":
		var no := cannot_wear(s["obj_index"])
		if no != "":
			Network.on_server_msg.emit(no)
		else:
			move_item(slot, place_slot(place))
	elif use_word(s["obj_index"]) != "":
		Network.send_use_item(slot)
	else:
		Network.on_server_msg.emit("You cannot use that by itself.")


## A number key: use one of these, or wear it.
func use_kind(obj_index: int) -> void:
	for i in MAX_SLOTS:
		if not inventory[i].is_empty() and inventory[i]["obj_index"] == obj_index:
			use_slot(i)
			return
	if get_equipped(place_of(obj_index)) != obj_index:
		Network.on_server_msg.emit("You have no %s left." % GameData.bare(GameData.item_name(obj_index)))


func count_kind(obj_index: int) -> int:
	var n := 0
	for s: Dictionary in inventory:
		if not s.is_empty() and s["obj_index"] == obj_index:
			n += int(s["amount"])
	return n


## Move things from slot to slot; amount 0 is all of them. Wearing and taking off are
## moves too. Shown at once; the server answers with how things really are.
func move_item(from: int, to: int, amount := 0) -> void:
	if from == to or from < 0 or to < 0 or inventory[from].is_empty():
		return
	var a: Dictionary = inventory[from]
	var b: Dictionary = inventory[to]
	var gear := place_of(a["obj_index"]) != ""
	if int(a["amount"]) == 1 and (b.is_empty() or gear and place_of(b["obj_index"]) == place_of(a["obj_index"])) \
			and (to < MAX_SLOTS or cannot_wear(a["obj_index"]) == "") and (from < MAX_SLOTS or b.is_empty() or cannot_wear(b["obj_index"]) == ""):
		inventory[from] = b
		inventory[to] = a
		for i in [from, to]:
			if not inventory[i].is_empty():
				inventory[i]["equipped"] = i >= MAX_SLOTS
		_gear_changed()
	Network.send_move_item(from, to, amount)


func equip_item(slot: int) -> void:
	if slot >= 0 and slot < MAX_SLOTS and not inventory[slot].is_empty() and place_of(inventory[slot]["obj_index"]) != "":
		use_slot(slot)


func unequip_slot(place: String) -> void:
	if place_slot(place) >= 0:
		use_slot(place_slot(place))


## Return the equipped obj_index for a given slot name, 0 if empty.
func get_equipped(eq_slot: String) -> int:
	return equipment.get(eq_slot, 0)


# ---------------------------------------------------------------------------
# Damage / healing (local, also applied via Network signals online)
# ---------------------------------------------------------------------------

func apply_damage(amount: int) -> void:
	stats["hp"] = maxi(0, stats["hp"] - amount)
	stats_changed.emit()


func heal(amount: int) -> void:
	stats["hp"] = mini(stats["max_hp"], stats["hp"] + amount)
	stats_changed.emit()


# ---------------------------------------------------------------------------
# Network signal handlers
# ---------------------------------------------------------------------------

func _on_net_inventory(items: Array) -> void:
	for i in INV_SLOTS:
		inventory[i] = {}
	for item in items:
		var slot: int = item.get("slot", 1) - 1  # Server is 1-based
		if slot >= 0 and slot < INV_SLOTS:
			inventory[slot] = {
				"obj_index": item.get("obj_index", 0),
				"amount":    item.get("amount",    1),
				"equipped":  slot >= MAX_SLOTS,
				"enchant":   item.get("enchant",   0),
			}
	_gear_changed()


func _gear_changed() -> void:
	var night := 0
	for p: String in PLACES:
		var s: Dictionary = inventory[place_slot(p)]
		equipment[p] = 0 if s.is_empty() else int(s["obj_index"])
		night += int(GameData.get_object(equipment[p]).get("night_sight", 0))
	stats["night_sight"] = night
	inventory_changed.emit()
	equipment_changed.emit()


## Enchantment and quality of the thing of this kind being worn.
func worn_enchant(obj_index: int) -> int:
	for s in inventory:
		if s.get("equipped", false) and s.get("obj_index", 0) == obj_index:
			return int(s.get("enchant", 0))
	return 0


func _on_net_stats(s: Dictionary) -> void:
	for k in s:
		stats[k] = s[k]
	stats_changed.emit()


func _on_net_health(hp: int, mp: int, sta: int) -> void:
	stats["hp"]  = hp
	stats["mp"]  = mp
	stats["sta"] = sta
	stats_changed.emit()


func _on_net_vitals(h: int, t: int) -> void:
	hunger = h
	thirst = t
	vitals_changed.emit()


# ---------------------------------------------------------------------------
# Spells
# ---------------------------------------------------------------------------

func has_spell(spell_id: int) -> bool:
	return spell_id in learned_spells

func has_ability(ability_id: int) -> bool:
	return learned_abilities.has(ability_id)

func assign_hotbar(slot: int, spell_id: int) -> void:
	## Assign spell_id (or 0 to clear) to hotbar slot 0-4.
	if slot < 0 or slot >= hotbar_spells.size():
		return
	hotbar_spells[slot] = spell_id
	hotbar_changed.emit()

func get_hotbar_spell(slot: int) -> int:
	if slot < 0 or slot >= hotbar_spells.size():
		return 0
	return hotbar_spells[slot]

func is_spell_ready(spell_id: int) -> bool:
	var now := Time.get_ticks_msec()
	return not spell_cooldowns.has(spell_id) or spell_cooldowns[spell_id] <= now

func set_spell_cooldown(spell_id: int, cooldown_sec: float) -> void:
	spell_cooldowns[spell_id] = Time.get_ticks_msec() + int(cooldown_sec * 1000.0)
	# Remove when expired (cleaned lazily via is_spell_ready)

func get_cooldown_remaining(spell_id: int) -> float:
	if not spell_cooldowns.has(spell_id):
		return 0.0
	var rem: int = spell_cooldowns[spell_id] - Time.get_ticks_msec()
	return maxf(0.0, float(rem) / 1000.0)

func has_status(status_id: int) -> bool:
	if not active_statuses.has(status_id):
		return false
	return active_statuses[status_id] > Time.get_ticks_msec()

func _on_net_spellbook(spell_ids: Array) -> void:
	learned_spells.clear()
	var seen: Dictionary = {}
	for sid in spell_ids:
		var id := int(sid)
		if id > 0 and not seen.has(id):
			seen[id] = true
			learned_spells.append(id)
	spellbook_changed.emit()
	# Auto-populate empty hotbar slots with newly received spells so that
	# online players can cast immediately without opening the spellbook UI.
	_auto_fill_hotbar()

func _on_net_spell_unlock(spell_id: int) -> void:
	if not has_spell(spell_id):
		learned_spells.append(spell_id)
		spellbook_changed.emit()
		# Try to slot the newly unlocked spell into the first free hotbar slot.
		_auto_fill_hotbar()

func _auto_fill_hotbar() -> void:
	## Fill any empty hotbar slots (value == 0) with the first learned spells
	## that are not already assigned. Called after S_SPELLBOOK / S_SPELL_UNLOCK
	## so online players can cast immediately without manually assigning spells.
	var already_assigned: Dictionary = {}
	for i in hotbar_spells.size():
		if hotbar_spells[i] != 0:
			already_assigned[hotbar_spells[i]] = true
	for spell_id in learned_spells:
		if already_assigned.has(spell_id):
			continue
		# Find the first empty hotbar slot
		for i in hotbar_spells.size():
			if hotbar_spells[i] == 0:
				hotbar_spells[i] = spell_id
				already_assigned[spell_id] = true
				break
	hotbar_changed.emit()


func _on_net_status_applied(char_id: int, status_id: int, duration_ms: int) -> void:
	## Only track statuses on the local player (char_id == 0 means "self" from server perspective)
	## The server sends char_id matching the player's peer_id; we simplify by tracking all.
	active_statuses[status_id] = Time.get_ticks_msec() + duration_ms
	stats_changed.emit()

func _on_net_status_removed(char_id: int, status_id: int) -> void:
	active_statuses.erase(status_id)
	stats_changed.emit()


func _on_net_ability_list(ids: Array) -> void:
	learned_abilities.clear()
	for id in ids:
		learned_abilities.append(int(id))
	if not learned_abilities.has(0):
		learned_abilities.insert(0, 0)  # always have basic attack


func _on_net_ability_learned(ability_id: int) -> void:
	if not learned_abilities.has(ability_id):
		learned_abilities.append(ability_id)
