package photostore

import (
	"context"
	"fmt"
	"sync"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

const (
	folderName     = "photos"
	folderAudience = "staff"
)

type Photo struct {
	Name                string
	Content             []byte
	RequireTimeAndPlace bool
}

type Store struct {
	files    mwanachamafiles.FileManager
	mu       sync.Mutex
	folderID string
}

func New(files mwanachamafiles.FileManager) *Store {
	return &Store{files: files}
}

func (s *Store) Save(ctx context.Context, uploaderID string, photo Photo) (string, error) {
	content, err := Shrink(photo.Content, MaxBytes)
	if err != nil {
		return "", err
	}
	folderID, err := s.folder(ctx, uploaderID)
	if err != nil {
		return "", err
	}
	file, err := s.files.CreateFile(ctx, mwanachamafiles.File{FolderID: folderID, Name: photo.Name, CreatedBy: uploaderID})
	if err != nil {
		return "", fmt.Errorf("photostore: %w", err)
	}
	_, err = s.files.AddVersion(ctx, mwanachamafiles.Version{
		FileID:              file.ID,
		Name:                photo.Name,
		UploadedBy:          uploaderID,
		Content:             content,
		RequireTimeAndPlace: photo.RequireTimeAndPlace,
	})
	if err != nil {
		_, _ = s.files.DeleteFile(ctx, file.ID)
		return "", fmt.Errorf("photostore: %w", err)
	}
	return file.ID, nil
}

func (s *Store) Attach(ctx context.Context, uploaderID string, answer formsmodels.Answer, photos []Photo) (formsmodels.Answer, error) {
	ids := make([]string, 0, len(photos))
	for _, photo := range photos {
		id, err := s.Save(ctx, uploaderID, photo)
		if err != nil {
			s.discard(ctx, ids)
			return answer, err
		}
		ids = append(ids, id)
	}
	answer.FileIDs = ids
	return answer, nil
}

func (s *Store) discard(ctx context.Context, ids []string) {
	for _, id := range ids {
		_, _ = s.files.DeleteFile(ctx, id)
	}
}

func (s *Store) folder(ctx context.Context, uploaderID string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.folderID != "" {
		return s.folderID, nil
	}
	folders, err := s.files.ListFolders(ctx, mwanachamafiles.FolderFilter{Audience: folderAudience})
	if err != nil {
		return "", fmt.Errorf("photostore: %w", err)
	}
	for _, f := range folders {
		if f.Name == folderName {
			s.folderID = f.ID
			return f.ID, nil
		}
	}
	made, err := s.files.CreateFolder(ctx, mwanachamafiles.Folder{Name: folderName, Audience: folderAudience, CreatedBy: uploaderID})
	if err != nil {
		return "", fmt.Errorf("photostore: %w", err)
	}
	s.folderID = made.ID
	return made.ID, nil
}
