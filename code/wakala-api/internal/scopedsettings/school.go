package scopedsettings

import "fmt"

const School Scope = "school"

func (p Patch) onlyPenColours() error {
	if p.Marking.Set || p.Wrong.Set || p.Chances.Set || p.KeepFileDays.Set || p.SubmitsOwnWork.Set || p.PinLength.Set {
		return fmt.Errorf("%w: a school holds penColours only", ErrInvalid)
	}
	return nil
}
