package http

import (
	"context"
	"errors"

	"wakalaserver/internal/photostore"
	"wakalaserver/internal/striped"
)

var markLocks striped.Locks

func lockWork(memberID, workID string) func() {
	return markLocks.Lock(memberID + "/" + workID)
}

func (given marksGiven) pictureIDs() []string {
	var ids []string
	for _, m := range given.Marks {
		if m.PictureID != "" {
			ids = append(ids, m.PictureID)
		}
	}
	return ids
}

func (k markingDesk) markerOwnsPictures(ctx context.Context, given marksGiven) error {
	ids := given.pictureIDs()
	if len(ids) == 0 {
		return nil
	}
	files, err := k.reg.FileManager(ctx, k.instanceID)
	if err != nil {
		return err
	}
	_, err = photostore.New(files).Name(ctx, k.caller, ids)
	if errors.Is(err, photostore.ErrNotYours) {
		return errMarkPicture
	}
	return err
}
