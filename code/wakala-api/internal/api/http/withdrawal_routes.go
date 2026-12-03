package http

import (
	"net/http"

	"wakalaserver/internal/accounts"
	"wakalaserver/internal/withdrawal"
)

func registerWithdrawalRoute(mux *http.ServeMux, d *Deps, auth callers) {
	if d.WithdrawalServices == nil {
		return
	}
	handler := withdrawal.Handler{
		Services: d.WithdrawalServices,
		Caller:   func(r *http.Request) string { return accounts.IDFromContext(r.Context()) },
	}
	mux.HandleFunc("POST "+withdrawal.Path, auth.require(handler.ServeHTTP))
}
