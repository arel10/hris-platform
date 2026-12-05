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

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/httpx"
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
		data, err := buildPDF(items, cols)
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

func buildPDF(items []domain.ListItem, cols []exportColumn) ([]byte, error) {
	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.SetMargins(10, 12, 10)
	pdf.SetAutoPageBreak(true, 12)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 13)
	pdf.CellFormat(0, 8, tr("Daftar Karyawan"), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.CellFormat(0, 5, tr(fmt.Sprintf("Dicetak %s - %d karyawan", time.Now().Format("02 Jan 2006 15:04"), len(items))), "", 1, "L", false, 0, "")
	pdf.Ln(2)

	pageW, _ := pdf.GetPageSize()
	width := (pageW - 20) / float64(len(cols))
	header := func() {
		pdf.SetFont("Helvetica", "B", 8)
		pdf.SetFillColor(235, 235, 235)
		for _, c := range cols {
			pdf.CellFormat(width, 7, tr(c.header), "1", 0, "L", true, 0, "")
		}
		pdf.Ln(-1)
		pdf.SetFont("Helvetica", "", 7.5)
	}
	header()
	for _, it := range items {
		if pdf.GetY() > 190 {
			pdf.AddPage()
			header()
		}
		for _, c := range cols {
			v := c.value(it)
			if r := []rune(v); len(r) > 28 {
				v = string(r[:27]) + "..."
			}
			pdf.CellFormat(width, 6, tr(v), "1", 0, "L", false, 0, "")
		}
		pdf.Ln(-1)
	}
	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
