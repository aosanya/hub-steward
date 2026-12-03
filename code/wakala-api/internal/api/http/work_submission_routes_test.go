package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAGroupLeaderListsTheSeatsAndWhoSubmitsTheirOwnWork(t *testing.T) {
	p := newSettingsWorld(t)
	p.call(setSubmitsOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/work-submission/seats/m2", map[string]string{"seatId": "m2"}, `{"submitsOwnWork":false}`)

	list := p.call(listSubmitters(p.reg, p.store, p.directoryFor), http.MethodGet, "leader-1", "/work-submission/groups/g1/seats", map[string]string{"groupId": "g1"}, "")
	if list.Code != http.StatusOK {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	var body struct {
		Items []struct {
			SeatID         string `json:"seatId"`
			Name           string `json:"name"`
			SubmitsOwnWork bool   `json:"submitsOwnWork"`
		} `json:"items"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &body); err != nil || len(body.Items) != 2 {
		t.Fatalf("items: %s (%v)", list.Body.String(), err)
	}
	if body.Items[0].SeatID != "m1" || body.Items[0].Name != "Amani" || !body.Items[0].SubmitsOwnWork {
		t.Errorf("first: %+v", body.Items[0])
	}
	if body.Items[1].SeatID != "m2" || body.Items[1].SubmitsOwnWork {
		t.Errorf("second: %+v", body.Items[1])
	}
}

func TestTurningItOffForEveryoneAnswersTheListAfterTheChange(t *testing.T) {
	p := newSettingsWorld(t)
	off := p.call(turnOffOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/work-submission/groups/g1", map[string]string{"groupId": "g1"}, `{"submitsOwnWork":false}`)
	if off.Code != http.StatusOK || strings.Contains(off.Body.String(), `"submitsOwnWork":true`) || !strings.Contains(off.Body.String(), `"seatId":"m2"`) {
		t.Fatalf("turn off: %d %s", off.Code, off.Body.String())
	}
	later := decodeBody(t, p.read("owner-1", "seat", "newcomer", "?group=g1"))
	if later["submitsOwnWork"] != false {
		t.Fatalf("a later joiner is covered by the group row: %v", later)
	}
}

func TestTurningItOffNeedsFalseInTheBody(t *testing.T) {
	p := newSettingsWorld(t)
	for _, body := range []string{`{"submitsOwnWork":true}`, `{}`, `{"submitsOwnWork":`} {
		got := p.call(turnOffOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/work-submission/groups/g1", map[string]string{"groupId": "g1"}, body)
		if got.Code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, got.Code)
		}
	}
}

func TestSettingItForOneSeatAnswersTheSeatAndTheValue(t *testing.T) {
	p := newSettingsWorld(t)
	set := p.call(setSubmitsOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/work-submission/seats/m1", map[string]string{"seatId": "m1"}, `{"submitsOwnWork":false}`)
	if set.Code != http.StatusOK {
		t.Fatalf("set: %d %s", set.Code, set.Body.String())
	}
	if got := decodeBody(t, set); got["seatId"] != "m1" || got["submitsOwnWork"] != false {
		t.Fatalf("answer: %v", got)
	}
	missing := p.call(setSubmitsOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, "leader-1", "/work-submission/seats/m1", map[string]string{"seatId": "m1"}, `{}`)
	if missing.Code != http.StatusBadRequest {
		t.Errorf("no value: %d", missing.Code)
	}
}

func TestOnlyALeaderOrTheOwnerMayTouchWorkSubmission(t *testing.T) {
	p := newSettingsWorld(t)
	for _, caller := range []string{"resident-1", "leader-2"} {
		if got := p.call(listSubmitters(p.reg, p.store, p.directoryFor), http.MethodGet, caller, "/x", map[string]string{"groupId": "g1"}, ""); got.Code != http.StatusForbidden {
			t.Errorf("%s listing: %d", caller, got.Code)
		}
		if got := p.call(turnOffOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, caller, "/x", map[string]string{"groupId": "g1"}, `{"submitsOwnWork":false}`); got.Code != http.StatusForbidden {
			t.Errorf("%s turning off: %d", caller, got.Code)
		}
		if got := p.call(setSubmitsOwnWork(p.reg, p.store, p.directoryFor), http.MethodPut, caller, "/x", map[string]string{"seatId": "m1"}, `{"submitsOwnWork":false}`); got.Code != http.StatusForbidden {
			t.Errorf("%s setting one: %d", caller, got.Code)
		}
	}
	if got := p.call(listSubmitters(p.reg, p.store, p.directoryFor), http.MethodGet, "stranger", "/x", map[string]string{"groupId": "g1"}, ""); got.Code != http.StatusNotFound {
		t.Errorf("stranger: %d", got.Code)
	}
	if got := p.call(listSubmitters(p.reg, p.store, p.directoryFor), http.MethodGet, "owner-1", "/x", map[string]string{"groupId": "g1"}, ""); got.Code != http.StatusOK {
		t.Errorf("owner: %d", got.Code)
	}
}
