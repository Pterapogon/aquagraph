package tank

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type tankRepositoryFunc func(context.Context, [32]byte, Draft) (int64, error)

func (f tankRepositoryFunc) CreatePrivate(ctx context.Context, digest [32]byte, draft Draft) (int64, error) {
	return f(ctx, digest, draft)
}

func TestRegisterTank(t *testing.T) {
	valid := Draft{Name: " Reef ", WaterType: "saltwater", StartedOn: "2024-02-29"}
	for _, tc := range []struct {
		name   string
		change func(*Draft)
	}{
		{"blank name", func(d *Draft) { d.Name = " " }},
		{"long name", func(d *Draft) { d.Name = strings.Repeat("水", 101) }},
		{"unknown water type", func(d *Draft) { d.WaterType = "brackish" }},
		{"invalid date", func(d *Draft) { d.StartedOn = "2025-02-29" }},
		{"incomplete dimensions", func(d *Draft) { d.Size = &Size{WidthCM: 60} }},
		{"excess precision", func(d *Draft) { d.Size = &Size{WidthCM: 60.125, DepthCM: 30, HeightCM: 36} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			draft := valid
			tc.change(&draft)
			service := Registration{Tanks: tankRepositoryFunc(func(context.Context, [32]byte, Draft) (int64, error) {
				t.Fatal("invalid draft should not be saved")
				return 0, nil
			})}
			if _, err := service.Register(context.Background(), [32]byte{}, draft); !errors.Is(err, ErrInvalid) {
				t.Fatalf("expected invalid draft, got %v", err)
			}
		})
	}
	service := Registration{Tanks: tankRepositoryFunc(func(_ context.Context, digest [32]byte, draft Draft) (int64, error) {
		if draft.Name != "Reef" || draft.Size != nil || digest != ([32]byte{1}) {
			t.Fatalf("unexpected draft or owner session: %+v", draft)
		}
		return 42, nil
	})}
	if id, err := service.Register(context.Background(), [32]byte{1}, valid); id != 42 || err != nil {
		t.Fatalf("expected registered tank, got %d, %v", id, err)
	}
}
