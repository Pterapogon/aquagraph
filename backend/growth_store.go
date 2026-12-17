package main

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"

	"github.com/Pterapogon/aquagraph/backend/account"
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

type growthPhotoReference struct {
	key         string
	contentType string
}

func (s growthStore) findReadablePhoto(ctx context.Context, digest [32]byte, tankID, recordID int64) (growthPhotoReference, error) {
	var key, contentType sql.NullString
	err := s.tanks.db.QueryRowContext(ctx, `
		SELECT records.photo_key, records.photo_content_type
		FROM account_sessions AS session_row
		LEFT JOIN tanks ON tanks.id = ? AND tanks.deleted_at IS NULL
		  AND (tanks.owner_id = session_row.account_id OR tanks.visibility = 'public')
		LEFT JOIN growth_records AS records ON records.id = ? AND records.tank_id = tanks.id AND records.deleted_at IS NULL
		WHERE session_row.token_digest = ? AND session_row.expires_at > UTC_TIMESTAMP(6)
	`, tankID, recordID, digest[:]).Scan(&key, &contentType)
	if err == sql.ErrNoRows {
		return growthPhotoReference{}, account.ErrSession
	}
	if err != nil {
		return growthPhotoReference{}, err
	}
	if !key.Valid {
		return growthPhotoReference{}, tank.ErrNotFound
	}
	return growthPhotoReference{key: key.String, contentType: contentType.String}, nil
}

func (s growthStore) ListOwnedRecords(ctx context.Context, digest [32]byte, tankID int64) ([]growth.Entry, error) {
	return s.listRecords(ctx, digest, tankID, ownedTankScope)
}

func (s growthStore) ListPublicRecords(ctx context.Context, digest [32]byte, tankID int64) ([]growth.Entry, error) {
	return s.listRecords(ctx, digest, tankID, publicTankScope)
}

func (s growthStore) listRecords(ctx context.Context, digest [32]byte, tankID int64, scope string) ([]growth.Entry, error) {
	rows, err := s.tanks.db.QueryContext(ctx, `
		SELECT tanks.id, records.id, COALESCE(DATE_FORMAT(records.photographed_on, '%Y-%m-%d'), ''),
		       COALESCE(records.comment, '')
		FROM account_sessions
		LEFT JOIN tanks ON tanks.id = ? AND tanks.deleted_at IS NULL AND `+scope+`
		LEFT JOIN growth_records AS records ON records.tank_id = tanks.id AND records.deleted_at IS NULL
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
		ORDER BY records.photographed_on DESC, records.id DESC
	`, tankID, digest[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]growth.Entry, 0)
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, account.ErrSession
	}
	for {
		var foundTank, recordID sql.NullInt64
		var entry growth.Entry
		if err := rows.Scan(&foundTank, &recordID, &entry.PhotographedOn, &entry.Comment); err != nil {
			return nil, err
		}
		if !foundTank.Valid {
			return nil, tank.ErrNotFound
		}
		if recordID.Valid {
			entry.ID = recordID.Int64
			entries = append(entries, entry)
		}
		if !rows.Next() {
			return entries, rows.Err()
		}
	}
}

func (s growthStore) deleteOwnedRecord(ctx context.Context, digest [32]byte, tankID, recordID int64) error {
	result, err := s.tanks.db.ExecContext(ctx, `
		UPDATE growth_records AS record_row
		JOIN tanks ON tanks.id = record_row.tank_id
		JOIN account_sessions ON account_sessions.account_id = tanks.owner_id
		SET record_row.deleted_at = UTC_TIMESTAMP(6)
		WHERE record_row.id = ? AND tanks.id = ?
		  AND record_row.deleted_at IS NULL AND tanks.deleted_at IS NULL
		  AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, recordID, tankID, digest[:])
	return s.tanks.checkOwnedUpdate(ctx, digest, tankID, result, err)
}
