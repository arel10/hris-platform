"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, StatCard, StatusBadge } from "@/components/ui";
import {
  IconActivity,
  IconArrowRight,
  IconBriefcase,
  IconCheckCircle,
  IconClock,
  IconEye,
  IconEyeOff,
  IconRefresh,
  IconUsers,
  IconWallet,
} from "@/components/icons";
import {
  PERIOD_STATUS_LABEL,
  PERIOD_STATUS_TONE,
  formatCompactIDR,
  formatIDR,
  type DashboardResponse,
} from "@/lib/payroll-types";
import { formatDateID, formatTimeWIB } from "@/lib/date";

const TODAY_LABEL: Record<string, string> = {
  NOT_CHECKED_IN: "Belum Check-In",
  CHECKED_IN: "Sudah Check-In",
  CHECKED_OUT: "Selesai Hari Ini",
  LEAVE: "Cuti / Izin",
  HOLIDAY: "Hari Libur",
};

export function DashboardLivePanel({ canApprovePayroll }: { canApprovePayroll: boolean }) {
  const [data, setData] = useState<DashboardResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [showPayslipAmount, setShowPayslipAmount] = useState(false);

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    setError(null);
    try {
      const res = await api<DashboardResponse>("/reports/dashboard", { signal });
      setData(res.data);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      if (e instanceof ApiError && e.status === 403) {
        setData(null);
      } else {
        setError(e instanceof ApiError ? e.message : "Gagal memuat ringkasan KPI langsung.");
      }
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, []);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  if (loading && !data) {
    return (
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {[1, 2, 3, 4].map((i) => (
          <div key={i} className="h-24 animate-pulse rounded-2xl border border-line bg-subtle/50" />
        ))}
      </div>
    );
  }

  if (error && !data) {
    return (
      <Alert tone="danger" title="Gagal memuat ringkasan dashboard">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span>{error}</span>
          <button type="button" className="btn-secondary btn-sm" onClick={() => load()}>
            <IconRefresh size={13} /> Muat ulang
          </button>
        </div>
      </Alert>
    );
  }

  if (!data) return null;

  const maxTrend = Math.max(1, ...(data.payroll?.trend.map((t) => t.total_company_cost) ?? [1]));

  // Hitung jumlah kartu eksekutif agar grid responsif tanpa kolom kosong.
  let execCardCount = 0;
  if (data.hr) execCardCount += 2;
  if (data.payroll?.active_period) execCardCount += 1;
  if (data.director || data.hr || data.payroll) execCardCount += 1;
  const execGridClass =
    execCardCount <= 2
      ? "grid gap-4 sm:grid-cols-2"
      : execCardCount === 3
        ? "grid gap-4 sm:grid-cols-3"
        : "grid gap-4 sm:grid-cols-2 lg:grid-cols-4";

  return (
    <div className="space-y-5">
      {/* Banner Persetujuan Payroll — dibedakan antara Director (approver) vs Finance (info) */}
      {data.payroll?.awaiting_approval && (
        <Alert
          tone={canApprovePayroll ? "warning" : "info"}
          title={
            canApprovePayroll
              ? `Payroll ${data.payroll.awaiting_approval.name} Menunggu Persetujuan Anda`
              : `Payroll ${data.payroll.awaiting_approval.name} Menunggu Persetujuan Director`
          }
        >
          <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
            <span>
              Total Take Home Pay{" "}
              <strong className="font-mono">{formatIDR(data.payroll.awaiting_approval.total_net)}</strong> untuk{" "}
              {data.payroll.awaiting_approval.total_employees} karyawan (bayar{" "}
              {formatDateID(data.payroll.awaiting_approval.payment_date)}).
            </span>
            <Link
              href={`/payroll/${data.payroll.awaiting_approval.id}`}
              className="inline-flex items-center gap-1 font-semibold underline underline-offset-4"
            >
              {canApprovePayroll ? "Tinjau & Setujui" : "Lihat Periode"} <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      )}

      {/* KPI Eksekutif HR / Finance / Director */}
      {(data.hr || data.payroll) && (
        <section className={execGridClass}>
          {data.hr && (
            <>
              <StatCard
                label="Karyawan Aktif"
                value={data.hr.active_headcount}
                hint={`Tetap ${data.hr.permanent_count} · PKWT ${data.hr.pkwt_count}${data.hr.expiring_pkwt_30d > 0 ? ` · ${data.hr.expiring_pkwt_30d} habis <30h` : ""}`}
                icon={<IconUsers size={17} />}
                tone="brand"
              />
              <StatCard
                label="Kehadiran Hari Ini"
                value={`${data.hr.attendance_rate_pct}%`}
                hint={`${data.hr.present_today} hadir · ${data.hr.pending_anomalies} anomali perlu tinjau`}
                icon={<IconClock size={17} />}
                tone={data.hr.pending_anomalies > 0 ? "warning" : "success"}
              />
            </>
          )}
          {data.payroll?.active_period && (
            <StatCard
              label={`Payroll ${data.payroll.active_period.period_code}`}
              value={formatCompactIDR(data.payroll.active_period.total_net)}
              hint={`${PERIOD_STATUS_LABEL[data.payroll.active_period.status]}${
                data.payroll.variance_net_pct !== undefined && data.payroll.variance_net_pct !== null
                  ? ` · ${data.payroll.variance_net_pct >= 0 ? "+" : ""}${data.payroll.variance_net_pct}% vs bln lalu`
                  : ""
              }`}
              icon={<IconWallet size={17} />}
              tone={data.payroll.active_period.status === "LOCKED" ? "success" : "brand"}
            />
          )}
          {data.director ? (
            <StatCard
              label="Turnover 12 Bln & Lembur"
              value={`${data.director.turnover_rate_12m_pct}%`}
              hint={`Lembur bulan ini: ${data.director.overtime_hours_month.toFixed(1)} jam pengali`}
              icon={<IconActivity size={17} />}
              tone="neutral"
            />
          ) : data.hr ? (
            <StatCard
              label="Cuti Menunggu HR"
              value={data.hr.pending_hr_leaves}
              hint="Antrean finalisasi HR di Approval Inbox"
              icon={<IconBriefcase size={17} />}
              tone={data.hr.pending_hr_leaves > 0 ? "warning" : "neutral"}
            />
          ) : data.payroll ? (
            <StatCard
              label="Adjustment / Rapel Pending"
              value={data.payroll.pending_adjustments}
              hint="Otomatis masuk kalkulasi periode aktif"
              icon={<IconActivity size={17} />}
              tone={data.payroll.pending_adjustments > 0 ? "warning" : "neutral"}
            />
          ) : null}
        </section>
      )}

      {/* KPI Tim untuk Manager */}
      {data.manager && (
        <section className="grid gap-4 sm:grid-cols-3">
          <StatCard
            label="Kehadiran Tim Hari Ini"
            value={`${data.manager.present_today}/${data.manager.team_size}`}
            hint={`Terlambat ${data.manager.late_today} · Cuti/Izin ${data.manager.on_leave_today}`}
            icon={<IconUsers size={17} />}
            tone="brand"
          />
          <StatCard
            label="Belum Check-In"
            value={data.manager.not_checked_in}
            hint="Anggota tim belum tercatat masuk hari ini"
            icon={<IconClock size={17} />}
            tone={data.manager.not_checked_in > 0 ? "warning" : "success"}
          />
          <StatCard
            label="Delegasi Approval"
            value={data.manager.active_delegation ? "Aktif" : "Tidak Aktif"}
            hint="Pengaturan pengalihan approval saat cuti"
            icon={<IconCheckCircle size={17} />}
            tone={data.manager.active_delegation ? "success" : "neutral"}
          />
        </section>
      )}

      {/* Ringkasan Pribadi Karyawan (Absensi + Sisa Cuti + Slip Gaji Terakhir bermasking UU PDP) */}
      {data.employee && (
        <section className="grid gap-4 sm:grid-cols-3">
          <Link href="/attendance" className="card-hover p-4">
            <p className="text-xs font-medium text-muted">Absensi Hari Ini</p>
            <p className="mt-1 text-lg font-semibold text-ink">
              {TODAY_LABEL[data.employee.today_status] ?? data.employee.today_status}
            </p>
            <p className="mt-1 text-xs text-muted">
              {data.employee.check_in_at
                ? `Masuk ${formatTimeWIB(data.employee.check_in_at)}${
                    data.employee.check_out_at ? ` · Pulang ${formatTimeWIB(data.employee.check_out_at)}` : ""
                  }`
                : "Buka halaman check-in →"}
            </p>
          </Link>
          <Link href="/leaves" className="card-hover p-4">
            <p className="text-xs font-medium text-muted">Sisa Cuti Tahunan</p>
            <p className="mt-1 font-mono text-lg font-semibold tabular-nums text-ink">
              {data.employee.annual_leave_remaining} hari
            </p>
            <p className="mt-1 text-xs text-muted">
              {data.employee.active_requests > 0
                ? `${data.employee.active_requests} pengajuan sedang diproses`
                : "Tidak ada pengajuan tertunda"}
            </p>
          </Link>
          <div className="card p-4 transition-colors hover:border-ink/25">
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs font-medium text-muted">Slip Gaji Terakhir</p>
              {data.employee.latest_payslip && (
                <button
                  type="button"
                  onClick={() => setShowPayslipAmount((v) => !v)}
                  className="inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-[11px] font-medium text-muted transition hover:bg-subtle hover:text-ink"
                  aria-label={showPayslipAmount ? "Sembunyikan nominal gaji" : "Tampilkan nominal gaji"}
                >
                  {showPayslipAmount ? <IconEyeOff size={13} /> : <IconEye size={13} />}
                  {showPayslipAmount ? "Sembunyikan" : "Tampilkan"}
                </button>
              )}
            </div>
            {data.employee.latest_payslip ? (
              <>
                <p className="mt-1 font-mono text-lg font-semibold tabular-nums text-emerald-700">
                  {showPayslipAmount
                    ? formatIDR(data.employee.latest_payslip.net_take_home_pay)
                    : "Rp ••••••••"}
                </p>
                <Link
                  href="/payroll/payslips"
                  className="mt-1 inline-flex items-center gap-1 text-xs text-accent hover:underline underline-offset-4"
                >
                  {data.employee.latest_payslip.period_name} · Unduh PDF <IconArrowRight size={12} />
                </Link>
              </>
            ) : (
              <>
                <p className="mt-1 text-lg font-semibold text-muted">Belum terbit</p>
                <p className="mt-1 text-xs text-muted">Slip gaji muncul pasca payroll terkunci</p>
              </>
            )}
          </div>
        </section>
      )}

      {/* Grafik Tren Payroll 6 Bulan (untuk Finance & Director) */}
      {data.payroll && data.payroll.trend.length > 0 && (
        <section className="card p-5">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <div>
              <h2 className="text-sm font-semibold text-ink">Tren Biaya Payroll (6 Periode Terakhir)</h2>
              <p className="text-xs text-muted">Ringkasan Take Home Pay &amp; Total Biaya Perusahaan.</p>
            </div>
            <Link href="/reports" className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline">
              Lihat Laporan Lengkap <IconArrowRight size={13} />
            </Link>
          </div>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-6">
            {data.payroll.trend.map((pt) => {
              const hComp = pt.total_company_cost <= 0 ? 0 : Math.max(10, Math.round((pt.total_company_cost / maxTrend) * 90));
              const hNet = pt.total_net <= 0 ? 0 : Math.max(8, Math.round((pt.total_net / maxTrend) * 90));
              return (
                <div key={pt.period_code} className="flex flex-col items-center rounded-xl border border-line bg-subtle/30 p-2.5">
                  <div className="flex h-[98px] items-end gap-1.5">
                    <div
                      className="w-4 rounded-t bg-ink/85"
                      style={{ height: `${hComp}px` }}
                      title={`Biaya: ${formatIDR(pt.total_company_cost)}`}
                    />
                    <div
                      className="w-4 rounded-t bg-emerald-600"
                      style={{ height: `${hNet}px` }}
                      title={`THP: ${formatIDR(pt.total_net)}`}
                    />
                  </div>
                  <p className="mt-1.5 font-mono text-[11px] font-semibold text-ink">{pt.period_code}</p>
                  <StatusBadge tone={PERIOD_STATUS_TONE[pt.status]}>
                    {formatCompactIDR(pt.total_net)}
                  </StatusBadge>
                </div>
              );
            })}
          </div>
        </section>
      )}
    </div>
  );
}
