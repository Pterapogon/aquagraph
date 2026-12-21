package main

import (
	"context"
	"database/sql"
	"encoding/json"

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
		INSERT INTO tank_components (tank_id, category, name, memo, kind, manufacturer, model, quantity, unit)
		SELECT tanks.id, ?, ?, ?, ?, ?, ?, ?, ?
		FROM tanks JOIN account_sessions ON tanks.owner_id = account_sessions.account_id
		WHERE tanks.id = ? AND tanks.deleted_at IS NULL
		  AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
	`, draft.Category, draft.Name, draft.Memo, draft.Kind, draft.Manufacturer, draft.Model, draft.Quantity, draft.Unit, tankID, digest[:])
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
	err = recordComponentChange(ctx, tx, tankID, componentID, "added", nil, &draft)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return componentID, nil
}

func (s tankStore) ListOwnedComponents(ctx context.Context, digest [32]byte, tankID int64) ([]tank.Component, error) {
	return s.listTankComponents(ctx, digest, tankID, ownedTankScope)
}

func (s tankStore) ListPublicComponents(ctx context.Context, digest [32]byte, tankID int64) ([]tank.Component, error) {
	return s.listTankComponents(ctx, digest, tankID, publicTankScope)
}

func (s tankStore) listTankComponents(ctx context.Context, digest [32]byte, tankID int64, scope string) ([]tank.Component, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT tanks.id, item.id, COALESCE(item.category, ''), COALESCE(item.name, ''), COALESCE(item.memo, ''),
        COALESCE(item.kind, ''), COALESCE(item.manufacturer, ''), COALESCE(item.model, ''), COALESCE(item.quantity, ''), COALESCE(item.unit, '')
		FROM account_sessions
		LEFT JOIN tanks ON tanks.id = ? AND tanks.deleted_at IS NULL AND `+scope+`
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
		if err := rows.Scan(&foundTank, &componentID, &component.Category, &component.Name, &component.Memo, &component.Kind, &component.Manufacturer, &component.Model, &component.Quantity, &component.Unit); err != nil {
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

func (s tankStore) UpdateOwnedComponent(ctx context.Context, digest [32]byte, tankID, componentID int64, draft tank.ComponentDraft) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	before, err := s.lockOwnedComponent(ctx, tx, digest, tankID, componentID)
	if err != nil {
		return err
	}
	if before == draft {
		return tx.Commit()
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE tank_components SET category = ?, name = ?, memo = ?, kind = ?, manufacturer = ?, model = ?, quantity = ?, unit = ? WHERE id = ? AND tank_id = ?
	`, draft.Category, draft.Name, draft.Memo, draft.Kind, draft.Manufacturer, draft.Model, draft.Quantity, draft.Unit, componentID, tankID); err != nil {
		return err
	}
	err = recordComponentChange(ctx, tx, tankID, componentID, "updated", &before, &draft)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s tankStore) lockOwnedComponent(ctx context.Context, tx *sql.Tx, digest [32]byte, tankID, componentID int64) (tank.ComponentDraft, error) {
	var before tank.ComponentDraft
	err := tx.QueryRowContext(ctx, `
		SELECT item.category, item.name, item.memo, item.kind, item.manufacturer, item.model, item.quantity, item.unit
		FROM tank_components AS item
		JOIN tanks ON tanks.id = item.tank_id
		JOIN account_sessions ON account_sessions.account_id = tanks.owner_id
		WHERE item.id = ? AND tanks.id = ? AND tanks.deleted_at IS NULL
		  AND account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
		FOR UPDATE
	`, componentID, tankID, digest[:]).Scan(&before.Category, &before.Name, &before.Memo, &before.Kind, &before.Manufacturer, &before.Model, &before.Quantity, &before.Unit)
	if err == sql.ErrNoRows {
		if err := tx.Rollback(); err != nil {
			return tank.ComponentDraft{}, err
		}
		_, err := s.FindOwned(ctx, digest, tankID)
		if err != nil {
			return tank.ComponentDraft{}, err
		}
		return tank.ComponentDraft{}, tank.ErrNotFound
	}
	if err != nil {
		return tank.ComponentDraft{}, err
	}
	return before, nil
}

func (s tankStore) DeleteOwnedComponent(ctx context.Context, digest [32]byte, tankID, componentID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	before, err := s.lockOwnedComponent(ctx, tx, digest, tankID, componentID)
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM tank_components WHERE id = ? AND tank_id = ?", componentID, tankID); err != nil {
		return err
	}
	err = recordComponentChange(ctx, tx, tankID, componentID, "removed", &before, nil)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s tankStore) ListOwnedComponentChanges(ctx context.Context, digest [32]byte, tankID int64) ([]tank.ComponentChange, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT tanks.id, change_row.component_id, COALESCE(change_row.action, ''),
		       COALESCE(DATE_FORMAT(change_row.changed_at, '%Y-%m-%dT%H:%i:%s.%fZ'), ''),
		       change_row.before_snapshot, change_row.after_snapshot
		FROM account_sessions
		LEFT JOIN tanks ON tanks.owner_id = account_sessions.account_id AND tanks.id = ? AND tanks.deleted_at IS NULL
		LEFT JOIN tank_component_changes AS change_row ON change_row.tank_id = tanks.id
          AND change_row.changed_at > UTC_TIMESTAMP(6) - INTERVAL 90 DAY
		WHERE account_sessions.token_digest = ? AND account_sessions.expires_at > UTC_TIMESTAMP(6)
		ORDER BY change_row.changed_at DESC, change_row.id DESC
	`, tankID, digest[:])
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	changes := make([]tank.ComponentChange, 0)
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, account.ErrSession
	}
	for {
		var foundTank, componentID sql.NullInt64
		var before, after []byte
		var change tank.ComponentChange
		if err := rows.Scan(&foundTank, &componentID, &change.Action, &change.ChangedAt, &before, &after); err != nil {
			return nil, err
		}
		if !foundTank.Valid {
			return nil, tank.ErrNotFound
		}
		if componentID.Valid {
			change.ComponentID = componentID.Int64
			if before != nil {
				if err := json.Unmarshal(before, &change.Before); err != nil {
					return nil, err
				}
			}
			if after != nil {
				if err := json.Unmarshal(after, &change.After); err != nil {
					return nil, err
				}
			}
			changes = append(changes, change)
		}
		if !rows.Next() {
			return changes, rows.Err()
		}
	}
}

func recordComponentChange(ctx context.Context, tx *sql.Tx, tankID, componentID int64, action string, before, after *tank.ComponentDraft) error {
	var snapshots [2]any
	for i, draft := range []*tank.ComponentDraft{before, after} {
		if draft != nil {
			data, err := json.Marshal(draft)
			if err != nil {
				return err
			}
			snapshots[i] = string(data)
		}
	}
	_, err := tx.ExecContext(ctx, `
 INSERT INTO tank_component_changes (tank_id, component_id, action, before_snapshot, after_snapshot)
 VALUES (?, ?, ?, ?, ?)`, tankID, componentID, action, snapshots[0], snapshots[1])
	return err
}
