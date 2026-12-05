"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";

type Step = "credentials" | "code";
type CodeMode = "totp" | "recovery";

function ArrowIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 16 16"
      fill="none"
      aria-hidden="true"
      className="btn-arrow"
    >
      <path
        d="M3.5 8H12.5M12.5 8L8.5 4M12.5 8L8.5 12"
        stroke="currentColor"
        strokeWidth="1.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
    </svg>
  );
}

function EyeIcon({ visible }: { visible: boolean }) {
  if (visible) {
    return (
      <svg width="18" height="18" viewBox="0 0 20 20" fill="none" aria-hidden="true">
        <path
          d="M3 3L17 17M8.5 8.6A2.5 2.5 0 0 0 11.4 11.5M5.3 5.5C3.5 6.7 2.2 8.5 1.8 10C2.7 13.3 6 15.5 10 15.5C11.4 15.5 12.7 15.2 13.8 14.6M8.2 4.7C8.8 4.6 9.4 4.5 10 4.5C14 4.5 17.3 6.7 18.2 10C17.8 11.3 17.1 12.4 16.1 13.3"
          stroke="currentColor"
          strokeWidth="1.5"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      </svg>
    );
  }
  return (
    <svg width="18" height="18" viewBox="0 0 20 20" fill="none" aria-hidden="true">
      <path
        d="M1.8 10C2.7 6.7 6 4.5 10 4.5C14 4.5 17.3 6.7 18.2 10C17.3 13.3 14 15.5 10 15.5C6 15.5 2.7 13.3 1.8 10Z"
        stroke="currentColor"
        strokeWidth="1.5"
      />
      <circle cx="10" cy="10" r="2.5" stroke="currentColor" strokeWidth="1.5" />
    </svg>
  );
}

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
        eyebrow="Langkah 2 dari 2 · 2FA"
        title="Verifikasi dua langkah"
        subtitle={
          codeMode === "totp"
            ? "Masukkan kode 6 digit dari aplikasi authenticator Anda untuk membuka sesi penuh."
            : "Masukkan salah satu recovery code 10 karakter yang Anda simpan saat setup 2FA."
        }
        footerNote="Kehilangan perangkat authenticator dan recovery code? Hubungi Super Admin untuk reset 2FA setelah verifikasi identitas."
      >
        <div
          role="tablist"
          aria-label="Metode verifikasi"
          className="mb-5 grid grid-cols-2 gap-1 rounded-lg bg-surface p-1"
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
            className={`min-h-10 rounded-md px-3 text-[13px] font-medium transition-colors ${codeMode === "totp" ? "bg-white text-ink shadow-xs" : "text-muted hover:text-ink"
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
            className={`min-h-10 rounded-md px-3 text-[13px] font-medium transition-colors ${codeMode === "recovery" ? "bg-white text-ink shadow-xs" : "text-muted hover:text-ink"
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
              className="input text-center font-mono text-base tracking-[0.28em]"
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
            <button className="btn-primary w-full" disabled={busy || !code.trim()}>
              <span>{busy ? "Memverifikasi…" : "Verifikasi dan masuk"}</span>
              {!busy && <ArrowIcon />}
            </button>
            <button
              type="button"
              className="btn-secondary w-full"
              disabled={busy}
              onClick={() => {
                setStep("credentials");
                setCode("");
                setError(null);
              }}
            >
              Kembali ke login
            </button>
          </div>
        </form>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      eyebrow="Akses Internal"
      title="Masuk ke akun Anda"
      subtitle="Gunakan email perusahaan dan password untuk membuka portal HRIS."
      footerNote="Belum menerima tautan aktivasi atau lupa perangkat 2FA? Hubungi Super Admin atau tim HR perusahaan Anda."
    >
      <form onSubmit={submitCredentials} className="space-y-4">
        <div>
          <label className="label" htmlFor="email">
            Email perusahaan
          </label>
          <input
            id="email"
            type="email"
            className="input"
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
            Password
          </label>
          <div className="relative">
            <input
              id="password"
              type={showPassword ? "text" : "password"}
              className="input pr-11"
              autoComplete="current-password"
              placeholder="Masukkan password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />
            <button
              type="button"
              onClick={() => setShowPassword((v) => !v)}
              aria-label={showPassword ? "Sembunyikan password" : "Tampilkan password"}
              aria-pressed={showPassword}
              className="absolute inset-y-0 right-0 inline-flex w-11 items-center justify-center rounded-r-lg text-muted transition-colors hover:text-ink focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-ink"
            >
              <EyeIcon visible={showPassword} />
            </button>
          </div>
        </div>

        <FormError message={error} />

        <div className="pt-1">
          <button className="btn-primary w-full" disabled={busy}>
            <span>{busy ? "Memverifikasi kredensial…" : "Masuk ke dashboard"}</span>
            {!busy && <ArrowIcon />}
          </button>
        </div>
      </form>
    </AuthShell>
  );
}
