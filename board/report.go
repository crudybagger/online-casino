package main

import (
	_ "embed"
	"net/http"
)

// Immutable version 1 of the product, deliberately outside the static web root.
//
//go:embed fair.csv
var fairReport []byte

func (s *HTTPServer) report(w http.ResponseWriter, r *http.Request) {
	user, err := s.sessionToken(r)
	if err != nil {
		s.handleError(w, r, err)
		return
	}
	paid, err := s.payments.entitled(r.Context(), user)
	if err != nil {
		checkoutUnavailable(w, r)
		return
	}
	if !paid {
		writeAPIError(w, r, apiError{403, "PURCHASE_REQUIRED", "Report purchase required."})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="fair-rounds-v1.csv"`)
	w.Write(fairReport)
}
