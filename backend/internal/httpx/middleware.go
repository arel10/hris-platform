package httpx

import (
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"net/http"
	"net/netip"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Middleware func(http.Handler) http.Handler

func Chain(h http.Handler, mws ...Middleware) http.Handler {
	for _, mw := range slices.Backward(mws) {
		h = mw(h)
	}
	return h
}

// statusWriter melacak apakah header sudah ditulis agar Recover tidak merusak respons parsial
// sekaligus memungkinkan middleware AccessLog mencatat status HTTP.
type statusWriter struct {
	http.ResponseWriter
	status  int
	written bool
}

func (sw *statusWriter) WriteHeader(code int) {
	if !sw.written {
		sw.status = code
		sw.written = true
	}
	sw.ResponseWriter.WriteHeader(code)
}

func (sw *statusWriter) Write(p []byte) (int, error) {
	if !sw.written {
		sw.status = http.StatusOK
		sw.written = true
	}
	return sw.ResponseWriter.Write(p)
}

func (sw *statusWriter) Unwrap() http.ResponseWriter { return sw.ResponseWriter }

// RequestContext mengisi request id, IP, dan user agent dengan default loopback proxy.
func RequestContext() Middleware {
	return RequestContextWithProxies(defaultTrustedProxies)
}

// RequestContextWithProxies mengisi RequestInfo menggunakan daftar TRUSTED_PROXIES eksplisit.
func RequestContextWithProxies(trusted []netip.Prefix) Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ua := r.UserAgent()
			if len(ua) > 512 {
				ua = ua[:512]
			}
			ri := RequestInfo{RequestID: newRequestID(), IP: ClientIPWithProxies(r, trusted), UserAgent: ua}
			w.Header().Set("X-Request-Id", ri.RequestID)
			next.ServeHTTP(w, r.WithContext(WithRequestInfo(r.Context(), ri)))
		})
	}
}

// AccessLog mencatat metrik request HTTP terstruktur tanpa menyertakan query sensitif.
// Request yang melampaui ambang SLA 500 ms (SRS NFR-001) ditandai dengan level WARN.
func AccessLog() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r)
			ri := InfoFrom(r.Context())
			durMs := time.Since(start).Milliseconds()
			if durMs >= 500 {
				slog.Warn("http_slow_request",
					"request_id", ri.RequestID,
					"method", r.Method,
					"path", r.URL.Path,
					"status", sw.status,
					"duration_ms", durMs,
					"ip", ri.IP,
				)
				return
			}
			slog.Info("http_request",
				"request_id", ri.RequestID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"duration_ms", durMs,
				"ip", ri.IP,
			)
		})
	}
}

func Recover() Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			defer func() {
				if rec := recover(); rec != nil {
					ri := InfoFrom(r.Context())
					slog.Error("panic",
						"panic", rec,
						"request_id", ri.RequestID,
						"method", r.Method,
						"path", r.URL.Path,
						"stack", string(debug.Stack()),
					)
					if !sw.written {
						Fail(sw, r, ErrInternal)
					}
				}
			}()
			next.ServeHTTP(sw, r)
		})
	}
}

// SecurityHeaders menambahkan header keamanan standar; HSTS hanya dikirim bila enableHSTS=true (HTTPS).
func SecurityHeaders(enableHSTS ...bool) Middleware {
	hsts := len(enableHSTS) > 0 && enableHSTS[0]
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("X-Frame-Options", "DENY")
			h.Set("Referrer-Policy", "no-referrer")
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
			if hsts {
				h.Set("Strict-Transport-Security", "max-age=63072000; includeSubDomains")
			}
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
								break
							}
						}
					}
				}
				bad := origin != "" && !slices.Contains(allowed, origin)
				if sfs := r.Header.Get("Sec-Fetch-Site"); sfs != "" && sfs != "same-origin" && sfs != "none" {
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

// ---------- Rate limiter (in-memory, fixed window, bounded memory) ----------

const maxRateLimitEntries = 10_000

type RateLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string]*bucket
	stop   chan struct{}
	once   sync.Once
}

type bucket struct {
	count int
	reset time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	rl := &RateLimiter{
		limit:  limit,
		window: window,
		hits:   make(map[string]*bucket),
		stop:   make(chan struct{}),
	}
	ticker := time.NewTicker(window)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				rl.mu.Lock()
				rl.evictExpired(time.Now())
				rl.mu.Unlock()
			case <-rl.stop:
				return
			}
		}
	}()
	return rl
}

// Stop menghentikan goroutine pembersihan agar tidak bocor saat shutdown atau test.
func (rl *RateLimiter) Stop() {
	rl.once.Do(func() { close(rl.stop) })
}

func (rl *RateLimiter) evictExpired(now time.Time) {
	for k, b := range rl.hits {
		if now.After(b.reset) {
			delete(rl.hits, k)
		}
	}
}

func normalizeRateKey(key string) string {
	if len(key) <= 128 {
		return key
	}
	sum := sha256.Sum256([]byte(key))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (rl *RateLimiter) evictOldest() {
	var oldestKey string
	var oldestReset time.Time
	first := true
	for k, b := range rl.hits {
		if first || b.reset.Before(oldestReset) {
			oldestKey = k
			oldestReset = b.reset
			first = false
		}
	}
	if !first {
		delete(rl.hits, oldestKey)
	}
}

// Window mengembalikan durasi window limiter untuk header Retry-After.
func (rl *RateLimiter) Window() time.Duration { return rl.window }

// Allow mengembalikan false jika kunci melebihi batas pada window berjalan.
func (rl *RateLimiter) Allow(key string) bool {
	key = normalizeRateKey(key)
	rl.mu.Lock()
	defer rl.mu.Unlock()
	now := time.Now()
	b, ok := rl.hits[key]
	if !ok || now.After(b.reset) {
		if !ok && len(rl.hits) >= maxRateLimitEntries {
			rl.evictExpired(now)
			// Jika tetap penuh (serangan distribusi masif), buang entri tertua agar user sah tidak terkunci global.
			if len(rl.hits) >= maxRateLimitEntries {
				rl.evictOldest()
			}
		}
		b = &bucket{reset: now.Add(rl.window)}
		rl.hits[key] = b
	}
	b.count++
	return b.count <= rl.limit
}

var ErrTooMany = NewError(http.StatusTooManyRequests, "RATE_LIMITED", "Terlalu banyak percobaan. Coba lagi beberapa saat lagi.")

func RateLimitByIP(rl *RateLimiter) Middleware {
	retryAfter := strconv.Itoa(max(1, int(rl.window.Seconds())))
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !rl.Allow(InfoFrom(r.Context()).IP) {
				w.Header().Set("Retry-After", retryAfter)
				Fail(w, r, ErrTooMany)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
