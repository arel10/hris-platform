package domain

import (
	"context"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
)

// Repository: kontrak persistensi master organisasi.
type Repository interface {
	WithTx(ctx context.Context, fn func(tx Repository) error) error
	LogAudit(ctx context.Context, e audit.Entry) error

	ListDepartments(ctx context.Context, f ListFilter, p httpx.PageRequest) (PageResult[Department], error)
	GetDepartment(ctx context.Context, id uuid.UUID) (*Department, error)
	CreateDepartment(ctx context.Context, id uuid.UUID, in DepartmentInput) error
	UpdateDepartment(ctx context.Context, id uuid.UUID, in DepartmentInput) error
	// DepartmentWouldCycle true bila menjadikan parentID sebagai induk id membentuk siklus.
	DepartmentWouldCycle(ctx context.Context, id, parentID uuid.UUID) (bool, error)

	ListPositions(ctx context.Context, f ListFilter, p httpx.PageRequest) (PageResult[Position], error)
	GetPosition(ctx context.Context, id uuid.UUID) (*Position, error)
	CreatePosition(ctx context.Context, id uuid.UUID, in PositionInput) error
	UpdatePosition(ctx context.Context, id uuid.UUID, in PositionInput) error

	ListOfficeLocations(ctx context.Context, f ListFilter, p httpx.PageRequest) (PageResult[OfficeLocation], error)
	GetOfficeLocation(ctx context.Context, id uuid.UUID) (*OfficeLocation, error)
	CreateOfficeLocation(ctx context.Context, id uuid.UUID, in OfficeLocationInput) error
	UpdateOfficeLocation(ctx context.Context, id uuid.UUID, in OfficeLocationInput) error
}
