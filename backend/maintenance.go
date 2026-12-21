package main

import (
	"context"
	"database/sql"
	"log"
	"time"
)

func runDaily(db *sql.DB) {
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		if err := maintain(ctx, db); err != nil {
			log.Printf("daily maintenance failed: %v", err)
		}
		cancel()
		<-ticker.C
	}
}

func maintain(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, "DELETE FROM tank_component_changes WHERE changed_at <= UTC_TIMESTAMP(6) - INTERVAL 90 DAY")
	if err != nil {
		return err
	}
	return purgeDeleted(ctx, db)
}
