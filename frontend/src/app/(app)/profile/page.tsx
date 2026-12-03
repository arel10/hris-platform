"use client";

import { useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";

export default function ProfilePage() {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setMsg(null);
    try {
      await api("/auth/me/password", { method: "PATCH", body: { current_password: current, new_password: next } });
      setMsg({ ok: true, text: "Password berhasil diubah. Sesi di perangkat lain telah dikeluarkan." });
      setCurrent("");
      setNext("");
    } catch (err) {
      setMsg({ ok: false, text: err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengubah password." });
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="max-w-md space-y-6">
      <h1 className="text-2xl font-semibold tracking-tight">Profil & Keamanan</h1>
      <form onSubmit={submit} className="card space-y-4 p-5">
        <h2 className="font-medium">Ubah password</h2>
        <div>
          <label className="label" htmlFor="cur">Password saat ini</label>
          <input id="cur" type="password" className="input" required autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} />
        </div>
        <div>
          <label className="label" htmlFor="new">Password baru</label>
          <input id="new" type="password" className="input" required minLength={10} autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} />
          <p className="mt-1 text-xs text-zinc-500">Minimal 10 karakter: huruf besar, huruf kecil, dan angka/simbol.</p>
        </div>
        {msg && (msg.ok
          ? <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-3 py-2 text-sm text-emerald-700">{msg.text}</p>
          : <FormError message={msg.text} />)}
        <button className="btn-primary" disabled={busy}>{busy ? "Menyimpan…" : "Simpan password"}</button>
      </form>
    </div>
  );
}
