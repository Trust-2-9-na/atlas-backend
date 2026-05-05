package middlewares

import (
	"net"
	"net/http"
	"sync"
	"time"

	"atlas-erp/services/core/utils"
)

type rateLimitBucket struct {
	count     int
	resetAt   time.Time
	updatedAt time.Time
}

var (
	rateLimitMu      sync.Mutex
	rateLimitBuckets = map[string]rateLimitBucket{}
)

func RateLimit(maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := clientIP(r) + ":" + r.URL.Path
			now := time.Now()

			rateLimitMu.Lock()
			bucket := rateLimitBuckets[key]
			if bucket.resetAt.IsZero() || now.After(bucket.resetAt) {
				bucket = rateLimitBucket{resetAt: now.Add(window)}
			}
			bucket.count++
			bucket.updatedAt = now
			rateLimitBuckets[key] = bucket
			allowed := bucket.count <= maxRequests
			rateLimitMu.Unlock()

			if !allowed {
				utils.TooManyRequests(w, "too many requests", nil)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func cleanupRateLimitBuckets(maxAge time.Duration) {
	rateLimitMu.Lock()
	defer rateLimitMu.Unlock()

	now := time.Now()
	for key, bucket := range rateLimitBuckets {
		if now.Sub(bucket.updatedAt) > maxAge {
			delete(rateLimitBuckets, key)
		}
	}
}

func clientIP(r *http.Request) string {
	if value := r.Header.Get("X-Forwarded-For"); value != "" {
		host, _, err := net.SplitHostPort(value)
		if err == nil {
			return host
		}
		return value
	}
	if value := r.Header.Get("X-Real-IP"); value != "" {
		return value
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
