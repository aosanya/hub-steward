package photostore

import (
	"context"
	"errors"
	"fmt"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

var ErrNotYours = errors.New("photostore: a picture is not the caller's")

type Named struct {
	FileIDs         []string
	CapturedFileIDs []string
}

func (s *Store) Name(ctx context.Context, ownerID string, fileIDs []string) (Named, error) {
	photoFolder, err := s.folder(ctx, ownerID, folderName)
	if err != nil {
		return Named{}, err
	}
	capturedFolder, err := s.folder(ctx, ownerID, capturedFolderName)
	if err != nil {
		return Named{}, err
	}
	out := Named{FileIDs: []string{}, CapturedFileIDs: []string{}}
	for _, id := range fileIDs {
		file, err := s.files.GetFile(ctx, id)
		if errors.Is(err, mwanachamafiles.ErrFileNotFound) {
			return Named{}, ErrNotYours
		}
		if err != nil {
			return Named{}, fmt.Errorf("photostore: %w", err)
		}
		if file.CreatedBy != ownerID || (file.FolderID != photoFolder && file.FolderID != capturedFolder) {
			return Named{}, ErrNotYours
		}
		out.FileIDs = append(out.FileIDs, id)
		if file.FolderID == capturedFolder {
			out.CapturedFileIDs = append(out.CapturedFileIDs, id)
		}
	}
	return out, nil
}
