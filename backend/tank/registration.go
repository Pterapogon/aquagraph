package tank

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrInvalid = errors.New("invalid tank")

type Size struct {
	WidthCM  float64 `json:"widthCm"`
	DepthCM  float64 `json:"depthCm"`
	HeightCM float64 `json:"heightCm"`
}

type Draft struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	WaterType   string `json:"waterType"`
	StartedOn   string `json:"startedOn"`
	Size        *Size  `json:"size"`
}

type Repository interface {
	CreatePrivate(ctx context.Context, sessionDigest [32]byte, draft Draft) (int64, error)
}

type Registration struct {
	Tanks Repository
}

func (r Registration) Register(ctx context.Context, sessionDigest [32]byte, draft Draft) (int64, error) {
	draft, err := draft.validated()
	if err != nil {
		return 0, err
	}
	return r.Tanks.CreatePrivate(ctx, sessionDigest, draft)
}

func (draft Draft) validated() (Draft, error) {
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Description = strings.TrimSpace(draft.Description)
	if draft.Name == "" || utf8.RuneCountInString(draft.Name) > 100 ||
		strings.ContainsFunc(draft.Name, unicode.IsControl) || utf8.RuneCountInString(draft.Description) > 1000 {
		return Draft{}, ErrInvalid
	}
	if draft.WaterType != "freshwater" && draft.WaterType != "saltwater" {
		return Draft{}, ErrInvalid
	}
	date, err := time.Parse(time.DateOnly, draft.StartedOn)
	if err != nil || date.Year() < 1000 {
		return Draft{}, ErrInvalid
	}
	if size := draft.Size; size != nil {
		for _, measure := range []float64{size.WidthCM, size.DepthCM, size.HeightCM} {
			if !(measure >= 0.01 && measure <= 99999.99) ||
				math.Abs(measure-math.Round(measure*100)/100) > 1e-9 {
				return Draft{}, ErrInvalid
			}
		}
	}
	return draft, nil
}
