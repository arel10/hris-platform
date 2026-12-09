package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/storage"
)

// PDPExportActor menjelaskan hak akses pemanggil saat mengekspor salinan data pribadi.
type PDPExportActor struct {
	UserID            uuid.UUID
	CanManageEmployee bool // pemegang employee.document.manage=ALL (HR / Super Admin)
	CanReadPayrollAll bool // pemegang payroll.read=ALL (Super Admin / Finance / Director)
}

// ExportPDPMe mengekspor salinan data pribadi lengkap milik pengguna yang sedang login.
func (s *Service) ExportPDPMe(ctx context.Context, actor PDPExportActor) (*domain.PDPExport, error) {
	empID, err := s.repo.EmployeeIDByUser(ctx, actor.UserID)
	if err != nil {
		return nil, translate(err)
	}
	return s.ExportPDP(ctx, actor, empID)
}

// ExportPDP mengekspor seluruh salinan data pribadi karyawan sesuai hak akses subjek data UU PDP No. 27/2022.
// Diizinkan hanya untuk karyawan itu sendiri atau pengelola data HR/Super Admin (employee.document.manage=ALL).
func (s *Service) ExportPDP(ctx context.Context, actor PDPExportActor, employeeID uuid.UUID) (*domain.PDPExport, error) {
	pdpRepo, ok := s.repo.(domain.PDPRepository)
	if !ok {
		return nil, httpx.NewError(http.StatusNotImplemented, "UNSUPPORTED", "Fitur ekspor UU PDP belum didukung oleh repository ini.")
	}

	var selfEmpID uuid.UUID
	if eid, err := s.repo.EmployeeIDByUser(ctx, actor.UserID); err == nil {
		selfEmpID = eid
	}
	isSelf := selfEmpID != uuid.Nil && selfEmpID == employeeID
	if !isSelf && !actor.CanManageEmployee {
		return nil, httpx.ErrForbidden
	}

	detail, err := s.repo.Get(ctx, rbac.ResolvedScope{Type: rbac.ScopeAll}, employeeID)
	if err != nil {
		return nil, translate(err)
	}

	var nikPlain *string
	if len(detail.NationalIDEnc) > 0 {
		v, decErr := s.decrypt(detail.ID, "national_id", detail.NationalIDEnc)
		if decErr != nil {
			return nil, decErr
		}
		nikPlain = &v
	}

	employments, err := s.repo.ListEmployments(ctx, employeeID)
	if err != nil {
		return nil, translate(err)
	}
	bankTax, err := s.readBankTax(ctx, employeeID)
	if err != nil {
		return nil, err
	}
	docs, err := s.repo.ListDocuments(ctx, employeeID)
	if err != nil {
		return nil, translate(err)
	}
	consents, err := pdpRepo.ListPrivacyConsents(ctx, detail.UserID)
	if err != nil {
		return nil, translate(err)
	}
	attSummary, err := pdpRepo.GetAttendanceSummary(ctx, employeeID)
	if err != nil {
		return nil, translate(err)
	}
	leaveBalances, err := pdpRepo.ListLeaveBalancesForPDP(ctx, employeeID)
	if err != nil {
		return nil, translate(err)
	}
	leaveRequests, err := pdpRepo.ListLeaveRequestsForPDP(ctx, employeeID)
	if err != nil {
		return nil, translate(err)
	}
	overtimes, err := pdpRepo.ListOvertimeRequestsForPDP(ctx, employeeID)
	if err != nil {
		return nil, translate(err)
	}

	// Jangan izinkan HR membaca nominal THP karyawan lain lewat jalur ekspor PDP (menjaga SoD payroll.read=LIMITED).
	includeFinancial := isSelf || actor.CanReadPayrollAll
	payslips, err := pdpRepo.ListPublishedPayslipsForPDP(ctx, employeeID, includeFinancial)
	if err != nil {
		return nil, translate(err)
	}

	if err := s.record(ctx, s.repo, actor.UserID, "EMPLOYEE_PDP_EXPORTED", employeeID, audit.SeverityHigh, nil, map[string]any{
		"self_request":       isSelf,
		"financial_included": includeFinancial,
		"document_count":     len(docs),
		"payslip_count":      len(payslips),
	}); err != nil {
		slog.Error("gagal mencatat audit EMPLOYEE_PDP_EXPORTED", "err", err, "employee_id", employeeID)
	}

	return &domain.PDPExport{
		SchemaVersion:     "ranah-pdp-export/v1",
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
		RegulationRef:     "UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (Hak Akses & Portabilitas Subjek Data)",
		FinancialIncluded: includeFinancial,
		Profile: domain.PDPExportProfile{
			EmployeeID:            detail.ID,
			UserID:                detail.UserID,
			EmployeeCode:          detail.EmployeeCode,
			FullName:              detail.FullName,
			WorkEmail:             detail.Email,
			UserStatus:            detail.UserStatus,
			NationalID:            nikPlain,
			PersonalEmail:         detail.PersonalEmail,
			PhoneNumber:           detail.PhoneNumber,
			BirthDate:             detail.BirthDate,
			Gender:                detail.Gender,
			MaritalStatus:         detail.MaritalStatus,
			Address:               detail.Address,
			EmergencyContactName:  detail.EmergencyContactName,
			EmergencyContactPhone: detail.EmergencyContactPhone,
			JoinDate:              detail.JoinDate,
			ResignDate:            detail.ResignDate,
			EmploymentStatus:      detail.EmploymentStatus,
		},
		PrivacyConsents:   consents,
		Employments:       employments,
		BankTax:           bankTax,
		Documents:         docs,
		AttendanceSummary: attSummary,
		LeaveBalances:     leaveBalances,
		LeaveRequests:     leaveRequests,
		OvertimeRequests:  overtimes,
		PublishedPayslips: payslips,
	}, nil
}

// AnonymizePII menghapus seluruh PII karyawan non-aktif secara permanen sesuai hak penghapusan UU PDP
// sambil mempertahankan integritas ledger finansial payroll yang bersifat immutable (UU KUP 10 tahun).
func (s *Service) AnonymizePII(ctx context.Context, actorUserID *uuid.UUID, employeeID uuid.UUID, in domain.AnonymizeInput) (*domain.AnonymizeResult, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	if _, ok := s.repo.(domain.PDPRepository); !ok {
		return nil, httpx.NewError(http.StatusNotImplemented, "UNSUPPORTED", "Fitur anonimisasi PII belum didukung oleh repository ini.")
	}

	var (
		target   *domain.AnonymizeTarget
		dbResult *domain.AnonymizeDBResult
	)
	now := time.Now().UTC()

	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		pdpTx, ok := tx.(domain.PDPRepository)
		if !ok {
			return httpx.NewError(http.StatusNotImplemented, "UNSUPPORTED", "Transaksi UU PDP tidak tersedia.")
		}
		var err error
		target, err = pdpTx.LockEmployeeForAnonymize(ctx, employeeID)
		if err != nil {
			return err
		}
		if actorUserID != nil && *actorUserID == target.UserID {
			return httpx.NewError(http.StatusForbidden, "SELF_ANONYMIZE_FORBIDDEN", "Tidak dapat menganonimkan akun Anda sendiri.")
		}
		if target.DisabledReason == "PDP_ANONYMIZED" {
			return httpx.NewError(http.StatusConflict, "ALREADY_ANONYMIZED", "Data pribadi karyawan ini sudah dianonimkan sebelumnya.")
		}
		if !domain.IsTerminalStatus(target.EmploymentStatus) {
			return httpx.Validation(httpx.Detail{
				Field: "employment_status",
				Issue: fmt.Sprintf("Hanya karyawan berstatus RESIGNED, TERMINATED, atau RETIRED yang boleh dianonimkan (status saat ini: %s)", target.EmploymentStatus),
			})
		}

		// Validasi masa retensi pajak 10 tahun (UU KUP) sejak resign_date (atau updated_at jika resign_date kosong).
		refDate := target.UpdatedAt
		if target.ResignDate != nil {
			refDate = *target.ResignDate
		}
		retentionEnd := refDate.AddDate(domain.TaxRetentionYears, 0, 0)
		if retentionEnd.After(now) && !in.OverrideTaxRetention {
			return httpx.Validation(httpx.Detail{
				Field: "override_tax_retention",
				Issue: fmt.Sprintf("Karyawan masih dalam masa retensi pajak %d tahun hingga %s (UU KUP). Aktifkan override_tax_retention hanya jika terdapat dasar hukum/keputusan DPO tertulis.", domain.TaxRetentionYears, retentionEnd.Format(domain.DateLayout)),
			})
		}

		dbResult, err = pdpTx.ScrubEmployeePII(ctx, *target)
		if err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: actorUserID,
			Action:      "EMPLOYEE_PII_ANONYMIZED",
			EntityType:  "EMPLOYEE",
			EntityID:    &employeeID,
			Severity:    audit.SeverityHigh,
			NewValues: map[string]any{
				"employee_code":          target.EmployeeCode,
				"reason":                 in.Reason,
				"override_tax_retention": in.OverrideTaxRetention,
				"documents_purged_count": len(dbResult.DocumentKeys),
				"selfies_purged_count":   len(dbResult.SelfieKeys),
				"attachments_count":      len(dbResult.AttachmentKeys),
			},
		})
	})
	if err != nil {
		return nil, translate(err)
	}

	// Hapus objek fisik di S3 setelah transaksi DB berhasil (best-effort agar DB tetap konsisten).
	deleteBestEffort(ctx, s.store, dbResult.DocumentKeys, "document")
	deleteBestEffort(ctx, s.store, dbResult.AttachmentKeys, "attachment")
	selfieStore := s.selfieStore
	if selfieStore == nil {
		selfieStore = s.store
	}
	deleteBestEffort(ctx, selfieStore, dbResult.SelfieKeys, "selfie")

	return &domain.AnonymizeResult{
		EmployeeID:         target.EmployeeID,
		EmployeeCode:       target.EmployeeCode,
		AnonymizedFullName: "Anonim (" + target.EmployeeCode + ")",
		DocumentsPurged:    len(dbResult.DocumentKeys),
		SelfiesPurged:      len(dbResult.SelfieKeys),
		AttachmentsPurged:  len(dbResult.AttachmentKeys),
		OverrideRetention:  in.OverrideTaxRetention,
		AnonymizedAt:       now.Format(time.RFC3339),
	}, nil
}

func deleteBestEffort(ctx context.Context, st storage.ObjectStore, keys []string, kind string) {
	if st == nil || len(keys) == 0 {
		return
	}
	for _, k := range keys {
		if err := st.Delete(ctx, k); err != nil && !errors.Is(err, storage.ErrNotConfigured) {
			slog.Warn("gagal menghapus objek S3 pasca anonimisasi PII", "kind", kind, "key", k, "err", err)
		}
	}
}
