package httpapi

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/channels"
	"github.com/zyphrlabs/inquiry-agent/internal/website"
)

const websiteIdentityCredential = "website_identity_hmac"

func (s *Server) websiteDiagnostics(w http.ResponseWriter, r *http.Request, org, id string) {
	diagnostics, err := s.website.Diagnostics(r.Context(), org, id)
	if err != nil {
		if errors.Is(err, website.ErrWebsiteSessionInvalid) {
			writeError(w, 404, "website channel not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, 200, diagnostics)
}

// rotateWebsiteIdentitySecret returns the new HMAC key once. Only ciphertext
// is persisted by the channel credential repository.
func (s *Server) rotateWebsiteIdentitySecret(w http.ResponseWriter, r *http.Request, org, id string) {
	if s.box == nil {
		writeError(w, http.StatusServiceUnavailable, "secret encryption is unavailable")
		return
	}
	account, err := s.channelRepo.Get(r.Context(), org, id)
	if err != nil {
		if errors.Is(err, channels.ErrNotFound) {
			writeError(w, 404, "website channel not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	if account.Channel != "website" {
		writeError(w, 404, "website channel not found")
		return
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		s.serverError(w, r, err)
		return
	}
	secret := hex.EncodeToString(raw)
	ciphertext, err := s.box.Seal(secret)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if err := s.channelRepo.SetCredential(r.Context(), org, id, websiteIdentityCredential, ciphertext); err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{"secret": secret})
}

func (s *Server) revokeWebsiteVisitor(w http.ResponseWriter, r *http.Request, org string) {
	conversationID := r.PathValue("id")
	if err := s.website.RevokeVisitor(r.Context(), org, conversationID); err != nil {
		if errors.Is(err, website.ErrWebsiteSessionInvalid) {
			writeError(w, 404, "website visitor not found")
			return
		}
		s.serverError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
