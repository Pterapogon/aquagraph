package main

import (
	"context"
	"os"
	"path/filepath"

	"github.com/Pterapogon/aquagraph/backend/growth"
	"github.com/Pterapogon/aquagraph/backend/tank"
)

type growthStore struct {
	tanks          tankStore
	photoDirectory string
}

func (s growthStore) CreateOwnedRecord(ctx context.Context, digest [32]byte, tankID int64, draft growth.RecordDraft) (int64, error) {
	file, err := os.CreateTemp(s.photoDirectory, "record-*")
	if err != nil {
		return 0, err
	}
	committing := false
	defer func() {
		_ = file.Close()
		if !committing {
			_ = os.Remove(file.Name())
		}
	}()
	if _, err := file.Write(draft.Photo.Data); err != nil {
		return 0, err
	}
	if err := file.Sync(); err != nil {
		return 0, err
	}
	if err := file.Close(); err != nil {
		return 0, err
	}
	directory, err := os.Open(s.photoDirectory)
	if err != nil {
		return 0, err
	}
	err = directory.Sync()
	_ = directory.Close()
	if err != nil {
		return 0, err
	}

	tx, err := s.tanks.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO growth_records (tank_id, photographed_on, comment, photo_key, photo_content_type)
		SELECT tanks.id, ?, ?, ?, ?
		FROM tanks JOIN account_sessions ON tanks.owner_id = account_sessions.account_id
		WHERE tanks.id = ? AND tanks.deleted_at IS NULL
		  AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, draft.PhotographedOn, draft.Comment, filepath.Base(file.Name()), draft.Photo.ContentType, tankID, digest[:])
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count == 0 {
		if err := tx.Rollback(); err != nil {
			return 0, err
		}
		_, err := s.tanks.FindOwned(ctx, digest, tankID)
		if err != nil {
			return 0, err
		}
		return 0, tank.ErrNotFound
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	// A lost commit response can leave a committed row. Keep its photo in that case.
	committing = true
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
