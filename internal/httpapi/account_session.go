package httpapi

import (
	"errors"
	"net/http"
	"strings"
	"time"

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
	resolved, err := s.id.EnsureAccount(r.Context(), principal(r))
	if err != nil {
		s.writeAccountError(w, r, err)
		return
	}
	user, err := s.id.Repository().GetUser(r.Context(), s.q, resolved.Principal.UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writePrincipalSession(w, r, http.StatusOK, resolved.Principal, sessionUser{ID: user.ID, Name: user.DisplayName, Email: user.Email})
}

// signup is a compatibility endpoint for older clients. Creation/replay shares
// the same locked domain command as accountSession; it has no independent owner.
func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name         string `json:"name"`
		Organization string `json:"organization"`
	}
	if !decodeRequest(w, r, &input, "invalid account request") {
		return
	}
	current := principal(r)
	name := strings.TrimSpace(input.Organization)
	created, err := s.id.CreateOrganizationForUser(r.Context(), current.Actor(), current.UserID, name, "")
	if err != nil {
		s.writeAccountError(w, r, err)
		return
	}
	refreshed, err := s.id.Principal(r.Context(), created.Owner.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	status := http.StatusOK
	if len(current.OrgIDs()) == 0 {
		status = http.StatusCreated
	}
	s.writePrincipalSession(w, r, status, refreshed, sessionUser{ID: created.Owner.ID, Name: created.Owner.DisplayName, Email: created.Owner.Email})
}

func (s *Server) writeAccountError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrOrgInactive):
		writeError(w, http.StatusForbidden, "your account is inactive; contact your account administrator")
	case errors.Is(err, identity.ErrNotMember), errors.Is(err, identity.ErrPermissionDenied), errors.Is(err, identity.ErrUserDisabled):
		writeError(w, http.StatusForbidden, "you no longer have access to this account")
	case errors.Is(err, identity.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "invalid account details")
	default:
		s.serverError(w, r, err)
	}
}
