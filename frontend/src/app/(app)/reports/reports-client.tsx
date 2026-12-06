"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, apiDownload, ApiError, type Scope } from "@/lib/api";
import { Alert, EmptyState, PageHeader, StatCard, StatusBadge } from "@/components/ui";
import { IconActivity, IconDownload, IconLock, IconRefresh, IconUsers, IconWallet } from "@/components/icons";
import {
  PERIOD_STATUS_LABEL,
  PERIOD_STATUS_TONE,
  formatCompactIDR,
  formatIDR,
  type HRReportResponse,
  type PayrollReportResponse,
} from "@/lib/payroll-types";
import { formatDateID, historicalYears } from "@/lib/date";

type Tab = "hr" | "payroll";

const MONTHS_SHORT = ["Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"];

export function ReportsClient({
  canHR,
  canPayroll,
  hrScope,
}: {
  canHR: boolean;
  canPayroll: boolean;
  hrScope: Scope;
}) {
  const curYear = new Date().getFullYear();
  const years = historicalYears();
  const [tab, setTab] = useState<Tab>(canPayroll && !canHR ? "payroll" : "hr");
  const [year, setYear] = useState(curYear);
  const [hrData, setHrData] = useState<HRReportResponse | null>(null);
  const [payData, setPayData] = useState<PayrollReportResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [exporting, setExporting] = useState<"xlsx" | "pdf" | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      setError(null);
      if (tab === "hr") setHrData(null);
      else setPayData(null);

      try {
        if (tab === "hr" && canHR) {
          const res = await api<HRReportResponse>(`/reports/hr?year=${year}`, { signal });
          setHrData(res.data);
        } else if (tab === "payroll" && canPayroll) {
          const res = await api<PayrollReportResponse>(`/reports/payroll?year=${year}`, { signal });
          setPayData(res.data);
        }
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat laporan strategis.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [tab, year, canHR, canPayroll],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  async function doExport(format: "xlsx" | "pdf") {
    setExporting(format);
    setError(null);
    try {
      const path =
        tab === "hr"
          ? `/reports/hr/export?year=${year}&format=${format}`
          : `/reports/payroll/export?year=${year}&format=${format}`;
      const file = tab === "hr" ? `laporan-hr-${year}.${format}` : `laporan-payroll-${year}.${format}`;
      await apiDownload(path, file);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengekspor laporan.");
    } finally {
      setExporting(null);
    }
  }

  const maxCost = Math.max(1, ...(payData?.trend.map((t) => t.total_company_cost) ?? [1]));
  const isTeamReport = hrScope === "DIRECT_REPORTS" && !canPayroll;

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow={isTeamReport ? "Pelaporan Manajer" : "Pelaporan Eksekutif"}
        title={isTeamReport ? "Laporan Tim (Bawahan Langsung)" : "Laporan Strategis HR & Payroll"}
        description={
          isTeamReport
            ? "Ringkasan headcount, kedisiplinan, pergerakan anggota tim, dan peringatan akhir masa kontrak PKWT bawahan langsung Anda."
            : "Analisis headcount, komposisi Tetap/PKWT, peringatan kontrak berakhir, tren biaya payroll bulanan resmi, serta rekap PPh 21 & BPJS."
        }
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              className="btn-secondary btn-sm"
              disabled={loading || exporting !== null}
              onClick={() => doExport("xlsx")}
            >
              <IconDownload size={14} /> {exporting === "xlsx" ? "Menyiapkan…" : "Export Excel"}
            </button>
            <button
              type="button"
              className="btn-secondary btn-sm"
              disabled={loading || exporting !== null}
              onClick={() => doExport("pdf")}
            >
              <IconDownload size={14} /> {exporting === "pdf" ? "Menyiapkan…" : "Export PDF"}
            </button>
          </div>
        }
      />

      {error && (
        <Alert tone="danger" title="Gagal memuat laporan" onClose={() => setError(null)}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>{error}</span>
            <button type="button" className="btn-secondary btn-sm" onClick={() => load()}>
              <IconRefresh size={13} /> Muat ulang
            </button>
          </div>
        </Alert>
      )}

      <section className="card flex flex-wrap items-center justify-between gap-3 p-4">
        <div className="inline-flex rounded-lg border border-line bg-subtle p-1" role="tablist">
          {canHR && (
            <button
              type="button"
              role="tab"
              aria-selected={tab === "hr"}
              onClick={() => setTab("hr")}
              className={`tab-btn ${tab === "hr" ? "tab-btn-active" : ""}`}
            >
              <IconUsers size={14} /> {isTeamReport ? "Laporan Tim" : "Laporan SDM (HR)"}
            </button>
          )}
          {canPayroll && (
            <button
              type="button"
              role="tab"
              aria-selected={tab === "payroll"}
              onClick={() => setTab("payroll")}
              className={`tab-btn ${tab === "payroll" ? "tab-btn-active" : ""}`}
            >
              <IconWallet size={14} /> Laporan Payroll &amp; Pajak
            </button>
          )}
        </div>
        <div className="flex items-center gap-2">
          <label htmlFor="rep-year" className="text-xs font-medium text-muted">
            Tahun:
          </label>
          <select
            id="rep-year"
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
      </section>

      {loading ? (
        <div className="grid gap-4 sm:grid-cols-4">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="h-28 animate-pulse rounded-2xl bg-subtle" />
          ))}
        </div>
      ) : tab === "hr" && hrData ? (
        <div className="space-y-6">
          <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard
              label="Total Karyawan Aktif"
              value={hrData.total_active}
              hint={`Tetap ${hrData.permanent_count} · PKWT ${hrData.pkwt_count}`}
              icon={<IconUsers size={17} />}
              tone="brand"
            />
            <StatCard
              label="Karyawan Tetap"
              value={hrData.permanent_count}
              hint={
                hrData.total_active > 0
                  ? `${Math.round((hrData.permanent_count / hrData.total_active) * 100)}% dari total aktif`
                  : "0%"
              }
              icon={<IconUsers size={17} />}
              tone="success"
            />
            <StatCard
              label={`Bergabung / Keluar (${hrData.year})`}
              value={`+${hrData.joined_this_year} / -${hrData.exited_this_year}`}
              hint="Pergerakan karyawan tahun terpilih"
              icon={<IconActivity size={17} />}
              tone="neutral"
            />
            <StatCard
              label={`Turnover Rate (${hrData.year})`}
              value={`${hrData.turnover_rate_pct}%`}
              hint={`${hrData.expiring_contracts.length} kontrak PKWT berakhir ≤60 hari`}
              icon={<IconActivity size={17} />}
              tone={hrData.turnover_rate_pct > 15 ? "warning" : "success"}
            />
          </section>

          {/* Pergerakan Karyawan Bulanan (Joined vs Exited) */}
          <section className="card p-5 sm:p-6">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold text-ink">Pergerakan Karyawan Bulanan ({hrData.year})</h2>
                <p className="text-xs text-muted">Jumlah karyawan bergabung (+) vs keluar (-) setiap bulan.</p>
              </div>
              <div className="flex items-center gap-3 text-[11px] text-muted">
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-emerald-600" /> Bergabung
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-red-500" /> Keluar
                </span>
              </div>
            </div>
            <div className="grid grid-cols-3 gap-2 sm:grid-cols-6 lg:grid-cols-12">
              {hrData.monthly_movement.map((pt, idx) => (
                <div
                  key={pt.month}
                  className="flex flex-col items-center rounded-xl border border-line bg-subtle/30 px-2 py-2.5 text-center"
                >
                  <span className="text-[11px] font-medium text-muted">{MONTHS_SHORT[idx] ?? pt.month}</span>
                  <div className="mt-1.5 flex items-center gap-1.5 font-mono text-xs font-semibold tabular-nums">
                    <span className={pt.joined > 0 ? "text-emerald-700" : "text-muted/60"}>+{pt.joined}</span>
                    <span className="text-line">/</span>
                    <span className={pt.exited > 0 ? "text-red-600" : "text-muted/60"}>-{pt.exited}</span>
                  </div>
                </div>
              ))}
            </div>
          </section>

          {/* Komposisi per Departemen */}
          <section className="table-shell">
            <div className="border-b border-line bg-subtle/50 px-5 py-3.5">
              <h2 className="text-sm font-semibold text-ink">Komposisi &amp; Kedisiplinan per Departemen</h2>
            </div>
            {hrData.departments.length === 0 ? (
              <div className="p-6">
                <EmptyState icon={<IconUsers size={20} />} title="Belum ada data karyawan aktif pada cakupan ini" />
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="table-stack w-full min-w-[680px] text-left max-md:min-w-0">
                  <thead className="border-b border-line bg-subtle">
                    <tr>
                      <th className="th-cell">Departemen</th>
                      <th className="th-cell text-right">Aktif</th>
                      <th className="th-cell text-right">Tetap</th>
                      <th className="th-cell text-right">PKWT</th>
                      <th className="th-cell text-right">Keterlambatan Bln Ini</th>
                      <th className="th-cell text-right">Total Hari Cuti ({hrData.year})</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line/80">
                    {hrData.departments.map((d) => (
                      <tr key={d.department_id} className="hover:bg-subtle/40">
                        <td className="td-cell font-medium text-ink" data-label="Departemen">
                          {d.department_name}
                        </td>
                        <td className="td-cell text-right font-mono font-semibold tabular-nums" data-label="Aktif">
                          {d.active_count}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="Tetap">
                          {d.permanent_count}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="PKWT">
                          {d.pkwt_count}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="Telat">
                          {d.late_days_month}x
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="Cuti">
                          {d.leave_days_year.toFixed(1)} hr
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          {/* Kontrak PKWT Berakhir <= 60 Hari */}
          <section className="table-shell">
            <div className="flex items-center justify-between border-b border-line bg-subtle/50 px-5 py-3.5">
              <h2 className="text-sm font-semibold text-ink">Kontrak PKWT Berakhir dalam 60 Hari</h2>
              <span className="badge-warning">{hrData.expiring_contracts.length} karyawan</span>
            </div>
            {hrData.expiring_contracts.length === 0 ? (
              <div className="p-6">
                <EmptyState
                  icon={<IconUsers size={20} />}
                  title="Tidak ada kontrak PKWT yang mendekati akhir masa berlaku"
                />
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="table-stack w-full min-w-[680px] text-left max-md:min-w-0">
                  <thead className="border-b border-line bg-subtle">
                    <tr>
                      <th className="th-cell">Karyawan</th>
                      <th className="th-cell">Departemen &amp; Jabatan</th>
                      <th className="th-cell">Tanggal Berakhir</th>
                      <th className="th-cell text-right">Sisa Waktu</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line/80">
                    {hrData.expiring_contracts.map((c) => (
                      <tr key={c.employee_id} className="hover:bg-subtle/40">
                        <td className="td-cell" data-label="Karyawan">
                          <Link
                            href={`/employees/${c.employee_id}`}
                            className="font-medium text-ink hover:text-accent hover:underline underline-offset-4"
                          >
                            {c.full_name}
                          </Link>
                          <p className="font-mono text-[11px] text-muted">{c.employee_code}</p>
                        </td>
                        <td className="td-cell text-muted" data-label="Departemen">
                          {c.department_name} · {c.position_title}
                        </td>
                        <td className="td-cell text-xs text-ink" data-label="Berakhir">
                          {formatDateID(c.end_date)}
                        </td>
                        <td className="td-cell text-right" data-label="Sisa">
                          <StatusBadge tone={c.days_remaining <= 14 ? "danger" : "warning"} dot>
                            {c.days_remaining < 0
                              ? `Lewat ${Math.abs(c.days_remaining)} hr`
                              : `${c.days_remaining} hari lagi`}
                          </StatusBadge>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      ) : tab === "payroll" && payData ? (
        <div className="space-y-6">
          <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard
              label={`Total Bruto (${payData.year})`}
              value={formatCompactIDR(payData.total_gross)}
              hint={`${payData.period_count} periode disetujui/terkunci`}
              icon={<IconWallet size={17} />}
              tone="neutral"
            />
            <StatCard
              label="Total Take Home Pay"
              value={formatCompactIDR(payData.total_net)}
              hint={formatIDR(payData.total_net)}
              icon={<IconWallet size={17} />}
              tone="success"
            />
            <StatCard
              label="Total PPh 21"
              value={formatCompactIDR(payData.total_pph21)}
              hint={`BPJS Kary ${formatCompactIDR(payData.total_bpjs_employee)}`}
              icon={<IconActivity size={17} />}
              tone="warning"
            />
            <StatCard
              label="Total Biaya Perusahaan"
              value={formatCompactIDR(payData.total_company_cost)}
              hint={`BPJS Pers ${formatCompactIDR(payData.total_bpjs_company)}`}
              icon={<IconWallet size={17} />}
              tone="brand"
            />
          </section>

          {/* Grafik Tren Biaya Payroll Bulanan */}
          <section className="card p-5 sm:p-6">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-sm font-semibold text-ink">Tren Biaya Payroll Bulanan ({payData.year})</h2>
                <p className="text-xs text-muted">
                  Hanya mencakup periode berstatus Disetujui (APPROVED) atau Terkunci (LOCKED).
                </p>
              </div>
              <div className="flex items-center gap-3 text-[11px] text-muted">
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-ink" /> Biaya Perusahaan
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="h-2.5 w-2.5 rounded-sm bg-emerald-600" /> Take Home Pay
                </span>
              </div>
            </div>
            {payData.trend.length === 0 ? (
              <EmptyState
                icon={<IconWallet size={20} />}
                title={`Belum ada periode payroll resmi di tahun ${payData.year}`}
                description="Periode akan tampil di laporan resmi setelah disetujui Director atau dikunci permanen."
              />
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-6">
                {payData.trend.map((pt) => {
                  const hComp = pt.total_company_cost <= 0 ? 0 : Math.max(8, Math.round((pt.total_company_cost / maxCost) * 116));
                  const hNet = pt.total_net <= 0 ? 0 : Math.max(6, Math.round((pt.total_net / maxCost) * 116));
                  return (
                    <div key={pt.period_code} className="flex flex-col items-center rounded-xl border border-line bg-subtle/30 p-3">
                      <div className="flex h-[126px] items-end gap-1.5">
                        <div
                          title={`Biaya Perusahaan: ${formatIDR(pt.total_company_cost)}`}
                          className="w-5 rounded-t bg-ink/85 transition-all"
                          style={{ height: `${hComp}px` }}
                        />
                        <div
                          title={`Take Home Pay: ${formatIDR(pt.total_net)}`}
                          className="w-5 rounded-t bg-emerald-600 transition-all"
                          style={{ height: `${hNet}px` }}
                        />
                      </div>
                      <p className="mt-2 font-mono text-xs font-semibold text-ink">{pt.period_code}</p>
                      <p className="font-mono text-[10px] font-medium text-emerald-700">THP {formatCompactIDR(pt.total_net)}</p>
                      <p className="font-mono text-[10px] text-muted">Biaya {formatCompactIDR(pt.total_company_cost)}</p>
                    </div>
                  );
                })}
              </div>
            )}
          </section>

          {/* Distribusi Biaya per Departemen */}
          <section className="table-shell">
            <div className="border-b border-line bg-subtle/50 px-5 py-3.5">
              <h2 className="text-sm font-semibold text-ink">Distribusi Biaya Payroll per Departemen ({payData.year})</h2>
            </div>
            {payData.departments.length === 0 ? (
              <div className="p-6">
                <EmptyState icon={<IconWallet size={20} />} title={`Belum ada distribusi biaya payroll di tahun ${payData.year}`} />
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="table-stack w-full min-w-[700px] text-left max-md:min-w-0">
                  <thead className="border-b border-line bg-subtle">
                    <tr>
                      <th className="th-cell">Departemen</th>
                      <th className="th-cell text-right">Karyawan</th>
                      <th className="th-cell text-right">Total Bruto</th>
                      <th className="th-cell text-right">Total PPh 21</th>
                      <th className="th-cell text-right">Total Take Home Pay</th>
                      <th className="th-cell text-right">Biaya Perusahaan</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line/80">
                    {payData.departments.map((d) => (
                      <tr key={d.department_name} className="hover:bg-subtle/40">
                        <td className="td-cell font-medium text-ink" data-label="Departemen">
                          {d.department_name}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums" data-label="Karyawan">
                          {d.employee_count}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="Bruto">
                          {formatIDR(d.total_gross)}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="PPh 21">
                          {formatIDR(d.total_pph21)}
                        </td>
                        <td className="td-cell text-right font-mono font-semibold tabular-nums text-emerald-700" data-label="THP">
                          {formatIDR(d.total_net)}
                        </td>
                        <td className="td-cell text-right font-mono font-semibold tabular-nums text-ink" data-label="Biaya">
                          {formatIDR(d.total_company_cost)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>

          {/* Rekap PPh 21 & BPJS Bulanan */}
          <section className="table-shell">
            <div className="border-b border-line bg-subtle/50 px-5 py-3.5">
              <h2 className="text-sm font-semibold text-ink">Rekap Bulanan PPh 21 &amp; BPJS ({payData.year})</h2>
            </div>
            {payData.tax_summary.length === 0 ? (
              <div className="p-6">
                <EmptyState icon={<IconWallet size={20} />} title={`Belum ada rekap pajak & BPJS di tahun ${payData.year}`} />
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="table-stack w-full min-w-[700px] text-left max-md:min-w-0">
                  <thead className="border-b border-line bg-subtle">
                    <tr>
                      <th className="th-cell">Periode</th>
                      <th className="th-cell">Status</th>
                      <th className="th-cell text-right">Karyawan</th>
                      <th className="th-cell text-right">Total PPh 21</th>
                      <th className="th-cell text-right">BPJS Karyawan</th>
                      <th className="th-cell text-right">BPJS Perusahaan</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line/80">
                    {payData.tax_summary.map((t) => (
                      <tr key={t.period_code} className="hover:bg-subtle/40">
                        <td className="td-cell" data-label="Periode">
                          <p className="font-medium text-ink">{t.period_name}</p>
                          <p className="font-mono text-[11px] text-muted">{t.period_code}</p>
                        </td>
                        <td className="td-cell" data-label="Status">
                          <StatusBadge tone={PERIOD_STATUS_TONE[t.status]} dot={t.status !== "LOCKED"}>
                            {t.status === "LOCKED" && <IconLock size={11} className="mr-1 inline-block" />}
                            {PERIOD_STATUS_LABEL[t.status]}
                          </StatusBadge>
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums" data-label="Karyawan">
                          {t.employee_count}
                        </td>
                        <td className="td-cell text-right font-mono font-semibold tabular-nums text-ink" data-label="PPh 21">
                          {formatIDR(t.total_pph21)}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="BPJS Kary">
                          {formatIDR(t.bpjs_employee)}
                        </td>
                        <td className="td-cell text-right font-mono tabular-nums text-muted" data-label="BPJS Pers">
                          {formatIDR(t.bpjs_company)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </section>
        </div>
      ) : null}
    </div>
  );
}
