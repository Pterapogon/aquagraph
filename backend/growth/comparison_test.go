package growth

import "testing"

func TestCompare(t *testing.T) {
	first := Entry{ID: 1, PhotographedOn: "2024-03-01"}
	second := Entry{ID: 2, PhotographedOn: "2024-02-28"}
	got, err := Compare(first, second)
	if err != nil || got.Days != 2 || got.Before.ID != 2 || got.After.ID != 1 {
		t.Fatalf("expected chronologically ordered photographs two days apart, got %+v, %v", got, err)
	}
	second.PhotographedOn = first.PhotographedOn
	got, err = Compare(first, second)
	if err != nil || got.Days != 0 || got.Before.ID != first.ID {
		t.Fatalf("expected selection order for photographs on the same day, got %+v, %v", got, err)
	}
}
