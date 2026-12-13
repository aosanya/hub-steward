package withdrawal

import (
	"context"
	"encoding/json"
	"errors"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"
	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/holderexport"
)

type HolderCatalog interface {
	holderexport.HolderLister
	EraseRecordsOfHolder(ctx context.Context, holderID string, filePaths ...string) (catmodels.ErasedRecords, error)
}

type CatalogRecords struct {
	Catalog       HolderCatalog
	Subjects      []string
	PhotoPaths    []string
	EvidencePaths []string
}

func (c CatalogRecords) PhotoIDsOfHolder(ctx context.Context, holderID string) ([]string, error) {
	records, err := holderexport.CatalogRecords{Catalog: c.Catalog, Subjects: c.Subjects}.ListRecords(ctx, holderID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range records {
		var doc map[string]any
		if json.Unmarshal([]byte(r.Doc), &doc) == nil {
			ids = append(ids, holderexport.FileIDsAt(doc, c.PhotoPaths)...)
			ids = append(ids, singleFileIDs(doc, c.EvidencePaths)...)
		}
	}
	return ids, nil
}

func singleFileIDs(doc map[string]any, paths []string) []string {
	var ids []string
	for _, path := range paths {
		if id, ok := doc[path].(string); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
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
