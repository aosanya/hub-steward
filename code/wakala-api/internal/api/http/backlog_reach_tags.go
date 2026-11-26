package http

import (
	"context"
	"errors"
	"net/http"
	"slices"

	taskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

var errBacklogNotReached = errors.New("backlog not found")

type namedTag struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type backlogReachTags struct {
	Tags    []namedTag `json:"tags"`
	Addable []namedTag `json:"addable"`
}

func registerBacklogReachTagsRoute(mux *http.ServeMux, d *Deps, auth callers) {
	mux.HandleFunc("GET /instances/{instanceID}/backlogs/{backlogID}/reach-tags", auth.require(d.backlogReachTagsRoute))
}

func (d *Deps) backlogReachTagsRoute(w http.ResponseWriter, r *http.Request) {
	tags, err := d.backlogReachTags(r.Context(), r.PathValue("instanceID"), r.PathValue("backlogID"))
	if errors.Is(err, errBacklogNotReached) {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		writeTagErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, tags)
}

func (d *Deps) backlogReachTags(ctx context.Context, instanceID, backlogID string) (backlogReachTags, error) {
	caller := accounts.IDFromContext(ctx)
	if role, err := d.Registry.RoleOf(ctx, instanceID, caller); caller == "" || err != nil || role == "" {
		return backlogReachTags{}, errBacklogNotReached
	}
	backlog, err := d.backlogSeenBy(ctx, instanceID, caller, backlogID)
	if err != nil {
		return backlogReachTags{}, err
	}
	store, err := d.tagStore()
	if err != nil {
		return backlogReachTags{}, err
	}
	every, err := store.ListTags(ctx, instanceID)
	if err != nil {
		return backlogReachTags{}, err
	}
	reach := backlogReachTags{Tags: namedOf(every, backlog.Tags), Addable: []namedTag{}}
	if backlog.Level != taskmodels.AccessEdit || backlog.Kind == taskmodels.BacklogKindSmart {
		return reach, nil
	}
	groupID, err := agencies.AssumedGroupOfCaller(ctx, d.Registry, instanceID, caller)
	if err != nil || groupID == "" {
		return reach, err
	}
	own, err := store.GroupTags(ctx, instanceID, groupID)
	if err != nil {
		return backlogReachTags{}, err
	}
	for _, tag := range own {
		if !slices.Contains(backlog.Tags, tag.ID) {
			reach.Addable = append(reach.Addable, namedTag{ID: tag.ID, Name: tag.Name})
		}
	}
	return reach, nil
}

func (d *Deps) backlogSeenBy(ctx context.Context, instanceID, caller, backlogID string) (taskmodels.BacklogSummary, error) {
	board, err := d.Registry.TaskManager(ctx, instanceID)
	if err != nil {
		return taskmodels.BacklogSummary{}, err
	}
	seen, err := board.ListBacklogsFor(ctx, caller)
	if err != nil {
		return taskmodels.BacklogSummary{}, err
	}
	for _, backlog := range seen.Items {
		if backlog.ID == backlogID {
			return backlog, nil
		}
	}
	return taskmodels.BacklogSummary{}, errBacklogNotReached
}

func namedOf(every []agencies.Tag, ids []string) []namedTag {
	named := []namedTag{}
	for _, id := range ids {
		for _, tag := range every {
			if tag.ID == id {
				named = append(named, namedTag{ID: tag.ID, Name: tag.Name})
			}
		}
	}
	return named
}
