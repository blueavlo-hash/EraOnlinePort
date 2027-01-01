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

// A database from before Herbalism refuses skills above 28. Opening it must lift
// that and keep everything.
func TestOldSkillsTable(t *testing.T) {
	path := t.TempDir() + "/old.db"
	d, err := Open(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = d.CreateAccount(ctx, "old", "password1"); err != nil {
		t.Fatal(err)
	}
	acc, _ := d.VerifyAccount(ctx, "old", "password1")
	if err = d.CreateChar(ctx, acc.ID, "Old", 1, 1, 1, 81, 50, 49); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`DROP TABLE skills`,
		`CREATE TABLE skills (character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
			skill_id INTEGER NOT NULL CHECK (skill_id BETWEEN 1 AND 28), level INTEGER NOT NULL DEFAULT 0,
			xp INTEGER NOT NULL DEFAULT 0, PRIMARY KEY (character_id, skill_id))`,
		`INSERT INTO skills SELECT id, 21, 77, 5 FROM characters`,
		`PRAGMA foreign_keys = OFF`,
		`INSERT INTO skills VALUES(999, 3, 9, 1)`, // a character deleted long ago
		`PRAGMA foreign_keys = ON`,
	} {
		if _, err = d.sql.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()
	for i := 0; i < 2; i++ { // opening twice changes nothing more
		if d, err = Open(path, 1); err != nil {
			t.Fatal(err)
		}
		c, err := d.LoadChar(ctx, acc.ID, "Old")
		if err != nil || c.Skills[21] == nil || c.Skills[21].Level != 77 || c.Skills[21].XP != 5 {
			t.Fatalf("lost a skill: %v %v", c, err)
		}
		c.Skills[29] = &SkillSlot{SkillID: 29, Level: 12}
		if err = d.SaveChar(ctx, c); err != nil {
			t.Fatal(err)
		}
		if c, _ = d.LoadChar(ctx, acc.ID, "Old"); c.Skills[29] == nil || c.Skills[29].Level != 12 {
			t.Fatal("new skill not saved")
		}
		var left, on int
		d.sql.QueryRow(`SELECT count(*) FROM skills WHERE character_id = 999`).Scan(&left)
		d.sql.QueryRow(`PRAGMA foreign_keys`).Scan(&on)
		if left != 1 || on != 1 {
			t.Fatalf("leftover rows %d, foreign keys %d", left, on)
		}
		d.Close()
	}
}

// What is worn is kept apart from the bag, and the bag keeps its places.
func TestWornIsSaved(t *testing.T) {
	d, err := Open(t.TempDir()+"/t.db", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	ctx := context.Background()
	if err := d.CreateAccount(ctx, "worn", "password1"); err != nil {
		t.Fatal(err)
	}
	acc, _ := d.VerifyAccount(ctx, "worn", "password1")
	if err := d.CreateChar(ctx, acc.ID, "Worn", 1, 1, 1, 81, 50, 49); err != nil {
		t.Fatal(err)
	}
	c, err := d.LoadChar(ctx, acc.ID, "Worn")
	if err != nil || c.Inventory[0] == nil || !c.Inventory[0].Equipped {
		t.Fatal("no starting weapon", err)
	}
	c.Inventory[BagSlots] = c.Inventory[0]
	c.Inventory[BagSlots].Enchant = 18
	c.Inventory[0] = nil
	c.Inventory[19] = &InventorySlot{Slot: 3, ObjIndex: 29, Amount: 7} // the index is what counts
	c.Inventory[InvSlots-1] = &InventorySlot{ObjIndex: 119, Amount: 1}
	for n := 0; n < 2; n++ {
		if err := d.SaveChar(ctx, c); err != nil {
			t.Fatal(err)
		}
		if c, err = d.LoadChar(ctx, acc.ID, "Worn"); err != nil {
			t.Fatal(err)
		}
		a, b, z := c.Inventory[BagSlots], c.Inventory[19], c.Inventory[InvSlots-1]
		if a == nil || a.Enchant != 18 || !a.Equipped || b == nil || b.Amount != 7 || b.Equipped || z == nil || z.ObjIndex != 119 || c.Inventory[0] != nil {
			t.Fatalf("%+v %+v %+v", a, b, z)
		}
	}
}
