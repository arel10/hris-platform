"use client";

import Link from "next/link";
import { useState } from "react";
import { apiDownload, apiForm, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import type { ImportResult } from "@/lib/types";

export function ImportClient() {
  const [file, setFile] = useState<File | null>(null);
  const [result, setResult] = useState<ImportResult | null>(null);
  const [busy, setBusy] = useState<"template" | "dry" | "commit" | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function downloadTemplate() {
    setBusy("template");
    setError(null);
    try {
      await apiDownload("/employees/import/template", "template-import-karyawan.xlsx");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengunduh template.");
    } finally {
      setBusy(null);
    }
  }

  async function runImport(dryRun: boolean) {
    if (!file) {
      setError("Pilih file Excel (.xlsx) terlebih dahulu.");
      return;
    }
    setBusy(dryRun ? "dry" : "commit");
    setError(null);
    try {
      const fd = new FormData();
      fd.append("file", file);
      const { data } = await apiForm<ImportResult>(`/employees/import?dry_run=${dryRun ? "true" : "false"}`, fd);
      setResult(data);
    } catch (e) {
      setError(
        e instanceof ApiError
          ? e.details.length > 0
            ? `${e.message} (${e.details.slice(0, 3).map((d) => `${d.field}: ${d.issue}`).join("; ")})`
            : e.message
          : "Proses import gagal.",
      );
    } finally {
      setBusy(null);
    }
  }

  const canCommit = Boolean(result && result.dry_run && result.total_rows > 0 && result.errors.length === 0 && !result.committed);

  return (
    <div className="enter-up max-w-4xl space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
        <div>
          <p className="font-mono text-[13px] text-muted">
            <Link href="/employees" className="hover:text-ink hover:underline">
              Karyawan
            </Link>{" "}
            / Import Massal
          </p>
          <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
            Import Karyawan dari Excel
          </h1>
          <p className="mt-1.5 text-[15px] text-muted">
            Validasi seluruh baris melalui Pratinjau (Dry-Run) sebelum menyimpan secara atomik dan mengirim email aktivasi otomatis.
          </p>
        </div>
        <Link href="/employees" className="btn-secondary">
          ← Kembali
        </Link>
      </div>

      {/* Step 1: Template */}
      <section className="card flex flex-wrap items-center justify-between gap-4 p-6">
        <div>
          <p className="font-mono text-xs text-muted">Langkah 01</p>
          <h2 className="mt-0.5 text-base font-medium text-ink">Unduh Template Excel (.xlsx)</h2>
          <p className="mt-1 text-sm text-muted">
            Gunakan kode departemen, jabatan, dan lokasi kantor aktif dari menu{" "}
            <Link href="/organization" className="font-medium text-ink underline underline-offset-2">
              Organisasi
            </Link>
            . Maksimal 1.000 baris per berkas.
          </p>
        </div>
        <button
          type="button"
          className="btn-secondary"
          disabled={busy !== null}
          onClick={downloadTemplate}
        >
          {busy === "template" ? "Mengunduh…" : "Unduh Template .xlsx"}
        </button>
      </section>

      {/* Step 2: Upload & Dry-Run */}
      <section className="card space-y-4 p-6">
        <div>
          <p className="font-mono text-xs text-muted">Langkah 02</p>
          <h2 className="mt-0.5 text-base font-medium text-ink">Unggah Berkas &amp; Pratinjau Validasi</h2>
          <p className="mt-1 text-sm text-muted">
            Pratinjau tidak mengubah database. Bila seluruh baris valid, tombol <strong>Commit Import</strong> akan aktif.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <input
            type="file"
            accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            aria-label="Pilih file Excel"
            className="block max-w-md flex-1 rounded-lg border border-zinc-300 bg-white px-3 py-2 text-sm text-ink file:mr-3 file:rounded-md file:border-0 file:bg-ink file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-white"
            onChange={(e) => {
              setFile(e.target.files?.[0] ?? null);
              setResult(null);
              setError(null);
            }}
          />
          <button
            type="button"
            className="btn-primary"
            disabled={!file || busy !== null}
            onClick={() => runImport(true)}
          >
            {busy === "dry" ? "Memvalidasi…" : "Pratinjau (Dry-Run)"}
          </button>
        </div>

        <FormError message={error} />
      </section>

      {/* Step 3: Result */}
      {result && (
        <section className="card space-y-5 p-6">
          <div className="flex flex-wrap items-center justify-between gap-4 border-b border-zinc-100 pb-4">
            <div>
              <p className="font-mono text-xs text-muted">
                {result.committed ? "Import Selesai" : "Hasil Pratinjau (Dry-Run)"}
              </p>
              <h2 className="mt-0.5 text-base font-medium text-ink">Ringkasan Validasi</h2>
            </div>
            {canCommit && (
              <button
                type="button"
                className="btn-primary"
                disabled={busy !== null}
                onClick={() => runImport(false)}
              >
                {busy === "commit" ? "Menyimpan data…" : `Commit Import (${result.valid_rows} karyawan)`}
              </button>
            )}
          </div>

          <dl className="grid gap-3 sm:grid-cols-3">
            <Stat label="Total Baris" value={result.total_rows} />
            <Stat label="Baris Valid" value={result.valid_rows} tone="ok" />
            <Stat label="Kesalahan" value={result.errors.length} tone={result.errors.length > 0 ? "err" : "neutral"} />
          </dl>

          {result.committed && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
              <span>
                <strong>{result.created} karyawan</strong> berhasil disimpan dan{" "}
                <strong>{result.activation_emails_queued} email aktivasi</strong> sedang dikirim di latar belakang.
              </span>
              <Link href="/employees" className="font-medium underline underline-offset-2">
                Lihat Daftar Karyawan →
              </Link>
            </div>
          )}

          {result.errors.length > 0 && (
            <div className="overflow-hidden rounded-lg border border-red-200">
              <div className="border-b border-red-200 bg-red-50 px-4 py-2.5 text-xs font-medium text-red-800">
                Perbaiki kesalahan berikut di file Excel lalu jalankan Pratinjau ulang ({result.errors.length} temuan):
              </div>
              <div className="max-h-80 overflow-y-auto">
                <table className="w-full text-left text-sm">
                  <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-xs text-muted">
                    <tr>
                      <th className="px-4 py-2.5 font-medium">Baris</th>
                      <th className="px-4 py-2.5 font-medium">Kolom</th>
                      <th className="px-4 py-2.5 font-medium">Masalah</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-zinc-100">
                    {result.errors.map((err, idx) => (
                      <tr key={`${err.row}-${err.field}-${idx}`}>
                        <td className="px-4 py-2.5 font-mono text-xs font-medium text-ink">#{err.row}</td>
                        <td className="px-4 py-2.5 font-mono text-xs text-muted">{err.field}</td>
                        <td className="px-4 py-2.5 text-red-700">{err.issue}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </section>
      )}
    </div>
  );
}

function Stat({ label, value, tone = "neutral" }: { label: string; value: number; tone?: "neutral" | "ok" | "err" }) {
  const color =
    tone === "ok" ? "text-emerald-700" : tone === "err" ? "text-red-700" : "text-ink";
  return (
    <div className="rounded-lg border border-zinc-200 bg-[#fafaf9] p-4">
      <dt className="font-mono text-xs text-muted">{label}</dt>
      <dd className={`mt-1 font-mono text-2xl font-medium ${color}`}>{value}</dd>
    </div>
  );
}
