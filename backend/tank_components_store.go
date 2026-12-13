package main

import (
	"context"

	"github.com/Pterapogon/aquagraph/backend/tank"
)

func (s tankStore) AddOwnedComponent(ctx context.Context, digest [32]byte, tankID int64, draft tank.ComponentDraft) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
		INSERT INTO tank_components (tank_id, category, name, memo)
		SELECT tanks.id, ?, ?, ?
		FROM tanks JOIN account_sessions ON tanks.owner_id = account_sessions.account_id
		WHERE tanks.id = ? AND tanks.deleted_at IS NULL
		  AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, draft.Category, draft.Name, draft.Memo, tankID, digest[:])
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
		_, err := s.FindOwned(ctx, digest, tankID)
		if err != nil {
			return 0, err
		}
		return 0, tank.ErrNotFound
	}
	componentID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO tank_component_changes (tank_id, component_id, action, before_snapshot, after_snapshot)
		VALUES (?, ?, 'added', NULL, JSON_OBJECT('category', ?, 'name', ?, 'memo', ?))
	`, tankID, componentID, draft.Category, draft.Name, draft.Memo)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return componentID, nil
}
