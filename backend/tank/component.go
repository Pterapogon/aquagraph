package tank

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

var ErrInvalidComponent = errors.New("invalid tank component")

type ComponentDraft struct {
	Category string `json:"category"`
	Name     string `json:"name"`
	Memo     string `json:"memo"`
}

type ComponentAdder interface {
	AddOwnedComponent(ctx context.Context, digest [32]byte, tankID int64, draft ComponentDraft) (int64, error)
}

type ComponentAddition struct {
	Tanks ComponentAdder
}

func (a ComponentAddition) Add(ctx context.Context, digest [32]byte, tankID int64, draft ComponentDraft) (int64, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Memo = strings.TrimSpace(draft.Memo)
	if draft.Name == "" || utf8.RuneCountInString(draft.Name) > 100 ||
		strings.ContainsFunc(draft.Name, unicode.IsControl) || utf8.RuneCountInString(draft.Memo) > 1000 {
		return 0, ErrInvalidComponent
	}
	switch draft.Category {
	case "equipment", "livestock", "plant", "coral", "hardscape":
		return a.Tanks.AddOwnedComponent(ctx, digest, tankID, draft)
	default:
		return 0, ErrInvalidComponent
	}
}

type Component struct {
	ID int64 `json:"id,string"`
	ComponentDraft
}

type OwnComponentsReader interface {
	ListOwnedComponents(ctx context.Context, digest [32]byte, tankID int64) ([]Component, error)
}
