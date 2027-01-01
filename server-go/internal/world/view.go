package world

import (
	"math/rand"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// What each player can see. A player is told about a character or ground item
// when it comes within viewRange tiles and told to forget it beyond viewDrop.
// The gap stops things on the border from flickering.
const (
	viewRange = 24
	viewDrop  = 28
)

// entity is anything drawn as a character: a player or an NPC.
type entity interface {
	entityID() int32
	entityPos() (mapID, x, y int)
	setCharFor(viewer *Player) []byte
	heading() uint8
	// hiddenFrom reports whether viewer cannot see it at any distance.
	hiddenFrom(viewer *Player) bool
}

func (p *Player) entityID() int32                { return p.InstanceID }
func (p *Player) entityPos() (int, int, int)     { return p.MapID, p.X, p.Y }
func (p *Player) heading() uint8                 { return p.Heading }
func (p *Player) hiddenFrom(viewer *Player) bool { return p != viewer && p.unseen() }
func (p *Player) setCharFor(viewer *Player) []byte {
	if p != viewer {
		switch {
		case p.Disguised:
			return p.buildSetCharNamed("???")
		case p.disguiseTicks > 0:
			return p.buildSetCharNamed("a peasant")
		}
	}
	return p.BuildSetChar()
}

func (n *NPC) entityID() int32            { return n.InstanceID }
func (n *NPC) entityPos() (int, int, int) { return n.MapID, n.X, n.Y }
func (n *NPC) heading() uint8             { return n.Heading }
func (n *NPC) hiddenFrom(*Player) bool    { return n.Dead }
func (n *NPC) setCharFor(*Player) []byte  { return n.BuildSetChar() }

func dist(x1, y1, x2, y2 int) int { return imax(iabs(x1-x2), iabs(y1-y2)) }

func near(p *Player, mapID, x, y, r int) bool {
	return p.MapID == mapID && dist(p.X, p.Y, x, y) <= r
}

// updateFor brings one player's view of one entity up to date. moved sends a
// movement packet if the entity was already visible.
func (w *World) updateFor(viewer *Player, e entity, moved bool) {
	id := e.entityID()
	if id == viewer.InstanceID {
		return
	}
	mapID, x, y := e.entityPos()
	seen := viewer.seen[id]
	limit := viewRange
	if seen {
		limit = viewDrop
	}
	switch visible := near(viewer, mapID, x, y, limit) && !e.hiddenFrom(viewer); {
	case visible && !seen:
		viewer.seen[id] = true
		w.sendTo(viewer, proto.MsgSSetChar, e.setCharFor(viewer))
		if o, ok := e.(*Player); ok && o.timedAction != nil {
			w.sendTo(viewer, proto.MsgSWork, buildWork(o))
		}
	case visible && moved:
		w.sendTo(viewer, proto.MsgSMoveChar, buildMoveChar(id, x, y, e.heading()))
	case !visible && seen:
		delete(viewer.seen, id)
		w.sendTo(viewer, proto.MsgSRemoveChar, buildRemoveChar(id))
	}
}

// showMove tells everyone who can see e that it moved, appeared or vanished.
func (w *World) showMove(e entity) {
	for _, p := range w.players {
		w.updateFor(p, e, true)
	}
}

// showLooks resends e's appearance to everyone who can see it, itself included.
func (w *World) showLooks(e entity) {
	if p, ok := e.(*Player); ok {
		w.wearColors(p)
	}
	id := e.entityID()
	for _, p := range w.players {
		if p.InstanceID == id || p.seen[id] {
			w.sendTo(p, proto.MsgSSetChar, e.setCharFor(p))
		}
	}
}

// hideEntity removes an entity that is leaving the world.
func (w *World) hideEntity(id int32) {
	for _, p := range w.players {
		if p.seen[id] {
			delete(p.seen, id)
			w.sendTo(p, proto.MsgSRemoveChar, buildRemoveChar(id))
		}
	}
}

// lookAround updates everything p can see, after p itself has moved.
func (w *World) lookAround(p *Player) {
	for _, other := range w.players {
		w.updateFor(p, other, false)
	}
	for _, npc := range w.npcs {
		if npc.MapID == p.MapID {
			w.updateFor(p, npc, false)
		}
	}
	for _, gi := range w.groundItems {
		w.updateItemFor(p, gi)
	}
}

func (w *World) updateItemFor(p *Player, gi *GroundItem) {
	seen := p.seenItems[gi.ID]
	limit := viewRange
	if seen {
		limit = viewDrop
	}
	visible := near(p, gi.MapID, gi.X, gi.Y, limit)
	if visible && !seen {
		p.seenItems[gi.ID] = true
		wr := proto.NewWriter(12)
		wr.WriteI16(gi.ID)
		wr.WriteI16(int16(gi.ObjIndex))
		wr.WriteU16(uint16(imin(gi.Amount, 65535)))
		wr.WriteI16(int16(gi.X))
		wr.WriteI16(int16(gi.Y))
		w.sendTo(p, proto.MsgSGroundItemAdd, wr.Bytes())
	} else if !visible && seen {
		w.forgetItem(p, gi.ID)
	}
}

func (w *World) forgetItem(p *Player, id int16) {
	delete(p.seenItems, id)
	wr := proto.NewWriter(2)
	wr.WriteI16(id)
	w.sendTo(p, proto.MsgSGroundItemRemove, wr.Bytes())
}

// removeGroundItem takes an item off the ground.
func (w *World) removeGroundItem(id int16) {
	if gi := w.groundItems[id]; gi != nil && gi.bed != nil {
		gi.bed.again = append(gi.bed.again, time.Now().Add(time.Duration(60+rand.Intn(90))*time.Second))
	}
	delete(w.groundItems, id)
	for _, p := range w.players {
		if p.seenItems[id] {
			w.forgetItem(p, id)
		}
	}
}

// toSeers sends a packet about an entity to everyone who can see it, and to the
// entity itself if it is a player.
func (w *World) toSeers(id int32, msgType uint16, payload []byte) {
	for _, p := range w.players {
		if p.InstanceID == id || p.seen[id] {
			w.sendTo(p, msgType, payload)
		}
	}
}

// broadcastNear sends a packet to every player within view of a spot.
func (w *World) broadcastNear(mapID, x, y int, msgType uint16, payload []byte) {
	for _, p := range w.players {
		if near(p, mapID, x, y, viewDrop) {
			w.sendTo(p, msgType, payload)
		}
	}
}

// sayNear sends a system line to every player within view of a spot.
func (w *World) sayNear(mapID, x, y int, msg string) {
	w.broadcastNear(mapID, x, y, proto.MsgSServerMsg, buildServerMsg(msg))
}

// say sends a system line to one player.
func (w *World) say(p *Player, msg string) {
	w.sendTo(p, proto.MsgSServerMsg, buildServerMsg(msg))
}
