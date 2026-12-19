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
	width, depth, height := tankDimensions(draft.Size)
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

const (
	ownedTankScope  = "tanks.owner_id = account_sessions.account_id"
	publicTankScope = "tanks.visibility = 'public'"
)

func (s tankStore) ListOwned(ctx context.Context, digest [32]byte) ([]tank.ListEntry, error) {
	return s.listTanks(ctx, digest, ownedTankScope)
}

func (s tankStore) ListPublic(ctx context.Context, digest [32]byte) ([]tank.ListEntry, error) {
	return s.listTanks(ctx, digest, publicTankScope)
}

// scope is a fixed SQL predicate supplied by the repository methods.
func (s tankStore) listTanks(ctx context.Context, digest [32]byte, scope string) ([]tank.ListEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT tanks.id, COALESCE(tanks.name, ''), COALESCE(tanks.water_type, ''), COALESCE(tanks.visibility, ''),
		       COALESCE(DATE_FORMAT(tanks.started_on, '%Y-%m-%d'), ''),
		       (SELECT records.id FROM growth_records AS records
		        WHERE records.tank_id = tanks.id AND records.deleted_at IS NULL
		        ORDER BY records.photographed_on DESC, records.id DESC LIMIT 1)
		FROM account_sessions LEFT JOIN tanks ON tanks.deleted_at IS NULL AND `+scope+`
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
		ORDER BY tanks.id DESC
	`, digest[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tanks := make([]tank.ListEntry, 0)
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, account.ErrSession
	}
	for {
		var id sql.NullInt64
		var entry tank.ListEntry
		if err := rows.Scan(&id, &entry.Name, &entry.WaterType, &entry.Visibility, &entry.StartedOn, &entry.LatestRecordID); err != nil {
			return nil, err
		}
		if id.Valid {
			entry.ID = id.Int64
			tanks = append(tanks, entry)
		}
		if !rows.Next() {
			return tanks, rows.Err()
		}
	}
}

func (s tankStore) FindOwned(ctx context.Context, digest [32]byte, id int64) (tank.Detail, error) {
	return s.findTank(ctx, digest, id, ownedTankScope)
}

func (s tankStore) FindPublic(ctx context.Context, digest [32]byte, id int64) (tank.Detail, error) {
	return s.findTank(ctx, digest, id, publicTankScope)
}

func (s tankStore) findTank(ctx context.Context, digest [32]byte, id int64, scope string) (tank.Detail, error) {
	var detail tank.Detail
	var tankID sql.NullInt64
	var width, depth, height sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `
		SELECT tanks.id, COALESCE(tanks.name, ''), COALESCE(tanks.water_type, ''),
		       COALESCE(tanks.visibility, ''), COALESCE(tanks.description, ''),
		       COALESCE(DATE_FORMAT(tanks.started_on, '%Y-%m-%d'), ''),
		       tanks.width_cm, tanks.depth_cm, tanks.height_cm
		FROM account_sessions
		LEFT JOIN tanks ON tanks.id = ? AND tanks.deleted_at IS NULL AND `+scope+`
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, id, digest[:]).Scan(
		&tankID, &detail.Name, &detail.WaterType, &detail.Visibility,
		&detail.Description, &detail.StartedOn, &width, &depth, &height,
	)
	if err == sql.ErrNoRows {
		return tank.Detail{}, account.ErrSession
	}
	if err != nil {
		return tank.Detail{}, err
	}
	if !tankID.Valid {
		return tank.Detail{}, tank.ErrNotFound
	}
	detail.ID = tankID.Int64
	if width.Valid && depth.Valid && height.Valid {
		detail.Size = &tank.Size{WidthCM: width.Float64, DepthCM: depth.Float64, HeightCM: height.Float64}
	}
	return detail, nil
}

func tankDimensions(size *tank.Size) (width, depth, height any) {
	if size == nil {
		return nil, nil, nil
	}
	return size.WidthCM, size.DepthCM, size.HeightCM
}

func (s tankStore) UpdateOwned(ctx context.Context, digest [32]byte, id int64, draft tank.Draft) error {
	width, depth, height := tankDimensions(draft.Size)
	result, err := s.db.ExecContext(ctx, `
		UPDATE tanks JOIN account_sessions ON tanks.owner_id = account_sessions.account_id
		SET tanks.name = ?, tanks.description = ?, tanks.water_type = ?, tanks.started_on = ?,
		    tanks.width_cm = ?, tanks.depth_cm = ?, tanks.height_cm = ?
		WHERE tanks.id = ? AND tanks.deleted_at IS NULL AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, draft.Name, draft.Description, draft.WaterType, draft.StartedOn, width, depth, height, id, digest[:])
	return s.checkOwnedUpdate(ctx, digest, id, result, err)
}

func (s tankStore) SetOwnedVisibility(ctx context.Context, digest [32]byte, id int64, visibility string) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE tanks JOIN account_sessions ON tanks.owner_id = account_sessions.account_id
		SET tanks.visibility = ?
		WHERE tanks.id = ? AND tanks.deleted_at IS NULL AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, visibility, id, digest[:])
	return s.checkOwnedUpdate(ctx, digest, id, result, err)
}

func (s tankStore) checkOwnedUpdate(ctx context.Context, digest [32]byte, id int64, result sql.Result, err error) error {
	if err != nil {
		return err
	}
	matched, err := result.RowsAffected()
	if err != nil || matched > 0 {
		return err
	}
	_, err = s.FindOwned(ctx, digest, id)
	if err != nil {
		return err
	}
	return tank.ErrNotFound
}

func (s tankStore) DeleteOwned(ctx context.Context, digest [32]byte, id int64) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE tanks JOIN account_sessions ON tanks.owner_id = account_sessions.account_id
		SET tanks.deleted_at = UTC_TIMESTAMP(6)
		WHERE tanks.id = ? AND tanks.deleted_at IS NULL
		  AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, id, digest[:])
	return s.checkOwnedUpdate(ctx, digest, id, result, err)
}
