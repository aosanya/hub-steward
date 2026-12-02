package http

import (
	"net/http"

	"wakalaserver/internal/agencies"
)

type hubAgency struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

func hubAgenciesOf(instances []agencies.Instance) []hubAgency {
	out := make([]hubAgency, 0, len(instances))
	for _, instance := range instances {
		out = append(out, hubAgency{Kind: instance.Kind, Name: instance.Name})
	}
	return out
}

func listHubAgencies(reg agencies.Registry) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		instances, err := reg.ListInstances(r.Context())
		if err != nil {
			writeInternalErr(w, err)
			return
		}
		writeJSON(w, http.StatusOK, hubAgenciesOf(instances))
	}
}

func registerHubIdentityRoute(mux *http.ServeMux, reg agencies.Registry) {
	mux.HandleFunc("GET /agency", listHubAgencies(reg))
}
