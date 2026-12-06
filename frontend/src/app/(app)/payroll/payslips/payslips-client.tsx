"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, apiDownload, ApiError } from "@/lib/api";
import { Alert, EmptyState, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import { Drawer } from "@/components/drawer";
import { IconCheck, IconDownload, IconEye, IconLock, IconSearch, IconWallet } from "@/components/icons";
import { TAX_METHOD_LABEL, formatIDR, type PayrollPeriod, type Payslip } from "@/lib/payroll-types";
import { formatDateID, historicalYears } from "@/lib/date";

export function PayslipsClient({ isAllScope }: { isAllScope: boolean }) {
  const curYear = new Date().getFullYear();
  const years = historicalYears();
  const [year, setYear] = useState(curYear);
  const [periodId, setPeriodId] = useState("");
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [page, setPage] = useState(1);
  const perPage = 20;

  const [periods, setPeriods] = useState<PayrollPeriod[]>([]);
  const [slips, setSlips] = useState<Payslip[]>([]);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);

  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<Payslip | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const [copiedHash, setCopiedHash] = useState(false);
  const detailAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    const t = setTimeout(() => {
      setDebouncedSearch(search.trim());
      setPage(1);
    }, 300);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    return () => {
      detailAbortRef.current?.abort();
    };
  }, []);

  // Muat daftar periode terkunci di tahun terpilih (khusus role ALL untuk filter dropdown).
  useEffect(() => {
    if (!isAllScope) return;
    const ctrl = new AbortController();
    api<PayrollPeriod[]>(`/payroll/periods?year=${year}`, { signal: ctrl.signal })
      .then((res) => setPeriods(res.data.filter((p) => p.status === "LOCKED")))
      .catch(() => {});
    return () => ctrl.abort();
  }, [isAllScope, year]);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const params = new URLSearchParams({
          year: String(year),
          page: String(page),
          per_page: String(perPage),
        });
        if (isAllScope && periodId) params.set("period_id", periodId);
        if (isAllScope && debouncedSearch) params.set("q", debouncedSearch);
        const res = await api<Payslip[]>(`/payroll/payslips?${params}`, { signal });
        setSlips(res.data);
        const totalItems = Number(res.meta.total_items ?? res.data.length);
        setTotal(totalItems);
        setTotalPages(Math.max(1, Number(res.meta.total_pages ?? Math.ceil(totalItems / perPage))));
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar slip gaji.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [year, page, perPage, isAllScope, periodId, debouncedSearch],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  function closeDetail() {
    detailAbortRef.current?.abort();
    detailAbortRef.current = null;
    setDetailOpen(false);
    setDetailLoading(false);
    setDetail(null);
    setCopiedHash(false);
  }

  async function openDetail(id: string) {
    detailAbortRef.current?.abort();
    const ctrl = new AbortController();
    detailAbortRef.current = ctrl;
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    setCopiedHash(false);
    try {
      const res = await api<Payslip>(`/payroll/payslips/${id}`, { signal: ctrl.signal });
      if (!ctrl.signal.aborted) {
        setDetail(res.data);
      }
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setDetailOpen(false);
      setError(e instanceof ApiError ? e.message : "Gagal memuat rincian slip gaji.");
    } finally {
      if (!ctrl.signal.aborted) setDetailLoading(false);
    }
  }

  async function downloadPDF(slip: Payslip) {
    setDownloadingId(slip.id);
    setError(null);
    try {
      // Gunakan stream=1 melalui BFF agar selalu mengunduh berkas PDF resmi tanpa kendala pop-up blocker.
      await apiDownload(
        `/payroll/payslips/${slip.id}/download?stream=1`,
        `slip-gaji-${slip.period_code}-${slip.employee_code}.pdf`,
      );
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengunduh PDF slip gaji.");
    } finally {
      setDownloadingId(null);
    }
  }

  async function copyHash(hash: string) {
    try {
      await navigator.clipboard.writeText(hash);
      setCopiedHash(true);
      setTimeout(() => setCopiedHash(false), 2000);
    } catch {
      // Clipboard API tidak tersedia di beberapa konteks non-HTTPS
    }
  }

  const items = detail?.record?.items ?? [];
  const earnings = items.filter((i) => i.category === "EARNING" || (i.category === "ADJUSTMENT" && i.amount >= 0));
  const deductions = items.filter((i) => i.category === "DEDUCTION" || (i.category === "ADJUSTMENT" && i.amount < 0));
  const company = items.filter((i) => i.category === "COMPANY_CONTRIBUTION");

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Penggajian · Dokumen Rahasia (UU PDP)"
        title={isAllScope ? "Daftar Slip Gaji Karyawan" : "Slip Gaji Saya"}
        description={
          isAllScope
            ? "Telusuri dan unduh slip gaji resmi yang telah diterbitkan dari periode payroll terkunci."
            : "Unduh slip gaji bulanan resmi Anda dalam format PDF. Setiap unduhan tercatat otomatis di Audit Log."
        }
      />

      {error && (
        <Alert tone="danger" title="Terjadi kesalahan" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <section className="card flex flex-wrap items-center justify-between gap-3 p-4">
        <div className="flex flex-1 flex-wrap items-center gap-2.5">
          <div className="flex items-center gap-2">
            <label htmlFor="ps-year" className="text-xs font-medium text-muted">
              Tahun:
            </label>
            <select
              id="ps-year"
              className="input w-28 font-mono"
              value={year}
              onChange={(e) => {
                setYear(Number(e.target.value));
                setPeriodId("");
                setPage(1);
              }}
            >
              {years.map((y) => (
                <option key={y} value={y}>
                  {y}
                </option>
              ))}
            </select>
          </div>
          {isAllScope && (
            <>
              <select
                aria-label="Filter periode"
                className="input w-48"
                value={periodId}
                onChange={(e) => {
                  setPeriodId(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua periode terkunci</option>
                {periods.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.period_code} — {p.name}
                  </option>
                ))}
              </select>
              <div className="relative min-w-[200px] flex-1 sm:max-w-xs">
                <IconSearch size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
                <input
                  type="search"
                  className="input pl-9"
                  placeholder="Cari nama, kode, atau no. slip…"
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                />
              </div>
            </>
          )}
        </div>
        <span className="inline-flex items-center gap-1.5 text-xs text-muted">
          <IconLock size={13} />
          Dokumen terlindungi enkripsi &amp; SHA-256 verification hash
        </span>
      </section>

      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[780px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Periode &amp; No. Slip</th>
                {isAllScope && <th className="th-cell">Karyawan</th>}
                <th className="th-cell">Tgl Pembayaran</th>
                <th className="th-cell text-right">Pendapatan Bruto</th>
                <th className="th-cell text-right">Potongan</th>
                <th className="th-cell text-right">Take Home Pay</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && slips.length === 0 ? (
                <TableSkeleton cols={isAllScope ? 7 : 6} rows={3} />
              ) : slips.length === 0 ? (
                <tr>
                  <td colSpan={isAllScope ? 7 : 6} className="table-stack-plain">
                    <EmptyState
                      icon={<IconWallet size={22} />}
                      title={
                        debouncedSearch || periodId
                          ? "Tidak ada slip gaji yang cocok dengan filter"
                          : `Belum ada slip gaji di tahun ${year}`
                      }
                      description={
                        debouncedSearch || periodId
                          ? "Coba ubah kata kunci pencarian atau pilih periode lain."
                          : "Slip gaji akan muncul otomatis setelah periode payroll dikunci permanen oleh Finance/Director."
                      }
                    />
                  </td>
                </tr>
              ) : (
                slips.map((s) => (
                  <tr key={s.id} className="transition-colors hover:bg-subtle/50">
                    <td className="td-cell" data-label="Periode">
                      <p className="font-semibold text-ink">{s.period_name}</p>
                      <p className="font-mono text-[11px] text-muted">{s.payslip_number}</p>
                    </td>
                    {isAllScope && (
                      <td className="td-cell" data-label="Karyawan">
                        <p className="font-medium text-ink">{s.employee_name}</p>
                        <p className="font-mono text-[11px] text-muted">
                          {s.employee_code} · {s.department_name}
                        </p>
                      </td>
                    )}
                    <td className="td-cell text-xs text-muted" data-label="Tgl Bayar">
                      {formatDateID(s.payment_date)}
                    </td>
                    <td className="td-cell text-right font-mono text-[13px] tabular-nums text-muted" data-label="Bruto">
                      {formatIDR(s.gross_earnings)}
                    </td>
                    <td className="td-cell text-right font-mono text-[13px] tabular-nums text-muted" data-label="Potongan">
                      {formatIDR(s.total_deductions)}
                    </td>
                    <td className="td-cell text-right font-mono text-[13px] font-semibold tabular-nums text-emerald-700" data-label="Take Home Pay">
                      {formatIDR(s.net_take_home_pay)}
                    </td>
                    <td className="td-cell text-right" data-label="Aksi">
                      <div className="inline-flex items-center gap-3">
                        <button
                          type="button"
                          onClick={() => openDetail(s.id)}
                          className="inline-flex items-center gap-1 text-xs font-medium text-muted hover:text-ink"
                        >
                          <IconEye size={13} /> Rincian
                        </button>
                        <button
                          type="button"
                          disabled={downloadingId === s.id}
                          onClick={() => downloadPDF(s)}
                          className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline underline-offset-4"
                        >
                          <IconDownload size={13} /> {downloadingId === s.id ? "Mengunduh…" : "Unduh PDF"}
                        </button>
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        {total > perPage && (
          <Pagination
            page={page}
            pages={totalPages}
            total={total}
            label="slip gaji"
            onPrev={() => setPage((p) => Math.max(1, p - 1))}
            onNext={() => setPage((p) => Math.min(totalPages, p + 1))}
          />
        )}
      </section>

      {/* Drawer Pratinjau Rincian Slip Gaji */}
      <Drawer
        open={detailOpen}
        width="lg"
        eyebrow={detail ? detail.payslip_number : "Slip Gaji"}
        title={detail ? `Slip Gaji — ${detail.period_name}` : "Memuat slip gaji…"}
        description={
          detail
            ? `${detail.employee_name} (${detail.employee_code}) · PTKP ${detail.record?.employee_snapshot.ptkp_status ?? "—"} · Metode ${TAX_METHOD_LABEL[detail.tax_method]}`
            : undefined
        }
        onClose={closeDetail}
        footer={
          <>
            <button type="button" className="btn-secondary" onClick={closeDetail}>
              Tutup
            </button>
            {detail && (
              <button
                type="button"
                className="btn-primary"
                disabled={downloadingId === detail.id}
                onClick={() => downloadPDF(detail)}
              >
                <IconDownload size={15} />
                {downloadingId === detail.id ? "Mengunduh PDF…" : "Unduh PDF Resmi"}
              </button>
            )}
          </>
        }
      >
        {detailLoading || !detail ? (
          <div className="space-y-3">
            <div className="h-24 animate-pulse rounded-xl bg-subtle" />
            <div className="h-44 animate-pulse rounded-xl bg-subtle" />
          </div>
        ) : (
          <div className="space-y-5">
            <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold uppercase tracking-wide text-emerald-800">
                  Gaji Bersih Diterima (Take Home Pay)
                </span>
                <StatusBadge tone="success" dot={false}>
                  <IconLock size={11} className="mr-1 inline-block" />
                  Resmi · Final
                </StatusBadge>
              </div>
              <p className="mt-1 font-mono text-2xl font-bold tabular-nums text-emerald-900">
                {formatIDR(detail.net_take_home_pay)}
              </p>
              <p className="mt-1 text-xs text-emerald-800/80">
                Tanggal bayar: {formatDateID(detail.payment_date)} · Cut-off: {formatDateID(detail.attendance_start_date)} s.d.{" "}
                {formatDateID(detail.attendance_end_date)}
              </p>
              {detail.record?.employee_snapshot && (
                <p className="mt-0.5 text-xs text-emerald-800/80">
                  Rekening: {detail.record.employee_snapshot.bank_name || "Belum diisi"}{" "}
                  {detail.record.employee_snapshot.account_number_last4
                    ? `•••• ${detail.record.employee_snapshot.account_number_last4}`
                    : ""}
                </p>
              )}
            </div>

            {detail.record && (
              <div className="grid grid-cols-3 gap-2.5 text-center">
                <div className="rounded-lg border border-line bg-subtle/50 p-2.5">
                  <p className="text-[11px] text-muted">Hadir / Hari Kerja</p>
                  <p className="mt-0.5 font-mono text-sm font-semibold text-ink">
                    {detail.record.present_days}/{detail.record.working_days}
                  </p>
                </div>
                <div className="rounded-lg border border-line bg-subtle/50 p-2.5">
                  <p className="text-[11px] text-muted">Cuti / Unpaid</p>
                  <p className="mt-0.5 font-mono text-sm font-semibold text-ink">
                    {detail.record.paid_leave_days} / {detail.record.unpaid_leave_days}
                  </p>
                </div>
                <div className="rounded-lg border border-line bg-subtle/50 p-2.5">
                  <p className="text-[11px] text-muted">Jam Pengali Lembur</p>
                  <p className="mt-0.5 font-mono text-sm font-semibold text-ink">
                    {detail.record.overtime_multiplier_hours.toFixed(2)} jam
                  </p>
                </div>
              </div>
            )}

            {[
              { title: "Pendapatan (Earnings)", list: earnings, tot: detail.gross_earnings, prefix: "" },
              { title: "Potongan (Deductions)", list: deductions, tot: detail.total_deductions, prefix: "-" },
              {
                title: "Manfaat & Iuran Perusahaan (Non-THP)",
                list: company,
                tot: detail.record?.total_company_contributions ?? 0,
                prefix: "",
              },
            ].map((sec) => (
              <div key={sec.title} className="rounded-xl border border-line">
                <div className="flex items-center justify-between border-b border-line bg-subtle/60 px-3.5 py-2">
                  <span className="text-xs font-semibold text-ink">{sec.title}</span>
                  <span className="font-mono text-xs font-semibold tabular-nums text-ink">
                    {sec.prefix && sec.tot > 0 ? sec.prefix : ""}
                    {formatIDR(sec.tot)}
                  </span>
                </div>
                {sec.list.length === 0 ? (
                  <p className="px-3.5 py-2.5 text-xs text-muted">Tidak ada komponen.</p>
                ) : (
                  <ul className="divide-y divide-line/70">
                    {sec.list.map((it) => (
                      <li key={it.id} className="flex items-start justify-between gap-3 px-3.5 py-2.5">
                        <div>
                          <p className="text-[13px] font-medium text-ink">{it.component_name}</p>
                          {it.formula_note && <p className="text-[11px] text-muted">{it.formula_note}</p>}
                        </div>
                        <span className="shrink-0 font-mono text-[13px] tabular-nums text-ink">
                          {formatIDR(Math.abs(it.amount))}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ))}

            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line bg-subtle/40 px-3 py-2">
              <span className="min-w-0 truncate font-mono text-[11px] text-muted" title={detail.checksum_sha256}>
                SHA-256: {detail.checksum_sha256 || "Terverifikasi sistem"}
              </span>
              {detail.checksum_sha256 && (
                <button
                  type="button"
                  onClick={() => copyHash(detail.checksum_sha256)}
                  className="inline-flex shrink-0 items-center gap-1 text-[11px] font-semibold text-accent hover:underline"
                >
                  {copiedHash ? (
                    <>
                      <IconCheck size={12} /> Tersalin
                    </>
                  ) : (
                    "Salin Hash"
                  )}
                </button>
              )}
            </div>
          </div>
        )}
      </Drawer>
    </div>
  );
}
