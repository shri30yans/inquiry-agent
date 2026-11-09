package httpapi

import (
	"errors"
	"net/http"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

// Session projection never provisions an account. Only the explicit account
// session command (or invitation acceptance) may establish its persisted scope.
func (s *Server) writePrincipalSession(w http.ResponseWriter, r *http.Request, status int, p identity.Principal, user sessionUser) {
	current, err := s.accounts.CurrentAccount(r.Context(), p)
	if err != nil && !errors.Is(err, accounts.ErrNotFound) {
		s.writeAccountError(w, r, err)
		return
	}
	var account *workspaceSummary
	if err == nil {
		p = current.Principal
		account = &workspaceSummary{ID: current.Account.ID, Name: current.Account.Name, Role: string(current.Membership.Role)}
	}
	workspaces, err := s.accounts.Workspaces(r.Context(), p)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	items := make([]workspaceSummary, 0, len(workspaces))
	for _, workspace := range workspaces {
		items = append(items, workspaceSummary{ID: workspace.Organization.ID, Name: workspace.Organization.Name, Role: string(workspace.Role)})
	}
	writeJSON(w, status, sessionResponse{User: user, Account: account, Workspaces: items})
}
