package repository

import (
	"context"
	"fmt"
	"strings"

	"hris/internal/admin/domain"
	"hris/internal/httpx"
)

func (r *Postgres) ListAuditLogs(ctx context.Context, f domain.AuditFilter, page httpx.PageRequest) (domain.PageResult[domain.AuditLog], error) {
	where, args := buildAuditWhere(f)

	var total int
	if err := r.q.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs a`+where, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.AuditLog]{}, err
	}

	limitArg := len(args) + 1
	offsetArg := len(args) + 2
	args = append(args, page.PerPage, page.Offset())

	query := fmt.Sprintf(`
		SELECT a.id, a.actor_user_id, u.email, a.action, a.entity_type, a.entity_id, a.severity,
		       a.old_values, a.new_values, host(a.ip_address), a.user_agent, a.created_at
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.actor_user_id%s
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT $%d OFFSET $%d`, where, limitArg, offsetArg)

	rows, err := r.q.Query(ctx, query, args...)
	if err != nil {
		return domain.PageResult[domain.AuditLog]{}, err
	}
	defer rows.Close()

	items := []domain.AuditLog{}
	for rows.Next() {
		var d domain.AuditLog
		if err := rows.Scan(
			&d.ID, &d.ActorID, &d.ActorEmail, &d.Action, &d.EntityType, &d.EntityID, &d.Severity,
			&d.OldValues, &d.NewValues, &d.IP, &d.UserAgent, &d.CreatedAt,
		); err != nil {
			return domain.PageResult[domain.AuditLog]{}, err
		}
		items = append(items, d)
	}
	if err := rows.Err(); err != nil {
		return domain.PageResult[domain.AuditLog]{}, err
	}
	return domain.PageResult[domain.AuditLog]{Items: items, Total: total}, nil
}

func buildAuditWhere(f domain.AuditFilter) (string, []any) {
	var conds []string
	var args []any
	add := func(expr string, val any) {
		args = append(args, val)
		conds = append(conds, fmt.Sprintf(expr, len(args)))
	}

	if f.ActorUserID != nil {
		add("a.actor_user_id = $%d", *f.ActorUserID)
	}
	if f.EntityID != nil {
		add("a.entity_id = $%d", *f.EntityID)
	}
	if f.Action != "" {
		esc := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(f.Action)
		add(`a.action ILIKE $%d ESCAPE '\'`, "%"+esc+"%")
	}
	if f.EntityType != "" {
		add("a.entity_type = $%d", f.EntityType)
	}
	if f.Severity != "" {
		add("a.severity = $%d", f.Severity)
	}
	if f.From != nil {
		add("a.created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("a.created_at < $%d", *f.To)
	}
	if f.ExcludeSecurityDomains {
		conds = append(conds, "a.entity_type NOT IN ('USER','ROLE','AUTH','PERMISSION')")
	}
	if f.ExcludePayrollDomains {
		conds = append(conds, `a.entity_type NOT IN (
			'PAYROLL_PERIOD',
			'PAYROLL_COMPONENT',
			'EMPLOYEE_SALARY',
			'PAYROLL_ADJUSTMENT',
			'PAYSLIP'
		) AND a.action NOT IN (
			'PAYROLL_REPORT_EXPORTED',
			'PAYROLL_BANK_EXPORTED'
		)`)
	}
	if f.ExcludeHRDomains {
		conds = append(conds, `a.entity_type NOT IN (
			'LEAVE',
			'LEAVE_REQUEST',
			'LEAVE_TYPE',
			'LEAVE_BALANCE',
			'ATTENDANCE',
			'ATTENDANCE_RECORD',
			'ATTENDANCE_CORRECTION',
			'OVERTIME',
			'OVERTIME_REQUEST',
			'EMPLOYEE_DOCUMENT',
			'HOLIDAY',
			'WORK_SCHEDULE',
			'APPROVAL_DELEGATION'
		) AND a.action NOT IN (
			'HR_REPORT_EXPORTED'
		)`)
	}
	if f.ExcludeEmployeePII {
		conds = append(conds, `a.action NOT IN (
			'EMPLOYEE_UPDATED',
			'EMPLOYEE_PAYROLL_INFO_READ',
			'EMPLOYEE_PAYROLL_INFO_UPDATED',
			'EMPLOYEE_DOCUMENT_UPLOADED',
			'EMPLOYEE_DOCUMENT_DOWNLOADED',
			'EMPLOYEE_DOCUMENT_DELETED',
			'EMPLOYEE_STATUS_CHANGED'
		)`)
	}
	if f.EmployeeScope != nil {
		empCond, empArgs := f.EmployeeScope.SQLCondition("a.entity_id", len(args)+1)
		args = append(args, empArgs...)
		conds = append(conds, "(a.entity_type <> 'EMPLOYEE' OR ("+empCond+"))")
	}
	if len(conds) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}
