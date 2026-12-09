"use client";

import Link from "next/link";
import { useState } from "react";
import { StatusBadge } from "@/components/ui";
import {
  IconArrowRight,
  IconCheckCircle,
  IconEye,
  IconEyeOff,
} from "@/components/icons";
import {
  PERIOD_STATUS_LABEL,
  PERIOD_STATUS_TONE,
  formatCompactIDR,
  formatIDR,
  type DashboardPeriodCard,
  type DashboardResponse,
  type PayrollTrendPoint,
} from "@/lib/payroll-types";
import { formatDateID, formatTimeWIB } from "@/lib/date";

export const TODAY_STATUS_LABEL: Record<string, string> = {
  NOT_CHECKED_IN: "Belum Check-In",
  CHECKED_IN: "Sudah Check-In",
  CHECKED_OUT: "Selesai Hari Ini",
  LEAVE: "Cuti / Izin",
  HOLIDAY: "Hari Libur",
};

export interface QuickActionItem {
  href: string;
  title: string;
  desc: string;
  badge?: string;
  icon: React.ReactNode;
}

export function FocusedActionsGrid({
  title = "Aksi cepat",
  items,
}: {
  title?: string;
  items: QuickActionItem[];
}) {
  if (items.length === 0) return null;
  return (
    <section className="space-y-3">
      <h2 className="text-sm font-semibold tracking-tight text-ink">{title}</h2>
      <div className="grid gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
        {items.map((item) => (
          <Link
            key={item.href + item.title}
            href={item.href}
            className="card-hover group flex flex-col p-4"
          >
            <div className="flex items-start justify-between gap-2">
              <span className="grid h-9 w-9 place-items-center rounded-xl border border-line bg-subtle text-ink transition-colors group-hover:border-emerald-200 group-hover:bg-emerald-50 group-hover:text-accent">
                {item.icon}
              </span>
              {item.badge && <span className="badge-neutral">{item.badge}</span>}
            </div>
            <h3 className="mt-3 text-[14px] font-semibold text-ink">{item.title}</h3>
            <p className="mt-0.5 flex-1 text-xs leading-relaxed text-muted">{item.desc}</p>
            <span className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-accent">
              Buka <IconArrowRight size={13} className="transition-transform group-hover:translate-x-0.5" />
            </span>
          </Link>
        ))}
      </div>
    </section>
  );
}

export function PayrollTrendCard({
  trend,
  showReportLink = true,
}: {
  trend: PayrollTrendPoint[];
  showReportLink?: boolean;
}) {
  if (trend.length === 0) return null;
  const maxTrend = Math.max(1, ...trend.map((t) => t.total_company_cost));

  return (
    <section className="card p-5">
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="text-[15px] font-semibold text-ink">Tren Biaya Payroll</h2>
          <p className="text-xs text-muted">Perbandingan Total Biaya Perusahaan vs Take Home Pay ({trend.length} periode terakhir).</p>
        </div>
        <div className="flex items-center gap-3 text-[11px] text-muted">
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-ink/85" /> Biaya Perusahaan
          </span>
          <span className="inline-flex items-center gap-1.5">
            <span className="h-2.5 w-2.5 rounded-sm bg-emerald-600" /> THP
          </span>
          {showReportLink && (
            <Link href="/reports" className="inline-flex items-center gap-1 font-semibold text-accent hover:underline">
              Laporan <IconArrowRight size={12} />
            </Link>
          )}
        </div>
      </div>

      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-6">
        {trend.map((pt) => {
          const hComp = pt.total_company_cost <= 0 ? 0 : Math.max(12, Math.round((pt.total_company_cost / maxTrend) * 96));
          const hNet = pt.total_net <= 0 ? 0 : Math.max(10, Math.round((pt.total_net / maxTrend) * 96));
          return (
            <div key={pt.period_code} className="flex flex-col items-center rounded-xl border border-line bg-subtle/30 p-3">
              <div className="flex h-[104px] items-end gap-1.5">
                <div
                  className="w-4 rounded-t bg-ink/85 transition-all"
                  style={{ height: `${hComp}px` }}
                  title={`Biaya Perusahaan: ${formatIDR(pt.total_company_cost)}`}
                />
                <div
                  className="w-4 rounded-t bg-emerald-600 transition-all"
                  style={{ height: `${hNet}px` }}
                  title={`Take Home Pay: ${formatIDR(pt.total_net)}`}
                />
              </div>
              <p className="mt-2 font-mono text-[11px] font-semibold text-ink">{pt.period_code}</p>
              <div className="mt-1">
                <StatusBadge tone={PERIOD_STATUS_TONE[pt.status]}>
                  {formatCompactIDR(pt.total_net)}
                </StatusBadge>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}

export function DepartmentHeadcountCard({
  departments,
  totalActive,
}: {
  departments: Array<{ department_name: string; active_count: number }>;
  totalActive: number;
}) {
  const maxCnt = Math.max(1, ...departments.map((d) => d.active_count));
  return (
    <section className="card p-5">
      <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
        <div>
          <h2 className="text-[15px] font-semibold text-ink">Komposisi Departemen</h2>
          <p className="text-xs text-muted">Sebaran {totalActive} karyawan aktif saat ini.</p>
        </div>
        <Link href="/reports" className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline">
          Detail <IconArrowRight size={12} />
        </Link>
      </div>
      {departments.length === 0 ? (
        <p className="py-6 text-center text-xs text-muted">Belum ada data departemen aktif.</p>
      ) : (
        <ul className="mt-4 space-y-3">
          {departments.map((d) => {
            const pct = totalActive > 0 ? Math.round((d.active_count / totalActive) * 100) : 0;
            const barW = Math.max(8, Math.round((d.active_count / maxCnt) * 100));
            return (
              <li key={d.department_name} className="space-y-1">
                <div className="flex items-center justify-between text-xs">
                  <span className="truncate font-medium text-ink">{d.department_name}</span>
                  <span className="shrink-0 font-mono text-muted tabular-nums">
                    <strong className="text-ink">{d.active_count}</strong> ({pct}%)
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-subtle">
                  <div className="h-full rounded-full bg-accent/85" style={{ width: `${barW}%` }} />
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </section>
  );
}

const PIPELINE_STEPS: Array<{ key: string; label: string }> = [
  { key: "DRAFT", label: "Draft" },
  { key: "CALCULATED", label: "Kalkulasi" },
  { key: "VERIFIED", label: "Verifikasi" },
  { key: "APPROVED", label: "Approval" },
  { key: "LOCKED", label: "Terkunci" },
];

function stepIndexFor(status: string): number {
  if (status === "CALCULATING") return 1;
  const idx = PIPELINE_STEPS.findIndex((s) => s.key === status);
  return idx >= 0 ? idx : 0;
}

export function PayrollPipelineCard({ period }: { period: DashboardPeriodCard }) {
  const activeIdx = stepIndexFor(period.status);
  return (
    <section className="card p-5">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-line pb-3.5">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-[15px] font-semibold text-ink">Alur Periode {period.name}</h2>
            <StatusBadge tone={PERIOD_STATUS_TONE[period.status]}>
              {PERIOD_STATUS_LABEL[period.status]}
            </StatusBadge>
          </div>
          <p className="mt-1 text-xs text-muted">
            Jadwal bayar {formatDateID(period.payment_date)} · {period.total_employees} karyawan · Bruto{" "}
            <span className="font-mono font-medium text-ink">{formatIDR(period.total_gross)}</span>
          </p>
        </div>
        <Link href={`/payroll/${period.id}`} className="btn-primary btn-sm">
          Kelola Periode <IconArrowRight size={14} />
        </Link>
      </div>

      <ol className="mt-4 grid grid-cols-5 gap-2">
        {PIPELINE_STEPS.map((st, idx) => {
          const done = idx < activeIdx || period.status === "LOCKED";
          const current = idx === activeIdx && period.status !== "LOCKED";
          return (
            <li key={st.key} className="flex flex-col items-center text-center">
              <div
                className={`flex h-7 w-7 items-center justify-center rounded-full border text-xs font-semibold ${
                  done
                    ? "border-emerald-600 bg-emerald-600 text-white"
                    : current
                      ? "border-brand bg-brand/10 text-brand"
                      : "border-line bg-subtle text-muted"
                }`}
              >
                {done ? <IconCheckCircle size={14} /> : idx + 1}
              </div>
              <span
                className={`mt-1.5 text-[11px] font-medium ${
                  done || current ? "text-ink" : "text-muted"
                }`}
              >
                {st.label}
              </span>
            </li>
          );
        })}
      </ol>
    </section>
  );
}

export function PersonalCompactStrip({
  emp,
}: {
  emp: NonNullable<DashboardResponse["employee"]>;
}) {
  const [showSalary, setShowSalary] = useState(false);

  return (
    <section className="card p-4 sm:p-5">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h2 className="text-xs font-semibold uppercase tracking-wide text-muted">Ringkasan Pribadi Anda</h2>
        <Link href="/profile" className="text-xs font-medium text-accent hover:underline">
          Profil &amp; UU PDP →
        </Link>
      </div>
      <div className="grid gap-3 sm:grid-cols-3">
        <Link href="/attendance" className="rounded-xl border border-line bg-subtle/40 p-3.5 transition hover:border-ink/25">
          <p className="text-[11px] font-medium text-muted">Absensi Hari Ini</p>
          <p className="mt-1 text-sm font-semibold text-ink">
            {TODAY_STATUS_LABEL[emp.today_status] ?? emp.today_status}
          </p>
          <p className="mt-0.5 text-[11.5px] text-muted">
            {emp.check_in_at
              ? `Masuk ${formatTimeWIB(emp.check_in_at)}${emp.check_out_at ? ` · Pulang ${formatTimeWIB(emp.check_out_at)}` : ""}`
              : "Check-in sekarang →"}
          </p>
        </Link>

        <Link href="/leaves" className="rounded-xl border border-line bg-subtle/40 p-3.5 transition hover:border-ink/25">
          <p className="text-[11px] font-medium text-muted">Sisa Cuti Tahunan</p>
          <p className="mt-1 font-mono text-sm font-semibold tabular-nums text-ink">
            {emp.annual_leave_remaining} hari
          </p>
          <p className="mt-0.5 text-[11.5px] text-muted">
            {emp.active_requests > 0 ? `${emp.active_requests} pengajuan diproses` : "Tidak ada pengajuan tertunda"}
          </p>
        </Link>

        <div className="rounded-xl border border-line bg-subtle/40 p-3.5">
          <div className="flex items-center justify-between gap-1">
            <p className="text-[11px] font-medium text-muted">Slip Gaji Terakhir</p>
            {emp.latest_payslip && (
              <button
                type="button"
                onClick={() => setShowSalary((v) => !v)}
                className="inline-flex items-center gap-1 rounded px-1 py-0.5 text-[10.5px] font-medium text-muted hover:bg-surface hover:text-ink"
                aria-label={showSalary ? "Sembunyikan nominal gaji" : "Tampilkan nominal gaji"}
              >
                {showSalary ? <IconEyeOff size={12} /> : <IconEye size={12} />}
                {showSalary ? "Tutup" : "Lihat"}
              </button>
            )}
          </div>
          {emp.latest_payslip ? (
            <>
              <p className="mt-1 font-mono text-sm font-semibold tabular-nums text-emerald-700">
                {showSalary ? formatIDR(emp.latest_payslip.net_take_home_pay) : "Rp ••••••••"}
              </p>
              <Link href="/payroll/payslips" className="mt-0.5 inline-flex items-center gap-1 text-[11.5px] text-accent hover:underline">
                {emp.latest_payslip.period_name} · PDF →
              </Link>
            </>
          ) : (
            <p className="mt-1 text-sm font-medium text-muted">Belum terbit</p>
          )}
        </div>
      </div>
    </section>
  );
}
