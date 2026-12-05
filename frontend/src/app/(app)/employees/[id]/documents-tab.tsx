"use client";

import { useCallback, useEffect, useState } from "react";
import { api, apiForm, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { DOC_TYPE_LABEL, formatBytes, type EmployeeDocument } from "@/lib/types";

interface Props {
  employeeId: string;
  canManage: boolean;
}

function expiryBadge(expiresAt: string | null): { label: string; cls: string } | null {
  if (!expiresAt) return null;
  const today = new Date();
  today.setHours(0, 0, 0, 0);
  const exp = new Date(expiresAt + "T00:00:00");
  const diffDays = Math.ceil((exp.getTime() - today.getTime()) / (1000 * 60 * 60 * 24));
  if (diffDays < 0) return { label: `Kedaluwarsa (${expiresAt})`, cls: "bg-red-100 text-red-700" };
  if (diffDays <= 30) return { label: `Segera habis (${diffDays} hari)`, cls: "bg-amber-100 text-amber-800" };
  return { label: `Berlaku s.d. ${expiresAt}`, cls: "bg-zinc-100 text-zinc-700" };
}

export function DocumentsTab({ employeeId, canManage }: Props) {
  const [docs, setDocs] = useState<EmployeeDocument[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<EmployeeDocument | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [open, setOpen] = useState(false);
  const [docType, setDocType] = useState("KTP");
  const [expiresAt, setExpiresAt] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [modalErr, setModalErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { data } = await api<EmployeeDocument[]>(`/employees/${employeeId}/documents`);
      setDocs(data);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat daftar dokumen.");
    } finally {
      setLoading(false);
    }
  }, [employeeId]);

  useEffect(() => {
    load();
  }, [load]);

  async function download(docId: string) {
    setDownloadingId(docId);
    setError(null);
    try {
      const { data } = await api<{ url: string; expires_in_seconds: number }>(
        `/employees/${employeeId}/documents/${docId}/download`,
      );
      window.open(data.url, "_blank", "noopener,noreferrer");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal membuat tautan unduh dokumen.");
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
        <div>
          <h2 className="text-base font-medium text-ink">Dokumen Privat</h2>
          <p className="text-xs text-muted">
            Disimpan pada private object storage; unduhan memakai Pre-signed URL 3 menit dan tercatat di Audit Log.
          </p>
        </div>
        {canManage && (
          <button
            type="button"
            className="btn-primary min-h-10 px-4 text-xs"
            onClick={() => {
              setModalErr(null);
              setOpen(true);
            }}
          >
            + Unggah Dokumen
          </button>
        )}
      </div>

      <FormError message={error} />

      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-[12px] text-muted">
              <tr>
                <th className="px-5 py-3.5 font-medium">Jenis</th>
                <th className="px-4 py-3.5 font-medium">Nama File</th>
                <th className="px-4 py-3.5 font-medium">Ukuran</th>
                <th className="px-4 py-3.5 font-medium">Masa Berlaku</th>
                <th className="px-5 py-3.5 text-right font-medium">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-100">
              {loading && docs.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-5 py-4">
                    <div className="h-6 animate-pulse rounded bg-surface" />
                  </td>
                </tr>
              ) : docs.length === 0 ? (
                <tr>
                  <td colSpan={5} className="px-5 py-10 text-center text-sm text-muted">
                    Belum ada dokumen tersimpan.
                  </td>
                </tr>
              ) : (
                docs.map((doc) => {
                  const badge = expiryBadge(doc.expires_at);
                  return (
                    <tr key={doc.id} className="transition-colors hover:bg-[#fafaf9]">
                      <td className="px-5 py-3.5">
                        <span className="badge bg-surface font-mono text-xs text-ink">
                          {DOC_TYPE_LABEL[doc.document_type] ?? doc.document_type}
                        </span>
                      </td>
                      <td className="px-4 py-3.5 font-medium text-ink">{doc.file_name}</td>
                      <td className="px-4 py-3.5 font-mono text-xs text-muted">{formatBytes(doc.file_size_bytes)}</td>
                      <td className="px-4 py-3.5">
                        {badge ? <span className={`badge ${badge.cls}`}>{badge.label}</span> : <span className="text-muted">—</span>}
                      </td>
                      <td className="px-5 py-3.5 text-right">
                        <div className="inline-flex items-center gap-3">
                          <button
                            type="button"
                            disabled={downloadingId === doc.id}
                            onClick={() => download(doc.id)}
                            className="text-sm font-medium text-ink underline-offset-4 hover:underline disabled:opacity-50"
                          >
                            {downloadingId === doc.id ? "Menyiapkan…" : "Unduh"}
                          </button>
                          {canManage && (
                            <button
                              type="button"
                              onClick={() => setDeleteTarget(doc)}
                              className="text-sm font-medium text-red-600 underline-offset-4 hover:underline"
                            >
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
      </div>

      <Modal
        open={open}
        title="Unggah Dokumen Privat"
        description="Format didukung: PDF, JPG, atau PNG (maksimal 5 MB, diverifikasi melalui magic bytes)."
        onClose={() => setOpen(false)}
      >
        <form onSubmit={upload} className="space-y-4">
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
              className="block w-full rounded-lg border border-zinc-300 bg-white px-3 py-2 text-sm text-ink file:mr-3 file:rounded-md file:border-0 file:bg-ink file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-white"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
          </div>
          <FormError message={modalErr} />
          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn-secondary" onClick={() => setOpen(false)}>
              Batal
            </button>
            <button className="btn-primary" disabled={busy}>
              {busy ? "Mengunggah…" : "Unggah"}
            </button>
          </div>
        </form>
      </Modal>

      <Modal
        open={deleteTarget !== null}
        title="Hapus dokumen?"
        description="Dokumen akan diarsipkan (soft-delete) dan tidak lagi muncul di daftar maupun dapat diunduh. Aksi ini tercatat di Audit Log."
        onClose={() => setDeleteTarget(null)}
      >
        <p className="rounded-lg border border-zinc-200 bg-surface px-3.5 py-2.5 text-sm text-ink">
          <strong>{deleteTarget ? (DOC_TYPE_LABEL[deleteTarget.document_type] ?? deleteTarget.document_type) : ""}</strong>{" "}
          · {deleteTarget?.file_name}
        </p>
        <div className="mt-5 flex justify-end gap-2">
          <button type="button" className="btn-secondary" onClick={() => setDeleteTarget(null)}>
            Batal
          </button>
          <button type="button" className="btn-danger" disabled={deleting} onClick={confirmDelete}>
            {deleting ? "Menghapus…" : "Ya, Hapus"}
          </button>
        </div>
      </Modal>
    </div>
  );
}
