package http

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	catalog "github.com/aosanya/mwanachama-backend-catalog"

	"wakalaserver/internal/agencies"
)

const (
	assignmentsCatalogue = "assignments"
	exercisesCatalogue   = "exercises"
	skillsCatalogue      = "skills"
)

type assignmentDoc struct {
	Design    string `json:"design"`
	Recipient string `json:"recipient"`
	Kind      string `json:"kind"`
	ClosedAt  string `json:"closed_at"`
}

func (a assignmentDoc) forAGroup() bool {
	return a.Kind != "learner" && a.Kind != "person"
}

func assignmentOfEntry(e catalog.Entry) (assignmentDoc, bool) {
	var a assignmentDoc
	if json.Unmarshal([]byte(e.Doc), &a) != nil || a.Recipient == "" {
		return assignmentDoc{}, false
	}
	return a, true
}

func (k documentDesk) learnerLists() bool {
	return k.catalogue == assignmentsCatalogue || k.catalogue == skillsCatalogue
}

func (k documentDesk) assignments(ctx context.Context) (catalog.CatalogManager, bool, error) {
	declared, err := agencies.DocumentCatalogues(ctx, k.deps.Registry, k.instanceID)
	if err != nil {
		return nil, false, err
	}
	if !slices.ContainsFunc(declared, func(c agencies.DocumentCatalogue) bool { return c.Name == assignmentsCatalogue }) {
		return nil, false, nil
	}
	mgr, err := k.deps.Registry.CatalogManager(ctx, k.instanceID, agencies.DocumentCatalogueMount(assignmentsCatalogue))
	return mgr, err == nil, err
}

func (k documentDesk) assignmentOf(ctx context.Context, slug string) (assignmentDoc, bool, error) {
	mgr, kept, err := k.assignments(ctx)
	if err != nil || !kept {
		return assignmentDoc{}, false, err
	}
	e, err := mgr.GetEntry(ctx, slug)
	if errors.Is(err, catalog.ErrEntryNotFound) {
		return assignmentDoc{}, false, nil
	}
	if err != nil {
		return assignmentDoc{}, false, err
	}
	a, ok := assignmentOfEntry(e)
	return a, ok, nil
}

func (k documentDesk) aimedAtPerson(ctx context.Context, a assignmentDoc, personID string) (bool, error) {
	if a.Recipient == personID {
		return true, nil
	}
	seats, err := k.directory.ListGroupsForActor(ctx, personID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(seats, func(s mwanachamaactor.ActorGroupAssignment) bool { return !s.Deleted && s.GroupID == a.Recipient }), nil
}

func (k documentDesk) leadsAssignment(ctx context.Context, a assignmentDoc) (bool, error) {
	if k.owner() {
		return true, nil
	}
	if !k.composes {
		return false, nil
	}
	if a.forAGroup() {
		if led, err := k.directory.IsGroupLeader(ctx, a.Recipient, k.caller); err == nil && led {
			return true, nil
		}
	}
	return k.leads(ctx, a.Recipient)
}

func (k documentDesk) learnerSees(ctx context.Context, slug string) (catalog.Entry, error) {
	switch k.catalogue {
	case assignmentsCatalogue:
		e, err := k.documents.GetEntry(ctx, slug)
		if err != nil {
			return catalog.Entry{}, err
		}
		if a, ok := assignmentOfEntry(e); ok {
			if aimed, err := k.aimedAtPerson(ctx, a, k.caller); err != nil || aimed {
				return e, err
			}
		}
	case skillsCatalogue:
		return k.documents.GetEntry(ctx, slug)
	case exercisesCatalogue:
		named, err := k.designAimedAtMe(ctx, slug)
		if err != nil {
			return catalog.Entry{}, err
		}
		if named {
			return k.documents.GetEntry(ctx, slug)
		}
	}
	return catalog.Entry{}, errNoSuchDocument
}

func (k documentDesk) designAimedAtMe(ctx context.Context, design string) (bool, error) {
	mgr, kept, err := k.assignments(ctx)
	if err != nil || !kept {
		return false, err
	}
	for offset := 0; ; offset += documentPageSize {
		page, err := mgr.ListEntries(ctx, catalog.ListFilter{Limit: documentPageSize, Offset: offset})
		if err != nil {
			return false, err
		}
		for _, listed := range page {
			e, err := mgr.GetEntry(ctx, listed.Slug)
			if err != nil {
				return false, err
			}
			a, ok := assignmentOfEntry(e)
			if !ok || a.Design != design {
				continue
			}
			if aimed, err := k.aimedAtPerson(ctx, a, k.caller); err != nil || aimed {
				return aimed, err
			}
		}
		if len(page) < documentPageSize {
			return false, nil
		}
	}
}
