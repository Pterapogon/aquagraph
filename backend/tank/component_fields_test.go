package tank

import "testing"

func TestComponentFields(t *testing.T) {
	for _, tc := range []struct {
		draft ComponentDraft
		valid bool
	}{
		{ComponentDraft{Category: "plant"}, true},
		{ComponentDraft{Category: "equipment", Manufacturer: "メーカー", Model: "A"}, true},
		{ComponentDraft{Category: "livestock", Quantity: "3"}, true},
		{ComponentDraft{Category: "livestock", Quantity: "1.5"}, false},
		{ComponentDraft{Category: "equipment", Quantity: "1"}, false},
		{ComponentDraft{Category: "coral", Quantity: "0.5", Unit: "kg"}, true},
		{ComponentDraft{Category: "hardscape", Quantity: "-1"}, false},
		{ComponentDraft{Category: "plant", Model: "A"}, false},
	} {
		tc.draft.Name = "テスト"
		_, err := tc.draft.validated()
		if (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc.draft, err)
		}
	}
}
