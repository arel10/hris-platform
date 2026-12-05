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
	code = strings.TrimSpace(code)
	var (
		tokens       *domain.SessionTokens
		usedRecovery bool
		failReason   string
	)
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		u, err := tx.FindUserByIDForUpdate(ctx, userID)
		if err != nil {
			return httpx.ErrUnauthorized
		}
		if u.Status != "ACTIVE" || !u.TOTPEnabled || u.TOTPSecret == nil {
			return httpx.ErrUnauthorized
		}

		if isSixDigits(code) {
			secret, err := s.cipher.Decrypt(u.TOTPSecret, u.ID[:])
			if err != nil {
				return err
			}
			step, ok := checkTOTP(string(secret), code, u.TOTPLastStep)
			if !ok {
				failReason = "wrong_totp"
				return errBadCode
			}
			// Atomic CAS mencegah replay kode TOTP pada request konkuren.
			updated, err := tx.UpdateTOTPLastStep(ctx, u.ID, step)
			if err != nil {
				return err
			}
			if !updated {
				failReason = "wrong_totp"
				return errBadCode
			}
		} else {
			ok, err := s.consumeRecoveryCode(ctx, tx, u, normalizeRecovery(code))
			if err != nil {
				return err
			}
			if !ok {
				failReason = "wrong_recovery_code"
				return errBadCode
			}
			usedRecovery = true
		}

		if err := tx.MarkLoginSuccess(ctx, u.ID); err != nil {
			return err
		}
		tokens, err = s.startSession(ctx, tx, u.ID, security.StageFull, u.TokenVersion, nil)
		if err != nil {
			return err
		}
		if err := tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &u.ID, Action: "LOGIN_SUCCESS", EntityType: "USER", EntityID: &u.ID,
			Severity: audit.SeverityInfo, NewValues: map[string]any{"stage": "full", "two_factor": true},
		}); err != nil {
			return err
		}
		if usedRecovery {
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &u.ID, Action: "RECOVERY_CODE_USED", EntityType: "USER", EntityID: &u.ID,
				Severity: audit.SeverityHigh,
			})
		}
		return nil
	})
	if err != nil {
		if failReason != "" {
			if ferr := s.registerFailure(ctx, userID, failReason); ferr != nil {
				return nil, nil, ferr
			}
		}
		return nil, nil, err
	}

	me, err := s.me(ctx, userID, security.StageFull)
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
	updated, err := s.repo.UpdateTOTPSecret(ctx, u.ID, enc)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif. Hubungi Super Admin untuk reset.")
	}
	s.logf(ctx, &u.ID, "2FA_SETUP_STARTED", "USER", &u.ID, audit.SeverityInfo, nil)
	return &domain.Setup2FAResult{Secret: key.Secret(), OTPAuthURI: key.URL()}, nil
}

func (s *Service) Confirm2FA(ctx context.Context, p *rbac.Principal, code string) ([]string, *domain.SessionTokens, error) {
	var (
		codes  []string
		tokens *domain.SessionTokens
	)
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		u, err := tx.FindUserByIDForUpdate(ctx, p.UserID)
		if err != nil {
			return err
		}
		if u.TOTPEnabled {
			return httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif.")
		}
		if u.TOTPSecret == nil {
			return httpx.NewError(http.StatusBadRequest, "2FA_NOT_INITIATED", "Mulai setup 2FA terlebih dahulu.")
		}
		secret, err := s.cipher.Decrypt(u.TOTPSecret, u.ID[:])
		if err != nil {
			return err
		}
		step, ok := checkTOTP(string(secret), strings.TrimSpace(code), 0)
		if !ok {
			return errBadCode
		}
		codes = make([]string, domain.RecoveryCodeCount)
		hashes := make([]string, domain.RecoveryCodeCount)
		for i := range codes {
			c, err := security.NewRecoveryCode()
			if err != nil {
				return err
			}
			codes[i], hashes[i] = c, security.HashToken(c)
		}
		hb, err := json.Marshal(hashes)
		if err != nil {
			return err
		}
		enabled, err := tx.EnableTOTP(ctx, u.ID, step, hb)
		if err != nil {
			return err
		}
		if !enabled {
			return httpx.NewError(http.StatusConflict, "2FA_ALREADY_ENABLED", "2FA sudah aktif.")
		}
		// Sesi lama (stage setup) dicabut & token_version dinaikkan dalam 1 transaksi atomik.
		newVer, err := tx.BumpTokenVersion(ctx, u.ID)
		if err != nil {
			return err
		}
		if err := tx.RevokeAllUserTokens(ctx, u.ID); err != nil {
			return err
		}
		tokens, err = s.startSession(ctx, tx, u.ID, security.StageFull, newVer, nil)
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

func (s *Service) consumeRecoveryCode(ctx context.Context, repo domain.Repository, u *domain.User, code string) (bool, error) {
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
			return repo.SwapRecoveryCodes(ctx, u.ID, u.Recovery, b)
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
