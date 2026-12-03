package guardianship_test

import (
	"context"
	"testing"
	"time"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"wakalaserver/internal/guardianship"
)

type world struct {
	um       actor.UserManager
	guardian string
	child    string
	stranger string
	teacher  string
}

func newWorld(t *testing.T) world {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := actor.SpecFor("guardianship")
	if err != nil {
		t.Fatal(err)
	}
	if err := actor.Provision(db, s); err != nil {
		t.Fatal(err)
	}
	um, err := actor.NewUserManager(db, s)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, name := range []string{"guardian", "child", "stranger", "teacher"} {
		a, err := um.CreateActor(context.Background(), actor.Actor{DisplayName: name})
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = a.ID
	}
	return world{um: um, guardian: ids["guardian"], child: ids["child"], stranger: ids["stranger"], teacher: ids["teacher"]}
}

func (w world) link(t *testing.T, delegate, subject, kind, endsAt string) models.Delegation {
	t.Helper()
	d, err := w.um.CreateDelegation(context.Background(), w.teacher, models.DelegationGrant{DelegateID: delegate, SubjectID: subject, Kind: kind, EndsAt: endsAt})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (w world) accept(t *testing.T, d models.Delegation) {
	t.Helper()
	if _, err := w.um.AcceptDelegation(context.Background(), d.ID, d.DelegateID); err != nil {
		t.Fatal(err)
	}
}

func (w world) answer(t *testing.T, caller, child string) bool {
	t.Helper()
	ok, err := guardianship.IsGuardian(context.Background(), w.um, caller, child, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestAnAcceptedGuardianDelegationSaysYes(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.guardian, w.child, guardianship.GuardianKind, ""))
	if !w.answer(t, w.guardian, w.child) {
		t.Fatal("accepted guardian was refused")
	}
}

func TestAPendingGuardianDelegationSaysNo(t *testing.T) {
	w := newWorld(t)
	w.link(t, w.guardian, w.child, guardianship.GuardianKind, "")
	if w.answer(t, w.guardian, w.child) {
		t.Fatal("pending guardian was accepted")
	}
}

func TestARevokedGuardianDelegationSaysNo(t *testing.T) {
	w := newWorld(t)
	d := w.link(t, w.guardian, w.child, guardianship.GuardianKind, "")
	w.accept(t, d)
	if _, err := w.um.RevokeDelegation(context.Background(), d.ID, w.teacher); err != nil {
		t.Fatal(err)
	}
	if w.answer(t, w.guardian, w.child) {
		t.Fatal("revoked guardian was accepted")
	}
}

func TestALapsedGuardianDelegationSaysNo(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.guardian, w.child, guardianship.GuardianKind, time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano)))
	ok, err := guardianship.IsGuardian(context.Background(), w.um, w.guardian, w.child, time.Now().Add(2*time.Hour))
	if err != nil || ok {
		t.Fatalf("lapsed guardian: ok=%v err=%v", ok, err)
	}
	if !w.answer(t, w.guardian, w.child) {
		t.Fatal("guardian before the end was refused")
	}
}

func TestAStrangerAndAnUnlinkedMentorSayNo(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.guardian, w.child, guardianship.GuardianKind, ""))
	if w.answer(t, w.stranger, w.child) || w.answer(t, w.teacher, w.child) {
		t.Fatal("a caller with no delegation was accepted")
	}
}

func TestAnotherKindSaysNo(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.guardian, w.child, "keeper", ""))
	if w.answer(t, w.guardian, w.child) {
		t.Fatal("another kind was accepted")
	}
}

func TestTheChildSideDecidesTheDirection(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.child, w.guardian, guardianship.GuardianKind, ""))
	if w.answer(t, w.guardian, w.child) {
		t.Fatal("the reverse delegation was accepted")
	}
}

func TestAGuardianOfOneChildIsNotGuardianOfAnother(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.guardian, w.child, guardianship.GuardianKind, ""))
	if w.answer(t, w.guardian, w.stranger) {
		t.Fatal("guardian of one child was accepted for another")
	}
}

func TestAnUnknownChildAndANonGuardianGetTheSameAnswer(t *testing.T) {
	w := newWorld(t)
	w.accept(t, w.link(t, w.guardian, w.child, guardianship.GuardianKind, ""))
	unknown, err := guardianship.IsGuardian(context.Background(), w.um, w.guardian, "no-such-child", time.Now())
	other, err2 := guardianship.IsGuardian(context.Background(), w.um, w.stranger, w.child, time.Now())
	if err != nil || err2 != nil || unknown != other {
		t.Fatalf("unknown=%v,%v other=%v,%v", unknown, err, other, err2)
	}
}

func TestBlankIdsSayNo(t *testing.T) {
	w := newWorld(t)
	if w.answer(t, "", w.child) || w.answer(t, w.guardian, "") {
		t.Fatal("a blank id was accepted")
	}
}
