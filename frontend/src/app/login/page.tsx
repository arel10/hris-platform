"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";
import { IconArrowRight, IconEye, IconEyeOff } from "@/components/icons";

type Step = "credentials" | "code";
type CodeMode = "totp" | "recovery";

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

  async function submitCredentials(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const { data } = await api<{ requires_2fa: boolean; requires_2fa_setup: boolean }>("/auth/login", {
        method: "POST",
        body: { email, password },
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
    }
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

  return (
    <AuthShell
      title="Masuk ke akun Anda"
      subtitle="Masukkan email perusahaan dan kata sandi untuk melanjutkan."
      footerNote="Belum menerima tautan aktivasi atau lupa perangkat 2FA? Hubungi tim HR atau administrator."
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
            <span>{busy ? "Memeriksa kredensial…" : "Masuk"}</span>
            {!busy && <IconArrowRight size={16} className="btn-arrow" />}
          </button>
        </div>
      </form>
    </AuthShell>
  );
}
