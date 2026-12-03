package memberpin

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var databases atomic.Int64

func newStore(t *testing.T) (*Store, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:memberpin_%d?mode=memory&cache=shared", databases.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	store, err := NewStore(db)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return store, db
}

func TestValidPINIsFourToSixDigits(t *testing.T) {
	for _, good := range []string{"0000", "1234", "98765", "123456"} {
		if !ValidPIN(good) {
			t.Errorf("%q refused, want accepted", good)
		}
	}
	for _, bad := range []string{"", "123", "1234567", "12a4", " 123", "١٢٣٤", "12 4", "1234\n"} {
		if ValidPIN(bad) {
			t.Errorf("%q accepted, want refused", bad)
		}
	}
}

func TestAddGivesACodeOfSixUnambiguousCharacters(t *testing.T) {
	store, _ := newStore(t)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		code, err := store.Add(context.Background(), "inst", fmt.Sprintf("member-%d", i), "1234")
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		if len(code) != CodeLength {
			t.Fatalf("code %q has %d characters, want %d", code, len(code), CodeLength)
		}
		if strings.ContainsAny(code, "01OIL") || strings.ToUpper(code) != code {
			t.Fatalf("code %q has a look-alike or lower-case character", code)
		}
		if seen[code] {
			t.Fatalf("code %q handed out twice", code)
		}
		seen[code] = true
	}
}

func TestStoredRowHoldsNoClearPIN(t *testing.T) {
	store, db := newStore(t)
	code, err := store.Add(context.Background(), "inst", "member-1", "4821")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	var stored string
	if err := db.Raw("SELECT pin_hash FROM member_pin WHERE sign_in_code = ?", code).Scan(&stored).Error; err != nil {
		t.Fatalf("read hash: %v", err)
	}
	if !strings.HasPrefix(stored, "$argon2id$") || strings.Contains(stored, "4821") {
		t.Fatalf("stored value %q is not an argon2id hash of the PIN", stored)
	}
}

func TestSamePINHashesDifferentlyPerRow(t *testing.T) {
	store, db := newStore(t)
	a, _ := store.Add(context.Background(), "inst", "member-a", "1111")
	b, _ := store.Add(context.Background(), "inst", "member-b", "1111")
	var ha, hb string
	db.Raw("SELECT pin_hash FROM member_pin WHERE sign_in_code = ?", a).Scan(&ha)
	db.Raw("SELECT pin_hash FROM member_pin WHERE sign_in_code = ?", b).Scan(&hb)
	if ha == "" || ha == hb {
		t.Fatalf("hashes %q and %q are equal or empty, want per-row salts", ha, hb)
	}
}

func TestByCodeMatchesOnlyTheRightPIN(t *testing.T) {
	store, _ := newStore(t)
	code, _ := store.Add(context.Background(), "inst", "member-1", "2468")
	rec, found, err := store.ByCode(context.Background(), code)
	if err != nil || !found {
		t.Fatalf("ByCode: found=%v err=%v", found, err)
	}
	if rec.InstanceID != "inst" || rec.MemberID != "member-1" {
		t.Fatalf("record %+v names the wrong member", rec)
	}
	if !rec.Matches("2468") {
		t.Fatal("the right PIN did not match")
	}
	if rec.Matches("2469") {
		t.Fatal("a wrong PIN matched")
	}
	if _, found, _ := store.ByCode(context.Background(), "ZZZZZZ"); found {
		t.Fatal("an unknown code was found")
	}
}

func TestReplacePINChangesThePINAndClearsTheLock(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()
	code, _ := store.Add(ctx, "inst", "member-1", "1111")
	if err := store.Lock(ctx, code); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	got, err := store.ReplacePIN(ctx, "inst", "member-1", "2222")
	if err != nil || got != code {
		t.Fatalf("ReplacePIN: code=%q err=%v, want the same code %q", got, err, code)
	}
	rec, _, _ := store.ByCode(ctx, code)
	if rec.Locked {
		t.Fatal("the lock survived a PIN reset")
	}
	if rec.Matches("1111") || !rec.Matches("2222") {
		t.Fatal("the new PIN did not replace the old one")
	}
}

func TestReplacePINForAnotherInstancesMemberIsNoMember(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()
	store.Add(ctx, "inst", "member-1", "1111")
	if _, err := store.ReplacePIN(ctx, "other", "member-1", "2222"); err != ErrNoMember {
		t.Fatalf("err = %v, want ErrNoMember", err)
	}
	if _, err := store.ReplacePIN(ctx, "inst", "nobody", "2222"); err != ErrNoMember {
		t.Fatalf("err = %v, want ErrNoMember", err)
	}
}

func TestAddRefusesABadPIN(t *testing.T) {
	store, _ := newStore(t)
	if _, err := store.Add(context.Background(), "inst", "member-1", "12"); err != ErrBadPIN {
		t.Fatalf("err = %v, want ErrBadPIN", err)
	}
	if _, err := store.ReplacePIN(context.Background(), "inst", "member-1", "abcd"); err != ErrBadPIN {
		t.Fatalf("err = %v, want ErrBadPIN", err)
	}
}

func TestNormalizeCodeFoldsCaseAndSeparators(t *testing.T) {
	if got := NormalizeCode("  ab3-k7 m "); got != "AB3K7M" {
		t.Fatalf("NormalizeCode = %q, want AB3K7M", got)
	}
}

func TestDeleteForMemberRemovesTheRowByActorIDAlone(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()
	code, _ := store.Add(ctx, "inst", "member-1", "1111")
	keptCode, _ := store.Add(ctx, "inst", "member-2", "2222")
	if err := store.DeleteForMember(ctx, "member-1"); err != nil {
		t.Fatalf("DeleteForMember: %v", err)
	}
	if _, found, _ := store.ByCode(ctx, code); found {
		t.Fatal("the sign-in code still resolves after the member was deleted")
	}
	if _, found, _ := store.ByCode(ctx, keptCode); !found {
		t.Fatal("another member's row went with it")
	}
	if err := store.DeleteForMember(ctx, "member-1"); err != nil {
		t.Fatalf("deleting twice: %v", err)
	}
}
