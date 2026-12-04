package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"

	"wakalaserver/internal/guardianship"
	"wakalaserver/internal/standing"
)

const (
	memberStandingsPath = "/instances/{instanceID}/members/{member_id}/standings"
	groupStandingsPath  = standingGroupPrefix + "/standings"
)

type standingsOfMember struct {
	MemberID  string                    `json:"member_id"`
	Name      string                    `json:"name"`
	Standings []standing.MemberStanding `json:"standings"`
}

func (k standingDesk) mayReadMember(ctx context.Context, memberID string) error {
	if k.caller == memberID {
		return nil
	}
	led, err := ledSeats(ctx, k.directory, k.caller, memberID)
	if err != nil || len(led) > 0 {
		return err
	}
	responsible, err := guardianship.IsGuardian(ctx, k.directory, k.caller, memberID, time.Now())
	if err != nil {
		return err
	}
	if !responsible {
		return errMemberUnknown
	}
	return nil
}

func (k standingDesk) standingsOf(ctx context.Context, memberID string) (standingsOfMember, error) {
	actor, err := k.directory.GetActor(ctx, memberID)
	if errors.Is(err, mwanachamaactor.ErrActorNotFound) {
		return standingsOfMember{}, errMemberUnknown
	}
	if err != nil {
		return standingsOfMember{}, err
	}
	held, err := k.book.StandingsOf(ctx, memberID)
	if err != nil {
		return standingsOfMember{}, err
	}
	return standingsOfMember{MemberID: memberID, Name: actor.DisplayName, Standings: held}, nil
}

func readMemberStandings(w http.ResponseWriter, r *http.Request, k standingDesk) {
	ctx := r.Context()
	memberID := r.PathValue("member_id")
	if err := k.mayReadMember(ctx, memberID); err != nil {
		writeStandingErr(w, err)
		return
	}
	read, err := k.standingsOf(ctx, memberID)
	if err != nil {
		writeStandingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, read)
}

func (k standingDesk) membersOf(ctx context.Context, groupID string) ([]standingsOfMember, error) {
	seats, err := k.directory.ListActorsForGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	invited, err := k.invited.in(ctx, groupID)
	if err != nil {
		return nil, err
	}
	members := []standingsOfMember{}
	for _, seat := range seats {
		if seat.Deleted || invited[seat.ActorID] {
			continue
		}
		leads, err := k.directory.IsGroupLeader(ctx, groupID, seat.ActorID)
		if err != nil {
			return nil, err
		}
		if leads {
			continue
		}
		read, err := k.standingsOf(ctx, seat.ActorID)
		if err != nil {
			return nil, err
		}
		members = append(members, read)
	}
	return members, nil
}

func readGroupStandings(w http.ResponseWriter, r *http.Request, k standingDesk) {
	ctx := r.Context()
	groupID := r.PathValue("group_id")
	if err := k.mustMentor(ctx, groupID); err != nil {
		writeStandingErr(w, err)
		return
	}
	members, err := k.membersOf(ctx, groupID)
	if err != nil {
		writeStandingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"group_id": groupID, "members": members})
}
