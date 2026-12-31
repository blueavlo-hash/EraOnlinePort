package db

import (
	"context"
	"sync"
	"testing"
)

func TestConnectionSettings(t *testing.T) {
	d, err := Open(t.TempDir()+"/t.db", 4)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for pragma, want := range map[string]string{"journal_mode": "wal", "busy_timeout": "5000", "foreign_keys": "1"} {
		var got string
		if err := d.sql.QueryRow("PRAGMA " + pragma).Scan(&got); err != nil || got != want {
			t.Errorf("%s = %q, want %q (%v)", pragma, got, want, err)
		}
	}
}

// Everyone saving and loading at once must not fail with a locked database.
func TestConcurrentSaves(t *testing.T) {
	d, err := Open(t.TempDir()+"/t.db", 4)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		name := "user" + string(rune('a'+i))
		if err := d.CreateAccount(ctx, name, "password1"); err != nil {
			t.Fatal(err)
		}
		acc, err := d.VerifyAccount(ctx, name, "password1")
		if err != nil {
			t.Fatal(err)
		}
		if err := d.CreateChar(ctx, acc.ID, name, 1, 1, 1, 81, 50, 49); err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for n := 0; n < 10; n++ {
				c, err := d.LoadChar(ctx, acc.ID, name)
				if err == nil {
					err = d.SaveChar(ctx, c)
				}
				if err != nil {
					t.Error(err)
					return
				}
			}
		}()
	}
	wg.Wait()
}
