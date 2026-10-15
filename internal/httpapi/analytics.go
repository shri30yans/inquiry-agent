package httpapi

import (
	"net/http"
	"strconv"

	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

func (s *Server) analytics(w http.ResponseWriter, r *http.Request, org string) {
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || (value != 7 && value != 30 && value != 90) {
			writeError(w, http.StatusBadRequest, "days must be 7, 30, or 90")
			return
		}
		days = value
	}
	if ids.Validate(org) != nil {
		writeError(w, http.StatusBadRequest, "invalid workspace")
		return
	}
	report, err := s.analyticsRepo.Report(r.Context(), org, days)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}
