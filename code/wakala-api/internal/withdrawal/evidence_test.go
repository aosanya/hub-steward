package withdrawal_test

import (
	"context"
	"reflect"
	"testing"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"

	"wakalaserver/internal/withdrawal"
)

type markCatalog struct {
	docs map[string]string
}

func (m markCatalog) EraseRecordsOfHolder(context.Context, string, ...string) (catmodels.ErasedRecords, error) {
	return catmodels.ErasedRecords{}, nil
}

func (m markCatalog) ListRecordsOfHolder(_ context.Context, subjectID, _, _ string) ([]catmodels.Record, error) {
	if doc, ok := m.docs[subjectID]; ok {
		return []catmodels.Record{{Doc: doc}}, nil
	}
	return nil, nil
}

func TestTheCatalogAdapterFindsTheMarkedPictureOfTheHolderInTheMarksAndTheirHistory(t *testing.T) {
	catalog := markCatalog{docs: map[string]string{
		"work":         `{"photos":["p-work"]}`,
		"mark":         `{"evidence_file_id":"pic-latest","right":true}`,
		"mark_history": `{"evidence_file_id":"pic-old"}`,
	}}
	records := withdrawal.CatalogRecords{
		Catalog:       catalog,
		Subjects:      []string{"work", "mark", "mark_history"},
		PhotoPaths:    []string{"photos"},
		EvidencePaths: []string{"evidence_file_id"},
	}

	ids, err := records.PhotoIDsOfHolder(context.Background(), "m1")

	if err != nil || !reflect.DeepEqual(ids, []string{"p-work", "pic-latest", "pic-old"}) {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
}

func TestAMarkWithNoPictureAddsNoFile(t *testing.T) {
	records := withdrawal.CatalogRecords{
		Catalog:       markCatalog{docs: map[string]string{"mark": `{"right":false,"evidence_file_id":""}`}},
		Subjects:      []string{"mark"},
		EvidencePaths: []string{"evidence_file_id"},
	}

	ids, err := records.PhotoIDsOfHolder(context.Background(), "m1")

	if err != nil || len(ids) != 0 {
		t.Fatalf("ids = %v, err = %v", ids, err)
	}
}
