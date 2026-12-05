package service

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
)

const maxRecapExportRows = 5000

type ExportFile struct {
	Data        []byte
	ContentType string
	FileName    string
}

func (s *Service) Recap(ctx context.Context, scope rbac.ResolvedScope, f domain.RecapFilter) (*domain.RecapResult, error) {
	fromTime, toTime, err := s.normalizeRecapDates(&f)
	if err != nil {
		return nil, err
	}
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}

	workDays := []int16{1, 2, 3, 4, 5}
	if sched, err := s.repo.GetDefaultSchedule(ctx); err == nil && sched != nil && len(sched.WorkDays) > 0 {
		workDays = sched.WorkDays
	}
	holidays, err := s.repo.ListHolidayDatesBetween(ctx, f.From, f.To)
	if err != nil {
		return nil, err
	}
	workingDays := domain.CountWorkingDays(fromTime, toTime, workDays, holidays)
	todayLocal := s.now().In(loadLocation("Asia/Jakarta"))
	todayDate := time.Date(todayLocal.Year(), todayLocal.Month(), todayLocal.Day(), 0, 0, 0, 0, time.UTC)
	elapsedEnd := toTime
	if todayDate.Before(elapsedEnd) {
		elapsedEnd = todayDate
	}
	elapsedWorkingDays := domain.CountWorkingDays(fromTime, elapsedEnd, workDays, holidays)

	rows, err := s.repo.Recap(ctx, scope, f, workingDays, elapsedWorkingDays, maxRecapExportRows)
	if err != nil {
		return nil, err
	}
	return &domain.RecapResult{
		From:        f.From,
		To:          f.To,
		WorkingDays: workingDays,
		Rows:        rows,
	}, nil
}

func (s *Service) ExportRecap(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, f domain.RecapFilter, format string) (*ExportFile, error) {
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

	res, err := s.Recap(ctx, scope, f)
	if err != nil {
		return nil, err
	}
	stamp := fmt.Sprintf("%s_sd_%s", res.From, res.To)

	var file ExportFile
	switch format {
	case "pdf":
		data, err := buildRecapPDF(res)
		if err != nil {
			return nil, err
		}
		file = ExportFile{Data: data, ContentType: "application/pdf", FileName: "rekap-absensi-" + stamp + ".pdf"}
	default:
		data, err := buildRecapXLSX(res)
		if err != nil {
			return nil, err
		}
		file = ExportFile{Data: data, ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", FileName: "rekap-absensi-" + stamp + ".xlsx"}
	}

	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor, Action: "ATTENDANCE_EXPORTED",
		EntityType: "ATTENDANCE", Severity: audit.SeverityHigh,
		NewValues: map[string]any{"format": format, "from": res.From, "to": res.To, "rows": len(res.Rows), "scope": string(scope.Type)},
	}); err != nil {
		slog.Error("gagal mencatat audit ATTENDANCE_EXPORTED", "err", err)
	}
	return &file, nil
}

func (s *Service) normalizeRecapDates(f *domain.RecapFilter) (time.Time, time.Time, error) {
	loc := loadLocation("Asia/Jakarta")
	if strings.TrimSpace(f.From) == "" || strings.TrimSpace(f.To) == "" {
		defFrom, defTo := domain.DefaultCutoffRange(s.now().In(loc))
		if strings.TrimSpace(f.From) == "" {
			f.From = defFrom
		}
		if strings.TrimSpace(f.To) == "" {
			f.To = defTo
		}
	}
	fromT, err1 := time.Parse("2006-01-02", f.From)
	toT, err2 := time.Parse("2006-01-02", f.To)
	if err1 != nil || err2 != nil {
		return time.Time{}, time.Time{}, httpx.Validation(httpx.Detail{Field: "from", Issue: "Format tanggal periode harus YYYY-MM-DD"})
	}
	if toT.Before(fromT) {
		return time.Time{}, time.Time{}, httpx.Validation(httpx.Detail{Field: "to", Issue: "Tanggal akhir periode harus setelah tanggal mulai"})
	}
	if toT.Sub(fromT) > 366*24*time.Hour {
		return time.Time{}, time.Time{}, httpx.Validation(httpx.Detail{Field: "to", Issue: "Rentang rekap maksimal 366 hari"})
	}
	return fromT, toT, nil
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

func buildRecapXLSX(res *domain.RecapResult) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Rekap Absensi"
	f.SetSheetName("Sheet1", sheet)

	headers := []string{
		"Kode", "Nama Karyawan", "Departemen", "Jabatan", "Kantor",
		"Hari Kerja", "Hadir", "Telat (Hari)", "Total Telat (Mnt)",
		"Tidak Lengkap", "Alpa", "Cuti/Izin", "Luar Geofence",
		"Lembur Disetujui (Mnt)", "Jam Pengali PP35",
	}
	headStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#18181B"}, Pattern: 1},
	})
	_ = f.SetCellValue(sheet, "A1", fmt.Sprintf("Rekap Kehadiran & Lembur Ranah (%s s.d. %s)", res.From, res.To))
	for i, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 3)
		_ = f.SetCellValue(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, headStyle)
		colName, _ := excelize.ColumnNumberToName(i + 1)
		w := 14.0
		if i == 1 || i == 2 || i == 3 || i == 4 {
			w = 22.0
		}
		_ = f.SetColWidth(sheet, colName, colName, w)
	}

	for r, row := range res.Rows {
		rowNum := r + 4
		vals := []any{
			safeCell(row.EmployeeCode), safeCell(row.FullName), safeCell(row.DepartmentName),
			safeCell(row.PositionTitle), safeCell(row.OfficeLocationName),
			row.WorkingDays, row.PresentDays, row.LateDays, row.TotalLateMinutes,
			row.IncompleteDays, row.AbsentDays, row.LeaveDays, row.OutsideGeofenceCount,
			row.OvertimeApprovedMinutes, row.OvertimeMultiplierHours,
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

func buildRecapPDF(res *domain.RecapResult) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(10, 12, 10)
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 13)
	pdf.Cell(0, 7, fmt.Sprintf("Rekap Kehadiran & Lembur (%s s.d. %s)", res.From, res.To))
	pdf.Ln(6)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.Cell(0, 5, fmt.Sprintf("Hari kerja periode: %d hari | Jumlah karyawan: %d", res.WorkingDays, len(res.Rows)))
	pdf.Ln(7)

	type colDef struct {
		title string
		w     float64
		align string
	}
	cols := []colDef{
		{"Kode", 22, "L"}, {"Nama", 48, "L"}, {"Departemen", 38, "L"}, {"Kantor", 38, "L"},
		{"HK", 12, "R"}, {"Hadir", 14, "R"}, {"Telat", 14, "R"}, {"Mnt Telat", 18, "R"},
		{"Tdk Lkp", 16, "R"}, {"Alpa", 13, "R"}, {"Lembur(m)", 20, "R"}, {"Pengali", 20, "R"},
	}
	drawHeader := func() {
		pdf.SetFillColor(24, 24, 27)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 8)
		for _, c := range cols {
			pdf.CellFormat(c.w, 7, c.title, "1", 0, c.align, true, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetTextColor(24, 24, 27)
		pdf.SetFont("Helvetica", "", 8)
	}
	drawHeader()

	for _, row := range res.Rows {
		if pdf.GetY() > 185 {
			pdf.AddPage()
			drawHeader()
		}
		vals := []string{
			truncPDF(row.EmployeeCode, 14), truncPDF(row.FullName, 28),
			truncPDF(row.DepartmentName, 22), truncPDF(row.OfficeLocationName, 22),
			fmt.Sprintf("%d", row.WorkingDays), fmt.Sprintf("%d", row.PresentDays),
			fmt.Sprintf("%d", row.LateDays), fmt.Sprintf("%d", row.TotalLateMinutes),
			fmt.Sprintf("%d", row.IncompleteDays), fmt.Sprintf("%d", row.AbsentDays),
			fmt.Sprintf("%d", row.OvertimeApprovedMinutes), fmt.Sprintf("%.2f", row.OvertimeMultiplierHours),
		}
		for i, c := range cols {
			pdf.CellFormat(c.w, 6.5, vals[i], "1", 0, c.align, false, 0, "")
		}
		pdf.Ln(-1)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncPDF(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "."
}
