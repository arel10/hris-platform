"use client";

import { useState } from "react";
import { useRouter } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";

type Step = "credentials" | "code";

export default function LoginPage() {
  const router = useRouter();
  const [step, setStep] = useState<Step>("credentials");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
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
        setError("Sesi verifikasi berakhir. Silakan login ulang.");
      } else {
        setError(err instanceof ApiError ? err.message : "Tidak dapat terhubung ke server.");
      }
    } finally {
      setBusy(false);
    }
  }

  if (step === "code") {
    return (
      <AuthShell title="Verifikasi dua langkah" subtitle="Masukkan kode 6 digit dari aplikasi authenticator, atau salah satu recovery code.">
        <form onSubmit={submitCode} className="space-y-4">
          <div>
            <label className="label" htmlFor="code">Kode verifikasi</label>
            <input id="code" className="input tracking-widest" autoComplete="one-time-code" autoFocus required
              value={code} onChange={(e) => setCode(e.target.value)} placeholder="123456" />
          </div>
          <FormError message={error} />
          <button className="btn-primary w-full" disabled={busy}>{busy ? "Memverifikasi…" : "Verifikasi"}</button>
          <button type="button" className="w-full text-sm text-zinc-600 hover:underline"
            onClick={() => { setStep("credentials"); setCode(""); setError(null); }}>
            Kembali
          </button>
        </form>
      </AuthShell>
    );
  }

  return (
    <AuthShell title="Masuk" subtitle="Gunakan akun perusahaan Anda.">
      <form onSubmit={submitCredentials} className="space-y-4">
        <div>
          <label className="label" htmlFor="email">Email</label>
          <input id="email" type="email" className="input" autoComplete="username" required autoFocus
            value={email} onChange={(e) => setEmail(e.target.value)} />
        </div>
        <div>
          <label className="label" htmlFor="password">Password</label>
          <input id="password" type="password" className="input" autoComplete="current-password" required
            value={password} onChange={(e) => setPassword(e.target.value)} />
        </div>
        <FormError message={error} />
        <button className="btn-primary w-full" disabled={busy}>{busy ? "Memproses…" : "Masuk"}</button>
      </form>
    </AuthShell>
  );
}
