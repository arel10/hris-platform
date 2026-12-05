package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/org/domain"
)

type Service struct{ repo domain.Repository }

func New(repo domain.Repository) *Service { return &Service{repo: repo} }

func (s *Service) auditLog(ctx context.Context, repo domain.Repository, actor uuid.UUID, action, entity string, id uuid.UUID, oldV, newV any) error {
	return repo.LogAudit(ctx, audit.Entry{ActorUserID: &actor, Action: action, EntityType: entity, EntityID: &id,
		Severity: audit.SeverityInfo, OldValues: oldV, NewValues: newV})
}

func translate(err error, dupMsg string) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return httpx.ErrNotFound
	case errors.Is(err, domain.ErrDuplicate):
		return httpx.NewError(http.StatusConflict, "DUPLICATE", dupMsg)
	case errors.Is(err, domain.ErrForeignKey):
		return httpx.Validation(httpx.Detail{Field: "reference", Issue: "Referensi data tidak valid"})
	}
	return err
}

// ---------- Departments ----------

func (s *Service) ListDepartments(ctx context.Context, f domain.ListFilter, p httpx.PageRequest) (domain.PageResult[domain.Department], error) {
	return s.repo.ListDepartments(ctx, f, p)
}

func (s *Service) CreateDepartment(ctx context.Context, actor uuid.UUID, in domain.DepartmentInput) (*domain.Department, error) {
	if err := in.Validate(true); err != nil {
		return nil, err
	}
	id, _ := uuid.NewV7()
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.CreateDepartment(ctx, id, in); err != nil {
			return err
		}
		return s.auditLog(ctx, tx, actor, "DEPARTMENT_CREATED", "DEPARTMENT", id, nil,
			map[string]any{"code": in.Code, "name": in.Name, "parent_department_id": in.ParentDepartmentID})
	})
	if err != nil {
		return nil, translate(err, "Kode departemen sudah digunakan.")
	}
	return s.repo.GetDepartment(ctx, id)
}

func (s *Service) UpdateDepartment(ctx context.Context, actor, id uuid.UUID, in domain.DepartmentInput) (*domain.Department, error) {
	if err := in.Validate(false); err != nil {
		return nil, err
	}
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		old, err := tx.GetDepartment(ctx, id)
		if err != nil {
			return err
		}
		if in.ParentDepartmentID != nil {
			cycle, err := tx.DepartmentWouldCycle(ctx, id, *in.ParentDepartmentID)
			if err != nil {
				return err
			}
			if cycle {
				return httpx.Validation(httpx.Detail{Field: "parent_department_id", Issue: "Departemen induk membentuk siklus hierarki"})
			}
		}
		if err := tx.UpdateDepartment(ctx, id, in); err != nil {
			return err
		}
		return s.auditLog(ctx, tx, actor, "DEPARTMENT_UPDATED", "DEPARTMENT", id,
			map[string]any{"name": old.Name, "parent_department_id": old.ParentDepartmentID, "is_active": old.IsActive},
			map[string]any{"name": in.Name, "parent_department_id": in.ParentDepartmentID, "is_active": in.IsActive})
	})
	if err != nil {
		return nil, translate(err, "Data departemen bentrok.")
	}
	return s.repo.GetDepartment(ctx, id)
}

// ---------- Positions ----------

func (s *Service) ListPositions(ctx context.Context, f domain.ListFilter, p httpx.PageRequest) (domain.PageResult[domain.Position], error) {
	return s.repo.ListPositions(ctx, f, p)
}

func (s *Service) CreatePosition(ctx context.Context, actor uuid.UUID, in domain.PositionInput) (*domain.Position, error) {
	if err := in.Validate(true); err != nil {
		return nil, err
	}
	id, _ := uuid.NewV7()
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.CreatePosition(ctx, id, in); err != nil {
			return err
		}
		return s.auditLog(ctx, tx, actor, "POSITION_CREATED", "POSITION", id, nil,
			map[string]any{"code": in.Code, "title": in.Title, "grade_level": in.GradeLevel})
	})
	if err != nil {
		return nil, translate(err, "Kode jabatan sudah digunakan.")
	}
	return s.repo.GetPosition(ctx, id)
}

func (s *Service) UpdatePosition(ctx context.Context, actor, id uuid.UUID, in domain.PositionInput) (*domain.Position, error) {
	if err := in.Validate(false); err != nil {
		return nil, err
	}
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		old, err := tx.GetPosition(ctx, id)
		if err != nil {
			return err
		}
		if err := tx.UpdatePosition(ctx, id, in); err != nil {
			return err
		}
		return s.auditLog(ctx, tx, actor, "POSITION_UPDATED", "POSITION", id,
			map[string]any{"title": old.Title, "grade_level": old.GradeLevel, "is_active": old.IsActive},
			map[string]any{"title": in.Title, "grade_level": in.GradeLevel, "is_active": in.IsActive})
	})
	if err != nil {
		return nil, translate(err, "Data jabatan bentrok.")
	}
	return s.repo.GetPosition(ctx, id)
}

// ---------- Office locations ----------

func (s *Service) ListOfficeLocations(ctx context.Context, f domain.ListFilter, p httpx.PageRequest) (domain.PageResult[domain.OfficeLocation], error) {
	return s.repo.ListOfficeLocations(ctx, f, p)
}

func (s *Service) CreateOfficeLocation(ctx context.Context, actor uuid.UUID, in domain.OfficeLocationInput) (*domain.OfficeLocation, error) {
	if err := in.Validate(true); err != nil {
		return nil, err
	}
	id, _ := uuid.NewV7()
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.CreateOfficeLocation(ctx, id, in); err != nil {
			return err
		}
		return s.auditLog(ctx, tx, actor, "OFFICE_LOCATION_CREATED", "OFFICE_LOCATION", id, nil,
			map[string]any{"code": in.Code, "name": in.Name, "geofence_radius_meters": *in.GeofenceRadiusMeters})
	})
	if err != nil {
		return nil, translate(err, "Kode lokasi kantor sudah digunakan.")
	}
	return s.repo.GetOfficeLocation(ctx, id)
}

func (s *Service) UpdateOfficeLocation(ctx context.Context, actor, id uuid.UUID, in domain.OfficeLocationInput) (*domain.OfficeLocation, error) {
	if err := in.Validate(false); err != nil {
		return nil, err
	}
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		old, err := tx.GetOfficeLocation(ctx, id)
		if err != nil {
			return err
		}
		if err := tx.UpdateOfficeLocation(ctx, id, in); err != nil {
			return err
		}
		return s.auditLog(ctx, tx, actor, "OFFICE_LOCATION_UPDATED", "OFFICE_LOCATION", id,
			map[string]any{"name": old.Name, "latitude": old.Latitude, "longitude": old.Longitude, "geofence_radius_meters": old.GeofenceRadiusMeters, "is_active": old.IsActive},
			map[string]any{"name": in.Name, "latitude": *in.Latitude, "longitude": *in.Longitude, "geofence_radius_meters": *in.GeofenceRadiusMeters, "is_active": in.IsActive})
	})
	if err != nil {
		return nil, translate(err, "Data lokasi kantor bentrok.")
	}
	return s.repo.GetOfficeLocation(ctx, id)
}
