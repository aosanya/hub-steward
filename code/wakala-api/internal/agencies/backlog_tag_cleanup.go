package agencies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/aosanya/mwanachama-backend-shared/spec"
	mwanachamataskmanager "github.com/aosanya/mwanachama-backend-taskmanager"
	taskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"
)

const (
	backlogTagCleanupCaller = "backlog-tag-cleanup"
	backlogAccessSetting    = "backlog_access"
)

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
	seers, err := r.storedSeeGrants(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	for _, grant := range seers {
		if grant.BacklogID == backlogID && !slices.Contains(candidates, grant.GroupID) {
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

func (r *registry) storedSeeGrants(ctx context.Context, instanceID string) ([]taskmodels.BacklogGrant, error) {
	s, err := r.boardSpec(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	if _, declared := s.Setting(backlogAccessSetting); !declared {
		return nil, nil
	}
	effective, err := spec.ResolveStored(r.db.WithContext(ctx), s, backlogAccessSetting)
	if err != nil {
		return nil, fmt.Errorf("backlog tag cleanup: stored access: %w", err)
	}
	raw, err := json.Marshal(effective.Value)
	if err != nil {
		return nil, err
	}
	var grants []taskmodels.BacklogGrant
	if err := json.Unmarshal(raw, &grants); err != nil {
		return nil, fmt.Errorf("backlog tag cleanup: stored access: %w", err)
	}
	seers := []taskmodels.BacklogGrant{}
	for _, grant := range grants {
		if grant.Level == taskmodels.AccessSee && grant.GroupID != "" {
			seers = append(seers, grant)
		}
	}
	return seers, nil
}

func (r *registry) boardSpec(ctx context.Context, instanceID string) (*spec.Spec, error) {
	inst, err := r.GetInstance(ctx, instanceID)
	if err != nil {
		return nil, err
	}
	s, err := mwanachamataskmanager.SpecForMount(inst.TableSlug, MountBoard)
	if err != nil {
		return nil, fmt.Errorf("backlog tag cleanup: spec for instance %s: %w", instanceID, err)
	}
	return s, nil
}

func (r *registry) tagIDsOfGroups(ctx context.Context, instanceID string, groups []string) ([]string, error) {
	ids := []string{}
	for _, groupID := range groups {
		tags, err := r.GroupTags(ctx, instanceID, groupID)
		if err != nil {
			return nil, err
		}
		for _, tag := range tags {
			if !tag.System && !slices.Contains(ids, tag.ID) {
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
	holds   *[]string
}

func (r *registry) backlogTagWriter(ctx context.Context, instanceID string) (backlogTagWriter, []taskmodels.Backlog, error) {
	s, err := r.boardSpec(ctx, instanceID)
	if err != nil {
		return backlogTagWriter{}, nil, err
	}
	stored, err := mwanachamataskmanager.StoredBacklogs(r.db.WithContext(ctx), s)
	if err != nil {
		return backlogTagWriter{}, nil, fmt.Errorf("backlog tag cleanup: backup: %w", err)
	}
	board, err := mwanachamataskmanager.NewTaskManager(r.db, s, nil)
	if err != nil {
		return backlogTagWriter{}, nil, err
	}
	carried, holds := &[]string{}, &[]string{}
	board.UseGroupTags(func(_ context.Context, callerID string) ([]string, error) {
		if callerID != backlogTagCleanupCaller {
			return nil, nil
		}
		return *carried, nil
	})
	board.UseGroups(func(_ context.Context, callerID string) ([]string, error) {
		if callerID != backlogTagCleanupCaller {
			return nil, nil
		}
		return *holds, nil
	})
	return backlogTagWriter{board: board, carried: carried, holds: holds}, stored, nil
}

func (w backlogTagWriter) add(ctx context.Context, plan BacklogTagPlan) error {
	access, err := w.board.ListBacklogAccess(ctx, plan.BacklogID)
	if err != nil {
		return fmt.Errorf("backlog tag cleanup: %s: %w", plan.BacklogID, err)
	}
	*w.holds = []string{access.OwnerGroup}
	*w.carried = append(slices.Clone(plan.Added), taskmodels.AllTag)
	for _, tagID := range plan.Added {
		if _, err := w.board.AddBacklogTagAs(ctx, backlogTagCleanupCaller, plan.BacklogID, tagID); err != nil {
			return fmt.Errorf("backlog tag cleanup: %s: %w", plan.BacklogID, err)
		}
	}
	return nil
}
