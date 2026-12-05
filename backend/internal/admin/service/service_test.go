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
func (f *fakeRepo) GetRoleCode(_ context.Context, id uuid.UUID) (string, error) {
	r, ok := f.roles[id]
	if !ok {
		return "", domain.ErrNotFound
	}
	return r.Code, nil
}
func (f *fakeRepo) LockRoleForUpdate(_ context.Context, id uuid.UUID) error {
	if _, ok := f.roles[id]; !ok {
		return domain.ErrNotFound
	}
	return nil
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
func (f *fakeRepo) GetUserStatusForUpdate(_ context.Context, id uuid.UUID) (string, string, error) {
	u, ok := f.users[id]
	if !ok {
		return "", "", domain.ErrNotFound
	}
	rc := "EMPLOYEE"
	if rid, ok := f.userRoles[id]; ok {
		if r, ok := f.roles[rid]; ok {
			rc = r.Code
		}
	}
	return u.Status, rc, nil
}
func (f *fakeRepo) GetUserRoleForUpdate(_ context.Context, id uuid.UUID) (uuid.UUID, string, error) {
	rid, ok := f.userRoles[id]
	if !ok {
		return uuid.Nil, "", domain.ErrNotFound
	}
	rc := "EMPLOYEE"
	if r, ok := f.roles[rid]; ok {
		rc = r.Code
	}
	return rid, rc, nil
}
func (f *fakeRepo) CountActiveSuperAdmins(_ context.Context) (int, error) {
	n := 0
	for uid, u := range f.users {
		if u.Status != domain.UserStatusActive {
			continue
		}
		if rid, ok := f.userRoles[uid]; ok {
			if r, ok := f.roles[rid]; ok && r.Code == domain.RoleCodeSuperAdmin {
				n++
			}
		}
	}
	return n, nil
}
func (f *fakeRepo) CreateUser(_ context.Context, id uuid.UUID, in domain.CreateUserInput) error {
	if f.errOnCreate != nil {
		return f.errOnCreate
	}
	f.users[id] = domain.UserBasic{Email: in.Email, FullName: in.FullName, Status: domain.UserStatusPending}
	f.userRoles[id] = in.RoleID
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
	_, err := svc.UpdateRole(ctx, actor, domain.RoleCodeSuperAdmin, superID, domain.RoleInput{Name: "Super Admin Edited"})
	expectAPIStatus(t, err, http.StatusForbidden, "ROLE_IMMUTABLE")

	err = svc.DeleteRole(ctx, actor, superID)
	expectAPIStatus(t, err, http.StatusForbidden, "ROLE_IMMUTABLE")

	usedID := uuid.New()
	repo.roles[usedID] = domain.Role{ID: usedID, Code: "CUSTOM", Name: "Custom", IsSystem: false, UserCount: 2}
	err = svc.DeleteRole(ctx, actor, usedID)
	expectAPIStatus(t, err, http.StatusConflict, "ROLE_IN_USE")

	// Non-Super Admin dilarang membuat role dengan izin system.manage (anti privilege escalation).
	_, err = svc.CreateRole(ctx, actor, "CUSTOM_ADMIN", domain.RoleInput{
		Code:        "ESCALATE",
		Name:        "Escalate",
		Permissions: []domain.Grant{{Code: "system.manage", Scope: rbac.ScopeAll}},
	})
	expectAPIStatus(t, err, http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN")

	repo.errOnPerms = &domain.UnknownPermissionError{Code: "nope.read"}
	_, err = svc.CreateRole(ctx, actor, domain.RoleCodeSuperAdmin, domain.RoleInput{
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

	expectAPIStatus(t, svc.Reset2FA(ctx, actor, domain.RoleCodeSuperAdmin, actor, "Verifikasi manual"), http.StatusForbidden, "SELF_RESET_FORBIDDEN")
	expectAPIStatus(t, svc.SetUserStatus(ctx, actor, domain.RoleCodeSuperAdmin, actor, domain.UserStatusDisabled), http.StatusForbidden, "SELF_MODIFY_FORBIDDEN")
	expectAPIStatus(t, svc.SetUserRole(ctx, actor, domain.RoleCodeSuperAdmin, actor, roleID), http.StatusForbidden, "SELF_MODIFY_FORBIDDEN")

	repo.users[target] = domain.UserBasic{Email: "u@example.com", FullName: "User", Status: domain.UserStatusActive}
	if err := svc.SetUserStatus(ctx, actor, domain.RoleCodeSuperAdmin, target, domain.UserStatusDisabled); err != nil {
		t.Fatal(err)
	}
	if len(repo.revokedUsers) != 1 || repo.revokedUsers[0] != target {
		t.Fatalf("token user harus dicabut saat DISABLED, got: %v", repo.revokedUsers)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != "USER_STATUS_CHANGED" || repo.audits[0].Severity != audit.SeverityHigh {
		t.Fatalf("audit tidak sesuai: %+v", repo.audits)
	}

	// Scope LIMITED untuk Finance/Manager (employee.read != ALL) mengecualikan domain keamanan & PII karyawan.
	finActor := &rbac.Principal{UserID: actor, RoleCode: "FINANCE", Perms: map[string]rbac.Scope{"employee.read": rbac.ScopeLimited}}
	_, err := svc.ListAuditLogs(ctx, finActor, rbac.ResolvedScope{Type: rbac.ScopeLimited}, domain.AuditFilter{}, httpx.PageRequest{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatal(err)
	}
	if !repo.lastAuditQuery.ExcludeSecurityDomains || !repo.lastAuditQuery.ExcludeEmployeePII {
		t.Fatal("scope LIMITED (non-HR) harus mengecualikan domain keamanan & PII karyawan")
	}

	// Scope tak dikenal (mis. SELF) ditolak fail-closed.
	_, err = svc.ListAuditLogs(ctx, finActor, rbac.ResolvedScope{Type: rbac.ScopeSelf}, domain.AuditFilter{}, httpx.PageRequest{Page: 1, PerPage: 20})
	expectAPIStatus(t, err, http.StatusForbidden, "FORBIDDEN")
}
