package agencies

import (
	"context"
	"errors"
	"fmt"
	"slices"

	mwanachamataskmanager "github.com/aosanya/mwanachama-backend-taskmanager"
	taskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"
)

const backlogTagCleanupCaller = "backlog-tag-cleanup"

var ErrNoBacklogTagCleanup = errors.New("agencies: this registry cannot run the backlog tag cleanup")

type BacklogTagCleaner interface {
	BacklogTagCleanup(ctx context.Context, instanceID string, apply bool) (BacklogTagCleanup, error)
}

type BacklogTagPlan struct {
	BacklogID string   `json:"backlog_id"`
	Name      string   `json:"name"`
	Holders   []string `json:"holders"`
	Before    []string `json:"tags_before"`
	Added     []string `json:"tags_added"`
}

type BacklogTagCleanup struct {
	Applied  bool                 `json:"applied"`
	Backlogs []BacklogTagPlan     `json:"backlogs"`
	Untagged []string             `json:"untagged"`
	Backup   []taskmodels.Backlog `json:"backup,omitempty"`
}

func (r *registry) BacklogTagCleanup(ctx context.Context, instanceID string, apply bool) (BacklogTagCleanup, error) {
	board, err := r.TaskManager(ctx, instanceID)
	if err != nil {
		return BacklogTagCleanup{}, err
	}
	plans, err := r.backlogTagPlans(ctx, instanceID, board)
	if err != nil {
		return BacklogTagCleanup{}, err
	}
	report := BacklogTagCleanup{Backlogs: plans, Untagged: untaggedAfter(plans)}
	if !apply {
		return report, nil
	}
	writer, stored, err := r.backlogTagWriter(ctx, instanceID)
	if err != nil {
		return BacklogTagCleanup{}, err
	}
	report.Backup = stored
	for _, plan := range plans {
		if err := writer.add(ctx, plan); err != nil {
			return BacklogTagCleanup{}, err
		}
	}
	report.Applied = true
	return report, nil
}

func (r *registry) backlogTagPlans(ctx context.Context, instanceID string, board mwanachamataskmanager.TaskManager) ([]BacklogTagPlan, error) {
	listed, err := board.ListBacklogs(ctx)
	if err != nil {
		return nil, err
	}
	plans := []BacklogTagPlan{}
	for _, backlog := range listed.Items {
		if backlog.Kind == taskmodels.BacklogKindSmart {
			continue
		}
		holders, err := r.backlogHolders(ctx, instanceID, board, backlog.ID)
		if err != nil {
			return nil, err
		}
		held, err := r.tagIDsOfGroups(ctx, instanceID, holders)
		if err != nil {
			return nil, err
		}
		plans = append(plans, BacklogTagPlan{
			BacklogID: backlog.ID,
			Name:      backlog.Name,
			Holders:   holders,
			Before:    nonNil(backlog.Tags),
			Added:     missingFrom(backlog.Tags, held),
		})
	}
	return plans, nil
}

func (r *registry) backlogHolders(ctx context.Context, instanceID string, board mwanachamataskmanager.TaskManager, backlogID string) ([]string, error) {
	access, err := board.ListBacklogAccess(ctx, backlogID)
	if err != nil {
		return nil, err
	}
	candidates := []string{}
	if access.OwnerGroup != "" {
		candidates = append(candidates, access.OwnerGroup)
	}
	for _, grant := range access.Groups {
		if !grant.Gone && !slices.Contains(candidates, grant.GroupID) {
			candidates = append(candidates, grant.GroupID)
		}
	}
	holders := []string{}
	for _, groupID := range candidates {
		disabled, err := r.groupDisabled(ctx, instanceID, groupID)
		if err != nil {
			return nil, err
		}
		if !disabled {
			holders = append(holders, groupID)
		}
	}
	return holders, nil
}

func (r *registry) tagIDsOfGroups(ctx context.Context, instanceID string, groups []string) ([]string, error) {
	ids := []string{}
	for _, groupID := range groups {
		tags, err := r.GroupTags(ctx, instanceID, groupID)
		if err != nil {
			return nil, err
		}
		for _, tag := range tags {
			if !slices.Contains(ids, tag.ID) {
				ids = append(ids, tag.ID)
			}
		}
	}
	return ids, nil
}

func missingFrom(carried, wanted []string) []string {
	missing := []string{}
	for _, tag := range wanted {
		if !slices.Contains(carried, tag) {
			missing = append(missing, tag)
		}
	}
	return missing
}

func nonNil(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func untaggedAfter(plans []BacklogTagPlan) []string {
	untagged := []string{}
	for _, plan := range plans {
		if len(plan.Before) == 0 && len(plan.Added) == 0 {
			untagged = append(untagged, plan.BacklogID)
		}
	}
	return untagged
}

type backlogTagWriter struct {
	board   mwanachamataskmanager.TaskManager
	carried *[]string
}

func (r *registry) backlogTagWriter(ctx context.Context, instanceID string) (backlogTagWriter, []taskmodels.Backlog, error) {
	inst, err := r.GetInstance(ctx, instanceID)
	if err != nil {
		return backlogTagWriter{}, nil, err
	}
	s, err := mwanachamataskmanager.SpecForMount(inst.TableSlug, MountBoard)
	if err != nil {
		return backlogTagWriter{}, nil, fmt.Errorf("backlog tag cleanup: spec for instance %s: %w", instanceID, err)
	}
	stored, err := mwanachamataskmanager.StoredBacklogs(r.db.WithContext(ctx), s)
	if err != nil {
		return backlogTagWriter{}, nil, fmt.Errorf("backlog tag cleanup: backup: %w", err)
	}
	board, err := mwanachamataskmanager.NewTaskManager(r.db, s, nil)
	if err != nil {
		return backlogTagWriter{}, nil, err
	}
	carried := &[]string{}
	board.UseInstanceOwner(func(_ context.Context, callerID string) (bool, error) {
		return callerID == backlogTagCleanupCaller, nil
	})
	board.UseGroupTags(func(context.Context, string) ([]string, error) { return *carried, nil })
	return backlogTagWriter{board: board, carried: carried}, stored, nil
}

func (w backlogTagWriter) add(ctx context.Context, plan BacklogTagPlan) error {
	*w.carried = plan.Added
	for _, tagID := range plan.Added {
		if _, err := w.board.AddBacklogTagAs(ctx, backlogTagCleanupCaller, plan.BacklogID, tagID); err != nil {
			return fmt.Errorf("backlog tag cleanup: %s: %w", plan.BacklogID, err)
		}
	}
	return nil
}
