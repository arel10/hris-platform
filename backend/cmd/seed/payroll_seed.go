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
	structures  int
	periods     int
	payslips    int
	adjustments int
}

func seedPayrollDemo(
	ctx context.Context,
	pool *pgxpool.Pool,
	cipher pdomain.Cipher,
	userIDByEmail map[string]uuid.UUID,
	empIDByCode map[string]uuid.UUID,
) (payrollSeedStats, error) {
	var stats payrollSeedStats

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

	// 1. Struktur gaji realistis skala PT teknologi menengah Indonesia (gaji pokok, tunjangan jabatan, makan & transport harian)
	type salSpec struct {
		code  string
		basic float64
		pos   float64
		meal  float64
		trans float64
	}
	specs := []salSpec{
		{"EMP00001", 32_000_000, 8_000_000, 75_000, 75_000}, // Hendra Wijaya (Direktur Utama)
		{"EMP00002", 16_500_000, 3_500_000, 50_000, 50_000}, // Nadia Kusuma (HR Manager)
		{"EMP00003", 16_000_000, 3_200_000, 50_000, 50_000}, // Dimas Pratama (Finance Manager)
		{"EMP00004", 19_000_000, 4_500_000, 50_000, 50_000}, // Raka Mahendra (Engineering Manager)
		{"EMP00005", 13_500_000, 2_000_000, 45_000, 40_000}, // Budi Santoso (Senior SWE)
		{"EMP00006", 7_800_000, 1_000_000, 35_000, 30_000},  // Siti Rahmawati (HR Specialist — Bandung)
		{"EMP00007", 11_000_000, 1_200_000, 40_000, 35_000}, // Fajar Nugroho (SWE)
		{"EMP00008", 8_500_000, 750_000, 40_000, 35_000},    // Larasati Putri (SWE Probation)
		{"EMP00009", 17_500_000, 3_800_000, 50_000, 50_000}, // Andi Wibowo (Product Manager)
		{"EMP00010", 9_800_000, 1_200_000, 40_000, 35_000},  // Citra Lestari (UI/UX Designer — Bandung)
		{"EMP00011", 8_200_000, 1_000_000, 40_000, 35_000},  // Bagus Setiawan (Staff Finance)
		{"EMP00012", 14_500_000, 2_800_000, 45_000, 45_000}, // Teguh Prasetyo (Operations Lead — Surabaya)
		{"EMP00013", 6_500_000, 750_000, 35_000, 30_000},    // Maya Kartika (Customer Success — Surabaya)
		{"EMP00014", 11_500_000, 1_500_000, 40_000, 35_000}, // Reza Pahlevi (SWE — Surabaya)
		{"EMP00015", 10_500_000, 1_000_000, 40_000, 35_000}, // Deni Kurniawan (Resigned — riwayat gaji)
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
			Notes:              "Struktur gaji standar PT Ranah Nusantara Teknologi",
			Items:              items,
		}); err != nil {
			return stats, fmt.Errorf("seed salary %s: %w", sp.code, err)
		}
		stats.structures++
	}

	// 2. Seed 3 periode payroll (idempoten: hanya saat tabel payroll_periods masih kosong):
	//    - 2 bulan lalu : LOCKED + slip gaji terbit (memperkaya grafik tren biaya payroll)
	//    - 1 bulan lalu : LOCKED + slip gaji terbit
	//    - Bulan ini    : CALCULATED + 1 adjustment rapel PENDING (siap diverifikasi Finance & disetujui Director)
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
	twoMonthsAgo := time.Date(now.Year(), now.Month()-2, 1, 0, 0, 0, 0, loc)
	prevMonth := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, loc)
	curMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)

	finEmpID := empIDByCode["EMP00003"]
	dirEmpID := empIDByCode["EMP00001"]
	finP := &rbac.Principal{UserID: finUID, RoleCode: "FINANCE", FullName: "Dimas Pratama", EmployeeID: &finEmpID}
	dirP := &rbac.Principal{UserID: dirUID, RoleCode: "DIRECTOR", FullName: "Hendra Wijaya", EmployeeID: &dirEmpID}

	lockFullCycle := func(month time.Time, note string) (uuid.UUID, error) {
		p, err := svc.CreatePeriod(ctx, finUID, pdomain.CreatePeriodInput{
			PeriodCode: month.Format("2006-01"),
			Notes:      note,
		})
		if err != nil {
			return uuid.Nil, err
		}
		if _, err := svc.CalculatePeriodSync(ctx, finUID, p.ID); err != nil {
			return uuid.Nil, err
		}
		if _, err := svc.VerifyPeriod(ctx, finP, p.ID, "Verifikasi Finance selesai — seluruh komponen & PPh 21 sesuai"); err != nil {
			return uuid.Nil, err
		}
		if _, err := svc.ApprovePeriod(ctx, dirP, p.ID, pdomain.PeriodDecisionInput{Decision: "APPROVED", Notes: "Disetujui Direktur Utama"}); err != nil {
			return uuid.Nil, err
		}
		locked, err := svc.LockPeriod(ctx, finP, p.ID)
		if err != nil {
			return uuid.Nil, err
		}
		stats.periods++
		stats.payslips += locked.TotalEmployees
		return p.ID, nil
	}

	if _, err := lockFullCycle(twoMonthsAgo, "Payroll terkunci & slip gaji terbit (2 bulan lalu)"); err != nil {
		return stats, fmt.Errorf("seed period -2m: %w", err)
	}
	prevPeriodID, err := lockFullCycle(prevMonth, "Payroll terkunci & slip gaji terbit (bulan lalu)")
	if err != nil {
		return stats, fmt.Errorf("seed period -1m: %w", err)
	}

	// Tambah 1 contoh adjustment rapel/bonus proyek pada Budi Santoso agar langsung ikut terhitung di periode bulan berjalan!
	if budiID, ok := empIDByCode["EMP00005"]; ok {
		taxable := true
		if _, err := svc.CreateAdjustment(ctx, finP, pdomain.AdjustmentInput{
			EmployeeID:        budiID,
			ReferencePeriodID: &prevPeriodID,
			AdjustmentType:    pdomain.AdjAddition,
			IsTaxable:         &taxable,
			Amount:            750_000,
			Reason:            "Rapel tunjangan piket rilis sistem bulan sebelumnya",
		}); err != nil {
			return stats, fmt.Errorf("seed payroll adjustment: %w", err)
		}
		stats.adjustments++
	}

	// Periode bulan berjalan -> CALCULATED (siap review Finance & approval Director)
	pCur, err := svc.CreatePeriod(ctx, finUID, pdomain.CreatePeriodInput{
		PeriodCode: curMonth.Format("2006-01"),
		Notes:      "Periode payroll berjalan (siap verifikasi Finance & persetujuan Direktur)",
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
