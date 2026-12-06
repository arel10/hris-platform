package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/payroll/service"
	"hris/internal/rbac"
)

func TestMoneyExactDecimalAndOvertimePP35(t *testing.T) {
	// Contoh langsung dari UI/UX Spec §6: Upah tetap Rp 9.000.000, lembur 4.5 jam pengali -> (9.000.000 / 173) * 4.5 = 234.104
	if got := domain.OvertimePP35Rupiah(9_000_000, 4.5); got != 234_104 {
		t.Fatalf("OvertimePP35(9jt, 4.5) = %d, want 234104", got)
	}
	if got := domain.MulPercent(10_000_000, 3.7); got != 370_000 {
		t.Fatalf("MulPercent(10jt, 3.7%%) = %d, want 370000", got)
	}
	if got := domain.MulPercent(10_547_400, 1.0); got != 105_474 {
		t.Fatalf("MulPercent(cap JP, 1%%) = %d, want 105474", got)
	}
	if got := domain.ProrataDeduction(10_500_000, 1.5, 21); got != 750_000 {
		t.Fatalf("ProrataDeduction(10.5jt, 1.5/21) = %d, want 750000", got)
	}
}

func TestPPh21TERGrossGrossUpNetAndDecemberPasal17(t *testing.T) {
	// TER Kat. A (TK/0): Rp 10.000.000 -> 2.00% = Rp 200.000
	taxA, catA, rateA := domain.CalculateMonthlyTER("TK/0", 10_000_000)
	if catA != "A" || rateA != 2.0 || taxA != 200_000 {
		t.Fatalf("TER A 10jt = (%d, %s, %.2f), want (200000, A, 2.00)", taxA, catA, rateA)
	}
	// TER Kat. B (K/1): Rp 10.000.000 -> 1.50% = Rp 150.000
	taxB, catB, rateB := domain.CalculateMonthlyTER("K/1", 10_000_000)
	if catB != "B" || rateB != 1.5 || taxB != 150_000 {
		t.Fatalf("TER B 10jt = (%d, %s, %.2f), want (150000, B, 1.50)", taxB, catB, rateB)
	}
	// TER Kat. C (K/3): Rp 6.500.000 -> 0%
	taxC, catC, rateC := domain.CalculateMonthlyTER("K/3", 6_500_000)
	if catC != "C" || rateC != 0 || taxC != 0 {
		t.Fatalf("TER C 6.5jt = (%d, %s, %.2f), want (0, C, 0)", taxC, catC, rateC)
	}

	// GROSS_UP: Tunjangan pajak harus sama persis dengan PPh 21 yang dipotong agar THP utuh
	gu := domain.ComputePPh21("TK/0", domain.TaxMethodGrossUp, 10_000_000, 0, false, domain.PriorYearTaxSummary{})
	if gu.TaxAllowance <= 0 || gu.TaxAllowance != gu.TaxAmount {
		t.Fatalf("GROSS_UP harus konvergen TaxAllowance == TaxAmount: %+v", gu)
	}

	// NET: tidak ada tunjangan pajak di earning, beban pajak ditanggung perusahaan
	netRes := domain.ComputePPh21("TK/0", domain.TaxMethodNet, 10_000_000, 0, false, domain.PriorYearTaxSummary{})
	if netRes.TaxAllowance != 0 || netRes.TaxAmount != 200_000 {
		t.Fatalf("NET 10jt salah: %+v", netRes)
	}

	// Rekonsiliasi Desember Pasal 17: 11 bulan @ 10jt + Des 10jt = 120jt; BJ 5% = 6jt; JHT+JP 3.6jt; PTKP TK/0 54jt
	// Netto = 120jt - 6jt - 3.6jt = 110.4jt; PKP = 56.4jt (< 60jt -> 5% = 2.820.000)
	// Sudah dipotong Jan-Nov = 11 * 200.000 = 2.200.000 -> Des = 620.000
	decRes := domain.ComputePPh21("TK/0", domain.TaxMethodGross, 10_000_000, 300_000, true, domain.PriorYearTaxSummary{
		LockedMonths:    11,
		TotalTaxable:    110_000_000,
		TotalPensionEmp: 3_300_000,
		TotalPPh21Paid:  2_200_000,
	})
	if decRes.TaxAmount != 620_000 {
		t.Fatalf("Rekonsiliasi Des Pasal 17 = %d, want 620000 (note=%s)", decRes.TaxAmount, decRes.Note)
	}
}

func TestCalculateEmployeePayrollFullEngine(t *testing.T) {
	capKes := 12_000_000.0
	capJP := 10_547_400.0
	basicID, posID, mealID, otID, unpaidID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	master := []domain.PayrollComponent{
		{ID: basicID, Code: "BASIC_SALARY", Name: "Gaji Pokok", Category: domain.CatEarning, CalculationType: domain.CalcFixed, IsFixedWage: true, IsTaxable: true, IsActive: true, SortOrder: 10},
		{ID: posID, Code: "ALLOW_POSITION", Name: "Tunjangan Jabatan", Category: domain.CatEarning, CalculationType: domain.CalcFixed, IsFixedWage: true, IsTaxable: true, IsActive: true, SortOrder: 20},
		{ID: mealID, Code: "ALLOW_MEAL", Name: "Tunjangan Makan", Category: domain.CatEarning, CalculationType: domain.CalcAttendanceBased, IsTaxable: true, IsActive: true, SortOrder: 30},
		{ID: otID, Code: "OVERTIME_PP35", Name: "Lembur PP 35", Category: domain.CatEarning, CalculationType: domain.CalcOvertimePP35, IsTaxable: true, IsActive: true, SortOrder: 50},
		{ID: unpaidID, Code: "UNPAID_LEAVE_DED", Name: "Potongan Unpaid", Category: domain.CatDeduction, CalculationType: domain.CalcProrata, IsTaxable: true, IsActive: true, SortOrder: 110},
		{ID: uuid.New(), Code: "BPJS_KES_EMP", Name: "BPJS Kes Kary", Category: domain.CatDeduction, CalculationType: domain.CalcStatutoryBPJS, DefaultValue: 1.0, CapAmount: &capKes, IsActive: true, SortOrder: 120},
		{ID: uuid.New(), Code: "BPJS_JP_EMP", Name: "BPJS JP Kary", Category: domain.CatDeduction, CalculationType: domain.CalcStatutoryBPJS, DefaultValue: 1.0, CapAmount: &capJP, IsActive: true, SortOrder: 140},
		{ID: uuid.New(), Code: "BPJS_KES_COMP", Name: "BPJS Kes Pers", Category: domain.CatCompanyContribution, CalculationType: domain.CalcStatutoryBPJS, IsTaxable: true, DefaultValue: 4.0, CapAmount: &capKes, IsActive: true, SortOrder: 210},
		{ID: uuid.New(), Code: "PPH21", Name: "PPh 21", Category: domain.CatDeduction, CalculationType: domain.CalcStatutoryPPh21, IsActive: true, SortOrder: 150},
	}

	// Upah tetap = 15.000.000 (> cap BPJS Kes 12jt & > cap JP 10.547.400)
	out := domain.CalculateEmployeePayroll(domain.EmployeeCalcInput{
		Snapshot: domain.EmployeeSnapshot{
			EmployeeID: uuid.New(), EmployeeCode: "EMP00001", FullName: "Budi",
			JoinDate: "2024-01-01", PTKPStatus: "K/1", TaxMethod: domain.TaxMethodGross,
		},
		SalaryItems: []domain.ActiveSalaryComponent{
			{ComponentID: basicID, ComponentCode: "BASIC_SALARY", AmountOrRate: 12_000_000},
			{ComponentID: posID, ComponentCode: "ALLOW_POSITION", AmountOrRate: 3_000_000},
			{ComponentID: mealID, ComponentCode: "ALLOW_MEAL", AmountOrRate: 50_000},
		},
		MasterComponents: master,
		Adjustments: []domain.PayrollAdjustment{
			{AdjustmentType: domain.AdjAddition, IsTaxable: true, Amount: 500_000, Reason: "Rapel bulan lalu"},
		},
		AttendanceStart: time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC),
		AttendanceEnd:   time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC),
		PeriodCode:      "2026-06",
		WorkDays:        []int16{1, 2, 3, 4, 5},
		Holidays:        map[string]bool{"2026-06-01": true},
		PresentDays:     20,
		UnpaidLeaveDays: 1,
		OvertimeHours:   3.5,
	})

	byCode := map[string]int64{}
	for _, it := range out.Items {
		byCode[it.ComponentCode] = it.Amount
	}
	if byCode["BPJS_KES_EMP"] != 120_000 {
		t.Fatalf("BPJS Kes Kary harus kena cap 12jt -> 120000, dapat %d", byCode["BPJS_KES_EMP"])
	}
	if byCode["BPJS_JP_EMP"] != 105_474 {
		t.Fatalf("BPJS JP Kary harus kena cap 10.547.400 -> 105474, dapat %d", byCode["BPJS_JP_EMP"])
	}
	if byCode["BPJS_KES_COMP"] != 480_000 {
		t.Fatalf("BPJS Kes Pers 4%% cap 12jt = 480000, dapat %d", byCode["BPJS_KES_COMP"])
	}
	if byCode["ALLOW_MEAL"] != 1_000_000 {
		t.Fatalf("Tunjangan makan 20x50rb = 1000000, dapat %d", byCode["ALLOW_MEAL"])
	}
	if wantOT := domain.OvertimePP35Rupiah(15_000_000, 3.5); byCode["OVERTIME_PP35"] != wantOT {
		t.Fatalf("Lembur PP 35 = %d, want %d", byCode["OVERTIME_PP35"], wantOT)
	}
	if out.GrossEarnings-out.TotalDeductions != out.NetTakeHomePay {
		t.Fatalf("Gross - Deductions != Net: %d - %d != %d", out.GrossEarnings, out.TotalDeductions, out.NetTakeHomePay)
	}
	if out.PPh21Amount <= 0 {
		t.Fatalf("PPh 21 harus > 0 untuk penghasilan > 16jt")
	}
}

// --- Minimal fake repo untuk verifikasi SoD & State Machine di service layer ---

type fakeRepo struct {
	period  *domain.PayrollPeriod
	records []domain.PayrollRecord
	slips   map[uuid.UUID]*domain.Payslip
	audits  []audit.Entry
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(domain.Repository) error) error { return fn(f) }
func (f *fakeRepo) WithAdvisoryLock(ctx context.Context, _ int64, fn func(context.Context) error) (bool, error) {
	return true, fn(ctx)
}
func (f *fakeRepo) LogAudit(_ context.Context, e audit.Entry) error {
	f.audits = append(f.audits, e)
	return nil
}
func (f *fakeRepo) ListComponents(context.Context, bool) ([]domain.PayrollComponent, error) { return nil, nil }
func (f *fakeRepo) GetComponentByID(context.Context, uuid.UUID) (*domain.PayrollComponent, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) CreateComponent(context.Context, domain.ComponentInput) (*domain.PayrollComponent, error) {
	return nil, nil
}
func (f *fakeRepo) UpdateComponent(context.Context, uuid.UUID, domain.ComponentInput) (*domain.PayrollComponent, error) {
	return nil, nil
}
func (f *fakeRepo) ListSalarySummaries(context.Context, string, *uuid.UUID) ([]domain.SalaryStructureSummary, error) {
	return nil, nil
}
func (f *fakeRepo) GetEmployeeStructure(context.Context, uuid.UUID) (*domain.EmployeeStructureResponse, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) ReplaceEmployeeStructure(context.Context, uuid.UUID, uuid.UUID, domain.UpdateSalaryStructureInput) error {
	return nil
}
func (f *fakeRepo) ListPeriods(context.Context, int) ([]domain.PayrollPeriod, error) { return nil, nil }
func (f *fakeRepo) GetPeriodByID(_ context.Context, id uuid.UUID) (*domain.PayrollPeriod, error) {
	if f.period != nil && f.period.ID == id {
		cp := *f.period
		return &cp, nil
	}
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) GetPeriodByIDForUpdate(ctx context.Context, id uuid.UUID) (*domain.PayrollPeriod, error) {
	return f.GetPeriodByID(ctx, id)
}
func (f *fakeRepo) GetPreviousPeriod(context.Context, string) (*domain.PayrollPeriod, error) { return nil, nil }
func (f *fakeRepo) CreatePeriod(context.Context, uuid.UUID, domain.CreatePeriodInput) (*domain.PayrollPeriod, error) {
	return nil, nil
}
func (f *fakeRepo) SetPeriodCalculating(context.Context, uuid.UUID) error             { return nil }
func (f *fakeRepo) SetPeriodCalculationFailed(context.Context, uuid.UUID, string) error { return nil }
func (f *fakeRepo) FinalizePeriodCalculation(context.Context, uuid.UUID, []domain.PayrollRecord) (*domain.PayrollPeriod, error) {
	return f.period, nil
}
func (f *fakeRepo) UpdatePeriodVerified(_ context.Context, _ uuid.UUID, verifier uuid.UUID, _ string) (*domain.PayrollPeriod, error) {
	f.period.Status = domain.PeriodVerified
	f.period.VerifiedBy = &verifier
	cp := *f.period
	return &cp, nil
}
func (f *fakeRepo) UpdatePeriodApproved(_ context.Context, _ uuid.UUID, approver uuid.UUID, _ string) (*domain.PayrollPeriod, error) {
	f.period.Status = domain.PeriodApproved
	f.period.ApprovedBy = &approver
	cp := *f.period
	return &cp, nil
}
func (f *fakeRepo) UpdatePeriodRejectedToCalculated(_ context.Context, _ uuid.UUID, notes string) (*domain.PayrollPeriod, error) {
	f.period.Status = domain.PeriodCalculated
	f.period.VerifiedBy = nil
	f.period.Notes = notes
	cp := *f.period
	return &cp, nil
}
func (f *fakeRepo) LockPeriodAndInsertPayslips(_ context.Context, _ uuid.UUID, locker uuid.UUID, slips []domain.Payslip, _ []uuid.UUID) (*domain.PayrollPeriod, error) {
	f.period.Status = domain.PeriodLocked
	f.period.LockedBy = &locker
	for _, sl := range slips {
		cp := sl
		f.slips[cp.ID] = &cp
	}
	cp := *f.period
	return &cp, nil
}
func (f *fakeRepo) GetDefaultWorkDays(context.Context) ([]int16, error)                  { return []int16{1, 2, 3, 4, 5}, nil }
func (f *fakeRepo) ListHolidayDatesBetween(context.Context, string, string) (map[string]bool, error) { return nil, nil }
func (f *fakeRepo) ListEligibleEmployeesForPeriod(context.Context, string, string) ([]domain.EmployeeSnapshot, error) {
	return nil, nil
}
func (f *fakeRepo) ListActiveSalaryComponentsAsOf(context.Context, string) (map[uuid.UUID][]domain.ActiveSalaryComponent, error) {
	return nil, nil
}
func (f *fakeRepo) AggregatePeriodMetrics(context.Context, string, string, int) (map[uuid.UUID]domain.EmployeePeriodMetrics, error) {
	return nil, nil
}
func (f *fakeRepo) ListPriorYearTaxSummaries(context.Context, int, string) (map[uuid.UUID]domain.PriorYearTaxSummary, error) {
	return nil, nil
}
func (f *fakeRepo) ListPendingAdjustmentsForPeriod(context.Context, uuid.UUID) (map[uuid.UUID][]domain.PayrollAdjustment, []uuid.UUID, error) {
	return nil, nil, nil
}
func (f *fakeRepo) ListRecords(context.Context, uuid.UUID, domain.RecordFilter, httpx.PageRequest) ([]domain.PayrollRecord, int, error) {
	return f.records, len(f.records), nil
}
func (f *fakeRepo) ListAllRecordsWithItems(context.Context, uuid.UUID) ([]domain.PayrollRecord, error) {
	return f.records, nil
}
func (f *fakeRepo) GetRecordDetail(context.Context, uuid.UUID, uuid.UUID) (*domain.PayrollRecord, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeRepo) ListBankTransferRows(context.Context, uuid.UUID) ([]domain.BankTransferRow, error) {
	return nil, nil
}
func (f *fakeRepo) ListPayslips(context.Context, rbac.ResolvedScope, domain.PayslipFilter) ([]domain.Payslip, error) {
	return nil, nil
}
func (f *fakeRepo) GetPayslipByID(_ context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.Payslip, error) {
	sl, ok := f.slips[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if scope.Type != rbac.ScopeAll && (scope.EmployeeID == nil || *scope.EmployeeID != sl.EmployeeID) {
		return nil, domain.ErrForbidden
	}
	return sl, nil
}
func (f *fakeRepo) ListAdjustments(context.Context, *uuid.UUID, string) ([]domain.PayrollAdjustment, error) {
	return nil, nil
}
func (f *fakeRepo) CreateAdjustment(context.Context, uuid.UUID, domain.AdjustmentInput) (*domain.PayrollAdjustment, error) {
	return nil, nil
}
func (f *fakeRepo) CancelAdjustment(context.Context, uuid.UUID) (*domain.PayrollAdjustment, error) {
	return nil, nil
}

func TestPeriodWorkflowSegregationOfDutiesAndIDOR(t *testing.T) {
	pID := uuid.New()
	empID := uuid.New()
	otherEmpID := uuid.New()
	finUID := uuid.New()
	dirUID := uuid.New()

	repo := &fakeRepo{
		period: &domain.PayrollPeriod{
			ID: pID, PeriodCode: "2026-11", Name: "November 2026",
			AttendanceStartDate: "2026-10-21", AttendanceEndDate: "2026-11-20", PaymentDate: "2026-11-25",
			Status: domain.PeriodCalculated, TotalEmployees: 1, TotalGross: 10_000_000, TotalNet: 9_500_000,
		},
		records: []domain.PayrollRecord{
			{
				ID: uuid.New(), PayrollPeriodID: pID, EmployeeID: empID,
				EmployeeSnapshot: domain.EmployeeSnapshot{EmployeeID: empID, EmployeeCode: "EMP00001", FullName: "Budi", PTKPStatus: "TK/0", TaxMethod: "GROSS"},
				GrossEarnings: 10_000_000, TotalDeductions: 500_000, NetTakeHomePay: 9_500_000, TaxMethod: "GROSS",
			},
		},
		slips: map[uuid.UUID]*domain.Payslip{},
	}
	svc := service.New(repo, nil, nil, nil, "", func() time.Time { return time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC) })
	defer svc.Close()

	finP := &rbac.Principal{UserID: finUID, RoleCode: "FINANCE"}
	dirP := &rbac.Principal{UserID: dirUID, RoleCode: "DIRECTOR"}

	// 1. Finance memverifikasi periode
	if _, err := svc.VerifyPeriod(context.Background(), finP, pID, "Data sudah cocok"); err != nil {
		t.Fatalf("VerifyPeriod: %v", err)
	}
	// 2. Segregation of Duties: user yang sama tidak boleh menyetujui!
	_, err := svc.ApprovePeriod(context.Background(), finP, pID, domain.PeriodDecisionInput{Decision: "APPROVED"})
	var apiErr *httpx.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Fatalf("SoD harus tolak verifikator menyetujui sendiri (403), dapat %v", err)
	}
	// 3. Director mengembalikan revisi -> kembali ke CALCULATED
	if _, err := svc.ApprovePeriod(context.Background(), dirP, pID, domain.PeriodDecisionInput{Decision: "REJECTED", Notes: "Periksa lembur Budi"}); err != nil {
		t.Fatalf("Reject period: %v", err)
	}
	if repo.period.Status != domain.PeriodCalculated {
		t.Fatalf("status setelah reject harus CALCULATED, dapat %s", repo.period.Status)
	}
	// 4. Verifikasi ulang -> Director setujui -> Lock permanen
	if _, err := svc.VerifyPeriod(context.Background(), finP, pID, "Revisi selesai"); err != nil {
		t.Fatalf("re-verify: %v", err)
	}
	if _, err := svc.ApprovePeriod(context.Background(), dirP, pID, domain.PeriodDecisionInput{Decision: "APPROVED"}); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := svc.LockPeriod(context.Background(), finP, pID); err != nil {
		t.Fatalf("lock: %v", err)
	}
	if len(repo.slips) != 1 {
		t.Fatalf("harus menerbitkan 1 slip gaji, dapat %d", len(repo.slips))
	}
	// 5. Hitung ulang periode LOCKED wajib ditolak 409 PERIOD_LOCKED
	_, err = svc.StartCalculatePeriod(context.Background(), finUID, pID)
	if !errors.As(err, &apiErr) || apiErr.Status != 409 {
		t.Fatalf("hitung ulang LOCKED harus 409, dapat %v", err)
	}
	// 6. IDOR guard: karyawan lain ditolak 403 saat melihat slip gaji Budi
	var slipID uuid.UUID
	for id := range repo.slips {
		slipID = id
	}
	_, err = svc.GetPayslipDetail(context.Background(), rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &otherEmpID}, slipID)
	if !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Fatalf("IDOR slip gaji harus 403, dapat %v", err)
	}
}
