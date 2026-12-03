package agencies

import (
	"context"
	"fmt"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"
)

func (r *registry) FileManager(ctx context.Context, id string) (mwanachamafiles.FileManager, error) {
	return pooled(ctx, r.fileManagers, id, r.buildFileManager)
}

func (r *registry) buildFileManager(ctx context.Context, id string) (mwanachamafiles.FileManager, error) {
	inst, err := r.GetInstance(ctx, id)
	if err != nil {
		return nil, err
	}
	s, err := mwanachamafiles.SpecForMount(inst.TableSlug, MountFiles)
	if err != nil {
		return nil, fmt.Errorf("FileManager: spec for instance %s: %w", id, err)
	}
	if err := mwanachamafiles.Provision(r.db, s); err != nil {
		return nil, fmt.Errorf("FileManager: migrate instance %s: %w", id, err)
	}
	bytes, err := mwanachamafiles.NewDBStore(r.db, s)
	if err != nil {
		return nil, fmt.Errorf("FileManager: byte store of instance %s: %w", id, err)
	}
	built, err := mwanachamafiles.NewFileManager(r.db, s, bytes)
	if err != nil {
		return nil, err
	}
	return built, nil
}
