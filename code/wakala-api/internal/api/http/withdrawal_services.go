package http

import (
	"context"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
	"wakalaserver/internal/withdrawal"
)

func NewWithdrawalServices(reg agencies.Registry, pins *memberpin.Store) withdrawal.ServicesFor {
	return func(ctx context.Context, instanceID string) (withdrawal.Services, bool) {
		if reg == nil || pins == nil {
			return withdrawal.Services{}, false
		}
		services, err := withdrawalServicesOf(ctx, reg, pins, instanceID)
		return services, err == nil
	}
}

func withdrawalServicesOf(ctx context.Context, reg agencies.Registry, pins *memberpin.Store, instanceID string) (withdrawal.Services, error) {
	directory, err := reg.ActorManager(ctx, instanceID)
	if err != nil {
		return withdrawal.Services{}, err
	}
	catalog, err := reg.CatalogManager(ctx, instanceID, formsCatalogMount)
	if err != nil {
		return withdrawal.Services{}, err
	}
	files, err := reg.FileManager(ctx, instanceID)
	if err != nil {
		return withdrawal.Services{}, err
	}
	wiring, _, err := agencies.HolderWiringOf(ctx, reg, instanceID)
	if err != nil {
		return withdrawal.Services{}, err
	}
	return withdrawal.Services{
		Directory: directory,
		Records:   withdrawal.CatalogRecords{Catalog: catalog, Subjects: wiring.Subjects, PhotoPaths: wiring.PhotoPaths},
		Photos:    withdrawal.StoredPhotos{Files: files},
		Pins:      pins,
	}, nil
}
