package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/pdfdoc"
	"hris/internal/rbac"
	"hris/internal/security"
)

const payslipDownloadTTL = 3 * time.Minute

type ExportFile struct {
	Data        []byte
	ContentType string
	FileName    string
}

type PayslipDownload struct {
	PresignedURL string
	ExpiresInSec int
	File         *ExportFile
}

func (s *Service) ListPayslips(ctx context.Context, scope rbac.ResolvedScope, f domain.PayslipFilter, page httpx.PageRequest) ([]domain.Payslip, int, error) {
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	return s.repo.ListPayslips(ctx, scope, f, page)
}

func (s *Service) GetPayslipDetail(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID) (*domain.Payslip, error) {
	p, err := s.repo.GetPayslipByID(ctx, scope, id)
	if err != nil {
		return nil, mapErr(err, "")
	}
	sev := audit.SeverityInfo
	if scope.EmployeeID == nil || *scope.EmployeeID != p.EmployeeID {
		sev = audit.SeverityHigh
	}
	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor, Action: "PAYSLIP_VIEWED",
		EntityType: "PAYSLIP", EntityID: &p.ID,
		Severity: sev,
		NewValues: map[string]any{
			"payslip_number": p.PayslipNumber,
			"period_code":    p.PeriodCode,
			"employee_code":  p.EmployeeCode,
		},
	}); err != nil {
		slog.Error("gagal mencatat audit PAYSLIP_VIEWED", "err", err)
	}
	return p, nil
}

// DownloadPayslip menghasilkan Pre-signed URL 3 menit (jika S3 aktif) atau streaming PDF resmi
// dari snapshot terkunci, disertai audit log PAYSLIP_DOWNLOADED (kepatuhan UU PDP).
func (s *Service) DownloadPayslip(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, forceStream bool) (*PayslipDownload, error) {
	p, err := s.repo.GetPayslipByID(ctx, scope, id)
	if err != nil {
		return nil, mapErr(err, "")
	}
	fileName := fmt.Sprintf("slip-gaji-%s-%s.pdf", p.PeriodCode, p.EmployeeCode)

	sev := audit.SeverityInfo
	if scope.EmployeeID == nil || *scope.EmployeeID != p.EmployeeID {
		sev = audit.SeverityHigh
	}
	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor, Action: "PAYSLIP_DOWNLOADED",
		EntityType: "PAYSLIP", EntityID: &p.ID,
		Severity: sev,
		NewValues: map[string]any{
			"payslip_number": p.PayslipNumber,
			"period_code":    p.PeriodCode,
			"employee_code":  p.EmployeeCode,
		},
	}); err != nil {
		slog.Error("gagal mencatat audit PAYSLIP_DOWNLOADED", "err", err)
	}

	if !forceStream && p.PDFStorageKey != "" {
		if u, err := s.store.PresignGet(ctx, p.PDFStorageKey, fileName, payslipDownloadTTL); err == nil && u != "" {
			return &PayslipDownload{
				PresignedURL: u,
				ExpiresInSec: int(payslipDownloadTTL.Seconds()),
			}, nil
		}
	}

	period, err := s.repo.GetPeriodByID(ctx, p.PayrollPeriodID)
	if err != nil {
		return nil, mapErr(err, "")
	}
	if p.Record == nil {
		return nil, httpx.ErrNotFound
	}
	pdfData, _, err := renderPayslipBytes(*period, *p.Record, p.PayslipNumber, p.PublishedAt)
	if err != nil {
		return nil, err
	}
	return &PayslipDownload{
		File: &ExportFile{
			Data:        pdfData,
			ContentType: "application/pdf",
			FileName:    fileName,
		},
	}, nil
}

// ExportPeriod menghasilkan berkas Transfer Bank (CSV), Ringkasan Payroll (XLSX/PDF), atau Rekap Pajak & BPJS (XLSX).
func (s *Service) ExportPeriod(ctx context.Context, actor, periodID uuid.UUID, exportType, format, bankFormat string) (*ExportFile, error) {
	exportType = strings.ToLower(strings.TrimSpace(exportType))
	if exportType == "" {
		exportType = "summary"
	}
	format = strings.ToLower(strings.TrimSpace(format))
	bankFormat = strings.ToLower(strings.TrimSpace(bankFormat))
	if bankFormat == "" {
		bankFormat = "generic"
	}

	if s.exportSem != nil {
		select {
		case s.exportSem <- struct{}{}:
			defer func() { <-s.exportSem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	period, err := s.repo.GetPeriodByID(ctx, periodID)
	if err != nil {
		return nil, mapErr(err, "")
	}

	switch exportType {
	case "bank":
		if period.Status != domain.PeriodApproved && period.Status != domain.PeriodLocked {
			return nil, httpx.NewError(409, "INVALID_TRANSITION", "Export transfer bank hanya diizinkan pada periode berstatus Disetujui (APPROVED) atau Terkunci (LOCKED)")
		}
		if bankFormat != "generic" && bankFormat != "bca" && bankFormat != "mandiri" {
			return nil, httpx.Validation(httpx.Detail{Field: "bank_format", Issue: "Format bank harus generic, bca, atau mandiri"})
		}
		rows, err := s.repo.ListBankTransferRows(ctx, periodID)
		if err != nil {
			return nil, err
		}
		data, err := s.buildBankCSV(period, rows, bankFormat)
		if err != nil {
			return nil, err
		}
		if err := s.repo.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_BANK_EXPORTED",
			EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
			Severity: audit.SeverityHigh,
			NewValues: map[string]any{
				"period_code": period.PeriodCode,
				"bank_format": bankFormat,
				"rows":        len(rows),
				"total_net":   period.TotalNet,
			},
		}); err != nil {
			slog.Error("gagal mencatat audit PAYROLL_BANK_EXPORTED", "err", err)
			return nil, fmt.Errorf("gagal mencatat audit transfer bank: %w", err)
		}
		return &ExportFile{
			Data:        data,
			ContentType: "text/csv; charset=utf-8",
			FileName:    fmt.Sprintf("transfer-bank-%s-%s.csv", bankFormat, period.PeriodCode),
		}, nil

	case "tax":
		records, err := s.repo.ListAllRecordsWithItems(ctx, periodID)
		if err != nil {
			return nil, err
		}
		data, err := buildTaxBPJSXLSX(records)
		if err != nil {
			return nil, err
		}
		if err := s.repo.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_REPORT_EXPORTED",
			EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
			Severity:  audit.SeverityHigh,
			NewValues: map[string]any{"period_code": period.PeriodCode, "type": "tax", "format": "xlsx", "rows": len(records)},
		}); err != nil {
			slog.Error("gagal mencatat audit PAYROLL_REPORT_EXPORTED (tax)", "err", err)
		}
		return &ExportFile{
			Data:        data,
			ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			FileName:    fmt.Sprintf("rekap-pajak-bpjs-%s.xlsx", period.PeriodCode),
		}, nil

	case "summary":
		if format == "" {
			format = "xlsx"
		}
		if format != "xlsx" && format != "pdf" {
			return nil, httpx.Validation(httpx.Detail{Field: "format", Issue: "Format ekspor harus xlsx atau pdf"})
		}
		records, err := s.repo.ListAllRecordsWithItems(ctx, periodID)
		if err != nil {
			return nil, err
		}
		var file ExportFile
		if format == "pdf" {
			data, err := buildPayrollSummaryPDF(period, records)
			if err != nil {
				return nil, err
			}
			file = ExportFile{Data: data, ContentType: "application/pdf", FileName: fmt.Sprintf("rekap-payroll-%s.pdf", period.PeriodCode)}
		} else {
			data, err := buildPayrollSummaryXLSX(records)
			if err != nil {
				return nil, err
			}
			file = ExportFile{
				Data:        data,
				ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
				FileName:    fmt.Sprintf("rekap-payroll-%s.xlsx", period.PeriodCode),
			}
		}
		if err := s.repo.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_REPORT_EXPORTED",
			EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
			Severity:  audit.SeverityHigh,
			NewValues: map[string]any{"period_code": period.PeriodCode, "type": "summary", "format": format, "rows": len(records)},
		}); err != nil {
			slog.Error("gagal mencatat audit PAYROLL_REPORT_EXPORTED (summary)", "err", err)
		}
		return &file, nil

	default:
		return nil, httpx.Validation(httpx.Detail{Field: "type", Issue: "Tipe ekspor harus bank, summary, atau tax"})
	}
}

func (s *Service) buildBankCSV(period *domain.PayrollPeriod, rows []domain.BankTransferRow, bankFormat string) ([]byte, error) {
	if s.cipher == nil {
		return nil, httpx.NewError(500, "ENCRYPTION_UNAVAILABLE", "Layanan dekripsi rekening bank tidak tersedia.")
	}

	// Validasi ketat sebelum menulis berkas: fail-closed jika rekening tidak lengkap, gagal dekripsi, atau berubah pasca-approval!
	type verifiedRow struct {
		row    domain.BankTransferRow
		accNo  string
		holder string
	}
	verified := make([]verifiedRow, 0, len(rows))
	var missingCodes []string
	var mismatchCodes []string

	for _, row := range rows {
		bankName := strings.TrimSpace(row.BankName)
		bankCode := strings.TrimSpace(row.BankCode)
		if len(row.AccountNumberEnc) == 0 || bankName == "" || (bankFormat == "mandiri" && bankCode == "") {
			missingCodes = append(missingCodes, row.EmployeeCode)
			continue
		}
		plain, err := s.cipher.Decrypt(row.AccountNumberEnc, security.AAD(row.EmployeeID, "bank_account"))
		if err != nil {
			slog.Error("gagal dekripsi rekening bank karyawan saat export CSV", "employee_code", row.EmployeeCode, "err", err)
			return nil, httpx.NewError(500, "DECRYPTION_FAILED", "Gagal mendekripsi nomor rekening karyawan "+row.EmployeeCode+".")
		}
		accNo := strings.TrimSpace(string(plain))
		if accNo == "" {
			missingCodes = append(missingCodes, row.EmployeeCode)
			continue
		}
		last4 := accNo
		if len(last4) > 4 {
			last4 = last4[len(last4)-4:]
		}
		holder := strings.TrimSpace(row.AccountHolderName)
		if holder == "" {
			holder = row.FullName
		}

		// Anti-fraud: cocokkan rekening live dengan snapshot yang disetujui Director!
		snapLast4 := strings.TrimSpace(row.SnapshotAccountLast4)
		snapBank := strings.TrimSpace(row.SnapshotBankName)
		snapHolder := strings.TrimSpace(row.SnapshotAccountHolder)
		if snapLast4 != "" {
			if last4 != snapLast4 ||
				(snapBank != "" && !strings.EqualFold(bankName, snapBank)) ||
				(snapHolder != "" && !strings.EqualFold(holder, snapHolder)) {
				mismatchCodes = append(mismatchCodes, row.EmployeeCode)
				continue
			}
		}
		verified = append(verified, verifiedRow{row: row, accNo: accNo, holder: holder})
	}

	if len(mismatchCodes) > 0 {
		return nil, httpx.NewError(409, "BANK_ACCOUNT_MISMATCH",
			fmt.Sprintf("Data rekening bank berubah pasca-kalkulasi/approval untuk karyawan: %s. Hitung ulang & setujui ulang sebelum ekspor transfer bank.",
				strings.Join(mismatchCodes, ", ")))
	}
	if len(missingCodes) > 0 {
		return nil, httpx.NewError(422, "BANK_ACCOUNT_INCOMPLETE",
			fmt.Sprintf("Data rekening bank belum lengkap untuk karyawan: %s. Lengkapi rekening sebelum ekspor transfer bank.",
				strings.Join(missingCodes, ", ")))
	}

	var buf bytes.Buffer
	// UTF-8 BOM agar Excel di Windows membuka nama karyawan dengan rapi.
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)

	remark := "GAJI " + period.PeriodCode
	switch bankFormat {
	case "bca":
		_ = w.Write([]string{"Account No", "Beneficiary Name", "Amount", "Currency", "Remark", "Email", "Bank Name"})
	case "mandiri":
		_ = w.Write([]string{"Credit Account", "Beneficiary Name", "Bank Code", "Bank Name", "Currency", "Amount", "Remark", "Email"})
	default:
		_ = w.Write([]string{"Kode Karyawan", "Nama Penerima", "Departemen", "Nama Bank", "Kode Bank", "No Rekening", "Nominal Net (IDR)", "Berita Transfer", "Email"})
	}

	for _, vr := range verified {
		row := vr.row
		amtStr := strconv.FormatInt(row.NetTakeHomePay, 10)
		switch bankFormat {
		case "bca":
			_ = w.Write([]string{safeCell(vr.accNo), safeCell(vr.holder), amtStr, "IDR", remark, safeCell(row.Email), safeCell(row.BankName)})
		case "mandiri":
			_ = w.Write([]string{safeCell(vr.accNo), safeCell(vr.holder), safeCell(row.BankCode), safeCell(row.BankName), "IDR", amtStr, remark, safeCell(row.Email)})
		default:
			_ = w.Write([]string{
				safeCell(row.EmployeeCode), safeCell(vr.holder), safeCell(row.DepartmentName),
				safeCell(row.BankName), safeCell(row.BankCode), safeCell(vr.accNo),
				amtStr, remark, safeCell(row.Email),
			})
		}
	}
	w.Flush()
	return buf.Bytes(), w.Error()
}

func safeCell(v string) string {
	trimmed := strings.TrimLeft(v, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@|", rune(trimmed[0])) {
		return "'" + v
	}
	if v != "" && strings.ContainsRune("\t\r\n", rune(v[0])) {
		return "'" + v
	}
	return v
}

func buildPayrollSummaryXLSX(records []domain.PayrollRecord) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Rekap Payroll"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{
		"Kode", "Nama Karyawan", "Departemen", "Jabatan", "PTKP", "Metode Pajak",
		"Hari Kerja", "Hadir", "Unpaid", "Jam Pengali Lembur",
		"Pendapatan Bruto", "Total Potongan", "PPh 21", "Take Home Pay", "Iuran Perusahaan",
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for idx, rec := range records {
		row := idx + 2
		vals := []any{
			safeCell(rec.EmployeeSnapshot.EmployeeCode),
			safeCell(rec.EmployeeSnapshot.FullName),
			safeCell(rec.EmployeeSnapshot.DepartmentName),
			safeCell(rec.EmployeeSnapshot.PositionTitle),
			rec.EmployeeSnapshot.PTKPStatus,
			rec.TaxMethod,
			rec.WorkingDays,
			rec.PresentDays,
			rec.UnpaidLeaveDays,
			rec.OvertimeMultiplierHours,
			rec.GrossEarnings,
			rec.TotalDeductions,
			rec.PPh21Amount,
			rec.NetTakeHomePay,
			rec.TotalCompanyContributions,
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildTaxBPJSXLSX(records []domain.PayrollRecord) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Rekap BPJS & PPh21"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{
		"Kode", "Nama Karyawan", "Departemen", "PTKP", "Metode PPh 21", "Bruto Kena Pajak",
		"Tunj. Pajak (Gross-Up)", "PPh 21",
		"BPJS Kes (Kary)", "BPJS Kes (Pers)", "JHT (Kary)", "JHT (Pers)",
		"JP (Kary)", "JP (Pers)", "JKK (Pers)", "JKM (Pers)",
	}
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = f.SetCellValue(sheet, cell, h)
	}
	for idx, rec := range records {
		byCode := make(map[string]int64, len(rec.Items))
		for _, it := range rec.Items {
			byCode[it.ComponentCode] += it.Amount
		}
		row := idx + 2
		vals := []any{
			safeCell(rec.EmployeeSnapshot.EmployeeCode),
			safeCell(rec.EmployeeSnapshot.FullName),
			safeCell(rec.EmployeeSnapshot.DepartmentName),
			rec.EmployeeSnapshot.PTKPStatus,
			rec.TaxMethod,
			rec.TaxableGross,
			rec.TaxAllowance,
			rec.PPh21Amount,
			byCode["BPJS_KES_EMP"], byCode["BPJS_KES_COMP"],
			byCode["BPJS_JHT_EMP"], byCode["BPJS_JHT_COMP"],
			byCode["BPJS_JP_EMP"], byCode["BPJS_JP_COMP"],
			byCode["BPJS_JKK_COMP"], byCode["BPJS_JKM_COMP"],
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, row)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildPayrollSummaryPDF(period *domain.PayrollPeriod, records []domain.PayrollRecord) ([]byte, error) {
	rows := make([][]pdfdoc.Cell, 0, len(records))
	var sumGross, sumDed, sumPPh, sumNet int64
	for _, rec := range records {
		sumGross += rec.GrossEarnings
		sumDed += rec.TotalDeductions
		sumPPh += rec.PPh21Amount
		sumNet += rec.NetTakeHomePay
		rows = append(rows, []pdfdoc.Cell{
			{Text: rec.EmployeeSnapshot.EmployeeCode},
			{Text: rec.EmployeeSnapshot.FullName, Bold: true},
			{Text: rec.EmployeeSnapshot.DepartmentName},
			{Text: rec.EmployeeSnapshot.PTKPStatus + " / " + rec.TaxMethod},
			{Text: fmt.Sprintf("%d/%d", rec.PresentDays, rec.WorkingDays)},
			{Text: pdfdoc.FormatIDR(rec.GrossEarnings)},
			{Text: pdfdoc.FormatIDR(rec.TotalDeductions)},
			{Text: pdfdoc.FormatIDR(rec.PPh21Amount)},
			{Text: pdfdoc.FormatIDR(rec.NetTakeHomePay), Bold: true, Tone: pdfdoc.ToneSuccess},
		})
	}
	return pdfdoc.RenderLandscape(pdfdoc.Report{
		Category:  "REKAPITULASI PENGGAJIAN",
		Title:     "Laporan Payroll — " + period.Name,
		Subtitle:  fmt.Sprintf("Cut-off: %s s.d. %s  |  Status: %s", period.AttendanceStartDate, period.AttendanceEndDate, period.Status),
		MetaRight: "Tgl Bayar: " + formatDateID(period.PaymentDate),
		KPIs: []pdfdoc.KPI{
			{Label: "Total Karyawan", Value: strconv.Itoa(len(records)), Tone: pdfdoc.ToneNeutral},
			{Label: "Total Bruto", Value: pdfdoc.FormatIDR(sumGross), Tone: pdfdoc.ToneInfo},
			{Label: "Total PPh 21", Value: pdfdoc.FormatIDR(sumPPh), Tone: pdfdoc.ToneWarning},
			{Label: "Total Take Home Pay", Value: pdfdoc.FormatIDR(sumNet), Tone: pdfdoc.ToneSuccess},
		},
		Columns: []pdfdoc.Column{
			{Header: "Kode", Weight: 0.9, Align: "L"},
			{Header: "Karyawan", Weight: 1.9, Align: "L"},
			{Header: "Departemen", Weight: 1.3, Align: "L"},
			{Header: "PTKP / Pajak", Weight: 1.1, Align: "L"},
			{Header: "Hadir", Weight: 0.7, Align: "C"},
			{Header: "Bruto", Weight: 1.3, Align: "R"},
			{Header: "Potongan", Weight: 1.2, Align: "R"},
			{Header: "PPh 21", Weight: 1.1, Align: "R"},
			{Header: "Take Home Pay", Weight: 1.4, Align: "R"},
		},
		Rows: rows,
		TotalsRow: []pdfdoc.Cell{
			{Text: "TOTAL", Bold: true},
			{Text: fmt.Sprintf("%d karyawan", len(records))},
			{Text: ""}, {Text: ""}, {Text: ""},
			{Text: pdfdoc.FormatIDR(sumGross), Bold: true},
			{Text: pdfdoc.FormatIDR(sumDed), Bold: true},
			{Text: pdfdoc.FormatIDR(sumPPh), Bold: true},
			{Text: pdfdoc.FormatIDR(sumNet), Bold: true, Tone: pdfdoc.ToneSuccess},
		},
		EmptyText: "Belum ada data kalkulasi payroll pada periode ini.",
	})
}
