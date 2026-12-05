package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/org/domain"
)

type fakeRepo struct {
	depts     map[uuid.UUID]domain.Department
	positions map[uuid.UUID]domain.Position
	offices   map[uuid.UUID]domain.OfficeLocation
	audits    []audit.Entry
	cycle     bool
	errCreate error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		depts:     map[uuid.UUID]domain.Department{},
		positions: map[uuid.UUID]domain.Position{},
		offices:   map[uuid.UUID]domain.OfficeLocation{},
	}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.audits = append(f.audits, e)
	return nil
}

func (f *fakeRepo) ListDepartments(context.Context, domain.ListFilter, httpx.PageRequest) (domain.PageResult[domain.Department], error) {
	return domain.PageResult[domain.Department]{}, nil
}
func (f *fakeRepo) GetDepartment(_ context.Context, id uuid.UUID) (*domain.Department, error) {
	d, ok := f.depts[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &d, nil
}
func (f *fakeRepo) CreateDepartment(_ context.Context, id uuid.UUID, in domain.DepartmentInput) error {
	if f.errCreate != nil {
		return f.errCreate
	}
	active := in.IsActive == nil || *in.IsActive
	f.depts[id] = domain.Department{ID: id, Code: in.Code, Name: in.Name, ParentDepartmentID: in.ParentDepartmentID, IsActive: active}
	return nil
}
func (f *fakeRepo) UpdateDepartment(_ context.Context, id uuid.UUID, in domain.DepartmentInput) error {
	d, ok := f.depts[id]
	if !ok {
		return domain.ErrNotFound
	}
	d.Name = in.Name
	d.ParentDepartmentID = in.ParentDepartmentID
	if in.IsActive != nil {
		d.IsActive = *in.IsActive
	}
	f.depts[id] = d
	return nil
}
func (f *fakeRepo) DepartmentWouldCycle(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return f.cycle, nil
}

func (f *fakeRepo) ListPositions(context.Context, domain.ListFilter, httpx.PageRequest) (domain.PageResult[domain.Position], error) {
	return domain.PageResult[domain.Position]{}, nil
}
func (f *fakeRepo) GetPosition(_ context.Context, id uuid.UUID) (*domain.Position, error) {
	p, ok := f.positions[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &p, nil
}
func (f *fakeRepo) CreatePosition(_ context.Context, id uuid.UUID, in domain.PositionInput) error {
	if f.errCreate != nil {
		return f.errCreate
	}
	active := in.IsActive == nil || *in.IsActive
	f.positions[id] = domain.Position{ID: id, Code: in.Code, Title: in.Title, GradeLevel: in.GradeLevel, IsActive: active}
	return nil
}
func (f *fakeRepo) UpdatePosition(_ context.Context, id uuid.UUID, in domain.PositionInput) error {
	p, ok := f.positions[id]
	if !ok {
		return domain.ErrNotFound
	}
	p.Title = in.Title
	p.GradeLevel = in.GradeLevel
	if in.IsActive != nil {
		p.IsActive = *in.IsActive
	}
	f.positions[id] = p
	return nil
}

func (f *fakeRepo) ListOfficeLocations(context.Context, domain.ListFilter, httpx.PageRequest) (domain.PageResult[domain.OfficeLocation], error) {
	return domain.PageResult[domain.OfficeLocation]{}, nil
}
func (f *fakeRepo) GetOfficeLocation(_ context.Context, id uuid.UUID) (*domain.OfficeLocation, error) {
	o, ok := f.offices[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	return &o, nil
}
func (f *fakeRepo) CreateOfficeLocation(_ context.Context, id uuid.UUID, in domain.OfficeLocationInput) error {
	if f.errCreate != nil {
		return f.errCreate
	}
	active := in.IsActive == nil || *in.IsActive
	f.offices[id] = domain.OfficeLocation{
		ID: id, Code: in.Code, Name: in.Name, Address: in.Address,
		Latitude: *in.Latitude, Longitude: *in.Longitude,
		GeofenceRadiusMeters: *in.GeofenceRadiusMeters, Timezone: in.Timezone, IsActive: active,
	}
	return nil
}
func (f *fakeRepo) UpdateOfficeLocation(_ context.Context, id uuid.UUID, in domain.OfficeLocationInput) error {
	o, ok := f.offices[id]
	if !ok {
		return domain.ErrNotFound
	}
	o.Name, o.Address = in.Name, in.Address
	o.Latitude, o.Longitude = *in.Latitude, *in.Longitude
	o.GeofenceRadiusMeters, o.Timezone = *in.GeofenceRadiusMeters, in.Timezone
	if in.IsActive != nil {
		o.IsActive = *in.IsActive
	}
	f.offices[id] = o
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

func TestDepartmentRules(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	repo := newFakeRepo()
	svc := New(repo)

	_, err := svc.CreateDepartment(ctx, actor, domain.DepartmentInput{Code: "x", Name: ""})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")

	d, err := svc.CreateDepartment(ctx, actor, domain.DepartmentInput{Code: "eng", Name: "Engineering"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Code != "ENG" || !d.IsActive {
		t.Fatalf("departemen tidak ternormalisasi: %+v", d)
	}
	if len(repo.audits) != 1 || repo.audits[0].Action != "DEPARTMENT_CREATED" {
		t.Fatalf("audit tidak tercatat: %+v", repo.audits)
	}

	repo.errCreate = domain.ErrDuplicate
	_, err = svc.CreateDepartment(ctx, actor, domain.DepartmentInput{Code: "ENG", Name: "Dup"})
	expectAPIStatus(t, err, http.StatusConflict, "DUPLICATE")
	repo.errCreate = nil

	repo.cycle = true
	parent := uuid.New()
	_, err = svc.UpdateDepartment(ctx, actor, d.ID, domain.DepartmentInput{Name: "Engineering", ParentDepartmentID: &parent})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")
}

func TestPositionAndOfficeRules(t *testing.T) {
	ctx := context.Background()
	actor := uuid.New()
	repo := newFakeRepo()
	svc := New(repo)

	p, err := svc.CreatePosition(ctx, actor, domain.PositionInput{Code: "swe-1", Title: "Software Engineer", GradeLevel: "L4"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Code != "SWE-1" {
		t.Fatalf("kode jabatan = %s", p.Code)
	}

	badLat, lng := 95.0, 106.8
	badRadius := 5
	_, err = svc.CreateOfficeLocation(ctx, actor, domain.OfficeLocationInput{
		Code: "HQ", Name: "Pusat", Latitude: &badLat, Longitude: &lng, GeofenceRadiusMeters: &badRadius, Timezone: "Invalid/Zone",
	})
	expectAPIStatus(t, err, http.StatusBadRequest, "VALIDATION_ERROR")

	lat := -6.2088
	o, err := svc.CreateOfficeLocation(ctx, actor, domain.OfficeLocationInput{
		Code: "hq-jkt", Name: "Kantor Pusat", Address: "Sudirman", Latitude: &lat, Longitude: &lng,
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.Code != "HQ-JKT" || o.GeofenceRadiusMeters != 100 || o.Timezone != "Asia/Jakarta" {
		t.Fatalf("default lokasi tidak sesuai: %+v", o)
	}
}
