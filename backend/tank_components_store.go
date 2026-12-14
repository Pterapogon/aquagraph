package main

import (
	"context"
	"database/sql"

	"github.com/Pterapogon/aquagraph/backend/account"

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

func (s tankStore) ListOwnedComponents(ctx context.Context, digest [32]byte, tankID int64) ([]tank.Component, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT tanks.id, item.id, COALESCE(item.category, ''), COALESCE(item.name, ''), COALESCE(item.memo, '')
		FROM account_sessions
		LEFT JOIN tanks ON tanks.owner_id = account_sessions.account_id AND tanks.id = ? AND tanks.deleted_at IS NULL
		LEFT JOIN tank_components AS item ON item.tank_id = tanks.id
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
		ORDER BY item.category, item.id
	`, tankID, digest[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	components := make([]tank.Component, 0)
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, account.ErrSession
	}
	for {
		var foundTank, componentID sql.NullInt64
		var component tank.Component
		if err := rows.Scan(&foundTank, &componentID, &component.Category, &component.Name, &component.Memo); err != nil {
			return nil, err
		}
		if !foundTank.Valid {
			return nil, tank.ErrNotFound
		}
		if componentID.Valid {
			component.ID = componentID.Int64
			components = append(components, component)
		}
		if !rows.Next() {
			return components, rows.Err()
		}
	}
}
