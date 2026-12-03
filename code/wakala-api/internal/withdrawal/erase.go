package withdrawal

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	actor "github.com/aosanya/mwanachama-backend-actor"
	"github.com/aosanya/mwanachama-backend-actor/models"

	"wakalaserver/internal/guardianship"
)

const Note = "consent-withdrawal"

var ErrNotResponsible = errors.New("withdrawal: no accepted responsible-adult delegation")

type Outcome int

const (
	Erased Outcome = iota + 1
	AlreadyDone
)

type Directory interface {
	ListDelegationsOfKind(ctx context.Context, actorID, kind string) ([]models.Delegation, error)
	EraseActor(ctx context.Context, actorID, erasedBy string) (models.ActorErasure, error)
	RevokeDelegation(ctx context.Context, delegationID, revokedBy string) (models.Delegation, error)
}

type Records interface {
	PhotoIDsOfHolder(ctx context.Context, holderID string) ([]string, error)
	EraseRecordsOfHolder(ctx context.Context, holderID string) (photoIDs []string, err error)
}

type Photos interface {
	DeleteFile(ctx context.Context, fileID string) error
}

type Pins interface {
	DeleteForMember(ctx context.Context, memberID string) error
}

type Services struct {
	Directory Directory
	Records   Records
	Photos    Photos
	Pins      Pins
}

type StepError struct {
	Step string
	Err  error
}

func (e StepError) Error() string { return fmt.Sprintf("withdrawal: %s: %v", e.Step, e.Err) }

func (e StepError) Unwrap() error { return e.Err }

type Eraser struct {
	Now func() time.Time
}

func (e Eraser) Withdraw(ctx context.Context, s Services, adultID, memberID string) (Outcome, error) {
	delegation, outcome, err := e.responsibility(ctx, s.Directory, adultID, memberID)
	if err != nil || outcome == AlreadyDone {
		return outcome, err
	}
	if err := eraseEverything(ctx, s, memberID); err != nil {
		return 0, err
	}
	if _, err := s.Directory.RevokeDelegation(ctx, delegation.ID, Note); err != nil && !errors.Is(err, actor.ErrDelegationRevoked) {
		return 0, StepError{Step: "revoke delegation", Err: err}
	}
	return Erased, nil
}

func (e Eraser) responsibility(ctx context.Context, dir Directory, adultID, memberID string) (models.Delegation, Outcome, error) {
	if adultID == "" || memberID == "" {
		return models.Delegation{}, 0, ErrNotResponsible
	}
	all, err := dir.ListDelegationsOfKind(ctx, adultID, guardianship.GuardianKind)
	if err != nil {
		return models.Delegation{}, 0, StepError{Step: "look up delegation", Err: err}
	}
	at := e.now().UTC().Format(models.TimeLayout)
	for _, d := range all {
		if d.DelegateID != adultID || d.SubjectID != memberID {
			continue
		}
		if d.RevokedBy == Note {
			return d, AlreadyDone, nil
		}
		if d.StateAt(at) == models.DelegationAccepted {
			return d, 0, nil
		}
	}
	return models.Delegation{}, 0, ErrNotResponsible
}

func (e Eraser) now() time.Time {
	if e.Now == nil {
		return time.Now()
	}
	return e.Now()
}

func eraseEverything(ctx context.Context, s Services, memberID string) error {
	if err := erasePhotosThenRecords(ctx, s, memberID); err != nil {
		return err
	}
	if err := s.Pins.DeleteForMember(ctx, memberID); err != nil {
		return StepError{Step: "delete PIN", Err: err}
	}
	if _, err := s.Directory.EraseActor(ctx, memberID, Note); err != nil && !errors.Is(err, actor.ErrActorNotFound) {
		return StepError{Step: "erase actor", Err: err}
	}
	return nil
}

func erasePhotosThenRecords(ctx context.Context, s Services, memberID string) error {
	held, err := s.Records.PhotoIDsOfHolder(ctx, memberID)
	if err != nil {
		return StepError{Step: "find photos", Err: err}
	}
	if err := deletePhotos(ctx, s.Photos, held); err != nil {
		return err
	}
	erased, err := s.Records.EraseRecordsOfHolder(ctx, memberID)
	if err != nil {
		return StepError{Step: "erase records", Err: err}
	}
	unseen := slices.DeleteFunc(erased, func(id string) bool { return slices.Contains(held, id) })
	return deletePhotos(ctx, s.Photos, unseen)
}

func deletePhotos(ctx context.Context, photos Photos, ids []string) error {
	for _, id := range ids {
		if err := photos.DeleteFile(ctx, id); err != nil {
			return StepError{Step: "delete photo", Err: err}
		}
	}
	return nil
}
