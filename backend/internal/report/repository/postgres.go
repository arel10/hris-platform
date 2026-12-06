package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/report/domain"
)

type Postgres struct {
	pool  *pgxpool.Pool
	audit *audit.Logger
}

func NewPostgres(pool *pgxpool.Pool, auditLog *audit.Logger) *Postgres {
	return &Postgres{pool: pool, audit: auditLog}
}

func (r *Postgres) LogAudit(ctx context.Context, e audit.Entry) error {
	return r.audit.Log(ctx, r.pool, e)
}

func (r *Postgres) EmployeeDashboard(ctx context.Context, employeeID uuid.UUID, todayISO string, year int) (*domain.EmployeeDashboard, error) {
	out := &domain.EmployeeDashboard{TodayStatus: "NOT_CHECKED_IN"}

	// Status absensi hari ini
	var st string
	var ci, co *time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT status, check_in_at, check_out_at
		FROM attendance_records
		WHERE employee_id = $1 AND attendance_date = $2::date`, employeeID, todayISO).Scan(&st, &ci, &co)
	if err == nil {
		out.CheckInAt = ci
		out.CheckOutAt = co
		if co != nil {
			out.TodayStatus = "CHECKED_OUT"
		} else if ci != nil {
			out.TodayStatus = "CHECKED_IN"
		} else if st == "LEAVE" || st == "SICK" || st == "PERMIT" {
			out.TodayStatus = "LEAVE"
		}
	} else if errors.Is(err, pgx.ErrNoRows) {
		var isHol bool
		_ = r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM holidays WHERE holiday_date = $1::date)`, todayISO).Scan(&isHol)
		if isHol {
			out.TodayStatus = "HOLIDAY"
		}
	}

	// Sisa cuti tahunan tahun ini
	_ = r.pool.QueryRow(ctx, `
		SELECT COALESCE(lb.entitled_days - lb.used_days - lb.pending_days - lb.expired_days, 0)::float8
		FROM leave_balances lb
		JOIN leave_types lt ON lt.id = lb.leave_type_id
		WHERE lb.employee_id = $1 AND lb.year = $2 AND lt.code = 'ANNUAL'`, employeeID, year).Scan(&out.AnnualLeaveRemain)

	// Pengajuan aktif (cuti pending + koreksi pending + lembur pending)
	_ = r.pool.QueryRow(ctx, `
		SELECT (
			(SELECT COUNT(*) FROM leave_requests WHERE employee_id = $1 AND status IN ('PENDING_MANAGER','PENDING_HR','CANCEL_REQUESTED')) +
			(SELECT COUNT(*) FROM attendance_corrections WHERE employee_id = $1 AND status = 'PENDING') +
			(SELECT COUNT(*) FROM overtime_requests WHERE employee_id = $1 AND status = 'PENDING')
		)::int`, employeeID).Scan(&out.ActiveRequests)

	// Slip gaji terakhir
	var lp domain.LatestPayslipCard
	err = r.pool.QueryRow(ctx, `
		SELECT ps.id, pp.period_code, pp.name, to_char(pp.payment_date, 'YYYY-MM-DD'),
		       ROUND(pr.net_take_home_pay)::bigint
		FROM payslips ps
		JOIN payroll_records pr ON pr.id = ps.payroll_record_id
		JOIN payroll_periods pp ON pp.id = ps.payroll_period_id
		WHERE ps.employee_id = $1
		ORDER BY pp.period_code DESC LIMIT 1`, employeeID).Scan(
		&lp.ID, &lp.PeriodCode, &lp.PeriodName, &lp.PaymentDate, &lp.NetTakeHomePay)
	if err == nil {
		out.LatestPayslip = &lp
	}
	return out, nil
}

func (r *Postgres) ManagerDashboard(ctx context.Context, managerEmpID uuid.UUID, todayISO string) (*domain.ManagerDashboard, error) {
	out := &domain.ManagerDashboard{}
	err := r.pool.QueryRow(ctx, `
		WITH team AS (
			SELECT e.id
			FROM employees e
			JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
			WHERE ee.manager_id = $1 AND e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE')
		)
		SELECT
			(SELECT COUNT(*)::int FROM team),
			(SELECT COUNT(*)::int FROM attendance_records ar JOIN team t ON t.id = ar.employee_id WHERE ar.attendance_date = $2::date AND ar.status IN ('PRESENT','LATE')),
			(SELECT COUNT(*)::int FROM attendance_records ar JOIN team t ON t.id = ar.employee_id WHERE ar.attendance_date = $2::date AND ar.status = 'LATE'),
			(SELECT COUNT(*)::int FROM attendance_records ar JOIN team t ON t.id = ar.employee_id WHERE ar.attendance_date = $2::date AND ar.status IN ('LEAVE','SICK','PERMIT'))`,
		managerEmpID, todayISO).Scan(&out.TeamSize, &out.PresentToday, &out.LateToday, &out.OnLeaveToday)
	if err != nil {
		return nil, err
	}
	out.NotCheckedIn = max(out.TeamSize-out.PresentToday-out.OnLeaveToday, 0)
	_ = r.pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM approval_delegations
			WHERE delegator_employee_id = $1 AND is_active = true
			  AND start_date <= $2::date AND end_date >= $2::date
		)`, managerEmpID, todayISO).Scan(&out.ActiveDelegation)
	return out, nil
}

func (r *Postgres) HRDashboard(ctx context.Context, todayISO string) (*domain.HRDashboard, error) {
	out := &domain.HRDashboard{}
	err := r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE'))::int,
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE') AND ee.employment_type = 'PERMANENT')::int,
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE') AND ee.employment_type = 'PKWT')::int,
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION') AND ee.employment_type = 'PKWT' AND ee.effective_end_date BETWEEN $1::date AND ($1::date + INTERVAL '30 days'))::int
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current`, todayISO).Scan(
		&out.ActiveHeadcount, &out.PermanentCount, &out.PKWTCount, &out.ExpiringPKWT30d)
	if err != nil {
		return nil, err
	}
	_ = r.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*)::int FROM attendance_records WHERE attendance_date = $1::date AND status IN ('PRESENT','LATE')),
			(SELECT COUNT(*)::int FROM attendance_records WHERE requires_review = true AND reviewed_at IS NULL),
			(SELECT COUNT(*)::int FROM leave_requests WHERE status IN ('PENDING_HR','CANCEL_REQUESTED'))`,
		todayISO).Scan(&out.PresentToday, &out.PendingAnomalies, &out.PendingHRLeaves)
	if out.ActiveHeadcount > 0 {
		out.AttendanceRatePct = math.Round((float64(out.PresentToday)/float64(out.ActiveHeadcount))*1000) / 10
	}
	return out, nil
}

func (r *Postgres) PayrollDashboard(ctx context.Context) (*domain.PayrollDashboard, error) {
	out := &domain.PayrollDashboard{Trend: make([]domain.PayrollTrendPoint, 0)}

	// Periode paling baru
	var act domain.PayrollPeriodCard
	err := r.pool.QueryRow(ctx, `
		SELECT id, period_code, name, status, to_char(payment_date, 'YYYY-MM-DD'),
		       total_employees, ROUND(total_gross)::bigint, ROUND(total_net)::bigint, ROUND(total_company_cost)::bigint
		FROM payroll_periods ORDER BY period_code DESC LIMIT 1`).Scan(
		&act.ID, &act.PeriodCode, &act.Name, &act.Status, &act.PaymentDate,
		&act.TotalEmployees, &act.TotalGross, &act.TotalNet, &act.TotalCompanyCost)
	if err == nil {
		out.ActivePeriod = &act
		var prevNet int64
		if err2 := r.pool.QueryRow(ctx, `
			SELECT ROUND(total_net)::bigint FROM payroll_periods
			WHERE period_code < $1 AND status IN ('APPROVED','LOCKED') AND total_net > 0
			ORDER BY period_code DESC LIMIT 1`, act.PeriodCode).Scan(&prevNet); err2 == nil && prevNet > 0 && act.TotalNet > 0 {
			v := math.Round((float64(act.TotalNet-prevNet)/float64(prevNet))*10000) / 100
			out.VarianceNetPct = &v
		}
	}

	// Periode menunggu approval Director (status VERIFIED)
	var wait domain.PayrollPeriodCard
	if err := r.pool.QueryRow(ctx, `
		SELECT id, period_code, name, status, to_char(payment_date, 'YYYY-MM-DD'),
		       total_employees, ROUND(total_gross)::bigint, ROUND(total_net)::bigint, ROUND(total_company_cost)::bigint
		FROM payroll_periods WHERE status = 'VERIFIED' ORDER BY period_code DESC LIMIT 1`).Scan(
		&wait.ID, &wait.PeriodCode, &wait.Name, &wait.Status, &wait.PaymentDate,
		&wait.TotalEmployees, &wait.TotalGross, &wait.TotalNet, &wait.TotalCompanyCost); err == nil {
		out.AwaitingApproval = &wait
	}

	_ = r.pool.QueryRow(ctx, `SELECT COUNT(*)::int FROM payroll_adjustments WHERE status = 'PENDING'`).Scan(&out.PendingAdjustments)

	// Tren 6 periode terakhir (kronologis lama -> baru untuk grafik)
	rows, err := r.pool.Query(ctx, `
		SELECT period_code, name, status, total_employees,
		       ROUND(total_gross)::bigint, ROUND(total_net)::bigint,
		       COALESCE((SELECT SUM(ROUND(pph21_amount)) FROM payroll_records WHERE payroll_period_id = pp.id), 0)::bigint,
		       ROUND(total_company_cost)::bigint
		FROM payroll_periods pp
		WHERE status IN ('CALCULATED','VERIFIED','APPROVED','LOCKED')
		ORDER BY period_code DESC LIMIT 6`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tmp := make([]domain.PayrollTrendPoint, 0)
	for rows.Next() {
		var pt domain.PayrollTrendPoint
		if err := rows.Scan(&pt.PeriodCode, &pt.PeriodName, &pt.Status, &pt.TotalEmployees, &pt.TotalGross, &pt.TotalNet, &pt.TotalPPh21, &pt.TotalCompanyCost); err != nil {
			return nil, err
		}
		tmp = append(tmp, pt)
	}
	for _, pt := range slices.Backward(tmp) {
		out.Trend = append(out.Trend, pt)
	}
	return out, rows.Err()
}

func (r *Postgres) DirectorDashboard(ctx context.Context, today time.Time) (*domain.DirectorDashboard, error) {
	out := &domain.DirectorDashboard{}
	from12m := today.AddDate(-1, 0, 0).Format("2006-01-02")
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	todayISO := today.Format("2006-01-02")

	var activeCount, exited12m int
	_ = r.pool.QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE employment_status IN ('ACTIVE','PROBATION','ON_LEAVE'))::int,
			COUNT(*) FILTER (WHERE employment_status IN ('RESIGNED','TERMINATED','RETIRED') AND resign_date >= $1::date)::int
		FROM employees`, from12m).Scan(&activeCount, &exited12m)
	avgHeadcount := float64(activeCount) + float64(exited12m)/2.0
	if avgHeadcount > 0 {
		out.TurnoverRate12mPct = math.Round((float64(exited12m)/avgHeadcount)*1000) / 10
	}

	_ = r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(calculated_multiplier_hours), 0)::float8
		FROM overtime_requests
		WHERE status = 'APPROVED' AND overtime_date BETWEEN $1::date AND $2::date`,
		monthStart, todayISO).Scan(&out.OvertimeHoursMonth)

	return out, nil
}

// --- Laporan HR ---

func (r *Postgres) HRReport(ctx context.Context, scope rbac.ResolvedScope, year int, today time.Time) (*domain.HRReportResponse, error) {
	out := &domain.HRReportResponse{
		Year:              year,
		Departments:       make([]domain.HRDeptStat, 0),
		ExpiringContracts: make([]domain.ExpiringContract, 0),
		MonthlyMovement:   make([]domain.MonthlyMovementPoint, 0, 12),
	}

	// Fail-closed RBAC scope resolver untuk seluruh query Laporan HR (termasuk subquery keterlambatan & cuti).
	var empCond, deptWhere, lateScopeCond, leaveScopeCond, expWhere string
	args := []any{year}
	monthStart := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	monthEnd := time.Date(today.Year(), today.Month()+1, 0, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	deptArgs := []any{year, monthStart, monthEnd}
	todayISO := today.Format("2006-01-02")
	expArgs := []any{todayISO}

	switch scope.Type {
	case rbac.ScopeAll:
		empCond = "1=1"
		deptWhere = "1=1"
		lateScopeCond = "1=1"
		leaveScopeCond = "1=1"
		expWhere = "1=1"
	case rbac.ScopeDirectReports:
		if scope.EmployeeID == nil {
			return nil, httpx.ErrForbidden
		}
		empCond = "ee.manager_id = $2"
		args = append(args, *scope.EmployeeID)
		deptWhere = "ee.manager_id = $4"
		lateScopeCond = "ee2.manager_id = $4"
		leaveScopeCond = "ee3.manager_id = $4"
		deptArgs = append(deptArgs, *scope.EmployeeID)
		expWhere = "ee.manager_id = $2"
		expArgs = append(expArgs, *scope.EmployeeID)
	case rbac.ScopeDepartment:
		if scope.DepartmentID == nil {
			return nil, httpx.ErrForbidden
		}
		empCond = "ee.department_id = $2"
		args = append(args, *scope.DepartmentID)
		deptWhere = "ee.department_id = $4"
		lateScopeCond = "ee2.department_id = $4"
		leaveScopeCond = "ee3.department_id = $4"
		deptArgs = append(deptArgs, *scope.DepartmentID)
		expWhere = "ee.department_id = $2"
		expArgs = append(expArgs, *scope.DepartmentID)
	default:
		return nil, httpx.ErrForbidden
	}

	// KPI ringkasan
	err := r.pool.QueryRow(ctx, fmt.Sprintf(`
		SELECT
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE'))::int,
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE') AND ee.employment_type = 'PERMANENT')::int,
			COUNT(*) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE') AND ee.employment_type = 'PKWT')::int,
			COUNT(*) FILTER (WHERE EXTRACT(YEAR FROM e.join_date)::int = $1)::int,
			COUNT(*) FILTER (WHERE e.employment_status IN ('RESIGNED','TERMINATED','RETIRED') AND EXTRACT(YEAR FROM e.resign_date)::int = $1)::int
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		WHERE %s`, empCond), args...).Scan(
		&out.TotalActive, &out.PermanentCount, &out.PKWTCount, &out.JoinedThisYear, &out.ExitedThisYear)
	if err != nil {
		return nil, err
	}
	avgHC := float64(out.TotalActive) + float64(out.ExitedThisYear)/2.0
	if avgHC > 0 {
		out.TurnoverRatePct = math.Round((float64(out.ExitedThisYear)/avgHC)*1000) / 10
	}

	// Statistik per departemen (termasuk keterlambatan bulan ini & hari cuti tahun ini dengan filter scope konsisten)
	drows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT d.id, d.name,
		       COUNT(e.id) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE'))::int,
		       COUNT(e.id) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE') AND ee.employment_type = 'PERMANENT')::int,
		       COUNT(e.id) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE') AND ee.employment_type = 'PKWT')::int,
		       COALESCE((
		           SELECT COUNT(*)::int FROM attendance_records ar
		           JOIN employee_employments ee2 ON ee2.employee_id = ar.employee_id AND ee2.is_current
		           WHERE ee2.department_id = d.id AND %s AND ar.status = 'LATE'
		             AND ar.attendance_date BETWEEN $2::date AND $3::date
		       ), 0),
		       COALESCE((
		           SELECT SUM(lr.total_working_days)::float8 FROM leave_requests lr
		           JOIN employee_employments ee3 ON ee3.employee_id = lr.employee_id AND ee3.is_current
		           WHERE ee3.department_id = d.id AND %s AND lr.status = 'APPROVED'
		             AND EXTRACT(YEAR FROM lr.start_date)::int = $1
		       ), 0)
		FROM departments d
		LEFT JOIN employee_employments ee ON ee.department_id = d.id AND ee.is_current AND %s
		LEFT JOIN employees e ON e.id = ee.employee_id
		WHERE d.is_active = true
		GROUP BY d.id, d.name
		HAVING COUNT(e.id) FILTER (WHERE e.employment_status IN ('ACTIVE','PROBATION','ON_LEAVE')) > 0
		ORDER BY d.name ASC`, lateScopeCond, leaveScopeCond, deptWhere), deptArgs...)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	for drows.Next() {
		var ds domain.HRDeptStat
		if err := drows.Scan(&ds.DepartmentID, &ds.DepartmentName, &ds.ActiveCount, &ds.PermanentCount, &ds.PKWTCount, &ds.LateDaysMonth, &ds.LeaveDaysYear); err != nil {
			return nil, err
		}
		out.Departments = append(out.Departments, ds)
	}
	if err := drows.Err(); err != nil {
		return nil, err
	}

	// Kontrak PKWT berakhir <= 60 hari
	erows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT e.id, e.employee_code, e.full_name, COALESCE(d.name, ''), COALESCE(pos.title, ''),
		       to_char(ee.effective_end_date, 'YYYY-MM-DD'),
		       (ee.effective_end_date - $1::date)::int
		FROM employees e
		JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		LEFT JOIN departments d ON d.id = ee.department_id
		LEFT JOIN positions pos ON pos.id = ee.position_id
		WHERE e.employment_status IN ('ACTIVE','PROBATION')
		  AND ee.employment_type = 'PKWT'
		  AND ee.effective_end_date IS NOT NULL
		  AND ee.effective_end_date <= ($1::date + INTERVAL '60 days')
		  AND %s
		ORDER BY ee.effective_end_date ASC`, expWhere), expArgs...)
	if err != nil {
		return nil, err
	}
	defer erows.Close()
	for erows.Next() {
		var ec domain.ExpiringContract
		if err := erows.Scan(&ec.EmployeeID, &ec.EmployeeCode, &ec.FullName, &ec.DepartmentName, &ec.PositionTitle, &ec.EndDate, &ec.DaysRemaining); err != nil {
			return nil, err
		}
		out.ExpiringContracts = append(out.ExpiringContracts, ec)
	}
	if err := erows.Err(); err != nil {
		return nil, err
	}

	// Pergerakan bulanan (Joined vs Exited) untuk 12 bulan di tahun terpilih
	jMap := make(map[int]int)
	xMap := make(map[int]int)
	mrows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT EXTRACT(MONTH FROM e.join_date)::int, COUNT(*)::int
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		WHERE EXTRACT(YEAR FROM e.join_date)::int = $1 AND %s
		GROUP BY 1`, empCond), args...)
	if err != nil {
		return nil, err
	}
	for mrows.Next() {
		var m, c int
		if err := mrows.Scan(&m, &c); err != nil {
			mrows.Close()
			return nil, err
		}
		jMap[m] = c
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return nil, err
	}

	xrows, err := r.pool.Query(ctx, fmt.Sprintf(`
		SELECT EXTRACT(MONTH FROM e.resign_date)::int, COUNT(*)::int
		FROM employees e
		LEFT JOIN employee_employments ee ON ee.employee_id = e.id AND ee.is_current
		WHERE e.employment_status IN ('RESIGNED','TERMINATED','RETIRED')
		  AND EXTRACT(YEAR FROM e.resign_date)::int = $1 AND %s
		GROUP BY 1`, empCond), args...)
	if err != nil {
		return nil, err
	}
	for xrows.Next() {
		var m, c int
		if err := xrows.Scan(&m, &c); err != nil {
			xrows.Close()
			return nil, err
		}
		xMap[m] = c
	}
	xrows.Close()
	if err := xrows.Err(); err != nil {
		return nil, err
	}
	for m := 1; m <= 12; m++ {
		out.MonthlyMovement = append(out.MonthlyMovement, domain.MonthlyMovementPoint{
			Month:  fmt.Sprintf("%04d-%02d", year, m),
			Joined: jMap[m],
			Exited: xMap[m],
		})
	}
	return out, nil
}

// --- Laporan Payroll Strategis ---

func (r *Postgres) PayrollReport(ctx context.Context, year int) (*domain.PayrollReportResponse, error) {
	out := &domain.PayrollReportResponse{
		Year:        year,
		Trend:       make([]domain.PayrollTrendPoint, 0),
		Departments: make([]domain.PayrollDeptStat, 0),
		TaxSummary:  make([]domain.MonthlyTaxRow, 0),
	}
	yearPat := fmt.Sprintf("%04d-%%", year)

	// Hanya periode resmi (APPROVED / LOCKED) yang masuk ke total laporan keuangan, pajak, dan biaya departemen.
	rows, err := r.pool.Query(ctx, `
		SELECT pp.id, pp.period_code, pp.name, pp.status, pp.total_employees,
		       ROUND(pp.total_gross)::bigint, ROUND(pp.total_deductions)::bigint,
		       ROUND(pp.total_net)::bigint, ROUND(pp.total_company_cost)::bigint,
		       COALESCE((SELECT SUM(ROUND(pph21_amount)) FROM payroll_records WHERE payroll_period_id = pp.id), 0)::bigint,
		       COALESCE((
		           SELECT SUM(ROUND(pri.amount)) FROM payroll_record_items pri
		           JOIN payroll_records pr ON pr.id = pri.payroll_record_id
		           JOIN payroll_components pc ON pc.id = pri.component_id
		           WHERE pr.payroll_period_id = pp.id
		             AND pc.calculation_type = 'STATUTORY_BPJS' AND pc.category = 'DEDUCTION'
		       ), 0)::bigint,
		       COALESCE((
		           SELECT SUM(ROUND(pri.amount)) FROM payroll_record_items pri
		           JOIN payroll_records pr ON pr.id = pri.payroll_record_id
		           JOIN payroll_components pc ON pc.id = pri.component_id
		           WHERE pr.payroll_period_id = pp.id
		             AND pc.calculation_type = 'STATUTORY_BPJS' AND pc.category = 'COMPANY_CONTRIBUTION'
		       ), 0)::bigint
		FROM payroll_periods pp
		WHERE pp.period_code LIKE $1 AND pp.status IN ('APPROVED','LOCKED')
		ORDER BY pp.period_code ASC`, yearPat)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid uuid.UUID
		var code, name, status string
		var empCnt int
		var gross, ded, net, compCost, pph21, bpjsEmp, bpjsComp int64
		if err := rows.Scan(&pid, &code, &name, &status, &empCnt, &gross, &ded, &net, &compCost, &pph21, &bpjsEmp, &bpjsComp); err != nil {
			return nil, err
		}
		out.PeriodCount++
		out.TotalGross += gross
		out.TotalDeductions += ded
		out.TotalNet += net
		out.TotalPPh21 += pph21
		out.TotalBPJSEmp += bpjsEmp
		out.TotalBPJSComp += bpjsComp
		out.TotalCompanyCost += compCost

		out.Trend = append(out.Trend, domain.PayrollTrendPoint{
			PeriodCode: code, PeriodName: name, Status: status,
			TotalEmployees: empCnt, TotalGross: gross, TotalNet: net, TotalPPh21: pph21, TotalCompanyCost: compCost,
		})
		out.TaxSummary = append(out.TaxSummary, domain.MonthlyTaxRow{
			PeriodCode: code, PeriodName: name, Status: status,
			EmployeeCount: empCnt, TotalPPh21: pph21, BPJSEmp: bpjsEmp, BPJSComp: bpjsComp,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Distribusi biaya per departemen sepanjang tahun terpilih
	drows, err := r.pool.Query(ctx, `
		SELECT COALESCE(NULLIF(pr.employee_snapshot->>'department_name', ''), 'Tanpa Departemen') AS dept,
		       COUNT(DISTINCT pr.employee_id)::int,
		       COALESCE(SUM(ROUND(pr.gross_earnings)), 0)::bigint,
		       COALESCE(SUM(ROUND(pr.net_take_home_pay)), 0)::bigint,
		       COALESCE(SUM(ROUND(pr.pph21_amount)), 0)::bigint,
		       COALESCE(SUM(ROUND(pr.gross_earnings + pr.total_company_contributions)), 0)::bigint
		FROM payroll_records pr
		JOIN payroll_periods pp ON pp.id = pr.payroll_period_id
		WHERE pp.period_code LIKE $1 AND pp.status IN ('APPROVED','LOCKED')
		GROUP BY dept
		ORDER BY SUM(pr.gross_earnings + pr.total_company_contributions) DESC`, yearPat)
	if err != nil {
		return nil, err
	}
	defer drows.Close()
	for drows.Next() {
		var ds domain.PayrollDeptStat
		if err := drows.Scan(&ds.DepartmentName, &ds.EmployeeCount, &ds.TotalGross, &ds.TotalNet, &ds.TotalPPh21, &ds.TotalCompanyCost); err != nil {
			return nil, err
		}
		out.Departments = append(out.Departments, ds)
	}
	return out, drows.Err()
}
