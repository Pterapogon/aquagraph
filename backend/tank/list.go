package tank

import "context"

type Summary struct {
	ID         int64  `json:"id,string"`
	Name       string `json:"name"`
	WaterType  string `json:"waterType"`
	Visibility string `json:"visibility"`
}

type OwnListReader interface {
	ListOwned(ctx context.Context, sessionDigest [32]byte) ([]Summary, error)
}
