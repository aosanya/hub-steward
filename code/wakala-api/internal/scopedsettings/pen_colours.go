package scopedsettings

import (
	"fmt"
	"slices"
	"strings"
)

var penColours = []string{"black", "red", "orange", "yellow", "green", "blue", "indigo", "purple"}

var unsetPenColours = []string{"orange", "yellow", "green", "blue", "indigo", "purple", "black"}

func validatePenColours(chosen *[]string) error {
	if chosen == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, colour := range *chosen {
		if !slices.Contains(penColours, colour) || seen[colour] {
			return fmt.Errorf("%w: penColours are %s, each once", ErrInvalid, strings.Join(penColours, ", "))
		}
		seen[colour] = true
	}
	if len(seen) == 0 {
		return fmt.Errorf("%w: penColours needs at least one colour", ErrInvalid)
	}
	return nil
}
