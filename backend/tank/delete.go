package tank

import "context"

type OwnDeleter interface {
	DeleteOwned(ctx context.Context, digest [32]byte, id int64) error
}
