package withdrawal

import (
	"context"
	"slices"

	catmodels "github.com/aosanya/mwanachama-backend-catalog/models"

	"wakalaserver/internal/retention"
)

type CopyCatalog interface {
	ListAllRecordsOfHolder(ctx context.Context, holderID string) ([]catmodels.Record, error)
	EraseRecordsOfHolder(ctx context.Context, holderID string, filePaths ...string) (catmodels.ErasedRecords, error)
}

type CopyRecords struct {
	Catalog CopyCatalog
}

func (c CopyRecords) PhotoIDsOfHolder(ctx context.Context, holderID string) ([]string, error) {
	records, err := c.Catalog.ListAllRecordsOfHolder(ctx, holderID)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range records {
		ids = append(ids, retention.PictureIDsIn(r.Doc)...)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (c CopyRecords) EraseRecordsOfHolder(ctx context.Context, holderID string) ([]string, error) {
	held, err := c.PhotoIDsOfHolder(ctx, holderID)
	if err != nil {
		return nil, err
	}
	if _, err := c.Catalog.EraseRecordsOfHolder(ctx, holderID); err != nil {
		return nil, err
	}
	return held, nil
}
