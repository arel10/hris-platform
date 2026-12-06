package main

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	pdomain "hris/internal/payroll/domain"
	prepo "hris/internal/payroll/repository"
	pservice "hris/internal/payroll/service"
	"hris/internal/rbac"
)

type payrollSeedStats struct {
	structures int
	periods    int
	payslips   int
}

func seedPayrollDemo(
	ctx context.Context,
	pool *pgxpool.Pool,
	cipher pdomain.Cipher,
	userIDByEmail map[string]uuid.UUID,
	empIDByCode map[string]uuid.UUID,
) (payrollSeedStats, error) {
	var stats payrollSeedStats

	// Muat komponen master (BASIC_SALARY, ALLOW_POSITION, ALLOW_MEAL, ALLOW_TRANSPORT)
	compByCode := map[string]uuid.UUID{}
	rows, err := pool.Query(ctx, `SELECT id, code FROM payroll_components`)
	if err != nil {
		return stats, err
	}
	for rows.Next() {
		var id uuid.UUID
		var code string
		if err := rows.Scan(&id, &code); err != nil {
			rows.Close()
			return stats, err
		}
		compByCode[code] = id
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return stats, err
	}

	finUID := userIDByEmail["finance@ranah.id"]
	dirUID := userIDByEmail["direktur@ranah.id"]
	adminUID := userIDByEmail["admin@ranah.id"]
	if finUID == uuid.Nil || dirUID == uuid.Nil {
		return stats, nil
	}
	seedActorUID := adminUID
	if seedActorUID == uuid.Nil {
		seedActorUID = dirUID
	}
	seedActor := &rbac.Principal{
		UserID:   seedActorUID,
		RoleCode: "SUPER_ADMIN",
		Perms:    map[string]rbac.Scope{"system.manage": rbac.ScopeAll},
	}

	repo := prepo.NewPostgres(pool, audit.NewLogger())
	svc := pservice.New(repo, cipher, nil, nil, "", nil)
	defer svc.Close()

	// 1. Seed struktur gaji awal realistis per karyawan (hanya jika belum punya struktur gaji)
	type salSpec struct {
		code  string
		basic float64
		pos   float64
		meal  float64
		trans float64
	}
	specs := []salSpec{
		{"EMP00001", 28_000_000, 7_000_000, 75_000, 75_000}, // Hendra Wijaya (Direktur)
		{"EMP00002", 16_000_000, 3_500_000, 50_000, 50_000}, // Nadia Kusuma (HR Manager)
		{"EMP00003", 15_500_000, 3_000_000, 50_000, 50_000}, // Dimas Pratama (Finance Manager)
		{"EMP00004", 18_000_000, 4_000_000, 50_000, 50_000}, // Raka Mahendra (Eng Manager)
		{"EMP00005", 11_000_000, 1_500_000, 40_000, 35_000}, // Budi Santoso (SWE)
		{"EMP00006", 7_500_000, 1_000_000, 35_000, 30_000},  // Siti Rahmawati (HR Specialist)
	}

	effStart := time.Date(time.Now().Year()-1, 1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	for _, sp := range specs {
		empID, ok := empIDByCode[sp.code]
		if !ok {
			continue
		}
		var cnt int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM employee_salary_components WHERE employee_id = $1`, empID).Scan(&cnt); err != nil {
			return stats, err
		}
		if cnt > 0 {
			continue
		}
		items := []pdomain.SalaryComponentItemInput{}
		addItem := func(code string, amt float64) {
			if id, ok := compByCode[code]; ok && amt > 0 {
				items = append(items, pdomain.SalaryComponentItemInput{ComponentID: id, AmountOrRate: amt})
			}
		}
		addItem("BASIC_SALARY", sp.basic)
		addItem("ALLOW_POSITION", sp.pos)
		addItem("ALLOW_MEAL", sp.meal)
		addItem("ALLOW_TRANSPORT", sp.trans)

		if _, err := svc.UpdateEmployeeStructure(ctx, seedActor, empID, pdomain.UpdateSalaryStructureInput{
			EffectiveStartDate: effStart,
			Notes:              "Struktur gaji awal (seed demo)",
			Items:              items,
		}); err != nil {
			return stats, fmt.Errorf("seed salary %s: %w", sp.code, err)
		}
		stats.structures++
	}

	// 2. Seed 2 periode payroll (hanya bila payroll_periods masih kosong agar 100% idempoten):
	//    - Bulan lalu: LOCKED + Slip Gaji terbit untuk seluruh karyawan demo
	//    - Bulan berjalan: CALCULATED (siap diverifikasi Finance & disetujui Director)
	var existingPeriods int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM payroll_periods`).Scan(&existingPeriods); err != nil {
		return stats, err
	}
	if existingPeriods > 0 {
		return stats, nil
	}

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	now := time.Now().In(loc)
	prevMonth := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loc)
	curMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)

	finP := &rbac.Principal{UserID: finUID, RoleCode: "FINANCE", FullName: "Dimas Pratama"}
	dirP := &rbac.Principal{UserID: dirUID, RoleCode: "DIRECTOR", FullName: "Hendra Wijaya"}

	// Periode bulan lalu -> CALCULATED -> VERIFIED -> APPROVED -> LOCKED
	pPrev, err := svc.CreatePeriod(ctx, finUID, pdomain.CreatePeriodInput{
		PeriodCode: prevMonth.Format("2006-01"),
		Notes:      "Periode payroll demo (sudah terkunci & slip gaji terbit)",
	})
	if err != nil {
		return stats, fmt.Errorf("seed prev period: %w", err)
	}
	if _, err := svc.CalculatePeriodSync(ctx, finUID, pPrev.ID); err != nil {
		return stats, fmt.Errorf("calc prev period: %w", err)
	}
	if _, err := svc.VerifyPeriod(ctx, finP, pPrev.ID, "Verifikasi Finance selesai"); err != nil {
		return stats, fmt.Errorf("verify prev period: %w", err)
	}
	if _, err := svc.ApprovePeriod(ctx, dirP, pPrev.ID, pdomain.PeriodDecisionInput{Decision: "APPROVED", Notes: "Disetujui Direktur"}); err != nil {
		return stats, fmt.Errorf("approve prev period: %w", err)
	}
	lockedPrev, err := svc.LockPeriod(ctx, finP, pPrev.ID)
	if err != nil {
		return stats, fmt.Errorf("lock prev period: %w", err)
	}
	stats.periods++
	stats.payslips += lockedPrev.TotalEmployees

	// Periode bulan berjalan -> CALCULATED (siap review Finance)
	pCur, err := svc.CreatePeriod(ctx, finUID, pdomain.CreatePeriodInput{
		PeriodCode: curMonth.Format("2006-01"),
		Notes:      "Periode payroll berjalan (siap verifikasi Finance)",
	})
	if err != nil {
		return stats, fmt.Errorf("seed cur period: %w", err)
	}
	if _, err := svc.CalculatePeriodSync(ctx, finUID, pCur.ID); err != nil {
		return stats, fmt.Errorf("calc cur period: %w", err)
	}
	stats.periods++

	return stats, nil
}
