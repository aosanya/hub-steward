package http

import (
	"context"
	"errors"
	"net/http"

	catalog "github.com/aosanya/mwanachama-backend-catalog"
	permissions "github.com/aosanya/mwanachama-backend-permissions"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"
)

const (
	documentModule     = "catalog"
	documentKeeperRole = "document_keeper"
	documentChange     = "catalog.entry.upsert"
	documentRemove     = "catalog.entry.delete"
)

func (k documentDesk) mayChange(ctx context.Context, slug string) bool {
	if k.owner() {
		return true
	}
	return k.deps.mayOnRecord(context.WithValue(ctx, partitionKey{}, k.instanceID), documentModule, k.catalogue, slug, documentChange)
}

func seedDocumentKeeper(ctx context.Context, pm permissions.PermissionsManager) error {
	_, err := pm.GetRole(ctx, documentKeeperRole)
	if errors.Is(err, permissions.ErrRoleNotFound) {
		_, err = pm.CreateRole(ctx, permissions.Role{
			Code:        documentKeeperRole,
			Name:        "Document keeper",
			Description: "Change and remove one document.",
		})
		if errors.Is(err, permissions.ErrDuplicateRole) {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	_, err = pm.SeedActions(ctx, documentKeeperRole, []string{documentChange, documentRemove})
	return err
}

func (k documentDesk) keep(ctx context.Context, slug, actorID string) error {
	pm := k.deps.Permissions
	if pm == nil {
		return errNoGrants
	}
	if err := seedDocumentKeeper(ctx, pm); err != nil {
		return err
	}
	_, err := pm.CreateGrant(ctx, permissions.Grant{
		Subject:   actorID,
		Scope:     recordScope(documentModule, k.catalogue, slug),
		Partition: k.instanceID,
		RoleCode:  documentKeeperRole,
		GrantedBy: k.caller,
	})
	if errors.Is(err, permissions.ErrDuplicateGrant) {
		return nil
	}
	return err
}

func (k documentDesk) granting(ctx context.Context, slug string) (catalog.Entry, error) {
	e, err := k.seen(ctx, slug)
	if err != nil {
		return catalog.Entry{}, err
	}
	if !k.owner() && e.SubmittedBy != k.caller {
		return catalog.Entry{}, dispatch.ErrForbidden
	}
	if k.deps.Permissions == nil {
		return catalog.Entry{}, errNoGrants
	}
	return e, nil
}

func (k documentDesk) keepers(ctx context.Context, slug string) ([]string, error) {
	grants, err := k.deps.Permissions.ListGrants(ctx, permissions.GrantFilter{Scope: recordScope(documentModule, k.catalogue, slug)})
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, g := range grants {
		if g.Partition == k.instanceID && g.RoleCode == documentKeeperRole {
			out = append(out, g.Subject)
		}
	}
	return out, nil
}

func listKeepers(w http.ResponseWriter, r *http.Request, k documentDesk) {
	e, err := k.granting(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	held, err := k.keepers(r.Context(), e.Slug)
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": held})
}

func addKeeper(w http.ResponseWriter, r *http.Request, k documentDesk) {
	e, err := k.granting(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	actorID := r.PathValue("actor_id")
	groups, err := k.directory.ListGroupsForActor(r.Context(), actorID)
	if err != nil || len(groups) == 0 {
		writeErr(w, http.StatusNotFound, errNoSuchTarget.Error())
		return
	}
	if err := k.keep(r.Context(), e.Slug, actorID); err != nil {
		writeDocumentErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func removeKeeper(w http.ResponseWriter, r *http.Request, k documentDesk) {
	e, err := k.granting(r.Context(), r.PathValue("slug"))
	if err != nil {
		writeDocumentErr(w, err)
		return
	}
	err = k.deps.Permissions.WithdrawGrantIn(r.Context(), r.PathValue("actor_id"), k.instanceID, recordScope(documentModule, k.catalogue, e.Slug), documentKeeperRole)
	if err != nil && !errors.Is(err, permissions.ErrGrantNotFound) {
		writeDocumentErr(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
