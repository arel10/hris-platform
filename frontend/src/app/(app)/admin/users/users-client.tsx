"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";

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

const STATUS_STYLE: Record<string, string> = {
  ACTIVE: "bg-emerald-100 text-emerald-700",
  PENDING_ACTIVATION: "bg-amber-100 text-amber-700",
  LOCKED: "bg-red-100 text-red-700",
  DISABLED: "bg-zinc-200 text-zinc-700",
};

export function UsersClient({ selfId }: { selfId: string }) {
  const [users, setUsers] = useState<User[]>([]);
  const [roles, setRoles] = useState<Role[]>([]);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [form, setForm] = useState({ email: "", full_name: "", role_id: "" });
  const [openCreate, setOpenCreate] = useState(false);
  const [modal, setModal] = useState<ModalState>({ type: "none" });
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const loadUsers = useCallback(async () => {
    const u = await api<User[]>(`/system/users?page=${page}&per_page=20`);
    setUsers(u.data);
    setPages(Number(u.meta.total_pages) || 1);
    setTotal(Number(u.meta.total_items) || u.data.length);
  }, [page]);

  useEffect(() => {
    api<Role[]>("/system/roles")
      .then((r) => setRoles(r.data))
      .catch((e) => setError(e instanceof ApiError ? e.message : "Gagal memuat daftar role."));
  }, []);

  useEffect(() => {
    loadUsers().catch((e) => setError(e instanceof ApiError ? e.message : "Gagal memuat pengguna."));
  }, [loadUsers]);

  async function run(fn: () => Promise<string | void>) {
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      const m = await fn();
      if (m) setInfo(m);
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
      setOpenCreate(false);
      setPage(1);
      return data.activation_email_sent
        ? "Pengguna dibuat. Email aktivasi dikirim."
        : "Pengguna dibuat, tetapi email aktivasi gagal dikirim. Gunakan 'Kirim ulang aktivasi'.";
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
    <div className="space-y-6">
      <div className="flex items-end justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Pengguna</h1>
          <p className="text-sm text-zinc-600">
            Akun login sistem ({total} pengguna). Akun karyawan juga dibuat otomatis dari modul Employee (Fase 1).
          </p>
        </div>
        <button className="btn-secondary" onClick={() => setOpenCreate((v) => !v)}>
          Pengguna baru
        </button>
      </div>

      {openCreate && (
        <form onSubmit={create} className="card grid gap-3 p-4 sm:grid-cols-4 sm:items-end">
          <div>
            <label className="label" htmlFor="ue">Email</label>
            <input
              id="ue"
              type="email"
              className="input"
              required
              value={form.email}
              onChange={(e) => setForm({ ...form, email: e.target.value })}
            />
          </div>
          <div>
            <label className="label" htmlFor="un">Nama lengkap</label>
            <input
              id="un"
              className="input"
              required
              value={form.full_name}
              onChange={(e) => setForm({ ...form, full_name: e.target.value })}
            />
          </div>
          <div>
            <label className="label" htmlFor="ur">Role</label>
            <select
              id="ur"
              className="input"
              required
              value={form.role_id}
              onChange={(e) => setForm({ ...form, role_id: e.target.value })}
            >
              <option value="">Pilih role…</option>
              {roles.map((r) => (
                <option key={r.id} value={r.id}>{r.name}</option>
              ))}
            </select>
          </div>
          <button className="btn-primary" disabled={busy}>Buat & kirim aktivasi</button>
        </form>
      )}

      <FormError message={error} />
      {info && (
        <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-700">
          {info}
        </p>
      )}

      <div className="card overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-zinc-200 text-xs uppercase tracking-wide text-zinc-500">
            <tr>
              <th className="px-4 py-3">Pengguna</th>
              <th className="px-4 py-3">Role</th>
              <th className="px-4 py-3">Status</th>
              <th className="px-4 py-3">2FA</th>
              <th className="px-4 py-3">Login terakhir</th>
              <th className="px-4 py-3 text-right">Aksi</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-zinc-100">
            {users.map((u) => (
              <tr key={u.id}>
                <td className="px-4 py-3">
                  <p className="font-medium">{u.full_name || "—"}</p>
                  <p className="text-xs text-zinc-500">{u.email}</p>
                </td>
                <td className="px-4 py-3">{u.role_name}</td>
                <td className="px-4 py-3">
                  <span className={`badge ${STATUS_STYLE[u.status] ?? ""}`}>{u.status}</span>
                </td>
                <td className="px-4 py-3">{u.totp_enabled ? "Aktif" : "—"}</td>
                <td className="px-4 py-3 text-zinc-600">
                  {u.last_login_at ? new Date(u.last_login_at).toLocaleString("id-ID") : "—"}
                </td>
                <td className="space-x-3 whitespace-nowrap px-4 py-3 text-right">
                  {u.status === "PENDING_ACTIVATION" && (
                    <button
                      className="text-brand-600 hover:underline"
                      disabled={busy}
                      onClick={() =>
                        run(async () => {
                          await api(`/system/users/${u.id}/resend-activation`, { method: "POST" });
                          return "Email aktivasi dikirim ulang.";
                        })
                      }
                    >
                      Kirim ulang aktivasi
                    </button>
                  )}
                  {u.id !== selfId && (
                    <button
                      className="text-brand-600 hover:underline"
                      disabled={busy}
                      onClick={() => setModal({ type: "role", user: u, roleId: u.role_id })}
                    >
                      Ubah role
                    </button>
                  )}
                  {u.id !== selfId && u.totp_enabled && (
                    <button
                      className="text-brand-600 hover:underline"
                      disabled={busy}
                      onClick={() => setModal({ type: "reset2fa", user: u, reason: "" })}
                    >
                      Reset 2FA
                    </button>
                  )}
                  {u.id !== selfId && (u.status === "ACTIVE" || u.status === "LOCKED") && (
                    <button
                      className="text-red-600 hover:underline"
                      disabled={busy}
                      onClick={() => setModal({ type: "disable", user: u })}
                    >
                      Nonaktifkan
                    </button>
                  )}
                  {u.id !== selfId && u.status === "DISABLED" && (
                    <button
                      className="text-brand-600 hover:underline"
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
                </td>
              </tr>
            ))}
            {users.length === 0 && (
              <tr>
                <td colSpan={6} className="px-4 py-8 text-center text-zinc-500">
                  Belum ada pengguna.
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>

      <div className="flex items-center justify-between text-sm">
        <button className="btn-secondary" disabled={page <= 1} onClick={() => setPage(page - 1)}>
          Sebelumnya
        </button>
        <span className="text-zinc-600">
          Halaman {page} dari {pages}
        </span>
        <button className="btn-secondary" disabled={page >= pages} onClick={() => setPage(page + 1)}>
          Berikutnya
        </button>
      </div>

      {/* Modal: Reset 2FA */}
      <Modal
        open={modal.type === "reset2fa"}
        title="Reset 2FA Pengguna"
        description={
          modal.type === "reset2fa"
            ? `Reset verifikasi dua langkah untuk ${modal.user.email}. Tindakan ini dicatat dengan prioritas HIGH di audit log.`
            : undefined
        }
        onClose={() => !busy && setModal({ type: "none" })}
      >
        {modal.type === "reset2fa" && (
          <form onSubmit={submitReset2FA} className="space-y-4">
            <div>
              <label className="label" htmlFor="reset-reason">
                Alasan / bukti verifikasi identitas manual
              </label>
              <textarea
                id="reset-reason"
                className="input min-h-24"
                required
                minLength={5}
                autoFocus
                placeholder="Contoh: Verifikasi KTP tatap muka di ruang HR karena ponsel lama hilang"
                value={modal.reason}
                onChange={(e) => setModal({ ...modal, reason: e.target.value })}
              />
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModal({ type: "none" })}>
                Batal
              </button>
              <button className="btn-danger" disabled={busy || modal.reason.trim().length < 5}>
                {busy ? "Memproses…" : "Reset 2FA"}
              </button>
            </div>
          </form>
        )}
      </Modal>

      {/* Modal: Ubah Role */}
      <Modal
        open={modal.type === "role"}
        title="Ubah Role Pengguna"
        description={
          modal.type === "role"
            ? `Mengubah role untuk ${modal.user.email} akan mencabut sesi aktif agar izin & status 2FA langsung menyesuaikan.`
            : undefined
        }
        onClose={() => !busy && setModal({ type: "none" })}
      >
        {modal.type === "role" && (
          <form onSubmit={submitChangeRole} className="space-y-4">
            <div>
              <label className="label" htmlFor="change-role">Role baru</label>
              <select
                id="change-role"
                className="input"
                required
                value={modal.roleId}
                onChange={(e) => setModal({ ...modal, roleId: e.target.value })}
              >
                {roles.map((r) => (
                  <option key={r.id} value={r.id}>{r.name}</option>
                ))}
              </select>
            </div>
            <div className="flex justify-end gap-2">
              <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModal({ type: "none" })}>
                Batal
              </button>
              <button className="btn-primary" disabled={busy || modal.roleId === modal.user.role_id}>
                {busy ? "Menyimpan…" : "Simpan role"}
              </button>
            </div>
          </form>
        )}
      </Modal>

      {/* Modal: Nonaktifkan Pengguna */}
      <Modal
        open={modal.type === "disable"}
        title="Nonaktifkan Pengguna"
        description={
          modal.type === "disable"
            ? `Akun ${modal.user.email} tidak dapat login dan seluruh sesi aktifnya akan segera dicabut.`
            : undefined
        }
        onClose={() => !busy && setModal({ type: "none" })}
      >
        <div className="flex justify-end gap-2">
          <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModal({ type: "none" })}>
            Batal
          </button>
          <button type="button" className="btn-danger" disabled={busy} onClick={submitDisable}>
            {busy ? "Memproses…" : "Nonaktifkan"}
          </button>
        </div>
      </Modal>
    </div>
  );
}
