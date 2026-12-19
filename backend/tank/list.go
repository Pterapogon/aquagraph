package tank

type Summary struct {
	ID         int64  `json:"id,string"`
	Name       string `json:"name"`
	WaterType  string `json:"waterType"`
	Visibility string `json:"visibility"`
}

type ListEntry struct {
	Summary
	StartedOn      string `json:"-"`
	LatestRecordID *int64 `json:"latestRecordId,string,omitempty"`
}
