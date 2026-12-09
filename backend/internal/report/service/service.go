package service

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/pdfdoc"
	"hris/internal/rbac"
	"hris/internal/report/domain"
	"hris/internal/report/repository"
)

type ExportFile struct {
	Data        []byte
	ContentType string
	FileName    string
}

type Service struct {
	repo *repository.Postgres
}

func New(repo *repository.Postgres) *Service {
	return &Service{repo: repo}
}

func nowWIB() time.Time {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	return time.Now().In(loc)
}

func (s *Service) Dashboard(ctx context.Context, p *rbac.Principal) (*domain.DashboardResponse, error) {
	now := nowWIB()
	todayISO := now.Format("2006-01-02")
	res := &domain.DashboardResponse{
		GeneratedAt: now,
		TodayDate:   todayISO,
	}

	if p.ScopeFor("system.manage") == rbac.ScopeAll {
		if adminCard, err := s.repo.AdminDashboard(ctx); err == nil {
			res.Admin = adminCard
		} else {
			slog.Error("gagal memuat dashboard admin", "err", err)
		}
	}
	if p.EmployeeID != nil {
		if empCard, err := s.repo.EmployeeDashboard(ctx, *p.EmployeeID, todayISO, now.Year()); err == nil {
			res.Employee = empCard
		} else {
			slog.Error("gagal memuat dashboard karyawan", "employee_id", *p.EmployeeID, "err", err)
		}
	}
	if p.EmployeeID != nil && (p.ScopeFor("attendance.read") == rbac.ScopeDirectReports || p.Can("leave.approve.manager")) {
		if mgrCard, err := s.repo.ManagerDashboard(ctx, *p.EmployeeID, todayISO); err == nil {
			res.Manager = mgrCard
		} else {
			slog.Error("gagal memuat dashboard manajer", "employee_id", *p.EmployeeID, "err", err)
		}
	}
	if p.ScopeFor("report.hr") == rbac.ScopeAll || p.Can("employee.create") {
		if hrCard, err := s.repo.HRDashboard(ctx, todayISO); err == nil {
			res.HR = hrCard
		} else {
			slog.Error("gagal memuat dashboard HR", "err", err)
		}
	}
	if p.ScopeFor("payroll.read") == rbac.ScopeAll || p.ScopeFor("report.payroll") == rbac.ScopeAll {
		if payCard, err := s.repo.PayrollDashboard(ctx); err == nil {
			res.Payroll = payCard
		} else {
			slog.Error("gagal memuat dashboard payroll", "err", err)
		}
	}
	if p.ScopeFor("report.hr") == rbac.ScopeAll && p.ScopeFor("report.payroll") == rbac.ScopeAll {
		if dirCard, err := s.repo.DirectorDashboard(ctx, now); err == nil {
			res.Director = dirCard
		} else {
			slog.Error("gagal memuat dashboard direktur", "err", err)
		}
	}
	return res, nil
}

func (s *Service) HRReport(ctx context.Context, scope rbac.ResolvedScope, year int) (*domain.HRReportResponse, error) {
	now := nowWIB()
	if year == 0 {
		year = now.Year()
	}
	if year < 2000 || year > 2100 {
		return nil, httpx.Validation(httpx.Detail{Field: "year", Issue: "Tahun laporan tidak valid"})
	}
	return s.repo.HRReport(ctx, scope, year, now)
}

func (s *Service) ExportHRReport(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, year int, format string) (*ExportFile, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "xlsx"
	}
	if format != "xlsx" && format != "pdf" {
		return nil, httpx.Validation(httpx.Detail{Field: "format", Issue: "Format harus xlsx atau pdf"})
	}
	rep, err := s.HRReport(ctx, scope, year)
	if err != nil {
		return nil, err
	}
	var out ExportFile
	if format == "pdf" {
		rows := make([][]pdfdoc.Cell, 0, len(rep.Departments))
		for _, d := range rep.Departments {
			rows = append(rows, []pdfdoc.Cell{
				{Text: d.DepartmentName, Bold: true},
				{Text: strconv.Itoa(d.ActiveCount)},
				{Text: strconv.Itoa(d.PermanentCount)},
				{Text: strconv.Itoa(d.PKWTCount)},
				{Text: strconv.Itoa(d.LateDaysMonth)},
				{Text: fmt.Sprintf("%.1f hr", d.LeaveDaysYear)},
			})
		}
		data, err := pdfdoc.RenderLandscape(pdfdoc.Report{
			Category:  "LAPORAN STRATEGIS SDM",
			Title:     fmt.Sprintf("Laporan HR & Komposisi Karyawan %d", rep.Year),
			Subtitle:  fmt.Sprintf("Masuk %d | Keluar %d | Turnover %.1f%% | PKWT Berakhir <=60h: %d", rep.JoinedThisYear, rep.ExitedThisYear, rep.TurnoverRatePct, len(rep.ExpiringContracts)),
			MetaRight: fmt.Sprintf("Tahun %d", rep.Year),
			KPIs: []pdfdoc.KPI{
				{Label: "Karyawan Aktif", Value: strconv.Itoa(rep.TotalActive), Tone: pdfdoc.ToneBrand},
				{Label: "Karyawan Tetap", Value: strconv.Itoa(rep.PermanentCount), Tone: pdfdoc.ToneSuccess},
				{Label: "Kontrak (PKWT)", Value: strconv.Itoa(rep.PKWTCount), Tone: pdfdoc.ToneInfo},
				{Label: "Turnover Rate", Value: fmt.Sprintf("%.1f%%", rep.TurnoverRatePct), Tone: pdfdoc.ToneWarning},
			},
			Columns: []pdfdoc.Column{
				{Header: "Departemen", Weight: 2.2, Align: "L"},
				{Header: "Aktif", Weight: 1.0, Align: "R"},
				{Header: "Tetap", Weight: 1.0, Align: "R"},
				{Header: "PKWT", Weight: 1.0, Align: "R"},
				{Header: "Telat Bln Ini", Weight: 1.2, Align: "R"},
				{Header: "Cuti Tahun Ini", Weight: 1.2, Align: "R"},
			},
			Rows:      rows,
			EmptyText: "Belum ada data karyawan aktif.",
		})
		if err != nil {
			return nil, err
		}
		out = ExportFile{Data: data, ContentType: "application/pdf", FileName: fmt.Sprintf("laporan-hr-%d.pdf", rep.Year)}
	} else {
		f := excelize.NewFile()
		defer f.Close()
		const s1 = "Departemen"
		f.SetSheetName("Sheet1", s1)
		for i, h := range []string{"Departemen", "Karyawan Aktif", "Tetap", "PKWT", "Telat Bulan Ini", "Total Hari Cuti Tahun Ini"} {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(s1, c, h)
		}
		for idx, d := range rep.Departments {
			r := idx + 2
			vals := []any{safeCell(d.DepartmentName), d.ActiveCount, d.PermanentCount, d.PKWTCount, d.LateDaysMonth, d.LeaveDaysYear}
			for ci, v := range vals {
				c, _ := excelize.CoordinatesToCellName(ci+1, r)
				_ = f.SetCellValue(s1, c, v)
			}
		}
		const s2 = "PKWT Berakhir"
		_, _ = f.NewSheet(s2)
		for i, h := range []string{"Kode", "Nama", "Departemen", "Jabatan", "Tanggal Berakhir", "Sisa Hari"} {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(s2, c, h)
		}
		for idx, ec := range rep.ExpiringContracts {
			r := idx + 2
			vals := []any{safeCell(ec.EmployeeCode), safeCell(ec.FullName), safeCell(ec.DepartmentName), safeCell(ec.PositionTitle), ec.EndDate, ec.DaysRemaining}
			for ci, v := range vals {
				c, _ := excelize.CoordinatesToCellName(ci+1, r)
				_ = f.SetCellValue(s2, c, v)
			}
		}
		var buf bytes.Buffer
		if err := f.Write(&buf); err != nil {
			return nil, err
		}
		out = ExportFile{
			Data:        buf.Bytes(),
			ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			FileName:    fmt.Sprintf("laporan-hr-%d.xlsx", rep.Year),
		}
	}

	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor, Action: "HR_REPORT_EXPORTED",
		EntityType: "REPORT", Severity: audit.SeverityInfo,
		NewValues: map[string]any{"year": rep.Year, "format": format},
	}); err != nil {
		slog.Error("gagal mencatat audit HR_REPORT_EXPORTED", "err", err)
	}
	return &out, nil
}

func (s *Service) PayrollReport(ctx context.Context, year int) (*domain.PayrollReportResponse, error) {
	if year == 0 {
		year = nowWIB().Year()
	}
	if year < 2000 || year > 2100 {
		return nil, httpx.Validation(httpx.Detail{Field: "year", Issue: "Tahun laporan tidak valid"})
	}
	return s.repo.PayrollReport(ctx, year)
}

func (s *Service) ExportPayrollReport(ctx context.Context, actor uuid.UUID, year int, format string) (*ExportFile, error) {
	format = strings.ToLower(strings.TrimSpace(format))
	if format == "" {
		format = "xlsx"
	}
	if format != "xlsx" && format != "pdf" {
		return nil, httpx.Validation(httpx.Detail{Field: "format", Issue: "Format harus xlsx atau pdf"})
	}
	rep, err := s.PayrollReport(ctx, year)
	if err != nil {
		return nil, err
	}
	var out ExportFile
	if format == "pdf" {
		rows := make([][]pdfdoc.Cell, 0, len(rep.TaxSummary))
		for _, r := range rep.TaxSummary {
			rows = append(rows, []pdfdoc.Cell{
				{Text: r.PeriodCode, Bold: true},
				{Text: r.PeriodName},
				{Text: r.Status},
				{Text: strconv.Itoa(r.EmployeeCount)},
				{Text: pdfdoc.FormatIDR(r.TotalPPh21)},
				{Text: pdfdoc.FormatIDR(r.BPJSEmp)},
				{Text: pdfdoc.FormatIDR(r.BPJSComp)},
			})
		}
		data, err := pdfdoc.RenderLandscape(pdfdoc.Report{
			Category:  "LAPORAN STRATEGIS PAYROLL",
			Title:     fmt.Sprintf("Rekapitulasi Biaya Payroll, BPJS & PPh 21 Tahun %d", rep.Year),
			Subtitle:  fmt.Sprintf("%d periode disetujui/terkunci", rep.PeriodCount),
			MetaRight: fmt.Sprintf("Tahun %d", rep.Year),
			KPIs: []pdfdoc.KPI{
				{Label: "Total Bruto", Value: pdfdoc.FormatIDR(rep.TotalGross), Tone: pdfdoc.ToneInfo},
				{Label: "Total Take Home Pay", Value: pdfdoc.FormatIDR(rep.TotalNet), Tone: pdfdoc.ToneSuccess},
				{Label: "Total PPh 21", Value: pdfdoc.FormatIDR(rep.TotalPPh21), Tone: pdfdoc.ToneWarning},
				{Label: "Total Biaya Perusahaan", Value: pdfdoc.FormatIDR(rep.TotalCompanyCost), Tone: pdfdoc.ToneBrand},
			},
			Columns: []pdfdoc.Column{
				{Header: "Periode", Weight: 1.0, Align: "L"},
				{Header: "Bulan", Weight: 1.5, Align: "L"},
				{Header: "Status", Weight: 1.0, Align: "C"},
				{Header: "Karyawan", Weight: 0.8, Align: "R"},
				{Header: "PPh 21", Weight: 1.4, Align: "R"},
				{Header: "BPJS Karyawan", Weight: 1.4, Align: "R"},
				{Header: "BPJS Perusahaan", Weight: 1.4, Align: "R"},
			},
			Rows:      rows,
			EmptyText: "Belum ada periode payroll pada tahun ini.",
		})
		if err != nil {
			return nil, err
		}
		out = ExportFile{Data: data, ContentType: "application/pdf", FileName: fmt.Sprintf("laporan-payroll-%d.pdf", rep.Year)}
	} else {
		f := excelize.NewFile()
		defer f.Close()
		const s1 = "Tren Bulanan"
		f.SetSheetName("Sheet1", s1)
		for i, h := range []string{"Periode", "Nama", "Status", "Karyawan", "Bruto", "Take Home Pay", "PPh 21", "Total Biaya Perusahaan"} {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(s1, c, h)
		}
		for idx, pt := range rep.Trend {
			r := idx + 2
			vals := []any{pt.PeriodCode, safeCell(pt.PeriodName), pt.Status, pt.TotalEmployees, pt.TotalGross, pt.TotalNet, pt.TotalPPh21, pt.TotalCompanyCost}
			for ci, v := range vals {
				c, _ := excelize.CoordinatesToCellName(ci+1, r)
				_ = f.SetCellValue(s1, c, v)
			}
		}
		const s2 = "Per Departemen"
		_, _ = f.NewSheet(s2)
		for i, h := range []string{"Departemen", "Karyawan", "Bruto", "Take Home Pay", "PPh 21", "Total Biaya Perusahaan"} {
			c, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(s2, c, h)
		}
		for idx, d := range rep.Departments {
			r := idx + 2
			vals := []any{safeCell(d.DepartmentName), d.EmployeeCount, d.TotalGross, d.TotalNet, d.TotalPPh21, d.TotalCompanyCost}
			for ci, v := range vals {
				c, _ := excelize.CoordinatesToCellName(ci+1, r)
				_ = f.SetCellValue(s2, c, v)
			}
		}
		var buf bytes.Buffer
		if err := f.Write(&buf); err != nil {
			return nil, err
		}
		out = ExportFile{
			Data:        buf.Bytes(),
			ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			FileName:    fmt.Sprintf("laporan-payroll-%d.xlsx", rep.Year),
		}
	}

	if err := s.repo.LogAudit(ctx, audit.Entry{
		ActorUserID: &actor, Action: "PAYROLL_REPORT_EXPORTED",
		EntityType: "REPORT", Severity: audit.SeverityHigh,
		NewValues: map[string]any{"year": rep.Year, "format": format},
	}); err != nil {
		slog.Error("gagal mencatat audit PAYROLL_REPORT_EXPORTED", "err", err)
	}
	return &out, nil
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
