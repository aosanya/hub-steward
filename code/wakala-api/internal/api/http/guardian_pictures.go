package http

import (
	"context"
	"errors"

	"wakalaserver/internal/guardianship"
	"wakalaserver/internal/photostore"
)

func (d *Deps) pictureShelf() *pictureStores {
	if d.pictures == nil {
		d.pictures = &pictureStores{reg: d.Registry, byInstance: map[string]*photostore.Store{}, linkKey: newPictureLinkKey()}
	}
	return d.pictures
}

type instancePictures struct {
	stores     *pictureStores
	instanceID string
}

func (p instancePictures) Name(ctx context.Context, ownerID string, fileIDs []string) (guardianship.Named, error) {
	store, err := p.stores.storeFor(ctx, p.instanceID)
	if err != nil {
		return guardianship.Named{}, err
	}
	named, err := store.Name(ctx, ownerID, fileIDs)
	if errors.Is(err, photostore.ErrNotYours) {
		return guardianship.Named{}, guardianship.ErrPictureNotMine
	}
	return guardianship.Named(named), err
}
