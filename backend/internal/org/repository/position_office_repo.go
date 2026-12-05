package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"hris/internal/httpx"
	"hris/internal/org/domain"
)

const posSelect = `
	SELECT p.id, p.code, p.title, p.grade_level, p.is_active, COALESCE(ec.cnt, 0), p.created_at
	FROM positions p
	LEFT JOIN (SELECT position_id, COUNT(*) AS cnt FROM employee_employments WHERE is_current GROUP BY position_id) ec
	       ON ec.position_id = p.id`

func scanPos(row interface{ Scan(...any) error }) (domain.Position, error) {
	var p domain.Position
	err := row.Scan(&p.ID, &p.Code, &p.Title, &p.GradeLevel, &p.IsActive, &p.EmployeeCount, &p.CreatedAt)
	return p, err
}

func (r *Postgres) ListPositions(ctx context.Context, f domain.ListFilter, pg httpx.PageRequest) (domain.PageResult[domain.Position], error) {
	where, args := filterWhere(f, "p", "code", "title")
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM positions p`+where, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.Position]{}, err
	}
	args = append(args, pg.PerPage, pg.Offset())
	rows, err := r.q.Query(ctx, posSelect+where+fmt.Sprintf(` ORDER BY p.title, p.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return domain.PageResult[domain.Position]{}, err
	}
	defer rows.Close()
	items := []domain.Position{}
	for rows.Next() {
		p, err := scanPos(rows)
		if err != nil {
			return domain.PageResult[domain.Position]{}, err
		}
		items = append(items, p)
	}
	return domain.PageResult[domain.Position]{Items: items, Total: total}, rows.Err()
}

func (r *Postgres) GetPosition(ctx context.Context, id uuid.UUID) (*domain.Position, error) {
	p, err := scanPos(r.q.QueryRow(ctx, posSelect+` WHERE p.id = $1`, id))
	if err != nil {
		return nil, mapErr(err)
	}
	return &p, nil
}

func (r *Postgres) CreatePosition(ctx context.Context, id uuid.UUID, in domain.PositionInput) error {
	active := in.IsActive == nil || *in.IsActive
	_, err := r.q.Exec(ctx, `INSERT INTO positions (id, code, title, grade_level, is_active) VALUES ($1,$2,$3,$4,$5)`,
		id, in.Code, in.Title, in.GradeLevel, active)
	return mapErr(err)
}

func (r *Postgres) UpdatePosition(ctx context.Context, id uuid.UUID, in domain.PositionInput) error {
	tag, err := r.q.Exec(ctx, `UPDATE positions SET title=$2, grade_level=$3, is_active=COALESCE($4, is_active), updated_at=NOW() WHERE id=$1`,
		id, in.Title, in.GradeLevel, in.IsActive)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	return nil
}

// ---------- Office locations ----------

const officeSelect = `
	SELECT o.id, o.code, o.name, o.address, o.latitude::float8, o.longitude::float8, o.geofence_radius_meters,
	       o.timezone, o.is_active, COALESCE(ec.cnt, 0), o.created_at
	FROM office_locations o
	LEFT JOIN (SELECT office_location_id, COUNT(*) AS cnt FROM employee_employments WHERE is_current GROUP BY office_location_id) ec
	       ON ec.office_location_id = o.id`

func scanOffice(row interface{ Scan(...any) error }) (domain.OfficeLocation, error) {
	var o domain.OfficeLocation
	err := row.Scan(&o.ID, &o.Code, &o.Name, &o.Address, &o.Latitude, &o.Longitude, &o.GeofenceRadiusMeters,
		&o.Timezone, &o.IsActive, &o.EmployeeCount, &o.CreatedAt)
	return o, err
}

func (r *Postgres) ListOfficeLocations(ctx context.Context, f domain.ListFilter, pg httpx.PageRequest) (domain.PageResult[domain.OfficeLocation], error) {
	where, args := filterWhere(f, "o", "code", "name")
	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM office_locations o`+where, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.OfficeLocation]{}, err
	}
	args = append(args, pg.PerPage, pg.Offset())
	rows, err := r.q.Query(ctx, officeSelect+where+fmt.Sprintf(` ORDER BY o.name, o.id LIMIT $%d OFFSET $%d`, len(args)-1, len(args)), args...)
	if err != nil {
		return domain.PageResult[domain.OfficeLocation]{}, err
	}
	defer rows.Close()
	items := []domain.OfficeLocation{}
	for rows.Next() {
		o, err := scanOffice(rows)
		if err != nil {
			return domain.PageResult[domain.OfficeLocation]{}, err
		}
		items = append(items, o)
	}
	return domain.PageResult[domain.OfficeLocation]{Items: items, Total: total}, rows.Err()
}

func (r *Postgres) GetOfficeLocation(ctx context.Context, id uuid.UUID) (*domain.OfficeLocation, error) {
	o, err := scanOffice(r.q.QueryRow(ctx, officeSelect+` WHERE o.id = $1`, id))
	if err != nil {
		return nil, mapErr(err)
	}
	return &o, nil
}

func (r *Postgres) CreateOfficeLocation(ctx context.Context, id uuid.UUID, in domain.OfficeLocationInput) error {
	active := in.IsActive == nil || *in.IsActive
	_, err := r.q.Exec(ctx, `INSERT INTO office_locations (id, code, name, address, latitude, longitude, geofence_radius_meters, timezone, is_active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		id, in.Code, in.Name, in.Address, *in.Latitude, *in.Longitude, *in.GeofenceRadiusMeters, in.Timezone, active)
	return mapErr(err)
}

func (r *Postgres) UpdateOfficeLocation(ctx context.Context, id uuid.UUID, in domain.OfficeLocationInput) error {
	tag, err := r.q.Exec(ctx, `UPDATE office_locations SET name=$2, address=$3, latitude=$4, longitude=$5,
		geofence_radius_meters=$6, timezone=$7, is_active=COALESCE($8, is_active), updated_at=NOW() WHERE id=$1`,
		id, in.Name, in.Address, *in.Latitude, *in.Longitude, *in.GeofenceRadiusMeters, in.Timezone, in.IsActive)
	if err != nil {
		return mapErr(err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrNotFound
	}
	return nil
}
