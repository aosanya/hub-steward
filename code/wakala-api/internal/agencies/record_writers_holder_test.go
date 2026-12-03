package agencies

import (
	"context"
	"errors"
	"testing"
)

func TestTheKeyPartNamedHolderIsTheHolderAndTheOtherPartsMakeTheScope(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := writerOver(cm)
	ctx := context.Background()
	key := map[string]string{"holder": "h-1", "week": "w5", "book": "b2"}
	if err := w.Write(ctx, landed("entry", key, map[string]any{"score": 3})); err != nil {
		t.Fatal(err)
	}
	records, err := cm.ListRecordsOfHolder(ctx, "entry", "h-1", "book=b2;week=w5")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("records of h-1 under book=b2;week=w5 = %d, want 1", len(records))
	}
	if records[0].HolderID != "h-1" || records[0].ScopeID != "book=b2;week=w5" {
		t.Fatalf("holder %q scope %q, want h-1 and book=b2;week=w5", records[0].HolderID, records[0].ScopeID)
	}
}

func TestAKeyWithOnlyAHolderLeavesTheScopeEmpty(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	if err := writerOver(cm).Write(context.Background(), landed("entry", map[string]string{"holder": "h-1"}, map[string]any{"score": 3})); err != nil {
		t.Fatal(err)
	}
	records, err := cm.ListRecordsOfHolder(context.Background(), "entry", "h-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].ScopeID != "" {
		t.Fatalf("records = %+v, want one with an empty scope", records)
	}
}

func TestASecondWriteOnTheSameHolderAndScopeUpdatesAndAnotherScopeAdds(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := writerOver(cm)
	ctx := context.Background()
	for _, write := range []struct {
		scope string
		score int
	}{{"w5", 1}, {"w5", 2}, {"w6", 4}} {
		if err := w.Write(ctx, landed("entry", map[string]string{"holder": "h-1", "week": write.scope}, map[string]any{"score": write.score})); err != nil {
			t.Fatal(err)
		}
	}
	records, err := cm.ListRecordsOfHolder(ctx, "entry", "h-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 {
		t.Fatalf("records of h-1 = %d, want 2: one per scope", len(records))
	}
	w5, err := cm.ListRecordsOfHolder(ctx, "entry", "h-1", "week=w5")
	if err != nil {
		t.Fatal(err)
	}
	if len(w5) != 1 || w5[0].Doc != `{"score":2}` {
		t.Fatalf("week=w5 records = %+v, want one holding score 2", w5)
	}
}

func TestOneHolderIsNeverFoundByAnotherThatSharesItsStart(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := writerOver(cm)
	ctx := context.Background()
	for _, holder := range []string{"h-1", "h-10"} {
		if err := w.Write(ctx, landed("entry", map[string]string{"holder": holder, "week": "w5"}, map[string]any{"score": 1})); err != nil {
			t.Fatal(err)
		}
	}
	records, err := cm.ListRecordsOfHolder(ctx, "entry", "h-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].HolderID != "h-1" {
		t.Fatalf("records of h-1 = %+v, want only h-1", records)
	}
}

func TestARecordWithNoKeyPartNamedHolderIsRefusedAndNothingIsWritten(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	ctx := context.Background()
	for name, key := range map[string]map[string]string{
		"member only":          {"member": "mem-1"},
		"holder in wrong case": {"Holder": "h-1"},
		"empty key":            {},
		"nil key":              nil,
	} {
		err := writerOver(cm).Write(ctx, landed("entry", key, map[string]any{"score": 1}))
		if !errors.Is(err, errRecordKeyWithoutHolder) {
			t.Fatalf("%s: err = %v, want errRecordKeyWithoutHolder", name, err)
		}
	}
	records, err := cm.ListRecords(ctx, "entry", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("records = %+v, want none after refused writes", records)
	}
}

func TestTheDocKeepsEveryFieldIncludingFileIds(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	ctx := context.Background()
	fields := map[string]any{"photos": []string{"f-1", "f-2"}, "score": 3}
	if err := writerOver(cm).Write(ctx, landed("entry", map[string]string{"holder": "h-1", "week": "w5"}, fields)); err != nil {
		t.Fatal(err)
	}
	records, err := cm.ListRecordsOfHolder(ctx, "entry", "h-1", "week=w5")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Doc != `{"photos":["f-1","f-2"],"score":3}` {
		t.Fatalf("records = %+v, want the doc with photos and score", records)
	}
}
