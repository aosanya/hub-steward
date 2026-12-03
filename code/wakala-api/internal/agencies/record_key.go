package agencies

import (
	"errors"
	"sort"
	"strings"
)

const (
	memberKeyPart  = "member"
	holderKeyPart  = "holder"
	scopeSeparator = ";"
)

var (
	errRecordKeyWithoutMember  = errors.New("a landed catalog record needs a key part named member")
	errRecordKeyHolderAnswered = errors.New("a landed catalog record is held by the signed-in member, never by a value that was answered")
)

func holderAndScope(key map[string]string) (holder, scope string, err error) {
	holder = key[memberKeyPart]
	if holder == "" {
		if _, answered := key[holderKeyPart]; answered {
			return "", "", errRecordKeyHolderAnswered
		}
		return "", "", errRecordKeyWithoutMember
	}
	parts := make([]string, 0, len(key)-1)
	for name, value := range key {
		if name != memberKeyPart {
			parts = append(parts, name+"="+value)
		}
	}
	sort.Strings(parts)
	return holder, strings.Join(parts, scopeSeparator), nil
}
