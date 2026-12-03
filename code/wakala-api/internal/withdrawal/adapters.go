package withdrawal

import (
	"context"
	"errors"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

type HolderEraser interface {
	EraseRecordsOfHolder(ctx context.Context, holderID string, filePaths ...string) (catmodels.ErasedRecords, error)
}

type CatalogRecords struct {
	Catalog    HolderEraser
	PhotoPaths []string
}

func (c CatalogRecords) EraseRecordsOfHolder(ctx context.Context, holderID string) ([]string, error) {
	erased, err := c.Catalog.EraseRecordsOfHolder(ctx, holderID, c.PhotoPaths...)
	if err != nil {
		return nil, err
	}
	return erased.FileIDs, nil
}

type FileDeleter interface {
	DeleteFile(ctx context.Context, fileID string) (mwanachamafiles.File, error)
}

type StoredPhotos struct {
	Files FileDeleter
}

func (s StoredPhotos) DeleteFile(ctx context.Context, fileID string) error {
	_, err := s.Files.DeleteFile(ctx, fileID)
	if errors.Is(err, mwanachamafiles.ErrFileGone) {
		return nil
	}
	return err
}
