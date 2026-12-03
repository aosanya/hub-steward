package http

import (
	"context"
	"errors"
	"fmt"
	"slices"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"

	"wakalaserver/internal/photostore"
)

var errAnswerFileRefused = fmt.Errorf("%w: an answer names a file that cannot be sent", forms.ErrInvalidAnswer)

type fileShelves interface {
	FileManager(ctx context.Context, id string) (mwanachamafiles.FileManager, error)
}

type sendsNamingOwnFiles struct {
	forms.FormManager
	shelves    fileShelves
	instanceID string
}

func (s sendsNamingOwnFiles) SubmitAnswersFor(ctx context.Context, formID, memberID, answeringAs, language, periodKey, recordRowID string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	if err := s.refuseFilesOfOthers(ctx, formID, memberID, in, memberID); err != nil {
		return nil, err
	}
	return s.FormManager.SubmitAnswersFor(ctx, formID, memberID, answeringAs, language, periodKey, recordRowID, in)
}

func (s sendsNamingOwnFiles) FileSubmission(ctx context.Context, formID, memberID, answeringAs, language, periodKey, channel, recordRowID, filedBy string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	if err := s.refuseFilesOfOthers(ctx, formID, memberID, in, memberID, filedBy); err != nil {
		return nil, err
	}
	return s.FormManager.FileSubmission(ctx, formID, memberID, answeringAs, language, periodKey, channel, recordRowID, filedBy, in)
}

func (s sendsNamingOwnFiles) CorrectSubmission(ctx context.Context, formID, memberID, correctedBy string, in []formsmodels.Answer) ([]formsmodels.Answer, error) {
	if err := s.refuseFilesOfOthers(ctx, formID, memberID, in, memberID, correctedBy); err != nil {
		return nil, err
	}
	return s.FormManager.CorrectSubmission(ctx, formID, memberID, correctedBy, in)
}

func (s sendsNamingOwnFiles) refuseFilesOfOthers(ctx context.Context, formID, memberID string, in []formsmodels.Answer, owners ...string) error {
	named := filesNamedBy(in)
	if len(named) == 0 {
		return nil
	}
	held, err := s.FormManager.ListAnswers(ctx, formID, memberID)
	if err != nil {
		return err
	}
	kept := filesNamedBy(held)
	files, err := s.shelves.FileManager(ctx, s.instanceID)
	if err != nil {
		return err
	}
	store := photostore.New(files)
	for _, id := range named {
		if slices.Contains(kept, id) {
			continue
		}
		if err := storedForOneOf(ctx, store, id, owners); err != nil {
			return err
		}
	}
	return nil
}

func storedForOneOf(ctx context.Context, store *photostore.Store, fileID string, owners []string) error {
	for _, owner := range owners {
		if owner == "" {
			continue
		}
		_, err := store.Name(ctx, owner, []string{fileID})
		if !errors.Is(err, photostore.ErrNotYours) {
			return err
		}
	}
	return errAnswerFileRefused
}

func filesNamedBy(answers []formsmodels.Answer) []string {
	var ids []string
	for _, a := range answers {
		ids = append(ids, a.FileIDs...)
		ids = append(ids, a.CapturedFileIDs...)
	}
	return ids
}
