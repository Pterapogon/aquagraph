package growth

import "time"

type Comparison struct {
	Before Entry `json:"before"`
	After  Entry `json:"after"`
	Days   int64 `json:"days"`
}

// Compare orders photographs by shooting date, keeping selection order for the same date.
func Compare(first, second Entry) (Comparison, error) {
	if second.PhotographedOn < first.PhotographedOn {
		first, second = second, first
	}
	start, err := time.Parse(time.DateOnly, first.PhotographedOn)
	if err != nil {
		return Comparison{}, err
	}
	end, err := time.Parse(time.DateOnly, second.PhotographedOn)
	if err != nil {
		return Comparison{}, err
	}
	return Comparison{Before: first, After: second, Days: (end.Unix() - start.Unix()) / 86400}, nil
}
