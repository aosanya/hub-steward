package standing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
)

const (
	PassmarkSubject = "passmark"
	RoundSubject    = "standing_round"
	StandingSubject = "standing"

	LargestCount     = 1_000_000_000
	longestConceptID = 100
	scopeSeparator   = ":"
)

var (
	ErrInvalid    = errors.New("invalid standing request")
	ErrNoPassmark = errors.New("no passmark is set for this concept")
)

func IsSubject(subject string) bool {
	return subject == PassmarkSubject || subject == RoundSubject || subject == StandingSubject
}

func ValidConceptID(id string) bool {
	return id != "" && len(id) <= longestConceptID && id == strings.TrimSpace(id) && !strings.ContainsAny(id, scopeSeparator+"/")
}

type Records interface {
	PutRecord(ctx context.Context, r catalog.Record) (catalog.Record, error)
	ListRecordsOfHolder(ctx context.Context, subjectID, holderID, scopeID string) ([]catalog.Record, error)
	GetSetting(ctx context.Context, key string) (catalog.Setting, error)
}

type Book struct {
	records Records
}

func NewBook(records Records) Book {
	return Book{records: records}
}

func docsOf[T any](ctx context.Context, b Book, subject, holderID, scope string) ([]T, error) {
	records, err := b.records.ListRecordsOfHolder(ctx, subject, holderID, scope)
	if err != nil {
		return nil, err
	}
	out := make([]T, 0, len(records))
	for _, r := range records {
		var doc T
		if err := json.Unmarshal([]byte(r.Doc), &doc); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, nil
}

func (b Book) put(ctx context.Context, subject, holderID, scope string, doc any) error {
	raw, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	_, err = b.records.PutRecord(ctx, catalog.Record{SubjectID: subject, HolderID: holderID, ScopeID: scope, Doc: string(raw)})
	return err
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}
