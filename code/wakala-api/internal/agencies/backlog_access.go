package agencies

import (
	"context"
	"slices"

	mwanachamataskmanager "github.com/aosanya/mwanachama-backend-taskmanager"
	mwanachamataskmodels "github.com/aosanya/mwanachama-backend-taskmanager/models"
)

func (r *registry) assumedGroupsIn(instanceID string) mwanachamataskmanager.Groups {
	return func(ctx context.Context, callerID string) ([]string, error) {
		groupID, err := AssumedGroupOfCaller(ctx, r, instanceID, callerID)
		if err != nil || groupID == "" {
			return nil, err
		}
		return []string{groupID}, nil
	}
}

func AssumedGroupTags(reg Registry, instanceID string) mwanachamataskmanager.GroupTags {
	return func(ctx context.Context, callerID string) ([]string, error) {
		kept, ok := reg.(Tags)
		if !ok {
			return nil, nil
		}
		groupID, err := AssumedGroupOfCaller(ctx, reg, instanceID, callerID)
		if err != nil || groupID == "" {
			return nil, err
		}
		tags, err := kept.GroupTags(ctx, instanceID, groupID)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(tags))
		for _, tag := range tags {
			if tag.System {
				ids = append(ids, mwanachamataskmodels.AllTag)
				continue
			}
			ids = append(ids, tag.ID)
		}
		return ids, nil
	}
}

func GroupHoldsBacklogAccess(ctx context.Context, reg Registry, instanceID, groupID string) (bool, error) {
	if groupID == "" {
		return false, nil
	}
	board, err := reg.TaskManager(ctx, instanceID)
	if err != nil {
		return false, err
	}
	backlogs, err := board.ListBacklogs(ctx)
	if err != nil {
		return false, err
	}
	own, err := ownReachTags(ctx, reg, instanceID, groupID)
	if err != nil {
		return false, err
	}
	for _, backlog := range backlogs.Items {
		if slices.ContainsFunc(backlog.Tags, func(tag string) bool { return own[tag] }) {
			return true, nil
		}
		access, err := board.ListBacklogAccess(ctx, backlog.ID)
		if err != nil {
			return false, err
		}
		if access.OwnerGroup == groupID || slices.ContainsFunc(access.Groups, func(g mwanachamataskmanager.GroupAccess) bool { return g.GroupID == groupID && !g.Gone }) {
			return true, nil
		}
	}
	return false, nil
}

func ownReachTags(ctx context.Context, reg Registry, instanceID, groupID string) (map[string]bool, error) {
	kept, ok := reg.(Tags)
	if !ok {
		return map[string]bool{}, nil
	}
	tags, err := kept.GroupTags(ctx, instanceID, groupID)
	if err != nil {
		return nil, err
	}
	own := make(map[string]bool, len(tags))
	for _, tag := range tags {
		if !tag.System {
			own[tag.ID] = true
		}
	}
	return own, nil
}

func AssumedGroupHoldsBacklogAccess(ctx context.Context, reg Registry, instanceID, callerID string) (bool, error) {
	groupID, err := AssumedGroupOfCaller(ctx, reg, instanceID, callerID)
	if err != nil {
		return false, err
	}
	return GroupHoldsBacklogAccess(ctx, reg, instanceID, groupID)
}
