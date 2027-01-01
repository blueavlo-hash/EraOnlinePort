package db

import "context"

const marketSchema = `
-- Drawings a character has learned.
CREATE TABLE IF NOT EXISTS recipes (
    character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    recipe       INTEGER NOT NULL,
    PRIMARY KEY (character_id, recipe)
);

-- Animals a character keeps.
CREATE TABLE IF NOT EXISTS pets (
    character_id INTEGER NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    slot         INTEGER NOT NULL,
    species      INTEGER NOT NULL,
    name         TEXT    NOT NULL,
    level        INTEGER NOT NULL DEFAULT 1,
    xp           INTEGER NOT NULL DEFAULT 0,
    hp           INTEGER NOT NULL DEFAULT 1,
    is_out       INTEGER NOT NULL DEFAULT 0,
    stay         INTEGER NOT NULL DEFAULT 0,
    peaceful     INTEGER NOT NULL DEFAULT 0,
    down_until   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (character_id, slot)
);

-- The market: things for sale, auctions, and standing offers to buy. The goods
-- of a sale and the gold of an offer are held here, not by the character.
CREATE TABLE IF NOT EXISTS market (
    id          INTEGER PRIMARY KEY,
    kind        INTEGER NOT NULL,  -- 0 sale, 1 auction, 2 offer to buy
    owner_id    INTEGER NOT NULL,
    owner       TEXT    NOT NULL,
    obj_index   INTEGER NOT NULL,
    enchant     INTEGER NOT NULL DEFAULT 0,
    amount      INTEGER NOT NULL,
    price       INTEGER NOT NULL,  -- each; for an auction, the whole lot: first bid, then highest bid
    buyout      INTEGER NOT NULL DEFAULT 0,
    bidder_id   INTEGER NOT NULL DEFAULT 0,
    bidder      TEXT    NOT NULL DEFAULT '',
    tax         INTEGER NOT NULL DEFAULT 0,  -- per thousand, fixed when listed
    expires     INTEGER NOT NULL
);

-- Goods and gold waiting to be collected.
CREATE TABLE IF NOT EXISTS market_box (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    character_id INTEGER NOT NULL,
    obj_index    INTEGER NOT NULL DEFAULT 0,
    enchant      INTEGER NOT NULL DEFAULT 0,
    amount       INTEGER NOT NULL DEFAULT 0,
    gold         INTEGER NOT NULL DEFAULT 0,
    note         TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS market_box_owner ON market_box(character_id);

CREATE TABLE IF NOT EXISTS market_sales (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    obj_index INTEGER NOT NULL,
    enchant   INTEGER NOT NULL DEFAULT 0,
    amount    INTEGER NOT NULL,
    price     INTEGER NOT NULL,  -- each
    sold_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX IF NOT EXISTS market_sales_obj ON market_sales(obj_index, enchant, id);
`

// Listing is one entry on the market.
type Listing struct {
	ID                        int64
	Kind                      int
	OwnerID                   int64
	Owner                     string
	ObjIndex, Enchant, Amount int
	Price, Buyout             int
	BidderID                  int64
	Bidder                    string
	Tax                       int
	Expires                   int64
}

// BoxItem is something waiting for a character: goods, gold, or both.
type BoxItem struct {
	ID                        int64
	CharID                    int64
	ObjIndex, Enchant, Amount int
	Gold                      int
	Note                      string
}

// Sale is a finished deal, kept for the price history.
type Sale struct{ ObjIndex, Enchant, Amount, Price int }

// MarketChange is everything one deal changes.
type MarketChange struct {
	Put    []*Listing
	Remove []int64
	Box    []BoxItem
	Taken  []int64 // box entries collected
	Sales  []Sale
}

// SaveMarket writes a deal and the character who made it in one go, so a crash
// can never leave the same thing in two places, or in none. c may be nil.
func (db *DB) SaveMarket(ctx context.Context, c *CharData, ch *MarketChange) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	if c != nil {
		if err := saveChar(ctx, tx, c); err != nil {
			return err
		}
	}
	for _, l := range ch.Put {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO market
			(id, kind, owner_id, owner, obj_index, enchant, amount, price, buyout, bidder_id, bidder, tax, expires)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			l.ID, l.Kind, l.OwnerID, l.Owner, l.ObjIndex, l.Enchant, l.Amount, l.Price, l.Buyout, l.BidderID, l.Bidder, l.Tax, l.Expires); err != nil {
			return err
		}
	}
	for _, id := range ch.Remove {
		if _, err := tx.ExecContext(ctx, `DELETE FROM market WHERE id=?`, id); err != nil {
			return err
		}
	}
	for _, b := range ch.Box {
		if _, err := tx.ExecContext(ctx, `INSERT INTO market_box (character_id, obj_index, enchant, amount, gold, note) VALUES (?,?,?,?,?,?)`,
			b.CharID, b.ObjIndex, b.Enchant, b.Amount, b.Gold, b.Note); err != nil {
			return err
		}
	}
	for _, id := range ch.Taken {
		if _, err := tx.ExecContext(ctx, `DELETE FROM market_box WHERE id=?`, id); err != nil {
			return err
		}
	}
	for _, s := range ch.Sales {
		if _, err := tx.ExecContext(ctx, `INSERT INTO market_sales (obj_index, enchant, amount, price) VALUES (?,?,?,?)`,
			s.ObjIndex, s.Enchant, s.Amount, s.Price); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// LoadMarket returns every listing.
func (db *DB) LoadMarket(ctx context.Context) ([]*Listing, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT id, kind, owner_id, owner, obj_index, enchant, amount, price, buyout, bidder_id, bidder, tax, expires FROM market`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Listing
	for rows.Next() {
		l := &Listing{}
		if err := rows.Scan(&l.ID, &l.Kind, &l.OwnerID, &l.Owner, &l.ObjIndex, &l.Enchant, &l.Amount, &l.Price, &l.Buyout, &l.BidderID, &l.Bidder, &l.Tax, &l.Expires); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// LoadBox returns what is waiting for a character, oldest first.
func (db *DB) LoadBox(ctx context.Context, charID int64) ([]BoxItem, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT id, character_id, obj_index, enchant, amount, gold, note FROM market_box WHERE character_id=? ORDER BY id LIMIT 200`, charID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []BoxItem
	for rows.Next() {
		var b BoxItem
		if err := rows.Scan(&b.ID, &b.CharID, &b.ObjIndex, &b.Enchant, &b.Amount, &b.Gold, &b.Note); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// PriceHistory returns the average price each over the last 20 deals in an
// item, and how many deals there were.
func (db *DB) PriceHistory(ctx context.Context, obj, enchant int) (avg, deals int, err error) {
	err = db.sql.QueryRowContext(ctx, `SELECT COALESCE(SUM(price*amount)/SUM(amount),0), COUNT(*) FROM
		(SELECT price, amount FROM market_sales WHERE obj_index=? AND enchant=? ORDER BY id DESC LIMIT 20)`, obj, enchant).Scan(&avg, &deals)
	return
}

func (db *DB) loadRecipes(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx, `SELECT recipe FROM recipes WHERE character_id=?`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	c.Recipes = map[int]bool{}
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return err
		}
		c.Recipes[id] = true
	}
	return rows.Err()
}
