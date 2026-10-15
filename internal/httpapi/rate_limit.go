package httpapi

import (
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const maxRateLimitEntries = 50_000

type rateWindow struct {
	started time.Time
	count   int
}

// requestLimits is an in-process backstop for expensive authenticated actions.
// Deployments with multiple API replicas should also enforce distributed edge
// limits; these per-process limits are not a substitute for them.
type requestLimits struct {
	mu       sync.Mutex
	entries  map[string]rateWindow
	requests uint64
}

func newRequestLimits() *requestLimits {
	return &requestLimits{entries: make(map[string]rateWindow)}
}

func (l *requestLimits) allow(key string, limit int, window time.Duration, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.requests++
	if l.requests%1024 == 0 {
		for entryKey, entry := range l.entries {
			if now.Sub(entry.started) >= window {
				delete(l.entries, entryKey)
			}
		}
	}
	entry, exists := l.entries[key]
	if !exists || now.Sub(entry.started) >= window {
		if len(l.entries) >= maxRateLimitEntries {
			return false, time.Second
		}
		l.entries[key] = rateWindow{started: now, count: 1}
		return true, 0
	}
	if entry.count >= limit {
		return false, entry.started.Add(window).Sub(now)
	}
	entry.count++
	l.entries[key] = entry
	return true, 0
}

func (s *Server) limitAction(w http.ResponseWriter, r *http.Request, action string, limit int, window time.Duration) bool {
	if s.limits == nil {
		return true
	}
	p := principal(r)
	org := requestOrg(p, r)
	key := p.UserID + ":" + org + ":" + action
	allowed, retry := s.limits.allow(key, limit, window, time.Now())
	if allowed {
		return true
	}
	seconds := int(math.Ceil(retry.Seconds()))
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	writeError(w, http.StatusTooManyRequests, "too many requests; try again shortly")
	return false
}
