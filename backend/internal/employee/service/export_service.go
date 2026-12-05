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
	"hris/internal/employee/domain"
	"hris/internal/httpx"
	"hris/internal/pdfdoc"
	"hris/internal/rbac"
)

const maxExportRows = 5000

type ExportFile struct {
	Data        []byte
	ContentType string
	FileName    string
}

type exportColumn struct {
	header string
	value  func(i domain.ListItem) string
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// exportColumns: scope LIMITED (mis. Finance) hanya mendapat kolom non-pribadi.
func exportColumns(limited bool) []exportColumn {
	cols := []exportColumn{
		{"Kode", func(i domain.ListItem) string { return i.EmployeeCode }},
		{"Nama", func(i domain.ListItem) string { return i.FullName }},
	}
	if !limited {
		cols = append(cols,
			exportColumn{"Email", func(i domain.ListItem) string { return i.Email }},
			exportColumn{"Telepon", func(i domain.ListItem) string { return i.PhoneNumber }})
	}
	cols = append(cols,
		exportColumn{"Departemen", func(i domain.ListItem) string { return deref(i.DepartmentName) }},
		exportColumn{"Jabatan", func(i domain.ListItem) string { return deref(i.PositionTitle) }},
		exportColumn{"Lokasi", func(i domain.ListItem) string { return deref(i.OfficeLocationName) }},
	)
	if !limited {
		cols = append(cols, exportColumn{"Atasan", func(i domain.ListItem) string { return deref(i.ManagerName) }})
	}
	cols = append(cols,
		exportColumn{"Tipe", func(i domain.ListItem) string { return deref(i.EmploymentType) }},
		exportColumn{"Status", func(i domain.ListItem) string { return i.EmploymentStatus }},
		exportColumn{"Tanggal Bergabung", func(i domain.ListItem) string { return i.JoinDate }},
	)
	return cols
}

// safeCell mencegah formula injection (termasuk awalan spasi/tab/newline/pipe) saat file dibuka di Excel/LibreOffice/Sheets.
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

func (s *Service) Export(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, f domain.Filter, format string) (*ExportFile, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "xlsx"
	}
	if format != "xlsx" && format != "pdf" {
		return nil, httpx.Validation(httpx.Detail{Field: "format", Issue: "Gunakan xlsx atau pdf"})
	}
	// Batasi konkurensi pembuatan dokumen berat agar lonjakan export tidak memicu OOM.
	if s.exportSem != nil {
		select {
		case s.exportSem <- struct{}{}:
			defer func() { <-s.exportSem }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	s.normalizeFilter(&f, scope.Type != rbac.ScopeLimited)
	items, err := s.repo.ListAll(ctx, scope, f, maxExportRows+1)
	if err != nil {
		return nil, err
	}
	if len(items) > maxExportRows {
		return nil, httpx.Validation(httpx.Detail{Field: "filter", Issue: fmt.Sprintf("Hasil melebihi %d baris; persempit filter", maxExportRows)})
	}
	cols := exportColumns(scope.Type == rbac.ScopeLimited)
	stamp := time.Now().Format("20060102-1504")

	var file ExportFile
	switch format {
	case "pdf":
		data, err := buildPDF(items, scope.Type == rbac.ScopeLimited)
		if err != nil {
			return nil, err
		}
		file = ExportFile{data, "application/pdf", "karyawan-" + stamp + ".pdf"}
	default:
		data, err := buildXLSX(items, cols)
		if err != nil {
			return nil, err
		}
		file = ExportFile{data, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "karyawan-" + stamp + ".xlsx"}
	}
	if err := s.repo.LogAudit(ctx, audit.Entry{ActorUserID: &actor, Action: "EMPLOYEE_EXPORTED", EntityType: "EMPLOYEE",
		Severity: audit.SeverityHigh, NewValues: map[string]any{"format": format, "rows": len(items), "scope": string(scope.Type)}}); err != nil {
		slog.Error("gagal mencatat audit EMPLOYEE_EXPORTED", "err", err, "actor", actor)
	}
	return &file, nil
}

func buildXLSX(items []domain.ListItem, cols []exportColumn) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()
	sw, err := f.NewStreamWriter("Sheet1")
	if err != nil {
		return nil, err
	}
	head, _ := f.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	hr := make([]any, len(cols))
	for i, c := range cols {
		hr[i] = excelize.Cell{Value: c.header, StyleID: head}
		_ = sw.SetColWidth(i+1, i+1, 20)
	}
	if err := sw.SetRow("A1", hr); err != nil {
		return nil, err
	}
	for r, it := range items {
		row := make([]any, len(cols))
		for i, c := range cols {
			row[i] = safeCell(c.value(it))
		}
		cell, _ := excelize.CoordinatesToCellName(1, r+2)
		if err := sw.SetRow(cell, row); err != nil {
			return nil, err
		}
	}
	if err := sw.Flush(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func empStatusLabel(st string) (string, pdfdoc.Tone) {
	switch st {
	case "ACTIVE":
		return "Aktif", pdfdoc.ToneSuccess
	case "PROBATION":
		return "Percobaan", pdfdoc.ToneWarning
	case "ON_LEAVE":
		return "Cuti Panjang", pdfdoc.ToneInfo
	case "RESIGNED":
		return "Resign", pdfdoc.ToneNeutral
	case "TERMINATED":
		return "Berhenti", pdfdoc.ToneDanger
	case "RETIRED":
		return "Pensiun", pdfdoc.ToneNeutral
	default:
		return st, pdfdoc.ToneNeutral
	}
}

func empTypeLabel(t string) string {
	switch t {
	case "PERMANENT":
		return "Tetap"
	case "PKWT":
		return "PKWT"
	default:
		if t == "" {
			return "-"
		}
		return t
	}
}

func buildPDF(items []domain.ListItem, limited bool) ([]byte, error) {
	activeCnt, probLeaveCnt, permCnt, pkwtCnt := 0, 0, 0, 0
	for _, it := range items {
		switch it.EmploymentStatus {
		case "ACTIVE":
			activeCnt++
		case "PROBATION", "ON_LEAVE":
			probLeaveCnt++
		}
		switch deref(it.EmploymentType) {
		case "PERMANENT":
			permCnt++
		case "PKWT":
			pkwtCnt++
		}
	}

	cols := []pdfdoc.Column{
		{Header: "Kode", Weight: 0.95, Align: "L"},
		{Header: "Nama Karyawan", Weight: 1.9, Align: "L"},
	}
	if !limited {
		cols = append(cols,
			pdfdoc.Column{Header: "Email Kantor", Weight: 1.8, Align: "L"},
			pdfdoc.Column{Header: "Telepon", Weight: 1.15, Align: "L"},
		)
	}
	cols = append(cols,
		pdfdoc.Column{Header: "Departemen", Weight: 1.45, Align: "L"},
		pdfdoc.Column{Header: "Jabatan", Weight: 1.5, Align: "L"},
		pdfdoc.Column{Header: "Lokasi Kantor", Weight: 1.45, Align: "L"},
	)
	if !limited {
		cols = append(cols, pdfdoc.Column{Header: "Atasan", Weight: 1.3, Align: "L"})
	}
	cols = append(cols,
		pdfdoc.Column{Header: "Tipe", Weight: 0.75, Align: "C"},
		pdfdoc.Column{Header: "Status", Weight: 1.0, Align: "C"},
		pdfdoc.Column{Header: "Bergabung", Weight: 0.95, Align: "R"},
	)

	rows := make([][]pdfdoc.Cell, 0, len(items))
	for _, it := range items {
		stText, stTone := empStatusLabel(it.EmploymentStatus)
		row := []pdfdoc.Cell{
			{Text: it.EmployeeCode, Bold: true},
			{Text: it.FullName, Bold: true},
		}
		if !limited {
			phone := it.PhoneNumber
			if phone == "" {
				phone = "-"
			}
			row = append(row,
				pdfdoc.Cell{Text: it.Email},
				pdfdoc.Cell{Text: phone},
			)
		}
		dept, pos, off := deref(it.DepartmentName), deref(it.PositionTitle), deref(it.OfficeLocationName)
		if dept == "" {
			dept = "-"
		}
		if pos == "" {
			pos = "-"
		}
		if off == "" {
			off = "-"
		}
		row = append(row,
			pdfdoc.Cell{Text: dept},
			pdfdoc.Cell{Text: pos},
			pdfdoc.Cell{Text: off},
		)
		if !limited {
			mgr := deref(it.ManagerName)
			if mgr == "" {
				mgr = "-"
			}
			row = append(row, pdfdoc.Cell{Text: mgr})
		}
		row = append(row,
			pdfdoc.Cell{Text: empTypeLabel(deref(it.EmploymentType))},
			pdfdoc.Cell{Text: stText, Tone: stTone, Badge: true},
			pdfdoc.Cell{Text: it.JoinDate},
		)
		rows = append(rows, row)
	}

	sub := "Daftar resmi profil kepegawaian aktif sesuai filter dan cakupan akses pengguna."
	metaRight := fmt.Sprintf("Total: %d karyawan", len(items))
	if limited {
		sub = "Mode akses terbatas (kolom kontak pribadi disembunyikan sesuai kebijakan privasi UU PDP)."
		metaRight = fmt.Sprintf("Akses Terbatas  |  %d karyawan", len(items))
	}

	return pdfdoc.RenderLandscape(pdfdoc.Report{
		Category:  "DIREKTORI KARYAWAN",
		Title:     "Daftar Data Karyawan",
		Subtitle:  sub,
		MetaRight: metaRight,
		KPIs: []pdfdoc.KPI{
			{Label: "Total Karyawan", Value: fmt.Sprintf("%d", len(items)), Hint: "Data sesuai filter aktif", Tone: pdfdoc.ToneNeutral},
			{Label: "Status Aktif", Value: fmt.Sprintf("%d", activeCnt), Hint: "Karyawan aktif bekerja", Tone: pdfdoc.ToneSuccess},
			{Label: "Percobaan / Cuti", Value: fmt.Sprintf("%d", probLeaveCnt), Hint: "Masa percobaan & cuti panjang", Tone: pdfdoc.ToneWarning},
			{Label: "Tetap / PKWT", Value: fmt.Sprintf("%d / %d", permCnt, pkwtCnt), Hint: "Komposisi tipe kontrak", Tone: pdfdoc.ToneInfo},
		},
		Columns:   cols,
		Rows:      rows,
		EmptyText: "Belum ada data karyawan yang cocok dengan filter.",
		PrintedAt: time.Now(),
	})
}
