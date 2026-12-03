package http

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	mwanachamafiles "github.com/aosanya/mwanachama-backend-files"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/agencies"
	"wakalaserver/internal/holderexport"
)

const (
	holderExportPath          = "GET /instances/{instanceID}/holders/{holder_id}/export"
	largestExportPhotosBytes  = 200 << 20
	exportLinkLifetime        = 5 * time.Minute
	exportLinkKeyBytes        = 32
	holderExportNotSetUpError = "the export is not set up for this agency"
)

type heldExport struct {
	wiring  agencies.HolderWiring
	handler http.Handler
}

type holderExports struct {
	d    *Deps
	mu   sync.Mutex
	held map[string]heldExport
}

func registerHolderExportRoute(mux *http.ServeMux, d *Deps, auth callers) {
	if d.Registry == nil || d.Audit == nil {
		return
	}
	exports := &holderExports{d: d, held: map[string]heldExport{}}
	mux.HandleFunc(holderExportPath, auth.require(exports.serve))
}

func (e *holderExports) serve(w http.ResponseWriter, r *http.Request) {
	handler, err := e.handlerFor(r.Context(), r.PathValue("instanceID"))
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	if handler == nil {
		writeErr(w, http.StatusServiceUnavailable, holderExportNotSetUpError)
		return
	}
	inner := r.Clone(r.Context())
	inner.URL = &url.URL{Path: "/holders/" + r.PathValue("holder_id") + "/export", RawQuery: r.URL.RawQuery}
	handler.ServeHTTP(w, inner)
}

func (e *holderExports) handlerFor(ctx context.Context, instanceID string) (http.Handler, error) {
	wiring, found, err := agencies.HolderWiringOf(ctx, e.d.Registry, instanceID)
	if err != nil || !found {
		return nil, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if held, ok := e.held[instanceID]; ok && sameWiring(held.wiring, wiring) {
		return held.handler, nil
	}
	deps, err := e.depsFor(ctx, instanceID, wiring)
	if err != nil {
		return nil, err
	}
	built := holderexport.NewHandler(deps)
	e.held[instanceID] = heldExport{wiring: wiring, handler: built}
	return built, nil
}

func sameWiring(a, b agencies.HolderWiring) bool {
	return a.MinutesBetween == b.MinutesBetween && slices.Equal(a.Subjects, b.Subjects) && slices.Equal(a.PhotoPaths, b.PhotoPaths)
}

func (e *holderExports) depsFor(ctx context.Context, instanceID string, wiring agencies.HolderWiring) (holderexport.Deps, error) {
	directory, err := e.d.Registry.ActorManager(ctx, instanceID)
	if err != nil {
		return holderexport.Deps{}, err
	}
	catalog, err := e.d.Registry.CatalogManager(ctx, instanceID, formsCatalogMount)
	if err != nil {
		return holderexport.Deps{}, err
	}
	files, err := e.d.Registry.FileManager(ctx, instanceID)
	if err != nil {
		return holderexport.Deps{}, err
	}
	links, err := exportLinks(files)
	if err != nil {
		return holderexport.Deps{}, err
	}
	return holderexport.Deps{
		Delegations: directory,
		Records:     holderexport.CatalogRecords{Catalog: catalog, Subjects: wiring.Subjects},
		Writer:      catalog,
		Photos:      holderexport.LinkedPhotos{Links: links},
		Audit:       e.d.Audit,
		Config:      holderexport.Config{PhotoPaths: wiring.PhotoPaths, LargestPhotosBytes: largestExportPhotosBytes, MinutesBetween: wiring.MinutesBetween},
		Identify:    func(r *http.Request) (string, string) { return accounts.IDFromContext(r.Context()), instanceID },
		Now:         time.Now,
	}, nil
}

func exportLinks(files mwanachamafiles.FileManager) (*mwanachamafiles.Reader, error) {
	key := make([]byte, exportLinkKeyBytes)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	staff := func(context.Context, string, mwanachamafiles.Folder, mwanachamafiles.File) (mwanachamafiles.Standing, error) {
		return mwanachamafiles.StandingStaff, nil
	}
	return mwanachamafiles.NewReader(files, staff, key, exportLinkLifetime)
}
