package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"math"
	"mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zyphrlabs/inquiry-agent/internal/inbox"
	"github.com/zyphrlabs/inquiry-agent/internal/platform/ids"
)

// websiteRoutes exposes only visitor-scoped operations. These routes never
// accept an org/customer/conversation selector from an anonymous caller.
func (s *Server) websiteRoutes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("OPTIONS /public/v1/websites/{channelID}/{resource}", s.websitePreflight)
	mux.HandleFunc("POST /public/v1/websites/{channelID}/sessions", s.websiteCreateSession)
	mux.HandleFunc("GET /public/v1/websites/{channelID}/messages", s.websiteMessages)
	mux.HandleFunc("POST /public/v1/websites/{channelID}/messages", s.websitePostMessage)
	mux.HandleFunc("DELETE /public/v1/websites/{channelID}/session", s.websiteRevokeSession)
	return mux
}

func (s *Server) websiteOrigin(w http.ResponseWriter, r *http.Request) (string, bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Vary", "Origin")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if s.website == nil {
		writeError(w, http.StatusServiceUnavailable, "website messaging is unavailable")
		return "", false
	}
	channelID, origin := r.PathValue("channelID"), r.Header.Get("Origin")
	if ids.Validate(channelID) != nil || origin == "" || len(origin) > 512 {
		writeError(w, http.StatusBadRequest, "a valid website channel and Origin header are required")
		return "", false
	}
	if !s.websiteLimit(w, r, "request:"+channelID, 120, time.Minute) {
		return "", false
	}
	if err := s.website.CheckOrigin(r.Context(), channelID, origin); err != nil {
		s.websiteError(w, r, err)
		return "", false
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
	return origin, true
}

func (s *Server) websitePreflight(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.websiteOrigin(w, r); !ok {
		return
	}
	method := r.Header.Get("Access-Control-Request-Method")
	resource := r.PathValue("resource")
	allowed := (resource == "sessions" && method == http.MethodPost) || (resource == "messages" && (method == http.MethodGet || method == http.MethodPost)) || (resource == "session" && method == http.MethodDelete)
	if !allowed {
		writeError(w, http.StatusMethodNotAllowed, "unsupported website operation")
		return
	}
	for _, header := range strings.Split(r.Header.Get("Access-Control-Request-Headers"), ",") {
		switch strings.ToLower(strings.TrimSpace(header)) {
		case "", "authorization", "content-type":
		default:
			writeError(w, http.StatusBadRequest, "unsupported website request header")
			return
		}
	}
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	w.Header().Set("Access-Control-Max-Age", "300")
	w.WriteHeader(http.StatusNoContent)
}

func websiteJSON(w http.ResponseWriter, r *http.Request) bool {
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 32*1024)
	return true
}

func (s *Server) websiteCreateSession(w http.ResponseWriter, r *http.Request) {
	origin, ok := s.websiteOrigin(w, r)
	if !ok {
		return
	}
	if !s.websiteLimit(w, r, "session:"+r.PathValue("channelID"), 10, time.Minute) {
		return
	}
	if !websiteJSON(w, r) {
		return
	}
	var request *struct{}
	if !decodeRequest(w, r, &request, "session request must be an empty JSON object") {
		return
	}
	if request == nil {
		writeError(w, http.StatusBadRequest, "session request must be an empty JSON object")
		return
	}
	session, err := s.website.CreateSession(r.Context(), r.PathValue("channelID"), origin)
	if err != nil {
		s.websiteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, session)
}

func (s *Server) websiteToken(w http.ResponseWriter, r *http.Request, origin string) (string, bool) {
	parts := strings.Fields(r.Header.Get("Authorization"))
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || len(parts[1]) > 512 {
		writeError(w, http.StatusUnauthorized, "a valid visitor bearer token is required")
		return "", false
	}
	scope, err := s.website.ResolveSession(r.Context(), parts[1], origin)
	if err != nil {
		s.websiteError(w, r, err)
		return "", false
	}
	if scope.AccountID != r.PathValue("channelID") {
		writeError(w, http.StatusUnauthorized, "invalid visitor session")
		return "", false
	}
	return parts[1], true
}

func (s *Server) websitePostMessage(w http.ResponseWriter, r *http.Request) {
	origin, ok := s.websiteOrigin(w, r)
	if !ok {
		return
	}
	token, ok := s.websiteToken(w, r, origin)
	if !ok {
		return
	}
	tokenHash := sha256.Sum256([]byte(token))
	if !s.websiteLimit(w, r, "message:"+hex.EncodeToString(tokenHash[:]), 30, time.Minute) {
		return
	}
	if !websiteJSON(w, r) {
		return
	}
	var request struct {
		ClientRequestID string `json:"client_request_id"`
		Body            string `json:"body"`
	}
	if !decodeRequest(w, r, &request, "invalid website message") {
		return
	}
	if ids.Validate(request.ClientRequestID) != nil {
		writeError(w, http.StatusBadRequest, "client_request_id must be a UUID generated once per message")
		return
	}
	message, replay, err := s.website.PostMessage(r.Context(), token, origin, request.ClientRequestID, request.Body)
	if err != nil {
		s.websiteError(w, r, err)
		return
	}
	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	writeJSON(w, status, message)
}

func (s *Server) websiteMessages(w http.ResponseWriter, r *http.Request) {
	origin, ok := s.websiteOrigin(w, r)
	if !ok {
		return
	}
	token, ok := s.websiteToken(w, r, origin)
	if !ok {
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 1 || value > 100 {
			writeError(w, http.StatusBadRequest, "limit must be between 1 and 100")
			return
		}
		limit = value
	}
	cursor := r.URL.Query().Get("before")
	if len(cursor) > 512 {
		writeError(w, http.StatusBadRequest, "invalid message cursor")
		return
	}
	page, err := s.website.ListMessages(r.Context(), token, origin, cursor, limit)
	if err != nil {
		s.websiteError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) websiteRevokeSession(w http.ResponseWriter, r *http.Request) {
	origin, ok := s.websiteOrigin(w, r)
	if !ok {
		return
	}
	token, ok := s.websiteToken(w, r, origin)
	if !ok {
		return
	}
	if err := s.website.RevokeSession(r.Context(), token, origin); err != nil {
		s.websiteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) websiteError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, inbox.ErrWebsiteSessionLimit):
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "this website has reached its active visitor limit")
	case errors.Is(err, inbox.ErrWebsiteOriginDenied):
		writeError(w, http.StatusForbidden, "this origin is not allowed for the website channel")
	case errors.Is(err, inbox.ErrWebsiteSessionInvalid):
		writeError(w, http.StatusUnauthorized, "invalid or expired visitor session")
	case errors.Is(err, inbox.ErrWebsiteMessageConflict):
		writeError(w, http.StatusConflict, "client_request_id is already bound to a different message")
	case errors.Is(err, inbox.ErrWebsiteInvalidMessage):
		writeError(w, http.StatusBadRequest, "message must contain text and be at most 16 KiB")
	case errors.Is(err, inbox.ErrWebsiteInvalidCursor):
		writeError(w, http.StatusBadRequest, "invalid message cursor")
	case errors.Is(err, pgx.ErrNoRows):
		writeError(w, http.StatusNotFound, "website channel not found")
	default:
		s.serverError(w, r, err)
	}
}

// RemoteAddr is the immediate peer. Forwarded headers are deliberately not
// trusted here; production proxies must apply their own per-client edge limits.
func (s *Server) websiteLimit(w http.ResponseWriter, r *http.Request, action string, limit int, window time.Duration) bool {
	if s.limits == nil {
		writeError(w, http.StatusServiceUnavailable, "website request limits are unavailable")
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	allowed, retry := s.limits.allow("website:"+host+":"+action, limit, window, time.Now())
	if allowed {
		return true
	}
	seconds := int(math.Ceil(retry.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeError(w, http.StatusTooManyRequests, "too many website requests; try again shortly")
	return false
}
