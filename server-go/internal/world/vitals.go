package world

import (
	"math"

	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Vitals constants (mirrored from original EO3 GDScript server)
const (
	// Gap 6: original decay was 0.139 hunger / 0.093 thirst per 5-second regen
	// interval (20 ticks at 4 TPS = 250ms tick).
	HungerDecayPerTick    = 0.01400 // ~28 min to fully deplete (survival pressure)
	ThirstDecayPerTick    = 0.00930 // ~27 min to fully deplete (thirst kills faster)
	StarvationDmgInterval = 80      // ~20 seconds between starvation ticks (was 35s)
	StarvationDmgAmt      = 3       // HP lost per starvation interval (was 1)

	WeatherCheckTicks = 1200 // every 5 minutes at 4 tps
	RainChance        = 0.15
)

// tickVitals runs hunger/thirst decay and starvation for one player.
func (w *World) tickVitals(p *Player) {
	prevH := uint8(math.Round(p.Hunger))
	prevT := uint8(math.Round(p.Thirst))

	p.Hunger -= HungerDecayPerTick
	p.Thirst -= ThirstDecayPerTick
	if p.Hunger < 0 {
		p.Hunger = 0
	}
	if p.Thirst < 0 {
		p.Thirst = 0
	}

	// Only send vitals update when the displayed integer value changes.
	newH := uint8(math.Round(p.Hunger))
	newT := uint8(math.Round(p.Thirst))
	if newH != prevH || newT != prevT {
		wr := proto.NewWriter(2)
		wr.WriteU8(newH)
		wr.WriteU8(newT)
		w.sendTo(p, proto.MsgSVitals, wr.Bytes())
	}

	// Starvation damage.
	worst := p.Hunger
	if p.Thirst < worst {
		worst = p.Thirst
	}
	if worst <= 0 {
		p.starveTick++
		if p.starveTick >= StarvationDmgInterval {
			p.starveTick = 0
			w.hurtPlayer(p, StarvationDmgAmt, nil, "starvation")
		}
	} else {
		p.starveTick = 0
	}
}

func (w *World) sendVitals(p *Player) {
	wr := proto.NewWriter(2)
	wr.WriteU8(uint8(math.Round(p.Hunger)))
	wr.WriteU8(uint8(math.Round(p.Thirst)))
	w.sendTo(p, proto.MsgSVitals, wr.Bytes())
}

// tickPlayerRegen restores health, mana and stamina every 5 seconds. Health and
// mana need food, drink and peace; stamina always comes back, at a third of the
// speed while fighting. Resting by a fire doubles it all.
func (w *World) tickPlayerRegen(p *Player) {
	hp, mp, sta := p.HP, p.MP, p.Stamina
	worst := fmin(p.Hunger, p.Thirst)
	rest := 1
	if !p.InCombat && w.atFire(p) {
		rest = 2
	}
	gain := imax(1, p.MaxStamina/25)
	if p.InCombat || worst < 25 {
		gain = imax(1, gain/3)
	}
	p.Stamina = imin(p.MaxStamina, p.Stamina+gain*rest)
	if !p.InCombat && worst >= 50 && !hasEffect(p, FXPoison) && !hasEffect(p, FXBleed) {
		div := 100
		if worst >= 75 {
			div = 60
		}
		rest += (p.fed + 1) / 2
		p.HP = imin(p.MaxHP, p.HP+imax(1, p.MaxHP/div)*rest)
		p.MP = imin(p.MaxMP, p.MP+imax(1, p.MaxMP/div)*(rest+p.elixir("clarity")))
	}
	if p.HP != hp || p.MP != mp || p.Stamina != sta {
		w.sendHealth(p)
	}
}

// tickWeather checks for rain changes.
func (w *World) tickWeather() {
	var newRaining bool
	if w.raining {
		newRaining = false // rain stops after one interval
	} else {
		newRaining = randSource.Float64() < RainChance
	}
	if newRaining == w.raining {
		return
	}
	w.raining = newRaining
	if w.raining {
		w.broadcastAll(proto.MsgSRainOn, nil)
	} else {
		w.broadcastAll(proto.MsgSRainOff, nil)
	}
}
