"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import QRCode from "qrcode";
import { api, ApiError } from "@/lib/api";
import { AuthShell, FormError } from "@/components/auth-shell";
import { Alert } from "@/components/ui";
import { IconCheckCircle, IconCopy, IconKey, IconShield } from "@/components/icons";

export default function Setup2FAPage() {
  const router = useRouter();
  const [secret, setSecret] = useState("");
  const [qr, setQr] = useState("");
  const [code, setCode] = useState("");
  const [recovery, setRecovery] = useState<string[] | null>(null);
  const [saved, setSaved] = useState(false);
  const [copied, setCopied] = useState(false);
  const [copyErr, setCopyErr] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const started = useRef(false);
  const copyTimer = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
    };
  }, []);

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
      const { data } = await api<{ recovery_codes: string[] }>("/auth/2fa/confirm", {
        method: "POST",
        body: { code },
      });
      setSecret("");
      setQr("");
      setCode("");
      setRecovery(data.recovery_codes);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Gagal memverifikasi kode.");
    } finally {
      setBusy(false);
    }
  }

  if (recovery) {
    return (
      <AuthShell
        eyebrow="Keamanan akun"
        title="Simpan recovery code"
        subtitle="Kode ini hanya ditampilkan sekali. Simpan di tempat aman; tiap kode hanya dapat dipakai satu kali."
      >
        <Alert tone="warning" title="Jangan tutup halaman ini sebelum menyimpan kode">
          Tanpa recovery code, Anda harus menghubungi Super Admin untuk memulihkan akses bila perangkat hilang.
        </Alert>

        <ul className="mt-4 grid grid-cols-2 gap-2 rounded-lg border border-line bg-subtle p-3 font-mono text-[13px] text-ink">
          {recovery.map((c) => (
            <li key={c} className="rounded border border-line bg-surface px-2 py-1.5 text-center tracking-wide">
              {c}
            </li>
          ))}
        </ul>

        <button
          type="button"
          className="btn-secondary mt-3 w-full"
          onClick={async () => {
            setCopyErr(null);
            try {
              await navigator.clipboard.writeText(recovery.join("\n"));
              setCopied(true);
              if (copyTimer.current !== null) window.clearTimeout(copyTimer.current);
              copyTimer.current = window.setTimeout(() => setCopied(false), 2000);
            } catch {
              setCopyErr("Gagal menyalin otomatis. Pilih dan salin kode secara manual.");
            }
          }}
        >
          {copied ? <IconCheckCircle size={15} /> : <IconCopy size={15} />}
          {copied ? "Tersalin" : "Salin semua kode"}
        </button>
        <FormError message={copyErr} />

        <label className="mt-4 flex items-start gap-2.5 rounded-xl border border-line bg-subtle/60 px-3.5 py-3 text-[13px] leading-relaxed text-muted">
          <input
            type="checkbox"
            className="mt-0.5 h-4 w-4 accent-accent"
            checked={saved}
            onChange={(e) => setSaved(e.target.checked)}
          />
          <span>Saya sudah menyimpan recovery code di tempat yang aman.</span>
        </label>

        <button
          className="btn-primary mt-4 w-full"
          disabled={!saved}
          onClick={() => {
            router.replace("/dashboard");
            router.refresh();
          }}
        >
          Lanjut ke dashboard
        </button>
      </AuthShell>
    );
  }

  return (
    <AuthShell
      eyebrow="Keamanan akun"
      title="Aktifkan autentikasi dua faktor"
      subtitle="Pindai QR code menggunakan Google Authenticator, Authy, atau 1Password, lalu masukkan kode 6 digit untuk mengonfirmasi."
    >
      <div className="flex flex-col items-center gap-3">
        {qr ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={qr} alt="QR code TOTP" width={192} height={192} className="rounded-xl border border-line bg-white p-2" />
        ) : (
          <div className="skeleton h-48 w-48 rounded-xl" />
        )}
        {secret && (
          <div className="w-full rounded-lg border border-line bg-subtle px-3.5 py-2.5 text-center">
            <p className="text-[11px] text-muted">Tidak bisa memindai? Masukkan kunci manual:</p>
            <code className="mt-1 block select-all break-all font-mono text-[13px] font-medium text-ink">{secret}</code>
          </div>
        )}
      </div>

      <form onSubmit={confirm} className="mt-5 space-y-4">
        <div>
          <label className="label" htmlFor="code">Kode 6 digit</label>
          <input
            id="code"
            inputMode="numeric"
            pattern="[0-9]{6}"
            maxLength={6}
            className="input text-center font-mono text-base tracking-[0.3em]"
            required
            autoComplete="one-time-code"
            value={code}
            onChange={(e) => setCode(e.target.value.replace(/\D/g, ""))}
            placeholder="123456"
          />
        </div>
        <FormError message={error} />
        <button className="btn-primary w-full" disabled={busy || !secret}>
          <IconShield size={15} />
          {busy ? "Memverifikasi…" : "Konfirmasi & aktifkan"}
        </button>
        {error && !secret && (
          <Link href="/login" className="btn-secondary w-full">
            Kembali ke halaman masuk
          </Link>
        )}
      </form>

      <p className="mt-4 flex items-start gap-2 text-[11px] leading-relaxed text-faint">
        <IconKey size={13} className="mt-0.5 shrink-0" />
        Kode TOTP berlaku 30 detik. Setelah aktif, Anda akan menerima 8 recovery code sekali pakai.
      </p>
    </AuthShell>
  );
}
