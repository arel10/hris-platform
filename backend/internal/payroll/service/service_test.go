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
func (f *fakeRepo) ListSalarySummaries(context.Context, rbac.ResolvedScope, string, *uuid.UUID, bool) ([]domain.SalaryStructureSummary, error) {
	return nil, nil
}
func (f *fakeRepo) GetEmployeeStructure(context.Context, rbac.ResolvedScope, uuid.UUID) (*domain.EmployeeStructureResponse, error) {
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
func (f *fakeRepo) SetPeriodCalculating(context.Context, uuid.UUID, time.Time) error { return nil }
func (f *fakeRepo) RecoverStaleCalculatingPeriods(context.Context, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeRepo) SetPeriodCalculationFailed(context.Context, uuid.UUID, string) error { return nil }
func (f *fakeRepo) FinalizePeriodCalculation(context.Context, uuid.UUID, []domain.PayrollRecord) (*domain.PayrollPeriod, error) {
	return f.period, nil
}
func (f *fakeRepo) ListShortfallEmployeeCodes(context.Context, uuid.UUID) ([]string, error) {
	return nil, nil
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
func (f *fakeRepo) LockPeriodAndInsertPayslips(_ context.Context, _ uuid.UUID, locker uuid.UUID, _ *uuid.UUID, slips []domain.Payslip) (*domain.PayrollPeriod, int, error) {
	f.period.Status = domain.PeriodLocked
	f.period.LockedBy = &locker
	for _, sl := range slips {
		cp := sl
		f.slips[cp.ID] = &cp
	}
	cp := *f.period
	return &cp, 0, nil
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
func (f *fakeRepo) ListPayslips(context.Context, rbac.ResolvedScope, domain.PayslipFilter, httpx.PageRequest) ([]domain.Payslip, int, error) {
	return nil, 0, nil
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
func (f *fakeRepo) ListAdjustments(context.Context, *uuid.UUID, string, httpx.PageRequest) ([]domain.PayrollAdjustment, int, error) {
	return nil, 0, nil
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
	_, err = svc.GetPayslipDetail(context.Background(), otherEmpID, rbac.ResolvedScope{Type: rbac.ScopeSelf, EmployeeID: &otherEmpID}, slipID)
	if !errors.As(err, &apiErr) || apiErr.Status != 403 {
		t.Fatalf("IDOR slip gaji harus 403, dapat %v", err)
	}

	// 7. Anti-Self-Enrichment SoD: Finance tidak boleh mengubah gaji / membuat adjustment untuk dirinya sendiri
	finEmpID := uuid.New()
	finSelfP := &rbac.Principal{UserID: finUID, RoleCode: "FINANCE", EmployeeID: &finEmpID}
	_, err = svc.UpdateEmployeeStructure(context.Background(), finSelfP, finEmpID, domain.UpdateSalaryStructureInput{
		EffectiveStartDate: "2026-12-01",
		Items:              []domain.SalaryComponentItemInput{{ComponentID: uuid.New(), AmountOrRate: 20_000_000}},
	})
	if apiErr, ok := errors.AsType[*httpx.APIError](err); !ok || apiErr.Status != 403 || apiErr.Code != "SELF_APPROVAL_FORBIDDEN" {
		t.Fatalf("anti-self-enrichment UpdateEmployeeStructure harus 403 SELF_APPROVAL_FORBIDDEN, dapat %v", err)
	}
	_, err = svc.CreateAdjustment(context.Background(), finSelfP, domain.AdjustmentInput{
		EmployeeID:     finEmpID,
		AdjustmentType: domain.AdjAddition,
		Amount:         500_000,
		Reason:         "Uji coba rapel diri sendiri",
	})
	if apiErr, ok := errors.AsType[*httpx.APIError](err); !ok || apiErr.Status != 403 || apiErr.Code != "SELF_APPROVAL_FORBIDDEN" {
		t.Fatalf("anti-self-enrichment CreateAdjustment harus 403 SELF_APPROVAL_FORBIDDEN, dapat %v", err)
	}
}

func TestPhase4HardeningTaxAndCalculator(t *testing.T) {
	// 1. Typo lapisan terCatC PP 58/2023: K/3 pada 110.200.000 wajib 25% (bukan 24%!)
	_, catC, rateC := domain.CalculateMonthlyTER("K/3", 110_200_000)
	if catC != "C" || rateC != 25.0 {
		t.Fatalf("TER C 110.2jt = (%s, %.2f%%), want (C, 25.00%%)", catC, rateC)
	}

	// 2. Dukungan PTKP HB/0..HB/3 sesuai PMK 101/2016 & PP 58/2023
	if got := domain.TERCategory("HB/2"); got != "B" {
		t.Fatalf("TERCategory(HB/2) = %s, want B", got)
	}
	if got := domain.PTKPAnnual("HB/2"); got != 63_000_000 {
		t.Fatalf("PTKPAnnual(HB/2) = %d, want 63000000", got)
	}
	if got := domain.TERCategory("HB/3"); got != "B" {
		t.Fatalf("TERCategory(HB/3) = %s, want B", got)
	}
	if got := domain.PTKPAnnual("HB/3"); got != 67_500_000 {
		t.Fatalf("PTKPAnnual(HB/3) = %d, want 67500000", got)
	}

	// 3. Exact analytical GROSS_UP solver pada cliff batas lapisan TER (termasuk 242.640.001 & 938.000.001)
	for _, tc := range []struct {
		ptkp string
		base int64
	}{
		{"TK/0", 10_000_000},
		{"TK/0", 242_640_001},
		{"TK/0", 938_000_001},
		{"K/1", 100_000_000},
		{"K/3", 110_200_000},
	} {
		res := domain.ComputePPh21(tc.ptkp, domain.TaxMethodGrossUp, tc.base, 0, false, domain.PriorYearTaxSummary{})
		checkTax, _, _ := domain.CalculateMonthlyTER(tc.ptkp, tc.base+res.TaxAllowance)
		if res.TaxAllowance != res.TaxAmount || checkTax != res.TaxAmount {
			t.Fatalf("GROSS_UP (%s, %d) tidak eksak: TaxAllowance=%d TaxAmount=%d TER(base+T)=%d",
				tc.ptkp, tc.base, res.TaxAllowance, res.TaxAmount, checkTax)
		}
	}

	// 4. Rekonsiliasi Pasal 17 masa pajak terakhir:
	//    a) Joiner Desember (LockedMonths == 0) wajib pakai Pasal 17 (bruto 20jt -> netto 19.5jt < PTKP 54jt -> PPh = 0, bukan TER 9%)
	decJoin := domain.ComputePPh21("TK/0", domain.TaxMethodGross, 20_000_000, 0, true, domain.PriorYearTaxSummary{})
	if decJoin.TaxAmount != 0 {
		t.Fatalf("Joiner Desember bruto 20jt harus PPh 21 = 0 (Pasal 17), dapat %d (%s)", decJoin.TaxAmount, decJoin.Note)
	}
	//    b) Lebih Bayar (PMK 168/2023 Pasal 21(1)): sudah potong 3jt Jan-Nov, setahun terutang 2.82jt -> refund -180.000
	overpaid := domain.ComputePPh21("TK/0", domain.TaxMethodGross, 10_000_000, 300_000, true, domain.PriorYearTaxSummary{
		LockedMonths:    11,
		TotalTaxable:    110_000_000,
		TotalPensionEmp: 3_300_000,
		TotalPPh21Paid:  3_000_000,
	})
	if overpaid.TaxAmount != -180_000 {
		t.Fatalf("Lebih bayar PPh 21 harus -180000, dapat %d", overpaid.TaxAmount)
	}
	//    c) GROSS_UP masa pajak terakhir (Pasal 17) binary search eksak (terutang 11.46jt - sudah potong 8jt = +3.46jt -> gross-up)
	decGU := domain.ComputePPh21("TK/0", domain.TaxMethodGrossUp, 15_000_000, 300_000, true, domain.PriorYearTaxSummary{
		LockedMonths:    11,
		TotalTaxable:    165_000_000,
		TotalPensionEmp: 3_300_000,
		TotalPPh21Paid:  8_000_000,
	})
	annCheck := domain.CalculatePasal17Annual("TK/0", 165_000_000+15_000_000+decGU.TaxAllowance, 3_600_000, 12) - 8_000_000
	if decGU.TaxAllowance <= 0 || decGU.TaxAllowance != decGU.TaxAmount || annCheck != decGU.TaxAmount {
		t.Fatalf("GROSS_UP Pasal 17 tidak eksak: allow=%d tax=%d check=%d", decGU.TaxAllowance, decGU.TaxAmount, annCheck)
	}

	// 5. PP 35/2021 lantai 75% lembur + non-compounding PERCENTAGE_GROSS + PPH21_REFUND untuk resignee tengah tahun
	basicID, mealID, otID, pg1ID, pg2ID, pphID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	resignDate := "2026-06-15"
	master := []domain.PayrollComponent{
		{ID: basicID, Code: "BASIC_SALARY", Name: "Gaji Pokok", Category: domain.CatEarning, CalculationType: domain.CalcFixed, IsFixedWage: true, IsTaxable: true, IsActive: true, SortOrder: 10},
		{ID: mealID, Code: "ALLOW_MEAL", Name: "Tunjangan Makan", Category: domain.CatEarning, CalculationType: domain.CalcAttendanceBased, IsFixedWage: false, IsTaxable: true, IsActive: true, SortOrder: 30},
		{ID: otID, Code: "OVERTIME_PP35", Name: "Lembur PP 35", Category: domain.CatEarning, CalculationType: domain.CalcOvertimePP35, IsTaxable: true, IsActive: true, SortOrder: 50},
		{ID: pg1ID, Code: "BONUS_PCT_1", Name: "Insentif 1", Category: domain.CatEarning, CalculationType: domain.CalcPercentageGross, IsTaxable: true, IsActive: true, SortOrder: 60},
		{ID: pg2ID, Code: "BONUS_PCT_2", Name: "Insentif 2", Category: domain.CatEarning, CalculationType: domain.CalcPercentageGross, IsTaxable: true, IsActive: true, SortOrder: 61},
		{ID: pphID, Code: "PPH21", Name: "PPh 21", Category: domain.CatDeduction, CalculationType: domain.CalcStatutoryPPh21, IsActive: true, SortOrder: 150},
	}
	// Upah tetap = 5jt, tunjangan makan 20 * 150rb = 3jt -> total 8jt -> 75% = 6jt > 5jt (lantai 75% aktif!)
	out := domain.CalculateEmployeePayroll(domain.EmployeeCalcInput{
		Snapshot: domain.EmployeeSnapshot{
			EmployeeID: uuid.New(), EmployeeCode: "EMP00099", FullName: "Resign Mid-Year",
			JoinDate: "2025-01-01", ResignDate: &resignDate, PTKPStatus: "TK/0", TaxMethod: domain.TaxMethodGross,
		},
		SalaryItems: []domain.ActiveSalaryComponent{
			{ComponentID: basicID, ComponentCode: "BASIC_SALARY", AmountOrRate: 5_000_000},
			{ComponentID: mealID, ComponentCode: "ALLOW_MEAL", AmountOrRate: 150_000},
			{ComponentID: pg1ID, ComponentCode: "BONUS_PCT_1", AmountOrRate: 5.0},
			{ComponentID: pg2ID, ComponentCode: "BONUS_PCT_2", AmountOrRate: 5.0},
		},
		MasterComponents: master,
		AttendanceStart:  time.Date(2026, 5, 21, 0, 0, 0, 0, time.UTC),
		AttendanceEnd:    time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC),
		PeriodCode:       "2026-06",
		WorkDays:         []int16{1, 2, 3, 4, 5},
		PresentDays:      20,
		OvertimeHours:    2.0,
		PriorYearTax: domain.PriorYearTaxSummary{
			LockedMonths:   5,
			TotalTaxable:   40_000_000,
			TotalPPh21Paid: 1_000_000, // Lebih bayar karena total setahun 6 bln < PTKP 54jt
		},
	})
	byCode := map[string]int64{}
	for _, it := range out.Items {
		byCode[it.ComponentCode] = it.Amount
	}
	if wantOT := domain.OvertimePP35Rupiah(6_000_000, 2.0); byCode["OVERTIME_PP35"] != wantOT {
		t.Fatalf("Lembur lantai 75%% PP 35/2021 = %d, want %d", byCode["OVERTIME_PP35"], wantOT)
	}
	if byCode["BONUS_PCT_1"] != byCode["BONUS_PCT_2"] {
		t.Fatalf("PERCENTAGE_GROSS tidak boleh compounding: pct1=%d pct2=%d", byCode["BONUS_PCT_1"], byCode["BONUS_PCT_2"])
	}
	if byCode["PPH21_REFUND"] != 1_000_000 {
		t.Fatalf("Resignee tengah tahun wajib mendapat refund Lebih Bayar PPh 21 = 1000000, dapat %d (pph=%d)", byCode["PPH21_REFUND"], out.PPh21Amount)
	}
	if out.GrossEarnings-out.TotalDeductions != out.NetTakeHomePay {
		t.Fatalf("Keseimbangan akuntansi gagal saat refund PPh 21: %d - %d != %d", out.GrossEarnings, out.TotalDeductions, out.NetTakeHomePay)
	}

	// 6. Guard 0 hari kerja aktif (resign pada hari Sabtu tgl 23 Mei, cut-off 23 Mei - 20 Jun -> 0 hari kerja aktif)
	satResign := "2026-05-23"
	bpjsEmpID := uuid.New()
	bpjsCompID := uuid.New()
	outZero := domain.CalculateEmployeePayroll(domain.EmployeeCalcInput{
		Snapshot: domain.EmployeeSnapshot{
			EmployeeID: uuid.New(), EmployeeCode: "EMP00100", FullName: "Zero Active Workdays",
			JoinDate: "2025-01-01", ResignDate: &satResign, PTKPStatus: "TK/0", TaxMethod: domain.TaxMethodGross,
		},
		SalaryItems: []domain.ActiveSalaryComponent{
			{ComponentID: basicID, ComponentCode: "BASIC_SALARY", AmountOrRate: 10_000_000},
		},
		MasterComponents: []domain.PayrollComponent{
			{ID: basicID, Code: "BASIC_SALARY", Name: "Gaji Pokok", Category: domain.CatEarning, CalculationType: domain.CalcFixed, IsFixedWage: true, IsTaxable: true, IsActive: true, SortOrder: 10},
			{ID: bpjsEmpID, Code: "BPJS_KES_EMP", Name: "BPJS Kes Kary", Category: domain.CatDeduction, CalculationType: domain.CalcStatutoryBPJS, DefaultValue: 1.0, IsActive: true, SortOrder: 120},
			{ID: bpjsCompID, Code: "BPJS_KES_COMP", Name: "BPJS Kes Pers", Category: domain.CatCompanyContribution, CalculationType: domain.CalcStatutoryBPJS, DefaultValue: 4.0, IsTaxable: true, IsActive: true, SortOrder: 210},
		},
		AttendanceStart: time.Date(2026, 5, 23, 0, 0, 0, 0, time.UTC), // Sabtu
		AttendanceEnd:   time.Date(2026, 6, 20, 0, 0, 0, 0, time.UTC),
		PeriodCode:      "2026-06",
		WorkDays:        []int16{1, 2, 3, 4, 5},
	})
	if outZero.TotalDeductions != 0 || outZero.TotalCompanyContributions != 0 {
		t.Fatalf("Karyawan 0 hari kerja aktif tidak boleh kena ghost BPJS: ded=%d comp=%d",
			outZero.TotalDeductions, outZero.TotalCompanyContributions)
	}
}
