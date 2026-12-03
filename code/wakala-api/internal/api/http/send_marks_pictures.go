package http

import (
	"context"
	"errors"
	"hash/fnv"
	"sync"

	"wakalaserver/internal/photostore"
)

const markLockStripes = 64

var markLocks [markLockStripes]sync.Mutex

func lockWork(memberID, workID string) func() {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(memberID + "/" + workID))
	held := &markLocks[hash.Sum32()%markLockStripes]
	held.Lock()
	return held.Unlock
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
