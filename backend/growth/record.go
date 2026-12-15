package growth

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Pterapogon/aquagraph/backend/photo"
)

var ErrInvalidRecord = errors.New("invalid growth record")

type RecordDraft struct {
	PhotographedOn string
	Comment        string
	Photo          photo.Image
}

type Repository interface {
	CreateOwnedRecord(ctx context.Context, digest [32]byte, tankID int64, draft RecordDraft) (int64, error)
}

type Posting struct {
	Records Repository
}

func (p Posting) Post(ctx context.Context, digest [32]byte, tankID int64, photographedOn, comment string, src io.Reader) (int64, error) {
	date, err := time.Parse(time.DateOnly, photographedOn)
	comment = strings.TrimSpace(comment)
	if err != nil || date.Year() < 1000 || utf8.RuneCountInString(comment) > 1000 {
		return 0, ErrInvalidRecord
	}
	image, err := photo.Sanitize(src)
	if err != nil {
		return 0, err
	}
	return p.Records.CreateOwnedRecord(ctx, digest, tankID, RecordDraft{PhotographedOn: photographedOn, Comment: comment, Photo: image})
}

type Entry struct {
	ID             int64  `json:"id,string"`
	PhotographedOn string `json:"photographedOn"`
	Comment        string `json:"comment"`
}

type OwnTimelineReader interface {
	ListOwnedRecords(ctx context.Context, digest [32]byte, tankID int64) ([]Entry, error)
}
