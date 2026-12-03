package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	suggestMaxSums      = 50
	suggestMaxSumText   = 500
	suggestMaxStepChars = 200
)

var errUnreadable = errors.New("unreadable")

type suggestSum struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type suggestMark struct {
	SumID string `json:"sum_id"`
	Right bool   `json:"right"`
	Step  string `json:"step,omitempty"`
}

type rawSuggestMark struct {
	Sum   *int    `json:"sum"`
	Right *bool   `json:"right"`
	Step  *string `json:"step"`
}

type rawSuggestion struct {
	Marks []rawSuggestMark `json:"marks"`
}

const suggestInstruction = `The picture shows a page of handwritten sums. For each sum listed below, decide whether the written answer is right or wrong. Answer with JSON only, no other words, no code fence, in exactly this shape: {"marks":[{"sum":1,"right":true},{"sum":2,"right":false,"step":"a few words naming the step that went wrong"}]}. Give one entry for every sum, using the sum numbers listed below. Add "step" only when "right" is false.`

func suggestPrompt(sums []suggestSum) string {
	var b strings.Builder
	b.WriteString(suggestInstruction)
	b.WriteString("\n\nThe sums:")
	for i, s := range sums {
		fmt.Fprintf(&b, "\nSum %d", i+1)
		if text := strings.TrimSpace(s.Text); text != "" {
			b.WriteString(": " + text)
		}
	}
	return b.String()
}

func parseSuggestion(reply string, sums []suggestSum) ([]suggestMark, error) {
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(reply)))
	dec.DisallowUnknownFields()
	var got rawSuggestion
	if err := dec.Decode(&got); err != nil {
		return nil, errUnreadable
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errUnreadable
	}
	if len(got.Marks) != len(sums) {
		return nil, errUnreadable
	}
	marks := make([]suggestMark, len(sums))
	seen := make([]bool, len(sums))
	for _, raw := range got.Marks {
		at, mark, err := raw.readAgainst(sums)
		if err != nil || seen[at] {
			return nil, errUnreadable
		}
		seen[at], marks[at] = true, mark
	}
	return marks, nil
}

func (raw rawSuggestMark) readAgainst(sums []suggestSum) (int, suggestMark, error) {
	if raw.Sum == nil || raw.Right == nil || *raw.Sum < 1 || *raw.Sum > len(sums) {
		return 0, suggestMark{}, errUnreadable
	}
	at := *raw.Sum - 1
	mark := suggestMark{SumID: sums[at].ID, Right: *raw.Right}
	if raw.Step == nil {
		return at, mark, nil
	}
	step := strings.TrimSpace(*raw.Step)
	if *raw.Right || step == "" || len([]rune(step)) > suggestMaxStepChars {
		return 0, suggestMark{}, errUnreadable
	}
	mark.Step = step
	return at, mark, nil
}

func validSuggestSums(sums []suggestSum) error {
	if len(sums) == 0 || len(sums) > suggestMaxSums {
		return fmt.Errorf("send between one and %d sums", suggestMaxSums)
	}
	seen := map[string]bool{}
	for _, s := range sums {
		if strings.TrimSpace(s.ID) == "" || seen[s.ID] {
			return errors.New("every sum needs its own id")
		}
		if len([]rune(s.Text)) > suggestMaxSumText {
			return fmt.Errorf("a sum's text is at most %d characters", suggestMaxSumText)
		}
		seen[s.ID] = true
	}
	return nil
}
