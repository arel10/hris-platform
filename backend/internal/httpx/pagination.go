package httpx

import (
	"net/http"
	"strconv"

	"github.com/google/uuid"
)

const (
	DefaultPage    = 1
	DefaultPerPage = 20
	MaxPerPage     = 100
)

// PageRequest menampung parameter paginasi standar untuk seluruh endpoint list.
type PageRequest struct {
	Page    int
	PerPage int
}

// Offset menghitung nilai OFFSET SQL berdasarkan halaman aktif.
func (p PageRequest) Offset() int {
	return (p.Page - 1) * p.PerPage
}

// Meta membangun struktur metadata paginasi standar sesuai REST API Specification.
func (p PageRequest) Meta(total int) map[string]any {
	pages := (total + p.PerPage - 1) / p.PerPage
	return map[string]any{
		"page":        p.Page,
		"per_page":    p.PerPage,
		"total_items": total,
		"total_pages": pages,
	}
}

// ParsePaging membaca query parameter `page` dan `per_page` dengan batas aman.
func ParsePaging(r *http.Request) PageRequest {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	per, _ := strconv.Atoi(q.Get("per_page"))
	if page < 1 {
		page = DefaultPage
	}
	if per < 1 {
		per = DefaultPerPage
	}
	if per > MaxPerPage {
		per = MaxPerPage
	}
	return PageRequest{Page: page, PerPage: per}
}

// PathUUID mengambil dan memvalidasi path parameter UUID; mengembalikan ErrNotFound bila format tidak valid.
func PathUUID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, ErrNotFound
	}
	return id, nil
}
