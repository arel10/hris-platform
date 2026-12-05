package audit

import (
	"context"
	"encoding/json"
	"net"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"hris/internal/httpx"
)

// Execer dipenuhi oleh *pgxpool.Pool maupun pgx.Tx sehingga audit dapat ditulis dalam transaksi yang sama dengan mutasinya.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type Severity string

const (
	SeverityInfo Severity = "INFO"
	SeverityHigh Severity = "HIGH"
)

type Entry struct {
	ActorUserID *uuid.UUID
	Action      string
	EntityType  string
	EntityID    *uuid.UUID
	Severity    Severity
	OldValues   any
	NewValues   any
}

type Logger struct{}

func NewLogger() *Logger { return &Logger{} }

var sensitiveKeys = []string{"password", "token", "secret", "recovery", "national_id", "nik", "npwp", "account_number", "hash", "totp", "authorization", "cookie", "bpjs"}

// Mask menyamarkan field rahasia secara rekursif sebelum disimpan.
func Mask(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			if isSensitive(k, val) {
				out[k] = "***"
			} else {
				out[k] = Mask(val)
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, val := range t {
			out[i] = Mask(val)
		}
		return out
	default:
		return v
	}
}

func isSensitive(key string, val any) bool {
	k := strings.ToLower(key)
	// Metadata non-rahasia hanya diizinkan bila tipe & panjang nilainya sesuai (mencegah bypass via nama key).
	switch {
	case strings.HasSuffix(k, "_set"):
		if _, ok := val.(bool); ok {
			return false
		}
	case strings.HasSuffix(k, "_count"):
		switch val.(type) {
		case int, int64, float64:
			return false
		}
	case strings.HasSuffix(k, "_last4"):
		if s, ok := val.(string); ok && len([]rune(s)) <= 4 {
			return false
		}
	}
	for _, s := range sensitiveKeys {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

func toMasked(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic any
	if err := json.Unmarshal(raw, &generic); err != nil {
		return nil, err
	}
	return json.Marshal(Mask(generic))
}

// Log menulis satu baris audit. IP dan user agent diambil dari context request.
func (l *Logger) Log(ctx context.Context, q Execer, e Entry) error {
	oldV, err := toMasked(e.OldValues)
	if err != nil {
		return err
	}
	newV, err := toMasked(e.NewValues)
	if err != nil {
		return err
	}
	sev := e.Severity
	if sev == "" {
		sev = SeverityInfo
	}
	ri := httpx.InfoFrom(ctx)
	var ip *string
	if net.ParseIP(ri.IP) != nil {
		ip = &ri.IP
	}
	var ua *string
	if ri.UserAgent != "" {
		u := ri.UserAgent
		if len(u) > 512 {
			u = u[:512]
		}
		ua = &u
	}
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `INSERT INTO audit_logs
		(id, actor_user_id, action, entity_type, entity_id, severity, old_values, new_values, ip_address, user_agent)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::inet,$10)`,
		id, e.ActorUserID, e.Action, e.EntityType, e.EntityID, string(sev), oldV, newV, ip, ua)
	return err
}

var _ Execer = pgx.Tx(nil)
