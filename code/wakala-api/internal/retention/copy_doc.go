package retention

import (
	"encoding/json"
	"slices"
	"time"
)

var pictureKeys = []string{"file_id", "evidence_file_id", "picture"}

func neverSentBefore(doc string, cutoff time.Time) bool {
	var held map[string]any
	if json.Unmarshal([]byte(doc), &held) != nil {
		return false
	}
	if text(held["sent_at"]) != "" {
		return false
	}
	if sends, _ := held["sends"].([]any); len(sends) > 0 {
		return false
	}
	touched := text(held["touched_at"])
	if touched == "" {
		touched = text(held["opened_at"])
	}
	at, err := time.Parse(time.RFC3339, touched)
	return err == nil && at.Before(cutoff)
}

func text(value any) string {
	held, _ := value.(string)
	return held
}

func PictureIDsIn(doc string) []string {
	var root any
	if json.Unmarshal([]byte(doc), &root) != nil {
		return nil
	}
	ids := appendPictureIDs(nil, root)
	slices.Sort(ids)
	return slices.Compact(ids)
}

func appendPictureIDs(ids []string, node any) []string {
	switch n := node.(type) {
	case map[string]any:
		for key, value := range n {
			if id, ok := value.(string); ok && id != "" && slices.Contains(pictureKeys, key) {
				ids = append(ids, id)
				continue
			}
			ids = appendPictureIDs(ids, value)
		}
	case []any:
		for _, element := range n {
			ids = appendPictureIDs(ids, element)
		}
	}
	return ids
}
