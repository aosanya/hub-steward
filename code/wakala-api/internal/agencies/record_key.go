package agencies

import (
	"errors"
	"sort"
	"strings"
)

const (
	holderKeyPart  = "holder"
	scopeSeparator = ";"
)

var errRecordKeyWithoutHolder = errors.New("a landed catalog record needs a key part named holder")

func holderAndScope(key map[string]string) (holder, scope string, err error) {
	holder, found := key[holderKeyPart]
	if !found || holder == "" {
		return "", "", errRecordKeyWithoutHolder
	}
	parts := make([]string, 0, len(key)-1)
	for name, value := range key {
		if name != holderKeyPart {
			parts = append(parts, name+"="+value)
		}
	}
	sort.Strings(parts)
	return holder, strings.Join(parts, scopeSeparator), nil
}
