package pdfdoc_test

import (
	"bytes"
	"testing"
	"time"

	"hris/internal/pdfdoc"
)

func TestTerbilangAndRenderPayslip(t *testing.T) {
	cases := []struct {
		n    int64
		want string
	}{
		{0, "Nol Rupiah"},
		{1000, "Seribu Rupiah"},
		{150000, "Seratus Lima Puluh Ribu Rupiah"},
		{9244104, "Sembilan Juta Dua Ratus Empat Puluh Empat Ribu Seratus Empat Rupiah"},
		{12500000, "Dua Belas Juta Lima Ratus Ribu Rupiah"},
	}
	for _, tc := range cases {
		if got := pdfdoc.TerbilangRupiah(tc.n); got != tc.want {
			t.Errorf("TerbilangRupiah(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
	if got := pdfdoc.FormatIDR(9244104); got != "Rp 9.244.104" {
		t.Fatalf("FormatIDR = %q, want Rp 9.244.104", got)
	}

	data, err := pdfdoc.RenderPayslip(pdfdoc.Payslip{
		PayslipNumber:  "PAY/202612/EMP00001",
		PeriodLabel:    "Desember 2026",
		PeriodCode:     "2026-12",
		CutoffRange:    "21 Nov 2026 - 20 Des 2026",
		PaymentDate:    "25 Des 2026",
		EmployeeName:   "Budi Santoso",
		EmployeeCode:   "EMP00001",
		DepartmentName: "Engineering",
		PositionTitle:  "Backend Engineer",
		EmploymentType: "PERMANENT",
		PTKPStatus:     "K/1",
		TaxMethod:      "GROSS",
		BankMasked:     "BCA **** 4821",
		WorkingDays:    21,
		PresentDays:    20,
		PaidLeaveDays:  1,
		OvertimeHours:  4.5,
		Earnings: []pdfdoc.PayslipItem{
			{Name: "Gaji Pokok", Amount: 8000000},
			{Name: "Tunjangan Jabatan", Amount: 1000000},
			{Name: "Upah Lembur (PP 35/2021)", Amount: 234104},
		},
		Deductions: []pdfdoc.PayslipItem{
			{Name: "BPJS Kesehatan (1%)", Amount: 90000},
			{Name: "PPh 21 (TER)", Amount: 138511},
		},
		CompanyItems: []pdfdoc.PayslipItem{
			{Name: "BPJS Kesehatan (Perusahaan 4%)", Amount: 360000},
		},
		TotalEarnings:   9234104,
		TotalDeductions: 228511,
		NetTakeHomePay:  9005593,
		VerificationRef: "8f3a12bc9c12",
		PrintedAt:       time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("RenderPayslip: %v", err)
	}
	if len(data) < 1000 || !bytes.HasPrefix(data, []byte("%PDF-")) {
		t.Fatalf("PDF slip gaji tidak valid: len=%d", len(data))
	}

	// Uji deterministik SHA-256 & multi-halaman (> 25 item + Terbilang panjang)
	manyEarnings := make([]pdfdoc.PayslipItem, 0, 26)
	for range 26 {
		manyEarnings = append(manyEarnings, pdfdoc.PayslipItem{Name: "Komponen Tunjangan Tambahan", Amount: 1_000_000})
	}
	multiSpec := pdfdoc.Payslip{
		PayslipNumber:   "PAY/202612/EMP00099",
		PeriodLabel:     "Desember 2026",
		PeriodCode:      "2026-12",
		CutoffRange:     "21 Nov 2026 - 20 Des 2026",
		PaymentDate:     "25 Des 2026",
		EmployeeName:    "Siti Rahmawati",
		EmployeeCode:    "EMP00099",
		DepartmentName:  "Engineering",
		PositionTitle:   "Principal Engineer",
		EmploymentType:  "PERMANENT",
		PTKPStatus:      "K/3",
		TaxMethod:       "GROSS_UP",
		BankMasked:      "BCA **** 9911",
		WorkingDays:     21,
		PresentDays:     21,
		Earnings:        manyEarnings,
		Deductions:      []pdfdoc.PayslipItem{{Name: "PPh 21", Amount: 5_000_000}},
		CompanyItems:    []pdfdoc.PayslipItem{{Name: "BPJS Kesehatan (4%)", Amount: 480_000}},
		TotalEarnings:   999_876_543_210,
		TotalDeductions: 5_000_000,
		NetTakeHomePay:  999_871_543_210,
		VerificationRef: "deadbeef1234",
		PrintedAt:       time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC),
	}
	pdf1, err := pdfdoc.RenderPayslip(multiSpec)
	if err != nil {
		t.Fatalf("RenderPayslip multi-page 1: %v", err)
	}
	pdf2, err := pdfdoc.RenderPayslip(multiSpec)
	if err != nil {
		t.Fatalf("RenderPayslip multi-page 2: %v", err)
	}
	if !bytes.Equal(pdf1, pdf2) {
		t.Fatalf("RenderPayslip dengan PrintedAt sama harus 100%% deterministik (byte-for-byte identical)")
	}
}
