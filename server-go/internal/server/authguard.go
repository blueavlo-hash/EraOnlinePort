package server

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/proto"
	"github.com/blueavlo-hash/eraonline-server/internal/seclog"
)

// authGuard counts failed logins per IP across the game port and the HTTP API,
// so reconnecting or switching ports does not reset the limit.
type authGuard struct {
	mu    sync.Mutex
	now   func() time.Time
	fails map[string]*authFails
}

type authFails struct {
	count       int
	last        time.Time
	lockedUntil time.Time
}

const authLockout = proto.AuthLockoutSeconds * time.Second

func newAuthGuard() *authGuard {
	return &authGuard{now: time.Now, fails: make(map[string]*authFails)}
}

// Locked reports whether ip must wait before trying again.
func (g *authGuard) Locked(ip string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	f := g.fails[ip]
	return f != nil && g.now().Before(f.lockedUntil)
}

// Fail records a failed login and returns the attempt count and whether it
// triggered a lockout.
func (g *authGuard) Fail(ip string) (int, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	f := g.fails[ip]
	if f == nil || now.Sub(f.last) > authLockout {
		f = &authFails{}
		g.fails[ip] = f
	}
	f.count++
	f.last = now
	if f.count < proto.AuthMaxAttempts {
		return f.count, false
	}
	n := f.count
	f.count = 0
	f.lockedUntil = now.Add(authLockout)
	return n, true
}

// Success clears the record for ip.
func (g *authGuard) Success(ip string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.fails, ip)
}

// Prune drops records that no longer matter.
func (g *authGuard) Prune() {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	for ip, f := range g.fails {
		if now.After(f.lockedUntil) && now.Sub(f.last) > authLockout {
			delete(g.fails, ip)
		}
	}
}

// guardIP is the address login limits apply to. X-Real-IP is only believed from
// a local proxy; the API port is public, so anyone else could forge it.
func guardIP(r *http.Request) string {
	direct := seclog.ExtractIP(r.RemoteAddr)
	if ip := net.ParseIP(direct); ip != nil && ip.IsLoopback() {
		if fwd := r.Header.Get("X-Real-IP"); fwd != "" {
			return fwd
		}
	}
	return direct
}
