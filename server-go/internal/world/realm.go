package world

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
)

// Factions are founded and run by players. Each follows a calling, which earns it
// renown faster, and climbs from a band to a great house. Holding land is in
// lands.go, wagons and trade in wagons.go, robbery in bandits.go.

const (
	callMerchants = iota
	callTradesmen
	callArms
	callBrigands
	callings
)

const (
	rankRecruit = iota
	rankMember
	rankOfficer
	rankLeader
)

const (
	foundCost  = 2500
	foundLevel = 8
	warCost    = 1000
	warDelay   = 10 * 60       // seconds of warning
	warLasts   = 3 * 24 * 3600 // then it ends by itself
	logKept    = 60
)

var callingNames = [callings]string{"Merchants", "Tradesmen", "Men-at-arms", "Brigands"}

// Tier is a step on the way up.
type tierDef struct {
	Name                     string
	Renown, Gold             int // needed to rise to it
	Members, Outposts, Towns int
}

var tiers = []tierDef{
	{"Band", 0, 0, 10, 0, 0},
	{"Company", 500, 1000, 20, 1, 0},
	{"Chartered Company", 2500, 5000, 30, 2, 0},
	{"Noble House", 8000, 20000, 50, 4, 1},
	{"Great House", 25000, 75000, 80, 6, 3},
}

const (
	tierCompany = 1 // may hold outposts
	tierCharter = 2 // may go to war
	tierNoble   = 3 // may hold towns
)

// Faction is a band of players.
type Faction struct {
	ID      int               `json:"id"`
	Name    string            `json:"name"`
	Tag     string            `json:"tag"`
	Motto   string            `json:"motto"`
	Calling int               `json:"calling"`
	Color   int               `json:"color"`
	Tier    int               `json:"tier"`
	Renown  int               `json:"renown"`
	Gold    int               `json:"gold"`
	Founded int64             `json:"founded"`
	Members map[int64]*Member `json:"members"`
	Wars    map[int]*War      `json:"wars"`
	Allies  map[int]bool      `json:"allies"`
	Log     []LogLine         `json:"log"`

	offers map[int]string // other faction -> "peace" or "ally", offered to them
	dirty  bool
}

// Member is one of its people. Given is the renown they have earned for it.
type Member struct {
	Name  string `json:"name"`
	Rank  int    `json:"rank"`
	Given int    `json:"given"`
	Seen  int64  `json:"seen"`
}

// War is kept by both sides.
type War struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
	Kills int   `json:"kills"`
}

// LogLine is one line of the ledger.
type LogLine struct {
	At   int64  `json:"at"`
	Text string `json:"text"`
	Gold int    `json:"gold"`
}

type realmState struct {
	factions  map[int]*Faction
	lastID    int
	memberOf  map[int64]int // character -> faction
	lands     map[string]*Land
	wagons    map[int64]*Wagon
	backs     map[int64]*Pack // packs carried by hand
	need      map[string]float64
	invites   map[int64]int // character -> faction that asked them
	holdups   map[int32]*holdup
	warKills  map[[2]int64]int64
	robbed    map[int64]int64
	wagonDirt map[int64]bool
}

func (w *World) resetRealm() {
	w.realm = realmState{factions: map[int]*Faction{}, memberOf: map[int64]int{}, lands: map[string]*Land{}, wagons: map[int64]*Wagon{},
		backs: map[int64]*Pack{}, need: map[string]float64{}, invites: map[int64]int{}, holdups: map[int32]*holdup{},
		warKills: map[[2]int64]int64{}, robbed: map[int64]int64{}, wagonDirt: map[int64]bool{}}
	for i := range w.gameData.Lands {
		def := &w.gameData.Lands[i]
		w.realm.lands[def.ID] = newLand(w, def)
	}
}

func (w *World) openRealm(ctx context.Context) error {
	w.resetRealm()
	if w.db == nil {
		return nil
	}
	rows, alive, err := w.db.LoadRealm(ctx)
	if err != nil {
		return fmt.Errorf("load realm: %w", err)
	}
	for _, r := range rows {
		id, _ := strconv.ParseInt(r.ID, 10, 64)
		var err error
		switch r.Kind {
		case "faction":
			f := &Faction{}
			if err = json.Unmarshal([]byte(r.Data), f); err == nil {
				w.adoptFaction(f, alive)
			}
		case "land":
			if l := w.realm.lands[r.ID]; l != nil {
				err = json.Unmarshal([]byte(r.Data), l)
			}
		case "wagon":
			g := &Wagon{}
			if err = json.Unmarshal([]byte(r.Data), g); err == nil && alive[id] {
				w.realm.wagons[id] = g
			}
		case "back":
			k := &Pack{}
			if err = json.Unmarshal([]byte(r.Data), k); err == nil && alive[id] {
				w.realm.backs[id] = k
			}
		}
		if err != nil {
			return fmt.Errorf("load %s %s: %w", r.Kind, r.ID, err)
		}
	}
	for _, l := range w.realm.lands {
		if l.Holder > 0 && w.realm.factions[l.Holder] == nil {
			l.Holder, l.dirty = 0, true
		}
	}
	w.log.Info("realm loaded", "factions", len(w.realm.factions), "lands", len(w.realm.lands), "wagons", len(w.realm.wagons))
	return nil
}

// adoptFaction puts a loaded faction in the world, without members who are gone.
func (w *World) adoptFaction(f *Faction, alive map[int64]bool) {
	w.realm.lastID = imax(w.realm.lastID, f.ID)
	for id := range f.Members {
		if !alive[id] {
			delete(f.Members, id)
			f.dirty = true
		}
	}
	if len(f.Members) == 0 {
		f.dirty = true // saved as removed
		w.realm.factions[f.ID] = f
		w.endFaction(f)
		return
	}
	f.mend()
	w.realm.factions[f.ID] = f
	for id := range f.Members {
		w.realm.memberOf[id] = f.ID
	}
	f.ensureLeader()
}

func (f *Faction) mend() {
	if f.Wars == nil {
		f.Wars = map[int]*War{}
	}
	if f.Allies == nil {
		f.Allies = map[int]bool{}
	}
	f.offers = map[int]string{}
	f.Tier = imax(0, imin(len(tiers)-1, f.Tier))
}

// ensureLeader hands the faction to its most senior member if it has no leader.
func (f *Faction) ensureLeader() {
	var best *Member
	for _, m := range f.Members {
		if m.Rank == rankLeader {
			return
		}
		if best == nil || m.Rank > best.Rank || (m.Rank == best.Rank && m.Given > best.Given) {
			best = m
		}
	}
	if best != nil {
		best.Rank, f.dirty = rankLeader, true
	}
}

// ---------------------------------------------------------------------------
// Saving
// ---------------------------------------------------------------------------

// keep saves everything in the realm that has changed, together with the
// characters it concerns. If that fails it is tried again at the next autosave.
func (w *World) keep(players ...*Player) {
	if w.db == nil {
		return
	}
	var rows []db.RealmRow
	var done []func()
	add := func(kind, id string, v any, gone bool, clean func()) {
		row := db.RealmRow{Kind: kind, ID: id}
		if !gone {
			b, err := json.Marshal(v)
			if err != nil {
				w.log.Error("realm not encoded", "kind", kind, "err", err)
				return
			}
			row.Data = string(b)
		}
		rows, done = append(rows, row), append(done, clean)
	}
	for id, f := range w.realm.factions {
		if f.dirty {
			gone := len(f.Members) == 0
			add("faction", strconv.Itoa(id), f, gone, func() {
				f.dirty = false
				if gone {
					delete(w.realm.factions, id)
				}
			})
		}
	}
	for id, l := range w.realm.lands {
		if l.dirty {
			add("land", id, l, false, func() { l.dirty = false })
		}
	}
	for id := range w.realm.wagonDirt {
		g, k, key := w.realm.wagons[id], w.realm.backs[id], strconv.FormatInt(id, 10)
		if g != nil {
			w.noteWagon(g)
		}
		add("wagon", key, g, g == nil, func() {})
		add("back", key, k, k == nil, func() { delete(w.realm.wagonDirt, id) })
	}
	var chars []*db.CharData
	for _, p := range players {
		if p != nil {
			chars = append(chars, w.saveData(p))
		}
	}
	if len(rows) == 0 && len(chars) == 0 {
		return
	}
	if err := w.db.SaveRealm(saveCtx(), chars, rows); err != nil {
		w.log.Error("realm not saved", "err", err)
		return
	}
	for _, fn := range done {
		fn()
	}
}

// ---------------------------------------------------------------------------
// Who belongs where
// ---------------------------------------------------------------------------

func (w *World) factionOf(p *Player) *Faction {
	if p == nil {
		return nil
	}
	return w.realm.factions[w.realm.memberOf[p.charDBID]]
}

func (w *World) rankOf(p *Player) int {
	if f := w.factionOf(p); f != nil {
		return f.Members[p.charDBID].Rank
	}
	return -1
}

func (f *Faction) atWar(other int) bool {
	war, now := f.Wars[other], time.Now().Unix()
	return war != nil && war.Start <= now && now < war.End
}

// friends: the same faction or allied ones.
func (w *World) friends(a, b int) bool {
	if a == 0 || b == 0 {
		return false
	}
	f := w.realm.factions[a]
	return a == b || (f != nil && f.Allies[b])
}

func (w *World) membersOnline(f *Faction) (out []*Player) {
	for _, p := range w.players {
		if f != nil && w.realm.memberOf[p.charDBID] == f.ID {
			out = append(out, p)
		}
	}
	return
}

func (w *World) tellFaction(f *Faction, msg string) {
	if f == nil {
		return
	}
	for _, p := range w.membersOnline(f) {
		w.say(p, "<"+f.Tag+"> "+msg)
	}
}

func (w *World) proclaim(msg string) {
	w.broadcastAll(proto.MsgSServerMsg, buildServerMsg(msg))
}

func (f *Faction) note(text string, gold int) {
	f.Log = append(f.Log, LogLine{time.Now().Unix(), text, gold})
	if len(f.Log) > logKept {
		f.Log = f.Log[len(f.Log)-logKept:]
	}
	f.dirty = true
}

func (f *Faction) earn(gold int, why string) {
	if gold <= 0 {
		return
	}
	f.Gold += gold
	// Small tolls of the same kind share a line, or they would push out the rest.
	if n := len(f.Log); n > 0 && f.Log[n-1].Text == why && f.Log[n-1].Gold > 0 {
		f.Log[n-1].Gold += gold
		f.Log[n-1].At = time.Now().Unix()
		f.dirty = true
		return
	}
	f.note(why, gold)
}

// earnRenown credits a faction for what a member did. Work in the faction's own
// calling counts half as much again.
func (w *World) earnRenown(p *Player, calling, amount int) {
	f := w.factionOf(p)
	if f == nil || amount <= 0 || (calling == callBrigands && f.Calling != callBrigands) {
		return
	}
	if f.Calling == calling {
		amount += (amount + 1) / 2
	}
	f.Renown += amount
	f.Members[p.charDBID].Given += amount
	f.dirty = true
}

// ---------------------------------------------------------------------------
// Requests
// ---------------------------------------------------------------------------

const (
	rpView = iota + 1
	rpFound
	rpInvite
	rpJoin
	rpLeave
	rpKick
	rpRank
	rpDeposit
	rpWithdraw
	rpRise
	rpWar
	rpPeace
	rpAlly
	rpMotto
	rpRefuse
)

const (
	rpBanner = iota + 30
	rpCollect
	rpGuards
	rpSiege
	rpHour
)

const (
	rpWagon = iota + 50
	rpBuyWagon
	rpHitch
	rpLoad
	rpTake
	rpPack
	rpSellPacks
	rpPackUp
	rpPackDown
	rpPackDrop
	rpRepair
	rpPry
	rpOpenPack
	rpSellWagon
	rpDepot
)

const (
	rpHoldup = iota + 80
	rpAnswer
)

// Kinds of S_REALM: kind:u8, json:str.
const (
	ansFaction = iota + 1
	ansLands
	ansWagon
	ansDepot
	ansHoldup
	ansInvite
	ansNote // ok, text: shown in the open window
)

func (w *World) sendRealm(p *Player, kind uint8, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		w.log.Error("realm answer", "err", err)
		return
	}
	wr := proto.NewWriter(8 + len(b))
	wr.WriteU8(kind)
	wr.WriteStr(string(b))
	w.sendTo(p, proto.MsgSRealm, wr.Bytes())
}

// tell answers a request: in the window if one is open, and in the chat.
func (w *World) tell(p *Player, ok bool, msg string) {
	w.say(p, msg)
	w.sendRealm(p, ansNote, map[string]any{"ok": ok, "text": msg})
}

// handleRealm processes C_REALM: op:u8, a:str, b:str, n:i32, m:i32.
func (w *World) handleRealm(p *Player, payload []byte) {
	r := proto.NewReader(payload)
	op, _ := r.ReadU8()
	a, _ := r.ReadStr()
	b, _ := r.ReadStr()
	n32, _ := r.ReadI32()
	m32, err := r.ReadI32()
	if err != nil || p.Spectating {
		return
	}
	n, m := int(n32), int(m32)
	switch {
	case op < rpBanner:
		w.factionRequest(p, int(op), a, b, n, m)
	case op < rpWagon:
		w.landRequest(p, int(op), a, n)
	case op < rpHoldup:
		w.wagonRequest(p, int(op), a, n, m)
	case op == rpHoldup:
		w.holdUp(p, n32, m)
	case op == rpAnswer:
		w.answerHoldup(p, n != 0)
	}
}

func (w *World) factionRequest(p *Player, op int, a, b string, n, m int) {
	f := w.factionOf(p)
	rank := w.rankOf(p)
	switch op {
	case rpView:
		w.sendFaction(p)
		w.sendLands(p)
		return
	case rpFound:
		w.foundFaction(p, a, b, n, m)
		return
	case rpJoin:
		w.joinFaction(p)
		return
	case rpRefuse:
		delete(w.realm.invites, p.charDBID)
		return
	}
	if f == nil {
		w.tell(p, false, "You are not in a faction.")
		return
	}
	need := map[int]int{rpInvite: rankOfficer, rpKick: rankOfficer, rpRank: rankLeader, rpWithdraw: rankOfficer, rpRise: rankLeader,
		rpWar: rankLeader, rpPeace: rankLeader, rpAlly: rankLeader, rpMotto: rankOfficer}[op]
	if rank < need {
		w.tell(p, false, "Your rank does not allow that.")
		return
	}
	switch op {
	case rpInvite:
		w.inviteTo(p, f, w.players[int32(n)])
	case rpLeave:
		w.leaveFaction(p, f)
	case rpKick:
		who := f.Members[int64(n)]
		if who == nil || int64(n) == p.charDBID || who.Rank >= rank {
			w.tell(p, false, "You cannot send them away.")
			return
		}
		w.dropMember(f, int64(n))
		f.note(p.CharName+" sent "+who.Name+" away", 0)
		w.tellFaction(f, who.Name+" has been sent away.")
	case rpRank:
		who := f.Members[int64(n)]
		if who == nil || int64(n) == p.charDBID || m < rankRecruit || m > rankLeader {
			return
		}
		if m == rankLeader {
			f.Members[p.charDBID].Rank = rankOfficer
		}
		who.Rank = m
		f.note(who.Name+" is now "+rankName(f, m), 0)
		w.tellFaction(f, who.Name+" is now "+rankName(f, m)+".")
	case rpDeposit:
		if n <= 0 || p.Gold < n {
			w.tell(p, false, "You do not carry that much gold.")
			return
		}
		p.Gold -= n
		f.Gold += n
		f.note(p.CharName+" paid in", n)
		w.sendStats(p)
		w.tell(p, true, fmt.Sprintf("You put %d gold in the treasury.", n))
	case rpWithdraw:
		if n <= 0 || f.Gold < n {
			w.tell(p, false, "The treasury does not hold that much.")
			return
		}
		f.Gold -= n
		p.Gold += n
		f.note(p.CharName+" took out", -n)
		w.sendStats(p)
		w.tell(p, true, fmt.Sprintf("You take %d gold from the treasury.", n))
	case rpRise:
		w.rise(p, f)
	case rpWar, rpPeace, rpAlly:
		w.diplomacy(p, f, w.realm.factions[n], op)
	case rpMotto:
		f.Motto = tidy(a, 80)
		f.dirty = true
	}
	w.keep(p)
	for _, o := range w.membersOnline(f) {
		w.sendFaction(o)
	}
	w.sendFaction(p)
}

// tidy keeps letters, figures and plain punctuation.
func tidy(s string, most int) string {
	s = strings.Join(strings.Fields(strings.Map(func(c rune) rune {
		if c < 32 || c > 126 || c == '<' || c == '>' || c == '[' || c == ']' {
			return ' '
		}
		return c
	}, s)), " ")
	if len(s) > most {
		s = strings.TrimSpace(s[:most])
	}
	return s
}

func factionName(s string) string {
	s = tidy(s, 24)
	letters := 0
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z':
			letters++
		case c != ' ' && c != '\'' && c != '-':
			return ""
		}
	}
	if letters < 3 {
		return ""
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (w *World) foundFaction(p *Player, name, tag string, calling, color int) {
	name = factionName(name)
	tag = strings.ToUpper(strings.TrimSpace(tag))
	plain := len(tag) >= 2 && len(tag) <= 4
	for _, c := range tag {
		plain = plain && c >= 'A' && c <= 'Z'
	}
	switch {
	case w.factionOf(p) != nil:
		w.tell(p, false, "You already belong to a faction.")
		return
	case name == "":
		w.tell(p, false, "A name is 3 to 24 letters. Spaces, ' and - are fine too.")
		return
	case !plain:
		w.tell(p, false, "The short name is 2 to 4 letters.")
		return
	case calling < 0 || calling >= callings || color < 0 || color >= 12:
		return
	case p.Level < foundLevel:
		w.tell(p, false, fmt.Sprintf("You must be level %d to found a faction.", foundLevel))
		return
	case p.Gold < foundCost:
		w.tell(p, false, fmt.Sprintf("Founding a faction costs %d gold.", foundCost))
		return
	}
	for _, f := range w.realm.factions {
		if strings.EqualFold(f.Name, name) || f.Tag == tag {
			w.tell(p, false, "That name is taken.")
			return
		}
	}
	p.Gold -= foundCost
	w.realm.lastID++
	now := time.Now().Unix()
	f := &Faction{ID: w.realm.lastID, Name: name, Tag: tag, Calling: calling, Color: color, Founded: now,
		Members: map[int64]*Member{p.charDBID: {Name: p.CharName, Rank: rankLeader, Seen: now}}}
	f.mend()
	f.note(p.CharName+" founded "+name, 0)
	w.realm.factions[f.ID] = f
	w.realm.memberOf[p.charDBID] = f.ID
	delete(w.realm.invites, p.charDBID)
	w.keep(p)
	w.sendStats(p)
	w.showLooks(p)
	w.proclaim(fmt.Sprintf("%s has founded %s, a band of %s.", p.CharName, name, strings.ToLower(callingNames[calling])))
	w.tell(p, true, name+" is founded. Right-click people to invite them.")
	w.sendFaction(p)
}

func (w *World) inviteTo(p *Player, f *Faction, who *Player) {
	switch {
	case who == nil || who == p || !near(p, who.MapID, who.X, who.Y, viewRange):
		w.tell(p, false, "They are too far away.")
	case w.factionOf(who) != nil:
		w.tell(p, false, who.CharName+" already belongs to a faction.")
	case len(f.Members) >= tiers[f.Tier].Members:
		w.tell(p, false, fmt.Sprintf("A %s has room for %d people.", tiers[f.Tier].Name, tiers[f.Tier].Members))
	default:
		w.realm.invites[who.charDBID] = f.ID
		w.sendRealm(who, ansInvite, map[string]any{"from": p.CharName, "name": f.Name, "calling": f.Calling, "tier": tiers[f.Tier].Name})
		w.say(who, fmt.Sprintf("%s asks you to join %s. Press G to answer.", p.CharName, f.Name))
		w.tell(p, true, "You ask "+who.CharName+" to join.")
	}
}

func (w *World) joinFaction(p *Player) {
	f := w.realm.factions[w.realm.invites[p.charDBID]]
	delete(w.realm.invites, p.charDBID)
	if f == nil || w.factionOf(p) != nil || len(f.Members) >= tiers[f.Tier].Members {
		w.tell(p, false, "That offer no longer stands.")
		return
	}
	f.Members[p.charDBID] = &Member{Name: p.CharName, Seen: time.Now().Unix()}
	w.realm.memberOf[p.charDBID] = f.ID
	f.note(p.CharName+" joined", 0)
	w.keep(p)
	w.showLooks(p)
	w.tellFaction(f, p.CharName+" has joined us.")
	for _, o := range w.membersOnline(f) {
		w.sendFaction(o)
	}
}

func (w *World) leaveFaction(p *Player, f *Faction) {
	if len(f.Members) > 1 && f.Members[p.charDBID].Rank == rankLeader {
		w.tell(p, false, "Hand the faction to someone else first.")
		return
	}
	if len(f.Members) == 1 && f.Gold > 0 { // the last one out takes what is left
		p.Gold += f.Gold
		f.Gold = 0
		w.sendStats(p)
	}
	f.note(p.CharName+" left", 0)
	w.dropMember(f, p.charDBID)
	w.tell(p, true, "You have left "+f.Name+".")
	w.tellFaction(f, p.CharName+" has left us.")
}

func (w *World) dropMember(f *Faction, id int64) {
	delete(f.Members, id)
	delete(w.realm.memberOf, id)
	f.dirty = true
	for _, o := range w.players {
		if o.charDBID == id {
			w.showLooks(o)
			w.sendFaction(o)
		}
	}
	if len(f.Members) == 0 {
		w.endFaction(f)
	}
}

// endFaction lets go of everything an empty faction had.
func (w *World) endFaction(f *Faction) {
	for _, l := range w.realm.lands {
		if l.Holder == f.ID {
			w.giveLand(l, 0)
		}
	}
	for _, o := range w.realm.factions {
		if o.Wars[f.ID] != nil || o.Allies[f.ID] {
			delete(o.Wars, f.ID)
			delete(o.Allies, f.ID)
			o.dirty = true
		}
	}
	f.dirty = true
	if len(w.players) > 0 {
		w.proclaim(f.Name + " is no more.")
	}
}

func (w *World) rise(p *Player, f *Faction) {
	if f.Tier+1 >= len(tiers) {
		w.tell(p, false, "There is nothing higher.")
		return
	}
	next := tiers[f.Tier+1]
	if f.Renown < next.Renown || f.Gold < next.Gold {
		w.tell(p, false, fmt.Sprintf("To become a %s you need %d renown and %d gold in the treasury.", next.Name, next.Renown, next.Gold))
		return
	}
	f.Gold -= next.Gold
	f.Tier++
	f.note("Became a "+next.Name, -next.Gold)
	w.proclaim(fmt.Sprintf("%s is now a %s!", f.Name, next.Name))
	for _, o := range w.membersOnline(f) {
		w.showLooks(o)
	}
}

func (w *World) diplomacy(p *Player, f, o *Faction, op int) {
	if o == nil || o == f || len(o.Members) == 0 {
		return
	}
	now := time.Now().Unix()
	war := f.Wars[o.ID]
	if war != nil && war.End <= now {
		war = nil
	}
	both := func(clear string) bool { // true once both sides have asked for it
		if o.offers[f.ID] == clear {
			delete(o.offers, f.ID)
			return true
		}
		f.offers[o.ID] = clear
		return false
	}
	switch op {
	case rpWar:
		switch {
		case war != nil:
			w.tell(p, false, "You are already at war.")
		case f.Tier < tierCharter:
			w.tell(p, false, "Only a "+tiers[tierCharter].Name+" or better can declare war.")
		case f.Allies[o.ID]:
			delete(f.Allies, o.ID)
			delete(o.Allies, f.ID)
			o.dirty = true
			f.note("Broke with "+o.Name, 0)
			w.proclaim(f.Name + " has broken with " + o.Name + ".")
		case f.Gold < warCost:
			w.tell(p, false, fmt.Sprintf("A war costs %d gold from the treasury.", warCost))
		default:
			f.Gold -= warCost
			f.note("Declared war on "+o.Name, -warCost)
			o.note(f.Name+" declared war", 0)
			f.Wars[o.ID] = &War{Start: now + warDelay, End: now + warDelay + warLasts}
			o.Wars[f.ID] = &War{Start: now + warDelay, End: now + warDelay + warLasts}
			w.proclaim(fmt.Sprintf("%s has declared war on %s! Fighting begins in %d minutes.", f.Name, o.Name, warDelay/60))
		}
	case rpPeace:
		if war == nil {
			w.tell(p, false, "You are not at war with them.")
		} else if both("peace") {
			delete(f.Wars, o.ID)
			delete(o.Wars, f.ID)
			f.note("Peace with "+o.Name, 0)
			o.note("Peace with "+f.Name, 0)
			w.proclaim(f.Name + " and " + o.Name + " have made peace.")
		} else {
			w.tellFaction(o, f.Name+" offers peace. Your leader can agree in the faction window.")
			w.tell(p, true, "You offer "+o.Name+" peace.")
		}
	case rpAlly:
		if f.Allies[o.ID] {
			w.tell(p, false, "You are already allies.")
		} else if war != nil {
			w.tell(p, false, "Make peace first.")
		} else if both("ally") {
			f.Allies[o.ID], o.Allies[f.ID] = true, true
			f.note("Allied with "+o.Name, 0)
			o.note("Allied with "+f.Name, 0)
			w.proclaim(f.Name + " and " + o.Name + " are now allies.")
		} else {
			w.tellFaction(o, f.Name+" offers an alliance. Your leader can agree in the faction window.")
			w.tell(p, true, "You offer "+o.Name+" an alliance.")
		}
	}
	for _, m := range w.membersOnline(o) {
		w.sendFaction(m)
	}
}

// ---------------------------------------------------------------------------
// What the client is told
// ---------------------------------------------------------------------------

var rankNames = [callings][4]string{
	{"Clerk", "Trader", "Factor", "Guildmaster"},
	{"Apprentice", "Journeyman", "Foreman", "Guildmaster"},
	{"Recruit", "Soldier", "Sergeant", "Captain"},
	{"Lookout", "Cutthroat", "Right Hand", "Chief"},
}
var nobleRanks = [4]string{"Servant", "Retainer", "Knight", "Lord"}

func rankName(f *Faction, rank int) string {
	if f.Tier >= tierNoble {
		return nobleRanks[rank]
	}
	return rankNames[f.Calling][rank]
}

func (w *World) sendFaction(p *Player) {
	f := w.factionOf(p)
	now := time.Now().Unix()
	type other struct {
		ID      int    `json:"id"`
		Name    string `json:"name"`
		Tag     string `json:"tag"`
		Calling int    `json:"calling"`
		Color   int    `json:"color"`
		Tier    string `json:"tier"`
		Renown  int    `json:"renown"`
		Members int    `json:"members"`
		Lands   int    `json:"lands"`
		War     int64  `json:"war"`  // seconds left
		Soon    int64  `json:"soon"` // seconds until it begins
		Ally    bool   `json:"ally"`
		Offer   string `json:"offer"` // what they offer us
	}
	held := map[int]int{}
	for _, l := range w.realm.lands {
		held[l.Holder]++
	}
	all := []other{}
	for _, o := range w.realm.factions {
		if len(o.Members) == 0 {
			continue
		}
		e := other{ID: o.ID, Name: o.Name, Tag: o.Tag, Calling: o.Calling, Color: o.Color, Tier: tiers[o.Tier].Name, Renown: o.Renown,
			Members: len(o.Members), Lands: held[o.ID]}
		if f != nil {
			if war := f.Wars[o.ID]; war != nil && war.End > now {
				e.War, e.Soon = war.End-now, max(0, war.Start-now)
			}
			e.Ally, e.Offer = f.Allies[o.ID], o.offers[f.ID]
		}
		all = append(all, e)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].Renown > all[j].Renown || (all[i].Renown == all[j].Renown && all[i].ID < all[j].ID)
	})
	if len(all) > 40 {
		all = all[:40]
	}
	out := map[string]any{"all": all, "cost": foundCost, "level": foundLevel}
	if in := w.realm.factions[w.realm.invites[p.charDBID]]; in != nil && f == nil {
		out["invite"] = map[string]any{"name": in.Name, "calling": in.Calling, "tier": tiers[in.Tier].Name}
	}
	if f != nil {
		type person struct {
			ID     int64  `json:"id"`
			Name   string `json:"name"`
			Rank   int    `json:"rank"`
			Title  string `json:"title"`
			Given  int    `json:"given"`
			Online bool   `json:"online"`
			Seen   int64  `json:"ago"`
		}
		online := map[int64]bool{}
		for _, o := range w.players {
			online[o.charDBID] = true
		}
		people := []person{}
		for id, m := range f.Members {
			people = append(people, person{id, m.Name, m.Rank, rankName(f, m.Rank), m.Given, online[id], now - m.Seen})
		}
		sort.Slice(people, func(i, j int) bool {
			return people[i].Rank > people[j].Rank || (people[i].Rank == people[j].Rank && people[i].Name < people[j].Name)
		})
		type line struct {
			Ago  int64  `json:"ago"`
			Text string `json:"text"`
			Gold int    `json:"gold"`
		}
		ledger := []line{}
		for i := len(f.Log) - 1; i >= 0 && len(ledger) < 30; i-- {
			ledger = append(ledger, line{now - f.Log[i].At, f.Log[i].Text, f.Log[i].Gold})
		}
		mine := map[string]any{"id": f.ID, "name": f.Name, "tag": f.Tag, "motto": f.Motto, "calling": f.Calling, "color": f.Color,
			"tier": f.Tier, "tier_name": tiers[f.Tier].Name, "renown": f.Renown, "gold": f.Gold, "people": people, "log": ledger,
			"rank": f.Members[p.charDBID].Rank, "me": p.charDBID, "room": tiers[f.Tier].Members, "outposts": tiers[f.Tier].Outposts, "towns": tiers[f.Tier].Towns}
		titles := []string{}
		for i := 0; i < 4; i++ {
			titles = append(titles, rankName(f, i))
		}
		mine["titles"] = titles
		if f.Tier+1 < len(tiers) {
			t := tiers[f.Tier+1]
			mine["next"] = map[string]any{"name": t.Name, "renown": t.Renown, "gold": t.Gold, "room": t.Members, "outposts": t.Outposts, "towns": t.Towns}
		}
		out["mine"] = mine
	}
	w.sendRealm(p, ansFaction, out)
}

// factionSay is /f: a line only the faction hears.
func (w *World) factionSay(p *Player, msg string) {
	f := w.factionOf(p)
	if f == nil {
		w.say(p, "You are not in a faction.")
		return
	}
	if msg = tidy(msg, 180); msg != "" {
		w.tellFaction(f, p.CharName+": "+msg)
	}
}

// realmJoin is called when a character enters the world, and realmLeave when it
// goes.
func (w *World) realmJoin(p *Player) {
	if f := w.factionOf(p); f != nil {
		f.Members[p.charDBID].Seen = time.Now().Unix()
		f.dirty = true
		if f.Motto != "" {
			w.say(p, "<"+f.Tag+"> "+f.Motto)
		}
	}
	w.sendFaction(p)
	w.sendLands(p)
	w.wagonJoin(p)
}

func (w *World) realmLeave(p *Player) {
	if f := w.factionOf(p); f != nil {
		f.Members[p.charDBID].Seen = time.Now().Unix()
		f.dirty = true
	}
	delete(w.realm.holdups, p.InstanceID)
	w.wagonLeave(p)
}

// warKill credits a kill between factions at war, once in ten minutes a head.
func (w *World) warKill(killer, victim *Player) {
	f := w.factionOf(killer)
	if f == nil || !w.openFoes(killer, victim) {
		return
	}
	key, now := [2]int64{killer.charDBID, victim.charDBID}, time.Now().Unix()
	if now-w.realm.warKills[key] < 600 {
		return
	}
	w.realm.warKills[key] = now
	if war := f.Wars[w.realm.memberOf[victim.charDBID]]; war != nil {
		war.Kills++
	}
	w.earnRenown(killer, callArms, 15)
}

// payBox sends gold to a character through the market's box.
func (w *World) payBox(to int64, gold int, note string) {
	w.deal(nil, func(ch *db.MarketChange) (string, error) {
		ch.Box = append(ch.Box, db.BoxItem{CharID: to, Gold: gold, Note: note})
		return "", nil
	})
}
