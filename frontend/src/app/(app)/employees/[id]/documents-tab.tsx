"use client";

import { useCallback, useEffect, useState } from "react";
import { api, apiForm, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import {
  Alert,
  EmptyState,
  SectionHeading,
  StatusBadge,
  TableSkeleton,
  type Tone,
} from "@/components/ui";
import { IconDownload, IconFileText, IconTrash, IconUpload } from "@/components/icons";
import { DOC_TYPE_LABEL, formatBytes, type EmployeeDocument } from "@/lib/types";

interface Props {
  employeeId: string;
  canManage: boolean;
}

function expiryBadge(expiresAt: string | null): { label: string; tone: Tone } | null {
  if (!expiresAt) return null;
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const exp = new Date(expiresAt + "T00:00:00");
  const diffDays = Math.ceil((exp.getTime() - today.getTime()) / (1000 * 60 * 60 * 24));
  if (diffDays < 0) return { label: `Kedaluwarsa (${expiresAt})`, tone: "danger" };
  if (diffDays <= 30) return { label: `Segera habis (${diffDays} hari)`, tone: "warning" };
  return { label: `Berlaku s.d. ${expiresAt}`, tone: "neutral" };
}

export function DocumentsTab({ employeeId, canManage }: Props) {
  const [docs, setDocs] = useState<EmployeeDocument[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [downloadFallback, setDownloadFallback] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<EmployeeDocument | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [open, setOpen] = useState(false);
  const [docType, setDocType] = useState("KTP");
  const [expiresAt, setExpiresAt] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [modalErr, setModalErr] = useState<string | null>(null);

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const { data } = await api<EmployeeDocument[]>(`/employees/${employeeId}/documents`, { signal });
      setDocs(data);
      setError(null);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat daftar dokumen.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [employeeId]);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  function closeUploadModal() {
    if (busy) return;
    setOpen(false);
    setFile(null);
    setExpiresAt("");
    setModalErr(null);
  }

  async function download(docId: string) {
    setDownloadingId(docId);
    setError(null);
    setDownloadFallback(null);
    try {
      const { data } = await api<{ url: string; expires_in_seconds: number }>(
        `/employees/${employeeId}/documents/${docId}/download`,
      );
      let safeUrl: URL;
      try {
        safeUrl = new URL(data.url);
      } catch {
        throw new Error("Tautan unduh tidak valid.");
      }
      if (safeUrl.protocol !== "https:" && safeUrl.protocol !== "http:") {
        throw new Error("Protokol tautan unduh tidak diizinkan.");
      }
      const win = window.open(safeUrl.toString(), "_blank", "noopener,noreferrer");
      if (!win) {
        setDownloadFallback(safeUrl.toString());
      }
    } catch (e) {
      setError(e instanceof ApiError ? e.message : e instanceof Error ? e.message : "Gagal membuat tautan unduh dokumen.");
    } finally {
      setDownloadingId(null);
    }
  }

  async function confirmDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    setError(null);
    try {
      await api(`/employees/${employeeId}/documents/${deleteTarget.id}`, { method: "DELETE" });
      setDeleteTarget(null);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal menghapus dokumen.");
    } finally {
      setDeleting(false);
    }
  }

  async function upload(e: React.FormEvent) {
    e.preventDefault();
    if (!file) {
      setModalErr("Pilih file PDF, JPG, atau PNG terlebih dahulu.");
      return;
    }
    if (file.size > 5 * 1024 * 1024) {
      setModalErr("Ukuran file maksimal 5 MB.");
      return;
    }
    setBusy(true);
    setModalErr(null);
    try {
      const fd = new FormData();
      fd.append("document_type", docType);
      if (expiresAt) fd.append("expires_at", expiresAt);
      fd.append("file", file);
      await apiForm<EmployeeDocument>(`/employees/${employeeId}/documents`, fd);
      setOpen(false);
      setFile(null);
      setExpiresAt("");
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengunggah dokumen.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <SectionHeading
          title="Dokumen privat"
          description="Disimpan pada private object storage; unduhan memakai pre-signed URL 3 menit dan tercatat di Audit Log."
        />
        {canManage && (
          <button
            type="button"
            className="btn-primary btn-sm"
            onClick={() => {
              setModalErr(null);
              setOpen(true);
            }}
          >
            <IconUpload size={15} />
            Unggah dokumen
          </button>
        )}
      </div>

      <Alert tone="info" title="Keamanan dokumen">
        File diverifikasi melalui magic bytes. Tautan unduh berlaku singkat dan setiap akses tercatat pada Audit Log.
      </Alert>

      {error && (
        <Alert tone="danger" title="Terjadi kesalahan" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {downloadFallback && (
        <Alert tone="warning" title="Pop-up diblokir browser" onClose={() => setDownloadFallback(null)}>
          Browser memblokir jendela baru.{" "}
          <a
            href={downloadFallback}
            target="_blank"
            rel="noopener noreferrer"
            className="font-medium underline underline-offset-4"
            onClick={() => setDownloadFallback(null)}
          >
            Klik di sini untuk mengunduh dokumen
          </a>{" "}
          (tautan berlaku 3 menit).
        </Alert>
      )}

      <section className="table-shell">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="text-[13px] font-medium text-ink">Berkas tersimpan</span>
            <span className="badge-neutral">{docs.length} dokumen</span>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[720px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Jenis</th>
                <th className="th-cell">Nama file</th>
                <th className="th-cell">Ukuran</th>
                <th className="th-cell">Masa berlaku</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && docs.length === 0 ? (
                <TableSkeleton cols={5} rows={3} />
              ) : docs.length === 0 ? (
                <tr>
                  <td colSpan={5} className="table-stack-plain">
                    <EmptyState
                      icon={<IconFileText size={22} />}
                      title="Belum ada dokumen tersimpan"
                      description={
                        canManage
                          ? "Unggah KTP, NPWP, kontrak kerja, atau berkas lain untuk kelengkapan data karyawan."
                          : "Dokumen belum diunggah oleh tim HR."
                      }
                      action={
                        canManage ? (
                          <button type="button" className="btn-secondary btn-sm" onClick={() => setOpen(true)}>
                            <IconUpload size={15} />
                            Unggah dokumen
                          </button>
                        ) : undefined
                      }
                    />
                  </td>
                </tr>
              ) : (
                docs.map((doc) => {
                  const badge = expiryBadge(doc.expires_at);
                  return (
                    <tr key={doc.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Jenis">
                        <span className="badge-neutral font-mono text-[11px]">
                          {DOC_TYPE_LABEL[doc.document_type] ?? doc.document_type}
                        </span>
                      </td>
                      <td className="td-cell font-medium text-ink" data-label="Nama file">
                        {doc.file_name}
                      </td>
                      <td className="td-cell font-mono text-xs text-muted" data-label="Ukuran">
                        {formatBytes(doc.file_size_bytes)}
                      </td>
                      <td className="td-cell" data-label="Masa berlaku">
                        {badge ? <StatusBadge tone={badge.tone}>{badge.label}</StatusBadge> : <span className="text-muted">—</span>}
                      </td>
                      <td className="td-cell text-right" data-label="Aksi">
                        <div className="inline-flex items-center gap-3">
                          <button
                            type="button"
                            disabled={downloadingId === doc.id}
                            onClick={() => download(doc.id)}
                            className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4 disabled:opacity-50"
                          >
                            <IconDownload size={14} />
                            {downloadingId === doc.id ? "Menyiapkan…" : "Unduh"}
                          </button>
                          {canManage && (
                            <button
                              type="button"
                              onClick={() => setDeleteTarget(doc)}
                              className="inline-flex items-center gap-1 text-xs font-medium text-red-600 hover:underline underline-offset-4"
                            >
                              <IconTrash size={14} />
                              Hapus
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
      </section>

      <Modal
        open={open}
        title="Unggah dokumen privat"
        description="Format didukung: PDF, JPG, atau PNG (maksimal 5 MB, diverifikasi melalui magic bytes)."
        icon={<IconUpload size={17} />}
        onClose={closeUploadModal}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={closeUploadModal}>
              Batal
            </button>
            <button type="submit" form="document-upload-form" className="btn-primary" disabled={busy}>
              {busy ? "Mengunggah…" : "Unggah"}
            </button>
          </>
        }
      >
        <form id="document-upload-form" onSubmit={upload} className="space-y-4">
          <div>
            <label className="label" htmlFor="doc-type">Jenis dokumen *</label>
            <select id="doc-type" className="input" value={docType} onChange={(e) => setDocType(e.target.value)}>
              {Object.entries(DOC_TYPE_LABEL).map(([k, v]) => (
                <option key={k} value={k}>{v}</option>
              ))}
            </select>
          </div>
          <div>
            <label className="label" htmlFor="doc-exp">Tanggal kedaluwarsa (opsional)</label>
            <input id="doc-exp" type="date" className="input" value={expiresAt} onChange={(e) => setExpiresAt(e.target.value)} />
          </div>
          <div>
            <label className="label" htmlFor="doc-file">File dokumen *</label>
            <input
              id="doc-file"
              type="file"
              accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
              className="block w-full cursor-pointer rounded-md border border-line bg-white px-3 py-2 text-sm text-ink file:mr-3 file:rounded-md file:border-0 file:bg-brand file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-white hover:file:bg-brand-hover"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
            {file && <p className="field-hint">Dipilih: {file.name} ({formatBytes(file.size)})</p>}
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>

      <Modal
        open={deleteTarget !== null}
        size="sm"
        title="Hapus dokumen?"
        description="Dokumen akan diarsipkan (soft-delete) dan tidak lagi muncul di daftar maupun dapat diunduh. Aksi ini tercatat di Audit Log."
        icon={<IconTrash size={17} />}
        onClose={() => !deleting && setDeleteTarget(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={deleting} onClick={() => setDeleteTarget(null)}>
              Batal
            </button>
            <button type="button" className="btn-danger" disabled={deleting} onClick={confirmDelete}>
              {deleting ? "Menghapus…" : "Ya, hapus"}
            </button>
          </>
        }
      >
        <p className="rounded-lg border border-line bg-subtle px-3.5 py-3 text-sm text-ink">
          <strong>
            {deleteTarget ? (DOC_TYPE_LABEL[deleteTarget.document_type] ?? deleteTarget.document_type) : ""}
          </strong>
          <span className="mx-1.5 text-faint">·</span>
          {deleteTarget?.file_name}
        </p>
      </Modal>
    </div>
  );
}
