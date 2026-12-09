package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/pdfdoc"
	"hris/internal/rbac"
	"hris/internal/storage"
)

const staleCalculationTTL = 3 * time.Minute

// RecoverStaleCalculations memulihkan periode yang terjebak pada CALCULATING akibat crash/restart server sebelumnya.
func (s *Service) RecoverStaleCalculations(ctx context.Context) (int64, error) {
	return s.repo.RecoverStaleCalculatingPeriods(ctx, s.now().Add(-staleCalculationTTL))
}

func (s *Service) ListPeriods(ctx context.Context, year int) ([]domain.PayrollPeriod, error) {
	return s.repo.ListPeriods(ctx, year)
}

func (s *Service) GetPeriodDetail(ctx context.Context, id uuid.UUID) (*domain.PeriodDetailResponse, error) {
	p, err := s.repo.GetPeriodByID(ctx, id)
	if err != nil {
		return nil, mapErr(err, "")
	}
	res := &domain.PeriodDetailResponse{Period: *p}
	if prev, err := s.repo.GetPreviousPeriod(ctx, p.PeriodCode); err == nil && prev != nil && p.TotalNet > 0 && prev.TotalNet > 0 {
		dNet := p.TotalNet - prev.TotalNet
		dNetPct := math.Round((float64(dNet)/float64(prev.TotalNet))*10000) / 100
		dGross := p.TotalGross - prev.TotalGross
		dGrossPct := 0.0
		if prev.TotalGross > 0 {
			dGrossPct = math.Round((float64(dGross)/float64(prev.TotalGross))*10000) / 100
		}
		res.Variance = &domain.PeriodVariance{
			PreviousPeriodCode: prev.PeriodCode,
			PreviousTotalNet:   prev.TotalNet,
			PreviousTotalGross: prev.TotalGross,
			DeltaNet:           dNet,
			DeltaNetPct:        dNetPct,
			DeltaGross:         dGross,
			DeltaGrossPct:      dGrossPct,
			Flagged:            math.Abs(dNetPct) > 5.0 || math.Abs(dGrossPct) > 5.0,
		}
	}
	return res, nil
}

func (s *Service) CreatePeriod(ctx context.Context, actor uuid.UUID, in domain.CreatePeriodInput) (*domain.PayrollPeriod, error) {
	if d := domain.ValidateCreatePeriodInput(&in); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var created *domain.PayrollPeriod
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreatePeriod(ctx, actor, in)
		if err != nil {
			return mapErr(err, "Periode payroll "+in.PeriodCode+" sudah terdaftar")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_PERIOD_CREATED",
			EntityType: "PAYROLL_PERIOD", EntityID: &created.ID,
			NewValues: map[string]any{
				"period_code":           created.PeriodCode,
				"attendance_start_date": created.AttendanceStartDate,
				"attendance_end_date":   created.AttendanceEndDate,
				"payment_date":          created.PaymentDate,
			},
		})
	})
	return created, err
}

// StartCalculatePeriod memicu kalkulasi batch payroll di background worker dan langsung mengembalikan 202 Accepted.
// Pada lingkungan serverless (VERCEL=1 atau SYNC_PAYROLL_CALC=true), kalkulasi dijalankan sinkron sebelum membalas
// agar proses tidak terhenti ketika runtime membekukan goroutine pasca-response.
func (s *Service) StartCalculatePeriod(ctx context.Context, actor, periodID uuid.UUID) (*domain.PayrollPeriod, error) {
	if os.Getenv("VERCEL") == "1" || strings.EqualFold(os.Getenv("SYNC_PAYROLL_CALC"), "true") {
		return s.CalculatePeriodSync(ctx, actor, periodID)
	}
	staleBefore := s.now().Add(-staleCalculationTTL)
	var period *domain.PayrollPeriod
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		p, err := tx.GetPeriodByIDForUpdate(ctx, periodID)
		if err != nil {
			return mapErr(err, "")
		}
		switch p.Status {
		case domain.PeriodLocked:
			return domain.ErrPeriodLocked
		case domain.PeriodCalculating:
			if !p.UpdatedAt.Before(staleBefore) {
				return domain.ErrPeriodCalculating
			}
		case domain.PeriodApproved:
			return httpx.NewError(409, "INVALID_TRANSITION", "Periode sudah disetujui Director dan tidak dapat dihitung ulang")
		}
		if err := tx.SetPeriodCalculating(ctx, periodID, staleBefore); err != nil {
			return mapErr(err, "")
		}
		p.Status = domain.PeriodCalculating
		period = p
		return nil
	})
	if err != nil {
		return nil, mapErr(err, "")
	}

	s.wg.Go(func() {
		defer func() {
			if r := recover(); r != nil {
				slog.Error("panic pada worker kalkulasi payroll", "period_id", periodID, "panic", r)
				_ = s.repo.SetPeriodCalculationFailed(context.Background(), periodID, fmt.Sprintf("kesalahan internal worker: %v", r))
			}
		}()
		jobCtx, cancel := context.WithTimeout(s.bgCtx, 2*time.Minute)
		defer cancel()
		if _, err := s.executeCalculation(jobCtx, actor, periodID); err != nil {
			// Jangan reset status ke DRAFT jika worker lain sedang memegang advisory lock!
			if errors.Is(err, domain.ErrPeriodCalculating) {
				slog.Warn("kalkulasi payroll dilewati karena worker lain masih berjalan", "period_id", periodID)
				return
			}
			slog.Error("kalkulasi batch payroll gagal", "period_id", periodID, "err", err)
			_ = s.repo.SetPeriodCalculationFailed(context.Background(), periodID, err.Error())
		}
	})

	return period, nil
}

// CalculatePeriodSync menjalankan kalkulasi batch secara sinkron (digunakan oleh seeder & unit test deterministik).
func (s *Service) CalculatePeriodSync(ctx context.Context, actor, periodID uuid.UUID) (*domain.PayrollPeriod, error) {
	staleBefore := s.now().Add(-staleCalculationTTL)
	if err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		p, err := tx.GetPeriodByIDForUpdate(ctx, periodID)
		if err != nil {
			return err
		}
		switch p.Status {
		case domain.PeriodLocked:
			return domain.ErrPeriodLocked
		case domain.PeriodCalculating:
			if !p.UpdatedAt.Before(staleBefore) {
				return domain.ErrPeriodCalculating
			}
		case domain.PeriodApproved:
			return domain.ErrInvalidTransition
		}
		return tx.SetPeriodCalculating(ctx, periodID, staleBefore)
	}); err != nil {
		return nil, mapErr(err, "")
	}
	res, err := s.executeCalculation(ctx, actor, periodID)
	if err != nil {
		if !errors.Is(err, domain.ErrPeriodCalculating) {
			_ = s.repo.SetPeriodCalculationFailed(ctx, periodID, err.Error())
		}
		return nil, mapErr(err, "")
	}
	return res, nil
}

func (s *Service) executeCalculation(ctx context.Context, actor, periodID uuid.UUID) (*domain.PayrollPeriod, error) {
	var finalized *domain.PayrollPeriod
	locked, err := s.repo.WithAdvisoryLock(ctx, periodLockID(periodID), func(c context.Context) error {
		p, err := s.repo.GetPeriodByID(c, periodID)
		if err != nil {
			return err
		}
		attStart, err := time.Parse("2006-01-02", p.AttendanceStartDate)
		if err != nil {
			return err
		}
		attEnd, err := time.Parse("2006-01-02", p.AttendanceEndDate)
		if err != nil {
			return err
		}

		// Kumpulkan seluruh bahan batch dalam 6 query ringan (tanpa N+1 untuk 500+ karyawan!).
		workDays, err := s.repo.GetDefaultWorkDays(c)
		if err != nil {
			return err
		}
		holidays, err := s.repo.ListHolidayDatesBetween(c, p.AttendanceStartDate, p.AttendanceEndDate)
		if err != nil {
			return err
		}
		components, err := s.repo.ListComponents(c, true)
		if err != nil {
			return err
		}
		employees, err := s.repo.ListEligibleEmployeesForPeriod(c, p.AttendanceStartDate, p.AttendanceEndDate)
		if err != nil {
			return err
		}
		if len(employees) == 0 {
			return domain.ErrEmptyPeriod
		}
		salariesByEmp, err := s.repo.ListActiveSalaryComponentsAsOf(c, p.AttendanceEndDate)
		if err != nil {
			return err
		}
		metricsByEmp, err := s.repo.AggregatePeriodMetrics(c, p.AttendanceStartDate, p.AttendanceEndDate, 0)
		if err != nil {
			return err
		}
		adjsByEmp, _, err := s.repo.ListPendingAdjustmentsForPeriod(c, periodID)
		if err != nil {
			return err
		}

		needPriorTax := strings.HasSuffix(p.PeriodCode, "-12")
		if !needPriorTax {
			for _, emp := range employees {
				if emp.ResignDate != nil && *emp.ResignDate != "" {
					if rd, err := time.Parse("2006-01-02", *emp.ResignDate); err == nil && !rd.Before(attStart) && !rd.After(attEnd) {
						needPriorTax = true
						break
					}
				}
			}
		}
		var ytdByEmp map[uuid.UUID]domain.PriorYearTaxSummary
		if needPriorTax {
			if yTime, err := time.Parse("2006-01", p.PeriodCode); err == nil {
				ytdByEmp, err = s.repo.ListPriorYearTaxSummaries(c, yTime.Year(), p.PeriodCode)
				if err != nil {
					return err
				}
			}
		}

		records := make([]domain.PayrollRecord, 0, len(employees))
		for _, emp := range employees {
			met := metricsByEmp[emp.EmployeeID]
			out := domain.CalculateEmployeePayroll(domain.EmployeeCalcInput{
				Snapshot:         emp,
				SalaryItems:      salariesByEmp[emp.EmployeeID],
				MasterComponents: components,
				Adjustments:      adjsByEmp[emp.EmployeeID],
				AttendanceStart:  attStart,
				AttendanceEnd:    attEnd,
				PeriodCode:       p.PeriodCode,
				WorkDays:         workDays,
				Holidays:         holidays,
				PresentDays:      met.PresentDays,
				PaidLeaveDays:    met.PaidLeaveDays,
				UnpaidLeaveDays:  met.UnpaidLeaveDays,
				AbsentDays:       met.AbsentDays,
				LateMinutes:      met.LateMinutes,
				OvertimeHours:    met.OvertimeHours,
				PriorYearTax:     ytdByEmp[emp.EmployeeID],
			})
			records = append(records, domain.PayrollRecord{
				PayrollPeriodID:           periodID,
				EmployeeID:                emp.EmployeeID,
				EmployeeSnapshot:          emp,
				WorkingDays:               out.WorkingDays,
				PresentDays:               out.PresentDays,
				PaidLeaveDays:             out.PaidLeaveDays,
				UnpaidLeaveDays:           out.UnpaidLeaveDays,
				AbsentDays:                out.AbsentDays,
				LateMinutes:               out.LateMinutes,
				OvertimeMultiplierHours:   out.OvertimeMultiplierHours,
				ProrataFactor:             out.ProrataFactor,
				GrossEarnings:             out.GrossEarnings,
				TaxableGross:              out.TaxableGross,
				TotalDeductions:           out.TotalDeductions,
				TotalCompanyContributions: out.TotalCompanyContributions,
				PPh21Amount:               out.PPh21Amount,
				TaxAllowance:              out.TaxAllowance,
				TaxMethod:                 out.TaxMethod,
				NetTakeHomePay:            out.NetTakeHomePay,
				Items:                     out.Items,
			})
		}

		return s.repo.WithTx(c, func(tx domain.Repository) error {
			var err error
			finalized, err = tx.FinalizePeriodCalculation(c, periodID, records)
			if err != nil {
				return err
			}
			return tx.LogAudit(c, audit.Entry{
				ActorUserID: &actor, Action: "PAYROLL_CALCULATED",
				EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
				Severity: audit.SeverityHigh,
				NewValues: map[string]any{
					"period_code":     finalized.PeriodCode,
					"total_employees": finalized.TotalEmployees,
					"total_gross":     finalized.TotalGross,
					"total_net":       finalized.TotalNet,
				},
			})
		})
	})
	if err != nil {
		return nil, err
	}
	if !locked {
		return nil, domain.ErrPeriodCalculating
	}
	return finalized, nil
}

// VerifyPeriod memindahkan status CALCULATED -> VERIFIED oleh Finance.
func (s *Service) VerifyPeriod(ctx context.Context, principal *rbac.Principal, periodID uuid.UUID, notes string) (*domain.PayrollPeriod, error) {
	notes = strings.TrimSpace(notes)
	var updated *domain.PayrollPeriod
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		p, err := tx.GetPeriodByIDForUpdate(ctx, periodID)
		if err != nil {
			return mapErr(err, "")
		}
		if p.Status != domain.PeriodCalculated {
			return httpx.NewError(409, "INVALID_TRANSITION", "Hanya periode berstatus Terhitung (CALCULATED) yang dapat diverifikasi")
		}
		if p.TotalEmployees <= 0 {
			return domain.ErrEmptyPeriod
		}
		shortfallCodes, err := tx.ListShortfallEmployeeCodes(ctx, periodID)
		if err != nil {
			return err
		}
		if len(shortfallCodes) > 0 {
			return httpx.NewError(422, "NEGATIVE_THP_SHORTFALL",
				fmt.Sprintf("Terdapat %d karyawan dengan total potongan melebihi pendapatan bruto (%s). Selesaikan via adjustment sebelum verifikasi.",
					len(shortfallCodes), strings.Join(shortfallCodes, ", ")))
		}
		updated, err = tx.UpdatePeriodVerified(ctx, periodID, principal.UserID, notes)
		if err != nil {
			return mapErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &principal.UserID, Action: "PAYROLL_VERIFIED",
			EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
			Severity: audit.SeverityHigh,
			NewValues: map[string]any{
				"period_code":     updated.PeriodCode,
				"total_employees": updated.TotalEmployees,
				"total_net":       updated.TotalNet,
				"notes":           notes,
			},
		})
	})
	return updated, mapErr(err, "")
}

// ApprovePeriod memproses persetujuan Director (APPROVED) atau pengembalian revisi (REJECTED -> CALCULATED).
// Menegakkan Segregation of Duties: verifikator Finance tidak boleh menjadi approver (kecuali Super Admin).
func (s *Service) ApprovePeriod(ctx context.Context, principal *rbac.Principal, periodID uuid.UUID, in domain.PeriodDecisionInput) (*domain.PayrollPeriod, error) {
	dec := strings.ToUpper(strings.TrimSpace(in.Decision))
	if dec == "" {
		dec = "APPROVED"
	}
	notes := strings.TrimSpace(in.Notes)
	if dec != "APPROVED" && dec != "REJECTED" {
		return nil, httpx.Validation(httpx.Detail{Field: "decision", Issue: "Keputusan harus APPROVED atau REJECTED"})
	}
	if dec == "REJECTED" && len(notes) < 5 {
		return nil, httpx.Validation(httpx.Detail{Field: "notes", Issue: "Catatan revisi wajib diisi minimal 5 karakter saat mengembalikan payroll"})
	}

	var updated *domain.PayrollPeriod
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		p, err := tx.GetPeriodByIDForUpdate(ctx, periodID)
		if err != nil {
			return mapErr(err, "")
		}
		if p.Status != domain.PeriodVerified {
			return httpx.NewError(409, "INVALID_TRANSITION", "Hanya periode berstatus Terverifikasi (VERIFIED) yang dapat disetujui atau dikembalikan")
		}
		if dec == "APPROVED" && p.VerifiedBy != nil && *p.VerifiedBy == principal.UserID && !principal.Can("system.manage") {
			return domain.ErrSelfApproval
		}

		if dec == "REJECTED" {
			updated, err = tx.UpdatePeriodRejectedToCalculated(ctx, periodID, notes)
			if err != nil {
				return mapErr(err, "")
			}
			return tx.LogAudit(ctx, audit.Entry{
				ActorUserID: &principal.UserID, Action: "PAYROLL_REJECTED",
				EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
				Severity: audit.SeverityHigh,
				NewValues: map[string]any{"period_code": updated.PeriodCode, "notes": notes},
			})
		}

		updated, err = tx.UpdatePeriodApproved(ctx, periodID, principal.UserID, notes)
		if err != nil {
			return mapErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &principal.UserID, Action: "PAYROLL_APPROVED",
			EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
			Severity: audit.SeverityHigh,
			NewValues: map[string]any{
				"period_code": updated.PeriodCode,
				"total_net":   updated.TotalNet,
				"notes":       notes,
			},
		})
	})
	return updated, mapErr(err, "")
}

// LockPeriod mengunci periode secara permanen (immutable), menerbitkan PDF slip gaji + SHA-256 checksum
// secara paralel (bounded worker pool + advisory lock anti double-upload), menandai adjustments terhitung,
// dan mengirim notifikasi email ke karyawan.
func (s *Service) LockPeriod(ctx context.Context, principal *rbac.Principal, periodID uuid.UUID) (*domain.PayrollPeriod, error) {
	var lockedPeriod *domain.PayrollPeriod
	var records []domain.PayrollRecord

	acquired, err := s.repo.WithAdvisoryLock(ctx, periodLockID(periodID), func(c context.Context) error {
		period, err := s.repo.GetPeriodByID(c, periodID)
		if err != nil {
			return mapErr(err, "")
		}
		if period.Status == domain.PeriodLocked {
			return mapErr(domain.ErrPeriodLocked, "")
		}
		if period.Status != domain.PeriodApproved {
			return httpx.NewError(409, "INVALID_TRANSITION", "Periode harus disetujui Director (APPROVED) sebelum dapat dikunci permanen")
		}

		records, err = s.repo.ListAllRecordsWithItems(c, periodID)
		if err != nil {
			return err
		}
		if len(records) == 0 {
			return mapErr(domain.ErrEmptyPeriod, "")
		}

		publishedAt := s.now().UTC()
		cleanYM := strings.ReplaceAll(period.PeriodCode, "-", "")
		slips := make([]domain.Payslip, len(records))

		var (
			mu           sync.Mutex
			uploadedKeys []string
			firstErr     error
		)
		uploadCtx, cancelUploads := context.WithCancel(c)
		defer cancelUploads()

		sem := make(chan struct{}, 8)
		var wg sync.WaitGroup

		for idx, rec := range records {
			if uploadCtx.Err() != nil {
				break
			}
			sem <- struct{}{}
			wg.Add(1)
			go func(i int, r domain.PayrollRecord) {
				defer wg.Done()
				defer func() { <-sem }()
				if uploadCtx.Err() != nil {
					return
				}
				slipID, err := uuid.NewV7()
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
						cancelUploads()
					}
					mu.Unlock()
					return
				}
				slipNo := fmt.Sprintf("PAY/%s/%s", cleanYM, r.EmployeeSnapshot.EmployeeCode)
				pdfData, checksum, err := renderPayslipBytes(*period, r, slipNo, publishedAt)
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("render slip gaji %s: %w", r.EmployeeSnapshot.EmployeeCode, err)
						cancelUploads()
					}
					mu.Unlock()
					return
				}
				key := fmt.Sprintf("payslips/%s/%s.pdf", period.PeriodCode, slipID.String())
				if err := s.store.Put(uploadCtx, key, pdfData, "application/pdf"); err != nil {
					if errors.Is(err, storage.ErrNotConfigured) {
						key = ""
					} else {
						slog.Error("gagal mengunggah PDF slip gaji ke S3", "employee_code", r.EmployeeSnapshot.EmployeeCode, "err", err)
						mu.Lock()
						if firstErr == nil {
							firstErr = httpx.NewError(503, "STORAGE_UNAVAILABLE", "Gagal menyimpan file PDF slip gaji ke penyimpanan privat.")
							cancelUploads()
						}
						mu.Unlock()
						return
					}
				} else {
					mu.Lock()
					uploadedKeys = append(uploadedKeys, key)
					mu.Unlock()
				}
				slips[i] = domain.Payslip{
					ID:              slipID,
					PayrollRecordID: r.ID,
					PayrollPeriodID: periodID,
					EmployeeID:      r.EmployeeID,
					PayslipNumber:   slipNo,
					PDFStorageKey:   key,
					ChecksumSHA256:  checksum,
					PublishedAt:     publishedAt,
				}
			}(idx, rec)
		}
		wg.Wait()

		if firstErr != nil {
			s.cleanupStorageKeys(uploadedKeys)
			return firstErr
		}

		err = s.repo.WithTx(c, func(tx domain.Repository) error {
			p, err := tx.GetPeriodByIDForUpdate(c, periodID)
			if err != nil {
				return err
			}
			if p.Status == domain.PeriodLocked {
				return domain.ErrPeriodLocked
			}
			if p.Status != domain.PeriodApproved {
				return domain.ErrInvalidTransition
			}
			var closedAdj int
			lockedPeriod, closedAdj, err = tx.LockPeriodAndInsertPayslips(c, periodID, principal.UserID, p.ApprovedBy, slips)
			if err != nil {
				return err
			}
			return tx.LogAudit(c, audit.Entry{
				ActorUserID: &principal.UserID, Action: "PAYROLL_LOCKED",
				EntityType: "PAYROLL_PERIOD", EntityID: &periodID,
				Severity: audit.SeverityHigh,
				NewValues: map[string]any{
					"period_code":        lockedPeriod.PeriodCode,
					"payslips_published": len(slips),
					"total_net":          lockedPeriod.TotalNet,
					"adjustments_closed": closedAdj,
				},
			})
		})
		if err != nil {
			s.cleanupStorageKeys(uploadedKeys)
			return mapErr(err, "")
		}
		return nil
	})
	if err != nil {
		return nil, mapErr(err, "")
	}
	if !acquired {
		return nil, httpx.NewError(409, "PERIOD_BUSY", "Proses penguncian atau kalkulasi untuk periode ini sedang berlangsung")
	}

	// Notifikasi email best-effort ke karyawan bahwa slip gaji telah terbit.
	for _, rec := range records {
		if rec.EmployeeSnapshot.Email == "" {
			continue
		}
		s.notifyAsync(
			rec.EmployeeSnapshot.Email,
			fmt.Sprintf("Slip Gaji %s Telah Terbit", lockedPeriod.Name),
			fmt.Sprintf("Halo %s,\n\nSlip gaji periode %s (Tanggal Pembayaran: %s) telah diterbitkan secara resmi.\nSilakan unduh slip gaji Anda melalui tautan berikut:\n\n%s\n\nDokumen ini bersifat rahasia.\nRanah HRIS\n",
				rec.EmployeeSnapshot.FullName, lockedPeriod.Name, formatDateID(lockedPeriod.PaymentDate), s.appLink("/payroll/payslips")),
		)
	}

	return lockedPeriod, nil
}

func (s *Service) cleanupStorageKeys(keys []string) {
	if len(keys) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, k := range keys {
		_ = s.store.Delete(ctx, k)
	}
}

func (s *Service) ListRecords(ctx context.Context, periodID uuid.UUID, f domain.RecordFilter, p httpx.PageRequest) ([]domain.PayrollRecord, int, error) {
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	return s.repo.ListRecords(ctx, periodID, f, p)
}

func (s *Service) GetRecordDetail(ctx context.Context, periodID, recordID uuid.UUID) (*domain.PayrollRecord, error) {
	rec, err := s.repo.GetRecordDetail(ctx, periodID, recordID)
	if err != nil {
		return nil, mapErr(err, "")
	}
	return rec, nil
}

func renderPayslipBytes(period domain.PayrollPeriod, rec domain.PayrollRecord, slipNo string, printedAt time.Time) ([]byte, string, error) {
	var earnings, deductions, company []pdfdoc.PayslipItem
	for _, it := range rec.Items {
		item := pdfdoc.PayslipItem{Name: it.ComponentName, Note: it.FormulaNote, Amount: it.Amount}
		switch it.Category {
		case domain.CatEarning:
			earnings = append(earnings, item)
		case domain.CatDeduction:
			deductions = append(deductions, item)
		case domain.CatCompanyContribution:
			company = append(company, item)
		case domain.CatAdjustment:
			if it.Amount >= 0 {
				earnings = append(earnings, item)
			} else {
				item.Amount = -item.Amount
				deductions = append(deductions, item)
			}
		}
	}

	bankMasked := "-"
	if rec.EmployeeSnapshot.BankName != "" || rec.EmployeeSnapshot.AccountNumberLast4 != "" {
		bankMasked = strings.TrimSpace(rec.EmployeeSnapshot.BankName + " **** " + rec.EmployeeSnapshot.AccountNumberLast4)
	}

	// Hitung hash deterministik atas data slip agar referensi verifikasi konsisten di dalam PDF & tabel payslips.
	refHash := sha256.Sum256(fmt.Appendf(nil, "%s|%s|%d|%d|%d",
		slipNo, rec.EmployeeID.String(), rec.GrossEarnings, rec.TotalDeductions, rec.NetTakeHomePay))
	refStr := hex.EncodeToString(refHash[:])[:12]

	data, err := pdfdoc.RenderPayslip(pdfdoc.Payslip{
		PayslipNumber:   slipNo,
		PeriodLabel:     period.Name,
		PeriodCode:      period.PeriodCode,
		CutoffRange:     formatDateID(period.AttendanceStartDate) + " - " + formatDateID(period.AttendanceEndDate),
		PaymentDate:     formatDateID(period.PaymentDate),
		EmployeeName:    rec.EmployeeSnapshot.FullName,
		EmployeeCode:    rec.EmployeeSnapshot.EmployeeCode,
		DepartmentName:  rec.EmployeeSnapshot.DepartmentName,
		PositionTitle:   rec.EmployeeSnapshot.PositionTitle,
		EmploymentType:  rec.EmployeeSnapshot.EmploymentType,
		PTKPStatus:      rec.EmployeeSnapshot.PTKPStatus,
		TaxMethod:       rec.TaxMethod,
		BankMasked:      bankMasked,
		WorkingDays:     rec.WorkingDays,
		PresentDays:     rec.PresentDays,
		PaidLeaveDays:   rec.PaidLeaveDays,
		UnpaidLeaveDays: rec.UnpaidLeaveDays,
		AbsentDays:      rec.AbsentDays,
		OvertimeHours:   rec.OvertimeMultiplierHours,
		Earnings:        earnings,
		Deductions:      deductions,
		CompanyItems:    company,
		TotalEarnings:   rec.GrossEarnings,
		TotalDeductions: rec.TotalDeductions,
		NetTakeHomePay:  rec.NetTakeHomePay,
		VerificationRef: refStr,
		PrintedAt:       printedAt,
	})
	if err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(data)
	return data, hex.EncodeToString(sum[:]), nil
}
