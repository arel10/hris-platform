package rbac

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Letter code: A=ALL, D=DIRECT_REPORTS, S=SELF, L=LIMITED, P=DEPARTMENT, '-'=NONE (tidak disimpan).
// Urutan kolom: SUPER_ADMIN HR MANAGER EMPLOYEE FINANCE DIRECTOR — mengikuti matriks pada spesifikasi RBAC.
type permSeed struct {
	Code, Module, Desc, Grants string
}

var permissionSeeds = []permSeed{
	{"employee.read", "employee", "Melihat data karyawan", "AADSLA"},
	{"employee.create", "employee", "Menambah karyawan", "AA----"},
	{"employee.update", "employee", "Mengubah data karyawan", "AA-S--"},
	{"employee.status", "employee", "Mengubah status kepegawaian", "AA----"},
	{"employee.payroll_info.read", "employee", "Melihat rekening, NPWP, PTKP, BPJS", "AA-SAA"},
	{"employee.payroll_info.update", "employee", "Mengubah rekening, NPWP, PTKP, BPJS", "AA--A-"},
	{"employee.document.read", "employee", "Melihat/mengunduh dokumen karyawan", "AA-S--"},
	{"employee.document.manage", "employee", "Mengelola dokumen karyawan", "AA----"},
	{"employee.import", "employee", "Import massal karyawan", "AA--LA"},
	{"employee.export", "employee", "Export data karyawan", "AA--LA"},

	{"attendance.checkin", "attendance", "Check-in/check-out", "SSSSSS"},
	{"attendance.read", "attendance", "Melihat riwayat absensi", "AADS-A"},
	{"attendance.recap", "attendance", "Rekap absensi", "AAD-AA"},
	{"attendance.export", "attendance", "Export rekap absensi", "AAD-AA"},
	{"attendance.manage", "attendance", "Mengelola hari libur & jadwal kerja", "AA----"},
	{"attendance.correction.create", "attendance", "Mengajukan koreksi absensi", "SSSSSS"},
	{"attendance.correction.read", "attendance", "Melihat koreksi absensi", "AADSSS"},
	{"attendance.correction.approve", "attendance", "Menyetujui koreksi absensi", "AAD---"},
	{"overtime.create", "attendance", "Mengajukan lembur", "AADSS-"},
	{"overtime.read", "attendance", "Melihat pengajuan lembur", "AADSS-"},
	{"overtime.approve", "attendance", "Menyetujui lembur", "AAD---"},

	{"leave.config", "leave", "Konfigurasi jenis cuti", "AA----"},
	{"leave.read", "leave", "Melihat cuti & saldo", "AADS-A"},
	{"leave.create", "leave", "Mengajukan cuti", "SSSSSS"},
	{"leave.manage", "leave", "Membatalkan/mengelola cuti", "AA----"},
	{"leave.approve.manager", "leave", "Approval cuti tahap atasan", "A-D---"},
	{"leave.approve.hr", "leave", "Approval cuti tahap HR", "AA----"},
	{"leave.calendar", "leave", "Kalender cuti", "AADPAA"},
	{"approval.delegate", "leave", "Delegasi wewenang approval", "A-S---"},
	{"approval.inbox", "leave", "Inbox approval", "AAD---"},

	{"payroll.config", "payroll", "Master komponen payroll", "A---A-"},
	{"payroll.read", "payroll", "Melihat payroll", "AL--AA"},
	{"payroll.manage", "payroll", "Mengelola payroll & struktur gaji", "A---A-"},
	{"payroll.calculate", "payroll", "Menjalankan kalkulasi payroll", "A---A-"},
	{"payroll.verify", "payroll", "Verifikasi payroll", "A---A-"},
	{"payroll.approve", "payroll", "Menyetujui payroll", "A----A"},
	{"payroll.lock", "payroll", "Mengunci payroll", "A---AA"},
	{"payroll.export", "payroll", "Export payroll", "A---AA"},
	{"payslip.read", "payroll", "Melihat slip gaji", "ASSSAS"},

	{"report.dashboard", "report", "Dashboard ringkasan", "AADSAA"},
	{"report.hr", "report", "Laporan HR", "AAD--A"},
	{"report.payroll", "report", "Laporan payroll", "A---AA"},

	{"org.read", "system", "Melihat master organisasi", "AAAAAA"},
	{"org.manage", "system", "Mengelola master organisasi", "AA----"},
	{"system.manage", "system", "Mengelola role, user & pengaturan sistem", "A-----"},
	{"audit.read", "system", "Membaca audit log", "ALL-LA"},
}

type roleSeed struct {
	Code, Name  string
	Requires2FA bool
}

var roleSeeds = []roleSeed{
	{"SUPER_ADMIN", "Super Admin", true},
	{"HR", "HR", true},
	{"MANAGER", "Manager", false},
	{"EMPLOYEE", "Employee", false},
	{"FINANCE", "Finance", true},
	{"DIRECTOR", "Director", true},
}

var letterScope = map[byte]Scope{'A': ScopeAll, 'D': ScopeDirectReports, 'S': ScopeSelf, 'L': ScopeLimited, 'P': ScopeDepartment}

// Seed mengisi role, permission, dan matriks bawaan. Matriks role hanya diisi saat role pertama kali dibuat,
// sehingga perubahan yang dilakukan Super Admin tidak tertimpa saat aplikasi restart.
func Seed(ctx context.Context, pool *pgxpool.Pool) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	permBatch := &pgx.Batch{}
	for _, p := range permissionSeeds {
		permBatch.Queue(`INSERT INTO permissions (code, module, description) VALUES ($1,$2,$3)
			ON CONFLICT (code) DO UPDATE SET module = EXCLUDED.module, description = EXCLUDED.description`,
			p.Code, p.Module, p.Desc)
	}
	if err := execBatch(ctx, tx, permBatch); err != nil {
		return err
	}

	grantBatch := &pgx.Batch{}
	for i, r := range roleSeeds {
		var roleID string
		err := tx.QueryRow(ctx, `INSERT INTO roles (code, name, requires_2fa, is_system) VALUES ($1,$2,$3,true)
			ON CONFLICT (code) DO NOTHING RETURNING id`, r.Code, r.Name, r.Requires2FA).Scan(&roleID)
		if err == pgx.ErrNoRows {
			continue // sudah ada
		}
		if err != nil {
			return err
		}
		for _, p := range permissionSeeds {
			letter := p.Grants[i]
			if letter == '-' {
				continue
			}
			grantBatch.Queue(`INSERT INTO role_permissions (role_id, permission_id, access_scope)
				SELECT $1, id, $2 FROM permissions WHERE code = $3 ON CONFLICT DO NOTHING`,
				roleID, string(letterScope[letter]), p.Code)
		}
	}
	if grantBatch.Len() > 0 {
		if err := execBatch(ctx, tx, grantBatch); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func execBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch) error {
	br := tx.SendBatch(ctx, b)
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return err
		}
	}
	return br.Close()
}

func init() {
	for _, p := range permissionSeeds {
		if len(p.Grants) != len(roleSeeds) || strings.ContainsAny(p.Code, " ") {
			panic("seed permission salah format: " + p.Code)
		}
	}
}
