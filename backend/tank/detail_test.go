package tank

import (
	"testing"
	"time"
)

func TestElapsedDays(t *testing.T) {
	for _, tc := range []struct {
		name      string
		startedOn string
		now       string
		want      int64
	}{
		{"before Japan midnight", "2024-02-29", "2024-02-28T14:59:59Z", -1},
		{"at Japan midnight", "2024-02-29", "2024-02-28T15:00:00Z", 0},
		{"next day", "2024-02-29", "2024-02-29T15:00:00Z", 1},
		{"date remains same within day", "2024-02-29", "2024-03-01T14:59:59Z", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, tc.now)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ElapsedDays(tc.startedOn, now)
			if err != nil || got != tc.want {
				t.Fatalf("ElapsedDays = %d, %v; want %d", got, err, tc.want)
			}
		})
	}
}
