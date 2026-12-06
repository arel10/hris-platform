package service

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/pdfdoc"
	"hris/internal/rbac"
)

const maxLeaveReportRows = 5000

type ExportFile struct {
	Data        []byte
	ContentType string
	FileName    string
}

func (s *Service) Report(ctx context.Context, scope rbac.ResolvedScope, f domain.LeaveReportFilter) (*domain.LeaveReportResult, error) {
	curYear := s.nowWIB().Year()
	if f.Year == 0 {
		f.Year = curYear
	}
	if f.Year < 2000 || f.Year > 2100 {
		return nil, httpx.Validation(httpx.Detail{Field: "year", Issue: "Tahun laporan tidak valid"})
	}
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	if f.Year == curYear {
		if err := s.ensureAnnualBalancesIfMissing(ctx, f.Year, scope, nil); err != nil {
			return nil, err
		}
	}
	rows, err := s.repo.LeaveReport(ctx, scope, f, maxLeaveReportRows)
	if err != nil {
		return nil, err
	}
	return &domain.LeaveReportResult{Year: f.Year, Rows: rows}, nil
}

func (s *Service) ExportReport(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, f domain.LeaveReportFilter, format string) (*ExportFile, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "xlsx"
	}
	if format != "xlsx" && format != "pdf" {
		return nil, httpx.Validation(httpx.Detail{Field: "format", Issue: "Gunakan xlsx atau pdf"})
	}
	if s.exportSem != nil {
		select {
		case s.exportSem <- struct{}{}:
			defer func() { <-s.exportSem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	res, err := s.Report(ctx, scope, f)
	if err != nil {
		return nil, err
	}
	var file ExportFile
	switch format {
	case "pdf":
		data, err := buildLeaveReportPDF(res)
		if err != nil {
			return nil, err
		}
		file = ExportFile{Data: data, ContentType: "application/pdf", FileName: fmt.Sprintf("rekap-cuti-%d.pdf", res.Year)}
	default:
		data, err := buildLeaveReportXLSX(res)
		if err != nil {
			return nil, err
		}
		file = ExportFile{Data: data, ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", FileName: fmt.Sprintf("rekap-cuti-%d.xlsx", res.Year)}
	}

	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor, Action: "LEAVE_EXPORTED",
		EntityType: "LEAVE", Severity: audit.SeverityHigh,
		NewValues: map[string]any{"format": format, "year": res.Year, "rows": len(res.Rows), "scope": string(scope.Type)},
	}); err != nil {
		slog.Error("gagal mencatat audit LEAVE_EXPORTED", "err", err)
	}
	return &file, nil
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

func buildLeaveReportXLSX(res *domain.LeaveReportResult) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Rekap Cuti"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{
		"Kode", "Nama Karyawan", "Departemen", "Jabatan",
		"Hak Tahunan", "Terpakai", "Menunggu", "Hangus", "Sisa Saldo",
		"Sakit (Hari)", "Cuti Khusus", "Unpaid Leave", "Total Disetujui",
	}
	headStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#18181B"}, Pattern: 1},
	})
	_ = f.SetCellValue(sheet, "A1", fmt.Sprintf("Laporan Penggunaan & Saldo Cuti Ranah — Tahun %d", res.Year))
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 3)
		_ = f.SetCellValue(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, headStyle)
		colName, _ := excelize.ColumnNumberToName(i + 1)
		w := 13.0
		if i == 1 || i == 2 || i == 3 {
			w = 22.0
		}
		_ = f.SetColWidth(sheet, colName, colName, w)
	}

	for r, row := range res.Rows {
		rowNum := r + 4
		vals := []any{
			safeCell(row.EmployeeCode), safeCell(row.FullName), safeCell(row.DepartmentName), safeCell(row.PositionTitle),
			row.AnnualEntitled, row.AnnualUsed, row.AnnualPending, row.AnnualExpired, row.AnnualRemain,
			row.SickDays, row.SpecialDays, row.UnpaidDays, row.TotalRequests,
		}
		for c, v := range vals {
			cell, _ := excelize.CoordinatesToCellName(c+1, rowNum)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func fmtDays(v float64) string {
	if v == float64(int(v)) {
		return fmt.Sprintf("%d", int(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func buildLeaveReportPDF(res *domain.LeaveReportResult) ([]byte, error) {
	var totEntitled, totUsed, totPending, totRemain, totSick, totSpecial, totUnpaid float64
	rows := make([][]pdfdoc.Cell, 0, len(res.Rows))
	for _, r := range res.Rows {
		totEntitled += r.AnnualEntitled
		totUsed += r.AnnualUsed
		totPending += r.AnnualPending
		totRemain += r.AnnualRemain
		totSick += r.SickDays
		totSpecial += r.SpecialDays
		totUnpaid += r.UnpaidDays

		remTone := pdfdoc.ToneSuccess
		if r.AnnualRemain <= 2 && r.AnnualEntitled > 0 {
			remTone = pdfdoc.ToneWarning
		}
		unpaidTone := pdfdoc.ToneNeutral
		if r.UnpaidDays > 0 {
			unpaidTone = pdfdoc.ToneDanger
		}
		dept := r.DepartmentName
		if dept == "" {
			dept = "-"
		}
		rows = append(rows, []pdfdoc.Cell{
			{Text: r.EmployeeCode, Bold: true},
			{Text: r.FullName, Bold: true},
			{Text: dept},
			{Text: fmtDays(r.AnnualEntitled)},
			{Text: fmtDays(r.AnnualUsed)},
			{Text: fmtDays(r.AnnualPending), Tone: pdfdoc.ToneWarning},
			{Text: fmtDays(r.AnnualRemain) + " hr", Bold: true, Tone: remTone, Badge: true},
			{Text: fmtDays(r.SickDays)},
			{Text: fmtDays(r.SpecialDays)},
			{Text: fmtDays(r.UnpaidDays), Bold: r.UnpaidDays > 0, Tone: unpaidTone},
		})
	}

	var totalsRow []pdfdoc.Cell
	if len(res.Rows) > 0 {
		totalsRow = []pdfdoc.Cell{
			{Text: "TOTAL"},
			{Text: fmt.Sprintf("%d karyawan", len(res.Rows))},
			{Text: ""},
			{Text: fmtDays(totEntitled)},
			{Text: fmtDays(totUsed)},
			{Text: fmtDays(totPending), Tone: pdfdoc.ToneWarning},
			{Text: fmtDays(totRemain) + " hr", Tone: pdfdoc.ToneSuccess},
			{Text: fmtDays(totSick)},
			{Text: fmtDays(totSpecial)},
			{Text: fmtDays(totUnpaid), Tone: pdfdoc.ToneDanger},
		}
	}

	return pdfdoc.RenderLandscape(pdfdoc.Report{
		Category:  "LAPORAN CUTI & SALDO",
		Title:     fmt.Sprintf("Rekap Penggunaan & Sisa Saldo Cuti %d", res.Year),
		Subtitle:  fmt.Sprintf("Ringkasan hak cuti tahunan, pemakaian, sakit, cuti khusus, dan unpaid leave tahun %d.", res.Year),
		MetaRight: fmt.Sprintf("Tahun Buku: %d", res.Year),
		KPIs: []pdfdoc.KPI{
			{Label: "Total Karyawan", Value: fmt.Sprintf("%d", len(res.Rows)), Hint: "Karyawan aktif dalam cakupan", Tone: pdfdoc.ToneNeutral},
			{Label: "Cuti Tahunan Terpakai", Value: fmtDays(totUsed) + " hari", Hint: fmt.Sprintf("Dari total hak %s hari", fmtDays(totEntitled)), Tone: pdfdoc.ToneInfo},
			{Label: "Sisa Saldo Tahunan", Value: fmtDays(totRemain) + " hari", Hint: fmt.Sprintf("Menunggu approval: %s hari", fmtDays(totPending)), Tone: pdfdoc.ToneSuccess},
			{Label: "Sakit / Unpaid Leave", Value: fmt.Sprintf("%s / %s hr", fmtDays(totSick), fmtDays(totUnpaid)), Hint: fmt.Sprintf("Cuti khusus berbayar: %s hari", fmtDays(totSpecial)), Tone: pdfdoc.ToneWarning},
		},
		Columns: []pdfdoc.Column{
			{Header: "Kode", Weight: 0.95, Align: "L"},
			{Header: "Nama Karyawan", Weight: 2.0, Align: "L"},
			{Header: "Departemen", Weight: 1.5, Align: "L"},
			{Header: "Hak", Weight: 0.75, Align: "R"},
			{Header: "Pakai", Weight: 0.75, Align: "R"},
			{Header: "Pending", Weight: 0.85, Align: "R"},
			{Header: "Sisa Saldo", Weight: 1.05, Align: "C"},
			{Header: "Sakit", Weight: 0.75, Align: "R"},
			{Header: "Khusus", Weight: 0.8, Align: "R"},
			{Header: "Unpaid", Weight: 0.8, Align: "R"},
		},
		Rows:      rows,
		TotalsRow: totalsRow,
		EmptyText: "Tidak ada data rekap cuti untuk tahun ini.",
		PrintedAt: time.Now(),
	})
}
