package server

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/blueavlo-hash/eraonline-server/internal/config"
	"github.com/blueavlo-hash/eraonline-server/internal/db"
	"github.com/blueavlo-hash/eraonline-server/internal/proto"
	"github.com/blueavlo-hash/eraonline-server/internal/seclog"
	"github.com/blueavlo-hash/eraonline-server/internal/session"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	d, err := db.Open(filepath.Join(t.TempDir(), "t.db"), 1)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	if err := d.CreateAccount(context.Background(), "alice", "correct"); err != nil {
		t.Fatal(err)
	}
	sec, _ := seclog.New("")
	return &Server{cfg: &config.Config{}, db: d, sec: sec, guard: newAuthGuard(),
		log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
		serverSecret: []byte("server-only"), tokens: map[string]*tokenEntry{}, conns: map[uint64]*Conn{}}
}

func login(t *testing.T, c net.Conn, user, pass string) (uint16, []byte) {
	t.Helper()
	w := proto.NewWriter(32)
	w.WriteStr(user)
	w.WriteStr(pass)
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write(proto.FramePreauth(proto.MsgAuthLogin, w.Bytes())); err != nil {
		t.Fatal(err)
	}
	typ, payload, err := proto.ReadPreAuthPacket(c)
	if err != nil {
		t.Fatal(err)
	}
	return typ, payload
}

func TestFailedLoginStaysAtLogin(t *testing.T) {
	s := testServer(t)
	client, srv := net.Pipe()
	defer client.Close()
	c := newConn(1, srv, s)
	done := make(chan error, 1)
	go func() { done <- c.doAuth(context.Background()) }()

	if typ, _ := login(t, client, "alice", "wrong"); typ != proto.MsgAuthFail {
		t.Fatalf("got 0x%04X for a wrong password", typ)
	}
	select {
	case err := <-done:
		t.Fatalf("login phase ended after a failure: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	if c.sess.GetState() == session.StateCharSelect || c.sess.AccountID != 0 {
		t.Fatal("failed login changed the session")
	}

	typ, payload := login(t, client, "alice", "correct")
	if typ != proto.MsgAuthOK {
		t.Fatalf("got 0x%04X for the right password", typ)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	r := proto.NewReader(payload)
	_, _ = r.ReadStr()
	key, err := r.ReadBytes(proto.HMACSize)
	if err != nil || string(key) != string(c.sess.SessionKey) {
		t.Fatal("client did not get the session key")
	}
}

func TestCharSelectNeedsAccount(t *testing.T) {
	s := testServer(t)
	client, srv := net.Pipe()
	defer client.Close()
	if err := newConn(1, srv, s).doCharSelect(context.Background()); err == nil {
		t.Fatal("char select ran without an account")
	}
}

func TestLockoutSurvivesReconnect(t *testing.T) {
	s := testServer(t)
	for i := 0; i < proto.AuthMaxAttempts+1; i++ {
		client, srv := net.Pipe()
		go newConn(uint64(i), srv, s).doAuth(context.Background())
		pass := "wrong"
		if i == proto.AuthMaxAttempts {
			pass = "correct" // locked out by now, even on a new connection
		}
		typ, payload := login(t, client, "alice", pass)
		if typ != proto.MsgAuthFail {
			t.Fatalf("attempt %d got in", i)
		}
		if i == proto.AuthMaxAttempts && !strings.Contains(string(payload), "Too many") {
			t.Fatalf("expected a lockout, got %q", payload)
		}
		client.Close()
	}
}

func TestAuthGuardExpires(t *testing.T) {
	g := newAuthGuard()
	now := time.Now()
	g.now = func() time.Time { return now }
	for i := 0; i < proto.AuthMaxAttempts; i++ {
		g.Fail("1.2.3.4")
	}
	if !g.Locked("1.2.3.4") || g.Locked("5.6.7.8") {
		t.Fatal("wrong IP locked")
	}
	now = now.Add(authLockout + time.Second)
	if g.Locked("1.2.3.4") {
		t.Fatal("lockout did not expire")
	}
	g.Prune()
	if len(g.fails) != 0 {
		t.Fatal("record not pruned")
	}
}

func TestHTTPLoginLockout(t *testing.T) {
	s := testServer(t)
	h := NewHTTPServer("", s.db, nil, s, s.guard, s.log, s.sec)
	code := 0
	for i := 0; i <= proto.AuthMaxAttempts; i++ {
		r := httptest.NewRequest("POST", "/api/auth/token", strings.NewReader(`{"username":"alice","password":"wrong"}`))
		r.Header.Set("X-Real-IP", strings.Repeat("9", i+1)) // forged; must not help
		rec := httptest.NewRecorder()
		h.handleAuthToken(rec, r)
		code = rec.Code
	}
	if code != 429 {
		t.Fatalf("status %d after too many failures, want 429", code)
	}
}
