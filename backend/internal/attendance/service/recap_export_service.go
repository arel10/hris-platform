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

	"hris/internal/attendance/domain"
	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/pdfdoc"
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
	totPresent, totLateDays, totLateMin, totIncomplete, totAbsent, totOutside, totOTMin := 0, 0, 0, 0, 0, 0, 0
	totOTMult := 0.0

	rows := make([][]pdfdoc.Cell, 0, len(res.Rows))
	for _, r := range res.Rows {
		totPresent += r.PresentDays
		totLateDays += r.LateDays
		totLateMin += r.TotalLateMinutes
		totIncomplete += r.IncompleteDays
		totAbsent += r.AbsentDays
		totOutside += r.OutsideGeofenceCount
		totOTMin += r.OvertimeApprovedMinutes
		totOTMult += r.OvertimeMultiplierHours

		lateTone := pdfdoc.ToneNeutral
		lateText := "0"
		if r.LateDays > 0 {
			lateTone = pdfdoc.ToneWarning
			lateText = fmt.Sprintf("%dh (%dm)", r.LateDays, r.TotalLateMinutes)
		}
		absentTone := pdfdoc.ToneNeutral
		if r.AbsentDays > 0 {
			absentTone = pdfdoc.ToneDanger
		}
		outTone := pdfdoc.ToneNeutral
		outBadge := false
		if r.OutsideGeofenceCount > 0 {
			outTone = pdfdoc.ToneWarning
			outBadge = true
		}
		otMinText := "-"
		otMultText := "-"
		otTone := pdfdoc.ToneNeutral
		if r.OvertimeApprovedMinutes > 0 {
			otMinText = fmt.Sprintf("%d mnt", r.OvertimeApprovedMinutes)
			otMultText = fmt.Sprintf("%.2fx", r.OvertimeMultiplierHours)
			otTone = pdfdoc.ToneBrand
		}

		dept := r.DepartmentName
		if dept == "" {
			dept = "-"
		}
		off := r.OfficeLocationName
		if off == "" {
			off = "-"
		}

		rows = append(rows, []pdfdoc.Cell{
			{Text: r.EmployeeCode, Bold: true},
			{Text: r.FullName, Bold: true},
			{Text: dept},
			{Text: off},
			{Text: fmt.Sprintf("%d/%d", r.PresentDays, r.WorkingDays), Bold: true, Tone: pdfdoc.ToneSuccess},
			{Text: lateText, Tone: lateTone},
			{Text: fmt.Sprintf("%d", r.IncompleteDays)},
			{Text: fmt.Sprintf("%d", r.AbsentDays), Bold: r.AbsentDays > 0, Tone: absentTone},
			{Text: fmt.Sprintf("%d", r.OutsideGeofenceCount), Tone: outTone, Badge: outBadge},
			{Text: otMinText},
			{Text: otMultText, Bold: r.OvertimeApprovedMinutes > 0, Tone: otTone},
		})
	}

	anomalyTone := pdfdoc.ToneSuccess
	if totLateDays+totOutside > 0 {
		anomalyTone = pdfdoc.ToneWarning
	}

	var totalsRow []pdfdoc.Cell
	if len(res.Rows) > 0 {
		totalsRow = []pdfdoc.Cell{
			{Text: "TOTAL"},
			{Text: fmt.Sprintf("%d karyawan", len(res.Rows))},
			{Text: ""},
			{Text: ""},
			{Text: fmt.Sprintf("%d hari", totPresent), Tone: pdfdoc.ToneSuccess},
			{Text: fmt.Sprintf("%dh (%dm)", totLateDays, totLateMin), Tone: pdfdoc.ToneWarning},
			{Text: fmt.Sprintf("%d", totIncomplete)},
			{Text: fmt.Sprintf("%d", totAbsent), Tone: pdfdoc.ToneDanger},
			{Text: fmt.Sprintf("%d", totOutside), Tone: pdfdoc.ToneWarning},
			{Text: fmt.Sprintf("%d mnt", totOTMin)},
			{Text: fmt.Sprintf("%.2fx", totOTMult), Tone: pdfdoc.ToneBrand},
		}
	}

	return pdfdoc.RenderLandscape(pdfdoc.Report{
		Category:  "REKAP KEHADIRAN & LEMBUR",
		Title:     "Rekap Absensi & Lembur (PP 35/2021)",
		Subtitle:  fmt.Sprintf("Ringkasan kehadiran periode %s s.d. %s sebagai dasar evaluasi operasional dan penggajian.", res.From, res.To),
		MetaRight: fmt.Sprintf("Periode: %s s.d. %s", res.From, res.To),
		KPIs: []pdfdoc.KPI{
			{Label: "Total Karyawan", Value: fmt.Sprintf("%d", len(res.Rows)), Hint: "Karyawan aktif dalam cakupan", Tone: pdfdoc.ToneNeutral},
			{Label: "Hari Kerja Periode", Value: fmt.Sprintf("%d hari", res.WorkingDays), Hint: fmt.Sprintf("%s s.d. %s", res.From, res.To), Tone: pdfdoc.ToneInfo},
			{Label: "Telat / Luar Radius", Value: fmt.Sprintf("%d / %d", totLateDays, totOutside), Hint: fmt.Sprintf("Total %d menit terlambat", totLateMin), Tone: anomalyTone},
			{Label: "Total Pengali Lembur", Value: fmt.Sprintf("%.2fx jam", totOTMult), Hint: fmt.Sprintf("%d menit lembur disetujui", totOTMin), Tone: pdfdoc.ToneBrand},
		},
		Columns: []pdfdoc.Column{
			{Header: "Kode", Weight: 0.95, Align: "L"},
			{Header: "Nama Karyawan", Weight: 1.9, Align: "L"},
			{Header: "Departemen", Weight: 1.4, Align: "L"},
			{Header: "Lokasi Kantor", Weight: 1.5, Align: "L"},
			{Header: "Hadir", Weight: 0.85, Align: "R"},
			{Header: "Telat", Weight: 1.05, Align: "R"},
			{Header: "Tdk Lkp", Weight: 0.75, Align: "R"},
			{Header: "Alpa", Weight: 0.65, Align: "R"},
			{Header: "Luar Radius", Weight: 0.95, Align: "C"},
			{Header: "Lembur", Weight: 0.9, Align: "R"},
			{Header: "Pengali PP 35", Weight: 1.0, Align: "R"},
		},
		Rows:      rows,
		TotalsRow: totalsRow,
		EmptyText: "Tidak ada data rekap kehadiran untuk periode ini.",
		PrintedAt: time.Now(),
	})
}
