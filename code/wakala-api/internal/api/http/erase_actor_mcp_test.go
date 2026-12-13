package http

import (
	"encoding/json"
	"errors"
	"testing"

	actor "github.com/aosanya/mwanachama-backend-actor"
)

const (
	eraseActorTool   = "actor_erase_actor"
	eraseActorAction = "actor.actor.erase"
)

func (w marksWorld) eraseThroughTheTool(actorID string) error {
	args := map[string]json.RawMessage{"actor_id": json.RawMessage(`"` + actorID + `"`)}
	_, err := w.deps.invokeActorTool(w.asSubject(ownerAccountID), eraseActorTool, eraseActorAction, w.instance, args)
	return err
}

func TestEraseActorTool_DeletesWhatAWithdrawalDeletesAndTheirCopies(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	held := w.copyHeldBy(t, w.memberID)
	if answers, sends := w.rowsHeldFor(t, w.memberID); answers == 0 || sends == 0 {
		t.Fatalf("before the erase the child holds %d answers and %d sends", answers, sends)
	}

	if err := w.eraseThroughTheTool(w.memberID); err != nil {
		t.Fatalf("erase through the tool: %v", err)
	}

	answers, sends := w.rowsHeldFor(t, w.memberID)
	if answers != 0 || sends != 0 || w.copiesLeftOf(t, w.memberID) != 0 || !w.fileIsGone(t, held.fileID) {
		t.Fatalf("the tool left %d answers, %d sends, %d copies", answers, sends, w.copiesLeftOf(t, w.memberID))
	}
}

func TestEraseActorTool_RefusesWithoutWhatIsHeldBeingReachable(t *testing.T) {
	w := newMarksWorld(t)

	if err := w.eraseThroughTheTool(w.memberID); err == nil {
		t.Fatal("the tool erased a person with no way to reach what they hold")
	}

	if answers, sends := w.rowsHeldFor(t, w.memberID); answers == 0 || sends == 0 {
		t.Fatalf("the refused erase left %d answers and %d sends", answers, sends)
	}
}

func TestEraseActorTool_TheOnlyLeaderOfAGroupLosesNothing(t *testing.T) {
	w, _ := newMarksWorld(t).wiredForWithdrawal(t)
	held := w.copyHeldBy(t, w.leaderID)

	err := w.eraseThroughTheTool(w.leaderID)

	if err == nil || !errors.Is(err, actor.ErrSoleGroupLeader) {
		t.Fatalf("err = %v, want the sole-leader refusal", err)
	}
	if w.copiesLeftOf(t, w.leaderID) != 1 || w.fileIsGone(t, held.fileID) {
		t.Fatal("the refused erase took the leader's copy or picture")
	}
}
