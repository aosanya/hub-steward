package http

import (
	"encoding/json"
	"maps"
)

type markedLevel struct {
	sendID string
	marks  string
	at     string
	holder map[string]any
}

func levelsOf(doc map[string]any) []markedLevel {
	out := []markedLevel{levelOf("", doc)}
	sends, _ := doc["sends"].([]any)
	for _, s := range sends {
		if send, ok := s.(map[string]any); ok {
			id, _ := send["id"].(string)
			out = append(out, levelOf(id, send))
		}
	}
	return out
}

func levelOf(sendID string, holder map[string]any) markedLevel {
	level := markedLevel{sendID: sendID, holder: holder}
	if marks, ok := holder["marks"]; ok {
		text, _ := json.Marshal(marks)
		level.marks = string(text)
	}
	level.at, _ = holder["marked_at"].(string)
	return level
}

func hideUnmarked(doc map[string]any) {
	for _, level := range levelsOf(doc) {
		if level.at == "" {
			delete(level.holder, "marks")
			delete(level.holder, "marked_at")
		}
	}
}

func withTeacherMarks(stored, sent map[string]any) map[string]any {
	next := maps.Clone(stored)
	delete(next, "marks")
	delete(next, "marked_at")
	for _, field := range []string{"marks", "marked_at"} {
		if value, ok := sent[field]; ok {
			next[field] = value
		}
	}
	return next
}

func guardMarks(stored, doc map[string]any) {
	known := levelsOf(stored)
	for _, level := range levelsOf(doc) {
		if level.marks != "" && !holdsMarks(known, level.marks) {
			delete(level.holder, "marks")
			delete(level.holder, "marked_at")
		}
		if level.marks == "" && level.at != "" {
			delete(level.holder, "marked_at")
		}
	}
	restoreMarks(known, doc)
}

func holdsMarks(levels []markedLevel, marks string) bool {
	for _, level := range levels {
		if level.marks == marks {
			return true
		}
	}
	return false
}

func restoreMarks(known []markedLevel, doc map[string]any) {
	now := levelsOf(doc)
	for _, was := range known {
		if was.marks == "" || holdsMarks(now, was.marks) {
			continue
		}
		restoreLevel(was, doc, now)
	}
}

func restoreLevel(was markedLevel, doc map[string]any, now []markedLevel) {
	if was.sendID == "" {
		doc["marks"], doc["marked_at"] = was.holder["marks"], was.holder["marked_at"]
		if was.at == "" {
			delete(doc, "marked_at")
		}
		return
	}
	for _, level := range now {
		if level.sendID == was.sendID {
			level.holder["marks"], level.holder["marked_at"] = was.holder["marks"], was.holder["marked_at"]
			if was.at == "" {
				delete(level.holder, "marked_at")
			}
			return
		}
	}
	sends, _ := doc["sends"].([]any)
	doc["sends"] = append(sends, maps.Clone(was.holder))
}

func sendsIn(doc map[string]any) int {
	sends, _ := doc["sends"].([]any)
	return len(sends)
}

func sendsAnother(stored, doc map[string]any) bool {
	if sendsIn(doc) > sendsIn(stored) {
		return true
	}
	was, _ := stored["sent_at"].(string)
	now, _ := doc["sent_at"].(string)
	return now != "" && now != was
}
