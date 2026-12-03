package agencies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
)

func tallyWriterOver(cm mwanachamacatalog.CatalogManager) catalogRecordWriter {
	w := writerOver(cm)
	w.tally = DefaultTallyWiring()
	return w
}

func fileBackedCatalog(t *testing.T) mwanachamacatalog.CatalogManager {
	t.Helper()
	dsn := filepath.Join(t.TempDir(), "tally.db") + "?_pragma=busy_timeout(20000)&_txlock=immediate"
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	return registerCatalog(t, db)
}

func landRound(w catalogRecordWriter, member, send, group string, right bool) error {
	key := map[string]string{"member": member, "send": send}
	return w.Write(context.Background(), landed("round", key, map[string]any{"group": group, "right": right}))
}

type tallyNumbers struct {
	Attempted int `json:"attempted"`
	Right     int `json:"right"`
}

func tallyOf(t *testing.T, cm mwanachamacatalog.CatalogManager, member, group string) tallyNumbers {
	t.Helper()
	records, err := cm.ListRecordsOfHolder(context.Background(), "tally", member, group)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Fatalf("tally records of %s in %s = %d, want 1", member, group, len(records))
	}
	var n tallyNumbers
	if err := json.Unmarshal([]byte(records[0].Doc), &n); err != nil {
		t.Fatal(err)
	}
	return n
}

func roundsKept(t *testing.T, cm mwanachamacatalog.CatalogManager, member string) int {
	t.Helper()
	records, err := cm.ListRecordsOfHolder(context.Background(), "round", member, "")
	if err != nil {
		t.Fatal(err)
	}
	return len(records)
}

func TestALandedRoundAddsOneToAttemptedAndOneToRightWhenRight(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := tallyWriterOver(cm)
	for i, right := range []bool{true, false, true} {
		if err := landRound(w, "mem-1", fmt.Sprint("s-", i), "fractions", right); err != nil {
			t.Fatal(err)
		}
	}
	if got := tallyOf(t, cm, "mem-1", "fractions"); got != (tallyNumbers{Attempted: 3, Right: 2}) {
		t.Fatalf("tally = %+v, want 3 attempted and 2 right", got)
	}
}

func TestTheTallyIsPerHolderAndPerGroup(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := tallyWriterOver(cm)
	for i, c := range []struct{ member, group string }{{"mem-1", "fractions"}, {"mem-1", "shapes"}, {"mem-2", "fractions"}} {
		if err := landRound(w, c.member, fmt.Sprint("s-", i), c.group, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ member, group string }{{"mem-1", "fractions"}, {"mem-1", "shapes"}, {"mem-2", "fractions"}} {
		if got := tallyOf(t, cm, c.member, c.group); got != (tallyNumbers{Attempted: 1, Right: 1}) {
			t.Fatalf("tally of %s in %s = %+v, want 1 and 1", c.member, c.group, got)
		}
	}
}

func TestAResendOfTheSameRoundIsNotCountedTwice(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := tallyWriterOver(cm)
	for i := 0; i < 3; i++ {
		if err := landRound(w, "mem-1", "s-1", "fractions", true); err != nil {
			t.Fatal(err)
		}
	}
	if got := tallyOf(t, cm, "mem-1", "fractions"); got != (tallyNumbers{Attempted: 1, Right: 1}) {
		t.Fatalf("tally = %+v, want 1 and 1", got)
	}
}

func TestTheNewestRoundsOfAGroupAreKeptByTheWindowSetting(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	if _, err := cm.PutSetting(context.Background(), AttemptWindowSizeSetting, "3"); err != nil {
		t.Fatal(err)
	}
	w := tallyWriterOver(cm)
	for i := 0; i < 5; i++ {
		if err := landRound(w, "mem-1", fmt.Sprint("s-", i), "fractions", true); err != nil {
			t.Fatal(err)
		}
	}
	if err := landRound(w, "mem-1", "s-9", "shapes", false); err != nil {
		t.Fatal(err)
	}
	if got := roundsKept(t, cm, "mem-1"); got != 4 {
		t.Fatalf("rounds kept = %d, want 3 of fractions and 1 of shapes", got)
	}
	if got := tallyOf(t, cm, "mem-1", "fractions"); got.Attempted != 5 {
		t.Fatalf("attempted = %d, want 5: dropped rounds stay in the tally", got.Attempted)
	}
}

func TestWithoutASettingTheWindowIsOneHundred(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := tallyWriterOver(cm)
	for i := 0; i < 102; i++ {
		if err := landRound(w, "mem-1", fmt.Sprint("s-", i), "fractions", true); err != nil {
			t.Fatal(err)
		}
	}
	if got := roundsKept(t, cm, "mem-1"); got != 100 {
		t.Fatalf("rounds kept = %d, want 100", got)
	}
}

func TestARoundWithoutAGroupIsSavedAndTheTallyErrorIsReturned(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := tallyWriterOver(cm)
	key := map[string]string{"member": "mem-1", "send": "s-1"}
	err := w.Write(context.Background(), landed("round", key, map[string]any{"right": true}))
	if !errors.Is(err, ErrTallyAfterSave) {
		t.Fatalf("Write = %v, want ErrTallyAfterSave", err)
	}
	if got := roundsKept(t, cm, "mem-1"); got != 1 {
		t.Fatalf("rounds kept = %d, want the saved round to stay", got)
	}
}

func TestARecordOfAnotherKindIsNotTallied(t *testing.T) {
	cm := registerCatalog(t, sqliteDB(t))
	w := tallyWriterOver(cm)
	key := map[string]string{"member": "mem-1", "send": "s-1"}
	if err := w.Write(context.Background(), landed("work", key, map[string]any{"group": "fractions", "right": true})); err != nil {
		t.Fatal(err)
	}
	records, err := cm.ListRecords(context.Background(), "tally", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 0 {
		t.Fatalf("tally records = %d, want none", len(records))
	}
}

func TestTwoRoundsLandingTogetherBothCount(t *testing.T) {
	cm := fileBackedCatalog(t)
	w := tallyWriterOver(cm)
	const together = 12
	var wg sync.WaitGroup
	errs := make(chan error, together)
	for i := 0; i < together; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs <- landRound(w, "mem-1", fmt.Sprint("s-", i), "fractions", i%2 == 0)
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := tallyOf(t, cm, "mem-1", "fractions"); got != (tallyNumbers{Attempted: together, Right: together / 2}) {
		t.Fatalf("tally = %+v, want %d attempted and %d right", got, together, together/2)
	}
}
