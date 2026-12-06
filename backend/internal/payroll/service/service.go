package service

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"log/slog"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/httpx"
	"hris/internal/payroll/domain"
	"hris/internal/rbac"
	"hris/internal/storage"
)

type Service struct {
	repo        domain.Repository
	cipher      domain.Cipher
	store       storage.ObjectStore
	notifier    domain.Notifier
	frontendURL string
	now         domain.Clock
	exportSem   chan struct{}
	bgCtx       context.Context
	bgCancel    context.CancelFunc
	wg          sync.WaitGroup
}

func New(repo domain.Repository, cipher domain.Cipher, store storage.ObjectStore, notifier domain.Notifier, frontendURL string, clock domain.Clock) *Service {
	if store == nil {
		store = storage.Unavailable{}
	}
	if clock == nil {
		clock = time.Now
	}
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &Service{
		repo:        repo,
		cipher:      cipher,
		store:       store,
		notifier:    notifier,
		frontendURL: strings.TrimRight(strings.TrimSpace(frontendURL), "/"),
		now:         clock,
		exportSem:   make(chan struct{}, 4),
		bgCtx:       bgCtx,
		bgCancel:    bgCancel,
	}
}

func (s *Service) Close() {
	if s.bgCancel != nil {
		s.bgCancel()
	}
	s.wg.Wait()
}

func (s *Service) nowWIB() time.Time {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		loc = time.FixedZone("WIB", 7*3600)
	}
	return s.now().In(loc)
}

func periodLockID(periodID uuid.UUID) int64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte("ranah_payroll_calc:"))
	_, _ = h.Write(periodID[:])
	return int64(h.Sum64() & 0x7fffffffffffffff)
}

// --- Master Komponen Gaji ---

func (s *Service) ListComponents(ctx context.Context, activeOnly bool) ([]domain.PayrollComponent, error) {
	return s.repo.ListComponents(ctx, activeOnly)
}

func (s *Service) CreateComponent(ctx context.Context, actor uuid.UUID, in domain.ComponentInput) (*domain.PayrollComponent, error) {
	if d := domain.ValidateComponentInput(&in, true); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var created *domain.PayrollComponent
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		created, err = tx.CreateComponent(ctx, in)
		if err != nil {
			return mapErr(err, "Kode komponen payroll sudah digunakan")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_COMPONENT_CREATED",
			EntityType: "PAYROLL_COMPONENT", EntityID: &created.ID,
			Severity: audit.SeverityHigh,
			NewValues: map[string]any{
				"code": created.Code, "name": created.Name,
				"category": created.Category, "calculation_type": created.CalculationType,
				"default_value": created.DefaultValue, "cap_amount": created.CapAmount,
			},
		})
	})
	return created, err
}

func (s *Service) UpdateComponent(ctx context.Context, actor, id uuid.UUID, in domain.ComponentInput) (*domain.PayrollComponent, error) {
	if d := domain.ValidateComponentInput(&in, false); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	var updated *domain.PayrollComponent
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		old, err := tx.GetComponentByID(ctx, id)
		if err != nil {
			return mapErr(err, "")
		}
		// Lindungi komponen sistem inti (BASIC_SALARY tidak boleh dinonaktifkan / diubah jadi non-fixed-wage).
		if old.Code == "BASIC_SALARY" {
			if in.IsActive != nil && !*in.IsActive {
				return httpx.Validation(httpx.Detail{Field: "is_active", Issue: "Komponen Gaji Pokok tidak dapat dinonaktifkan"})
			}
			in.Category = domain.CatEarning
			in.CalculationType = domain.CalcFixed
			in.IsFixedWage = true
			in.IsTaxable = true
		} else if old.IsSystem {
			in.Category = old.Category
			in.CalculationType = old.CalculationType
		}
		if in.IsActive == nil {
			act := old.IsActive
			in.IsActive = &act
		}
		if in.SortOrder == 0 {
			in.SortOrder = old.SortOrder
		}
		updated, err = tx.UpdateComponent(ctx, id, in)
		if err != nil {
			return mapErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_COMPONENT_UPDATED",
			EntityType: "PAYROLL_COMPONENT", EntityID: &updated.ID,
			Severity: audit.SeverityHigh,
			OldValues: map[string]any{
				"name": old.Name, "default_value": old.DefaultValue,
				"cap_amount": old.CapAmount, "is_active": old.IsActive,
				"is_fixed_wage": old.IsFixedWage, "is_taxable": old.IsTaxable,
			},
			NewValues: map[string]any{
				"name": updated.Name, "default_value": updated.DefaultValue,
				"cap_amount": updated.CapAmount, "is_active": updated.IsActive,
				"is_fixed_wage": updated.IsFixedWage, "is_taxable": updated.IsTaxable,
			},
		})
	})
	return updated, err
}

// --- Struktur Gaji Individu (Effective Dating) ---

func (s *Service) ListSalarySummaries(ctx context.Context, scope rbac.ResolvedScope, search string, departmentID *uuid.UUID, includeRecentResigned bool) ([]domain.SalaryStructureSummary, error) {
	if len(search) > 100 {
		search = search[:100]
	}
	out, err := s.repo.ListSalarySummaries(ctx, scope, search, departmentID, includeRecentResigned)
	if err != nil {
		return nil, mapErr(err, "")
	}
	return out, nil
}

func (s *Service) GetEmployeeStructure(ctx context.Context, actor *rbac.Principal, scope rbac.ResolvedScope, employeeID uuid.UUID) (*domain.EmployeeStructureResponse, error) {
	res, err := s.repo.GetEmployeeStructure(ctx, scope, employeeID)
	if err != nil {
		return nil, mapErr(err, "")
	}
	if actor != nil {
		sev := audit.SeverityInfo
		if actor.EmployeeID == nil || *actor.EmployeeID != employeeID {
			sev = audit.SeverityHigh
		}
		if err := s.repo.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor.UserID, Action: "SALARY_STRUCTURE_READ",
			EntityType: "EMPLOYEE_SALARY", EntityID: &employeeID,
			Severity: sev,
			NewValues: map[string]any{
				"employee_code": res.EmployeeCode,
				"employee_name": res.FullName,
			},
		}); err != nil {
			slog.Error("gagal mencatat audit SALARY_STRUCTURE_READ", "err", err)
		}
	}
	return res, nil
}

func (s *Service) UpdateEmployeeStructure(ctx context.Context, actor *rbac.Principal, employeeID uuid.UUID, in domain.UpdateSalaryStructureInput) (*domain.EmployeeStructureResponse, error) {
	if actor == nil {
		return nil, httpx.ErrForbidden
	}
	// Anti-Self-Enrichment SoD: Finance/pengguna karyawan tidak boleh mengubah struktur gajinya sendiri (kecuali system.manage).
	if actor.EmployeeID != nil && *actor.EmployeeID == employeeID && !actor.Can("system.manage") {
		return nil, mapErr(domain.ErrSelfModification, "")
	}

	in.EffectiveStartDate = strings.TrimSpace(in.EffectiveStartDate)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.EffectiveStartDate == "" {
		in.EffectiveStartDate = s.nowWIB().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", in.EffectiveStartDate); err != nil {
		return nil, httpx.Validation(httpx.Detail{Field: "effective_start_date", Issue: "Format tanggal efektif harus YYYY-MM-DD"})
	}
	seen := make(map[uuid.UUID]bool, len(in.Items))
	for _, it := range in.Items {
		if it.ComponentID == uuid.Nil {
			return nil, httpx.Validation(httpx.Detail{Field: "items", Issue: "Komponen gaji tidak valid"})
		}
		if it.AmountOrRate < 0 || it.AmountOrRate > 100_000_000_000 {
			return nil, httpx.Validation(httpx.Detail{Field: "items", Issue: "Nominal komponen gaji tidak valid"})
		}
		if seen[it.ComponentID] {
			return nil, httpx.Validation(httpx.Detail{Field: "items", Issue: "Terdapat komponen gaji duplikat"})
		}
		seen[it.ComponentID] = true
	}

	var updated *domain.EmployeeStructureResponse
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		before, err := tx.GetEmployeeStructure(ctx, rbac.ResolvedScope{Type: rbac.ScopeAll}, employeeID)
		if err != nil {
			return mapErr(err, "")
		}
		if err := tx.ReplaceEmployeeStructure(ctx, employeeID, actor.UserID, in); err != nil {
			return mapErr(err, "")
		}
		updated, err = tx.GetEmployeeStructure(ctx, rbac.ResolvedScope{Type: rbac.ScopeAll}, employeeID)
		if err != nil {
			return err
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor.UserID, Action: "SALARY_STRUCTURE_UPDATED",
			EntityType: "EMPLOYEE_SALARY", EntityID: &employeeID,
			Severity: audit.SeverityHigh,
			OldValues: map[string]any{
				"employee_name":    before.FullName,
				"total_fixed_wage": before.TotalFixedWage,
				"component_count":  len(before.Active),
			},
			NewValues: map[string]any{
				"employee_name":        updated.FullName,
				"effective_start_date": in.EffectiveStartDate,
				"total_fixed_wage":     updated.TotalFixedWage,
				"component_count":      len(updated.Active),
				"notes":                in.Notes,
			},
		})
	})
	return updated, err
}

// --- Adjustments / Rapel ---

func (s *Service) ListAdjustments(ctx context.Context, periodID *uuid.UUID, status string, page httpx.PageRequest) ([]domain.PayrollAdjustment, int, error) {
	return s.repo.ListAdjustments(ctx, periodID, status, page)
}

func (s *Service) CreateAdjustment(ctx context.Context, actor *rbac.Principal, in domain.AdjustmentInput) (*domain.PayrollAdjustment, error) {
	if actor == nil {
		return nil, httpx.ErrForbidden
	}
	if d := domain.ValidateAdjustmentInput(&in); len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	// Anti-Self-Enrichment SoD: tidak boleh membuat rapel/potongan untuk diri sendiri (kecuali system.manage).
	if actor.EmployeeID != nil && *actor.EmployeeID == in.EmployeeID && !actor.Can("system.manage") {
		return nil, mapErr(domain.ErrSelfModification, "")
	}

	var created *domain.PayrollAdjustment
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if _, err := tx.GetEmployeeStructure(ctx, rbac.ResolvedScope{Type: rbac.ScopeAll}, in.EmployeeID); err != nil {
			return mapErr(err, "")
		}
		if in.ReferencePeriodID != nil {
			refP, err := tx.GetPeriodByID(ctx, *in.ReferencePeriodID)
			if err != nil {
				return mapErr(err, "")
			}
			if refP.Status != domain.PeriodLocked {
				return httpx.Validation(httpx.Detail{Field: "reference_period_id", Issue: "Periode referensi koreksi harus berstatus LOCKED"})
			}
		}
		if in.AppliedPeriodID != nil {
			appP, err := tx.GetPeriodByID(ctx, *in.AppliedPeriodID)
			if err != nil {
				return mapErr(err, "")
			}
			if appP.Status != domain.PeriodDraft && appP.Status != domain.PeriodCalculated {
				return httpx.Validation(httpx.Detail{Field: "applied_period_id", Issue: "Periode target sudah diverifikasi/disetujui/terkunci; pilih periode DRAFT atau CALCULATED"})
			}
		}
		var err error
		created, err = tx.CreateAdjustment(ctx, actor.UserID, in)
		if err != nil {
			return mapErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor.UserID, Action: "PAYROLL_ADJUSTMENT_CREATED",
			EntityType: "PAYROLL_ADJUSTMENT", EntityID: &created.ID,
			Severity: audit.SeverityHigh,
			NewValues: map[string]any{
				"employee_name":   created.EmployeeName,
				"adjustment_type": created.AdjustmentType,
				"amount":          created.Amount,
				"reason":          created.Reason,
			},
		})
	})
	return created, err
}

func (s *Service) CancelAdjustment(ctx context.Context, actor, id uuid.UUID) (*domain.PayrollAdjustment, error) {
	var updated *domain.PayrollAdjustment
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		var err error
		updated, err = tx.CancelAdjustment(ctx, id)
		if err != nil {
			return mapErr(err, "")
		}
		return tx.LogAudit(ctx, audit.Entry{
			ActorUserID: &actor, Action: "PAYROLL_ADJUSTMENT_CANCELLED",
			EntityType: "PAYROLL_ADJUSTMENT", EntityID: &updated.ID,
			Severity:  audit.SeverityHigh,
			NewValues: map[string]any{"employee_name": updated.EmployeeName, "amount": updated.Amount},
		})
	})
	return updated, err
}

func (s *Service) appLink(path string) string {
	if s.frontendURL == "" {
		return path
	}
	return s.frontendURL + path
}

func (s *Service) notifyAsync(to, subject, body string) {
	if s.notifier == nil || strings.TrimSpace(to) == "" {
		return
	}
	s.wg.Go(func() {
		_ = s.notifier.Send(to, subject, body)
	})
}

func mapErr(err error, dupMsg string) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return httpx.ErrNotFound
	case errors.Is(err, domain.ErrForbidden):
		return httpx.ErrForbidden
	case errors.Is(err, domain.ErrDuplicate):
		if dupMsg == "" {
			dupMsg = "Data payroll sudah terdaftar"
		}
		return httpx.NewError(409, "CONFLICT", dupMsg)
	case errors.Is(err, domain.ErrPeriodLocked):
		return httpx.NewError(409, "PERIOD_LOCKED", err.Error())
	case errors.Is(err, domain.ErrPeriodCalculating):
		return httpx.NewError(409, "PERIOD_CALCULATING", err.Error())
	case errors.Is(err, domain.ErrInvalidTransition):
		return httpx.NewError(409, "INVALID_TRANSITION", err.Error())
	case errors.Is(err, domain.ErrSelfApproval):
		return httpx.NewError(403, "SELF_APPROVAL_FORBIDDEN", err.Error())
	case errors.Is(err, domain.ErrSelfModification):
		return httpx.NewError(403, "SELF_APPROVAL_FORBIDDEN", err.Error())
	case errors.Is(err, domain.ErrInvalidReference):
		return httpx.NewError(400, "INVALID_REFERENCE", err.Error())
	case errors.Is(err, domain.ErrBackdateForbidden):
		return httpx.Validation(httpx.Detail{Field: "effective_start_date", Issue: err.Error()})
	case errors.Is(err, domain.ErrAdjustmentChanged):
		return httpx.NewError(409, "ADJUSTMENT_CHANGED", err.Error())
	case errors.Is(err, domain.ErrEmptyPeriod):
		return httpx.NewError(400, "EMPTY_PERIOD", err.Error())
	default:
		return err
	}
}

func formatDateID(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	months := [...]string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return fmt.Sprintf("%02d %s %d", t.Day(), months[t.Month()], t.Year())
}
