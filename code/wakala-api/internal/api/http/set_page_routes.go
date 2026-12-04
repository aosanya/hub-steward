package http

import (
	"errors"
	"net/http"

	mwanachamaactor "github.com/aosanya/mwanachama-backend-actor"
	forms "github.com/aosanya/mwanachama-backend-forms"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

const (
	setTargetsPath = formsInstancePrefix + "/set-targets"
	setPagesPath   = formsInstancePrefix + "/set-pages"
	aimAction      = "forms.target.create"
	targetGroup    = "group"
	targetPerson   = "person"
)

var (
	errNoSuchTarget = errors.New("no such group or learner")
	errBadPage      = errors.New("a page needs a title, a kind of target, a target and at least one question with a prompt")
)

type setDesk struct {
	caller    string
	directory mwanachamaactor.UserManager
	forms     forms.FormManager
	invited   invitedSeatHolders
}

func (d *Deps) registerSetPageRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	mux.HandleFunc("GET "+setTargetsPath, auth.require(d.setPageHandler(reg, readSetTargets)))
	mux.HandleFunc("POST "+setPagesPath, auth.require(d.setPageHandler(reg, postSetPage)))
}

func (d *Deps) setPageHandler(reg agencies.Registry, serve func(http.ResponseWriter, *http.Request, setDesk)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instanceID := r.PathValue("instanceID")
		fm, role, err := formsManagerFor(r.Context(), reg, instanceID)
		if err != nil {
			writeInstanceErr(w, err)
			return
		}
		r = withPartition(r, instanceID)
		if refusedAsMissing(w, r, d.aimAuthorizer(role), aimAction) {
			return
		}
		directory, err := reg.ActorManager(r.Context(), instanceID)
		if err != nil {
			writeInstanceErr(w, err)
			return
		}
		announced := surveysAnnounced{FormManager: fm, audience: reg, instanceID: instanceID, rules: d.NotifyRules, agency: reg}
		invited := invitedSeatHolders{reg: reg, directory: directory, instanceID: instanceID}
		serve(w, r, setDesk{caller: accounts.IDFromContext(r.Context()), directory: directory, forms: announced, invited: invited})
	}
}

func (d *Deps) aimAuthorizer(role string) dispatch.Authorizer {
	authorize := d.instanceFormsMount(role).Authorize
	if role == agencies.RoleResident {
		return d.residentOrRoleHolding(authorize, []string{aimAction})
	}
	return authorize
}

func writeSetPageErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errNoSuchTarget):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errBadPage), errors.Is(err, forms.ErrInvalidForm), errors.Is(err, forms.ErrInvalidQuestion),
		errors.Is(err, forms.ErrMissingTitle), errors.Is(err, forms.ErrMissingPrompt), errors.Is(err, forms.ErrInvalidTarget):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, forms.ErrNotApproved), errors.Is(err, forms.ErrAwaitingApproval):
		writeErr(w, http.StatusConflict, err.Error())
	default:
		writeInstanceErr(w, err)
	}
}
