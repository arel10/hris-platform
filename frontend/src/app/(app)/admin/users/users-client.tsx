"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, Avatar, EmptyState, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconCheckCircle,
  IconKey,
  IconMail,
  IconRefresh,
  IconShield,
  IconUserPlus,
  IconXCircle,
} from "@/components/icons";

interface User {
  id: string;
  email: string;
  full_name: string;
  role_id: string;
  role_code: string;
  role_name: string;
  status: string;
  totp_enabled: boolean;
  last_login_at: string | null;
}

interface Role {
  id: string;
  name: string;
  code: string;
}

type ModalState =
  | { type: "none" }
  | { type: "reset2fa"; user: User; reason: string }
  | { type: "disable"; user: User }
  | { type: "role"; user: User; roleId: string };

const STATUS_LABEL: Record<string, string> = {
  ACTIVE: "Aktif",
  PENDING_ACTIVATION: "Menunggu aktivasi",
  LOCKED: "Terkunci",
  DISABLED: "Nonaktif",
};

const STATUS_TONE: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  ACTIVE: "success",
  PENDING_ACTIVATION: "warning",
  LOCKED: "danger",
  DISABLED: "neutral",
};

export function UsersClient({ selfId }: { selfId: string }) {
  const [users, setUsers] = useState<User[]>([]);
  const [roles, setRoles] = useState<Role[]>([]);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [form, setForm] = useState({ email: "", full_name: "", role_id: "" });
  const [createOpen, setCreateOpen] = useState(false);
  const [modal, setModal] = useState<ModalState>({ type: "none" });
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<{ text: string; tone: "success" | "warning" } | null>(null);
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);

  const loadUsers = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const u = await api<User[]>(`/system/users?page=${page}&per_page=20`, { signal });
      setUsers(u.data);
      setPages(Number(u.meta.total_pages) || 1);
      setTotal(Number(u.meta.total_items) || u.data.length);
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [page]);

  useEffect(() => {
    const ctrl = new AbortController();
    api<Role[]>("/system/roles", { signal: ctrl.signal })
      .then((r) => setRoles(r.data))
      .catch((e) => {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar role.");
      });
    return () => ctrl.abort();
  }, []);

  useEffect(() => {
    const ctrl = new AbortController();
    loadUsers(ctrl.signal).catch((e) => {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat pengguna.");
    });
    return () => ctrl.abort();
  }, [loadUsers]);

  async function run(fn: () => Promise<string | { text: string; tone: "success" | "warning" } | void>) {
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      const m = await fn();
      if (typeof m === "string") setInfo({ text: m, tone: "success" });
      else if (m) setInfo(m);
      setModal({ type: "none" });
      await loadUsers();
    } catch (e) {
      setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Aksi gagal.");
    } finally {
      setBusy(false);
    }
  }

  const create = (e: React.FormEvent) => {
    e.preventDefault();
    run(async () => {
      const { data } = await api<{ activation_email_sent: boolean }>("/system/users", {
        method: "POST",
        body: form,
      });
      setForm({ email: "", full_name: "", role_id: "" });
      setCreateOpen(false);
      setPage(1);
      return data.activation_email_sent
        ? { tone: "success" as const, text: "Pengguna dibuat. Email aktivasi dikirim." }
        : {
            tone: "warning" as const,
            text: "Pengguna dibuat, tetapi email aktivasi gagal dikirim. Gunakan 'Kirim aktivasi' setelah SMTP siap.",
          };
    });
  };

  const submitReset2FA = (e: React.FormEvent) => {
    e.preventDefault();
    if (modal.type !== "reset2fa") return;
    run(async () => {
      await api(`/system/users/${modal.user.id}/reset-2fa`, {
        method: "POST",
        body: { reason: modal.reason },
      });
      return `2FA untuk ${modal.user.email} berhasil direset. Pengguna wajib mendaftarkan ulang saat login berikutnya.`;
    });
  };

  const submitChangeRole = (e: React.FormEvent) => {
    e.preventDefault();
    if (modal.type !== "role") return;
    run(async () => {
      await api(`/system/users/${modal.user.id}/role`, {
        method: "PATCH",
        body: { role_id: modal.roleId },
      });
      return `Role ${modal.user.email} berhasil diperbarui. Sesi lama telah dicabut.`;
    });
  };

  const submitDisable = () => {
    if (modal.type !== "disable") return;
    run(async () => {
      await api(`/system/users/${modal.user.id}/status`, {
        method: "PATCH",
        body: { status: "DISABLED" },
      });
      return `Akun ${modal.user.email} dinonaktifkan.`;
    });
  };

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Administrasi sistem"
        title="Pengguna"
        description={`Akun login sistem (${total} pengguna). Akun karyawan juga dibuat otomatis dari modul Karyawan.`}
        actions={
          <button type="button" className="btn-primary btn-sm" onClick={() => setCreateOpen(true)}>
            <IconUserPlus size={15} />
            Pengguna baru
          </button>
        }
      />

      {info && (
        <Alert tone={info.tone} title={info.tone === "warning" ? "Perhatian" : "Berhasil"} onClose={() => setInfo(null)}>
          {info.text}
        </Alert>
      )}
      {error && <Alert tone="danger" title="Terjadi kesalahan" onClose={() => setError(null)}>{error}</Alert>}

      <section className="table-shell">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="text-[13px] font-medium text-ink">Akun login</span>
            <span className="badge-neutral">{total} pengguna</span>
          </div>
          <span className="text-[11px] text-muted">Perubahan role & 2FA tercatat di audit log</span>
        </div>

        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[880px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Pengguna</th>
                <th className="th-cell">Role</th>
                <th className="th-cell">Status</th>
                <th className="th-cell">2FA</th>
                <th className="th-cell">Login terakhir</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && users.length === 0 ? (
                <TableSkeleton cols={6} rows={5} />
              ) : users.length === 0 ? (
                <tr>
                  <td colSpan={6} className="table-stack-plain">
                    <EmptyState icon={<IconKey size={22} />} title="Belum ada pengguna" description="Tambahkan akun pengguna atau impor karyawan untuk membuat akun otomatis." />
                  </td>
                </tr>
              ) : (
                users.map((u) => (
                  <tr key={u.id} className="transition-colors hover:bg-subtle/50">
                    <td className="td-cell" data-label="Pengguna">
                      <div className="flex min-w-0 items-center gap-3">
                        <Avatar name={u.full_name || u.email} size="md" />
                        <div className="min-w-0">
                          <p className="truncate font-medium text-ink">{u.full_name || "—"}</p>
                          <p className="truncate text-[11px] text-muted">{u.email}</p>
                        </div>
                      </div>
                    </td>
                    <td className="td-cell" data-label="Role">
                      <span className="badge-info">{u.role_name}</span>
                    </td>
                    <td className="td-cell" data-label="Status">
                      <StatusBadge tone={STATUS_TONE[u.status] ?? "neutral"} dot>{STATUS_LABEL[u.status] ?? u.status}</StatusBadge>
                    </td>
                    <td className="td-cell" data-label="2FA">
                      {u.totp_enabled ? (
                        <span className="inline-flex items-center gap-1.5 text-xs font-medium text-emerald-700">
                          <IconCheckCircle size={14} /> Aktif
                        </span>
                      ) : (
                        <span className="inline-flex items-center gap-1.5 text-xs text-muted">
                          <IconXCircle size={14} /> Belum
                        </span>
                      )}
                    </td>
                    <td className="td-cell text-muted" data-label="Login terakhir">
                      {u.last_login_at ? new Date(u.last_login_at).toLocaleString("id-ID", { dateStyle: "medium", timeStyle: "short" }) : "—"}
                    </td>
                    <td className="td-cell text-right" data-label="Aksi">
                      <div className="flex flex-wrap items-center justify-end gap-x-3 gap-y-1.5">
                        {u.status === "PENDING_ACTIVATION" && (
                          <button
                            type="button"
                            className="text-xs font-medium text-brand hover:underline underline-offset-4"
                            disabled={busy}
                            onClick={() =>
                              run(async () => {
                                const { data } = await api<{ activation_email_sent?: boolean }>(
                                  `/system/users/${u.id}/resend-activation`,
                                  { method: "POST" },
                                );
                                return data?.activation_email_sent === false
                                  ? {
                                      tone: "warning" as const,
                                      text: "Token aktivasi baru dibuat, tetapi pengiriman email gagal. Cek konfigurasi SMTP.",
                                    }
                                  : { tone: "success" as const, text: "Email aktivasi dikirim ulang." };
                              })
                            }
                          >
                            Kirim aktivasi
                          </button>
                        )}
                        {u.id !== selfId && (
                          <button
                            type="button"
                            className="text-xs font-medium text-brand hover:underline underline-offset-4"
                            disabled={busy}
                            onClick={() => setModal({ type: "role", user: u, roleId: u.role_id })}
                          >
                            Ubah role
                          </button>
                        )}
                        {u.id !== selfId && u.totp_enabled && (
                          <button
                            type="button"
                            className="text-xs font-medium text-brand hover:underline underline-offset-4"
                            disabled={busy}
                            onClick={() => setModal({ type: "reset2fa", user: u, reason: "" })}
                          >
                            Reset 2FA
                          </button>
                        )}
                        {u.id !== selfId && (u.status === "ACTIVE" || u.status === "LOCKED") && (
                          <button
                            type="button"
                            className="text-xs font-medium text-red-600 hover:underline underline-offset-4"
                            disabled={busy}
                            onClick={() => setModal({ type: "disable", user: u })}
                          >
                            Nonaktifkan
                          </button>
                        )}
                        {u.id !== selfId && u.status === "DISABLED" && (
                          <button
                            type="button"
                            className="text-xs font-medium text-brand hover:underline underline-offset-4"
                            disabled={busy}
                            onClick={() =>
                              run(async () => {
                                await api(`/system/users/${u.id}/status`, {
                                  method: "PATCH",
                                  body: { status: "ACTIVE" },
                                });
                                return `Akun ${u.email} diaktifkan kembali.`;
                              })
                            }
                          >
                            Aktifkan
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        <Pagination page={page} pages={pages} total={total} label="pengguna" onPrev={() => setPage((p) => p - 1)} onNext={() => setPage((p) => p + 1)} />
      </section>

      {/* Modal: tambah pengguna */}
      <Modal
        open={createOpen}
        size="lg"
        icon={<IconUserPlus size={18} />}
        eyebrow="Akun baru"
        title="Tambah pengguna"
        description="Pengguna akan menerima email aktivasi. Akun tanpa aktivasi tidak dapat login."
        onClose={() => !busy && setCreateOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setCreateOpen(false)}>
              Batal
            </button>
            <button type="submit" form="user-create-form" className="btn-primary" disabled={busy}>
              {busy ? "Memproses…" : "Buat & kirim aktivasi"}
            </button>
          </>
        }
      >
        <form id="user-create-form" onSubmit={create} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="ue">
                Email kantor <span className="text-red-500">*</span>
              </label>
              <div className="relative">
                <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
                  <IconMail size={15} />
                </span>
                <input
                  id="ue"
                  type="email"
                  className="input pl-9"
                  required
                  value={form.email}
                  onChange={(e) => setForm({ ...form, email: e.target.value })}
                />
              </div>
            </div>
            <div>
              <label className="label" htmlFor="un">
                Nama lengkap <span className="text-red-500">*</span>
              </label>
              <input
                id="un"
                className="input"
                required
                value={form.full_name}
                onChange={(e) => setForm({ ...form, full_name: e.target.value })}
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="ur">
              Role <span className="text-red-500">*</span>
            </label>
            <select
              id="ur"
              className="input"
              required
              value={form.role_id}
              onChange={(e) => setForm({ ...form, role_id: e.target.value })}
            >
              <option value="">Pilih role…</option>
              {roles.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name} ({r.code})
                </option>
              ))}
            </select>
            <p className="field-hint">Role menentukan permission granular dan data scope akun.</p>
          </div>
          <div className="flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-3 text-xs leading-relaxed text-emerald-900">
            <IconShield size={15} className="mt-0.5 shrink-0 text-accent" />
            <span>Peran sensitif mewajibkan 2FA. Pengguna akan diarahkan menyiapkan authenticator saat aktivasi.</span>
          </div>
          <FormError message={error} />
        </form>
      </Modal>

      {/* Modal: Reset 2FA */}
      <Modal
        open={modal.type === "reset2fa"}
        icon={<IconRefresh size={18} />}
        eyebrow="Tindakan sensitif"
        title="Reset 2FA pengguna"
        description={
          modal.type === "reset2fa"
            ? `Reset verifikasi dua langkah untuk ${modal.user.email}. Tindakan ini dicatat dengan prioritas HIGH di audit log.`
            : undefined
        }
        onClose={() => !busy && setModal({ type: "none" })}
        footer={
          modal.type === "reset2fa" ? (
            <>
              <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModal({ type: "none" })}>
                Batal
              </button>
              <button type="submit" form="reset-2fa-form" className="btn-danger" disabled={busy || modal.reason.trim().length < 5}>
                {busy ? "Memproses…" : "Reset 2FA"}
              </button>
            </>
          ) : undefined
        }
      >
        {modal.type === "reset2fa" && (
          <form id="reset-2fa-form" onSubmit={submitReset2FA} className="space-y-4">
            <div>
              <label className="label" htmlFor="reset-reason">
                Alasan / bukti verifikasi identitas manual <span className="text-red-500">*</span>
              </label>
              <textarea
                id="reset-reason"
                className="input min-h-24"
                rows={4}
                required
                minLength={5}
                autoFocus
                placeholder="Contoh: Verifikasi KTP tatap muka di ruang HR karena ponsel lama hilang"
                value={modal.reason}
                onChange={(e) => setModal({ ...modal, reason: e.target.value })}
              />
              <p className="field-hint">Minimal 5 karakter. Alasan disimpan pada audit log.</p>
            </div>
            <FormError message={error} />
          </form>
        )}
      </Modal>

      {/* Modal: Ubah Role */}
      <Modal
        open={modal.type === "role"}
        icon={<IconShield size={18} />}
        eyebrow="Perubahan akses"
        title="Ubah role pengguna"
        description={
          modal.type === "role"
            ? `Mengubah role untuk ${modal.user.email} akan mencabut sesi aktif agar izin & status 2FA langsung menyesuaikan.`
            : undefined
        }
        onClose={() => !busy && setModal({ type: "none" })}
        footer={
          modal.type === "role" ? (
            <>
              <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModal({ type: "none" })}>
                Batal
              </button>
              <button type="submit" form="change-role-form" className="btn-primary" disabled={busy || modal.roleId === modal.user.role_id}>
                {busy ? "Menyimpan…" : "Simpan role"}
              </button>
            </>
          ) : undefined
        }
      >
        {modal.type === "role" && (
          <form id="change-role-form" onSubmit={submitChangeRole} className="space-y-4">
            <div>
              <label className="label" htmlFor="change-role">
                Role baru <span className="text-red-500">*</span>
              </label>
              <select
                id="change-role"
                className="input"
                required
                value={modal.roleId}
                onChange={(e) => setModal({ ...modal, roleId: e.target.value })}
              >
                {roles.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name} ({r.code})
                  </option>
                ))}
              </select>
            </div>
            <div className="rounded-lg border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs leading-relaxed text-amber-900">
              Sesi aktif pengguna akan dicabut. Pengguna perlu login ulang dengan permission terbaru.
            </div>
            <FormError message={error} />
          </form>
        )}
      </Modal>

      {/* Modal: Nonaktifkan Pengguna */}
      <Modal
        open={modal.type === "disable"}
        icon={<IconXCircle size={18} />}
        eyebrow="Konfirmasi"
        title="Nonaktifkan pengguna"
        description={
          modal.type === "disable"
            ? `Akun ${modal.user.email} tidak dapat login dan seluruh sesi aktifnya akan segera dicabut.`
            : undefined
        }
        onClose={() => !busy && setModal({ type: "none" })}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModal({ type: "none" })}>
              Batal
            </button>
            <button type="button" className="btn-danger" disabled={busy} onClick={submitDisable}>
              {busy ? "Memproses…" : "Nonaktifkan"}
            </button>
          </>
        }
      >
        <div className="rounded-lg border border-red-200 bg-red-50 px-3.5 py-2.5 text-sm leading-relaxed text-red-800">
          Pengguna tidak akan dapat mengakses sistem sampai akun diaktifkan kembali oleh administrator.
        </div>
      </Modal>
    </div>
  );
}
