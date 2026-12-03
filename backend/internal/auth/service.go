package auth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"hris/internal/audit"
	"hris/internal/config"
	"hris/internal/httpx"
	"hris/internal/mailer"
	"hris/internal/rbac"
	"hris/internal/security"
)

const (
	maxFailedAttempts = 5
	lockDuration      = 15 * time.Minute
	refreshTTL        = 7 * 24 * time.Hour
	activationTTL     = 48 * time.Hour
	recoveryCodeCount = 8
)

var (
	errInvalidCreds = httpx.NewError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email atau password salah.")
	errLocked       = httpx.NewError(http.StatusLocked, "ACCOUNT_LOCKED", "Akun dikunci sementara karena terlalu banyak percobaan gagal. Coba lagi dalam 15 menit.")
	errBadCode      = httpx.NewError(http.StatusUnauthorized, "INVALID_2FA_CODE", "Kode verifikasi tidak valid.")
	errBadActivate  = httpx.NewError(http.StatusBadRequest, "INVALID_ACTIVATION_TOKEN", "Tautan aktivasi tidak valid atau sudah kedaluwarsa.")
)

type Service struct {
	pool   *pgxpool.Pool
	cfg    *config.Config
	jwt    *security.JWTManager
	cipher *security.Cipher
	audit  *audit.Logger
	mail   *mailer.Mailer
	loader *rbac.Loader
}

func NewService(pool *pgxpool.Pool, cfg *config.Config, jwt *security.JWTManager, c *security.Cipher,
	a *audit.Logger, m *mailer.Mailer, loader *rbac.Loader) *Service {
	return &Service{pool: pool, cfg: cfg, jwt: jwt, cipher: c, audit: a, mail: m, loader: loader}
}

type userRow struct {
	ID           uuid.UUID
	Email        string
	FullName     string
	PasswordHash *string
	Status       string
	Attempts     int
	LockedUntil  *time.Time
	TOTPEnabled  bool
	TOTPSecret   []byte
	TOTPLastStep int64
	Recovery     []byte
	Requires2FA  bool
}

const userSelect = `SELECT u.id, u.email, u.full_name, u.password_hash, u.status, u.failed_login_attempts, u.locked_until,
	u.totp_enabled, u.totp_secret_enc, u.totp_last_step, u.recovery_codes_hash, r.requires_2fa
	FROM users u JOIN roles r ON r.id = u.role_id `

func scanUser(row pgx.Row) (*userRow, error) {
	u := &userRow{}
	err := row.Scan(&u.ID, &u.Email, &u.FullName, &u.PasswordHash, &u.Status, &u.Attempts, &u.LockedUntil,
		&u.TOTPEnabled, &u.TOTPSecret, &u.TOTPLastStep, &u.Recovery, &u.Requires2FA)
	return u, err
}

func (s *Service) userByEmail(ctx context.Context, email string) (*userRow, error) {
	return scanUser(s.pool.QueryRow(ctx, userSelect+`WHERE u.email = $1`, email))
}

func (s *Service) userByID(ctx context.Context, id uuid.UUID) (*userRow, error) {
	return scanUser(s.pool.QueryRow(ctx, userSelect+`WHERE u.id = $1`, id))
}

func (s *Service) logf(ctx context.Context, actor *uuid.UUID, action, entity string, entityID *uuid.UUID, sev audit.Severity, nv any) {
	if err := s.audit.Log(ctx, s.pool, audit.Entry{ActorUserID: actor, Action: action, EntityType: entity,
		EntityID: entityID, Severity: sev, NewValues: nv}); err != nil {
		slog.Error("gagal menulis audit log", "action", action, "err", err)
	}
}

// ---------- Cookies & sesi ----------

func (s *Service) cookie(name, value, path string, ttl time.Duration) *http.Cookie {
	c := &http.Cookie{Name: name, Value: value, Path: path, Domain: s.cfg.CookieDomain, HttpOnly: true,
		Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode}
	if ttl > 0 {
		c.MaxAge = int(ttl.Seconds())
	} else {
		c.MaxAge = -1
	}
	return c
}

func (s *Service) clearCookies(w http.ResponseWriter) {
	http.SetCookie(w, s.cookie(rbac.CookieAccess, "", "/", 0))
	http.SetCookie(w, s.cookie(rbac.CookieRefresh, "", "/", 0))
	http.SetCookie(w, s.cookie(rbac.CookiePending, "", "/api/v1/auth", 0))
}

// startSession menerbitkan access token + refresh token (family baru atau lanjutan rotasi).
func (s *Service) startSession(ctx context.Context, w http.ResponseWriter, userID uuid.UUID, stage security.Stage, family *uuid.UUID) error {
	access, _, err := s.jwt.Issue(userID, stage, security.AccessTTL)
	if err != nil {
		return err
	}
	raw, err := security.RandomToken()
	if err != nil {
		return err
	}
	fam := uuid.New()
	if family != nil {
		fam = *family
	}
	ri := httpx.InfoFrom(ctx)
	id, _ := uuid.NewV7()
	_, err = s.pool.Exec(ctx, `INSERT INTO refresh_tokens (id, user_id, token_hash, family_id, ip_address, user_agent, expires_at)
		VALUES ($1,$2,$3,$4,NULLIF($5,'')::inet,NULLIF($6,''),$7)`,
		id, userID, security.HashToken(raw), fam, ri.IP, ri.UserAgent, time.Now().Add(refreshTTL))
	if err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(rbac.CookieAccess, access, "/", security.AccessTTL))
	http.SetCookie(w, s.cookie(rbac.CookieRefresh, raw, "/", refreshTTL))
	http.SetCookie(w, s.cookie(rbac.CookiePending, "", "/api/v1/auth", 0))
	return nil
}

func (s *Service) revokeAllSessions(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	return err
}

func stageFor(u *userRow) security.Stage {
	if u.Requires2FA && !u.TOTPEnabled {
		return security.StageSetup2FA
	}
	return security.StageFull
}

// ---------- Me ----------

type PermissionDTO struct {
	Code  string     `json:"code"`
	Scope rbac.Scope `json:"scope"`
}

type MeDTO struct {
	ID          uuid.UUID       `json:"id"`
	Email       string          `json:"email"`
	FullName    string          `json:"full_name"`
	Role        map[string]any  `json:"role"`
	Stage       security.Stage  `json:"stage"`
	TOTPEnabled bool            `json:"totp_enabled"`
	Requires2FA bool            `json:"requires_2fa"`
	Permissions []PermissionDTO `json:"permissions"`
}

func MeFromPrincipal(p *rbac.Principal) MeDTO {
	perms := make([]PermissionDTO, 0, len(p.Perms))
	for code, sc := range p.Perms {
		perms = append(perms, PermissionDTO{Code: code, Scope: sc})
	}
	// urutan deterministik
	for i := 1; i < len(perms); i++ {
		for j := i; j > 0 && perms[j].Code < perms[j-1].Code; j-- {
			perms[j], perms[j-1] = perms[j-1], perms[j]
		}
	}
	if p.Stage != security.StageFull {
		perms = []PermissionDTO{} // sebelum 2FA selesai tidak ada akses fitur
	}
	return MeDTO{ID: p.UserID, Email: p.Email, FullName: p.FullName,
		Role:  map[string]any{"id": p.RoleID, "code": p.RoleCode, "name": p.RoleName},
		Stage: p.Stage, TOTPEnabled: p.TOTPEnabled, Requires2FA: p.Requires2FA, Permissions: perms}
}

func (s *Service) me(ctx context.Context, userID uuid.UUID, stage security.Stage) (MeDTO, error) {
	p, err := s.loader.Load(ctx, userID, stage)
	if err != nil {
		return MeDTO{}, err
	}
	return MeFromPrincipal(p), nil
}

// ---------- Login ----------

type LoginResult struct {
	Requires2FA      bool   `json:"requires_2fa"`
	Requires2FASetup bool   `json:"requires_2fa_setup"`
	TempToken        string `json:"temp_token,omitempty"`
	Me               *MeDTO `json:"me,omitempty"`
}

func (s *Service) Login(ctx context.Context, w http.ResponseWriter, email, password string) (*LoginResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	u, err := s.userByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		security.BurnPasswordCheck(password)
		s.logf(ctx, nil, "LOGIN_FAILED", "AUTH", nil, audit.SeverityInfo, map[string]any{"email": email, "reason": "unknown_user"})
		return nil, errInvalidCreds
	}
	if err != nil {
		return nil, err
	}

	if u.Status == "LOCKED" {
		if u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
			s.logf(ctx, &u.ID, "LOGIN_BLOCKED", "USER", &u.ID, audit.SeverityInfo, map[string]any{"reason": "locked"})
			return nil, errLocked
		}
		if _, err := s.pool.Exec(ctx, `UPDATE users SET status='ACTIVE', failed_login_attempts=0, locked_until=NULL, updated_at=NOW() WHERE id=$1`, u.ID); err != nil {
			return nil, err
		}
		u.Status, u.Attempts = "ACTIVE", 0
	}
	if u.Status != "ACTIVE" || u.PasswordHash == nil {
		security.BurnPasswordCheck(password)
		s.logf(ctx, &u.ID, "LOGIN_FAILED", "USER", &u.ID, audit.SeverityInfo, map[string]any{"reason": "status_" + strings.ToLower(u.Status)})
		return nil, errInvalidCreds
	}
	if !security.VerifyPassword(password, *u.PasswordHash) {
		if err := s.registerFailure(ctx, u.ID, "wrong_password"); err != nil {
			return nil, err
		}
		return nil, errInvalidCreds
	}

	if u.TOTPEnabled {
		tok, _, err := s.jwt.Issue(u.ID, security.StagePending2FA, security.PendingTTL)
		if err != nil {
			return nil, err
		}
		http.SetCookie(w, s.cookie(rbac.CookiePending, tok, "/api/v1/auth", security.PendingTTL))
		return &LoginResult{Requires2FA: true, TempToken: tok}, nil
	}

	stage := stageFor(u)
	if _, err := s.pool.Exec(ctx, `UPDATE users SET failed_login_attempts=0, last_login_at=NOW(), updated_at=NOW() WHERE id=$1`, u.ID); err != nil {
		return nil, err
	}
	if err := s.startSession(ctx, w, u.ID, stage, nil); err != nil {
		return nil, err
	}
	s.logf(ctx, &u.ID, "LOGIN_SUCCESS", "USER", &u.ID, audit.SeverityInfo, map[string]any{"stage": string(stage), "two_factor": false})
	me, err := s.me(ctx, u.ID, stage)
	if err != nil {
		return nil, err
	}
	return &LoginResult{Requires2FASetup: stage == security.StageSetup2FA, Me: &me}, nil
}

// registerFailure menaikkan counter gagal dan mengunci akun setelah batas tercapai.
func (s *Service) registerFailure(ctx context.Context, userID uuid.UUID, reason string) error {
	var attempts int
	err := s.pool.QueryRow(ctx, `UPDATE users SET failed_login_attempts = failed_login_attempts + 1, updated_at = NOW()
		WHERE id = $1 RETURNING failed_login_attempts`, userID).Scan(&attempts)
	if err != nil {
		return err
	}
	s.logf(ctx, &userID, "LOGIN_FAILED", "USER", &userID, audit.SeverityInfo, map[string]any{"reason": reason, "attempts": attempts})
	if attempts >= maxFailedAttempts {
		_, err = s.pool.Exec(ctx, `UPDATE users SET status='LOCKED', locked_until=$2, updated_at=NOW() WHERE id=$1`,
			userID, time.Now().Add(lockDuration))
		s.logf(ctx, &userID, "ACCOUNT_LOCKED", "USER", &userID, audit.SeverityHigh, map[string]any{"locked_minutes": int(lockDuration.Minutes())})
		_ = s.revokeAllSessions(ctx, userID)
		return err
	}
	return nil
}

// ---------- 2FA verify ----------

func (s *Service) checkTOTP(secret, code string, lastStep int64) (int64, bool) {
	now := time.Now()
	for _, off := range []int64{0, -1, 1} {
		t := now.Add(time.Duration(off*30) * time.Second)
		step := t.Unix() / 30
		if step <= lastStep {
			continue
		}
		want, err := totp.GenerateCodeCustom(secret, t, totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
		if err == nil && subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

func normalizeRecovery(c string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(c), " ", ""))
}

func isSixDigits(c string) bool {
	if len(c) != 6 {
		return false
	}
	for _, r := range c {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (s *Service) Verify2FA(ctx context.Context, w http.ResponseWriter, userID uuid.UUID, code string) (*LoginResult, error) {
	u, err := s.userByID(ctx, userID)
	if err != nil {
		return nil, httpx.ErrUnauthorized
	}
	if u.Status == "LOCKED" && u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
		return nil, errLocked
	}
	if u.Status != "ACTIVE" || !u.TOTPEnabled || u.TOTPSecret == nil {
		return nil, httpx.ErrUnauthorized
	}

	code = strings.TrimSpace(code)
	usedRecovery := false
	if isSixDigits(code) {
		secret, err := s.cipher.Decrypt(u.TOTPSecret, u.ID[:])
		if err != nil {
			return nil, err
		}
		step, ok := s.checkTOTP(string(secret), code, u.TOTPLastStep)
		if !ok {
			if err := s.registerFailure(ctx, u.ID, "wrong_totp"); err != nil {
				return nil, err
			}
			return nil, errBadCode
		}
		if _, err := s.pool.Exec(ctx, `UPDATE users SET totp_last_step=$2 WHERE id=$1`, u.ID, step); err != nil {
			return nil, err
		}
	} else {
		ok, err := s.consumeRecoveryCode(ctx, u, normalizeRecovery(code))
		if err != nil {
			return nil, err
		}
		if !ok {
			if err := s.registerFailure(ctx, u.ID, "wrong_recovery_code"); err != nil {
				return nil, err
			}
			return nil, errBadCode
		}
		usedRecovery = true
	}

	if _, err := s.pool.Exec(ctx, `UPDATE users SET failed_login_attempts=0, last_login_at=NOW(), updated_at=NOW() WHERE id=$1`, u.ID); err != nil {
		return nil, err
	}
	if err := s.startSession(ctx, w, u.ID, security.StageFull, nil); err != nil {
		return nil, err
	}
	s.logf(ctx, &u.ID, "LOGIN_SUCCESS", "USER", &u.ID, audit.SeverityInfo, map[string]any{"stage": "full", "two_factor": true})
	if usedRecovery {
		s.logf(ctx, &u.ID, "RECOVERY_CODE_USED", "USER", &u.ID, audit.SeverityHigh, nil)
	}
	me, err := s.me(ctx, u.ID, security.StageFull)
	if err != nil {
		return nil, err
	}
	return &LoginResult{Me: &me}, nil
}

func (s *Service) consumeRecoveryCode(ctx context.Context, u *userRow, code string) (bool, error) {
	if len(u.Recovery) == 0 || code == "" {
		return false, nil
	}
	var hashes []string
	if err := json.Unmarshal(u.Recovery, &hashes); err != nil {
		return false, err
	}
	h := security.HashToken(code)
	for i, existing := range hashes {
		if subtle.ConstantTimeCompare([]byte(existing), []byte(h)) == 1 {
			rest := append(append([]string{}, hashes[:i]...), hashes[i+1:]...)
			b, _ := json.Marshal(rest)
			// kondisi WHERE memastikan kode yang sama tidak bisa dipakai dua kali secara paralel
			tag, err := s.pool.Exec(ctx, `UPDATE users SET recovery_codes_hash=$2, updated_at=NOW() WHERE id=$1 AND recovery_codes_hash=$3`, u.ID, b, u.Recovery)
			if err != nil {
				return false, err
			}
			return tag.RowsAffected() == 1, nil
		}
	}
	return false, nil
}

// ---------- 2FA setup ----------

type Setup2FAResult struct {
	Secret     string `json:"secret"`
	OTPAuthURI string `json:"otpauth_uri"`
}

func (s *Service) Setup2FA(ctx context.Context, p *rbac.Principal) (*Setup2FAResult, error) {
	u, err := s.userByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if u.TOTPEnabled {
		return nil, httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif. Hubungi Super Admin untuk reset.")
	}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: s.cfg.TOTPIssuer, AccountName: u.Email, Period: 30,
		Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
	if err != nil {
		return nil, err
	}
	enc, err := s.cipher.Encrypt([]byte(key.Secret()), u.ID[:])
	if err != nil {
		return nil, err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET totp_secret_enc=$2, updated_at=NOW() WHERE id=$1`, u.ID, enc); err != nil {
		return nil, err
	}
	s.logf(ctx, &u.ID, "2FA_SETUP_STARTED", "USER", &u.ID, audit.SeverityInfo, nil)
	return &Setup2FAResult{Secret: key.Secret(), OTPAuthURI: key.URL()}, nil
}

func (s *Service) Confirm2FA(ctx context.Context, w http.ResponseWriter, p *rbac.Principal, code string) ([]string, error) {
	u, err := s.userByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if u.TOTPEnabled {
		return nil, httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif.")
	}
	if u.TOTPSecret == nil {
		return nil, httpx.NewError(http.StatusBadRequest, "2FA_NOT_INITIATED", "Mulai setup 2FA terlebih dahulu.")
	}
	secret, err := s.cipher.Decrypt(u.TOTPSecret, u.ID[:])
	if err != nil {
		return nil, err
	}
	step, ok := s.checkTOTP(string(secret), strings.TrimSpace(code), 0)
	if !ok {
		return nil, errBadCode
	}
	codes := make([]string, recoveryCodeCount)
	hashes := make([]string, recoveryCodeCount)
	for i := range codes {
		c, err := security.NewRecoveryCode()
		if err != nil {
			return nil, err
		}
		codes[i], hashes[i] = c, security.HashToken(c)
	}
	hb, _ := json.Marshal(hashes)
	if _, err := s.pool.Exec(ctx, `UPDATE users SET totp_enabled=true, totp_last_step=$2, recovery_codes_hash=$3, updated_at=NOW() WHERE id=$1`,
		u.ID, step, hb); err != nil {
		return nil, err
	}
	// sesi lama (stage setup) dicabut dan diganti sesi penuh
	if err := s.revokeAllSessions(ctx, u.ID); err != nil {
		return nil, err
	}
	if err := s.startSession(ctx, w, u.ID, security.StageFull, nil); err != nil {
		return nil, err
	}
	s.logf(ctx, &u.ID, "2FA_ENABLED", "USER", &u.ID, audit.SeverityHigh, map[string]any{"recovery_codes_count": recoveryCodeCount})
	return codes, nil
}

// ---------- Refresh / logout ----------

func (s *Service) Refresh(ctx context.Context, w http.ResponseWriter, raw string) (*MeDTO, error) {
	if raw == "" {
		return nil, httpx.ErrUnauthorized
	}
	hash := security.HashToken(raw)
	var (
		tokenID, userID, family uuid.UUID
		expires                 time.Time
		revoked                 *time.Time
	)
	err := s.pool.QueryRow(ctx, `SELECT id, user_id, family_id, expires_at, revoked_at FROM refresh_tokens WHERE token_hash=$1`, hash).
		Scan(&tokenID, &userID, &family, &expires, &revoked)
	if err != nil {
		s.clearCookies(w)
		return nil, httpx.ErrUnauthorized
	}
	if revoked != nil {
		// token reuse: cabut seluruh keluarga sesi
		_, _ = s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE family_id=$1 AND revoked_at IS NULL`, family)
		s.logf(ctx, &userID, "REFRESH_TOKEN_REUSE_DETECTED", "USER", &userID, audit.SeverityHigh, map[string]any{"family_id": family})
		s.clearCookies(w)
		return nil, httpx.ErrUnauthorized
	}
	if time.Now().After(expires) {
		s.clearCookies(w)
		return nil, httpx.ErrUnauthorized
	}
	// rotasi atomik: hanya satu request yang berhasil me-revoke token ini
	tag, err := s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE id=$1 AND revoked_at IS NULL`, tokenID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		s.clearCookies(w)
		return nil, httpx.ErrUnauthorized
	}
	u, err := s.userByID(ctx, userID)
	if err != nil || u.Status != "ACTIVE" {
		s.clearCookies(w)
		return nil, httpx.ErrUnauthorized
	}
	stage := stageFor(u)
	if err := s.startSession(ctx, w, userID, stage, &family); err != nil {
		return nil, err
	}
	me, err := s.me(ctx, userID, stage)
	return &me, err
}

func (s *Service) Logout(ctx context.Context, w http.ResponseWriter, raw string) {
	defer s.clearCookies(w)
	if raw == "" {
		return
	}
	var userID, family uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT user_id, family_id FROM refresh_tokens WHERE token_hash=$1`, security.HashToken(raw)).Scan(&userID, &family); err != nil {
		return
	}
	_, _ = s.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at=NOW() WHERE family_id=$1 AND revoked_at IS NULL`, family)
	s.logf(ctx, &userID, "LOGOUT", "USER", &userID, audit.SeverityInfo, nil)
}

// ---------- Activation ----------

type ActivateResult struct {
	Requires2FASetup bool `json:"requires_2fa_setup"`
}

func (s *Service) Activate(ctx context.Context, w http.ResponseWriter, token, newPassword string, acceptPrivacy bool) (*ActivateResult, error) {
	if !acceptPrivacy {
		return nil, httpx.Validation(httpx.Detail{Field: "accept_privacy", Issue: "Persetujuan Pemberitahuan Privasi wajib diberikan"})
	}
	if err := security.ValidatePasswordPolicy(newPassword); err != nil {
		return nil, httpx.Validation(httpx.Detail{Field: "new_password", Issue: err.Error()})
	}
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return nil, err
	}
	var userID uuid.UUID
	var requires2FA bool
	// one-time use: token langsung dihapus pada UPDATE yang sama
	err = s.pool.QueryRow(ctx, `UPDATE users u SET password_hash=$2, status='ACTIVE', activation_token_hash=NULL,
			activation_expires_at=NULL, failed_login_attempts=0, updated_at=NOW()
		FROM roles r WHERE r.id=u.role_id AND u.activation_token_hash=$1 AND u.status='PENDING_ACTIVATION'
			AND u.activation_expires_at > NOW()
		RETURNING u.id, r.requires_2fa`, security.HashToken(token), hash).Scan(&userID, &requires2FA)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errBadActivate
	}
	if err != nil {
		return nil, err
	}
	s.logf(ctx, &userID, "ACCOUNT_ACTIVATED", "USER", &userID, audit.SeverityInfo, nil)
	s.logf(ctx, &userID, "PRIVACY_NOTICE_ACCEPTED", "USER", &userID, audit.SeverityInfo,
		map[string]any{"version": s.cfg.PrivacyNoticeVersion, "accepted_at": time.Now().UTC().Format(time.RFC3339)})
	if requires2FA {
		if err := s.startSession(ctx, w, userID, security.StageSetup2FA, nil); err != nil {
			return nil, err
		}
	}
	return &ActivateResult{Requires2FASetup: requires2FA}, nil
}

// NewActivationLink menyimpan hash token aktivasi baru (berlaku 48 jam) dan mengembalikan tautan lengkap.
func (s *Service) NewActivationLink(ctx context.Context, userID uuid.UUID) (string, error) {
	raw, err := security.RandomToken()
	if err != nil {
		return "", err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE users SET activation_token_hash=$2, activation_expires_at=$3, updated_at=NOW()
		WHERE id=$1 AND status='PENDING_ACTIVATION'`, userID, security.HashToken(raw), time.Now().Add(activationTTL))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() != 1 {
		return "", httpx.NewError(http.StatusConflict, "ALREADY_ACTIVATED", "Akun sudah diaktifkan.")
	}
	return fmt.Sprintf("%s/activate?token=%s", s.cfg.FrontendURL, raw), nil
}

func (s *Service) SendActivationEmail(email, name, link string) error {
	return s.mail.SendActivation(email, name, link)
}

// ---------- Password ----------

func (s *Service) ChangePassword(ctx context.Context, w http.ResponseWriter, p *rbac.Principal, current, next string) error {
	if err := security.ValidatePasswordPolicy(next); err != nil {
		return httpx.Validation(httpx.Detail{Field: "new_password", Issue: err.Error()})
	}
	u, err := s.userByID(ctx, p.UserID)
	if err != nil || u.PasswordHash == nil {
		return httpx.ErrUnauthorized
	}
	if !security.VerifyPassword(current, *u.PasswordHash) {
		return httpx.Validation(httpx.Detail{Field: "current_password", Issue: "Password saat ini salah"})
	}
	if current == next {
		return httpx.Validation(httpx.Detail{Field: "new_password", Issue: "Password baru harus berbeda"})
	}
	hash, err := security.HashPassword(next)
	if err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `UPDATE users SET password_hash=$2, updated_at=NOW() WHERE id=$1`, u.ID, hash); err != nil {
		return err
	}
	if err := s.revokeAllSessions(ctx, u.ID); err != nil {
		return err
	}
	if err := s.startSession(ctx, w, u.ID, p.Stage, nil); err != nil {
		return err
	}
	s.logf(ctx, &u.ID, "PASSWORD_CHANGED", "USER", &u.ID, audit.SeverityHigh, nil)
	return nil
}

// ---------- Bootstrap ----------

// BootstrapSuperAdmin membuat Super Admin pertama dari env bila belum ada satu pun user.
func (s *Service) BootstrapSuperAdmin(ctx context.Context) error {
	if s.cfg.BootstrapEmail == "" || s.cfg.BootstrapPassword == "" {
		return nil
	}
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil || count > 0 {
		return err
	}
	if err := security.ValidatePasswordPolicy(s.cfg.BootstrapPassword); err != nil {
		return fmt.Errorf("BOOTSTRAP_ADMIN_PASSWORD: %w", err)
	}
	hash, err := security.HashPassword(s.cfg.BootstrapPassword)
	if err != nil {
		return err
	}
	id, _ := uuid.NewV7()
	_, err = s.pool.Exec(ctx, `INSERT INTO users (id, role_id, email, full_name, password_hash, status)
		SELECT $1, r.id, $2, $3, $4, 'ACTIVE' FROM roles r WHERE r.code='SUPER_ADMIN'`,
		id, s.cfg.BootstrapEmail, s.cfg.BootstrapName, hash)
	if err != nil {
		return err
	}
	s.logf(ctx, nil, "SUPER_ADMIN_BOOTSTRAPPED", "USER", &id, audit.SeverityHigh, map[string]any{"email": s.cfg.BootstrapEmail})
	slog.Info("Super Admin awal dibuat", "email", s.cfg.BootstrapEmail)
	return nil
}
