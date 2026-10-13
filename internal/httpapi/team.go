package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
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
		links, err := s.id.ListOpenInviteLinks(r.Context(), p, org)
		if err != nil {
			s.writeIdentityError(w, r, err)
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
	issued, err := s.id.CreateInviteLink(r.Context(), principal(r), org, role, in.Note)
	if err != nil {
		s.writeIdentityError(w, r, err)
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
	if err := s.id.RevokeInviteLink(r.Context(), principal(r), org, id); err != nil {
		s.writeIdentityError(w, r, err)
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
	if _, err := s.id.ChangeRole(r.Context(), principal(r), org, userID, role); err != nil {
		s.writeIdentityError(w, r, err)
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
	if _, err := s.id.RevokeMembership(r.Context(), principal(r), org, userID); err != nil {
		s.writeIdentityError(w, r, err)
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
	preview, err := s.id.PreviewInviteLink(r.Context(), in.Token)
	if err != nil {
		s.writeIdentityError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, invitationPreviewResponse{WorkspaceName: preview.OrganizationName, Role: string(preview.Role), ExpiresAt: preview.ExpiresAt})
}

// acceptInvitation joins the signed-in user to the link's workspace and
// returns the refreshed session.
func (s *Server) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	var in invitationTokenRequest
	if !decodeRequest(w, r, &in, "invalid invitation") {
		return
	}
	p := principal(r)
	if _, err := s.id.AcceptInviteLink(r.Context(), p, in.Token); err != nil {
		s.writeIdentityError(w, r, err)
		return
	}
	refreshed, err := s.id.Principal(r.Context(), p.UserID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writePrincipalSession(w, r, http.StatusOK, refreshed, sessionUser{ID: p.UserID, Name: p.DisplayName})
}

// signupWithInvitation creates an account for someone joining through an
// invite link, signs them in and accepts the link. Unlike /signup it creates
// no workspace. The link is checked first so an unusable link creates nothing.
func (s *Server) signupWithInvitation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeRequest(w, r, &in, "invalid sign-up request") {
		return
	}
	if _, err := s.id.PreviewInviteLink(r.Context(), in.Token); err != nil {
		s.writeIdentityError(w, r, err)
		return
	}
	user, err := s.id.RegisterUser(r.Context(), identity.RegisterUserInput{Email: in.Email, DisplayName: in.Name, Password: in.Password})
	if err != nil {
		switch {
		case errors.Is(err, identity.ErrDuplicateEmail):
			writeError(w, http.StatusConflict, "an account already uses this email; sign in to accept the invitation")
		case errors.Is(err, identity.ErrInvalidInput), errors.Is(err, identity.ErrWeakPassword):
			writeError(w, http.StatusBadRequest, "provide your name, a valid email and a password of at least 10 characters")
		default:
			s.serverError(w, r, err)
		}
		return
	}
	session, err := s.id.Login(r.Context(), identity.LoginInput{Email: in.Email, Password: in.Password, IP: remoteIP(r), UserAgent: r.UserAgent()})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.setCookie(w, session.Token)
	p, err := s.id.Principal(r.Context(), user.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	// The account now exists and is signed in. If the link was consumed in the
	// meantime the person can still ask for a new link and accept it.
	if _, err := s.id.AcceptInviteLink(r.Context(), p, in.Token); err != nil {
		s.writeIdentityError(w, r, err)
		return
	}
	s.writeSession(w, r, http.StatusCreated, user)
}

func (s *Server) listMembers(r *http.Request, org string) ([]workspaceMember, error) {
	rows, err := s.q.Query(r.Context(), `SELECT u.id::text,u.display_name,u.email::text,m.role FROM organization_memberships m JOIN users u ON u.id=m.user_id WHERE m.org_id=$1::uuid AND m.status='active' AND u.status='active' ORDER BY lower(u.display_name),u.email`, org)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]workspaceMember, 0)
	for rows.Next() {
		var item workspaceMember
		if err := rows.Scan(&item.ID, &item.DisplayName, &item.Email, &item.Role); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// writeIdentityError maps identity domain errors to HTTP responses.
func (s *Server) writeIdentityError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, identity.ErrPermissionDenied), errors.Is(err, identity.ErrNotMember):
		writeError(w, http.StatusForbidden, "permission denied")
	case errors.Is(err, identity.ErrInviteLinkUnusable):
		writeError(w, http.StatusGone, "this invite link is invalid, expired or already used; ask for a new one")
	case errors.Is(err, identity.ErrAlreadyMember):
		writeError(w, http.StatusConflict, "you are already a member of this workspace")
	case errors.Is(err, identity.ErrLastOwner):
		writeError(w, http.StatusConflict, "a workspace must keep at least one owner")
	case errors.Is(err, identity.ErrInvalidRole), errors.Is(err, identity.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, "check the role and note and try again")
	case errors.Is(err, identity.ErrNotFound):
		writeError(w, http.StatusNotFound, "not found")
	default:
		s.serverError(w, r, err)
	}
}

func newInviteLinkView(link identity.InviteLink) inviteLinkView {
	return inviteLinkView{ID: link.ID, Role: string(link.Role), Note: link.Note, CreatedAt: link.CreatedAt, ExpiresAt: link.ExpiresAt}
}
