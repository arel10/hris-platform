package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"hris/internal/audit"
	"hris/internal/employee/domain"
	"hris/internal/httpx"
	"hris/internal/rbac"
	"hris/internal/storage"
)

const downloadTTL = 3 * time.Minute

// ---------- Rekening bank & pajak ----------

func (s *Service) readBankTax(ctx context.Context, id uuid.UUID) (*domain.BankTax, error) {
	st, err := s.repo.GetBankTax(ctx, id)
	if err != nil {
		return nil, translate(err)
	}
	out := &domain.BankTax{BankName: st.BankName, BankCode: st.BankCode, AccountHolderName: st.AccountHolder,
		AccountNumberLast4: st.Last4, PTKPStatus: st.PTKPStatus, TaxMethod: st.TaxMethod, HasBank: st.HasBank, UpdatedAt: st.UpdatedAt}
	for _, f := range []struct {
		dst *string
		enc []byte
		lbl string
	}{
		{&out.AccountNumber, st.AccountEnc, "bank_account"},
		{&out.NPWP, st.NPWPEnc, "npwp"},
		{&out.BPJSKesehatanNo, st.BPJSKesEnc, "bpjs_kes"},
		{&out.BPJSKetenagakerjaanNo, st.BPJSKetEnc, "bpjs_ket"},
	} {
		v, err := s.decrypt(id, f.lbl, f.enc)
		if err != nil {
			return nil, err
		}
		*f.dst = v
	}
	return out, nil
}

// GetBankTax mendekripsi data finansial. Setiap pembacaan dicatat di audit log (kepatuhan UU PDP).
func (s *Service) GetBankTax(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID) (*domain.BankTax, error) {
	if scope.Type == rbac.ScopeLimited {
		return nil, httpx.ErrForbidden
	}
	ok, err := s.repo.ExistsScoped(ctx, scope, id)
	if err != nil {
		return nil, translate(err)
	}
	if !ok {
		return nil, httpx.ErrNotFound
	}
	out, err := s.readBankTax(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.record(ctx, s.repo, actor, "EMPLOYEE_PAYROLL_INFO_READ", id, audit.SeverityInfo, nil, map[string]any{"fields": "bank,tax"}); err != nil {
		slog.Error("gagal mencatat audit EMPLOYEE_PAYROLL_INFO_READ", "err", err, "employee_id", id)
	}
	return out, nil
}

func (s *Service) PutBankTax(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, in domain.BankTaxInput) (*domain.BankTax, error) {
	if scope.Type != rbac.ScopeAll {
		return nil, httpx.ErrForbidden
	}
	if err := in.Validate(); err != nil {
		return nil, err
	}
	acc, err := s.encrypt(id, "bank_account", in.AccountNumber)
	if err != nil {
		return nil, err
	}
	npwp, err := s.encrypt(id, "npwp", in.NPWP)
	if err != nil {
		return nil, err
	}
	kes, err := s.encrypt(id, "bpjs_kes", in.BPJSKesehatanNo)
	if err != nil {
		return nil, err
	}
	ket, err := s.encrypt(id, "bpjs_ket", in.BPJSKetenagakerjaanNo)
	if err != nil {
		return nil, err
	}
	last4 := in.AccountNumber[len(in.AccountNumber)-4:]
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		ok, err := tx.ExistsScoped(ctx, allScope, id)
		if err != nil {
			return err
		}
		if !ok {
			return domain.ErrNotFound
		}
		var oldV any
		if prev, perr := tx.GetBankTax(ctx, id); perr == nil && prev != nil && prev.HasBank {
			oldV = map[string]any{
				"bank_name":            prev.BankName,
				"account_number_last4": prev.Last4,
				"ptkp_status":          prev.PTKPStatus,
				"tax_method":           prev.TaxMethod,
			}
		}
		if err := tx.UpsertBank(ctx, id, in.BankName, in.BankCode, in.AccountHolderName, acc, last4); err != nil {
			return err
		}
		if err := tx.UpsertTax(ctx, id, npwp, in.PTKPStatus, in.TaxMethod, kes, ket); err != nil {
			return err
		}
		return s.record(ctx, tx, actor, "EMPLOYEE_PAYROLL_INFO_UPDATED", id, audit.SeverityHigh, oldV, map[string]any{
			"bank_name": in.BankName, "account_number_last4": last4, "ptkp_status": in.PTKPStatus,
			"tax_method": in.TaxMethod, "npwp_set": in.NPWP != "", "bpjs_set": in.BPJSKesehatanNo != "" || in.BPJSKetenagakerjaanNo != ""})
	})
	if err != nil {
		return nil, translate(err)
	}
	return s.readBankTax(ctx, id)
}

// ---------- Dokumen privat ----------

func (s *Service) ListDocuments(ctx context.Context, scope rbac.ResolvedScope, id uuid.UUID) ([]domain.Document, error) {
	if scope.Type == rbac.ScopeLimited {
		return nil, httpx.ErrForbidden
	}
	ok, err := s.repo.ExistsScoped(ctx, scope, id)
	if err != nil {
		return nil, translate(err)
	}
	if !ok {
		return nil, httpx.ErrNotFound
	}
	return s.repo.ListDocuments(ctx, id)
}

type UploadInput struct {
	Type      string
	FileName  string
	ExpiresAt string
	Data      []byte
}

func (s *Service) UploadDocument(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id uuid.UUID, in UploadInput) (*domain.Document, error) {
	if scope.Type != rbac.ScopeAll {
		return nil, httpx.ErrForbidden
	}
	var d []httpx.Detail
	docType := strings.ToUpper(strings.TrimSpace(in.Type))
	if !domain.ValidDocumentType(docType) {
		d = append(d, httpx.Detail{Field: "document_type", Issue: "Jenis dokumen tidak valid"})
	}
	var expires *time.Time
	if v := strings.TrimSpace(in.ExpiresAt); v != "" {
		t, err := time.Parse(domain.DateLayout, v)
		if err != nil {
			d = append(d, httpx.Detail{Field: "expires_at", Issue: "Format tanggal harus YYYY-MM-DD"})
		} else {
			expires = &t
		}
	}
	if len(in.Data) == 0 {
		d = append(d, httpx.Detail{Field: "file", Issue: "File wajib diunggah"})
	}
	if len(in.Data) > domain.MaxDocumentBytes {
		d = append(d, httpx.Detail{Field: "file", Issue: "Ukuran file maksimal 5 MB"})
	}
	mime, ext, ok := domain.DetectMime(in.Data)
	if len(in.Data) > 0 && !ok {
		d = append(d, httpx.Detail{Field: "file", Issue: "Hanya PDF, JPG, atau PNG yang diperbolehkan (dicek dari isi file)"})
	}
	if len(d) > 0 {
		return nil, httpx.Validation(d...)
	}
	ok, err := s.repo.ExistsScoped(ctx, allScope, id)
	if err != nil {
		return nil, translate(err)
	}
	if !ok {
		return nil, httpx.ErrNotFound
	}
	name := sanitizeName(in.FileName)
	docID, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	// Nama object diganti UUID acak; nama asli hanya metadata tampilan.
	key := fmt.Sprintf("employees/%s/%s.%s", id, uuid.NewString(), ext)
	if err := s.store.Put(ctx, key, in.Data, mime); err != nil {
		slog.Error("gagal mengunggah dokumen ke object storage", "employee_id", id, "err", err)
		if errors.Is(err, storage.ErrNotConfigured) {
			return nil, httpx.NewError(http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Penyimpanan dokumen belum tersedia.")
		}
		return nil, httpx.NewError(http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Gagal menyimpan dokumen. Coba lagi.")
	}
	err = s.repo.WithTx(ctx, func(tx domain.Repository) error {
		if err := tx.InsertDocument(ctx, domain.NewDocument{ID: docID, EmployeeID: id, Type: docType, FileName: name,
			Key: key, Mime: mime, Size: int64(len(in.Data)), ExpiresAt: expires, UploadedBy: actor}); err != nil {
			return err
		}
		return s.record(ctx, tx, actor, "EMPLOYEE_DOCUMENT_UPLOADED", id, audit.SeverityInfo, nil,
			map[string]any{"document_id": docID, "document_type": docType, "size_bytes": len(in.Data)})
	})
	if err != nil {
		// Gunakan context baru agar cleanup object tetap jalan meskipun context request terlanjur batal.
		delCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if derr := s.store.Delete(delCtx, key); derr != nil {
			slog.Warn("gagal menghapus object orphan pasca rollback DB", "key", key, "err", derr)
		}
		return nil, translate(err)
	}
	return s.repo.GetDocument(ctx, id, docID)
}

// DeleteDocument melakukan soft-delete dokumen privat dan mencatat aksi berprioritas HIGH di audit log.
func (s *Service) DeleteDocument(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id, docID uuid.UUID) error {
	if scope.Type != rbac.ScopeAll {
		return httpx.ErrForbidden
	}
	err := s.repo.WithTx(ctx, func(tx domain.Repository) error {
		doc, err := tx.GetDocument(ctx, id, docID)
		if err != nil {
			return err
		}
		if err := tx.SoftDeleteDocument(ctx, id, docID); err != nil {
			return err
		}
		return s.record(ctx, tx, actor, "EMPLOYEE_DOCUMENT_DELETED", id, audit.SeverityHigh,
			map[string]any{"document_id": docID, "document_type": doc.DocumentType}, nil)
	})
	return translate(err)
}

// DownloadURL menerbitkan pre-signed URL 3 menit dan mencatat akses ke audit log.
func (s *Service) DownloadURL(ctx context.Context, actor uuid.UUID, scope rbac.ResolvedScope, id, docID uuid.UUID) (string, error) {
	if scope.Type == rbac.ScopeLimited {
		return "", httpx.ErrForbidden
	}
	ok, err := s.repo.ExistsScoped(ctx, scope, id)
	if err != nil {
		return "", translate(err)
	}
	if !ok {
		return "", httpx.ErrNotFound
	}
	doc, err := s.repo.GetDocument(ctx, id, docID)
	if err != nil {
		return "", translate(err)
	}
	url, err := s.store.PresignGet(ctx, doc.StorageKey, doc.FileName, downloadTTL)
	if err != nil {
		slog.Error("gagal membuat pre-signed URL dokumen", "employee_id", id, "document_id", docID, "err", err)
		return "", httpx.NewError(http.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "Penyimpanan dokumen belum tersedia.")
	}
	if err := s.record(ctx, s.repo, actor, "EMPLOYEE_DOCUMENT_DOWNLOADED", id, audit.SeverityInfo, nil,
		map[string]any{"document_id": docID, "document_type": doc.DocumentType}); err != nil {
		slog.Error("gagal mencatat audit EMPLOYEE_DOCUMENT_DOWNLOADED", "err", err, "employee_id", id)
	}
	return url, nil
}

func sanitizeName(n string) string {
	n = strings.TrimSpace(n)
	if i := strings.LastIndexAny(n, `/\`); i >= 0 {
		n = n[i+1:]
	}
	n = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 || r == '"' || r == ';' {
			return -1
		}
		return r
	}, n)
	if n == "" {
		n = "dokumen"
	}
	if runes := []rune(n); len(runes) > 200 {
		n = string(runes[:200])
	}
	return n
}
