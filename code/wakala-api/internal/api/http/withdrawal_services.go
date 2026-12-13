package http

import (
	"context"
	"errors"
	"slices"

	mwanachamaforms "github.com/aosanya/mwanachama-backend-forms"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
	"wakalaserver/internal/withdrawal"
)

const (
	markEvidencePath = "evidence_file_id"
	copiesCatalogue  = "copies"
)

func withMarkSubjects(subjects []string) []string {
	out := slices.Clone(subjects)
	for _, subject := range []string{markLatestSubject, markHistorySubject} {
		if !slices.Contains(out, subject) {
			out = append(out, subject)
		}
	}
	return out
}

var errCannotEraseSends = errors.New("withdrawal: the forms backend cannot erase what a member sent")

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
	copies, err := reg.CatalogManager(ctx, instanceID, agencies.DocumentCatalogueMount(copiesCatalogue))
	if err != nil {
		return withdrawal.Services{}, err
	}
	files, err := reg.FileManager(ctx, instanceID)
	if err != nil {
		return withdrawal.Services{}, err
	}
	forms, err := reg.FormManager(ctx, instanceID)
	if err != nil {
		return withdrawal.Services{}, err
	}
	answers, ok := forms.(mwanachamaforms.MemberEraser)
	if !ok {
		return withdrawal.Services{}, errCannotEraseSends
	}
	wiring, _, err := agencies.HolderWiringOf(ctx, reg, instanceID)
	if err != nil {
		return withdrawal.Services{}, err
	}
	return withdrawal.Services{
		Directory: directory,
		Records: withdrawal.CatalogRecords{
			Catalog:       catalog,
			Subjects:      withMarkSubjects(wiring.Subjects),
			PhotoPaths:    wiring.PhotoPaths,
			EvidencePaths: []string{markEvidencePath},
		},
		Copies:  withdrawal.CopyRecords{Catalog: copies},
		Photos:  withdrawal.StoredPhotos{Files: files},
		Answers: answers,
		Pins:    pins,
	}, nil
}
