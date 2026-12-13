package tank

import "context"

type OwnEditor interface {
	UpdateOwned(ctx context.Context, digest [32]byte, id int64, draft Draft) error
}

type Editing struct {
	Tanks OwnEditor
}

func (e Editing) Update(ctx context.Context, digest [32]byte, id int64, draft Draft) error {
	draft, err := draft.validated()
	if err != nil {
		return err
	}
	return e.Tanks.UpdateOwned(ctx, digest, id, draft)
}
