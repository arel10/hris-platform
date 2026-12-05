package service

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

func (s *Service) Verify2FA(ctx context.Context, userID uuid.UUID, code string) (*domain.LoginResult, *domain.SessionTokens, error) {
	u, err := s.repo.FindUserByID(ctx, userID)
	if err != nil {
		return nil, nil, httpx.ErrUnauthorized
	}
	if u.Status == "LOCKED" && u.LockedUntil != nil && u.LockedUntil.After(time.Now()) {
		return nil, nil, errLocked
	}
	if u.Status != "ACTIVE" || !u.TOTPEnabled || u.TOTPSecret == nil {
		return nil, nil, httpx.ErrUnauthorized
	}

	code = strings.TrimSpace(code)
	usedRecovery := false
	if isSixDigits(code) {
		secret, err := s.cipher.Decrypt(u.TOTPSecret, u.ID[:])
		if err != nil {
			return nil, nil, err
		}
		step, ok := checkTOTP(string(secret), code, u.TOTPLastStep)
		if !ok {
			if err := s.registerFailure(ctx, u.ID, "wrong_totp"); err != nil {
				return nil, nil, err
			}
			return nil, nil, errBadCode
		}
		if err := s.repo.UpdateTOTPLastStep(ctx, u.ID, step); err != nil {
			return nil, nil, err
		}
	} else {
		ok, err := s.consumeRecoveryCode(ctx, u, normalizeRecovery(code))
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			if err := s.registerFailure(ctx, u.ID, "wrong_recovery_code"); err != nil {
				return nil, nil, err
			}
			return nil, nil, errBadCode
		}
		usedRecovery = true
	}

	if err := s.repo.MarkLoginSuccess(ctx, u.ID); err != nil {
		return nil, nil, err
	}
	tokens, err := s.startSession(ctx, s.repo, u.ID, security.StageFull, nil)
	if err != nil {
		return nil, nil, err
	}
	s.logf(ctx, &u.ID, "LOGIN_SUCCESS", "USER", &u.ID, audit.SeverityInfo, map[string]any{"stage": "full", "two_factor": true})
	if usedRecovery {
		s.logf(ctx, &u.ID, "RECOVERY_CODE_USED", "USER", &u.ID, audit.SeverityHigh, nil)
	}
	me, err := s.me(ctx, u.ID, security.StageFull)
	if err != nil {
		return nil, nil, err
	}
	return &domain.LoginResult{Me: &me}, tokens, nil
}

func (s *Service) Setup2FA(ctx context.Context, p *rbac.Principal) (*domain.Setup2FAResult, error) {
	u, err := s.repo.FindUserByID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	if u.TOTPEnabled {
		return nil, httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif. Hubungi Super Admin untuk reset.")
	}
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      s.cfg.TOTPIssuer,
		AccountName: u.Email,
		Period:      30,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return nil, err
	}
	enc, err := s.cipher.Encrypt([]byte(key.Secret()), u.ID[:])
	if err != nil {
		return nil, err
	}
	if err := s.repo.UpdateTOTPSecret(ctx, u.ID, enc); err != nil {
		return nil, err
	}
	s.logf(ctx, &u.ID, "2FA_SETUP_STARTED", "USER", &u.ID, audit.SeverityInfo, nil)
	return &domain.Setup2FAResult{Secret: key.Secret(), OTPAuthURI: key.URL()}, nil
}

func (s *Service) Confirm2FA(ctx context.Context, p *rbac.Principal, code string) ([]string, *domain.SessionTokens, error) {
	u, err := s.repo.FindUserByID(ctx, p.UserID)
	if err != nil {
		return nil, nil, err
	}
	if u.TOTPEnabled {
		return nil, nil, httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif.")
	}
	if u.TOTPSecret == nil {
		return nil, nil, httpx.NewError(http.StatusBadRequest, "2FA_NOT_INITIATED", "Mulai setup 2FA terlebih dahulu.")
	}
	secret, err := s.cipher.Decrypt(u.TOTPSecret, u.ID[:])
	if err != nil {
		return nil, nil, err
	}
	step, ok := checkTOTP(string(secret), strings.TrimSpace(code), 0)
	if !ok {
		return nil, nil, errBadCode
	}
	codes := make([]string, domain.RecoveryCodeCount)
	hashes := make([]string, domain.RecoveryCodeCount)
	for i := range codes {
		c, err := security.NewRecoveryCode()
		if err != nil {
			return nil, nil, err
		}
		codes[i], hashes[i] = c, security.HashToken(c)
	}
	hb, _ := json.Marshal(hashes)
	var tokens *domain.SessionTokens
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.EnableTOTP(ctx, u.ID, step, hb); err != nil {
			return err
		}
		// Sesi lama (stage setup) dicabut dan diganti sesi penuh dalam 1 transaksi atomik.
		if err := tx.RevokeAllUserTokens(ctx, u.ID); err != nil {
			return err
		}
		var err error
		tokens, err = s.startSession(ctx, tx, u.ID, security.StageFull, nil)
		if err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &u.ID, Action: "2FA_ENABLED", EntityType: "USER", EntityID: &u.ID,
			Severity: audit.SeverityHigh, NewValues: map[string]any{"recovery_codes_count": domain.RecoveryCodeCount},
		})
	})
	if err != nil {
		return nil, nil, err
	}
	return codes, tokens, nil
}

func (s *Service) consumeRecoveryCode(ctx context.Context, u *domain.User, code string) (bool, error) {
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
			return s.repo.SwapRecoveryCodes(ctx, u.ID, u.Recovery, b)
		}
	}
	return false, nil
}

func checkTOTP(secret, code string, lastStep int64) (int64, bool) {
	now := time.Now()
	for _, off := range []int64{0, -1, 1} {
		t := now.Add(time.Duration(off*30) * time.Second)
		step := t.Unix() / 30
		if step <= lastStep {
			continue
		}
		want, err := totp.GenerateCodeCustom(secret, t, totp.ValidateOpts{
			Period:    30,
			Digits:    otp.DigitsSix,
			Algorithm: otp.AlgorithmSHA1,
		})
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
