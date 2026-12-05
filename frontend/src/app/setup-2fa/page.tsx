"use client";

import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import QRCode from "qrcode";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";

export default function Setup2FAPage() {
  const router = useRouter();
  const [secret, setSecret] = useState("");
  const [qr, setQr] = useState("");
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState<string[] | null>(null);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const started = useRef(false);

  useEffect(() => {
    if (started.current) return; // hindari double-invoke pada React strict mode (setiap setup menimpa secret)
    started.current = true;
    api<{ secret: string; otpauth_uri: string }>("/auth/2fa/setup", { method: "POST" })
      .then(async ({ data }) => {
        setSecret(data.secret);
        setQr(await QRCode.toDataURL(data.otpauth_uri, { width: 192, margin: 1 }));
      })
      .catch((e) => {
        if (e instanceof ApiError && e.code === "2FA_ALREADY_ENABLED") router.replace("/dashboard");
        else setError(e instanceof ApiError ? e.message : "Gagal memulai setup 2FA.");
      });
  }, [router]);

  async function confirm(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const { data } = await api<{ recovery_codes: string[] }>("/auth/2fa/confirm", { method: "POST", body: { code } });
      setRecovery(data.recovery_codes);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Gagal memverifikasi kode.");
    } finally {
      setBusy(false);
    }
  }

  if (recovery) {
    return (
      <AuthShell title="Simpan recovery code" subtitle="Kode ini hanya ditampilkan sekali. Simpan di tempat aman; tiap kode hanya dapat dipakai satu kali.">
        <ul className="grid grid-cols-2 gap-2 rounded-lg bg-zinc-100 p-3 font-mono text-sm">
          {recovery.map((c) => <li key={c}>{c}</li>)}
        </ul>
        <button type="button" className="btn-secondary mt-3 w-full"
          onClick={() => navigator.clipboard.writeText(recovery.join("\n"))}>Salin semua</button>
        <label className="mt-4 flex items-start gap-2 text-sm text-zinc-700">
          <input type="checkbox" className="mt-1" checked={saved} onChange={(e) => setSaved(e.target.checked)} />
          <span>Saya sudah menyimpan recovery code.</span>
        </label>
        <button className="btn-primary mt-4 w-full" disabled={!saved}
          onClick={() => { router.replace("/dashboard"); router.refresh(); }}>Lanjut ke dashboard</button>
      </AuthShell>
    );
  }

  return (
    <AuthShell title="Aktifkan 2FA" subtitle="Pindai QR code berikut menggunakan Google Authenticator, Authy, atau 1Password, lalu masukkan kode 6 digit untuk mengonfirmasi.">
      <div className="flex flex-col items-center gap-3">
        {qr ? <img src={qr} alt="QR code TOTP" width={192} height={192} className="rounded-lg border border-zinc-200" />
            : <div className="h-48 w-48 animate-pulse rounded-lg bg-zinc-100" />}
        {secret && (
          <p className="text-center text-xs text-zinc-500">
            Tidak bisa memindai? Masukkan kunci manual:<br />
            <code className="select-all break-all font-mono text-zinc-800">{secret}</code>
          </p>
        )}
      </div>
      <form onSubmit={confirm} className="mt-5 space-y-4">
        <div>
          <label className="label" htmlFor="code">Kode 6 digit</label>
          <input id="code" inputMode="numeric" pattern="[0-9]{6}" maxLength={6} className="input tracking-widest" required
            autoComplete="one-time-code" value={code} onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))} placeholder="123456" />
        </div>
        <FormError message={error} />
        <button className="btn-primary w-full" disabled={busy || !secret}>{busy ? "Memverifikasi…" : "Konfirmasi & aktifkan"}</button>
      </form>
    </AuthShell>
  );
}
