"use client";

import { Suspense, useState } from "react";
import { useRouter, useSearchParams } from "next/navigation";
import Link from "next/link";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";

function ActivateForm() {
  const router = useRouter();
  const token = useSearchParams().get("token") ?? "";
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [accept, setAccept] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState(false);
  const [busy, setBusy] = useState(false);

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
    return <AuthShell title="Tautan tidak valid"><p className="text-sm text-zinc-600">Tautan aktivasi tidak lengkap. Gunakan tautan dari email Anda.</p></AuthShell>;
  }
  if (done) {
    return (
      <AuthShell title="Akun aktif" subtitle="Password berhasil disimpan.">
        <Link href="/login" className="btn-primary w-full">Masuk sekarang</Link>
      </AuthShell>
    );
  }
  return (
    <AuthShell title="Aktivasi akun" subtitle="Buat password untuk mengaktifkan akun Anda.">
      <form onSubmit={submit} className="space-y-4">
        <div>
          <label className="label" htmlFor="pw">Password baru</label>
          <input id="pw" type="password" className="input" autoComplete="new-password" required minLength={10}
            value={password} onChange={(e) => setPassword(e.target.value)} />
          <p className="mt-1 text-xs text-zinc-500">Minimal 10 karakter: huruf besar, huruf kecil, dan angka/simbol.</p>
        </div>
        <div>
          <label className="label" htmlFor="pw2">Ulangi password</label>
          <input id="pw2" type="password" className="input" autoComplete="new-password" required
            value={confirm} onChange={(e) => setConfirm(e.target.value)} />
        </div>
        <label className="flex items-start gap-2 text-sm text-zinc-700">
          <input type="checkbox" className="mt-1" checked={accept} onChange={(e) => setAccept(e.target.checked)} />
          <span>Saya telah membaca dan menyetujui Pemberitahuan Privasi Data Karyawan (UU PDP).</span>
        </label>
        <FormError message={error} />
        <button className="btn-primary w-full" disabled={busy || !accept}>{busy ? "Memproses…" : "Aktifkan akun"}</button>
      </form>
    </AuthShell>
  );
}

export default function ActivatePage() {
  return <Suspense><ActivateForm /></Suspense>;
}
