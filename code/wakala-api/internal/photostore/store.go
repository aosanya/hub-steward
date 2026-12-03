package photostore

import (
	"context"
	"fmt"
	"sync"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
)

const (
	folderName         = "photos"
	capturedFolderName = "captured"
	folderAudience     = "staff"
)

type Photo struct {
	Name                string
	Content             []byte
	RequireTimeAndPlace bool
}

type Saved struct {
	FileID      string
	ContentType string
	Size        int64
	Captured    bool
}

type Store struct {
	files   mwanachamafiles.FileManager
	mu      sync.Mutex
	folders map[string]string
}

func New(files mwanachamafiles.FileManager) *Store {
	return &Store{files: files, folders: map[string]string{}}
}

func (s *Store) Save(ctx context.Context, uploaderID string, photo Photo) (string, error) {
	saved, err := s.Put(ctx, uploaderID, photo)
	return saved.FileID, err
}

func (s *Store) Put(ctx context.Context, uploaderID string, photo Photo) (Saved, error) {
	content, err := Shrink(photo.Content, MaxBytes)
	if err != nil {
		return Saved{}, err
	}
	folderID, err := s.folder(ctx, uploaderID, folderFor(photo.RequireTimeAndPlace))
	if err != nil {
		return Saved{}, err
	}
	file, err := s.files.CreateFile(ctx, mwanachamafiles.File{FolderID: folderID, Name: photo.Name, CreatedBy: uploaderID})
	if err != nil {
		return Saved{}, fmt.Errorf("photostore: %w", err)
	}
	version, err := s.files.AddVersion(ctx, mwanachamafiles.Version{
		FileID:              file.ID,
		Name:                photo.Name,
		UploadedBy:          uploaderID,
		Content:             content,
		RequireTimeAndPlace: photo.RequireTimeAndPlace,
	})
	if err != nil {
		_, _ = s.files.DeleteFile(ctx, file.ID)
		return Saved{}, fmt.Errorf("photostore: %w", err)
	}
	return Saved{FileID: file.ID, ContentType: version.ContentType, Size: version.Size, Captured: photo.RequireTimeAndPlace}, nil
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

func folderFor(captured bool) string {
	if captured {
		return capturedFolderName
	}
	return folderName
}

func (s *Store) folder(ctx context.Context, uploaderID, name string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id := s.folders[name]; id != "" {
		return id, nil
	}
	folders, err := s.files.ListFolders(ctx, mwanachamafiles.FolderFilter{Audience: folderAudience})
	if err != nil {
		return "", fmt.Errorf("photostore: %w", err)
	}
	for _, f := range folders {
		if f.Name == name {
			s.folders[name] = f.ID
			return f.ID, nil
		}
	}
	made, err := s.files.CreateFolder(ctx, mwanachamafiles.Folder{Name: name, Audience: folderAudience, CreatedBy: uploaderID})
	if err != nil {
		return "", fmt.Errorf("photostore: %w", err)
	}
	s.folders[name] = made.ID
	return made.ID, nil
}
