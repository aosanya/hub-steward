package http

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/withdrawal"
)

type erasingTrail struct {
	steps   []string
	led     []models.Group
	leaders []models.GroupLeader
}

type trailedActors struct {
	actor.UserManager
	trail *erasingTrail
}

func (a trailedActors) EraseActor(_ context.Context, actorID, _ string) (models.ActorErasure, error) {
	a.trail.steps = append(a.trail.steps, "actor")
	return models.ActorErasure{ActorID: actorID}, nil
}

func (a trailedActors) ListLedGroups(context.Context, string) ([]models.Group, error) {
	return a.trail.led, nil
}

func (a trailedActors) ListGroupLeaders(context.Context, string) ([]models.GroupLeader, error) {
	return a.trail.leaders, nil
}

type trailedHeld struct{ trail *erasingTrail }

func (h trailedHeld) PhotoIDsOfHolder(context.Context, string) ([]string, error) { return nil, nil }

func (h trailedHeld) EraseRecordsOfHolder(context.Context, string) ([]string, error) {
	h.trail.steps = append(h.trail.steps, "records")
	return nil, nil
}

func (h trailedHeld) DeleteFile(context.Context, string) error { return nil }

func (h trailedHeld) DeleteForMember(context.Context, string) error {
	h.trail.steps = append(h.trail.steps, "pin")
	return nil
}

func erasingOver(trail *erasingTrail, services withdrawal.ServicesFor) erasesWhatItHolds {
	return erasesWhatItHolds{UserManager: trailedActors{trail: trail}, services: services, instanceID: "i1"}
}

func heldServices(trail *erasingTrail) withdrawal.ServicesFor {
	return func(context.Context, string) (withdrawal.Services, bool) {
		held := trailedHeld{trail: trail}
		return withdrawal.Services{Records: held, Photos: held, Pins: held}, true
	}
}

func TestEraseActor_DeletesWhatAWithdrawalDeletesThenTheAccount(t *testing.T) {
	trail := &erasingTrail{}

	if _, err := erasingOver(trail, heldServices(trail)).EraseActor(context.Background(), "ann", "operator"); err != nil {
		t.Fatalf("EraseActor: %v", err)
	}

	if want := []string{"records", "pin", "actor"}; !reflect.DeepEqual(trail.steps, want) {
		t.Fatalf("steps %v, want %v", trail.steps, want)
	}
}

func TestEraseActor_RefusesWhenWhatIsHeldCannotBeReached(t *testing.T) {
	for name, services := range map[string]withdrawal.ServicesFor{
		"none wired":  nil,
		"unavailable": func(context.Context, string) (withdrawal.Services, bool) { return withdrawal.Services{}, false },
	} {
		t.Run(name, func(t *testing.T) {
			trail := &erasingTrail{}

			_, err := erasingOver(trail, services).EraseActor(context.Background(), "ann", "operator")

			if !errors.Is(err, errErasureUnavailable) || len(trail.steps) != 0 {
				t.Fatalf("err = %v, steps %v, want a refusal and nothing erased", err, trail.steps)
			}
		})
	}
}

func TestEraseActor_TheOnlyLeaderOfAGroupLosesNothing(t *testing.T) {
	trail := &erasingTrail{led: []models.Group{{ID: "g1"}}, leaders: []models.GroupLeader{{ActorID: "ann"}}}

	_, err := erasingOver(trail, heldServices(trail)).EraseActor(context.Background(), "ann", "operator")

	if !errors.Is(err, actor.ErrSoleGroupLeader) || len(trail.steps) != 0 {
		t.Fatalf("err = %v, steps %v, want ErrSoleGroupLeader and nothing erased", err, trail.steps)
	}
}

func TestEraseActor_ABlankRequestIsLeftToTheDirectory(t *testing.T) {
	trail := &erasingTrail{}

	_, err := erasingOver(trail, heldServices(trail)).EraseActor(context.Background(), " ", "operator")

	if err != nil || !reflect.DeepEqual(trail.steps, []string{"actor"}) {
		t.Fatalf("err = %v, steps %v, want only the directory's own answer", err, trail.steps)
	}
	if !strings.Contains(errErasureUnavailable.Error(), "erase") {
		t.Fatalf("the refusal does not say what it is about: %v", errErasureUnavailable)
	}
}
