package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

// accountSession is the single account bootstrap command used after provider
// authentication. Replays and concurrent tabs resolve the same persisted scope.
func (s *Server) accountSession(w http.ResponseWriter, r *http.Request) {
	var input *struct{}
	if !decodeRequest(w, r, &input, "account session requires an empty JSON object") {
		return
	}
	if input == nil {
		writeError(w, http.StatusBadRequest, "account session requires an empty JSON object")
		return
	}
	if !s.limitAction(w, r, "account-session", 60, time.Minute) {
		return
	}
	resolved, err := s.accounts.EnsureAccount(r.Context(), principal(r))
	if err != nil {
		s.writeAccountError(w, r, err)
		return
	}
	user, err := s.accounts.User(r.Context(), resolved.Principal.UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writePrincipalSession(w, r, http.StatusOK, resolved.Principal, sessionUser{ID: user.ID, Name: user.DisplayName, Email: user.Email})
}

func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, accounts.ErrOrgInactive):
		writeError(w, http.StatusForbidden, "your account is inactive; contact your account administrator")
	case errors.Is(err, accounts.ErrNotMember), errors.Is(err, identity.ErrPermissionDenied), errors.Is(err, identity.ErrUserDisabled):
		writeError(w, http.StatusForbidden, "you no longer have access to this account")
	case errors.Is(err, accounts.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid account details")
	default:
		s.serverError(w, r, err)
	}
}
