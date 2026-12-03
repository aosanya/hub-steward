package guardianship_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"wakalaserver/internal/guardianship"
)

func TestResponsibleAdultsAreTheAcceptedGuardiansOfTheMember(t *testing.T) {
	w := newWorld(t)
	accepted := w.link(t, w.guardian, w.child, guardianship.GuardianKind, "")
	if _, err := w.um.AcceptDelegation(context.Background(), accepted.ID, w.guardian); err != nil {
		t.Fatal(err)
	}
	w.link(t, w.stranger, w.child, guardianship.GuardianKind, "")
	w.link(t, w.teacher, w.child, "mentor", "")
	got, err := guardianship.ResponsibleAdults(context.Background(), w.um, w.child, time.Now())
	if err != nil || !reflect.DeepEqual(got, []string{w.guardian}) {
		t.Fatalf("adults = %v, err = %v, want only the accepted guardian", got, err)
	}
}

func TestAMemberWhoIsOnlyAGuardianHasNoResponsibleAdult(t *testing.T) {
	w := newWorld(t)
	accepted := w.link(t, w.guardian, w.child, guardianship.GuardianKind, "")
	if _, err := w.um.AcceptDelegation(context.Background(), accepted.ID, w.guardian); err != nil {
		t.Fatal(err)
	}
	got, err := guardianship.ResponsibleAdults(context.Background(), w.um, w.guardian, time.Now())
	if err != nil || len(got) != 0 {
		t.Fatalf("adults = %v, err = %v", got, err)
	}
}
