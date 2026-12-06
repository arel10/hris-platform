package httpx

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

type ctxKey int

const reqInfoKey ctxKey = 1

// RequestInfo dibawa lewat context untuk response meta & audit log.
type RequestInfo struct {
	RequestID string
	IP        string
	UserAgent string
}

func WithRequestInfo(ctx context.Context, ri RequestInfo) context.Context {
	return context.WithValue(ctx, reqInfoKey, ri)
}

func InfoFrom(ctx context.Context) RequestInfo {
	ri, _ := ctx.Value(reqInfoKey).(RequestInfo)
	return ri
}

// ---------- Error ----------

type Detail struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

type APIError struct {
	Status  int      `json:"-"`
	Code    string   `json:"code"`
	Message string   `json:"message"`
	Details []Detail `json:"details,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func NewError(status int, code, msg string, details ...Detail) *APIError {
	return &APIError{Status: status, Code: code, Message: msg, Details: details}
}

var (
	ErrUnauthorized = NewError(http.StatusUnauthorized, "UNAUTHORIZED", "Sesi tidak valid atau telah berakhir.")
	ErrForbidden    = NewError(http.StatusForbidden, "FORBIDDEN", "Anda tidak memiliki izin untuk aksi ini.")
	ErrNotFound     = NewError(http.StatusNotFound, "NOT_FOUND", "Data tidak ditemukan.")
	ErrInternal     = NewError(http.StatusInternalServerError, "INTERNAL_ERROR", "Terjadi kesalahan pada server.")
)

func Validation(details ...Detail) *APIError {
	return NewError(http.StatusBadRequest, "VALIDATION_ERROR", "Data yang dikirim tidak valid.", details...)
}

// ---------- Response ----------

type envelope struct {
	Data  any            `json:"data,omitempty"`
	Error *APIError      `json:"error,omitempty"`
	Meta  map[string]any `json:"meta"`
}

func write(w http.ResponseWriter, r *http.Request, status int, env envelope) {
	if env.Meta == nil {
		env.Meta = map[string]any{}
	}
	env.Meta["request_id"] = InfoFrom(r.Context()).RequestID
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(env)
}

func JSON(w http.ResponseWriter, r *http.Request, status int, data any) {
	write(w, r, status, envelope{Data: data})
}

func JSONMeta(w http.ResponseWriter, r *http.Request, status int, data any, meta map[string]any) {
	write(w, r, status, envelope{Data: data, Meta: meta})
}

// Fail menulis error standar. Error non-APIError dicatat dan dijadikan 500 tanpa membocorkan detail.
func Fail(w http.ResponseWriter, r *http.Request, err error) {
	var ae *APIError
	if !errors.As(err, &ae) {
		slog.Error("unhandled error", "err", err, "request_id", InfoFrom(r.Context()).RequestID, "path", r.URL.Path)
		ae = ErrInternal
	}
	write(w, r, ae.Status, envelope{Error: ae})
}

// DecodeJSON membaca body JSON (maks 1MB), menolak field tak dikenal dan payload trailing.
func DecodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return NewError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran permintaan melebihi batas maksimal 1 MB.")
		}
		return Validation(Detail{Field: "body", Issue: "JSON tidak valid"})
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Validation(Detail{Field: "body", Issue: "JSON tidak valid"})
	}
	return nil
}

// DecodeOptionalJSON membaca body JSON opsional (mendukung body kosong pada HTTP/1.1 maupun HTTP/2).
func DecodeOptionalJSON(r *http.Request, dst any) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return NewError(http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "Ukuran permintaan melebihi batas maksimal 1 MB.")
		}
		return Validation(Detail{Field: "body", Issue: "JSON tidak valid"})
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return Validation(Detail{Field: "body", Issue: "JSON tidak valid"})
	}
	return nil
}

// ---------- Helpers ----------

func newRequestID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "req_" + hex.EncodeToString(b)
}

var defaultTrustedProxies = []netip.Prefix{
	netip.MustParsePrefix("127.0.0.1/32"),
	netip.MustParsePrefix("::1/128"),
}

func isTrustedProxy(addr netip.Addr, trusted []netip.Prefix) bool {
	addr = addr.Unmap()
	for _, pfx := range trusted {
		if pfx.Contains(addr) {
			return true
		}
	}
	return false
}

// ClientIP mengekstrak IP klien dengan default trusted proxy loopback saja.
func ClientIP(r *http.Request) string {
	return ClientIPWithProxies(r, defaultTrustedProxies)
}

// ClientIPWithProxies membaca X-Forwarded-For dari kanan ke kiri hanya bila peer berada di daftar
// TRUSTED_PROXIES, sehingga klien tidak dapat memalsukan IP lewat entri X-Forwarded-For paling kiri.
func ClientIPWithProxies(r *http.Request, trusted []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(strings.TrimSpace(host))
	if err != nil {
		return host
	}
	peer = peer.Unmap()
	if !isTrustedProxy(peer, trusted) {
		return peer.String()
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return peer.String()
	}
	parts := strings.Split(xff, ",")
	for _, part := range slices.Backward(parts) {
		cand, perr := netip.ParseAddr(strings.TrimSpace(part))
		if perr != nil {
			// Entri XFF tidak valid dari sisi luar: hentikan di peer terakhir yang terpercaya.
			return peer.String()
		}
		cand = cand.Unmap()
		if !isTrustedProxy(cand, trusted) {
			return cand.String()
		}
	}
	return peer.String()
}
