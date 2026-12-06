package domain

import "errors"

var (
	ErrNotFound                 = errors.New("data tidak ditemukan")
	ErrEmployeeNotFound         = errors.New("akun pengguna tidak terhubung dengan profil karyawan")
	ErrDuplicate                = errors.New("data sudah terdaftar")
	ErrInsufficientBalance      = errors.New("saldo cuti tidak mencukupi")
	ErrOverlappingLeave         = errors.New("tanggal cuti bertumpuk dengan pengajuan cuti lain yang masih aktif")
	ErrSelfApproval             = errors.New("Anda tidak dapat menyetujui atau menolak pengajuan milik sendiri")
	ErrAlreadyDecided           = errors.New("pengajuan sudah diputuskan sebelumnya")
	ErrNotAuthorizedStep        = errors.New("Anda tidak memiliki wewenang untuk memproses tahap persetujuan ini")
	ErrCannotCancel             = errors.New("pengajuan tidak dapat dibatalkan pada status saat ini")
	ErrCannotRevise             = errors.New("hanya pengajuan berstatus menunggu persetujuan yang dapat direvisi")
	ErrLeaveTypeInactive        = errors.New("jenis cuti sedang tidak aktif")
	ErrJointLeaveNotDeductible  = errors.New("hari libur terpilih bukan Cuti Bersama yang memotong cuti tahunan")
	ErrFileNotFound             = errors.New("lampiran tidak tersedia")
)
