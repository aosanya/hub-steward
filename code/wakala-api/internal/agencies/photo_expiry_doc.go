package agencies

import (
	"encoding/json"
	"strings"
)

const (
	filesRemovedAtField     = "files_removed_at"
	filesRemovedReasonField = "files_removed_reason"
	removedAfterMarking     = "after_marking"
	removedAfterSending     = "after_sending"
)

func fileIDsIn(doc string, paths []string) ([]string, error) {
	root, err := documentRoot(doc)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, path := range paths {
		list, _ := valueAtPath(root, strings.Split(path, ".")).([]any)
		for _, entry := range list {
			if id, ok := entry.(string); ok && id != "" {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

func docWithoutFiles(doc string, paths []string, removedAt, reason string) (string, error) {
	root, err := documentRoot(doc)
	if err != nil {
		return "", err
	}
	for _, path := range paths {
		setAtPath(root, strings.Split(path, "."), []any{})
	}
	root[filesRemovedAtField] = removedAt
	root[filesRemovedReasonField] = reason
	out, err := json.Marshal(root)
	return string(out), err
}

func documentRoot(doc string) (map[string]any, error) {
	root := map[string]any{}
	if strings.TrimSpace(doc) == "" {
		return root, nil
	}
	if err := json.Unmarshal([]byte(doc), &root); err != nil {
		return nil, err
	}
	return root, nil
}

func valueAtPath(value any, segments []string) any {
	for _, segment := range segments {
		object, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = object[segment]
	}
	return value
}

func setAtPath(root map[string]any, segments []string, value any) {
	for _, segment := range segments[:len(segments)-1] {
		next, ok := root[segment].(map[string]any)
		if !ok {
			next = map[string]any{}
			root[segment] = next
		}
		root = next
	}
	root[segments[len(segments)-1]] = value
}
