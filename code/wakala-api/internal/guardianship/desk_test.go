package guardianship_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	actor "github.com/aosanya/mwanachama-backend-actor"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/guardianship"
)

func work(ids ...string) []guardianship.Work {
	return []guardianship.Work{{QuestionID: "q-1", FileIDs: ids}}
}

func (d desk) send(t *testing.T, caller, child string, w []guardianship.Work) error {
	t.Helper()
	_, err := d.desk.Send(context.Background(), caller, child, "page-1", w)
	return err
}

func TestAGuardianSendsWorkForTheirChildAsTheCollector(t *testing.T) {
	d := newDesk(t)
	if err := d.send(t, d.guardian, d.child, work("photo-1")); err != nil {
		t.Fatal(err)
	}
	if len(d.filer.filed) != 1 {
		t.Fatalf("filed %d sends, want 1", len(d.filer.filed))
	}
	got := d.filer.filed[0]
	if got.memberID != d.child || got.filedBy != d.guardian || got.formID != "page-1" || got.channel != formsmodels.ChannelPaper {
		t.Fatalf("filed = %+v", got)
	}
}

func TestTheCapturedIdsComeFromThePictureStoreNotFromTheBody(t *testing.T) {
	d := newDesk(t)
	d.pictures.captured = []string{"photo-2"}
	if err := d.send(t, d.guardian, d.child, work("photo-1", "photo-2")); err != nil {
		t.Fatal(err)
	}
	answer := d.filer.filed[0].answers[0]
	if !slices.Equal(answer.FileIDs, []string{"photo-1", "photo-2"}) || !slices.Equal(answer.CapturedFileIDs, []string{"photo-2"}) {
		t.Fatalf("answer = %+v", answer)
	}
}

func TestACallerWhoIsNotTheChildsGuardianGetsTheAnswerForAMissingChild(t *testing.T) {
	d := newDesk(t)
	for name, caller := range map[string]string{"stranger": d.stranger, "teacher with no delegation": d.teacher, "the child": d.child} {
		err := d.send(t, caller, d.child, work("photo-1"))
		if !errors.Is(err, guardianship.ErrNoSuchChild) {
			t.Fatalf("%s: err = %v, want ErrNoSuchChild", name, err)
		}
	}
	if len(d.filer.filed) != 0 || d.pictures.asked != 0 {
		t.Fatalf("filed %d, pictures asked %d: nothing may be touched for a refused caller", len(d.filer.filed), d.pictures.asked)
	}
}

func TestAPendingAndARevokedGuardianAreRefused(t *testing.T) {
	d := newDesk(t)
	other, err := d.um.CreateActor(context.Background(), actor.Actor{DisplayName: "other child"})
	if err != nil {
		t.Fatal(err)
	}
	d.link(t, d.guardian, other.ID, guardianship.GuardianKind, "")
	if err := d.send(t, d.guardian, other.ID, work("photo-1")); !errors.Is(err, guardianship.ErrNoSuchChild) {
		t.Fatalf("pending: err = %v", err)
	}
	revoked := d.link(t, d.guardian, d.stranger, guardianship.GuardianKind, "")
	d.accept(t, revoked)
	if _, err := d.um.RevokeDelegation(context.Background(), revoked.ID, d.teacher); err != nil {
		t.Fatal(err)
	}
	if err := d.send(t, d.guardian, d.stranger, work("photo-1")); !errors.Is(err, guardianship.ErrNoSuchChild) {
		t.Fatalf("revoked: err = %v", err)
	}
	if len(d.filer.filed) != 0 {
		t.Fatal("a refused send was filed")
	}
}

func TestAChildThatDoesNotExistAndAChildOfSomeoneElseGiveTheSameError(t *testing.T) {
	d := newDesk(t)
	missing := d.send(t, d.guardian, "no-such-child", work("photo-1"))
	someoneElses := d.send(t, d.guardian, d.stranger, work("photo-1"))
	if !errors.Is(missing, guardianship.ErrNoSuchChild) || missing.Error() != someoneElses.Error() {
		t.Fatalf("missing = %v, someone else's = %v", missing, someoneElses)
	}
}

func TestAPictureTheGuardianDidNotMakeIsRefusedAndNothingIsFiled(t *testing.T) {
	d := newDesk(t)
	err := d.send(t, d.guardian, d.child, work("photo-1", "theirs"))
	if !errors.Is(err, guardianship.ErrNoSuchChild) {
		t.Fatalf("err = %v, want ErrNoSuchChild", err)
	}
	if len(d.filer.filed) != 0 {
		t.Fatal("a send naming another member's picture was filed")
	}
}

func TestWhatTheFormsBackendRefusesComesBackAsItIs(t *testing.T) {
	d := newDesk(t)
	d.filer.err = errors.New("the page is closed")
	if err := d.send(t, d.guardian, d.child, work("photo-1")); err == nil || errors.Is(err, guardianship.ErrNoSuchChild) {
		t.Fatalf("err = %v, want the forms refusal", err)
	}
}

func TestTheChildrenListHoldsOnlyAcceptedGuardianLinksWithNames(t *testing.T) {
	d := newDesk(t)
	d.link(t, d.guardian, d.stranger, guardianship.GuardianKind, "")
	children, err := d.desk.Children(context.Background(), d.guardian)
	if err != nil {
		t.Fatal(err)
	}
	if len(children) != 1 || children[0].ID != d.child || children[0].Name != "child" {
		t.Fatalf("children = %+v", children)
	}
	none, err := d.desk.Children(context.Background(), d.stranger)
	if err != nil || len(none) != 0 {
		t.Fatalf("stranger children = %+v, err %v", none, err)
	}
}

func TestThePagesOfAChildAreThoseThatTakeAPhotoAndReadOnlyForTheirGuardian(t *testing.T) {
	d := newDesk(t)
	pages, err := d.desk.PagesFor(context.Background(), d.guardian, d.child)
	if err != nil || len(pages) != 1 || pages[0].ID != "page-1" || pages[0].Title != "Adding to 20" || pages[0].PhotoQuestionID != "q-photo" {
		t.Fatalf("pages = %+v, err %v", pages, err)
	}
	if _, err := d.desk.PagesFor(context.Background(), d.stranger, d.child); !errors.Is(err, guardianship.ErrNoSuchChild) {
		t.Fatalf("stranger: err = %v", err)
	}
	if !slices.Equal(d.pages.asked, []string{d.child}) {
		t.Fatalf("pages asked for %v, want only the guardian's own child once", d.pages.asked)
	}
}
