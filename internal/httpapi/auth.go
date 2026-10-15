package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/zyphrlabs/inquiry-agent/internal/identity"
)

type ctxKey int

const principalKey ctxKey = 1

func (s *Server) auth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization := strings.Fields(r.Header.Get("Authorization"))
		token := ""
		if len(authorization) == 2 && strings.EqualFold(authorization[0], "Bearer") {
			token = authorization[1]
		}
		p, err := s.id.AuthenticateAssertion(r.Context(), s.verifier, token)
		if err != nil {
			if errors.Is(err, identity.ErrInvalidToken) || errors.Is(err, identity.ErrEmailUnconfirmed) || errors.Is(err, identity.ErrUserDisabled) || token == "" {
				writeError(w, http.StatusUnauthorized, "authentication required")
			} else if errors.Is(err, identity.ErrAuthLinkConflict) {
				writeError(w, http.StatusConflict, "this verified email cannot be linked to the existing Inquiry profile")
			} else {
				s.serverError(w, r, err)
			}
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey, p)))
	})
}

func principal(r *http.Request) identity.Principal {
	p, _ := r.Context().Value(principalKey).(identity.Principal)
	return p
}
