package guardianship

import (
	"context"
	"errors"

	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

func (d Desk) Send(ctx context.Context, callerID, childID, formID string, work []Work) ([]formsmodels.Answer, error) {
	if err := d.mayAct(ctx, callerID, childID); err != nil {
		return nil, err
	}
	answers := make([]formsmodels.Answer, 0, len(work))
	for _, piece := range work {
		named, err := d.Pictures.Name(ctx, callerID, piece.FileIDs)
		if errors.Is(err, ErrPictureNotMine) {
			return nil, ErrNoSuchChild
		}
		if err != nil {
			return nil, err
		}
		answers = append(answers, formsmodels.Answer{
			QuestionID:      piece.QuestionID,
			FileIDs:         named.FileIDs,
			CapturedFileIDs: named.CapturedFileIDs,
		})
	}
	return d.Filer.FileSubmission(ctx, formID, childID, "", "", "", formsmodels.ChannelPaper, "", callerID, answers)
}
