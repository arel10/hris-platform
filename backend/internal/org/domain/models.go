package domain

import (
	"errors"
	"math"
	"regexp"
	"strings"
	"time"
	_ "time/tzdata" // zona waktu tertanam agar validasi timezone konsisten di semua OS
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/httpx"
)

var (
	ErrNotFound   = errors.New("record tidak ditemukan")
	ErrDuplicate  = errors.New("duplikasi data unik")
	ErrForeignKey = errors.New("referensi tidak valid")
)

var codeRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9_-]{1,29}$`)

func normalizeCode(code string, details *[]httpx.Detail) string {
	c := strings.ToUpper(strings.TrimSpace(code))
	if !codeRe.MatchString(c) {
		*details = append(*details, httpx.Detail{Field: "code", Issue: "Kode 2-30 karakter: huruf kapital, angka, '-' atau '_'"})
	}
	return c
}

func requireText(field, v string, max int, details *[]httpx.Detail) string {
	v = strings.TrimSpace(v)
	if n := utf8.RuneCountInString(v); n == 0 || n > max {
		*details = append(*details, httpx.Detail{Field: field, Issue: "Wajib diisi (maks " + itoa(max) + " karakter)"})
	}
	return v
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func fail(details []httpx.Detail) error {
	if len(details) > 0 {
		return httpx.Validation(details...)
	}
	return nil
}

// ListFilter dipakai seluruh endpoint list master data.
type ListFilter struct {
	Search string
	Active *bool
}

type PageResult[T any] struct {
	Items []T
	Total int
}

// ---------- Department ----------

type Department struct {
	ID                 uuid.UUID  `json:"id"`
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	ParentDepartmentID *uuid.UUID `json:"parent_department_id"`
	ParentName         *string    `json:"parent_name"`
	IsActive           bool       `json:"is_active"`
	EmployeeCount      int        `json:"employee_count"`
	CreatedAt          time.Time  `json:"created_at"`
}

type DepartmentInput struct {
	Code               string     `json:"code"`
	Name               string     `json:"name"`
	ParentDepartmentID *uuid.UUID `json:"parent_department_id"`
	IsActive           *bool      `json:"is_active"`
}

func (in *DepartmentInput) Validate(create bool) error {
	var d []httpx.Detail
	if create {
		in.Code = normalizeCode(in.Code, &d)
	}
	in.Name = requireText("name", in.Name, 150, &d)
	return fail(d)
}

// ---------- Position ----------

type Position struct {
	ID            uuid.UUID `json:"id"`
	Code          string    `json:"code"`
	Title         string    `json:"title"`
	GradeLevel    string    `json:"grade_level"`
	IsActive      bool      `json:"is_active"`
	EmployeeCount int       `json:"employee_count"`
	CreatedAt     time.Time `json:"created_at"`
}

type PositionInput struct {
	Code       string `json:"code"`
	Title      string `json:"title"`
	GradeLevel string `json:"grade_level"`
	IsActive   *bool  `json:"is_active"`
}

func (in *PositionInput) Validate(create bool) error {
	var d []httpx.Detail
	if create {
		in.Code = normalizeCode(in.Code, &d)
	}
	in.Title = requireText("title", in.Title, 150, &d)
	in.GradeLevel = strings.TrimSpace(in.GradeLevel)
	if utf8.RuneCountInString(in.GradeLevel) > 30 {
		d = append(d, httpx.Detail{Field: "grade_level", Issue: "Maks 30 karakter"})
	}
	return fail(d)
}

// ---------- Office location ----------

type OfficeLocation struct {
	ID                   uuid.UUID `json:"id"`
	Code                 string    `json:"code"`
	Name                 string    `json:"name"`
	Address              string    `json:"address"`
	Latitude             float64   `json:"latitude"`
	Longitude            float64   `json:"longitude"`
	GeofenceRadiusMeters int       `json:"geofence_radius_meters"`
	Timezone             string    `json:"timezone"`
	IsActive             bool      `json:"is_active"`
	EmployeeCount        int       `json:"employee_count"`
	CreatedAt            time.Time `json:"created_at"`
}

type OfficeLocationInput struct {
	Code                 string   `json:"code"`
	Name                 string   `json:"name"`
	Address              string   `json:"address"`
	Latitude             *float64 `json:"latitude"`
	Longitude            *float64 `json:"longitude"`
	GeofenceRadiusMeters *int     `json:"geofence_radius_meters"`
	Timezone             string   `json:"timezone"`
	IsActive             *bool    `json:"is_active"`
}

func (in *OfficeLocationInput) Validate(create bool) error {
	var d []httpx.Detail
	if create {
		in.Code = normalizeCode(in.Code, &d)
	}
	in.Name = requireText("name", in.Name, 150, &d)
	in.Address = strings.TrimSpace(in.Address)
	if utf8.RuneCountInString(in.Address) > 500 {
		d = append(d, httpx.Detail{Field: "address", Issue: "Alamat maksimal 500 karakter"})
	}
	if in.Latitude == nil || math.IsNaN(*in.Latitude) || math.IsInf(*in.Latitude, 0) || *in.Latitude < -90 || *in.Latitude > 90 {
		d = append(d, httpx.Detail{Field: "latitude", Issue: "Latitude wajib, rentang -90 s.d. 90"})
	}
	if in.Longitude == nil || math.IsNaN(*in.Longitude) || math.IsInf(*in.Longitude, 0) || *in.Longitude < -180 || *in.Longitude > 180 {
		d = append(d, httpx.Detail{Field: "longitude", Issue: "Longitude wajib, rentang -180 s.d. 180"})
	}
	if in.GeofenceRadiusMeters == nil {
		r := 100
		in.GeofenceRadiusMeters = &r
	}
	if *in.GeofenceRadiusMeters < 10 || *in.GeofenceRadiusMeters > 5000 {
		d = append(d, httpx.Detail{Field: "geofence_radius_meters", Issue: "Radius geofence 10-5000 meter"})
	}
	in.Timezone = strings.TrimSpace(in.Timezone)
	if in.Timezone == "" {
		in.Timezone = "Asia/Jakarta"
	}
	if strings.EqualFold(in.Timezone, "local") || len(in.Timezone) > 50 {
		d = append(d, httpx.Detail{Field: "timezone", Issue: "Zona waktu IANA tidak valid"})
	} else if _, err := time.LoadLocation(in.Timezone); err != nil {
		d = append(d, httpx.Detail{Field: "timezone", Issue: "Zona waktu IANA tidak valid"})
	}
	return fail(d)
}
