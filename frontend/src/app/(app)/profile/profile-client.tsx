"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { EMP_STATUS_LABEL, EMP_STATUS_STYLE, type EmployeeDetail } from "@/lib/types";

interface ProfileProps {
  fullName: string;
  email: string;
  roleName: string;
  totpEnabled: boolean;
  requires2FA: boolean;
}

export function ProfileClient({ fullName, email, roleName, totpEnabled, requires2FA }: ProfileProps) {
  const [emp, setEmp] = useState<EmployeeDetail | null>(null);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [showCur, setShowCur] = useState(false);
  const [showNext, setShowNext] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api<EmployeeDetail>("/employees/me")
      .then((res) => setEmp(res.data))
      .catch(() => setEmp(null));
  }, []);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setMsg(null);
    try {
      await api("/auth/me/password", {
        method: "PATCH",
        body: { current_password: current, new_password: next },
      });
      setMsg({ ok: true, text: "Password berhasil diubah. Sesi di perangkat lain telah dikeluarkan." });
      setCurrent("");
      setNext("");
    } catch (err) {
      setMsg({
        ok: false,
        text: err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengubah password.",
      });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="enter-up max-w-2xl space-y-6">
      <div className="border-b border-zinc-200/80 pb-6">
        <p className="font-mono text-[13px] text-muted">Akun · {roleName}</p>
        <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
          Profil &amp; Keamanan
        </h1>
        <p className="mt-1.5 text-[15px] text-muted">
          {fullName || email} · <span className="font-mono text-[13px]">{email}</span>
        </p>
      </div>

      {/* Data kepegawaian sendiri (jika akun terhubung dengan data employees) */}
      {emp && (
        <section className="card space-y-4 p-6">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <p className="font-mono text-xs text-muted">Data Kepegawaian Saya</p>
              <div className="mt-1 flex flex-wrap items-center gap-2">
                <h2 className="text-base font-medium text-ink">{emp.full_name}</h2>
                <span className="font-mono text-xs text-muted">{emp.employee_code}</span>
                <span className={`badge ${EMP_STATUS_STYLE[emp.employment_status] ?? "bg-zinc-100 text-zinc-700"}`}>
                  {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
                </span>
              </div>
              {emp.employment && (
                <p className="mt-1 text-sm text-muted">
                  {emp.employment.position_title} · {emp.employment.department_name} · {emp.employment.office_location_name}
                </p>
              )}
            </div>
            <Link href={`/employees/${emp.id}`} className="btn-secondary min-h-9 px-4 text-xs">
              Lihat data kepegawaian →
            </Link>
          </div>
        </section>
      )}

      {/* 2FA */}
      <section className="card space-y-4 p-6">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="text-base font-medium text-ink">Verifikasi dua langkah (2FA)</h2>
            <p className="mt-1 text-sm text-muted">
              {totpEnabled
                ? "Akun Anda dilindungi authenticator TOTP. Hubungi Super Admin bila perangkat hilang dan perlu reset."
                : "Lindungi akun Anda dengan aplikasi authenticator (Google Authenticator, Authy, atau 1Password)."}
            </p>
          </div>
          <span
            className={`badge shrink-0 ${
              totpEnabled ? "bg-emerald-100 text-emerald-800" : "bg-amber-100 text-amber-800"
            }`}
          >
            {totpEnabled ? "Aktif" : requires2FA ? "Wajib" : "Belum aktif"}
          </span>
        </div>
        {!totpEnabled && (
          <div>
            <Link href="/setup-2fa" className="btn-secondary">
              Aktifkan 2FA sekarang
            </Link>
          </div>
        )}
      </section>

      {/* Password */}
      <form onSubmit={submit} className="card space-y-4 p-6">
        <h2 className="text-base font-medium text-ink">Ubah password</h2>
        <div>
          <label className="label" htmlFor="cur">Password saat ini</label>
          <div className="relative">
            <input
              id="cur"
              type={showCur ? "text" : "password"}
              className="input pr-24"
              required
              autoComplete="current-password"
              value={current}
              onChange={(e) => setCurrent(e.target.value)}
            />
            <button
              type="button"
              onClick={() => setShowCur((v) => !v)}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded px-2 py-1 font-mono text-xs text-muted hover:text-ink"
            >
              {showCur ? "Sembunyi" : "Lihat"}
            </button>
          </div>
        </div>
        <div>
          <label className="label" htmlFor="new">Password baru</label>
          <div className="relative">
            <input
              id="new"
              type={showNext ? "text" : "password"}
              className="input pr-24"
              required
              minLength={10}
              autoComplete="new-password"
              value={next}
              onChange={(e) => setNext(e.target.value)}
            />
            <button
              type="button"
              onClick={() => setShowNext((v) => !v)}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 rounded px-2 py-1 font-mono text-xs text-muted hover:text-ink"
            >
              {showNext ? "Sembunyi" : "Lihat"}
            </button>
          </div>
          <p className="mt-1 text-xs text-muted">
            Minimal 10 karakter: kombinasi huruf besar, huruf kecil, dan angka/simbol.
          </p>
        </div>
        {msg &&
          (msg.ok ? (
            <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-sm text-emerald-800">
              {msg.text}
            </p>
          ) : (
            <FormError message={msg.text} />
          ))}
        <button className="btn-primary" disabled={busy}>
          {busy ? "Menyimpan…" : "Simpan password"}
        </button>
      </form>
    </div>
  );
}
