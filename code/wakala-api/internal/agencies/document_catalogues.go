package agencies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	mwanachamacatalog "github.com/aosanya/mwanachama-backend-catalog"
)

const (
	DocumentCataloguesSetting = "document_catalogues"
	documentCataloguePrefix   = "doc"
)

var documentCatalogueName = regexp.MustCompile(`^[a-z][a-z0-9]{0,19}$`)

type DocumentCatalogue struct {
	Name  string `json:"name"`
	Title string `json:"title"`
}

func (c DocumentCatalogue) Check() error {
	if !documentCatalogueName.MatchString(c.Name) {
		return fmt.Errorf("catalogue %q: a name is a small letter followed by up to 19 small letters or digits", c.Name)
	}
	if strings.TrimSpace(c.Title) == "" {
		return fmt.Errorf("catalogue %q needs a title", c.Name)
	}
	return nil
}

func DocumentCatalogueMount(name string) string {
	return documentCataloguePrefix + name
}

func DeclareDocumentCatalogues(ctx context.Context, reg Registry, instanceID string, declared []DocumentCatalogue) error {
	settings, err := reg.CatalogManager(ctx, instanceID, MountFormRecords)
	if err != nil {
		return err
	}
	text, err := json.Marshal(declared)
	if err != nil {
		return err
	}
	_, err = settings.PutSetting(ctx, DocumentCataloguesSetting, string(text))
	return err
}

func DocumentCatalogues(ctx context.Context, reg Registry, instanceID string) ([]DocumentCatalogue, error) {
	settings, err := reg.CatalogManager(ctx, instanceID, MountFormRecords)
	if err != nil {
		return nil, err
	}
	held, err := settings.GetSetting(ctx, DocumentCataloguesSetting)
	if errors.Is(err, mwanachamacatalog.ErrSettingNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var declared []DocumentCatalogue
	if err := json.Unmarshal([]byte(held.Value), &declared); err != nil {
		return nil, fmt.Errorf("document catalogues of %s: %w", instanceID, err)
	}
	return declared, nil
}
