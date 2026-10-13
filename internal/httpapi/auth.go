package httpapi

import (
	"context"
	"errors"
	"github.com/zyphrlabs/inquiry-agent/internal/identity"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/config"
	"net"
	"net/http"
	"strings"
)

type ctxKey int

const principalKey ctxKey = 1

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, e := r.Cookie("session"); e == nil {
			token = c.Value
		}
		if token == "" {
			token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		var p identity.Principal
		var e error
		if s.verifier != nil {
			p, e = s.id.AuthenticateAssertion(r.Context(), s.verifier, token)
		} else {
			p, e = s.id.Authenticate(r.Context(), token)
		}
		if e != nil {
			writeError(w, 401, "authentication required")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
	})
}
func principal(r *http.Request) identity.Principal {
	p, _ := r.Context().Value(principalKey).(identity.Principal)
	return p
}
func (s *Server) signup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Name, Password, Organization string }
	if !decodeRequest(w, r, &in, "invalid sign-up request") {
		return
	}
	if len(in.Password) < 10 {
		writeError(w, 400, "provide email, name, organization and a password of at least 10 characters")
		return
	}
	slug := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(in.Organization), " ", "-"))
	_, e := s.id.CreateOrganization(r.Context(), identity.Actor{Type: identity.ActorSystem}, identity.NewOrganizationInput{Name: in.Organization, Slug: slug, Timezone: "UTC", OwnerEmail: in.Email, OwnerDisplayName: in.Name, OwnerPassword: in.Password})
	if e != nil {
		switch {
		case errors.Is(e, identity.ErrDuplicateEmail), errors.Is(e, identity.ErrDuplicateSlug):
			writeError(w, http.StatusConflict, "email or workspace name is already in use")
		case errors.Is(e, identity.ErrInvalidInput), errors.Is(e, identity.ErrWeakPassword):
			writeError(w, http.StatusBadRequest, "provide valid workspace and account details")
		default:
			s.logError(r.Context(), "workspace creation failed", "error", e)
			writeError(w, http.StatusInternalServerError, "workspace could not be created")
		}
		return
	}
	result, e := s.id.Login(r.Context(), identity.LoginInput{Email: in.Email, Password: in.Password, IP: remoteIP(r), UserAgent: r.UserAgent()})
	if e != nil {
		writeError(w, 500, "account created; sign in to continue")
		return
	}
	s.setCookie(w, result.Token)
	s.writeSession(w, r, http.StatusCreated, result.User)
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeRequest(w, r, &in, "invalid sign-in request") {
		return
	}
	x, e := s.id.Login(r.Context(), identity.LoginInput{Email: in.Email, Password: in.Password, IP: remoteIP(r), UserAgent: r.UserAgent()})
	if e != nil {
		if errors.Is(e, identity.ErrInvalidCredentials) || errors.Is(e, identity.ErrUserDisabled) {
			writeError(w, http.StatusUnauthorized, "email or password is incorrect")
			return
		}
		// Do not disguise infrastructure or session-persistence failures as a
		// bad password. The generic response keeps the cause private from clients;
		// the redacting structured logger records it for operators.
		s.logError(r.Context(), "login could not be completed", "error", e)
		writeError(w, http.StatusInternalServerError, "sign in is temporarily unavailable")
		return
	}
	s.setCookie(w, x.Token)
	s.writeSession(w, r, http.StatusOK, x.User)
}

// writeSession responds with the signed-in user and every workspace they can
// open, so the browser learns names and roles without a second request.
func (s *Server) writeSession(w http.ResponseWriter, r *http.Request, status int, user identity.User) {
	p, err := s.id.Principal(r.Context(), user.ID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.writePrincipalSession(w, r, status, p, sessionUser{ID: user.ID, Name: user.DisplayName, Email: user.Email})
}

func (s *Server) writePrincipalSession(w http.ResponseWriter, r *http.Request, status int, p identity.Principal, user sessionUser) {
	workspaces, err := s.id.Workspaces(r.Context(), p)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	out := sessionResponse{User: user, Workspaces: make([]workspaceSummary, 0, len(workspaces))}
	for _, ws := range workspaces {
		out.Workspaces = append(out.Workspaces, workspaceSummary{ID: ws.Organization.ID, Name: ws.Organization.Name, Role: string(ws.Role)})
	}
	writeJSON(w, status, out)
}

// remoteIP returns the address portion of net/http's RemoteAddr, which is
// normally "host:port". PostgreSQL's inet type accepts the IP only, never the
// transport port. Forwarded headers are deliberately ignored here because the
// handler has no trusted-proxy configuration.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = strings.Trim(r.RemoteAddr, "[]")
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.String()
	}
	return ""
}

func (s *Server) setCookie(w http.ResponseWriter, t string) {
	http.SetCookie(w, &http.Cookie{Name: "session", Value: t, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: s.cfg.Mode == config.ModeProduction, MaxAge: int(s.cfg.Auth.SessionTTL.Seconds())})
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie("session"); e == nil {
		_, _ = s.id.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "", Path: "/", HttpOnly: true, MaxAge: -1})
	writeJSON(w, 200, operationResponse{OK: true})
}
