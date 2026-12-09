"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, Avatar, InfoField, PageHeader } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconArrowRight,
  IconBriefcase,
  IconCheckCircle,
  IconDownload,
  IconEye,
  IconEyeOff,
  IconKey,
  IconLock,
  IconMail,
  IconMapPin,
  IconShield,
} from "@/components/icons";
import { EMP_STATUS_LABEL, EMP_STATUS_STYLE, type EmployeeDetail } from "@/lib/types";

interface ProfileProps {
  fullName: string;
  email: string;
  roleName: string;
  totpEnabled: boolean;
  requires2FA: boolean;
}

function passwordScore(value: string): number {
  let score = 0;
  if (value.length >= 10) score += 1;
  if (/[A-Z]/.test(value)) score += 1;
  if (/[a-z]/.test(value)) score += 1;
  if (/[0-9]/.test(value)) score += 1;
  if (/[^A-Za-z0-9]/.test(value)) score += 1;
  return Math.min(score, 4);
}

export function ProfileClient({ fullName, email, roleName, totpEnabled, requires2FA }: ProfileProps) {
  const [emp, setEmp] = useState<EmployeeDetail | null>(null);
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [showCur, setShowCur] = useState(false);
  const [showNext, setShowNext] = useState(false);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [modalErr, setModalErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [pdpBusy, setPdpBusy] = useState(false);
  const [passwordOpen, setPasswordOpen] = useState(false);

  async function downloadMyPDP() {
    setPdpBusy(true);
    setMsg(null);
    try {
      const res = await fetch("/api/v1/employees/me/pdp-export?download=true", {
        credentials: "include",
      });
      if (!res.ok) {
        let errText = "Gagal mengunduh salinan data pribadi.";
        try {
          const j = (await res.json()) as { error?: { message?: string } };
          if (j?.error?.message) errText = j.error.message;
        } catch {
          /* ignore */
        }
        throw new Error(errText);
      }
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      const code = emp?.employee_code ? emp.employee_code.toLowerCase() : "saya";
      a.href = url;
      a.download = `ranah-data-pribadi-${code}.json`;
      document.body.appendChild(a);
      a.click();
      a.remove();
      URL.revokeObjectURL(url);
      setMsg({ ok: true, text: "Salinan data pribadi Anda (JSON) berhasil diunduh dan tercatat di log audit." });
    } catch (err) {
      setMsg({ ok: false, text: err instanceof Error ? err.message : "Gagal mengunduh salinan data pribadi." });
    } finally {
      setPdpBusy(false);
    }
  }

  useEffect(() => {
    const ctrl = new AbortController();
    api<EmployeeDetail>("/employees/me", { signal: ctrl.signal })
      .then((res) => setEmp(res.data))
      .catch((e) => {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setEmp(null);
      });
    return () => ctrl.abort();
  }, []);

  function closePasswordModal() {
    if (busy) return;
    setPasswordOpen(false);
    setCurrent("");
    setNext("");
    setShowCur(false);
    setShowNext(false);
    setModalErr(null);
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    setMsg(null);
    try {
      await api("/auth/me/password", {
        method: "PATCH",
        body: { current_password: current, new_password: next },
      });
      setMsg({ ok: true, text: "Password berhasil diubah. Sesi di perangkat lain telah dikeluarkan." });
      setCurrent("");
      setNext("");
      setShowCur(false);
      setShowNext(false);
      setPasswordOpen(false);
    } catch (err) {
      setModalErr(
        err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengubah password.",
      );
    } finally {
      setBusy(false);
    }
  }

  const score = passwordScore(next);

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Akun"
        title="Profil & Keamanan"
        description={
          <>
            {fullName || email} · <span className="font-mono text-[13px]">{email}</span>
          </>
        }
        actions={
          <button type="button" className="btn-secondary btn-sm" onClick={() => setPasswordOpen(true)}>
            <IconKey size={15} />
            Ubah password
          </button>
        }
      />

      {msg && <Alert tone={msg.ok ? "success" : "danger"} title={msg.ok ? "Berhasil" : "Gagal"} onClose={() => setMsg(null)}>{msg.text}</Alert>}

      <div className="grid gap-5 lg:grid-cols-[minmax(0,1fr)_360px]">
        <div className="space-y-5">
          {/* Account summary */}
          <section className="card overflow-hidden">
            <div className="border-b border-line bg-subtle/40 p-5 sm:p-6">
              <div className="flex flex-wrap items-center gap-4">
                <Avatar name={fullName || email} size="xl" />
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="truncate text-lg font-semibold tracking-tight text-ink">{fullName || email}</h2>
                    <span className="badge-brand">
                      <IconShield size={11} /> {roleName}
                    </span>
                  </div>
                  <p className="mt-1 flex items-center gap-1.5 truncate text-[13px] text-muted">
                    <IconMail size={13} /> {email}
                  </p>
                </div>
              </div>
            </div>
            <dl className="grid gap-5 p-5 sm:grid-cols-2 sm:p-6">
              <InfoField label="Email kantor" value={email} icon={<IconMail size={13} />} />
              <InfoField label="Role aktif" value={roleName} icon={<IconShield size={13} />} />
              <InfoField label="Verifikasi 2FA" value={totpEnabled ? "Aktif (TOTP)" : requires2FA ? "Wajib — belum aktif" : "Belum aktif"} icon={<IconCheckCircle size={13} />} />
              <InfoField label="Status keamanan" value={totpEnabled ? "Akun terlindungi" : "Tingkatkan keamanan akun"} icon={<IconLock size={13} />} />
            </dl>
          </section>

          {/* Employee data */}
          {emp && (
            <section className="card p-5 sm:p-6">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-line pb-4">
                <div>
                  <p className="text-[11px] font-medium uppercase tracking-wide text-muted">Data kepegawaian saya</p>
                  <div className="mt-1.5 flex flex-wrap items-center gap-2">
                    <h2 className="text-[15px] font-semibold text-ink">{emp.full_name}</h2>
                    <span className="badge-neutral font-mono text-[11px]">{emp.employee_code}</span>
                    <span className={EMP_STATUS_STYLE[emp.employment_status] ?? "badge-neutral"}>
                      {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
                    </span>
                  </div>
                </div>
                <Link href={`/employees/${emp.id}`} className="btn-secondary btn-sm">
                  Lihat detail
                  <IconArrowRight size={14} />
                </Link>
              </div>

              <div className="mt-4 grid gap-5 sm:grid-cols-2">
                <InfoField
                  label="Posisi saat ini"
                  value={emp.employment ? emp.employment.position_title : "—"}
                  icon={<IconBriefcase size={13} />}
                />
                <InfoField
                  label="Departemen"
                  value={emp.employment ? emp.employment.department_name : "—"}
                  icon={<IconBriefcase size={13} />}
                />
                <InfoField
                  label="Lokasi kantor"
                  value={emp.employment ? emp.employment.office_location_name : "—"}
                  icon={<IconMapPin size={13} />}
                />
                <InfoField label="Tanggal bergabung" value={emp.join_date} mono icon={<IconCheckCircle size={13} />} />
              </div>
            </section>
          )}

          {/* Password card */}
          <section className="card p-5 sm:p-6">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <h2 className="text-[15px] font-semibold text-ink">Password akun</h2>
                <p className="mt-1 max-w-xl text-[13px] leading-relaxed text-muted">
                  Gunakan minimal 10 karakter dengan kombinasi huruf besar, huruf kecil, dan angka atau simbol.
                  Mengubah password akan mengeluarkan sesi di perangkat lain.
                </p>
              </div>
              <button type="button" className="btn-secondary btn-sm" onClick={() => setPasswordOpen(true)}>
                Ubah password
              </button>
            </div>
            <div className="mt-4 flex items-start gap-2.5 rounded-lg border border-line bg-subtle/60 px-3.5 py-2.5 text-xs leading-relaxed text-muted">
              <IconLock size={15} className="mt-0.5 shrink-0" />
              <span>Password disimpan sebagai hash Argon2id. Tim HR tidak dapat melihat password Anda.</span>
            </div>
          </section>

          {/* UU PDP Data Subject Access */}
          {emp && (
            <section className="card p-5 sm:p-6">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <h2 className="text-[15px] font-semibold text-ink">Privasi &amp; Hak Subjek Data (UU PDP)</h2>
                  <p className="mt-1 max-w-xl text-[13px] leading-relaxed text-muted">
                    Sesuai UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi, Anda berhak memperoleh salinan
                    terstruktur seluruh data pribadi, riwayat pekerjaan, absensi, cuti, dan slip gaji Anda.
                  </p>
                </div>
                <button
                  type="button"
                  className="btn-secondary btn-sm"
                  disabled={pdpBusy}
                  onClick={downloadMyPDP}
                >
                  <IconDownload size={15} />
                  {pdpBusy ? "Menyiapkan…" : "Unduh Salinan Data Pribadi"}
                </button>
              </div>
              <div className="mt-4 flex items-start gap-2.5 rounded-lg border border-line bg-subtle/60 px-3.5 py-2.5 text-xs leading-relaxed text-muted">
                <IconShield size={15} className="mt-0.5 shrink-0" />
                <span>
                  Berkas JSON berisi data pribadi lengkap termasuk NIK &amp; rekening bank. Simpan di tempat aman;
                  setiap pengunduhan tercatat di log audit keamanan.
                </span>
              </div>
            </section>
          )}
        </div>

        {/* Security sidebar */}
        <div className="space-y-5">
          <section className="card p-5">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h2 className="text-[15px] font-semibold text-ink">Verifikasi dua langkah</h2>
                <p className="mt-1 text-[13px] leading-relaxed text-muted">
                  {totpEnabled
                    ? "Akun Anda dilindungi authenticator TOTP."
                    : "Lindungi akun dengan Google Authenticator, Authy, atau 1Password."}
                </p>
              </div>
              <span className={totpEnabled ? "badge-success" : requires2FA ? "badge-warning" : "badge-neutral"}>
                {totpEnabled ? "Aktif" : requires2FA ? "Wajib" : "Belum"}
              </span>
            </div>
            {!totpEnabled ? (
              <Link href="/setup-2fa" className="btn-primary btn-sm mt-4 w-full">
                <IconShield size={15} />
                Aktifkan 2FA sekarang
              </Link>
            ) : (
              <div className="mt-4 flex items-start gap-2.5 rounded-lg border border-emerald-200 bg-emerald-50 px-3.5 py-2.5 text-xs leading-relaxed text-emerald-800">
                <IconCheckCircle size={15} className="mt-0.5 shrink-0" />
                <span>Perangkat hilang? Hubungi Super Admin untuk reset 2FA setelah verifikasi identitas.</span>
              </div>
            )}
          </section>

          <section className="card p-5">
            <h2 className="text-[15px] font-semibold text-ink">Praktik keamanan</h2>
            <ul className="mt-3 space-y-3 text-[13px] leading-relaxed text-muted">
              <li className="flex items-start gap-2.5">
                <IconCheckCircle size={15} className="mt-0.5 shrink-0 text-emerald-600" />
                Jangan bagikan password atau kode OTP kepada siapa pun.
              </li>
              <li className="flex items-start gap-2.5">
                <IconCheckCircle size={15} className="mt-0.5 shrink-0 text-emerald-600" />
                Selalu logout setelah menggunakan perangkat bersama.
              </li>
              <li className="flex items-start gap-2.5">
                <IconCheckCircle size={15} className="mt-0.5 shrink-0 text-emerald-600" />
                Simpan recovery code 2FA di tempat aman dan terpisah.
              </li>
            </ul>
          </section>
        </div>
      </div>

      <Modal
        open={passwordOpen}
        size="md"
        icon={<IconKey size={18} />}
        eyebrow="Keamanan akun"
        title="Ubah password"
        description="Sesi di perangkat lain akan dikeluarkan setelah password berhasil diubah."
        onClose={closePasswordModal}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={closePasswordModal}>
              Batal
            </button>
            <button type="submit" form="password-form" className="btn-primary" disabled={busy || next.length < 10}>
              {busy ? "Menyimpan…" : "Simpan password"}
            </button>
          </>
        }
      >
        <form id="password-form" onSubmit={submit} className="space-y-4">
          <div>
            <label className="label" htmlFor="cur">Password saat ini</label>
            <div className="relative">
              <input
                id="cur"
                type={showCur ? "text" : "password"}
                className="input pr-12"
                required
                autoComplete="current-password"
                value={current}
                onChange={(e) => setCurrent(e.target.value)}
              />
              <button
                type="button"
                onClick={() => setShowCur((v) => !v)}
                aria-label={showCur ? "Sembunyikan password" : "Tampilkan password"}
                className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-md text-muted hover:text-ink"
              >
                {showCur ? <IconEyeOff size={16} /> : <IconEye size={16} />}
              </button>
            </div>
          </div>
          <div>
            <label className="label" htmlFor="new">Password baru</label>
            <div className="relative">
              <input
                id="new"
                type={showNext ? "text" : "password"}
                className="input pr-12"
                required
                minLength={10}
                autoComplete="new-password"
                value={next}
                onChange={(e) => setNext(e.target.value)}
              />
              <button
                type="button"
                onClick={() => setShowNext((v) => !v)}
                aria-label={showNext ? "Sembunyikan password" : "Tampilkan password"}
                className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-r-md text-muted hover:text-ink"
              >
                {showNext ? <IconEyeOff size={16} /> : <IconEye size={16} />}
              </button>
            </div>
            <div className="mt-2 flex gap-1" aria-hidden="true">
              {[0, 1, 2, 3].map((i) => (
                <span
                  key={i}
                  className={`h-1 flex-1 rounded-full ${
                    i < score ? (score <= 2 ? "bg-amber-400" : "bg-emerald-500") : "bg-line"
                  }`}
                />
              ))}
            </div>
            <p className="field-hint">Minimal 10 karakter: huruf besar, huruf kecil, dan angka/simbol.</p>
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>
    </div>
  );
}
