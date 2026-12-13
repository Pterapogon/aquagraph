package tank

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("tank not found")

var japanTime = time.FixedZone("JST", 9*60*60)

type Detail struct {
	Summary
	Description string `json:"description"`
	StartedOn   string `json:"startedOn"`
	Size        *Size  `json:"size"`
}

type OwnDetailReader interface {
	FindOwned(ctx context.Context, digest [32]byte, id int64) (Detail, error)
}

// ElapsedDays counts date boundaries in Japan, independent of server time.
func ElapsedDays(startedOn string, now time.Time) (int64, error) {
	start, err := time.Parse(time.DateOnly, startedOn)
	if err != nil {
		return 0, err
	}
	year, month, day := now.In(japanTime).Date()
	today := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	return (today.Unix() - start.Unix()) / 86400, nil
}
