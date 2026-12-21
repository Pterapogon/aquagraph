package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
)

const photoDirectory = "/var/lib/aquagraph/photos"

func purgeDeleted(ctx context.Context, db *sql.DB) error {
	root, err := os.OpenRoot(photoDirectory)
	if err != nil {
		return err
	}
	defer root.Close()
	for {
		removed, err := purgeRecord(ctx, db, root)
		if err != nil {
			return err
		}
		if !removed {
			break
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Use one fixed cutoff for all dependent rows, even across a date boundary.
	var cutoff string
	if err := tx.QueryRowContext(ctx, "SELECT UTC_TIMESTAMP(6) - INTERVAL 30 DAY").Scan(&cutoff); err != nil {
		return err
	}
	const eligible = ` WHERE tanks.deleted_at <= ? AND NOT EXISTS
 (SELECT 1 FROM growth_records WHERE growth_records.tank_id = tanks.id)`
	for _, query := range []string{
		"DELETE c FROM tank_component_changes c JOIN tanks ON tanks.id = c.tank_id",
		"DELETE c FROM tank_components c JOIN tanks ON tanks.id = c.tank_id",
		"DELETE FROM tanks",
	} {
		if _, err := tx.ExecContext(ctx, query+eligible, cutoff); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func purgeRecord(ctx context.Context, db *sql.DB, root *os.Root) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	var id int64
	var key string
	err = tx.QueryRowContext(ctx, `
 SELECT r.id,r.photo_key FROM growth_records r JOIN tanks t ON t.id=r.tank_id
 WHERE r.deleted_at <= UTC_TIMESTAMP(6) - INTERVAL 30 DAY
 OR t.deleted_at <= UTC_TIMESTAMP(6) - INTERVAL 30 DAY
 ORDER BY r.id LIMIT 1 FOR UPDATE`).Scan(&id, &key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if filepath.Base(key) != key || !filepath.IsLocal(key) {
		return false, errors.New("invalid photo key")
	}
	// A previous attempt may have removed the file before the transaction committed.
	if err := root.Remove(key); err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM growth_records WHERE id = ?", id); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
