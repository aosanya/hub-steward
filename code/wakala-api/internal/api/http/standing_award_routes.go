package http

import (
	"context"
	"net/http"
	"slices"
	"strconv"

	"wakalaserver/internal/standing"
)

const extraMarksPath = standingGroupPrefix + "/members/{member_id}/concepts/{concept_id}/rounds/{number}/extra-marks"

type extraMarksGiven struct {
	Marks int `json:"marks"`
}

func (k standingDesk) mustMentorSeat(ctx context.Context, groupID, memberID string) error {
	if err := k.mustMentor(ctx, groupID); err != nil {
		return err
	}
	if k.caller == memberID {
		return errMarkOwnWork
	}
	led, err := ledSeats(ctx, k.directory, k.caller, memberID)
	if err != nil {
		return err
	}
	if !slices.Contains(led, groupID) {
		return errMemberUnknown
	}
	return nil
}

func postExtraMarks(w http.ResponseWriter, r *http.Request, k standingDesk) {
	ctx := r.Context()
	groupID, memberID := r.PathValue("group_id"), r.PathValue("member_id")
	if err := k.mustMentorSeat(ctx, groupID, memberID); err != nil {
		writeStandingErr(w, err)
		return
	}
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeStandingErr(w, standing.ErrNoRound)
		return
	}
	var given extraMarksGiven
	if err := readJSON(r, &given); err != nil {
		writeReadErr(w, err)
		return
	}
	ref := standing.RoundRef{MemberID: memberID, ConceptID: r.PathValue("concept_id"), GroupID: groupID, Number: number}
	round, after, err := k.book.AwardExtra(ctx, ref, given.Marks, k.caller)
	if err != nil {
		writeStandingErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"round": round, "standing": after})
}
