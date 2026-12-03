package httpx

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"time"
)

type Middleware func(http.Handler) http.Handler

func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}

// RequestContext mengisi request id, IP, dan user agent.
func RequestContext() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ri := RequestInfo{RequestID: newRequestID(), IP: ClientIP(r), UserAgent: r.UserAgent()}
			w.Header().Set("X-Request-Id", ri.RequestID)
			next.ServeHTTP(w, r.WithContext(WithRequestInfo(r.Context(), ri)))
		})
	}
}

func Recover() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					slog.Error("panic", "panic", rec, "stack", string(debug.Stack()))
					Fail(w, r, ErrInternal)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func SecurityHeaders() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			next.ServeHTTP(w, r)
		})
	}
}

// OriginCheck: proteksi CSRF tambahan di atas SameSite=Lax untuk request mutasi.
func OriginCheck(allowed []string) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions:
			default:
				origin := r.Header.Get("Origin")
				if origin == "" {
					if ref := r.Header.Get("Referer"); ref != "" {
						origin = ref
						for _, a := range allowed {
							if strings.HasPrefix(ref, a+"/") || ref == a {
								origin = a
							}
						}
					}
				}
				bad := origin != "" && !slices.Contains(allowed, origin)
				if origin == "" && r.Header.Get("Sec-Fetch-Site") == "cross-site" {
					bad = true
				}
				if bad {
					Fail(w, r, NewError(http.StatusForbidden, "CSRF_REJECTED", "Origin request tidak diizinkan."))
					return
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ---------- Rate limiter (in-memory, fixed window) ----------

type RateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string]*bucket
}

type bucket struct {
	count int
	reset time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{limit: limit, window: window, hits: map[string]*bucket{}}
	go func() {
		for range time.Tick(window) {
			rl.mu.Lock()
			now := time.Now()
			for k, b := range rl.hits {
				if now.After(b.reset) {
					delete(rl.hits, k)
				}
			}
			rl.mu.Unlock()
		}
	}()
	return rl
}

// Allow mengembalikan false jika kunci melebihi batas pada window berjalan.
func (rl *RateLimiter) Allow(key string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.hits[key]
	if !ok || now.After(b.reset) {
		b = &bucket{reset: now.Add(rl.window)}
		rl.hits[key] = b
	}
	b.count++
	return b.count <= rl.limit
}

var ErrTooMany = NewError(http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak percobaan. Coba lagi beberapa saat lagi.")

func RateLimitByIP(rl *RateLimiter) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !rl.Allow(InfoFrom(r.Context()).IP) {
				w.Header().Set("Retry-After", "60")
				Fail(w, r, ErrTooMany)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
