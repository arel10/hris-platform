package service

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/storage"
)

// Actor: pelaku request; CanAssignRole true hanya untuk pemegang system.manage=ALL (mencegah eskalasi hak oleh HR).
type Actor struct {
	UserID        uuid.UUID
	CanAssignRole bool
	IsSuperAdmin  bool
}

type Service struct {
	repo        domain.Repository
	cipher      *security.Cipher
	store       storage.ObjectStore
	selfieStore storage.ObjectStore
	activation  domain.ActivationSender
	bgCtx       context.Context
	bgCancel    context.CancelFunc
	bgWG        sync.WaitGroup
	exportSem   chan struct{}
}

// SetSelfieStore menyuntikkan bucket selfie terpisah untuk pembersihan objek S3 saat anonimisasi UU PDP.
func (s *Service) SetSelfieStore(st storage.ObjectStore) {
	s.selfieStore = st
}

func New(repo domain.Repository, c *security.Cipher, store storage.ObjectStore, act domain.ActivationSender) *Service {
	bgCtx, bgCancel := context.WithCancel(context.Background())
	return &Service{
		repo:       repo,
		cipher:     c,
		store:      store,
		activation: act,
		bgCtx:      bgCtx,
		bgCancel:   bgCancel,
		exportSem:  make(chan struct{}, 4),
	}
}

// Close menunggu kiriman latar belakang selesai secara wajar (maks 5 detik), lalu membatalkan sisanya agar shutdown tidak menggantung.
func (s *Service) Close() {
	done := make(chan struct{})
	go func() {
		s.bgWG.Wait()
		close(done)
	}()
	select {
	case <-done:
		if s.bgCancel != nil {
			s.bgCancel()
		}
	case <-time.After(5 * time.Second):
		if s.bgCancel != nil {
			s.bgCancel()
		}
		<-done
	}
}

func validateActiveRefs(ctx context.Context, repo domain.Repository, deptID, posID, officeID uuid.UUID, managerID *uuid.UUID) error {
	st, err := repo.CheckActiveRefs(ctx, deptID, posID, officeID, managerID)
	if err != nil {
		return err
	}
	var d []httpx.Detail
	if !st.DeptOK {
		d = append(d, httpx.Detail{Field: "department_id", Issue: "Departemen tidak ditemukan atau nonaktif"})
	}
	if !st.PosOK {
		d = append(d, httpx.Detail{Field: "position_id", Issue: "Jabatan tidak ditemukan atau nonaktif"})
	}
	if !st.OfficeOK {
		d = append(d, httpx.Detail{Field: "office_location_id", Issue: "Lokasi kantor tidak ditemukan atau nonaktif"})
	}
	if !st.ManagerOK {
		d = append(d, httpx.Detail{Field: "manager_id", Issue: "Atasan tidak ditemukan atau sudah tidak aktif"})
	}
	if len(d) > 0 {
		return httpx.Validation(d...)
	}
	return nil
}

var allScope = rbac.ResolvedScope{Type: rbac.ScopeAll}

func (s *Service) encrypt(id uuid.UUID, field, value string) ([]byte, error) {
	if value == "" {
		return nil, nil
	}
	return s.cipher.Encrypt([]byte(value), security.AAD(id, field))
}

func (s *Service) decrypt(id uuid.UUID, field string, enc []byte) (string, error) {
	if len(enc) == 0 {
		return "", nil
	}
	b, err := s.cipher.Decrypt(enc, security.AAD(id, field))
	return string(b), err
}

func maskTail(v string, keep int) string {
	if len(v) <= keep {
		return strings.Repeat("*", len(v))
	}
	return strings.Repeat("*", len(v)-keep) + v[len(v)-keep:]
}

func translate(err error) error {
	var dup *domain.DuplicateError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return httpx.ErrNotFound
	case errors.As(err, &dup):
		msgs := map[string]string{
			"email":         "Email sudah terdaftar.",
			"employee_code": "Kode karyawan sudah digunakan.",
			"national_id":   "NIK sudah terdaftar pada karyawan lain.",
			"employment":    "Karyawan sudah memiliki data pekerjaan aktif.",
		}
		msg, ok := msgs[dup.Field]
		if !ok {
			msg = "Data duplikat."
		}
		return httpx.NewError(http.StatusConflict, "DUPLICATE", msg, httpx.Detail{Field: dup.Field, Issue: msg})
	case errors.Is(err, domain.ErrReference):
		return httpx.Validation(httpx.Detail{Field: "reference", Issue: "Departemen, jabatan, lokasi, atasan, atau role tidak valid"})
	}
	return err
}

func (s *Service) record(ctx context.Context, repo domain.Repository, actor uuid.UUID, action string, id uuid.UUID, sev audit.Severity, oldV, newV any) error {
	return repo.LogAudit(ctx, audit.Entry{ActorUserID: &actor, Action: action, EntityType: "EMPLOYEE",
		EntityID: &id, Severity: sev, OldValues: oldV, NewValues: newV})
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ---------- Read ----------

func (s *Service) List(ctx context.Context, scope rbac.ResolvedScope, f domain.Filter, p httpx.PageRequest) (domain.PageResult[domain.ListItem], error) {
	s.normalizeFilter(&f, scope.Type != rbac.ScopeLimited)
	res, err := s.repo.List(ctx, scope, f, p)
	if err != nil {
		return res, err
	}
	if scope.Type == rbac.ScopeLimited {
		for i := range res.Items {
			res.Items[i].PhoneNumber = ""
		}
	}
	return res, nil
}

// normalizeFilter: pencarian 16 digit diperlakukan sebagai NIK (lewat blind index) hanya untuk scope non-LIMITED.
func (s *Service) normalizeFilter(f *domain.Filter, allowNIKSearch bool) {
	f.Search = strings.TrimSpace(f.Search)
	if len(f.Search) > 100 {
		f.Search = f.Search[:100]
	}
	if allowNIKSearch && len(f.Search) == 16 && strings.Trim(f.Search, "0123456789") == "" {
		f.NationalIDHash = s.cipher.BlindIndex(f.Search)
		f.Search = ""
	}
	f.EmploymentType = strings.ToUpper(f.EmploymentType)
	f.Status = strings.ToUpper(f.Status)
}

func (s *Service) Get(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) (*domain.Detail, error) {
	d, err := s.repo.Get(ctx, scope, id)
	if err != nil {
		return nil, translate(err)
	}
	if scope.Type == rbac.ScopeLimited {
		d.Redact()
		return d, nil
	}
	if len(d.NationalIDEnc) > 0 {
		nik, err := s.decrypt(d.ID, "national_id", d.NationalIDEnc)
		if err != nil {
			slog.Error("gagal mendekripsi NIK karyawan", "employee_id", d.ID, "err", err)
		} else if nik != "" {
			m := maskTail(nik, 4)
			d.NationalIDMasked = &m
		}
	}
	return d, nil
}

// Me mengembalikan data karyawan milik user login.
func (s *Service) Me(ctx context.Context, userID uuid.UUID) (*domain.Detail, error) {
	id, err := s.repo.EmployeeIDByUser(ctx, userID)
	if err != nil {
		return nil, translate(err)
	}
	return s.Get(ctx, allScope, id)
}

func (s *Service) Employments(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) ([]domain.Employment, error) {
	ok, err := s.repo.ExistsScoped(ctx, scope, id)
	if err != nil {
		return nil, translate(err)
	}
	if !ok {
		return nil, httpx.ErrNotFound
	}
	return s.repo.ListEmployments(ctx, id)
}

// ---------- Create ----------

type CreateResult struct {
	Employee            *domain.Detail `json:"employee"`
	ActivationEmailSent bool           `json:"activation_email_sent"`
}

func (s *Service) Create(ctx context.Context, actor Actor, in domain.CreateInput) (*CreateResult, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	if in.RoleID != nil && !actor.CanAssignRole {
		return nil, httpx.NewError(http.StatusForbidden, "ROLE_ASSIGN_FORBIDDEN", "Hanya administrator sistem yang dapat menentukan role pengguna.")
	}
	empID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	userID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}

	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if in.RoleID != nil && !actor.IsSuperAdmin {
			if superID, rerr := tx.RoleIDByCode(ctx, "SUPER_ADMIN"); rerr == nil && *in.RoleID == superID {
				return httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat menetapkan role Super Admin.")
			}
		}
		if err := validateActiveRefs(ctx, tx, in.DepartmentID, in.PositionID, in.OfficeLocationID, in.ManagerID); err != nil {
			return err
		}
		if err := s.insertEmployee(ctx, tx, empID, userID, in); err != nil {
			return err
		}
		return s.insertInitialEmployment(ctx, tx, actor.UserID, empID, in)
	})
	if err != nil {
		return nil, translate(err)
	}
	sent := s.sendActivation(ctx, userID, in.Email, in.FullName)
	d, err := s.Get(ctx, allScope, empID)
	if err != nil {
		return nil, err
	}
	return &CreateResult{Employee: d, ActivationEmailSent: sent}, nil
}

// insertEmployee menjalankan insert user + employee dalam transaksi pemanggil.
func (s *Service) insertEmployee(ctx context.Context, tx domain.Repository, empID, userID uuid.UUID, in domain.CreateInput) error {
	code := in.EmployeeCode
	if code == "" {
		c, err := tx.NextEmployeeCode(ctx)
		if err != nil {
			return err
		}
		code = c
	}
	roleID := uuid.Nil
	if in.RoleID != nil {
		roleID = *in.RoleID
	} else {
		r, err := tx.RoleIDByCode(ctx, "EMPLOYEE")
		if err != nil {
			return err
		}
		roleID = r
	}
	enc, err := s.encrypt(empID, "national_id", in.NationalID)
	if err != nil {
		return err
	}
	var hash *string
	if in.NationalID != "" {
		h := s.cipher.BlindIndex(in.NationalID)
		hash = &h
	}
	if err := tx.InsertUser(ctx, userID, roleID, in.Email, in.FullName); err != nil {
		return err
	}
	if err := tx.InsertEmployee(ctx, domain.NewEmployee{
		ID: empID, UserID: userID, Code: code, FullName: in.FullName, NationalIDEnc: enc, NationalIDHash: hash,
		PersonalEmail: strPtr(in.PersonalEmail), Phone: in.PhoneNumber, BirthDate: in.BirthDateT,
		Gender: strPtr(in.Gender), Marital: strPtr(in.MaritalStatus), Address: in.Address,
		EmergencyName: in.EmergencyContactName, EmergencyPhone: in.EmergencyContactPhone,
		JoinDate: in.JoinDateT, Status: in.EmploymentStatus,
	}); err != nil {
		return err
	}
	return nil
}

// insertInitialEmployment menyisipkan baris pekerjaan awal dalam transaksi pembuatan karyawan.
func (s *Service) insertInitialEmployment(ctx context.Context, tx domain.Repository, actor, empID uuid.UUID, in domain.CreateInput) error {
	emID, err := uuid.NewV7()
	if err != nil {
		return err
	}
	if err := tx.InsertEmployment(ctx, domain.NewEmployment{
		ID: emID, EmployeeID: empID, DepartmentID: in.DepartmentID, PositionID: in.PositionID,
		OfficeLocationID: in.OfficeLocationID, ManagerID: in.ManagerID, Type: in.EmploymentType,
		Start: in.JoinDateT, End: in.EffectiveEndDateT, Current: true, Reason: "ONBOARDING",
	}); err != nil {
		return err
	}
	return s.record(ctx, tx, actor, "EMPLOYEE_CREATED", empID, audit.SeverityInfo, nil, map[string]any{
		"email": in.Email, "department_id": in.DepartmentID, "position_id": in.PositionID,
		"employment_type": in.EmploymentType, "id_number_provided": in.NationalID != ""})
}

// ResendActivation mengirim ulang tautan aktivasi bagi karyawan yang akunnya masih PENDING_ACTIVATION (dapat dipicu HR).
func (s *Service) ResendActivation(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID) (bool, error) {
	if scope.Type != rbac.ScopeAll {
		return false, httpx.ErrForbidden
	}
	emp, err := s.repo.Get(ctx, allScope, id)
	if err != nil {
		return false, translate(err)
	}
	if emp.UserStatus != "PENDING_ACTIVATION" {
		return false, httpx.NewError(http.StatusConflict, "ALREADY_ACTIVATED", "Akun karyawan sudah aktif atau dinonaktifkan.")
	}
	sent := s.sendActivation(ctx, emp.UserID, emp.Email, emp.FullName)
	if err := s.record(ctx, s.repo, actor, "EMPLOYEE_ACTIVATION_RESENT", id, audit.SeverityInfo, nil,
		map[string]any{"email": emp.Email, "sent": sent}); err != nil {
		slog.Error("gagal mencatat audit EMPLOYEE_ACTIVATION_RESENT", "err", err, "employee_id", id)
	}
	return sent, nil
}

func (s *Service) sendActivation(ctx context.Context, userID uuid.UUID, email, name string) bool {
	link, err := s.activation.NewActivationLink(ctx, userID)
	if err == nil {
		err = s.activation.SendActivationEmail(email, name, link)
	}
	if err != nil {
		slog.Error("gagal mengirim email aktivasi karyawan", "user_id", userID, "err", err)
		return false
	}
	return true
}

// ---------- Update ----------

func (s *Service) Update(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, in domain.UpdateInput) (*domain.Detail, error) {
	if scope.Type != rbac.ScopeAll && scope.Type != rbac.ScopeSelf {
		return nil, httpx.ErrForbidden
	}
	if scope.Type == rbac.ScopeSelf && !in.SelfEditableOnly() {
		return nil, httpx.NewError(http.StatusForbidden, "FIELD_FORBIDDEN", "Anda hanya dapat mengubah data kontak dan alamat sendiri.")
	}
	cols, err := in.Columns()
	if err != nil {
		return nil, err
	}
	if len(cols) == 0 && in.NationalID == nil {
		return s.Get(ctx, scope, id)
	}
	var enc []byte
	var hash *string
	if in.NationalID != nil && *in.NationalID != "" {
		if enc, err = s.encrypt(id, "national_id", *in.NationalID); err != nil {
			return nil, err
		}
		h := s.cipher.BlindIndex(*in.NationalID)
		hash = &h
	}
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		ok, err := tx.ExistsScoped(ctx, scope, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		if _, _, _, err := tx.LockEmployeeForUpdate(ctx, id); err != nil {
			return err
		}
		if err := tx.UpdateColumns(ctx, id, cols); err != nil {
			return err
		}
		if in.NationalID != nil {
			if err := tx.UpdateNationalID(ctx, id, enc, hash); err != nil {
				return err
			}
		}
		// Kepatuhan UU PDP: catat nama kolom profil yang diubah (tanpa nilai PII mentah) pada audit log append-only.
		changed := make([]string, 0, len(cols)+1)
		for k := range cols {
			changed = append(changed, k)
		}
		if in.NationalID != nil {
			changed = append(changed, "national_id")
		}
		sort.Strings(changed)
		return s.record(ctx, tx, actor, "EMPLOYEE_UPDATED", id, audit.SeverityInfo, nil,
			map[string]any{"changed_fields": changed, "field_count": len(changed)})
	})
	if err != nil {
		return nil, translate(err)
	}
	return s.Get(ctx, scope, id)
}

// ---------- Employment (mutasi / promosi / kontrak) ----------

func (s *Service) ChangeEmployment(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, in domain.EmploymentInput) ([]domain.Employment, error) {
	if scope.Type != rbac.ScopeAll {
		return nil, httpx.ErrForbidden
	}
	if err := in.Validate(); err != nil {
		return nil, err
	}
	if in.ManagerID != nil && *in.ManagerID == id {
		return nil, httpx.Validation(httpx.Detail{Field: "manager_id", Issue: "Karyawan tidak dapat menjadi atasan dirinya sendiri"})
	}
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if _, _, _, err := tx.LockEmployeeForUpdate(ctx, id); err != nil {
			return err
		}
		if err := validateActiveRefs(ctx, tx, in.DepartmentID, in.PositionID, in.OfficeLocationID, in.ManagerID); err != nil {
			return err
		}
		cur, err := tx.CurrentEmployment(ctx, id)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if cur != nil {
			start, _ := time.Parse(domain.DateLayout, cur.EffectiveStartDate)
			if !in.StartT.After(start) {
				return httpx.Validation(httpx.Detail{Field: "effective_start_date", Issue: "Harus setelah tanggal mulai pekerjaan saat ini (" + cur.EffectiveStartDate + ")"})
			}
		}
		if in.ManagerID != nil {
			cycle, err := tx.ManagerWouldCycle(ctx, id, *in.ManagerID)
			if err != nil {
				return err
			}
			if cycle {
				return httpx.Validation(httpx.Detail{Field: "manager_id", Issue: "Atasan membentuk siklus hierarki"})
			}
		}
		if cur != nil {
			if err := tx.CloseCurrentEmployment(ctx, id, in.StartT.AddDate(0, 0, -1)); err != nil {
				return err
			}
		}
		emID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		if err := tx.InsertEmployment(ctx, domain.NewEmployment{
			ID: emID, EmployeeID: id, DepartmentID: in.DepartmentID, PositionID: in.PositionID,
			OfficeLocationID: in.OfficeLocationID, ManagerID: in.ManagerID, Type: in.EmploymentType,
			Start: in.StartT, End: in.EndT, Current: true, Reason: in.ChangeReason,
		}); err != nil {
			return err
		}
		var oldV any
		if cur != nil {
			oldV = map[string]any{"department_id": cur.DepartmentID, "position_id": cur.PositionID,
				"office_location_id": cur.OfficeLocationID, "manager_id": cur.ManagerID, "employment_type": cur.EmploymentType}
		}
		return s.record(ctx, tx, actor, "EMPLOYEE_EMPLOYMENT_CHANGED", id, audit.SeverityHigh, oldV, map[string]any{
			"department_id": in.DepartmentID, "position_id": in.PositionID, "office_location_id": in.OfficeLocationID,
			"manager_id": in.ManagerID, "employment_type": in.EmploymentType, "reason": in.ChangeReason,
			"effective_start_date": in.StartT.Format(domain.DateLayout)})
	})
	if err != nil {
		return nil, translate(err)
	}
	return s.repo.ListEmployments(ctx, id)
}

// ---------- Status / offboarding ----------

func (s *Service) ChangeStatus(ctx context.Context, actor Actor, scope rbac.ResolvedScope, id uuid.UUID, in domain.StatusInput) (*domain.Detail, error) {
	if scope.Type != rbac.ScopeAll {
		return nil, httpx.ErrForbidden
	}
	if err := in.Validate(); err != nil {
		return nil, err
	}
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		targetUserID, targetRoleCode, _, err := tx.LockEmployeeForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if targetUserID == actor.UserID {
			return httpx.NewError(http.StatusForbidden, "SELF_MODIFY_FORBIDDEN", "Anda tidak dapat mengubah status kepegawaian diri sendiri.")
		}
		if targetRoleCode == "SUPER_ADMIN" && !actor.IsSuperAdmin {
			return httpx.NewError(http.StatusForbidden, "PRIVILEGE_ESCALATION_FORBIDDEN", "Hanya Super Admin yang dapat mengubah status kepegawaian akun Super Admin.")
		}
		old, err := tx.Get(ctx, allScope, id)
		if err != nil {
			return err
		}
		terminal := domain.IsTerminalStatus(in.Status)
		var resign *time.Time
		if terminal {
			t := time.Now()
			if in.ResignDateT != nil {
				t = *in.ResignDateT
			}
			d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
			if jd, perr := time.Parse(domain.DateLayout, old.JoinDate); perr == nil && d.Before(jd) {
				return httpx.Validation(httpx.Detail{Field: "resign_date", Issue: "Tanggal keluar tidak boleh sebelum tanggal bergabung (" + old.JoinDate + ")"})
			}
			resign = &d
		}
		userID, err := tx.SetStatus(ctx, id, in.Status, resign)
		if err != nil {
			return err
		}
		switch {
		case terminal:
			if err := tx.CloseCurrentEmployment(ctx, id, *resign); err != nil {
				return err
			}
			if err := tx.SetUserAccess(ctx, userID, true); err != nil {
				return err
			}
			if err := tx.RevokeUserTokens(ctx, userID); err != nil {
				return err
			}
		case domain.IsTerminalStatus(old.EmploymentStatus):
			if err := tx.SetUserAccess(ctx, userID, false); err != nil {
				return err
			}
		}
		return s.record(ctx, tx, actor.UserID, "EMPLOYEE_STATUS_CHANGED", id, audit.SeverityHigh,
			map[string]any{"employment_status": old.EmploymentStatus},
			map[string]any{"employment_status": in.Status, "reason": in.Reason, "login_disabled": terminal})
	})
	if err != nil {
		return nil, translate(err)
	}
	return s.Get(ctx, allScope, id)
}
