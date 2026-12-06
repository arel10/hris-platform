package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/leave/domain"
	"hris/internal/rbac"
)

func (s *Service) ensureEmployeeAnnualBalance(
	ctx context.Context, tx domain.Repository, emp *domain.EmployeeContext, annualType *domain.LeaveType, year int, createdBy *uuid.UUID,
) (*domain.LeaveBalance, error) {
	entitled := domain.ComputeAnnualEntitlement(
		emp.JoinDate, year, annualType.DefaultAnnualQuota, annualType.MinTenureMonths, annualType.ProrataEnabled, s.nowWIB(),
	)
	note := fmt.Sprintf("Akrual otomatis hak cuti tahunan %d", year)
	if annualType.ProrataEnabled {
		note += " (mode prorata)"
	}
	bal, err := tx.GetOrCreateBalanceForUpdate(ctx, emp.EmployeeID, annualType.ID, year, entitled, createdBy, note)
	if err != nil {
		return nil, err
	}
	// Re-evaluasi otomatis bila saldo sempat diinisialisasi 0 (mis. karyawan baru melewati 12 bln masa kerja atau HR mengaktifkan prorata)
	// dan belum pernah menerima akrual/penyesuaian/hangus sebelumnya.
	if bal.EntitledDays == 0 && entitled > 0 {
		hasPrior, err := tx.HasManualOrAccrualLedger(ctx, bal.ID)
		if err != nil {
			return nil, err
		}
		if !hasPrior {
			bal, err = tx.UpdateBalanceTotals(ctx, bal.ID, entitled, bal.UsedDays, bal.PendingDays, bal.ExpiredDays)
			if err != nil {
				return nil, err
			}
			if _, err := tx.AppendLedger(ctx, bal.ID, nil, nil, domain.LedgerAccrual, entitled, note, createdBy); err != nil {
				return nil, err
			}
		}
	}
	return bal, nil
}

func (s *Service) ensureAnnualBalancesIfMissing(ctx context.Context, year int, scope rbac.ResolvedScope, employeeID *uuid.UUID) error {
	annualType, err := s.repo.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		return err
	}
	// Query tunggal ter-scope untuk hanya karyawan aktif di dalam scope yang belum memiliki baris leave_balances tahun ini.
	missing, err := s.repo.ListMissingBalanceEmployees(ctx, scope, employeeID, annualType.ID, year)
	if err != nil || len(missing) == 0 {
		return err
	}
	return s.repo.WithTx(ctx, func(tx domain.Repository) error {
		for i := range missing {
			if _, err := s.ensureEmployeeAnnualBalance(ctx, tx, &missing[i], annualType, year, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) ListBalances(ctx context.Context, scope rbac.ResolvedScope, f domain.BalanceFilter) ([]domain.LeaveBalance, error) {
	curYear := s.nowWIB().Year()
	if f.Year == 0 {
		f.Year = curYear
	}
	if f.Year < 2000 || f.Year > 2100 {
		return nil, httpx.Validation(httpx.Detail{Field: "year", Issue: "Tahun tidak valid"})
	}
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	if f.Year == curYear {
		if err := s.ensureAnnualBalancesIfMissing(ctx, f.Year, scope, f.EmployeeID); err != nil {
			return nil, err
		}
	}
	return s.repo.ListBalances(ctx, scope, f)
}

func (s *Service) ListLedger(ctx context.Context, scope rbac.ResolvedScope, balanceID uuid.UUID) (*domain.LeaveBalance, []domain.LeaveLedgerEntry, error) {
	bal, err := s.repo.GetBalanceByIDScoped(ctx, scope, balanceID)
	if err != nil {
		return nil, nil, mapRepoErr(err, "")
	}
	entries, err := s.repo.ListLedgerByBalance(ctx, bal.ID)
	if err != nil {
		return nil, nil, err
	}
	return bal, entries, nil
}

func (s *Service) AdjustBalance(ctx context.Context, principal *rbac.Principal, in domain.AdjustBalanceInput) (*domain.LeaveBalance, error) {
	actor := principal.UserID
	in.Notes = strings.TrimSpace(in.Notes)
	var d []httpx.Detail
	if in.EmployeeID == uuid.Nil {
		d = append(d, httpx.Detail{Field: "employee_id", Issue: "Karyawan wajib dipilih"})
	}
	if in.Year == 0 {
		in.Year = s.nowWIB().Year()
	}
	if in.Year < 2000 || in.Year > 2100 {
		d = append(d, httpx.Detail{Field: "year", Issue: "Tahun tidak valid"})
	}
	in.DeltaDays = domain.Round2(in.DeltaDays)
	if in.DeltaDays == 0 || in.DeltaDays < -60 || in.DeltaDays > 60 {
		d = append(d, httpx.Detail{Field: "delta_days", Issue: "Nilai penyesuaian harus antara -60 hingga +60 hari (tidak boleh 0)"})
	}
	if utf8.RuneCountInString(in.Notes) < 3 || utf8.RuneCountInString(in.Notes) > 500 {
		d = append(d, httpx.Detail{Field: "notes", Issue: "Catatan penyesuaian saldo wajib diisi (3–500 karakter)"})
	}
	if len(d) > 0 {
		return nil, httpx.Validation(d...)
	}

	var updated *domain.LeaveBalance
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		emp, err := tx.GetEmployeeContextByID(ctx, in.EmployeeID)
		if err != nil {
			return mapRepoErr(err, "")
		}
		// Segregation of Duties: cegah HR menyesuaikan saldo cutinya sendiri (kecuali Super Admin).
		if emp.UserID != nil && *emp.UserID == actor && principal.RoleCode != "SUPER_ADMIN" {
			return mapRepoErr(domain.ErrSelfApproval, "")
		}
		var lt *domain.LeaveType
		if in.LeaveTypeID != uuid.Nil {
			lt, err = tx.GetLeaveTypeByID(ctx, in.LeaveTypeID)
		} else {
			lt, err = tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
		}
		if err != nil {
			return mapRepoErr(err, "")
		}

		var bal *domain.LeaveBalance
		if lt.Code == domain.AnnualLeaveCode {
			bal, err = s.ensureEmployeeAnnualBalance(ctx, tx, emp, lt, in.Year, &actor)
		} else {
			bal, err = tx.GetOrCreateBalanceForUpdate(ctx, emp.EmployeeID, lt.ID, in.Year, lt.DefaultAnnualQuota, &actor, "Inisialisasi saldo "+lt.Name)
		}
		if err != nil {
			return err
		}

		newEntitled := domain.Round2(bal.EntitledDays + in.DeltaDays)
		minNeeded := domain.Round2(bal.UsedDays + bal.PendingDays + bal.ExpiredDays)
		if newEntitled < minNeeded {
			return httpx.Validation(httpx.Detail{
				Field: "delta_days",
				Issue: fmt.Sprintf("Penyesuaian menyebabkan saldo negatif (hak baru %.2f < terpakai+pending+hangus %.2f)", newEntitled, minNeeded),
			})
		}

		updated, err = tx.UpdateBalanceTotals(ctx, bal.ID, newEntitled, bal.UsedDays, bal.PendingDays, bal.ExpiredDays)
		if err != nil {
			return err
		}
		if _, err := tx.AppendLedger(ctx, bal.ID, nil, nil, domain.LedgerManualAdjustment, in.DeltaDays, in.Notes, &actor); err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "LEAVE_BALANCE_ADJUSTED",
			EntityType: "LEAVE_BALANCE", EntityID: &bal.ID, Severity: audit.SeverityHigh,
			OldValues: map[string]any{"entitled_days": bal.EntitledDays, "remaining_days": bal.RemainingDays},
			NewValues: map[string]any{
				"employee_id": emp.EmployeeID.String(), "year": in.Year,
				"delta_days": in.DeltaDays, "entitled_days": updated.EntitledDays,
				"remaining_days": updated.RemainingDays, "notes": in.Notes,
			},
		})
	})
	return updated, err
}

// ApplyJointLeave memotong saldo cuti tahunan 1 hari secara idempoten untuk Cuti Bersama (holidays.deducts_annual_leave = true),
// dengan dukungan daftar pengecualian karyawan yang tetap bekerja.
func (s *Service) ApplyJointLeave(ctx context.Context, actor uuid.UUID, in domain.ApplyJointLeaveInput) (*domain.JointLeaveResult, error) {
	if in.HolidayID == uuid.Nil {
		return nil, httpx.Validation(httpx.Detail{Field: "holiday_id", Issue: "Hari libur Cuti Bersama wajib dipilih"})
	}
	in.Notes = strings.TrimSpace(in.Notes)
	excluded := make(map[uuid.UUID]bool, len(in.ExcludedEmployeeIDs))
	for _, id := range in.ExcludedEmployeeIDs {
		excluded[id] = true
	}

	var res domain.JointLeaveResult
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		hol, err := tx.GetHolidayByID(ctx, in.HolidayID)
		if err != nil {
			return mapRepoErr(err, "")
		}
		if !hol.DeductsAnnualLeave {
			return mapRepoErr(domain.ErrJointLeaveNotDeductible, "")
		}
		holTime, err := time.Parse("2006-01-02", hol.HolidayDate)
		if err != nil {
			return err
		}
		year := holTime.Year()

		annualType, err := tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
		if err != nil {
			return mapRepoErr(err, "")
		}
		emps, err := tx.ListActiveEmployeesForBalance(ctx)
		if err != nil {
			return err
		}

		res = domain.JointLeaveResult{
			HolidayID:   hol.ID,
			HolidayDate: hol.HolidayDate,
			HolidayName: hol.Name,
		}
		note := fmt.Sprintf("Potongan Cuti Bersama: %s (%s)", hol.Name, hol.HolidayDate)
		if in.Notes != "" {
			note += " — " + in.Notes
		}

		for i := range emps {
			emp := emps[i]
			if excluded[emp.EmployeeID] {
				res.SkippedCount++
				continue
			}
			bal, err := s.ensureEmployeeAnnualBalance(ctx, tx, &emp, annualType, year, &actor)
			if err != nil {
				return err
			}
			already, err := tx.HasJointLeaveLedger(ctx, bal.ID, hol.ID)
			if err != nil {
				return err
			}
			if already {
				res.SkippedCount++
				continue
			}
			avail := domain.Round2(bal.EntitledDays - bal.UsedDays - bal.PendingDays - bal.ExpiredDays)
			if avail <= 0 {
				res.SkippedCount++
				continue
			}
			deduct := 1.0
			if avail < deduct {
				deduct = avail
			}
			if _, err := tx.UpdateBalanceTotals(ctx, bal.ID, bal.EntitledDays, domain.Round2(bal.UsedDays+deduct), bal.PendingDays, bal.ExpiredDays); err != nil {
				return err
			}
			holID := hol.ID
			if _, err := tx.AppendLedger(ctx, bal.ID, nil, &holID, domain.LedgerJointLeave, -deduct, note, &actor); err != nil {
				return err
			}
			res.DeductedCount++
		}

		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "LEAVE_JOINT_LEAVE_APPLIED",
			EntityType: "LEAVE_BALANCE", EntityID: &hol.ID, Severity: audit.SeverityHigh,
			NewValues: map[string]any{
				"holiday_date": hol.HolidayDate, "holiday_name": hol.Name,
				"deducted_count": res.DeductedCount, "skipped_count": res.SkippedCount,
				"excluded_count": len(excluded),
			},
		})
	})
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// RunYearEnd menghanguskan sisa cuti tahunan tahun (newYear-1) tanpa carry-over (entry EXPIRED)
// dan menginisialisasi jatah cuti tahunan untuk newYear (entry ACCRUAL).
func (s *Service) RunYearEnd(ctx context.Context, actor *uuid.UUID, newYear int) (*domain.YearEndResult, error) {
	if newYear == 0 {
		newYear = s.nowWIB().Year()
	}
	if newYear < 2001 || newYear > 2100 {
		return nil, httpx.Validation(httpx.Detail{Field: "new_year", Issue: "Tahun tujuan tidak valid"})
	}
	prevYear := newYear - 1
	res := &domain.YearEndResult{ExpiredYear: prevYear, NewYear: newYear}

	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		// Tolak tutup tahun jika masih ada pengajuan cuti tahunan yang menggantung pada tahun lama (mencegah zombie balance).
		hasPending, err := tx.HasPendingBalanceInYear(ctx, prevYear)
		if err != nil {
			return err
		}
		if hasPending {
			return httpx.NewError(409, "PENDING_LEAVES_EXIST",
				fmt.Sprintf("Masih terdapat pengajuan cuti tahunan yang menunggu persetujuan pada tahun %d; selesaikan seluruh approval sebelum tutup tahun", prevYear))
		}
		toExpire, err := tx.ListBalancesToExpire(ctx, prevYear)
		if err != nil {
			return err
		}
		for _, b := range toExpire {
			locked, err := tx.GetOrCreateBalanceForUpdate(ctx, b.EmployeeID, b.LeaveTypeID, prevYear, b.EntitledDays, actor, "")
			if err != nil {
				return err
			}
			rem := domain.Round2(locked.EntitledDays - locked.UsedDays - locked.PendingDays - locked.ExpiredDays)
			if rem <= 0 {
				continue
			}
			if _, err := tx.UpdateBalanceTotals(ctx, locked.ID, locked.EntitledDays, locked.UsedDays, locked.PendingDays, domain.Round2(locked.ExpiredDays+rem)); err != nil {
				return err
			}
			if _, err := tx.AppendLedger(ctx, locked.ID, nil, nil, domain.LedgerExpired, -rem, fmt.Sprintf("Hangus akhir tahun %d (no carry-over)", prevYear), actor); err != nil {
				return err
			}
			res.ExpiredBalances++
		}

		annualType, err := tx.GetLeaveTypeByCode(ctx, domain.AnnualLeaveCode)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if annualType != nil {
			emps, err := tx.ListActiveEmployeesForBalance(ctx)
			if err != nil {
				return err
			}
			existing, err := tx.ListBalances(ctx, rbac.ResolvedScope{Type: rbac.ScopeAll}, domain.BalanceFilter{Year: newYear})
			if err != nil {
				return err
			}
			has := make(map[uuid.UUID]bool, len(existing))
			for _, b := range existing {
				if b.LeaveTypeID == annualType.ID {
					has[b.EmployeeID] = true
				}
			}
			for i := range emps {
				if has[emps[i].EmployeeID] {
					continue
				}
				if _, err := s.ensureEmployeeAnnualBalance(ctx, tx, &emps[i], annualType, newYear, actor); err != nil {
					return err
				}
				res.AccruedBalances++
			}
		}

		if res.ExpiredBalances > 0 || res.AccruedBalances > 0 || actor != nil {
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: actor, Action: "LEAVE_YEAR_END_PROCESSED",
				EntityType: "LEAVE_BALANCE", Severity: audit.SeverityHigh,
				NewValues: map[string]any{
					"expired_year": res.ExpiredYear, "expired_balances": res.ExpiredBalances,
					"new_year": res.NewYear, "accrued_balances": res.AccruedBalances,
				},
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
