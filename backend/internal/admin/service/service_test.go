package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"hris/internal/admin/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

// fakeRepo membuktikan bahwa layer service sepenuhnya independen dari PostgreSQL/pgx.
type fakeRepo struct {
	roles          map[uuid.UUID]domain.Role
	users          map[uuid.UUID]domain.UserBasic
	userRoles      map[uuid.UUID]uuid.UUID
	audits         []audit.Entry
	revokedUsers   []uuid.UUID
	lastAuditQuery domain.AuditFilter
	errOnCreate    error
	errOnUpdate    error
	errOnPerms     error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		roles:     map[uuid.UUID]domain.Role{},
		users:     map[uuid.UUID]domain.UserBasic{},
		userRoles: map[uuid.UUID]uuid.UUID{},
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeRepo) ListPermissions(context.Context) ([]domain.Permission, error) { return nil, nil }
func (f *fakeRepo) ListRoles(context.Context) ([]domain.Role, error)             { return nil, nil }
func (f *fakeRepo) GetRole(_ context.Context, id uuid.UUID) (*domain.Role, error) {
	r, ok := f.roles[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &r, nil
}
func (f *fakeRepo) CreateRole(_ context.Context, id uuid.UUID, in domain.RoleInput) error {
	if f.errOnCreate != nil {
		return f.errOnCreate
	}
	f.roles[id] = domain.Role{ID: id, Code: in.Code, Name: in.Name, Requires2FA: in.Requires2FA}
	return nil
}
func (f *fakeRepo) UpdateRole(_ context.Context, id uuid.UUID, name string, req2fa bool) error {
	r := f.roles[id]
	r.Name, r.Requires2FA = name, req2fa
	f.roles[id] = r
	return nil
}
func (f *fakeRepo) DeleteRole(_ context.Context, id uuid.UUID) error {
	delete(f.roles, id)
	return nil
}
func (f *fakeRepo) ReplaceRolePermissions(_ context.Context, roleID uuid.UUID, gs []domain.Grant) error {
	if f.errOnPerms != nil {
		return f.errOnPerms
	}
	r := f.roles[roleID]
	r.Permissions = gs
	f.roles[roleID] = r
	return nil
}
func (f *fakeRepo) ListUsers(context.Context, httpx.PageRequest) (domain.PageResult[domain.User], error) {
	return domain.PageResult[domain.User]{}, nil
}
func (f *fakeRepo) GetUserBasic(_ context.Context, id uuid.UUID) (*domain.UserBasic, error) {
	u, ok := f.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &u, nil
}
func (f *fakeRepo) GetUserStatusForUpdate(_ context.Context, id uuid.UUID) (string, error) {
	u, ok := f.users[id]
	if !ok {
		return "", domain.ErrNotFound
	}
	return u.Status, nil
}
func (f *fakeRepo) GetUserRoleForUpdate(_ context.Context, id uuid.UUID) (uuid.UUID, error) {
	rid, ok := f.userRoles[id]
	if !ok {
		return uuid.Nil, domain.ErrNotFound
	}
	return rid, nil
}
func (f *fakeRepo) CreateUser(_ context.Context, id uuid.UUID, in domain.CreateUserInput) error {
	if f.errOnCreate != nil {
		return f.errOnCreate
	}
	f.users[id] = domain.UserBasic{ID: id, Email: in.Email, FullName: in.FullName, Status: domain.UserStatusPending}
	return nil
}
func (f *fakeRepo) ResetUser2FA(_ context.Context, id uuid.UUID) error {
	if _, ok := f.users[id]; !ok {
		return domain.ErrNotFound
	}
	return nil
}
func (f *fakeRepo) UpdateUserStatus(_ context.Context, id uuid.UUID, status string) error {
	u := f.users[id]
	u.Status = status
	f.users[id] = u
	return nil
}
func (f *fakeRepo) UpdateUserRole(_ context.Context, id uuid.UUID, roleID uuid.UUID) error {
	if f.errOnUpdate != nil {
		return f.errOnUpdate
	}
	f.userRoles[id] = roleID
	return nil
}
func (f *fakeRepo) RevokeUserTokens(_ context.Context, userID uuid.UUID) error {
	f.revokedUsers = append(f.revokedUsers, userID)
	return nil
}
func (f *fakeRepo) ListAuditLogs(_ context.Context, filter domain.AuditFilter, _ httpx.PageRequest) (domain.PageResult[domain.AuditLog], error) {
	f.lastAuditQuery = filter
	return domain.PageResult[domain.AuditLog]{Items: []domain.AuditLog{}}, nil
}

type fakeActivation struct {
	sentTo []string
	err    error
}

func (a *fakeActivation) NewActivationLink(_ context.Context, _ uuid.UUID) (string, error) {
	return "http://app.test/activate?token=abc", a.err
}
func (a *fakeActivation) SendActivationEmail(email, _, _ string) error {
	if a.err != nil {
		return a.err
	}
	a.sentTo = append(a.sentTo, email)
	return nil
}

func expectAPIStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var ae *httpx.APIError
	if !errors.As(err, &ae) {
		t.Fatalf("diharapkan APIError (%d/%s), dapat: %v", status, code, err)
	}
	if ae.Status != status || ae.Code != code {
		t.Fatalf("dapat %d/%s, diharapkan %d/%s", ae.Status, ae.Code, status, code)
	}
}

func TestRoleBusinessRules(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	repo := newFakeRepo()
	svc := New(repo, &fakeActivation{})

	superID := uuid.New()
	repo.roles[superID] = domain.Role{ID: superID, Code: domain.RoleCodeSuperAdmin, Name: "Super Admin", IsSystem: true}
	_, err := svc.UpdateRole(ctx, actor, superID, domain.RoleInput{Name: "Super Admin Edited"})
	expectAPIStatus(t, err, http.StatusForbidden, "ROLE_IMMUTABLE")

	err = svc.DeleteRole(ctx, actor, superID)
	expectAPIStatus(t, err, http.StatusForbidden, "ROLE_IMMUTABLE")

	usedID := uuid.New()
	repo.roles[usedID] = domain.Role{ID: usedID, Code: "CUSTOM", Name: "Custom", IsSystem: false, UserCount: 2}
	err = svc.DeleteRole(ctx, actor, usedID)
	expectAPIStatus(t, err, http.StatusConflict, "ROLE_IN_USE")

	repo.errOnPerms = &domain.UnknownPermissionError{Code: "nope.read"}
	_, err = svc.CreateRole(ctx, actor, domain.RoleInput{
		Code:        "AUDITOR",
		Name:        "Auditor",
		Permissions: []domain.Grant{{Code: "nope.read", Scope: rbac.ScopeAll}},
	})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")
}

func TestUserBusinessRules(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	target := uuid.New()
	roleID := uuid.New()
	repo := newFakeRepo()
	act := &fakeActivation{}
	svc := New(repo, act)

	expectAPIStatus(t, svc.Reset2FA(ctx, actor, actor, "Verifikasi manual"), http.StatusForbidden, "SELF_RESET_FORBIDDEN")
	expectAPIStatus(t, svc.SetUserStatus(ctx, actor, actor, domain.UserStatusDisabled), http.StatusForbidden, "SELF_MODIFY_FORBIDDEN")
	expectAPIStatus(t, svc.SetUserRole(ctx, actor, actor, roleID), http.StatusForbidden, "SELF_MODIFY_FORBIDDEN")

	repo.users[target] = domain.UserBasic{ID: target, Email: "u@example.com", FullName: "User", Status: domain.UserStatusActive}
	if err := svc.SetUserStatus(ctx, actor, target, domain.UserStatusDisabled); err != nil {
		t.Fatal(err)
	}
	if len(repo.revokedUsers) != 1 || repo.revokedUsers[0] != target {
		t.Fatalf("token user harus dicabut saat DISABLED, got: %v", repo.revokedUsers)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != "USER_STATUS_CHANGED" || repo.audits[0].Severity != audit.SeverityHigh {
		t.Fatalf("audit tidak sesuai: %+v", repo.audits)
	}

	_, err := svc.ListAuditLogs(ctx, rbac.ResolvedScope{Type: rbac.ScopeLimited}, domain.AuditFilter{}, httpx.PageRequest{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if !repo.lastAuditQuery.ExcludeSecurityDomains {
		t.Fatal("scope LIMITED harus mengecualikan domain keamanan")
	}
}
