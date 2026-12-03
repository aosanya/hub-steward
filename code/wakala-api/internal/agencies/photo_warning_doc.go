package agencies

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	warnedAtField   = "warned_at"
	exportedAtField = "exported_at"
	dueDateLayout   = "2006-01-02"
)

func docHasField(doc, field string) bool {
	root, err := documentRoot(doc)
	if err != nil {
		return false
	}
	value, present := root[field]
	return present && value != nil && value != ""
}

func docStamped(doc, field, at string) (string, error) {
	root, err := documentRoot(doc)
	if err != nil {
		return "", err
	}
	root[field] = at
	out, err := json.Marshal(root)
	return string(out), err
}

func dueDate(doc, path string, days int) (string, error) {
	root, err := documentRoot(doc)
	if err != nil {
		return "", err
	}
	text, _ := valueAtPath(root, strings.Split(path, ".")).(string)
	at, err := time.Parse(instantLayout, text)
	if err != nil {
		return "", fmt.Errorf("document path %s holds %q, not a time", path, text)
	}
	return at.AddDate(0, 0, days).Format(dueDateLayout), nil
}

func workNameIn(doc, path, fallback string) string {
	if path == "" {
		return fallback
	}
	root, err := documentRoot(doc)
	if err != nil {
		return fallback
	}
	if name, _ := valueAtPath(root, strings.Split(path, ".")).(string); name != "" {
		return name
	}
	return fallback
}
