"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, EmptyState, PageHeader, StatCard, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconArrowRight,
  IconCalendar,
  IconLock,
  IconPlus,
  IconSliders,
  IconUsers,
  IconWallet,
} from "@/components/icons";
import {
  PERIOD_STATUS_LABEL,
  PERIOD_STATUS_TONE,
  formatCompactIDR,
  formatIDR,
  type PayrollPeriod,
} from "@/lib/payroll-types";
import { formatDateID, historicalYears } from "@/lib/date";

function defaultPeriodCode(): string {
  const now = new Date();
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
}

export function PayrollPeriodsClient({ canManage }: { canManage: boolean }) {
  const curYear = new Date().getFullYear();
  const years = historicalYears();
  const [year, setYear] = useState<number>(curYear);
  const [periods, setPeriods] = useState<PayrollPeriod[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({
    period_code: defaultPeriodCode(),
    name: "",
    attendance_start_date: "",
    attendance_end_date: "",
    payment_date: "",
    notes: "",
  });
  const [busy, setBusy] = useState(false);
  const [formErr, setFormErr] = useState<string | null>(null);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const res = await api<PayrollPeriod[]>(`/payroll/periods?year=${year}`, { signal });
        setPeriods(res.data);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar periode payroll.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [year],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  async function createPeriod(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFormErr(null);
    setInfo(null);
    try {
      const res = await api<PayrollPeriod>("/payroll/periods", { method: "POST", body: form });
      const created = res.data;
      setCreateOpen(false);
      setForm({
        period_code: defaultPeriodCode(),
        name: "",
        attendance_start_date: "",
        attendance_end_date: "",
        payment_date: "",
        notes: "",
      });
      setInfo(`Periode payroll ${created.name} (${created.period_code}) berhasil dibuat.`);
      const createdYear = Number(created.period_code.slice(0, 4));
      if (Number.isFinite(createdYear) && createdYear !== year) {
        setYear(createdYear);
      } else {
        await load();
      }
    } catch (err) {
      setFormErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal membuat periode.");
    } finally {
      setBusy(false);
    }
  }

  const latest = periods[0];
  const lockedCount = periods.filter((p) => p.status === "LOCKED").length;
  const totalNetYear = periods.reduce((s, p) => s + (p.status === "LOCKED" ? p.total_net : 0), 0);

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Penggajian · Immutable Ledger"
        title="Proses Payroll"
        description="Kelola siklus penggajian bulanan (cut-off tanggal 21–20, pembayaran tanggal 25), verifikasi Finance, persetujuan Director, hingga penguncian slip gaji."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link href="/payroll/components" className="btn-secondary btn-sm">
              <IconSliders size={14} />
              Komponen &amp; Struktur Gaji
            </Link>
            {canManage && (
              <button
                type="button"
                className="btn-primary btn-sm"
                onClick={() => {
                  setFormErr(null);
                  setCreateOpen(true);
                }}
              >
                <IconPlus size={15} />
                Buat Periode Payroll
              </button>
            )}
          </div>
        }
      />

      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}
      {error && (
        <Alert tone="danger" title="Gagal memuat data" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {/* KPI Ringkas */}
      <section className="grid gap-4 sm:grid-cols-3">
        <StatCard
          label="Periode Terbaru"
          value={latest ? latest.name : "—"}
          hint={latest ? `Status: ${PERIOD_STATUS_LABEL[latest.status]} · Bayar ${formatDateID(latest.payment_date)}` : "Belum ada periode"}
          icon={<IconCalendar size={17} />}
          tone={latest?.status === "LOCKED" ? "success" : "brand"}
        />
        <StatCard
          label="Take Home Pay Terbaru"
          value={latest && latest.total_net > 0 ? formatCompactIDR(latest.total_net) : "Rp 0"}
          hint={latest ? `${latest.total_employees} karyawan terhitung` : "Jalankan kalkulasi pada periode aktif"}
          icon={<IconWallet size={17} />}
          tone="neutral"
        />
        <StatCard
          label={`Terkunci (${year})`}
          value={`${lockedCount} periode`}
          hint={totalNetYear > 0 ? `Akumulasi dibayar: ${formatCompactIDR(totalNetYear)}` : "Slip gaji terbit saat periode dikunci"}
          icon={<IconLock size={17} />}
          tone="success"
        />
      </section>

      {/* Filter Bar */}
      <section className="card flex flex-wrap items-center justify-between gap-3 p-4">
        <div className="flex items-center gap-2">
          <label htmlFor="pay-year" className="text-xs font-medium text-muted">
            Tahun Buku:
          </label>
          <select
            id="pay-year"
            className="input w-28 font-mono"
            value={year}
            onChange={(e) => setYear(Number(e.target.value))}
          >
            {years.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
        </div>
        <span className="text-xs text-muted">{periods.length} periode ditemukan</span>
      </section>

      {/* Daftar Periode */}
      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[820px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Periode</th>
                <th className="th-cell">Cut-Off Absensi</th>
                <th className="th-cell">Tgl Bayar</th>
                <th className="th-cell text-right">Karyawan</th>
                <th className="th-cell text-right">Total Bruto</th>
                <th className="th-cell text-right">Total Take Home Pay</th>
                <th className="th-cell">Status</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && periods.length === 0 ? (
                <TableSkeleton cols={8} rows={3} />
              ) : periods.length === 0 ? (
                <tr>
                  <td colSpan={8} className="table-stack-plain">
                    <EmptyState
                      icon={<IconWallet size={22} />}
                      title={`Belum ada periode payroll di tahun ${year}`}
                      description="Buat periode baru untuk menarik rekap absensi, lembur PP 35/2021, potongan BPJS & PPh 21."
                      action={
                        canManage ? (
                          <button
                            type="button"
                            className="btn-primary btn-sm"
                            onClick={() => {
                              setFormErr(null);
                              setCreateOpen(true);
                            }}
                          >
                            <IconPlus size={15} />
                            Buat Periode Payroll
                          </button>
                        ) : undefined
                      }
                    />
                  </td>
                </tr>
              ) : (
                periods.map((p) => (
                  <tr key={p.id} className="transition-colors hover:bg-subtle/50">
                    <td className="td-cell" data-label="Periode">
                      <Link href={`/payroll/${p.id}`} className="font-semibold text-ink hover:text-accent">
                        {p.name}
                      </Link>
                      <p className="font-mono text-[11px] text-muted">{p.period_code}</p>
                    </td>
                    <td className="td-cell text-xs text-muted" data-label="Cut-Off">
                      {formatDateID(p.attendance_start_date)} → {formatDateID(p.attendance_end_date)}
                    </td>
                    <td className="td-cell text-xs text-ink" data-label="Tgl Bayar">
                      {formatDateID(p.payment_date)}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums" data-label="Karyawan">
                      <span className="inline-flex items-center gap-1">
                        <IconUsers size={13} className="text-muted" />
                        {p.total_employees}
                      </span>
                    </td>
                    <td className="td-cell text-right font-mono text-[13px] tabular-nums text-muted" data-label="Bruto">
                      {formatIDR(p.total_gross)}
                    </td>
                    <td className="td-cell text-right font-mono text-[13px] font-semibold tabular-nums text-ink" data-label="Take Home Pay">
                      {formatIDR(p.total_net)}
                    </td>
                    <td className="td-cell" data-label="Status">
                      <StatusBadge tone={PERIOD_STATUS_TONE[p.status]} dot={p.status !== "LOCKED"}>
                        {p.status === "LOCKED" && <IconLock size={11} className="mr-1 inline-block" />}
                        {PERIOD_STATUS_LABEL[p.status]}
                      </StatusBadge>
                    </td>
                    <td className="td-cell text-right" data-label="Aksi">
                      <Link
                        href={`/payroll/${p.id}`}
                        className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline underline-offset-4"
                      >
                        Buka <IconArrowRight size={13} />
                      </Link>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      {/* Modal Buat Periode Payroll */}
      <Modal
        open={createOpen}
        size="md"
        icon={<IconCalendar size={18} />}
        title="Buat Periode Payroll Baru"
        description="Jika tanggal cut-off & pembayaran dikosongkan, sistem mengisi otomatis tgl 21 bulan lalu – 20 bulan ini dan bayar tgl 25."
        onClose={() => !busy && setCreateOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setCreateOpen(false)}>
              Batal
            </button>
            <button type="submit" form="create-period-form" className="btn-primary" disabled={busy}>
              {busy ? "Membuat…" : "Buat periode"}
            </button>
          </>
        }
      >
        <form id="create-period-form" onSubmit={createPeriod} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="pp-code">
                Kode Periode (YYYY-MM) *
              </label>
              <input
                id="pp-code"
                required
                pattern="\d{4}-(0[1-9]|1[0-2])"
                placeholder="2026-12"
                className="input font-mono"
                value={form.period_code}
                onChange={(e) => setForm({ ...form, period_code: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="pp-name">
                Nama Periode (opsional)
              </label>
              <input
                id="pp-name"
                placeholder="Desember 2026"
                className="input"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </div>
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <div>
              <label className="label" htmlFor="pp-st">
                Mulai Cut-Off
              </label>
              <input
                id="pp-st"
                type="date"
                className="input font-mono"
                value={form.attendance_start_date}
                onChange={(e) => setForm({ ...form, attendance_start_date: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="pp-en">
                Akhir Cut-Off
              </label>
              <input
                id="pp-en"
                type="date"
                className="input font-mono"
                value={form.attendance_end_date}
                onChange={(e) => setForm({ ...form, attendance_end_date: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="pp-pay">
                Tanggal Bayar
              </label>
              <input
                id="pp-pay"
                type="date"
                className="input font-mono"
                value={form.payment_date}
                onChange={(e) => setForm({ ...form, payment_date: e.target.value })}
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="pp-notes">
              Catatan (opsional)
            </label>
            <textarea
              id="pp-notes"
              rows={2}
              className="input"
              placeholder="Catatan internal periode payroll…"
              value={form.notes}
              onChange={(e) => setForm({ ...form, notes: e.target.value })}
            />
          </div>
          <FormError message={formErr} />
        </form>
      </Modal>
    </div>
  );
}
