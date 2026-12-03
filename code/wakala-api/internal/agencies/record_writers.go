package agencies

import (
	"context"
	"encoding/json"
	"fmt"

	mwanachamaaccounting "github.com/aosanya/mwanachama-backend-accounting"
	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
	mwanachamaforms "github.com/aosanya/mwanachama-backend-forms"
	mwanachamaratings "github.com/aosanya/mwanachama-backend-ratings"
)

type catalogRecordWriter struct {
	catalog func(ctx context.Context) (mwanachamacatalog.CatalogManager, error)
	tally   TallyWiring
}

func (w catalogRecordWriter) Write(ctx context.Context, landed mwanachamaforms.LandedRecord) error {
	_, name, err := landed.Target()
	if err != nil {
		return err
	}
	holder, scope, err := holderAndScope(landed.Key)
	if err != nil {
		return err
	}
	doc, err := json.Marshal(landed.Fields)
	if err != nil {
		return err
	}
	cm, err := w.catalog(ctx)
	if err != nil {
		return err
	}
	saved, err := cm.PutRecord(ctx, mwanachamacatalog.Record{SubjectID: name, HolderID: holder, ScopeID: scope, Doc: string(doc)})
	if err != nil || !w.tally.covers(name) || !isNewRecord(saved) {
		return err
	}
	if err := w.tally.count(ctx, cm, saved, landed.Fields); err != nil {
		return fmt.Errorf("%w: %w", ErrTallyAfterSave, err)
	}
	return nil
}

func (r *registry) recordWritersIn(id string) mwanachamaforms.RecordWriters {
	return func(module string) (mwanachamaforms.RecordWriter, bool) {
		switch module {
		case moduleCatalog:
			return catalogRecordWriter{catalog: func(ctx context.Context) (mwanachamacatalog.CatalogManager, error) {
				return r.CatalogManager(ctx, id, MountFormRecords)
			}, tally: DefaultTallyWiring()}, true
		case moduleAccounting:
			return ledgerEntryWriter{ledger: func(ctx context.Context) (mwanachamaaccounting.LedgerRepository, error) {
				return r.LedgerRepository(ctx, id)
			}}, true
		case moduleRatings:
			return ratingWriter{ratings: func(ctx context.Context) (mwanachamaratings.RatingsManager, error) {
				return r.RatingsManager(ctx, id)
			}}, true
		}
		return nil, false
	}
}
