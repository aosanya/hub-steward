package http

import (
	"context"
	"errors"
	"net/http"

	forms "github.com/aosanya/mwanachama-backend-forms"
	formsmodels "github.com/aosanya/mwanachama-backend-forms/models"
	formsroutes "github.com/aosanya/mwanachama-backend-forms/routes"
	"github.com/aosanya/mwanachama-backend-shared/dispatch"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
)

const formsPrefix = "/forms"

const formsInstancePrefix = "/instances/{instanceID}/forms"

func (d *Deps) registerFormsRoutes(mux *http.ServeMux, auth callers) {
	d.registerInstanceFormsRoutes(mux, d.Registry, auth)
	d.registerReportPromisesRoute(mux, d.Registry, auth)
	d.registerPromiseOutcomeRoute(mux, d.Registry, auth)
	d.registerGuardianSendRoutes(mux, d.Registry, auth)

	fm := d.Forms
	if fm == nil {
		return
	}
	writes := newAnonymousDoor(anonymousFormWritesPerMinute, anonymousFormBodyBytes)
	if d.Registry != nil {
		d.registerAgencyFormsRoutes(mux, auth, writes)
		return
	}
	for _, rt := range anonymousFormsRoutes(fm) {
		mux.HandleFunc(rt.Pattern(formsPrefix), writes.guardedWhenWriting(rt.Action, rt.Handler))
	}
	for _, rt := range formsroutes.OperatorRoutesFor(fm, d.serverFormsMount()) {
		mux.HandleFunc(rt.Pattern(formsPrefix), auth.require(rt.Handler))
	}
}

func (d *Deps) registerAgencyFormsRoutes(mux *http.ServeMux, auth callers, writes *anonymousDoor) {
	public := agencyFormRoutes{deps: d, public: true, build: anonymousFormsRoutes}
	for i, rt := range anonymousFormsRoutes(noLinkIssued{}) {
		mux.HandleFunc(rt.Pattern(formsPrefix), writes.guardedWhenWriting(rt.Action, public.handler(i)))
	}
	mount := d.serverFormsMount()
	operator := agencyFormRoutes{deps: d, build: func(fm forms.FormManager) []formsroutes.Route {
		return formsroutes.OperatorRoutesFor(fm, mount)
	}}
	for i, rt := range formsroutes.OperatorRoutesFor(noLinkIssued{}, mount) {
		mux.HandleFunc(rt.Pattern(formsPrefix), auth.require(operator.handler(i)))
	}
}

func (d *Deps) registerInstanceFormsRoutes(mux *http.ServeMux, reg agencies.Registry, auth callers) {
	if reg == nil {
		return
	}
	registerInstancePublicLinkRoutes(mux, reg, newAnonymousDoor(anonymousFormWritesPerMinute, anonymousFormBodyBytes))
	d.registerSendMarkRoutes(mux, reg, auth)
	d.registerStandingRoutes(mux, reg, auth)
	d.registerSetPageRoutes(mux, reg, auth)
	d.registerDocumentCatalogueRoutes(mux, reg, auth)
	d.registerMyWorkRoutes(mux, reg, auth)
	for i, rt := range formsGatedShape() {
		idx, action := i, rt.Action
		mux.HandleFunc(rt.Pattern(formsInstancePrefix), auth.require(func(w http.ResponseWriter, r *http.Request) {
			fm, role, err := formsManagerFor(r.Context(), reg, r.PathValue("instanceID"))
			if err != nil {
				writeInstanceErr(w, err)
				return
			}
			mount := d.instanceFormsMount(role)
			r = withPartition(r, r.PathValue("instanceID"))
			if refusedAsMissing(w, r, mount.Authorize, action) {
				return
			}
			mount.Authorize = nil
			promises, ok := takePublishedPromises(w, r, reg, action)
			if !ok {
				return
			}
			landed := sendsLanded(fm, reg, r.PathValue("instanceID"))
			recorded := sendsRecorded{FormManager: landed, catalogs: reg, instanceID: r.PathValue("instanceID")}
			owned := sendsNamingOwnFiles{FormManager: recorded, shelves: reg, instanceID: r.PathValue("instanceID")}
			named := sendsNamingRows{FormManager: owned, read: liveRowsOfTheAgency(reg, r.PathValue("instanceID"))}
			announced := surveysAnnounced{FormManager: named, audience: reg, instanceID: r.PathValue("instanceID"), rules: d.NotifyRules, agency: reg, promises: promises}
			noticed := sendsNoticed{FormManager: announced, audience: reg, instanceID: r.PathValue("instanceID")}
			handler := formsroutes.OperatorRoutesFor(noticed, mount)[idx].Handler
			if action == readMyWorkAction {
				serveWorkWithMarks(w, r, reg, handler)
				return
			}
			handler(w, r)
		}))
	}
}

func registerInstancePublicLinkRoutes(mux *http.ServeMux, reg agencies.Registry, writes *anonymousDoor) {
	unissued := formsroutes.PublicRoutes(noLinkIssued{})
	for i, rt := range formsAnonymousShape() {
		idx, namesAgency := i, rt.Action == openPublicLinkAction
		mux.HandleFunc(rt.Pattern(formsInstancePrefix), writes.guardedWhenWriting(rt.Action, func(w http.ResponseWriter, r *http.Request) {
			fm, err := reg.IssuingFormManager(r.Context(), r.PathValue("instanceID"))
			if errors.Is(err, agencies.ErrInstanceNotFound) {
				unissued[idx].Handler(w, r)
				return
			}
			if err != nil {
				writeInstanceErr(w, err)
				return
			}
			handler := formsroutes.PublicRoutes(fm)[idx].Handler
			if !namesAgency {
				handler(w, r)
				return
			}
			inst, err := reg.GetInstance(r.Context(), r.PathValue("instanceID"))
			if errors.Is(err, agencies.ErrInstanceNotFound) {
				unissued[idx].Handler(w, r)
				return
			}
			if err != nil {
				writeInstanceErr(w, err)
				return
			}
			serveNamingAgency(w, r, inst, handler)
		}))
	}
}

type noLinkIssued struct{ forms.FormManager }

func (noLinkIssued) OpenPublicLink(context.Context, string) (forms.ResolvedLink, error) {
	return forms.ResolvedLink{}, forms.ErrLinkNotFound
}

func (noLinkIssued) ShowPublicLink(context.Context, string) (forms.ResolvedLinkView, error) {
	return forms.ResolvedLinkView{}, forms.ErrLinkNotFound
}

func (noLinkIssued) PublicLinkQuestions(context.Context, string) ([]formsmodels.LinkedQuestion, error) {
	return nil, forms.ErrLinkNotFound
}

func (noLinkIssued) PublicLinkQuestionsIn(context.Context, string, string) ([]formsmodels.LinkedQuestion, error) {
	return nil, forms.ErrLinkNotFound
}

func (noLinkIssued) RegisterRespondent(context.Context, string, string) (forms.RespondentPublicView, error) {
	return forms.RespondentPublicView{}, forms.ErrLinkNotFound
}

func (noLinkIssued) DeclareChapter(context.Context, string, string, string, string, string) (forms.Declaration, error) {
	return forms.Declaration{}, forms.ErrLinkNotFound
}

func formsGatedShape() []formsroutes.Route { return formsShape().Gated }

func formsAnonymousShape() []formsroutes.Route { return formsShape().Anonymous }

func formsShape() dispatch.Split {
	s, err := dispatch.Parse(forms.Operations())
	if err != nil {
		panic("forms operations: " + err.Error())
	}
	return dispatch.Anonymous(dispatch.Shape(s), formsroutes.AnonymousActions...)
}

func (d *Deps) formsMount() formsroutes.Mount {
	return formsroutes.Mount{
		Authorize: d.authorizer(formsScope),
		Caller:    accounts.IDFromContext,
	}
}

func (d *Deps) serverFormsMount() formsroutes.Mount {
	mount := d.formsMount()
	mount.Authorize = d.failClosedAuthorizer(formsScope)
	return mount
}

func anonymousFormsRoutes(fm forms.FormManager) []formsroutes.Route {
	return formsroutes.PublicRoutes(fm)
}
