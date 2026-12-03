"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";

interface User {
  id: string; email: string; full_name: string; role_id: string; role_code: string; role_name: string;
  status: string; totp_enabled: boolean; last_login_at: string | null;
}
interface Role { id: string; name: string; code: string }

const STATUS_STYLE: Record<string, string> = {
  ACTIVE: "bg-emerald-100 text-emerald-700",
  PENDING_ACTIVATION: "bg-amber-100 text-amber-700",
  LOCKED: "bg-red-100 text-red-700",
  DISABLED: "bg-zinc-200 text-zinc-700",
};

export function UsersClient({ selfId }: { selfId: string }) {
  const [users, setUsers] = useState<User[]>([]);
  const [roles, setRoles] = useState<Role[]>([]);
  const [form, setForm] = useState({ email: "", full_name: "", role_id: "" });
  const [open, setOpen] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    const [u, r] = await Promise.all([api<User[]>("/system/users?per_page=100"), api<Role[]>("/system/roles")]);
    setUsers(u.data);
    setRoles(r.data);
  }, []);
  useEffect(() => { load().catch((e) => setError(e.message)); }, [load]);

  async function run(fn: () => Promise<string | void>) {
    setBusy(true); setError(null); setInfo(null);
    try { const m = await fn(); if (m) setInfo(m); await load(); }
    catch (e) { setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Aksi gagal."); }
    finally { setBusy(false); }
  }

  const create = (e: React.FormEvent) => {
    e.preventDefault();
    run(async () => {
      const { data } = await api<{ activation_email_sent: boolean }>("/system/users", { method: "POST", body: form });
      setForm({ email: "", full_name: "", role_id: "" });
      setOpen(false);
      return data.activation_email_sent ? "Pengguna dibuat. Email aktivasi dikirim." : "Pengguna dibuat, tetapi email aktivasi gagal dikirim. Gunakan 'Kirim ulang aktivasi'.";
    });
  };

  const reset2fa = (u: User) => {
    const reason = prompt(`Reset 2FA untuk ${u.email}.\nMasukkan alasan / bukti verifikasi identitas manual (wajib, dicatat di audit log):`);
    if (!reason) return;
    run(async () => { await api(`/system/users/${u.id}/reset-2fa`, { method: "POST", body: { reason } }); return "2FA direset. Pengguna harus mendaftarkan ulang saat login berikutnya."; });
  };

  return (
    <div className="space-y-6">
      <div className="flex items-end justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Pengguna</h1>
          <p className="text-sm text-zinc-600">Akun login sistem. Akun karyawan dibuat otomatis dari modul Employee (Fase 1).</p>
        </div>
        <button className="btn-secondary" onClick={() => setOpen((v) => !v)}>Pengguna baru</button>
      </div>

      {open && (
        <form onSubmit={create} className="card grid gap-3 p-4 sm:grid-cols-4 sm:items-end">
          <div>
            <label className="label" htmlFor="ue">Email</label>
            <input id="ue" type="email" className="input" required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
          </div>
          <div>
            <label className="label" htmlFor="un">Nama lengkap</label>
            <input id="un" className="input" required value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} />
          </div>
          <div>
            <label className="label" htmlFor="ur">Role</label>
            <select id="ur" className="input" required value={form.role_id} onChange={(e) => setForm({ ...form, role_id: e.target.value })}>
              <option value="">Pilih role…</option>
              {roles.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}
            </select>
          </div>
          <button className="btn-primary" disabled={busy}>Buat & kirim aktivasi</button>
        </form>
      )}

      <FormError message={error} />
      {info && <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-700">{info}</p>}

      <div className="card overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-zinc-200 text-xs uppercase tracking-wide text-zinc-500">
            <tr><th className="px-4 py-3">Pengguna</th><th className="px-4 py-3">Role</th><th className="px-4 py-3">Status</th><th className="px-4 py-3">2FA</th><th className="px-4 py-3">Login terakhir</th><th className="px-4 py-3 text-right">Aksi</th></tr>
          </thead>
          <tbody className="divide-y divide-zinc-100">
            {users.map((u) => (
              <tr key={u.id}>
                <td className="px-4 py-3"><p className="font-medium">{u.full_name || "—"}</p><p className="text-xs text-zinc-500">{u.email}</p></td>
                <td className="px-4 py-3">{u.role_name}</td>
                <td className="px-4 py-3"><span className={`badge ${STATUS_STYLE[u.status] ?? ""}`}>{u.status}</span></td>
                <td className="px-4 py-3">{u.totp_enabled ? "Aktif" : "—"}</td>
                <td className="px-4 py-3 text-zinc-600">{u.last_login_at ? new Date(u.last_login_at).toLocaleString("id-ID") : "—"}</td>
                <td className="space-x-3 px-4 py-3 text-right">
                  {u.status === "PENDING_ACTIVATION" && (
                    <button className="text-brand-600 hover:underline" disabled={busy}
                      onClick={() => run(async () => { await api(`/system/users/${u.id}/resend-activation`, { method: "POST" }); return "Email aktivasi dikirim ulang."; })}>Kirim ulang aktivasi</button>
                  )}
                  {u.id !== selfId && u.totp_enabled && <button className="text-brand-600 hover:underline" disabled={busy} onClick={() => reset2fa(u)}>Reset 2FA</button>}
                  {u.id !== selfId && (u.status === "ACTIVE" || u.status === "LOCKED") && (
                    <button className="text-red-600 hover:underline" disabled={busy}
                      onClick={() => confirm(`Nonaktifkan ${u.email}?`) && run(async () => { await api(`/system/users/${u.id}/status`, { method: "PATCH", body: { status: "DISABLED" } }); })}>Nonaktifkan</button>
                  )}
                  {u.id !== selfId && u.status === "DISABLED" && (
                    <button className="text-brand-600 hover:underline" disabled={busy}
                      onClick={() => run(async () => { await api(`/system/users/${u.id}/status`, { method: "PATCH", body: { status: "ACTIVE" } }); })}>Aktifkan</button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
