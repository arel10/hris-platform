package repository

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/employee/domain"
)

var _ domain.PDPRepository = (*Postgres)(nil)

func (r *Postgres) ListPrivacyConsents(ctx context.Context, userID uuid.UUID) ([]domain.PDPPrivacyConsent, error) {
	rows, err := r.q.Query(ctx, `SELECT COALESCE(new_values->>'version', ''),
		COALESCE(new_values->>'accepted_at', to_char(created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'))
		FROM audit_logs
		WHERE action = 'PRIVACY_NOTICE_ACCEPTED' AND entity_type = 'USER' AND entity_id = $1
		ORDER BY created_at DESC LIMIT 20`, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := make([]domain.PDPPrivacyConsent, 0)
	for rows.Next() {
		var c domain.PDPPrivacyConsent
		if err := rows.Scan(&c.Version, &c.AcceptedAt); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, c)
	}
	return out, mapErr(rows.Err())
}

func (r *Postgres) GetAttendanceSummary(ctx context.Context, employeeID uuid.UUID) (domain.PDPAttendanceSummary, error) {
	var s domain.PDPAttendanceSummary
	var first, last *time.Time
	err := r.q.QueryRow(ctx, `SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE status = 'PRESENT'),
		COUNT(*) FILTER (WHERE status = 'LATE'),
		COUNT(*) FILTER (WHERE status = 'LEAVE'),
		COUNT(*) FILTER (WHERE status = 'SICK'),
		MIN(attendance_date),
		MAX(attendance_date)
		FROM attendance_records WHERE employee_id = $1`, employeeID).
		Scan(&s.TotalRecords, &s.PresentDays, &s.LateDays, &s.LeaveDays, &s.SickDays, &first, &last)
	if err != nil {
		return s, mapErr(err)
	}
	if first != nil {
		v := first.Format(domain.DateLayout)
		s.FirstAttendanceOn = &v
	}
	if last != nil {
		v := last.Format(domain.DateLayout)
		s.LastAttendanceOn = &v
	}
	return s, nil
}

func (r *Postgres) ListLeaveBalancesForPDP(ctx context.Context, employeeID uuid.UUID) ([]domain.PDPLeaveBalance, error) {
	rows, err := r.q.Query(ctx, `SELECT lb.year, lt.code, lt.name,
		lb.entitled_days::double precision, lb.used_days::double precision,
		lb.pending_days::double precision, lb.expired_days::double precision
		FROM leave_balances lb
		JOIN leave_types lt ON lt.id = lb.leave_type_id
		WHERE lb.employee_id = $1
		ORDER BY lb.year DESC, lt.code ASC`, employeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := make([]domain.PDPLeaveBalance, 0)
	for rows.Next() {
		var b domain.PDPLeaveBalance
		if err := rows.Scan(&b.Year, &b.LeaveTypeCode, &b.LeaveTypeName, &b.EntitledDays, &b.UsedDays, &b.PendingDays, &b.ExpiredDays); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, b)
	}
	return out, mapErr(rows.Err())
}

func (r *Postgres) ListLeaveRequestsForPDP(ctx context.Context, employeeID uuid.UUID) ([]domain.PDPLeaveRequest, error) {
	rows, err := r.q.Query(ctx, `SELECT lr.id, lt.code, lt.name, lr.start_date, lr.end_date,
		lr.total_working_days::double precision, lr.status, lr.reason, lr.created_at
		FROM leave_requests lr
		JOIN leave_types lt ON lt.id = lr.leave_type_id
		WHERE lr.employee_id = $1
		ORDER BY lr.start_date DESC, lr.created_at DESC LIMIT 200`, employeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := make([]domain.PDPLeaveRequest, 0)
	for rows.Next() {
		var it domain.PDPLeaveRequest
		var start, end, created time.Time
		if err := rows.Scan(&it.ID, &it.LeaveTypeCode, &it.LeaveTypeName, &start, &end, &it.TotalWorkingDays, &it.Status, &it.Reason, &created); err != nil {
			return nil, mapErr(err)
		}
		it.StartDate = start.Format(domain.DateLayout)
		it.EndDate = end.Format(domain.DateLayout)
		it.CreatedAt = created.UTC().Format(time.RFC3339)
		out = append(out, it)
	}
	return out, mapErr(rows.Err())
}

func (r *Postgres) ListOvertimeRequestsForPDP(ctx context.Context, employeeID uuid.UUID) ([]domain.PDPOvertimeRequest, error) {
	rows, err := r.q.Query(ctx, `SELECT id, overtime_date, day_type, planned_minutes, approved_minutes,
		calculated_multiplier_hours::double precision, status, reason, created_at
		FROM overtime_requests
		WHERE employee_id = $1
		ORDER BY overtime_date DESC, created_at DESC LIMIT 200`, employeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := make([]domain.PDPOvertimeRequest, 0)
	for rows.Next() {
		var it domain.PDPOvertimeRequest
		var dt, created time.Time
		if err := rows.Scan(&it.ID, &dt, &it.DayType, &it.PlannedMinutes, &it.ApprovedMinutes, &it.MultiplierHours, &it.Status, &it.Reason, &created); err != nil {
			return nil, mapErr(err)
		}
		it.OvertimeDate = dt.Format(domain.DateLayout)
		it.CreatedAt = created.UTC().Format(time.RFC3339)
		out = append(out, it)
	}
	return out, mapErr(rows.Err())
}

func (r *Postgres) ListPublishedPayslipsForPDP(ctx context.Context, employeeID uuid.UUID, includeAmounts bool) ([]domain.PDPPayslipSummary, error) {
	rows, err := r.q.Query(ctx, `SELECT ps.payslip_number, pp.period_code, pp.name, pp.payment_date, ps.published_at,
		pr.gross_earnings::double precision, pr.pph21_amount::double precision, pr.net_take_home_pay::double precision
		FROM payslips ps
		JOIN payroll_periods pp ON pp.id = ps.payroll_period_id
		JOIN payroll_records pr ON pr.id = ps.payroll_record_id
		WHERE ps.employee_id = $1
		ORDER BY pp.period_code DESC LIMIT 240`, employeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	defer rows.Close()
	out := make([]domain.PDPPayslipSummary, 0)
	for rows.Next() {
		var it domain.PDPPayslipSummary
		var payDate, pubAt time.Time
		var gross, pph21, net float64
		if err := rows.Scan(&it.PayslipNumber, &it.PeriodCode, &it.PeriodName, &payDate, &pubAt, &gross, &pph21, &net); err != nil {
			return nil, mapErr(err)
		}
		it.PaymentDate = payDate.Format(domain.DateLayout)
		it.PublishedAt = pubAt.UTC().Format(time.RFC3339)
		if includeAmounts {
			g, p, n := gross, pph21, net
			it.GrossEarnings = &g
			it.PPh21Amount = &p
			it.NetTakeHomePay = &n
		}
		out = append(out, it)
	}
	return out, mapErr(rows.Err())
}

func (r *Postgres) LockEmployeeForAnonymize(ctx context.Context, employeeID uuid.UUID) (*domain.AnonymizeTarget, error) {
	var t domain.AnonymizeTarget
	err := r.q.QueryRow(ctx, `SELECT e.id, e.user_id, e.employee_code, e.employment_status, e.resign_date, e.updated_at, u.disabled_reason
		FROM employees e
		JOIN users u ON u.id = e.user_id
		WHERE e.id = $1 FOR UPDATE OF e, u`, employeeID).
		Scan(&t.EmployeeID, &t.UserID, &t.EmployeeCode, &t.EmploymentStatus, &t.ResignDate, &t.UpdatedAt, &t.DisabledReason)
	if err != nil {
		return nil, mapErr(err)
	}
	return &t, nil
}

func (r *Postgres) ScrubEmployeePII(ctx context.Context, target domain.AnonymizeTarget) (*domain.AnonymizeDBResult, error) {
	res := &domain.AnonymizeDBResult{}

	// 1. Kumpulkan seluruh storage key dokumen privat sebelum dihapus.
	docRows, err := r.q.Query(ctx, `SELECT storage_key FROM employee_documents
		WHERE employee_id = $1 AND storage_key <> ''`, target.EmployeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	for docRows.Next() {
		var k string
		if err := docRows.Scan(&k); err != nil {
			docRows.Close()
			return nil, mapErr(err)
		}
		if strings.TrimSpace(k) != "" {
			res.DocumentKeys = append(res.DocumentKeys, k)
		}
	}
	docRows.Close()
	if err := docRows.Err(); err != nil {
		return nil, mapErr(err)
	}

	// 2. Kumpulkan seluruh storage key selfie absensi.
	selfieRows, err := r.q.Query(ctx, `SELECT COALESCE(check_in_selfie_key, ''), COALESCE(check_out_selfie_key, '')
		FROM attendance_records
		WHERE employee_id = $1 AND (check_in_selfie_key IS NOT NULL OR check_out_selfie_key IS NOT NULL)`, target.EmployeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	for selfieRows.Next() {
		var inKey, outKey string
		if err := selfieRows.Scan(&inKey, &outKey); err != nil {
			selfieRows.Close()
			return nil, mapErr(err)
		}
		if strings.TrimSpace(inKey) != "" {
			res.SelfieKeys = append(res.SelfieKeys, inKey)
		}
		if strings.TrimSpace(outKey) != "" {
			res.SelfieKeys = append(res.SelfieKeys, outKey)
		}
	}
	selfieRows.Close()
	if err := selfieRows.Err(); err != nil {
		return nil, mapErr(err)
	}

	// 3. Kumpulkan lampiran cuti & koreksi presensi (di bucket dokumen).
	attRows, err := r.q.Query(ctx, `SELECT attachment_key FROM leave_requests WHERE employee_id = $1 AND attachment_key IS NOT NULL AND attachment_key <> ''
		UNION ALL
		SELECT attachment_key FROM attendance_corrections WHERE employee_id = $1 AND attachment_key IS NOT NULL AND attachment_key <> ''`, target.EmployeeID)
	if err != nil {
		return nil, mapErr(err)
	}
	for attRows.Next() {
		var k string
		if err := attRows.Scan(&k); err != nil {
			attRows.Close()
			return nil, mapErr(err)
		}
		if strings.TrimSpace(k) != "" {
			res.AttachmentKeys = append(res.AttachmentKeys, k)
		}
	}
	attRows.Close()
	if err := attRows.Err(); err != nil {
		return nil, mapErr(err)
	}

	anonName := "Anonim (" + target.EmployeeCode + ")"
	anonEmail := "anon-" + strings.ToLower(target.UserID.String()) + "@anonymized.local"

	// 4. Hapus PII pada tabel employees (tetap mempertahankan employee_code & relasi FK ledger payroll/absensi).
	if _, err := r.q.Exec(ctx, `UPDATE employees SET
		full_name = $2,
		national_id_enc = NULL,
		national_id_hash = NULL,
		personal_email = NULL,
		phone_number = '',
		birth_date = NULL,
		gender = NULL,
		marital_status = NULL,
		address = '',
		emergency_contact_name = '',
		emergency_contact_phone = '',
		updated_at = NOW()
		WHERE id = $1`, target.EmployeeID, anonName); err != nil {
		return nil, mapErr(err)
	}

	// 5. Hapus rekening bank & profil pajak/BPJS (nilai historis pembukuan tetap aman & immutable pada payroll_records).
	if _, err := r.q.Exec(ctx, `DELETE FROM employee_bank_accounts WHERE employee_id = $1`, target.EmployeeID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := r.q.Exec(ctx, `DELETE FROM employee_tax_profiles WHERE employee_id = $1`, target.EmployeeID); err != nil {
		return nil, mapErr(err)
	}

	// 6. Redact & tandai terhapus seluruh dokumen privat, selfie presensi, dan lampiran.
	if _, err := r.q.Exec(ctx, `UPDATE employee_documents
		SET deleted_at = COALESCE(deleted_at, NOW()), file_name = '[REDACTED]', storage_key = ''
		WHERE employee_id = $1`, target.EmployeeID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := r.q.Exec(ctx, `UPDATE attendance_records
		SET check_in_selfie_key = NULL, check_out_selfie_key = NULL,
		    check_in_notes = '', check_out_notes = '', user_agent = '', client_ip = NULL, updated_at = NOW()
		WHERE employee_id = $1`, target.EmployeeID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := r.q.Exec(ctx, `UPDATE leave_requests
		SET attachment_key = NULL, attachment_name = '', updated_at = NOW()
		WHERE employee_id = $1 AND (attachment_key IS NOT NULL OR attachment_name <> '')`, target.EmployeeID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := r.q.Exec(ctx, `UPDATE attendance_corrections
		SET attachment_key = NULL, attachment_name = '', updated_at = NOW()
		WHERE employee_id = $1 AND (attachment_key IS NOT NULL OR attachment_name <> '')`, target.EmployeeID); err != nil {
		return nil, mapErr(err)
	}

	// 7. Nonaktifkan & anonimkan akun pengguna serta cabut seluruh sesi aktif.
	if _, err := r.q.Exec(ctx, `UPDATE users SET
		status = 'DISABLED',
		disabled_reason = 'PDP_ANONYMIZED',
		full_name = $2,
		email = $3,
		password_hash = NULL,
		activation_token_hash = NULL,
		activation_expires_at = NULL,
		totp_secret_enc = NULL,
		totp_enabled = false,
		recovery_codes_hash = NULL,
		token_version = token_version + 1,
		updated_at = NOW()
		WHERE id = $1`, target.UserID, anonName, anonEmail); err != nil {
		return nil, mapErr(err)
	}
	if _, err := r.q.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW()
		WHERE user_id = $1 AND revoked_at IS NULL`, target.UserID); err != nil {
		return nil, mapErr(err)
	}

	return res, nil
}
