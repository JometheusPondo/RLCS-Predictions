package api

import "net/http"

// listInsights serves the selected event's Prediction Insights. Every number
// is built from locked matches only, so nothing here reveals an open pick.
func (s *server) listInsights(w http.ResponseWriter, r *http.Request) {
	rows, err := s.eventDB(r).Insights(r.Context())
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
