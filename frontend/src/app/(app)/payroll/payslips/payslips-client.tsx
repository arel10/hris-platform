"use client";

import { useCallback, useEffect, useState } from "react";
import { api, apiDownload, ApiError } from "@/lib/api";
import { Alert, EmptyState, PageHeader, StatusBadge, TableSkeleton } from "@/components/ui";
import { Drawer } from "@/components/drawer";
import { IconDownload, IconEye, IconLock, IconWallet } from "@/components/icons";
import { TAX_METHOD_LABEL, formatIDR, type Payslip } from "@/lib/payroll-types";

export function PayslipsClient({ isAllScope }: { isAllScope: boolean }) {
  const curYear = new Date().getFullYear();
  const [year, setYear] = useState(curYear);
  const [slips, setSlips] = useState<Payslip[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [downloadingId, setDownloadingId] = useState<string | null>(null);

  const [detail, setDetail] = useState<Payslip | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const res = await api<Payslip[]>(`/payroll/payslips?year=${year}`, { signal });
        setSlips(res.data);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar slip gaji.");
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

  async function openDetail(id: string) {
    setDetailLoading(true);
    try {
      const res = await api<Payslip>(`/payroll/payslips/${id}`);
      setDetail(res.data);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat rincian slip gaji.");
    } finally {
      setDetailLoading(false);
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
        <div className="flex items-center gap-2">
          <label htmlFor="ps-year" className="text-xs font-medium text-muted">
            Tahun:
          </label>
          <select
            id="ps-year"
            className="input w-28 font-mono"
            value={year}
            onChange={(e) => setYear(Number(e.target.value))}
          >
            {[curYear - 1, curYear, curYear + 1].map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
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
                      title={`Belum ada slip gaji di tahun ${year}`}
                      description="Slip gaji akan muncul otomatis setelah periode payroll dikunci permanen oleh Finance/Director."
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
                    <td className="td-cell font-mono text-xs text-muted" data-label="Tgl Bayar">
                      {s.payment_date}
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
      </section>

      {/* Drawer Pratinjau Rincian Slip Gaji */}
      <Drawer
        open={detail !== null || detailLoading}
        width="lg"
        eyebrow={detail ? detail.payslip_number : "Slip Gaji"}
        title={detail ? `Slip Gaji — ${detail.period_name}` : "Memuat slip gaji…"}
        description={
          detail
            ? `${detail.employee_name} (${detail.employee_code}) · Metode PPh 21: ${TAX_METHOD_LABEL[detail.tax_method]}`
            : undefined
        }
        onClose={() => setDetail(null)}
        footer={
          detail && (
            <>
              <button type="button" className="btn-secondary" onClick={() => setDetail(null)}>
                Tutup
              </button>
              <button
                type="button"
                className="btn-primary"
                disabled={downloadingId === detail.id}
                onClick={() => downloadPDF(detail)}
              >
                <IconDownload size={15} />
                {downloadingId === detail.id ? "Mengunduh PDF…" : "Unduh PDF Resmi"}
              </button>
            </>
          )
        }
      >
        {detailLoading || !detail ? (
          <div className="h-44 animate-pulse rounded-xl bg-subtle" />
        ) : (
          <div className="space-y-5">
            <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold uppercase tracking-wide text-emerald-800">
                  Gaji Bersih Diterima (Take Home Pay)
                </span>
                <StatusBadge tone="success" dot>
                  Resmi · Final
                </StatusBadge>
              </div>
              <p className="mt-1 font-mono text-2xl font-bold tabular-nums text-emerald-900">
                {formatIDR(detail.net_take_home_pay)}
              </p>
              <p className="mt-1 text-xs text-emerald-800/80">
                Tanggal bayar: {detail.payment_date} · Cut-off: {detail.attendance_start_date} s.d. {detail.attendance_end_date}
              </p>
            </div>

            {[
              { title: "Pendapatan (Earnings)", list: earnings, tot: detail.gross_earnings, prefix: "" },
              { title: "Potongan (Deductions)", list: deductions, tot: detail.total_deductions, prefix: "-" },
              { title: "Manfaat & Iuran Perusahaan (Non-THP)", list: company, tot: detail.record?.total_company_contributions ?? 0, prefix: "" },
            ].map((sec) => (
              <div key={sec.title} className="rounded-xl border border-line">
                <div className="flex items-center justify-between border-b border-line bg-subtle/60 px-3.5 py-2">
                  <span className="text-xs font-semibold text-ink">{sec.title}</span>
                  <span className="font-mono text-xs font-semibold tabular-nums text-ink">
                    {sec.prefix}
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

            <p className="font-mono text-[11px] text-muted">
              SHA-256: {detail.checksum_sha256 ? detail.checksum_sha256.slice(0, 24) + "…" : "Terverifikasi sistem"}
            </p>
          </div>
        )}
      </Drawer>
    </div>
  );
}
