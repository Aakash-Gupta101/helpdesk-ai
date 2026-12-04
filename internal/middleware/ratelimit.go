package middleware

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// idleAfter is how long a client's limiter is kept after its last request.
const idleAfter = 10 * time.Minute

// RateLimiter allows each client IP a number of requests per minute
// (course, lesson 19.3). It keeps the counts in memory, which works for one
// server; several servers would need a shared store such as Redis.
//
// Each IP gets a token bucket: it holds perMinute tokens, refills steadily,
// and each request takes one. An empty bucket means 429.
type RateLimiter struct {
	perMinute int
	mu        sync.Mutex // guards visitors and lastSweep: requests arrive on many goroutines
	visitors  map[string]*visitor
	lastSweep time.Time
	now       func() time.Time
}

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

func NewRateLimiter(perMinute int) *RateLimiter {
	return &RateLimiter{perMinute: perMinute, visitors: map[string]*visitor{}, now: time.Now}
}

func (l *RateLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()

	// Forget idle clients now and then, so the map cannot grow forever.
	if now.Sub(l.lastSweep) > time.Minute {
		for k, v := range l.visitors {
			if now.Sub(v.lastSeen) > idleAfter {
				delete(l.visitors, k)
			}
		}
		l.lastSweep = now
	}

	v, ok := l.visitors[key]
	if !ok {
		every := rate.Every(time.Minute / time.Duration(l.perMinute))
		v = &visitor{limiter: rate.NewLimiter(every, l.perMinute)}
		l.visitors[key] = v
	}
	v.lastSeen = now
	return v.limiter.AllowN(now, 1)
}

// Middleware rejects a client over its limit with 429 Too Many Requests.
func (l *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !l.allow(c.ClientIP()) {
			c.Header("Retry-After", strconv.Itoa(int(time.Minute/time.Second)))
			AbortWithError(c, http.StatusTooManyRequests, "rate_limited", "too many requests, slow down", nil)
			return
		}
		c.Next()
	}
}
