package domain

import "errors"

var (
	ErrNotFound         = errors.New("data tidak ditemukan")
	ErrEmployeeNotFound = errors.New("akun Anda belum terhubung dengan profil karyawan aktif")
	ErrAlreadyCheckedIn = errors.New("Anda sudah melakukan check-in hari ini")
	ErrNotCheckedIn     = errors.New("Anda belum melakukan check-in hari ini")
	ErrAlreadyCheckedOut = errors.New("Anda sudah melakukan check-out hari ini")
	ErrAlreadyDecided   = errors.New("pengajuan ini sudah diproses sebelumnya")
	ErrSelfApproval     = errors.New("Anda tidak dapat menyetujui atau menolak pengajuan milik sendiri")
	ErrCannotCancel     = errors.New("hanya pengajuan berstatus PENDING yang dapat dibatalkan")
	ErrDuplicate        = errors.New("data sudah ada")
	ErrNoDefaultSchedule = errors.New("jadwal kerja default belum tersedia")
	ErrFileNotFound     = errors.New("lampiran atau selfie tidak tersedia")
	ErrInvalidTimeRange = errors.New("rentang waktu tidak valid")
)
