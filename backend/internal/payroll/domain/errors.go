package domain

import "errors"

var (
	ErrNotFound          = errors.New("data payroll tidak ditemukan")
	ErrDuplicate         = errors.New("data payroll sudah terdaftar")
	ErrPeriodLocked      = errors.New("periode payroll sudah terkunci permanen (immutable)")
	ErrPeriodCalculating = errors.New("kalkulasi payroll untuk periode ini sedang berjalan")
	ErrInvalidTransition = errors.New("transisi status periode payroll tidak diizinkan")
	ErrSelfApproval      = errors.New("verifikator dan penyetuju payroll tidak boleh pengguna yang sama (Segregation of Duties)")
	ErrEmptyPeriod       = errors.New("tidak ada karyawan yang memenuhi syarat pada periode payroll ini")
	ErrForbidden         = errors.New("akses ditolak")
)
