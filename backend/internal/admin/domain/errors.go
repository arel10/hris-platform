package domain

import "errors"

// Sentinel errors dari layer repository agar service independen dari driver SQL.
var (
	ErrNotFound   = errors.New("record tidak ditemukan")
	ErrDuplicate  = errors.New("duplikasi data unik")
	ErrForeignKey = errors.New("referensi foreign key tidak valid")
)

// UnknownPermissionError dikembalikan ketika kode permission tidak terdaftar di tabel permissions.
type UnknownPermissionError struct{ Code string }

func (e *UnknownPermissionError) Error() string { return "permission tidak dikenal: " + e.Code }
