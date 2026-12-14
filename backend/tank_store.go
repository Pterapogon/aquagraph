package main

import (
	"context"
	"database/sql"

	"github.com/Pterapogon/aquagraph/backend/account"
	"github.com/Pterapogon/aquagraph/backend/tank"
)

type tankStore struct {
	db *sql.DB
}

func (s tankStore) CreatePrivate(ctx context.Context, digest [32]byte, draft tank.Draft) (int64, error) {
	var width, depth, height any
	if size := draft.Size; size != nil {
		width, depth, height = size.WidthCM, size.DepthCM, size.HeightCM
	}
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO tanks (owner_id, name, description, water_type, started_on, width_cm, depth_cm, height_cm, visibility)
		SELECT account_id, ?, ?, ?, ?, ?, ?, ?, 'private'
		FROM account_sessions WHERE token_digest = ? AND expires_at > UTC_TIMESTAMP(6)
	`, draft.Name, draft.Description, draft.WaterType, draft.StartedOn, width, depth, height, digest[:])
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count == 0 {
		return 0, account.ErrSession
	}
	return result.LastInsertId()
}
