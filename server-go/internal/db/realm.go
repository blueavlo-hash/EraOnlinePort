package db

import (
	"context"
	"fmt"
)

// The realm is what belongs to no single character: factions, lands, wagons and
// the packs on people's backs. Each is one row of JSON, written by the world.
const realmSchema = `
CREATE TABLE IF NOT EXISTS realm (
    kind TEXT NOT NULL,
    id   TEXT NOT NULL,
    data TEXT NOT NULL,
    PRIMARY KEY (kind, id)
);
`

// RealmRow is one of them. Empty Data removes it.
type RealmRow struct{ Kind, ID, Data string }

// SaveRealm writes rows together with the characters they were traded with, so a
// crash can never leave the same thing in two places, or in none.
func (db *DB) SaveRealm(ctx context.Context, chars []*CharData, rows []RealmRow) error {
	tx, err := db.sql.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	for _, c := range chars {
		if err := saveChar(ctx, tx, c); err != nil {
			return err
		}
	}
	for _, r := range rows {
		if r.Data == "" {
			_, err = tx.ExecContext(ctx, `DELETE FROM realm WHERE kind=? AND id=?`, r.Kind, r.ID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT OR REPLACE INTO realm (kind, id, data) VALUES (?,?,?)`, r.Kind, r.ID, r.Data)
		}
		if err != nil {
			return fmt.Errorf("%s %s: %w", r.Kind, r.ID, err)
		}
	}
	return tx.Commit()
}

// LoadRealm returns every row, and the ids of the characters that still exist.
func (db *DB) LoadRealm(ctx context.Context) ([]RealmRow, map[int64]bool, error) {
	rows, err := db.sql.QueryContext(ctx, `SELECT kind, id, data FROM realm`)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []RealmRow
	for rows.Next() {
		var r RealmRow
		if err := rows.Scan(&r.Kind, &r.ID, &r.Data); err != nil {
			return nil, nil, err
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	ids, err := db.sql.QueryContext(ctx, `SELECT id FROM characters`)
	if err != nil {
		return nil, nil, err
	}
	defer ids.Close()
	alive := map[int64]bool{}
	for ids.Next() {
		var id int64
		if err := ids.Scan(&id); err != nil {
			return nil, nil, err
		}
		alive[id] = true
	}
	return out, alive, ids.Err()
}
