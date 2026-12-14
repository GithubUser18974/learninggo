package middleware

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"learninggo/internal/delivery/http/responses"
)

// IPRateLimiter limits requests per client IP with a token bucket.
//
// Scope and limits:
//   - State is in memory and per process. With N instances behind a load
//     balancer a client gets up to N× the limit. A shared store (Redis) is
//     needed for an exact global limit.
//   - The client IP is taken from the TCP peer address (RemoteAddr), never
//     from X-Forwarded-For, which clients can forge. Behind a reverse proxy
//     every client shares the proxy's IP, so trusted-proxy handling must be
//     added before deploying behind one.
//
// Concurrency: the visitors map is guarded by mu. A background goroutine
// evicts idle entries so memory stays bounded under many distinct IPs; it
// stops when Stop is called.
type IPRateLimiter struct {
	limit rate.Limit
	burst int
	ttl   time.Duration

	mu       sync.Mutex
	visitors map[string]*visitor

	stop     chan struct{}
	stopOnce sync.Once
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// NewIPRateLimiter allows perMinute requests per IP per minute on average,
// with bursts of up to burst requests. Idle entries are forgotten after ttl.
func NewIPRateLimiter(perMinute, burst int, ttl time.Duration) *IPRateLimiter {
	l := &IPRateLimiter{
		limit:    rate.Limit(float64(perMinute) / 60.0),
		burst:    burst,
		ttl:      ttl,
		visitors: make(map[string]*visitor),
		stop:     make(chan struct{}),
	}
	go l.evictLoop()
	return l
}

// Stop ends the eviction goroutine. Safe to call more than once.
func (l *IPRateLimiter) Stop() {
	l.stopOnce.Do(func() { close(l.stop) })
}

// Middleware rejects requests over the limit with 429 and a Retry-After
// header (seconds until a token is available).
func (l *IPRateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reservation := l.limiterFor(clientIP(r)).Reserve()
		if delay := reservation.Delay(); delay > 0 {
			// Give the token back: a rejected request must not consume
			// capacity, or a client retrying early would be locked out longer.
			reservation.Cancel()
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(delay.Seconds()))))
			responses.Error(w, r, http.StatusTooManyRequests, responses.CodeRateLimited, "too many requests, please retry later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (l *IPRateLimiter) limiterFor(ip string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()

	v, ok := l.visitors[ip]
	if !ok {
		v = &visitor{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.visitors[ip] = v
	}
	v.lastSeen = time.Now()
	return v.limiter
}

func (l *IPRateLimiter) evictLoop() {
	ticker := time.NewTicker(l.ttl)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			l.evictIdle(time.Now())
		}
	}
}

func (l *IPRateLimiter) evictIdle(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, v := range l.visitors {
		if now.Sub(v.lastSeen) > l.ttl {
			delete(l.visitors, ip)
		}
	}
}

// clientIP returns the host part of the TCP peer address.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		// RemoteAddr without a port (unusual, e.g. some test setups):
		// use it whole rather than grouping all such clients together.
		return r.RemoteAddr
	}
	return host
}
