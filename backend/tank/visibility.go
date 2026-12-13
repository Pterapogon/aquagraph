package tank

import "context"

type OwnVisibilityWriter interface {
	SetOwnedVisibility(ctx context.Context, digest [32]byte, id int64, visibility string) error
}

type VisibilityChange struct {
	Tanks OwnVisibilityWriter
}

func (c VisibilityChange) Update(ctx context.Context, digest [32]byte, id int64, visibility string) error {
	if visibility != "public" && visibility != "private" {
		return ErrInvalid
	}
	return c.Tanks.SetOwnedVisibility(ctx, digest, id, visibility)
}
