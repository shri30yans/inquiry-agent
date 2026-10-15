package httpapi

import (
	"net/http"
	"time"
)

// Account selection is an explicit user command, separate from session
// resolution. An invite to an existing membership can use it to open that account.
func (s *Server) selectAccount(w http.ResponseWriter, r *http.Request) {
	var input struct {
		AccountID string `json:"account_id"`
	}
	if !decodeRequest(w, r, &input, "invalid account selection") {
		return
	}
	if !s.limitAction(w, r, "account-select", 60, time.Minute) {
		return
	}
	resolved, err := s.id.SelectAccount(r.Context(), principal(r), input.AccountID)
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
