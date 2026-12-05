"use client";

import Link from "next/link";
import { useState } from "react";
import { apiDownload, apiForm, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Alert, PageHeader } from "@/components/ui";
import {
  IconArrowRight,
  IconCheckCircle,
  IconDownload,
  IconFileText,
  IconRefresh,
  IconUpload,
  IconXCircle,
} from "@/components/icons";
import type { ImportResult } from "@/lib/types";

type Step = 1 | 2 | 3;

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

  const canCommit = Boolean(
    result && result.dry_run && result.total_rows > 0 && result.errors.length === 0 && !result.committed,
  );
  const activeStep: Step = result ? 3 : file ? 2 : 1;

  return (
    <div className="enter-up mx-auto max-w-5xl space-y-6">
      <PageHeader
        eyebrow="Manajemen SDM · Import massal"
        title="Import karyawan dari Excel"
        description="Validasi seluruh baris melalui pratinjau (dry-run) sebelum menyimpan secara atomik dan mengirim email aktivasi otomatis."
        actions={
          <Link href="/employees" className="btn-secondary btn-sm">
            <IconArrowLeftInline />
            Kembali ke daftar
          </Link>
        }
      />

      <ol className="grid gap-2 sm:grid-cols-3">
        {[
          { step: 1, title: "Unduh template", hint: "Format standar .xlsx" },
          { step: 2, title: "Unggah & validasi", hint: "Pratinjau tanpa menyimpan" },
          { step: 3, title: "Commit import", hint: "Simpan & kirim aktivasi" },
        ].map((s) => {
          const done = s.step < activeStep;
          const current = s.step === activeStep;
          return (
            <li
              key={s.step}
              className={`flex items-center gap-3 rounded-lg border px-3.5 py-3 ${
                current
                  ? "border-brand-200 bg-brand-soft"
                  : done
                    ? "border-emerald-200 bg-emerald-50/60"
                    : "border-line bg-surface"
              }`}
            >
              <span
                className={`grid h-8 w-8 shrink-0 place-items-center rounded-full font-mono text-[12px] font-semibold ${
                  done
                    ? "bg-emerald-600 text-white"
                    : current
                      ? "bg-brand text-white"
                      : "border border-line bg-subtle text-muted"
                }`}
              >
                {done ? <IconCheckCircle size={15} /> : `0${s.step}`}
              </span>
              <div className="min-w-0">
                <p className={`text-[13px] font-medium ${current ? "text-brand" : "text-ink"}`}>{s.title}</p>
                <p className="truncate text-[11px] text-muted">{s.hint}</p>
              </div>
            </li>
          );
        })}
      </ol>

      {error && (
        <Alert tone="danger" title="Import gagal" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {/* Step 1 */}
      <section className="card flex flex-wrap items-center justify-between gap-4 p-5 sm:p-6">
        <div className="flex items-start gap-3">
          <span className="icon-tile">
            <IconDownload size={17} />
          </span>
          <div>
            <p className="text-xs font-medium text-brand">Langkah 01</p>
            <h2 className="mt-0.5 text-[15px] font-semibold text-ink">Unduh template Excel (.xlsx)</h2>
            <p className="mt-1 max-w-xl text-[13px] leading-relaxed text-muted">
              Gunakan kode departemen, jabatan, dan lokasi kantor aktif dari menu{" "}
              <Link href="/organization" className="font-medium text-brand underline underline-offset-2">
                Organisasi
              </Link>
              . Maksimal 1.000 baris per berkas.
            </p>
          </div>
        </div>
        <button type="button" className="btn-secondary btn-sm" disabled={busy !== null} onClick={downloadTemplate}>
          <IconDownload size={15} />
          {busy === "template" ? "Mengunduh…" : "Unduh template"}
        </button>
      </section>

      {/* Step 2 */}
      <section className="card space-y-4 p-5 sm:p-6">
        <div className="flex items-start gap-3">
          <span className="icon-tile">
            <IconUpload size={17} />
          </span>
          <div>
            <p className="text-xs font-medium text-brand">Langkah 02</p>
            <h2 className="mt-0.5 text-[15px] font-semibold text-ink">Unggah berkas &amp; pratinjau validasi</h2>
            <p className="mt-1 max-w-xl text-[13px] leading-relaxed text-muted">
              Pratinjau tidak mengubah database. Bila seluruh baris valid, tombol <strong>Commit Import</strong> akan aktif.
            </p>
          </div>
        </div>

        <label
          htmlFor="import-file"
          className="flex cursor-pointer flex-col items-center justify-center gap-2 rounded-xl border border-dashed border-line-strong bg-subtle/50 px-6 py-8 text-center transition-colors hover:border-brand-200 hover:bg-brand-soft/40"
        >
          <span className="grid h-11 w-11 place-items-center rounded-full border border-line bg-surface text-muted">
            <IconFileText size={20} />
          </span>
          <span className="text-[13px] font-medium text-ink">
            {file ? file.name : "Pilih berkas Excel (.xlsx)"}
          </span>
          <span className="text-[11px] text-muted">
            {file ? `${(file.size / 1024).toFixed(1)} KB · klik untuk mengganti` : "Klik area ini untuk memilih berkas"}
          </span>
          <input
            id="import-file"
            type="file"
            accept=".xlsx,application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
            className="sr-only"
            onChange={(e) => {
              setFile(e.target.files?.[0] ?? null);
              setResult(null);
              setError(null);
            }}
          />
        </label>

        <div className="flex flex-wrap items-center justify-between gap-3">
          <p className="text-[11px] text-muted">Format: .xlsx · maksimal 1.000 baris · satu baris per karyawan.</p>
          <button
            type="button"
            className="btn-primary btn-sm"
            disabled={!file || busy !== null}
            onClick={() => runImport(true)}
          >
            <IconRefresh size={15} />
            {busy === "dry" ? "Memvalidasi…" : "Pratinjau (dry-run)"}
          </button>
        </div>
      </section>

      {/* Step 3 */}
      {result && (
        <section className="card space-y-5 p-5 sm:p-6">
          <div className="flex flex-wrap items-center justify-between gap-4 border-b border-line pb-4">
            <div className="flex items-start gap-3">
              <span className={`icon-tile ${result.errors.length === 0 ? "border-emerald-200 bg-emerald-50 text-emerald-700" : "border-amber-200 bg-amber-50 text-amber-700"}`}>
                {result.errors.length === 0 ? <IconCheckCircle size={17} /> : <IconXCircle size={17} />}
              </span>
              <div>
                <p className="text-xs font-medium text-brand">
                  {result.committed ? "Import selesai" : "Langkah 03 · Hasil pratinjau"}
                </p>
                <h2 className="mt-0.5 text-[15px] font-semibold text-ink">Ringkasan validasi</h2>
              </div>
            </div>
            {canCommit && (
              <button type="button" className="btn-primary btn-sm" disabled={busy !== null} onClick={() => runImport(false)}>
                <IconCheckCircle size={15} />
                {busy === "commit" ? "Menyimpan data…" : `Commit import (${result.valid_rows} karyawan)`}
              </button>
            )}
          </div>

          <dl className="grid gap-3 sm:grid-cols-3">
            <Stat label="Total baris" value={result.total_rows} />
            <Stat label="Baris valid" value={result.valid_rows} tone="ok" />
            <Stat label="Kesalahan" value={result.errors.length} tone={result.errors.length > 0 ? "err" : "neutral"} />
          </dl>

          {result.committed && (
            <Alert tone="success" title="Import berhasil disimpan">
              <span className="flex flex-wrap items-center justify-between gap-3">
                <span>
                  <strong>{result.created} karyawan</strong> berhasil disimpan dan{" "}
                  <strong>{result.activation_emails_queued} email aktivasi</strong> sedang dikirim di latar belakang.
                </span>
                <Link href="/employees" className="inline-flex items-center gap-1 font-medium text-emerald-800 underline underline-offset-2">
                  Lihat daftar karyawan <IconArrowRight size={13} />
                </Link>
              </span>
            </Alert>
          )}

          {result.errors.length > 0 && (
            <div className="overflow-hidden rounded-lg border border-red-200">
              <div className="flex items-center gap-2 border-b border-red-200 bg-red-50 px-4 py-2.5 text-xs font-medium text-red-800">
                <IconXCircle size={14} />
                Perbaiki kesalahan berikut di file Excel lalu jalankan pratinjau ulang ({result.errors.length} temuan)
              </div>
              <div className="max-h-80 overflow-y-auto">
                <table className="table-stack w-full text-left text-sm">
                  <thead className="border-b border-line bg-subtle">
                    <tr>
                      <th className="th-cell">Baris</th>
                      <th className="th-cell">Kolom</th>
                      <th className="th-cell">Masalah</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line/80">
                    {result.errors.map((err, idx) => (
                      <tr key={`${err.row}-${err.field}-${idx}`}>
                        <td className="td-cell font-mono text-xs font-medium text-ink" data-label="Baris">#{err.row}</td>
                        <td className="td-cell font-mono text-xs text-muted" data-label="Kolom">{err.field}</td>
                        <td className="td-cell text-red-700" data-label="Masalah">{err.issue}</td>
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
  const color = tone === "ok" ? "text-emerald-700" : tone === "err" ? "text-red-700" : "text-ink";
  const icon =
    tone === "ok" ? <IconCheckCircle size={15} /> : tone === "err" ? <IconXCircle size={15} /> : <IconFileText size={15} />;
  const iconCls =
    tone === "ok"
      ? "border-emerald-200 bg-emerald-50 text-emerald-700"
      : tone === "err"
        ? "border-red-200 bg-red-50 text-red-700"
        : "border-line bg-subtle text-muted";
  return (
    <div className="rounded-lg border border-line bg-subtle/50 p-4">
      <dt className="flex items-center gap-1.5 text-xs font-medium text-muted">
        <span className={`grid h-6 w-6 place-items-center rounded border ${iconCls}`}>{icon}</span>
        {label}
      </dt>
      <dd className={`mt-2 font-mono text-2xl font-semibold tabular-nums ${color}`}>{value}</dd>
    </div>
  );
}

function IconArrowLeftInline() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
      <path d="M19.5 12h-15M10.5 6l-6 6 6 6" />
    </svg>
  );
}
