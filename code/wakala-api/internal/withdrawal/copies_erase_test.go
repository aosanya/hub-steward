package withdrawal_test

import (
	"context"
	"reflect"
	"slices"
	"testing"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"

	"wakalaserver/internal/withdrawal"
)

const sentCopy = `{"design":"d1","pages":[{"index":0,"file_id":"p-0"}],"sends":[{"id":"s1","pages":[{"index":0,"file_id":"p-0"},{"index":1,"file_id":"p-1"}],"marks":{"0":{"mark":true,"picture":"m-0"},"1":{"mark":false,"evidence_file_id":"e-1"}}}]}`

type fakeCopyCatalog struct {
	trail   *trail
	records []catmodels.Record
	erased  []string
}

func (f *fakeCopyCatalog) ListAllRecordsOfHolder(_ context.Context, holderID string) ([]catmodels.Record, error) {
	f.trail.add("copies-find")
	var out []catmodels.Record
	for _, r := range f.records {
		if r.HolderID == holderID {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeCopyCatalog) EraseRecordsOfHolder(_ context.Context, holderID string, _ ...string) (catmodels.ErasedRecords, error) {
	f.trail.add("copies")
	f.erased = append(f.erased, holderID)
	f.records = slices.DeleteFunc(f.records, func(r catmodels.Record) bool { return r.HolderID == holderID })
	return catmodels.ErasedRecords{}, nil
}

func (w *world) servicesWithCopies(c *fakeCopyCatalog) withdrawal.Services {
	s := w.services()
	s.Copies = withdrawal.CopyRecords{Catalog: c}
	return s
}

func TestAWithdrawalErasesTheChildsCopiesAndEveryPictureTheyHoldBeforeThePin(t *testing.T) {
	w := newWorld(t)
	c := &fakeCopyCatalog{trail: w.trail, records: []catmodels.Record{
		{SubjectID: "as-1", HolderID: w.member, Doc: sentCopy},
		{SubjectID: "as-1", HolderID: w.stranger, Doc: sentCopy},
	}}

	outcome, err := withdrawal.Eraser{}.Withdraw(w.ctx, w.servicesWithCopies(c), w.adult, w.member)

	if err != nil || outcome != withdrawal.Erased {
		t.Fatalf("outcome %v, err %v", outcome, err)
	}
	if !reflect.DeepEqual(c.erased, []string{w.member}) || len(c.records) != 1 || c.records[0].HolderID != w.stranger {
		t.Fatalf("copies erased for %v, left %+v", c.erased, c.records)
	}
	want := []string{"e-1", "m-0", "p-0", "p-1", "photo-1", "photo-2"}
	got := slices.Clone(w.photos.deleted)
	slices.Sort(got)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("pictures deleted %v, want %v", got, want)
	}
	if i, j := slices.Index(w.trail.steps, "copies"), slices.Index(w.trail.steps, "pin"); i < 0 || j < i {
		t.Fatalf("steps %v: the copies must go before the pin", w.trail.steps)
	}
}

func TestACopyEraseThatFailsLeavesTheDelegationSoTheAdultCanRetry(t *testing.T) {
	w := newWorld(t)
	s := w.services()
	s.Copies = withdrawal.CopyRecords{Catalog: failingCopyCatalog{}}

	if _, err := (withdrawal.Eraser{}).Withdraw(w.ctx, s, w.adult, w.member); err == nil {
		t.Fatal("a failed copies erase was reported as done")
	}
	if !w.actorExists(t) || w.delegationNow(t).RevokedAt != "" {
		t.Fatal("the account or delegation went after a failed copies erase")
	}
}

type failingCopyCatalog struct{ fakeCopyCatalog }

func (failingCopyCatalog) EraseRecordsOfHolder(context.Context, string, ...string) (catmodels.ErasedRecords, error) {
	return catmodels.ErasedRecords{}, nil
}

func (failingCopyCatalog) ListAllRecordsOfHolder(context.Context, string) ([]catmodels.Record, error) {
	return nil, context.DeadlineExceeded
}
