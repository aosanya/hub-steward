package http

import (
	"context"
	"maps"
	"slices"
	"time"

	"wakalaserver/internal/guardianship"
)

func (k documentDesk) isGuardianOf(ctx context.Context, personID string) (bool, error) {
	return guardianship.IsGuardian(ctx, k.directory, k.caller, personID, time.Now())
}

func (k documentDesk) adultAccess(ctx context.Context, personID string) (marker, allowed bool, err error) {
	marker, err = k.mayWriteCopy(ctx, personID)
	if err != nil || marker {
		return marker, err == nil, err
	}
	allowed, err = k.isGuardianOf(ctx, personID)
	return false, allowed, err
}

func newSends(stored, sent map[string]any) []any {
	held, _ := stored["sends"].([]any)
	offered, _ := sent["sends"].([]any)
	if len(offered) <= len(held) {
		return nil
	}
	return slices.Clone(offered[len(held):])
}

func sentLater(stored, sent map[string]any) bool {
	now, _ := sent["sent_at"].(string)
	was, _ := stored["sent_at"].(string)
	return now != "" && now > was
}

func withoutForgedMarks(stored map[string]any, added []any) {
	known := levelsOf(stored)
	for _, entry := range added {
		send, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		level := levelOf("", send)
		if level.marks != "" && !holdsMarks(known, level.marks) {
			delete(send, "marks")
			delete(send, "marked_at")
		}
		if level.marks == "" {
			delete(send, "marked_at")
		}
	}
}

func dropMovedMarks(doc map[string]any) {
	top := levelOf("", doc)
	if top.marks == "" {
		return
	}
	for _, level := range levelsOf(doc)[1:] {
		if level.marks == top.marks {
			delete(doc, "marks")
			delete(doc, "marked_at")
			return
		}
	}
}

func withAdultSend(stored, sent map[string]any, marker bool) map[string]any {
	next := maps.Clone(stored)
	if marker {
		next = withTeacherMarks(next, sent)
	}
	added := newSends(stored, sent)
	later := sentLater(stored, sent)
	if len(added) > 0 {
		if !marker {
			withoutForgedMarks(stored, added)
		}
		held, _ := stored["sends"].([]any)
		next["sends"] = append(slices.Clone(held), added...)
	}
	if later {
		next["sent_at"] = sent["sent_at"]
	}
	if pages, ok := sent["pages"]; ok && (later || len(added) > 0) {
		next["pages"] = pages
	}
	if len(added) > 0 {
		dropMovedMarks(next)
	}
	return next
}
