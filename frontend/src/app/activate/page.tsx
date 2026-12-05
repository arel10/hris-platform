"use client";

import { Suspense, useEffect, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";
import { IconCheckCircle, IconLock, IconMail } from "@/components/icons";

function ActivateForm() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const [token, setToken] = useState(() => searchParams.get("token") ?? "");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [accept, setAccept] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const param = searchParams.get("token");
    if (param) {
      setToken(param);
      if (typeof window !== "undefined") {
        window.history.replaceState(null, "", "/activate");
      }
    }
  }, [searchParams]);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    if (password !== confirm) return setError("Konfirmasi password tidak sama.");
    setBusy(true);
    try {
      const { data } = await api<{ requires_2fa_setup: boolean }>("/auth/activate", {
        method: "POST",
        body: { token, new_password: password, accept_privacy: accept },
      });
      setPassword("");
      setConfirm("");
      if (data.requires_2fa_setup) {
        router.replace("/setup-2fa");
        router.refresh();
      } else {
        setDone(true);
      }
    } catch (err) {
      if (err instanceof ApiError) setError(err.details[0]?.issue ?? err.message);
      else setError("Tidak dapat terhubung ke server.");
    } finally {
      setBusy(false);
    }
  }

  if (!token) {
    return (
      <AuthShell
        eyebrow="Aktivasi akun"
        title="Tautan tidak valid"
        subtitle="Tautan aktivasi tidak lengkap atau sudah kedaluwarsa."
      >
        <div className="rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm leading-relaxed text-amber-900">
          Gunakan tautan aktivasi terbaru dari email Anda. Tautan hanya berlaku 48 jam sejak dikirim.
        </div>
        <Link href="/login" className="btn-secondary mt-4 w-full">
          <IconMail size={15} />
          Kembali ke halaman masuk
        </Link>
      </AuthShell>
    );
  }

  if (done) {
    return (
      <AuthShell
        eyebrow="Aktivasi akun"
        title="Akun berhasil aktif"
        subtitle="Password Anda telah disimpan. Anda dapat masuk menggunakan email perusahaan dan password baru."
      >
        <div className="flex flex-col items-center gap-3 rounded-xl border border-emerald-200 bg-emerald-50 px-5 py-6 text-center">
          <span className="grid h-12 w-12 place-items-center rounded-full border border-emerald-200 bg-white text-emerald-600">
            <IconCheckCircle size={24} />
          </span>
          <p className="text-sm leading-relaxed text-emerald-900">
            Akun Anda siap digunakan. Jika role Anda mewajibkan 2FA, Anda akan diarahkan untuk mengaktifkannya saat masuk.
          </p>
        </div>
        <Link href="/login" className="btn-primary mt-4 w-full">
          <IconLock size={15} />
          Masuk sekarang
        </Link>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      eyebrow="Aktivasi akun"
      title="Buat kata sandi akun"
      subtitle="Tetapkan kata sandi yang kuat untuk mengaktifkan akun Ranah Anda."
    >
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="pw">Password baru</label>
          <input
            id="pw"
            type="password"
            className="input"
            autoComplete="new-password"
            required
            minLength={10}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
          />
          <p className="field-hint">Minimal 10 karakter: huruf besar, huruf kecil, dan angka/simbol.</p>
        </div>
        <div>
          <label className="label" htmlFor="pw2">Ulangi password</label>
          <input
            id="pw2"
            type="password"
            className="input"
            autoComplete="new-password"
            required
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
          />
        </div>
        <label className="flex items-start gap-2.5 rounded-xl border border-line bg-subtle/60 px-3.5 py-3 text-[13px] leading-relaxed text-muted">
          <input
            type="checkbox"
            className="mt-0.5 h-4 w-4 accent-accent"
            checked={accept}
            onChange={(e) => setAccept(e.target.checked)}
          />
          <span>
            Saya telah membaca dan menyetujui Pemberitahuan Privasi Data Karyawan (UU PDP).
          </span>
        </label>
        <FormError message={error} />
        <button className="btn-primary w-full" disabled={busy || !accept}>
          {busy ? "Memproses…" : "Aktifkan akun"}
        </button>
      </form>
    </AuthShell>
  );
}

export default function ActivatePage() {
  return (
    <Suspense>
      <ActivateForm />
    </Suspense>
  );
}
