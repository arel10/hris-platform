package security

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Stage menyatakan tingkat sesi yang dibawa token.
type Stage string

const (
	// StageFull: sesi penuh (password + 2FA bila dipersyaratkan).
	StageFull Stage = "full"
	// StageSetup2FA: password valid, role mewajibkan 2FA tetapi belum didaftarkan. Hanya boleh akses setup 2FA.
	StageSetup2FA Stage = "setup_2fa"
	// StagePending2FA: password valid, menunggu kode TOTP. Hanya boleh akses /auth/2fa/verify.
	StagePending2FA Stage = "pending_2fa"
)

const (
	AccessTTL  = 15 * time.Minute
	PendingTTL = 5 * time.Minute
)

type Claims struct {
	Stage        Stage `json:"stg"`
	TokenVersion int   `json:"tv,omitempty"`
	jwt.RegisteredClaims
}

func (c Claims) UserID() (uuid.UUID, error) { return uuid.Parse(c.Subject) }

type JWTManager struct{ secret []byte }

func NewJWTManager(secret []byte) *JWTManager { return &JWTManager{secret: secret} }

func (m *JWTManager) Issue(userID uuid.UUID, stage Stage, ttl time.Duration) (string, error) {
	return m.IssueVersioned(userID, stage, ttl, 0)
}

// IssueVersioned menyematkan token_version user agar logout/ganti password/ubah role dapat membatalkan JWT seketika.
func (m *JWTManager) IssueVersioned(userID uuid.UUID, stage Stage, ttl time.Duration, tokenVersion int) (string, error) {
	now := time.Now()
	exp := now.Add(ttl)
	claims := Claims{
		Stage:        stage,
		TokenVersion: tokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "hris-api",
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

func (m *JWTManager) Parse(token string) (*Claims, error) {
	claims := &Claims{}
	t, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		return m.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("hris-api"), jwt.WithExpirationRequired())
	if err != nil || !t.Valid {
		return nil, errors.New("token tidak valid")
	}
	return claims, nil
}
