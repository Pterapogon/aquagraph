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
	draft, err := draft.validated()
	if err != nil {
		return 0, err
	}
	return a.Tanks.AddOwnedComponent(ctx, digest, tankID, draft)
}

func (draft ComponentDraft) validated() (ComponentDraft, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Memo = strings.TrimSpace(draft.Memo)
	if draft.Name == "" || utf8.RuneCountInString(draft.Name) > 100 ||
		strings.ContainsFunc(draft.Name, unicode.IsControl) || utf8.RuneCountInString(draft.Memo) > 1000 {
		return ComponentDraft{}, ErrInvalidComponent
	}
	switch draft.Category {
	case "equipment", "livestock", "plant", "coral", "hardscape":
		return draft, nil
	default:
		return ComponentDraft{}, ErrInvalidComponent
	}
}

type Component struct {
	ID int64 `json:"id,string"`
	ComponentDraft
}

type OwnComponentsReader interface {
	ListOwnedComponents(ctx context.Context, digest [32]byte, tankID int64) ([]Component, error)
}

type OwnComponentEditor interface {
	UpdateOwnedComponent(ctx context.Context, digest [32]byte, tankID, componentID int64, draft ComponentDraft) error
}

type ComponentEditing struct {
	Tanks OwnComponentEditor
}

func (e ComponentEditing) Update(ctx context.Context, digest [32]byte, tankID, componentID int64, draft ComponentDraft) error {
	draft, err := draft.validated()
	if err != nil {
		return err
	}
	return e.Tanks.UpdateOwnedComponent(ctx, digest, tankID, componentID, draft)
}

type OwnComponentDeleter interface {
	DeleteOwnedComponent(ctx context.Context, digest [32]byte, tankID, componentID int64) error
}

type ComponentChange struct {
	ComponentID int64           `json:"componentId,string"`
	Action      string          `json:"action"`
	ChangedAt   string          `json:"changedAt"`
	Before      *ComponentDraft `json:"before"`
	After       *ComponentDraft `json:"after"`
}

type OwnComponentHistoryReader interface {
	ListOwnedComponentChanges(ctx context.Context, digest [32]byte, tankID int64) ([]ComponentChange, error)
}
