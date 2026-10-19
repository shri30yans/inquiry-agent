package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/accounts"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/invites"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// Team management: who belongs to a workspace and how new teammates join.
// The identity service authorizes and audits every change; these handlers
// translate HTTP and map domain errors to responses.

type teamResponse struct {
	Members     []workspaceMember `json:"members"`
	InviteLinks []inviteLinkView  `json:"invite_links"`
	CanManage   bool              `json:"can_manage"`
}

type inviteLinkView struct {
	ID        string    `json:"id"`
	Role      string    `json:"role"`
	Note      string    `json:"note"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

type inviteLinkCreatedResponse struct {
	inviteLinkView
	// URL contains the bearer token. It is returned only once, at creation.
	URL string `json:"url"`
}

type invitationPreviewResponse struct {
	WorkspaceID   string    `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	Role          string    `json:"role"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type invitationTokenRequest struct {
	Token string `json:"token"`
}

// joinPath is the browser route that accepts an invite link. The token rides
// in the URL fragment so it never reaches server logs or Referer headers.
const joinPath = "/app/join#"

func (s *Server) team(w http.ResponseWriter, r *http.Request, org string) {
	p := principal(r)
	members, err := s.listMembers(r, org)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := teamResponse{Members: members, InviteLinks: []inviteLinkView{}, CanManage: p.Can(org, identity.ActionOrgManage)}
	if out.CanManage {
		links, err := s.invites.ListOpenInviteLinks(r.Context(), p, org)
		if err != nil {
			s.writeAccountInviteError(w, r, err)
			return
		}
		for _, link := range links {
			out.InviteLinks = append(out.InviteLinks, newInviteLinkView(link))
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) createInviteLink(w http.ResponseWriter, r *http.Request, org string) {
	var in struct {
		Role string `json:"role"`
		Note string `json:"note"`
	}
	if !decodeRequest(w, r, &in, "invalid invite link request") {
		return
	}
	role, err := identity.ParseRole(in.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, "choose a role: owner, admin or agent")
		return
	}
	issued, err := s.invites.CreateInviteLink(r.Context(), principal(r), org, role, in.Note)
	if err != nil {
		s.writeAccountInviteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, inviteLinkCreatedResponse{
		inviteLinkView: newInviteLinkView(issued.InviteLink),
		URL:            s.cfg.BaseURL + joinPath + issued.Token,
	})
}

func (s *Server) revokeInviteLink(w http.ResponseWriter, r *http.Request, org string) {
	id := r.PathValue("id")
	if ids.Validate(id) != nil {
		writeError(w, http.StatusBadRequest, "invalid invite link id")
		return
	}
	if err := s.invites.RevokeInviteLink(r.Context(), principal(r), org, id); err != nil {
		s.writeAccountInviteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) changeMemberRole(w http.ResponseWriter, r *http.Request, org string) {
	userID := r.PathValue("userID")
	if ids.Validate(userID) != nil {
		writeError(w, http.StatusBadRequest, "invalid member id")
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !decodeRequest(w, r, &in, "invalid role change") {
		return
	}
	role, err := identity.ParseRole(in.Role)
	if err != nil {
		writeError(w, http.StatusBadRequest, "choose a role: owner, admin or agent")
		return
	}
	if _, err := s.accounts.ChangeRole(r.Context(), principal(r), org, userID, role); err != nil {
		s.writeAccountInviteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) removeMember(w http.ResponseWriter, r *http.Request, org string) {
	userID := r.PathValue("userID")
	if ids.Validate(userID) != nil {
		writeError(w, http.StatusBadRequest, "invalid member id")
		return
	}
	if _, err := s.accounts.RevokeMembership(r.Context(), principal(r), org, userID); err != nil {
		s.writeAccountInviteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// previewInvitation is unauthenticated: holding the token is what entitles the
// caller to see which workspace and role it grants.
func (s *Server) previewInvitation(w http.ResponseWriter, r *http.Request) {
	var in invitationTokenRequest
	if !decodeRequest(w, r, &in, "invalid invitation") {
		return
	}
	preview, err := s.invites.PreviewInviteLink(r.Context(), in.Token)
	if err != nil {
		s.writeAccountInviteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, invitationPreviewResponse{WorkspaceID: preview.OrganizationID, WorkspaceName: preview.OrganizationName, Role: string(preview.Role), ExpiresAt: preview.ExpiresAt})
}

// acceptInvitation joins the signed-in user to the link's workspace and
// returns the refreshed session.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var in invitationTokenRequest
	if !decodeRequest(w, r, &in, "invalid invitation") {
		return
	}
	p := principal(r)
	if _, err := s.invites.AcceptInviteLink(r.Context(), p, in.Token); err != nil {
		s.writeAccountInviteError(w, r, err)
		return
	}
	refreshed, err := s.accounts.Principal(r.Context(), p.UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writePrincipalSession(w, r, http.StatusOK, refreshed, sessionUser{ID: p.UserID, Name: p.DisplayName})
}

func (s *Server) listMembers(r *http.Request, org string) ([]workspaceMember, error) {
	members, err := s.accounts.ActiveMemberProfiles(r.Context(), org)
	if err != nil {
		return nil, err
	}
	out := make([]workspaceMember, 0, len(members))
	for _, member := range members {
		out = append(out, workspaceMember{ID: member.ID, DisplayName: member.DisplayName, Email: member.Email, Role: string(member.Role)})
	}
	return out, nil
}

// writeAccountInviteError maps account and invite failures to HTTP responses.
func (s *Server) writeAccountInviteError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrPermissionDenied), errors.Is(err, accounts.ErrNotMember), errors.Is(err, invites.ErrNotMember):
		writeError(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, invites.ErrInviteLinkUnusable):
		writeError(w, http.StatusGone, "this invite link is invalid, expired or already used; ask for a new one")
	case errors.Is(err, accounts.ErrOrgInactive), errors.Is(err, invites.ErrOrgInactive), errors.Is(err, identity.ErrUserDisabled), errors.Is(err, invites.ErrUserDisabled):
		writeError(w, http.StatusForbidden, "you no longer have access to this account")
	case errors.Is(err, accounts.ErrAlreadyMember), errors.Is(err, invites.ErrAlreadyMember):
		writeError(w, http.StatusConflict, "you are already a member of this account")
	case errors.Is(err, accounts.ErrLastOwner):
		writeError(w, http.StatusConflict, "an account must keep at least one owner")
	case errors.Is(err, identity.ErrInvalidRole), errors.Is(err, accounts.ErrInvalidInput), errors.Is(err, invites.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "check the role and note and try again")
	case errors.Is(err, accounts.ErrNotFound), errors.Is(err, invites.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	default:
		s.serverError(w, r, err)
	}
}

func newInviteLinkView(link invites.InviteLink) inviteLinkView {
	return inviteLinkView{ID: link.ID, Role: string(link.Role), Note: link.Note, CreatedAt: link.CreatedAt, ExpiresAt: link.ExpiresAt}
}
