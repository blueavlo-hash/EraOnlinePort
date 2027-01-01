package db

import (
	"context"
	"database/sql"
)

// PetData is an animal a character keeps.
type PetData struct {
	Species             int // NPC index
	Name                string
	Level, XP, HP       int
	Out, Stay, Peaceful bool
	DownUntil           int64 // unix time it has recovered, if it was beaten
}

func (db *DB) loadPets(ctx context.Context, c *CharData) error {
	rows, err := db.sql.QueryContext(ctx,
		`SELECT species, name, level, xp, hp, is_out, stay, peaceful, down_until FROM pets WHERE character_id=? ORDER BY slot`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		p := &PetData{}
		if err := rows.Scan(&p.Species, &p.Name, &p.Level, &p.XP, &p.HP, &p.Out, &p.Stay, &p.Peaceful, &p.DownUntil); err != nil {
			return err
		}
		c.Pets = append(c.Pets, p)
	}
	return rows.Err()
}

func savePets(ctx context.Context, tx *sql.Tx, c *CharData) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM pets WHERE character_id=?`, c.ID); err != nil {
		return err
	}
	for i, p := range c.Pets {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO pets (character_id, slot, species, name, level, xp, hp, is_out, stay, peaceful, down_until) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
			c.ID, i, p.Species, p.Name, p.Level, p.XP, p.HP, p.Out, p.Stay, p.Peaceful, p.DownUntil); err != nil {
			return err
		}
	}
	return nil
}
