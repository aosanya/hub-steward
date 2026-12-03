package http

import (
	"net/http"
	"sort"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

const (
	myWorkPath       = formsInstancePrefix + "/my-work"
	listMyWorkAction = "forms.form.list_waiting"

	workStateOpen    = "open"
	workStateWaiting = "waiting"
	workStateMarked  = "marked"
)

type myWorkRow struct {
	FormID           string `json:"form_id"`
	Title            string `json:"title"`
	GroupID          string `json:"group_id"`
	Standing         bool   `json:"standing"`
	State            string `json:"state"`
	CanSend          bool   `json:"can_send"`
	SetAt            string `json:"set_at"`
	ClosesAt         string `json:"closes_at"`
	CriteriaTotal    int    `json:"criteria_total"`
	CriteriaAnswered int    `json:"criteria_answered"`
	WorkID           string `json:"work_id,omitempty"`
	SentAt           string `json:"sent_at,omitempty"`
	MarkingDoneAt    string `json:"marking_done_at,omitempty"`
	CriteriaRight    *int   `json:"criteria_right,omitempty"`
}

type myWorkList struct {
	Items   []myWorkRow `json:"items"`
	Open    int         `json:"open"`
	Waiting int         `json:"waiting"`
	Marked  int         `json:"marked"`
}

func (d *Deps) registerMyWorkRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	mux.HandleFunc("GET "+myWorkPath, auth.require(d.myWorkHandler(reg)))
}

func (d *Deps) myWorkHandler(reg agencies.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID := r.PathValue("instanceID")
		fm, role, err := formsManagerFor(r.Context(), reg, instanceID)
		if err != nil {
			writeInstanceErr(w, err)
			return
		}
		r = withPartition(r, instanceID)
		if refusedAsMissing(w, r, d.instanceFormsMount(role).Authorize, listMyWorkAction) {
			return
		}
		shelf := workShelf{reg: reg, instanceID: instanceID, caller: accounts.IDFromContext(r.Context()), forms: fm, rows: map[string]*myWorkRow{}}
		list, err := shelf.read(r.Context())
		if err != nil {
			writeMarkingErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, list)
	}
}

func listOfMyWork(rows map[string]*myWorkRow) myWorkList {
	list := myWorkList{Items: make([]myWorkRow, 0, len(rows))}
	for _, row := range rows {
		switch row.State {
		case workStateOpen:
			list.Open++
		case workStateWaiting:
			list.Waiting++
		case workStateMarked:
			list.Marked++
		}
		list.Items = append(list.Items, *row)
	}
	sort.Slice(list.Items, func(i, j int) bool {
		if list.Items[i].SetAt != list.Items[j].SetAt {
			return list.Items[i].SetAt > list.Items[j].SetAt
		}
		return list.Items[i].FormID < list.Items[j].FormID
	})
	return list
}
