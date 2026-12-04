package http

import (
	"context"
	"fmt"
	"strings"

	catalog "github.com/aosanya/mwanachama-backend-catalog"

	"wakalaserver/internal/agencies"
)

type importCatalogue struct {
	Name    string                 `json:"name"`
	Title   string                 `json:"title"`
	Entries []importCatalogueEntry `json:"entries"`
}

type importCatalogueEntry struct {
	Slug string `json:"slug"`
	documentBody
}

func (c importCatalogue) declared() agencies.DocumentCatalogue {
	return agencies.DocumentCatalogue{Name: c.Name, Title: strings.TrimSpace(c.Title)}
}

func (in importRequest) checkCatalogues() error {
	names := map[string]bool{}
	for _, c := range in.Catalogues {
		if err := c.declared().Check(); err != nil {
			return err
		}
		if names[c.Name] {
			return fmt.Errorf("catalogue %q is declared twice", c.Name)
		}
		names[c.Name] = true
		slugs := map[string]bool{}
		for _, e := range c.Entries {
			if err := e.check(e.Slug); err != nil {
				return fmt.Errorf("catalogue %q, entry %q: %w", c.Name, e.Slug, err)
			}
			if slugs[e.Slug] {
				return fmt.Errorf("catalogue %q holds the entry %q twice", c.Name, e.Slug)
			}
			slugs[e.Slug] = true
		}
	}
	return nil
}

func (in importRequest) catalogueEntryCount() int {
	n := len(in.Catalogues)
	for _, c := range in.Catalogues {
		n += len(c.Entries)
	}
	return n
}

func (im *importer) applyCatalogues(ctx context.Context, reg agencies.Registry, instanceID, writer string, in importRequest) {
	if len(in.Catalogues) == 0 {
		return
	}
	declared := make([]agencies.DocumentCatalogue, len(in.Catalogues))
	for i, c := range in.Catalogues {
		declared[i] = c.declared()
	}
	if err := agencies.DeclareDocumentCatalogues(ctx, reg, instanceID, declared); err != nil {
		im.fail("catalogues: %v", err)
		return
	}
	for _, c := range in.Catalogues {
		im.counted("catalogues")
		documents, err := reg.CatalogManager(ctx, instanceID, agencies.DocumentCatalogueMount(c.Name))
		if err != nil {
			im.fail("catalogue %q: %v", c.Name, err)
			continue
		}
		for _, e := range c.Entries {
			entry := catalog.Entry{Slug: e.Slug, Name: strings.TrimSpace(e.Name), Doc: string(e.Doc), SubmittedBy: writer}
			if _, err := documents.CreateEntry(ctx, entry); err != nil {
				im.fail("catalogue %q, entry %q: %v", c.Name, e.Slug, err)
				continue
			}
			im.counted("catalogue_entries")
		}
	}
}
