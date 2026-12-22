package middleware

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/saayaon/stockbox-backend/internal/domain"
	"github.com/saayaon/stockbox-backend/internal/platform/httpx"
)

// RateLimiter is a fixed-window counter per key, kept in memory. It is enough for one
// instance; with several instances behind a load balancer each enforces its own limit.
type RateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	now    func() time.Time
	hits   map[string]*window
}

type window struct {
	start time.Time
	count int
}

// NewRateLimiter allows limit hits per key per window.
func NewRateLimiter(limit int, per time.Duration, now func() time.Time) *RateLimiter {
	return &RateLimiter{limit: limit, window: per, now: now, hits: map[string]*window{}}
}

// Allow records a hit for key and reports whether it is within the limit.
func (l *RateLimiter) Allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	w, ok := l.hits[key]
	if !ok || t.Sub(w.start) >= l.window {
		if len(l.hits) > 10_000 {
			l.sweep(t)
		}
		l.hits[key] = &window{start: t, count: 1}
		return true
	}
	w.count++
	return w.count <= l.limit
}

func (l *RateLimiter) sweep(t time.Time) {
	for k, w := range l.hits {
		if t.Sub(w.start) >= l.window {
			delete(l.hits, k)
		}
	}
}

// RateLimit rejects a client that exceeds limiter's rate. trustProxy decides where the
// client's IP comes from.
func RateLimit(limiter *RateLimiter, trustProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow(ClientIP(r, trustProxy)) {
				w.Header().Set("Retry-After", "60")
				httpx.Error(w, r, domain.ErrRateLimited)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClientIP returns the caller's IP. X-Forwarded-For is trusted only when the server is
// configured to sit behind a proxy, because clients can set it themselves.
func ClientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			return strings.TrimSpace(strings.Split(xff, ",")[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
