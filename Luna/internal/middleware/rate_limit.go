package middleware

import (
	"fmt"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

// visitor holds a rate.Limiter and the last time it was accessed (unix nanoseconds).
// lastSeen is updated and read concurrently via sync/atomic operations.
type visitor struct {
	limiter  *rate.Limiter
	lastSeen int64 // atomic, unix nanoseconds
}

func (v *visitor) touch() {
	atomic.StoreInt64(&v.lastSeen, time.Now().UnixNano())
}

func (v *visitor) idleSince() time.Duration {
	ns := atomic.LoadInt64(&v.lastSeen)
	return time.Duration(time.Now().UnixNano() - ns)
}

// RateLimiter enforces a per-user (or per-IP for anonymous requests) token-bucket limit.
// The bucket approximates a sliding window: each visitor gets `burst` tokens and tokens
// are replenished at `r` tokens/second (= requestsPerMinute/60).
type RateLimiter struct {
	visitors sync.Map   // key string → *visitor
	r        rate.Limit // refill rate (tokens/second)
	burst    int        // max burst == window capacity
}

// NewRateLimiter creates a RateLimiter allowing requestsPerMinute per key and starts
// a background goroutine that evicts stale entries every 5 minutes.
func NewRateLimiter(requestsPerMinute int) *RateLimiter {
	rl := &RateLimiter{
		r:     rate.Every(time.Minute / time.Duration(requestsPerMinute)),
		burst: requestsPerMinute,
	}
	go rl.cleanupLoop()
	return rl
}

// getVisitor returns (creating if necessary) the rate.Limiter for the given key.
func (rl *RateLimiter) getVisitor(key string) *rate.Limiter {
	v, loaded := rl.visitors.LoadOrStore(key, &visitor{
		limiter:  rate.NewLimiter(rl.r, rl.burst),
		lastSeen: time.Now().UnixNano(),
	})
	vis := v.(*visitor)
	if loaded {
		vis.touch()
	}
	return vis.limiter
}

// cleanupLoop removes visitors that have been idle for more than 10 minutes.
// It runs every 5 minutes in the background for the lifetime of the process.
func (rl *RateLimiter) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		rl.visitors.Range(func(key, value any) bool {
			if value.(*visitor).idleSince() > 10*time.Minute {
				rl.visitors.Delete(key)
			}
			return true
		})
	}
}

// Middleware returns a Gin handler that enforces the rate limit.
// Key selection:
//   - Authenticated request → "user:<userID>"
//   - Anonymous request     → "ip:<clientIP>"
//
// Exceeding the limit yields 429 Too Many Requests with a Retry-After: 60 header.
func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		var key string
		if id, exists := c.Get(UserIDKey); exists {
			key = fmt.Sprintf("user:%v", id)
		} else {
			key = "ip:" + c.ClientIP()
		}

		if !rl.getVisitor(key).Allow() {
			c.Header("Retry-After", "60")
			abortWithError(c, http.StatusTooManyRequests, "rate limit exceeded, try again in 60 seconds")
			return
		}

		c.Next()
	}
}
