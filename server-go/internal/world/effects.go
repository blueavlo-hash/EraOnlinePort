package world

import "github.com/blueavlo-hash/eraonline-server/internal/proto"

// Effect IDs, as numbered in the client's HUD (hud_ui.gd FX_NAMES).
const (
	FXBleed  = 1  // damage every 2 seconds
	FXStun   = 2  // no moving, attacking or casting
	FXRoot   = 3  // no moving
	FXMDrain = 4  // shown briefly when mana is stolen
	FXDrunk  = 5  // stumbling and garbled chat
	FXPoison = 6  // 1 damage every 3 seconds
	FXMortal = 7  // healing halved
	FXFed    = 9  // a proper meal: heals faster and hits a little harder (8 is the hidden icon)
	FXElixir = 10 // Player.elixirKind says which
)

// StatusEffect is an active effect on a player or NPC.
type StatusEffect struct {
	Type       int
	Remaining  float64 // seconds
	TickTimer  float64 // seconds until the next damage
	DmgPerTick int
	SourceID   int32 // player who caused it, for kill credit
}

type effects []*StatusEffect

func (e effects) has(id int) bool {
	for _, fx := range e {
		if fx.Type == id && fx.Remaining > 0 {
			return true
		}
	}
	return false
}

func tickEvery(id int) float64 {
	if id == FXPoison {
		return 3
	}
	return 2
}

// add starts an effect or refreshes the one already running.
func (e *effects) add(id int, seconds float64, dmg int, source int32) {
	for _, fx := range *e {
		if fx.Type == id {
			if seconds > fx.Remaining {
				fx.Remaining = seconds
			}
			fx.DmgPerTick = imax(fx.DmgPerTick, dmg)
			fx.SourceID = source
			return
		}
	}
	*e = append(*e, &StatusEffect{Type: id, Remaining: seconds, TickTimer: tickEvery(id), DmgPerTick: dmg, SourceID: source})
}

func (e *effects) remove(id int) {
	kept := make(effects, 0, len(*e))
	for _, fx := range *e {
		if fx.Type != id {
			kept = append(kept, fx)
		}
	}
	*e = kept
}

// advance runs time forward. It returns the damage events due and the effects
// that ended.
func (e *effects) advance(dt float64) (hurt []*StatusEffect, ended []int) {
	kept := make(effects, 0, len(*e))
	for _, fx := range *e {
		fx.Remaining -= dt
		if fx.DmgPerTick > 0 {
			if fx.TickTimer -= dt; fx.TickTimer <= 0 {
				fx.TickTimer += tickEvery(fx.Type)
				hurt = append(hurt, fx)
			}
		}
		if fx.Remaining > 0 {
			kept = append(kept, fx)
		} else {
			ended = append(ended, fx.Type)
		}
	}
	*e = kept
	return hurt, ended
}

func hasEffect(p *Player, id int) bool { return p.StatusEffects.has(id) }

// applyEffect puts an effect on a player and shows it.
func (w *World) applyEffect(p *Player, id int, seconds float64, dmg int, source int32) {
	p.StatusEffects.add(id, seconds, dmg, source)
	wr := proto.NewWriter(8)
	wr.WriteI32(p.InstanceID)
	wr.WriteU8(uint8(id))
	wr.WriteU16(uint16(imin(int(seconds*1000), 65535)))
	w.toSeers(p.InstanceID, proto.MsgSStatusApplied, wr.Bytes())
	w.statsAfter(p, id)
}

func (w *World) effectEnded(p *Player, id int) {
	wr := proto.NewWriter(5)
	wr.WriteI32(p.InstanceID)
	wr.WriteU8(uint8(id))
	w.toSeers(p.InstanceID, proto.MsgSStatusRemoved, wr.Bytes())
	if id == FXPoison {
		w.say(p, "You no longer feel poisoned.")
	}
	if id == FXElixir {
		p.elixirKind, p.elixirPower = "", 0
		w.say(p, "The elixir wears off.")
	}
	if id == FXFed {
		p.fed = 0
		w.say(p, "You no longer feel well fed.")
	}
	w.statsAfter(p, id)
}

// statsAfter sends the numbers again when an effect has changed them.
func (w *World) statsAfter(p *Player, id int) {
	if id == FXFed || id == FXElixir || id == FXDrunk {
		w.sendStats(p)
	}
}

func (w *World) clearEffects(p *Player) {
	for _, fx := range p.StatusEffects {
		w.effectEnded(p, fx.Type)
	}
	p.StatusEffects = nil
}

func (w *World) tickPlayerEffects(p *Player, dt float64) {
	hurt, ended := p.StatusEffects.advance(dt)
	for _, id := range ended {
		w.effectEnded(p, id)
	}
	for _, fx := range hurt {
		cause := "bleeding"
		if fx.Type == FXPoison {
			cause = "poison"
		}
		if w.hurtPlayer(p, fx.DmgPerTick, w.players[fx.SourceID], cause) {
			return
		}
	}
}

func (w *World) applyPoison(p *Player, dmg int, source int32) {
	w.applyEffect(p, FXPoison, 60, dmg, source)
	w.say(p, "You feel sick!")
}

// heal restores health, halved under Mortal Strike. Returns the amount healed.
func (w *World) heal(p *Player, amount int) int {
	if hasEffect(p, FXMortal) {
		amount /= 2
	}
	amount = imin(amount, p.MaxHP-p.HP)
	p.HP += amount
	return amount
}
