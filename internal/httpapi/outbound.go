package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/app"
)

func (s *Server) configureOutboundWebhook(w http.ResponseWriter, r *http.Request, org string) {
	var input struct {
		URL string `json:"url"`
	}
	if !decodeRequest(w, r, &input, "invalid webhook configuration") {
		return
	}
	secret, err := s.outbound.Configure(r.Context(), org, input.URL)
	if err != nil {
		if errors.Is(err, app.ErrInvalidOutbound) {
			writeError(w, http.StatusBadRequest, "invalid HTTPS webhook URL")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		Secret string `json:"signing_secret"`
	}{secret})
}

func (s *Server) outboundDeliveries(w http.ResponseWriter, r *http.Request, org string) {
	limit, offset, ok := pageRequest(w, r, 50, 200)
	if !ok {
		return
	}
	items, err := s.outbound.List(r.Context(), org, limit, offset)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Items any `json:"items"`
	}{items})
}

func (s *Server) replayOutboundDelivery(w http.ResponseWriter, r *http.Request, org, id string) {
	if err := s.outbound.Replay(r.Context(), org, id); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
