package agencies

import (
	"fmt"
	"sort"

	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
	"github.com/aosanya/mwanachama-backend-shared/spec"
)

func fileFieldPaths(landsIn formsmodels.LandsIn, questions []formsmodels.Question) ([]string, error) {
	keyContext := make(map[string]string, len(landsIn.KeyedBy))
	for _, part := range landsIn.KeyedBy {
		keyContext[part] = part
	}
	found := map[string]bool{}
	for _, q := range questions {
		if q.AnswerType != formsmodels.AnswerPhoto && q.AnswerType != formsmodels.AnswerFile {
			continue
		}
		landed, err := landsIn.Land([]formsmodels.LandingSource{{Question: q}}, keyContext)
		if err != nil {
			return nil, err
		}
		for field := range landed.Fields {
			if !spec.DocPathPattern.MatchString(field) {
				return nil, fmt.Errorf("file field %q cannot be addressed as a document path", field)
			}
			found[field] = true
		}
	}
	paths := make([]string, 0, len(found))
	for path := range found {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths, nil
}
