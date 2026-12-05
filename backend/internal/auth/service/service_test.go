package service

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/auth/domain"
	"hris/internal/config"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
)

// fakeRepo membuktikan bahwa auth/service independen dari HTTP maupun pgx.
type fakeRepo struct {
	users          map[uuid.UUID]*domain.User
	attempts       map[uuid.UUID]int
	tokens         map[string]*domain.RefreshToken
	revokedFamily  []uuid.UUID
	revokedAllUser []uuid.UUID
	audits         []audit.Entry
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		users:    map[uuid.UUID]*domain.User{},
		attempts: map[uuid.UUID]int{},
		tokens:   map[string]*domain.RefreshToken{},
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeRepo) FindUserByEmail(_ context.Context, email string) (*domain.User, error) {
	for _, u := range f.users {
		if u.Email == email {
			cp := *u
			return &cp, nil
		}
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) FindUserByID(_ context.Context, id uuid.UUID) (*domain.User, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *u
	return &cp, nil
}
func (f *fakeRepo) FindUserByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	return f.FindUserByID(ctx, id)
}
func (f *fakeRepo) UnlockUser(_ context.Context, id uuid.UUID) (bool, error) {
	u, ok := f.users[id]
	if !ok || u.Status != "LOCKED" {
		return false, nil
	}
	u.Status, u.LockedUntil = "ACTIVE", nil
	f.attempts[id] = 0
	return true, nil
}
func (f *fakeRepo) MarkLoginSuccess(_ context.Context, id uuid.UUID) error {
	f.attempts[id] = 0
	return nil
}
func (f *fakeRepo) IncrementFailedAttempts(_ context.Context, id uuid.UUID) (int, error) {
	u, ok := f.users[id]
	if !ok || u.Status != "ACTIVE" {
		return 0, domain.ErrNotFound
	}
	f.attempts[id]++
	return f.attempts[id], nil
}
func (f *fakeRepo) LockUserUntil(_ context.Context, id uuid.UUID, until time.Time) error {
	if u, ok := f.users[id]; ok && u.Status == "ACTIVE" {
		u.Status, u.LockedUntil = "LOCKED", &until
	}
	return nil
}
func (f *fakeRepo) BumpTokenVersion(_ context.Context, id uuid.UUID) (int, error) {
	u, ok := f.users[id]
	if !ok {
		return 0, domain.ErrNotFound
	}
	u.TokenVersion++
	return u.TokenVersion, nil
}
func (f *fakeRepo) UpdateTOTPSecret(_ context.Context, id uuid.UUID, enc []byte) (bool, error) {
	u, ok := f.users[id]
	if !ok || u.TOTPEnabled {
		return false, nil
	}
	u.TOTPSecret = enc
	return true, nil
}
func (f *fakeRepo) EnableTOTP(_ context.Context, id uuid.UUID, step int64, rec []byte) (bool, error) {
	u, ok := f.users[id]
	if !ok || u.TOTPEnabled {
		return false, nil
	}
	u.TOTPEnabled, u.TOTPLastStep, u.Recovery = true, step, rec
	return true, nil
}
func (f *fakeRepo) UpdateTOTPLastStep(_ context.Context, id uuid.UUID, step int64) (bool, error) {
	u, ok := f.users[id]
	if !ok || u.TOTPLastStep >= step {
		return false, nil
	}
	u.TOTPLastStep = step
	return true, nil
}
func (f *fakeRepo) SwapRecoveryCodes(_ context.Context, id uuid.UUID, _, newRaw []byte) (bool, error) {
	f.users[id].Recovery = newRaw
	return true, nil
}
func (f *fakeRepo) HasValidActivationToken(context.Context, string) (bool, error) { return false, nil }
func (f *fakeRepo) ActivateUserByToken(context.Context, string, string) (uuid.UUID, bool, int, error) {
	return uuid.Nil, false, 0, domain.ErrNotFound
}
func (f *fakeRepo) SetActivationToken(context.Context, uuid.UUID, string, time.Time) (bool, error) {
	return true, nil
}
func (f *fakeRepo) UpdatePasswordHash(_ context.Context, id uuid.UUID, hash string) error {
	f.users[id].PasswordHash = &hash
	return nil
}
func (f *fakeRepo) CountUsers(context.Context) (int, error) { return len(f.users), nil }
func (f *fakeRepo) CreateBootstrapSuperAdmin(context.Context, uuid.UUID, string, string, string) error {
	return nil
}
func (f *fakeRepo) InsertRefreshToken(_ context.Context, in domain.NewRefreshTokenInput) error {
	f.tokens[in.TokenHash] = &domain.RefreshToken{ID: in.ID, UserID: in.UserID, FamilyID: in.FamilyID, ExpiresAt: in.ExpiresAt}
	return nil
}
func (f *fakeRepo) FindRefreshTokenByHash(_ context.Context, hash string) (*domain.RefreshToken, error) {
	rt, ok := f.tokens[hash]
	if !ok {
		return nil, domain.ErrNotFound
	}
	cp := *rt
	return &cp, nil
}
func (f *fakeRepo) FindRefreshTokenByHashForUpdate(ctx context.Context, hash string) (*domain.RefreshToken, error) {
	return f.FindRefreshTokenByHash(ctx, hash)
}
func (f *fakeRepo) RevokeRefreshTokenByID(_ context.Context, id uuid.UUID) (bool, error) {
	now := time.Now()
	for _, rt := range f.tokens {
		if rt.ID == id && rt.RevokedAt == nil {
			rt.RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}
func (f *fakeRepo) RevokeRefreshTokenFamily(_ context.Context, fam uuid.UUID) error {
	f.revokedFamily = append(f.revokedFamily, fam)
	return nil
}
func (f *fakeRepo) RevokeAllUserTokens(_ context.Context, uid uuid.UUID) error {
	f.revokedAllUser = append(f.revokedAllUser, uid)
	return nil
}
func (f *fakeRepo) PruneExpiredRefreshTokens(context.Context) (int64, error) { return 0, nil }

type fakeLoader struct{}

func (fakeLoader) Load(_ context.Context, uid uuid.UUID, stage security.Stage) (*rbac.Principal, error) {
	return &rbac.Principal{UserID: uid, Email: "u@example.com", RoleCode: "EMPLOYEE", Stage: stage, Perms: map[string]rbac.Scope{}}, nil
}

type fakeMail struct{}

func (fakeMail) SendActivation(string, string, string) error { return nil }

func newTestService(t *testing.T, repo *fakeRepo) *Service {
	t.Helper()
	cipher, err := security.NewCipher(map[byte][]byte{1: bytes.Repeat([]byte{9}, 32)}, 1)
	if err != nil {
		t.Fatal(err)
	}
	jwt := security.NewJWTManager([]byte("test-secret-key-minimum-32-chars!!"))
	cfg := &config.Config{FrontendURL: "http://app.test", PrivacyNoticeVersion: "2026-01", TOTPIssuer: "HRIS"}
	return New(repo, cfg, jwt, cipher, fakeMail{}, fakeLoader{})
}

func TestLoginLockoutAndRefreshReuse(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	svc := newTestService(t, repo)

	hash, err := security.HashPassword("StrongPass!2026")
	if err != nil {
		t.Fatal(err)
	}
	uid := uuid.New()
	repo.users[uid] = &domain.User{ID: uid, Email: "user@example.com", Status: "ACTIVE", PasswordHash: &hash}

	// 1. Login sukses menerbitkan access & refresh token
	res, tokens, err := svc.Login(ctx, "user@example.com", "StrongPass!2026")
	if err != nil || res.Me == nil || tokens == nil || tokens.AccessToken == "" || tokens.RefreshToken == "" {
		t.Fatalf("login gagal: res=%+v tokens=%+v err=%v", res, tokens, err)
	}

	// 2. Refresh rotasi -> pakai ulang token lama harus memicu ClearAll + cabut family
	_, rotated, err := svc.Refresh(ctx, tokens.RefreshToken)
	if err != nil || rotated == nil || rotated.RefreshToken == tokens.RefreshToken {
		t.Fatalf("refresh rotasi gagal: %v", err)
	}
	_, reuseTokens, err := svc.Refresh(ctx, tokens.RefreshToken)
	if err == nil || reuseTokens == nil || !reuseTokens.ClearAll {
		t.Fatalf("reuse harus gagal & instruksikan ClearAll, got tokens=%+v err=%v", reuseTokens, err)
	}
	if len(repo.revokedFamily) != 1 {
		t.Fatalf("reuse harus mencabut family token, got %d", len(repo.revokedFamily))
	}

	// 3. 5x gagal login -> akun dikunci (423 ACCOUNT_LOCKED)
	for i := 0; i < domain.MaxFailedAttempts; i++ {
		if _, _, err := svc.Login(ctx, "user@example.com", "WrongPass!2026"); err == nil {
			t.Fatal("password salah seharusnya ditolak")
		}
	}
	_, _, err = svc.Login(ctx, "user@example.com", "StrongPass!2026")
	var ae *httpx.APIError
	if !errors.As(err, &ae) || ae.Status != http.StatusLocked {
		t.Fatalf("diharapkan 423 ACCOUNT_LOCKED, dapat %v", err)
	}
}
