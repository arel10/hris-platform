package domain

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EmployeeCalcInput mengumpulkan seluruh data teragregasi 1 karyawan untuk 1 periode payroll
// agar mesin kalkulasi 100% deterministik, murni (tanpa I/O DB), dan mudah di-unit-test.
type EmployeeCalcInput struct {
	Snapshot         EmployeeSnapshot
	SalaryItems      []ActiveSalaryComponent
	MasterComponents []PayrollComponent
	Adjustments      []PayrollAdjustment
	AttendanceStart  time.Time
	AttendanceEnd    time.Time
	PeriodCode       string // YYYY-MM
	WorkDays         []int16
	Holidays         map[string]bool
	PresentDays      int
	PaidLeaveDays    float64
	UnpaidLeaveDays  float64
	AbsentDays       int
	LateMinutes      int
	OvertimeHours    float64
	PriorYearTax     PriorYearTaxSummary
}

type EmployeeCalcOutput struct {
	WorkingDays               int
	PresentDays               int
	PaidLeaveDays             float64
	UnpaidLeaveDays           float64
	AbsentDays                int
	LateMinutes               int
	OvertimeMultiplierHours   float64
	ProrataFactor             float64
	GrossEarnings             int64
	TaxableGross              int64
	TotalDeductions           int64
	TotalCompanyContributions int64
	PPh21Amount               int64
	TaxAllowance              int64
	TaxMethod                 string
	NetTakeHomePay            int64
	Items                     []PayrollRecordItem
}

// CalculateEmployeePayroll menjalankan kalkulasi payroll 1 karyawan menggunakan aritmetika rasional eksak.
func CalculateEmployeePayroll(in EmployeeCalcInput) EmployeeCalcOutput {
	workDays := in.WorkDays
	if len(workDays) == 0 {
		workDays = []int16{1, 2, 3, 4, 5}
	}

	totalPeriodWorkDays := countWorkDaysRange(in.AttendanceStart, in.AttendanceEnd, workDays, in.Holidays)
	if totalPeriodWorkDays <= 0 {
		totalPeriodWorkDays = 1
	}

	// Hitung rentang aktif karyawan di dalam periode cut-off untuk prorata otomatis karyawan baru / resign.
	effStart := in.AttendanceStart
	if jd, err := time.Parse("2006-01-02", in.Snapshot.JoinDate); err == nil && jd.After(effStart) {
		effStart = jd
	}
	effEnd := in.AttendanceEnd
	resignedInPeriod := false
	if in.Snapshot.ResignDate != nil && *in.Snapshot.ResignDate != "" {
		if rd, err := time.Parse("2006-01-02", *in.Snapshot.ResignDate); err == nil {
			if !rd.Before(in.AttendanceStart) && !rd.After(in.AttendanceEnd) {
				resignedInPeriod = true
			}
			if rd.Before(effEnd) {
				effEnd = rd
			}
		}
	}
	activeWorkDays := max(countWorkDaysRange(effStart, effEnd, workDays, in.Holidays), 0)
	isProrated := effStart.After(in.AttendanceStart) || effEnd.Before(in.AttendanceEnd)
	prorataFactor := 1.0
	if isProrated && totalPeriodWorkDays > 0 {
		prorataFactor = math.Round((float64(activeWorkDays)/float64(totalPeriodWorkDays))*10000) / 10000
	}

	salByCode := make(map[string]ActiveSalaryComponent, len(in.SalaryItems))
	for _, sc := range in.SalaryItems {
		salByCode[sc.ComponentCode] = sc
	}

	// Urutkan komponen master berdasarkan sort_order.
	comps := make([]PayrollComponent, len(in.MasterComponents))
	copy(comps, in.MasterComponents)
	sort.SliceStable(comps, func(i, j int) bool {
		if comps[i].SortOrder != comps[j].SortOrder {
			return comps[i].SortOrder < comps[j].SortOrder
		}
		return comps[i].Code < comps[j].Code
	})

	items := make([]PayrollRecordItem, 0, 16)
	var basicSalary int64
	var fullFixedWage int64        // Upah tetap utuh (dasar lembur 1/173, BPJS, & potongan unpaid)
	var regularNonFixedAllow int64 // Tunjangan rutin tidak tetap untuk uji lantai 75% PP 35/2021 Pasal 32(2)
	var grossEarnings int64
	var taxableGross int64
	var totalDeductions int64
	var totalCompanyContrib int64
	var employeePensionDed int64 // JHT + JP karyawan untuk rekonsiliasi Pasal 17 masa pajak terakhir

	// 1. Evaluasi seluruh komponen EARNING utama (FIXED, ATTENDANCE_BASED) dan hitung dasar upah tetap.
	for _, c := range comps {
		if !c.IsActive || c.Category != CatEarning {
			continue
		}
		sc, hasAssigned := salByCode[c.Code]
		switch c.CalculationType {
		case CalcFixed:
			if !hasAssigned || sc.AmountOrRate <= 0 {
				continue
			}
			fullAmt := int64(math.Round(sc.AmountOrRate))
			if c.IsFixedWage {
				fullFixedWage += fullAmt
			} else if c.IsTaxable {
				regularNonFixedAllow += fullAmt
			}
			if c.Code == "BASIC_SALARY" {
				basicSalary = fullAmt
			}
			amt := fullAmt
			note := "Nominal tetap bulanan"
			if isProrated {
				amt = MulRatio(fullAmt, int64(activeWorkDays), int64(totalPeriodWorkDays))
				note = fmt.Sprintf("Prorata %d/%d hari kerja aktif", activeWorkDays, totalPeriodWorkDays)
			}
			if amt <= 0 {
				continue
			}
			id := c.ID
			items = append(items, PayrollRecordItem{
				ComponentID:   &id,
				ComponentCode: c.Code,
				ComponentName: c.Name,
				Category:      CatEarning,
				Amount:        amt,
				FormulaNote:   note,
				SortOrder:     c.SortOrder,
			})
			grossEarnings += amt
			if c.IsTaxable {
				taxableGross += amt
			}

		case CalcAttendanceBased:
			rate := c.DefaultValue
			if hasAssigned {
				rate = sc.AmountOrRate
			}
			if rate <= 0 || in.PresentDays <= 0 || activeWorkDays <= 0 {
				continue
			}
			rateRp := int64(math.Round(rate))
			amt := rateRp * int64(in.PresentDays)
			if !c.IsFixedWage && c.IsTaxable {
				regularNonFixedAllow += amt
			}
			id := c.ID
			items = append(items, PayrollRecordItem{
				ComponentID:   &id,
				ComponentCode: c.Code,
				ComponentName: c.Name,
				Category:      CatEarning,
				Amount:        amt,
				FormulaNote:   fmt.Sprintf("%d hari hadir x Rp %d", in.PresentDays, rateRp),
				SortOrder:     c.SortOrder,
			})
			grossEarnings += amt
			if c.IsTaxable {
				taxableGross += amt
			}
		}
	}

	// 2a. Evaluasi EARNING lembur PP 35/2021 (termasuk lantai 75% Pasal 32(2)) & persentase Gaji Pokok.
	for _, c := range comps {
		if !c.IsActive || c.Category != CatEarning {
			continue
		}
		sc, hasAssigned := salByCode[c.Code]
		switch c.CalculationType {
		case CalcOvertimePP35:
			if in.OvertimeHours <= 0 || fullFixedWage <= 0 {
				continue
			}
			overtimeBase := fullFixedWage
			otBaseNote := ""
			if regularNonFixedAllow > 0 {
				floor75 := MulPercent(fullFixedWage+regularNonFixedAllow, 75.0)
				if floor75 > overtimeBase {
					overtimeBase = floor75
					otBaseNote = " [lantai 75% PP 35/2021]"
				}
			}
			amt := OvertimePP35Rupiah(overtimeBase, in.OvertimeHours)
			if amt <= 0 {
				continue
			}
			id := c.ID
			items = append(items, PayrollRecordItem{
				ComponentID:   &id,
				ComponentCode: c.Code,
				ComponentName: c.Name,
				Category:      CatEarning,
				Amount:        amt,
				FormulaNote:   fmt.Sprintf("(Rp %d / 173) x %.2f jam pengali PP 35/2021%s", overtimeBase, in.OvertimeHours, otBaseNote),
				SortOrder:     c.SortOrder,
			})
			grossEarnings += amt
			if c.IsTaxable {
				taxableGross += amt
			}

		case CalcPercentageBase:
			if !hasAssigned || sc.AmountOrRate <= 0 || basicSalary <= 0 || activeWorkDays <= 0 {
				continue
			}
			amt := MulPercent(basicSalary, sc.AmountOrRate)
			if amt <= 0 {
				continue
			}
			id := c.ID
			items = append(items, PayrollRecordItem{
				ComponentID:   &id,
				ComponentCode: c.Code,
				ComponentName: c.Name,
				Category:      CatEarning,
				Amount:        amt,
				FormulaNote:   fmt.Sprintf("%.2f%% x Gaji Pokok", sc.AmountOrRate),
				SortOrder:     c.SortOrder,
			})
			grossEarnings += amt
			if c.IsTaxable {
				taxableGross += amt
			}
		}
	}

	// 2b. Evaluasi EARNING berbasis PERCENTAGE_GROSS secara terpisah atas snapshot bruto sebelum pass ini (anti-compounding).
	baseGrossForPct := grossEarnings
	for _, c := range comps {
		if !c.IsActive || c.Category != CatEarning || c.CalculationType != CalcPercentageGross {
			continue
		}
		sc, hasAssigned := salByCode[c.Code]
		if !hasAssigned || sc.AmountOrRate <= 0 || baseGrossForPct <= 0 || activeWorkDays <= 0 {
			continue
		}
		amt := MulPercent(baseGrossForPct, sc.AmountOrRate)
		if amt <= 0 {
			continue
		}
		id := c.ID
		items = append(items, PayrollRecordItem{
			ComponentID:   &id,
			ComponentCode: c.Code,
			ComponentName: c.Name,
			Category:      CatEarning,
			Amount:        amt,
			FormulaNote:   fmt.Sprintf("%.2f%% x Pendapatan Bruto", sc.AmountOrRate),
			SortOrder:     c.SortOrder,
		})
		grossEarnings += amt
		if c.IsTaxable {
			taxableGross += amt
		}
	}

	// 3. Adjustment / Rapel (ADDITION & DEDUCTION) yang menargetkan periode ini — tautkan adjustment_id eksak!
	for i, adj := range in.Adjustments {
		amt := adj.Amount
		if amt <= 0 {
			continue
		}
		adjID := adj.ID
		var adjIDPtr *uuid.UUID
		if adjID != uuid.Nil {
			adjIDPtr = &adjID
		}
		if adj.AdjustmentType == AdjAddition {
			items = append(items, PayrollRecordItem{
				AdjustmentID:  adjIDPtr,
				ComponentCode: fmt.Sprintf("ADJ_ADD_%d", i+1),
				ComponentName: "Rapel / Penambahan: " + adj.Reason,
				Category:      CatAdjustment,
				Amount:        amt,
				FormulaNote:   "Penyesuaian payroll (+)",
				SortOrder:     90 + i,
			})
			grossEarnings += amt
			if adj.IsTaxable {
				taxableGross += amt
			}
		} else {
			items = append(items, PayrollRecordItem{
				AdjustmentID:  adjIDPtr,
				ComponentCode: fmt.Sprintf("ADJ_DED_%d", i+1),
				ComponentName: "Koreksi / Potongan: " + adj.Reason,
				Category:      CatAdjustment,
				Amount:        -amt,
				FormulaNote:   "Penyesuaian payroll (-)",
				SortOrder:     190 + i,
			})
			totalDeductions += amt
			if adj.IsTaxable {
				taxableGross -= amt
			}
		}
	}

	// 4. Evaluasi seluruh komponen DEDUCTION non-PPh21 dan COMPANY_CONTRIBUTION (BPJS & potongan custom).
	bpjsBase := fullFixedWage
	if bpjsBase <= 0 {
		bpjsBase = basicSalary
	}
	for _, c := range comps {
		if !c.IsActive || c.Category == CatEarning || c.CalculationType == CalcStatutoryPPh21 {
			continue
		}
		sc, hasAssigned := salByCode[c.Code]
		var amt int64
		var note string

		switch c.CalculationType {
		case CalcProrata:
			// Potongan Unpaid Leave + Alpa (hanya jika ada hari kerja aktif, dibatasi maksimal activeWorkDays).
			if activeWorkDays <= 0 || fullFixedWage <= 0 {
				continue
			}
			unpaidTotal := min(in.UnpaidLeaveDays+float64(in.AbsentDays), float64(activeWorkDays))
			if unpaidTotal <= 0 {
				continue
			}
			amt = ProrataDeduction(fullFixedWage, unpaidTotal, totalPeriodWorkDays)
			note = fmt.Sprintf("%.2g/%d hari kerja (Unpaid %.2g + Alpa %d)", unpaidTotal, totalPeriodWorkDays, in.UnpaidLeaveDays, in.AbsentDays)

		case CalcStatutoryBPJS:
			if activeWorkDays <= 0 || bpjsBase <= 0 {
				continue
			}
			rate := c.DefaultValue
			if hasAssigned {
				rate = sc.AmountOrRate
			}
			if rate <= 0 {
				continue
			}
			cappedBase := bpjsBase
			capInfo := ""
			if c.CapAmount != nil && *c.CapAmount > 0 {
				capRp := int64(math.Round(*c.CapAmount))
				if cappedBase > capRp {
					cappedBase = capRp
					capInfo = fmt.Sprintf(" (cap Rp %d)", capRp)
				}
			}
			amt = MulPercent(cappedBase, rate)
			note = fmt.Sprintf("%.2f%% x Rp %d%s", rate, cappedBase, capInfo)

		case CalcFixed:
			if activeWorkDays <= 0 || !hasAssigned || sc.AmountOrRate <= 0 {
				continue
			}
			amt = int64(math.Round(sc.AmountOrRate))
			note = "Potongan/iuran tetap bulanan"

		case CalcPercentageBase:
			if activeWorkDays <= 0 {
				continue
			}
			rate := c.DefaultValue
			if hasAssigned {
				rate = sc.AmountOrRate
			}
			if rate <= 0 || basicSalary <= 0 {
				continue
			}
			amt = MulPercent(basicSalary, rate)
			note = fmt.Sprintf("%.2f%% x Gaji Pokok", rate)

		case CalcPercentageGross:
			rate := c.DefaultValue
			if hasAssigned {
				rate = sc.AmountOrRate
			}
			if rate <= 0 || grossEarnings <= 0 {
				continue
			}
			amt = MulPercent(grossEarnings, rate)
			note = fmt.Sprintf("%.2f%% x Pendapatan Bruto", rate)
		}

		if amt <= 0 {
			continue
		}
		id := c.ID
		items = append(items, PayrollRecordItem{
			ComponentID:   &id,
			ComponentCode: c.Code,
			ComponentName: c.Name,
			Category:      c.Category,
			Amount:        amt,
			FormulaNote:   note,
			SortOrder:     c.SortOrder,
		})
		switch c.Category {
		case CatDeduction:
			totalDeductions += amt
			if c.IsTaxable {
				taxableGross -= amt
			}
			if c.Code == "BPJS_JHT_EMP" || c.Code == "BPJS_JP_EMP" {
				employeePensionDed += amt
			}
		case CatCompanyContribution:
			totalCompanyContrib += amt
			// Sesuai PMK 168/2023: BPJS Kesehatan Perusahaan, JKK, & JKM menambah bruto kena pajak PPh 21.
			if c.IsTaxable {
				taxableGross += amt
			}
		}
	}

	// Clamp bruto kena pajak agar tidak negatif akibat potongan/koreksi besar.
	taxableGross = max(taxableGross, 0)

	// 5. Evaluasi PPh 21 (TER PP 58/2023 / Rekonsiliasi Pasal 17 Masa Pajak Terakhir) jika komponen PPH21 aktif.
	taxMethod := strings.ToUpper(strings.TrimSpace(in.Snapshot.TaxMethod))
	if taxMethod == "" {
		taxMethod = TaxMethodGross
	}
	var pph21Comp *PayrollComponent
	for i := range comps {
		if comps[i].IsActive && comps[i].CalculationType == CalcStatutoryPPh21 {
			pph21Comp = &comps[i]
			break
		}
	}

	isFinalPeriod := strings.HasSuffix(in.PeriodCode, "-12") || resignedInPeriod
	var pph21Amount, taxAllowance int64
	if pph21Comp != nil && (taxableGross > 0 || (isFinalPeriod && in.PriorYearTax.TotalPPh21Paid > 0)) {
		pphRes := ComputePPh21(in.Snapshot.PTKPStatus, taxMethod, taxableGross, employeePensionDed, isFinalPeriod, in.PriorYearTax)
		pph21Amount = pphRes.TaxAmount
		taxAllowance = pphRes.TaxAllowance

		if taxAllowance > 0 {
			// GROSS_UP: tambahkan Tunjangan Pajak ke EARNING & bruto kena pajak.
			items = append(items, PayrollRecordItem{
				ComponentCode: "TAX_ALLOWANCE",
				ComponentName: "Tunjangan Pajak (PPh 21 Gross-Up)",
				Category:      CatEarning,
				Amount:        taxAllowance,
				FormulaNote:   pphRes.Note,
				SortOrder:     95,
			})
			grossEarnings += taxAllowance
			taxableGross += taxAllowance
		}

		if pph21Amount > 0 {
			id := pph21Comp.ID
			if taxMethod == TaxMethodNet {
				// NET: ditanggung perusahaan, tidak memotong Take Home Pay karyawan.
				items = append(items, PayrollRecordItem{
					ComponentID:   &id,
					ComponentCode: pph21Comp.Code,
					ComponentName: "PPh 21 (Ditanggung Perusahaan)",
					Category:      CatCompanyContribution,
					Amount:        pph21Amount,
					FormulaNote:   pphRes.Note,
					SortOrder:     260,
				})
				totalCompanyContrib += pph21Amount
			} else {
				items = append(items, PayrollRecordItem{
					ComponentID:   &id,
					ComponentCode: pph21Comp.Code,
					ComponentName: pph21Comp.Name,
					Category:      CatDeduction,
					Amount:        pph21Amount,
					FormulaNote:   pphRes.Note,
					SortOrder:     pph21Comp.SortOrder,
				})
				totalDeductions += pph21Amount
			}
		} else if pph21Amount < 0 {
			// PMK 168/2023 Pasal 21(1): Lebih Bayar PPh 21 pada masa pajak terakhir.
			refund := -pph21Amount
			id := pph21Comp.ID
			if taxMethod == TaxMethodGross {
				items = append(items, PayrollRecordItem{
					ComponentID:   &id,
					ComponentCode: "PPH21_REFUND",
					ComponentName: "Pengembalian Lebih Bayar PPh 21",
					Category:      CatEarning,
					Amount:        refund,
					FormulaNote:   pphRes.Note,
					SortOrder:     96,
				})
				grossEarnings += refund
			} else {
				// Untuk NET & GROSS_UP, pajak ditanggung perusahaan sehingga kelebihan potong menjadi kredit perusahaan.
				items = append(items, PayrollRecordItem{
					ComponentID:   &id,
					ComponentCode: "PPH21_REFUND",
					ComponentName: "Koreksi Lebih Bayar PPh 21 (Kredit Perusahaan)",
					Category:      CatCompanyContribution,
					Amount:        pph21Amount,
					FormulaNote:   pphRes.Note,
					SortOrder:     261,
				})
				totalCompanyContrib += pph21Amount
			}
		}
	}

	netTHP := grossEarnings - totalDeductions
	if netTHP < 0 {
		shortfall := -netTHP
		netTHP = 0
		items = append(items, PayrollRecordItem{
			ComponentCode: "SHORTFALL_WARNING",
			ComponentName: "Peringatan: Potongan Melebihi Pendapatan",
			Category:      CatAdjustment,
			Amount:        0,
			FormulaNote:   fmt.Sprintf("Selisih kurang bayar Rp %d (THP dibatasi Rp 0; selesaikan via adjustment sebelum verifikasi)", shortfall),
			SortOrder:     299,
		})
	}

	sort.SliceStable(items, func(i, j int) bool {
		return items[i].SortOrder < items[j].SortOrder
	})

	return EmployeeCalcOutput{
		WorkingDays:               totalPeriodWorkDays,
		PresentDays:               in.PresentDays,
		PaidLeaveDays:             in.PaidLeaveDays,
		UnpaidLeaveDays:           in.UnpaidLeaveDays,
		AbsentDays:                in.AbsentDays,
		LateMinutes:               in.LateMinutes,
		OvertimeMultiplierHours:   in.OvertimeHours,
		ProrataFactor:             prorataFactor,
		GrossEarnings:             grossEarnings,
		TaxableGross:              taxableGross,
		TotalDeductions:           totalDeductions,
		TotalCompanyContributions: totalCompanyContrib,
		PPh21Amount:               pph21Amount,
		TaxAllowance:              taxAllowance,
		TaxMethod:                 taxMethod,
		NetTakeHomePay:            netTHP,
		Items:                     items,
	}
}

func countWorkDaysRange(from, to time.Time, workDays []int16, holidays map[string]bool) int {
	if to.Before(from) {
		return 0
	}
	wdSet := make(map[int16]bool, len(workDays))
	for _, d := range workDays {
		wdSet[d] = true
	}
	count := 0
	for cur := from; !cur.After(to); cur = cur.AddDate(0, 0, 1) {
		iso := int16(cur.Weekday())
		if cur.Weekday() == time.Sunday {
			iso = 7
		}
		if !wdSet[iso] {
			continue
		}
		if holidays[cur.Format("2006-01-02")] {
			continue
		}
		count++
	}
	return count
}
