"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";
import { IconArrowRight, IconEye, IconEyeOff, IconShield } from "@/components/icons";

type Step = "credentials" | "code";
type CodeMode = "totp" | "recovery";

const SHOW_DEMO_ACCOUNTS = process.env.NEXT_PUBLIC_DEMO_MODE !== "false";
const DEMO_PASSWORD = process.env.NEXT_PUBLIC_DEMO_PASSWORD || "Password_123";

interface DemoAccount {
  role: string;
  name: string;
  email: string;
  scopeHint: string;
  badgeClass: string;
}

const DEMO_ACCOUNTS: DemoAccount[] = [
  {
    role: "Super Admin",
    name: "Administrator Ranah",
    email: "admin@ranah.id",
    scopeHint: "Role, User, Audit & Sistem",
    badgeClass: "bg-slate-900 text-white",
  },
  {
    role: "Director",
    name: "Hendra Wijaya",
    email: "direktur@ranah.id",
    scopeHint: "Approve Payroll & Laporan",
    badgeClass: "bg-indigo-100 text-indigo-800",
  },
  {
    role: "HR Admin",
    name: "Nadia Kusuma",
    email: "hr@ranah.id",
    scopeHint: "Karyawan, Absensi & Cuti",
    badgeClass: "bg-emerald-100 text-emerald-800",
  },
  {
    role: "Finance",
    name: "Dimas Pratama",
    email: "finance@ranah.id",
    scopeHint: "Payroll, PPh 21 & Bank CSV",
    badgeClass: "bg-amber-100 text-amber-800",
  },
  {
    role: "Manager",
    name: "Raka Mahendra",
    email: "manager@ranah.id",
    scopeHint: "Approval Tim & Delegasi",
    badgeClass: "bg-sky-100 text-sky-800",
  },
  {
    role: "Karyawan",
    name: "Budi Santoso",
    email: "budi@ranah.id",
    scopeHint: "Check-in, Cuti & Slip Gaji",
    badgeClass: "bg-zinc-100 text-zinc-700",
  },
];

export default function LoginPage() {
  const router = useRouter();
  const [step, setStep] = useState<Step>("credentials");
  const [codeMode, setCodeMode] = useState<CodeMode>("totp");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [activeDemoEmail, setActiveDemoEmail] = useState<string | null>(null);

  async function performLogin(targetEmail: string, targetPassword: string) {
    setBusy(true);
    setError(null);
    try {
      const { data } = await api<{ requires_2fa: boolean; requires_2fa_setup: boolean }>("/auth/login", {
        method: "POST",
        body: { email: targetEmail, password: targetPassword },
      });
      setPassword("");
      setShowPassword(false);
      if (data.requires_2fa) {
        setStep("code");
        setCodeMode("totp");
        setCode("");
      } else if (data.requires_2fa_setup) {
        router.replace("/setup-2fa");
      } else {
        router.replace("/dashboard");
      }
      router.refresh();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Tidak dapat terhubung ke server.");
    } finally {
      setBusy(false);
      setActiveDemoEmail(null);
    }
  }

  async function submitCredentials(e: React.FormEvent) {
    e.preventDefault();
    await performLogin(email, password);
  }

  async function loginAsDemo(acc: DemoAccount) {
    if (busy) return;
    setEmail(acc.email);
    setPassword(DEMO_PASSWORD);
    setActiveDemoEmail(acc.email);
    await performLogin(acc.email, DEMO_PASSWORD);
  }

  async function submitCode(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api("/auth/2fa/verify", { method: "POST", body: { code } });
      router.replace("/dashboard");
      router.refresh();
    } catch (err) {
      if (err instanceof ApiError && err.status === 401 && err.code !== "INVALID_2FA_CODE") {
        setStep("credentials");
        setError("Sesi verifikasi berakhir. Silakan masuk ulang.");
      } else {
        setError(err instanceof ApiError ? err.message : "Tidak dapat terhubung ke server.");
      }
    } finally {
      setBusy(false);
    }
  }

  if (step === "code") {
    return (
      <AuthShell
        eyebrow="Verifikasi Dua Langkah"
        title="Konfirmasi identitas Anda"
        subtitle={
          codeMode === "totp"
            ? "Masukkan kode 6 digit dari aplikasi authenticator Anda untuk melanjutkan ke Ranah."
            : "Masukkan salah satu recovery code 10 karakter yang Anda simpan saat aktivasi 2FA."
        }
        footerNote="Kehilangan perangkat authenticator dan recovery code? Hubungi administrator sistem untuk reset 2FA setelah verifikasi identitas."
      >
        <div
          role="tablist"
          aria-label="Metode verifikasi"
          className="mb-5 grid grid-cols-2 gap-1 rounded-xl border border-line bg-subtle p-1"
        >
          <button
            type="button"
            role="tab"
            aria-selected={codeMode === "totp"}
            onClick={() => {
              setCodeMode("totp");
              setCode("");
              setError(null);
            }}
            className={`min-h-9 rounded-lg px-3 text-[13px] font-medium transition-colors ${
              codeMode === "totp" ? "bg-ink text-white shadow-xs" : "text-muted hover:text-ink"
            }`}
          >
            Kode 6 digit
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={codeMode === "recovery"}
            onClick={() => {
              setCodeMode("recovery");
              setCode("");
              setError(null);
            }}
            className={`min-h-9 rounded-lg px-3 text-[13px] font-medium transition-colors ${
              codeMode === "recovery" ? "bg-ink text-white shadow-xs" : "text-muted hover:text-ink"
            }`}
          >
            Recovery code
          </button>
        </div>

        <form onSubmit={submitCode} className="space-y-4">
          <div>
            <label className="label" htmlFor="code">
              {codeMode === "totp" ? "Kode authenticator" : "Recovery code"}
            </label>
            <input
              id="code"
              className="input h-12 text-center text-lg font-semibold tracking-[0.28em] tabular-nums"
              inputMode={codeMode === "totp" ? "numeric" : "text"}
              autoComplete="one-time-code"
              autoFocus
              required
              maxLength={codeMode === "totp" ? 6 : 16}
              value={code}
              onChange={(e) =>
                setCode(
                  codeMode === "totp"
                    ? e.target.value.replace(/\D/g, "").slice(0, 6)
                    : e.target.value.toUpperCase(),
                )
              }
              placeholder={codeMode === "totp" ? "000000" : "XXXXX-XXXXX"}
            />
          </div>

          <FormError message={error} />

          <div className="space-y-2.5 pt-1">
            <button className="btn-primary min-h-11 w-full" disabled={busy || !code.trim()}>
              <span>{busy ? "Memverifikasi…" : "Verifikasi & masuk"}</span>
              {!busy && <IconArrowRight size={16} className="btn-arrow" />}
            </button>
            <button
              type="button"
              className="btn-secondary min-h-11 w-full"
              disabled={busy}
              onClick={() => {
                setStep("credentials");
                setCode("");
                setError(null);
              }}
            >
              Kembali ke halaman masuk
            </button>
          </div>
        </form>
      </AuthShell>
    );
  }

  const demoCard = SHOW_DEMO_ACCOUNTS ? (
    <section
      aria-label="Akun demo cepat"
      className="rounded-2xl border border-line bg-surface p-5 shadow-xs"
    >
      <div className="flex items-start justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5">
            <IconShield size={14} className="text-brand" />
            <h2 className="text-[13px] font-semibold text-ink">Akun Demo (PT Ranah Nusantara)</h2>
          </div>
          <p className="mt-0.5 text-[11.5px] text-muted">
            Klik salah satu peran untuk langsung masuk · Sandi:{" "}
            <code className="rounded bg-subtle px-1.5 py-0.5 font-mono text-[11px] text-ink">
              {DEMO_PASSWORD}
            </code>
          </p>
        </div>
      </div>

      <div className="mt-3.5 grid grid-cols-1 gap-2 sm:grid-cols-2">
        {DEMO_ACCOUNTS.map((acc) => {
          const isThisLoading = busy && activeDemoEmail === acc.email;
          return (
            <button
              key={acc.email}
              type="button"
              disabled={busy}
              onClick={() => loginAsDemo(acc)}
              className="group flex flex-col items-start rounded-xl border border-line bg-canvas/60 px-3 py-2.5 text-left transition-all hover:border-brand/50 hover:bg-subtle/80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-brand disabled:cursor-not-allowed disabled:opacity-60"
            >
              <div className="flex w-full items-center justify-between gap-1.5">
                <span className={`inline-flex rounded-md px-1.5 py-0.5 text-[10.5px] font-semibold ${acc.badgeClass}`}>
                  {acc.role}
                </span>
                <span className="text-[11px] font-medium text-brand opacity-80 group-hover:opacity-100">
                  {isThisLoading ? "Masuk…" : "Coba →"}
                </span>
              </div>
              <span className="mt-1.5 truncate text-[12.5px] font-medium text-ink">{acc.name}</span>
              <span className="truncate font-mono text-[11px] text-muted">{acc.email}</span>
              <span className="mt-0.5 truncate text-[10.5px] text-faint">{acc.scopeHint}</span>
            </button>
          );
        })}
      </div>
    </section>
  ) : undefined;

  return (
    <AuthShell
      title="Masuk ke akun Anda"
      subtitle="Masukkan email perusahaan dan kata sandi untuk melanjutkan."
      footerNote="Belum menerima tautan aktivasi atau lupa perangkat 2FA? Hubungi tim HR atau administrator."
      belowCard={demoCard}
    >
      <form onSubmit={submitCredentials} className="space-y-4">
        <div>
          <label className="label" htmlFor="email">
            Email perusahaan
          </label>
          <input
            id="email"
            type="email"
            className="input h-11"
            autoComplete="username"
            placeholder="nama@perusahaan.co.id"
            required
            autoFocus
            value={email}
            onChange={(e) => setEmail(e.target.value)}
          />
        </div>

        <div>
          <label className="label" htmlFor="password">
            Kata sandi
          </label>
          <div className="relative">
            <input
              id="password"
              type={showPassword ? "text" : "password"}
              className="input h-11 pr-11"
              autoComplete="current-password"
              placeholder="Masukkan kata sandi"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              aria-label={showPassword ? "Sembunyikan kata sandi" : "Tampilkan kata sandi"}
              aria-pressed={showPassword}
              className="absolute inset-y-0 right-0 inline-flex w-11 items-center justify-center rounded-r-lg text-muted transition-colors hover:text-ink"
            >
              {showPassword ? <IconEyeOff size={18} /> : <IconEye size={18} />}
            </button>
          </div>
        </div>

        <FormError message={error} />

        <div className="pt-1.5">
          <button className="btn-primary min-h-11 w-full" disabled={busy}>
            <span>{busy && !activeDemoEmail ? "Memeriksa kredensial…" : "Masuk"}</span>
            {!busy && <IconArrowRight size={16} className="btn-arrow" />}
          </button>
        </div>
      </form>
    </AuthShell>
  );
}
