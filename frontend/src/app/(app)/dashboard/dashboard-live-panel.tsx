"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, Avatar, StatCard, StatusBadge } from "@/components/ui";
import {
  IconActivity,
  IconAlertTriangle,
  IconArrowRight,
  IconBriefcase,
  IconBuilding,
  IconCalendar,
  IconCheckCircle,
  IconClock,
  IconEye,
  IconEyeOff,
  IconFileText,
  IconKey,
  IconRefresh,
  IconScroll,
  IconShield,
  IconSliders,
  IconUser,
  IconUsers,
  IconWallet,
} from "@/components/icons";
import {
  PERIOD_STATUS_LABEL,
  formatCompactIDR,
  formatIDR,
  type DashboardResponse,
} from "@/lib/payroll-types";
import { formatDateID, formatTimeWIB } from "@/lib/date";
import { formatActionTitle, formatTimestamp } from "@/app/(app)/admin/audit-logs/audit-constants";
import {
  DepartmentHeadcountCard,
  FocusedActionsGrid,
  PayrollPipelineCard,
  PayrollTrendCard,
  PersonalCompactStrip,
  TODAY_STATUS_LABEL,
  type QuickActionItem,
} from "./dashboard-widgets";

export interface DashboardPanelProps {
  roleCode: string;
  pendingApprovalsCount: number;
  canApprovePayroll: boolean;
  canManageUsers: boolean;
  canReadAudit: boolean;
}

const TEAM_STATUS_BADGE: Record<string, { label: string; tone: "success" | "warning" | "info" | "neutral" }> = {
  PRESENT: { label: "Hadir", tone: "success" },
  LATE: { label: "Terlambat", tone: "warning" },
  LEAVE: { label: "Cuti", tone: "info" },
  SICK: { label: "Sakit", tone: "info" },
  PERMIT: { label: "Izin", tone: "info" },
  NOT_CHECKED_IN: { label: "Belum Masuk", tone: "neutral" },
};

const HOLIDAY_TYPE_LABEL: Record<string, string> = {
  NATIONAL: "Libur Nasional",
  JOINT_LEAVE: "Cuti Bersama",
  COMPANY: "Libur Perusahaan",
};

export function DashboardLivePanel({
  roleCode,
  pendingApprovalsCount,
  canApprovePayroll,
  canManageUsers,
  canReadAudit,
}: DashboardPanelProps) {
  const [data, setData] = useState<DashboardResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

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
        setError(e instanceof ApiError ? e.message : "Gagal memuat ringkasan dashboard.");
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
      <div className="space-y-5">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="h-24 animate-pulse rounded-2xl border border-line bg-subtle/50" />
          ))}
        </div>
        <div className="grid gap-5 lg:grid-cols-2">
          <div className="h-56 animate-pulse rounded-2xl border border-line bg-subtle/50" />
          <div className="h-56 animate-pulse rounded-2xl border border-line bg-subtle/50" />
        </div>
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

  switch (roleCode) {
    case "SUPER_ADMIN":
      return <SuperAdminView data={data} canApprovePayroll={canApprovePayroll} />;
    case "DIRECTOR":
      return <DirectorView data={data} />;
    case "HR":
      return <HRView data={data} pendingApprovalsCount={pendingApprovalsCount} />;
    case "FINANCE":
      return <FinanceView data={data} />;
    case "MANAGER":
      return <ManagerView data={data} pendingApprovalsCount={pendingApprovalsCount} />;
    case "EMPLOYEE":
      return <EmployeeView data={data} />;
    default:
      return (
        <CustomRoleView
          data={data}
          canApprovePayroll={canApprovePayroll}
          canManageUsers={canManageUsers}
          canReadAudit={canReadAudit}
        />
      );
  }
}

/* ============================================================================
 * 1. SUPER ADMIN — Pusat Kendali Sistem, Keamanan & Tata Kelola
 * ==========================================================================*/
function SuperAdminView({
  data,
  canApprovePayroll,
}: {
  data: DashboardResponse;
  canApprovePayroll: boolean;
}) {
  const adm = data.admin;
  const actions: QuickActionItem[] = [
    {
      href: "/admin/users",
      title: "Manajemen Pengguna",
      desc: "Kelola status akun, kirim ulang aktivasi, ubah peran, dan reset 2FA.",
      badge: adm ? `${adm.total_users} akun` : "Admin",
      icon: <IconKey size={18} />,
    },
    {
      href: "/admin/roles",
      title: "Role & Hak Akses",
      desc: "Atur matriks 47 izin granular dan kebijakan wajib 2FA per peran.",
      badge: adm ? `${adm.total_roles} peran` : "RBAC",
      icon: <IconShield size={18} />,
    },
    {
      href: "/admin/audit-logs",
      title: "Audit Log Keamanan",
      desc: "Telusuri jejak aktivitas sensitif append-only sesuai UU PDP.",
      badge: adm && adm.high_audit_24h > 0 ? `${adm.high_audit_24h} HIGH (24j)` : "UU PDP",
      icon: <IconScroll size={18} />,
    },
    {
      href: "/admin/system",
      title: "Status Sistem & Enkripsi",
      desc: "Pantau koneksi database, object storage, runtime, dan kunci AES-256.",
      badge: "Operasional",
      icon: <IconActivity size={18} />,
    },
  ];

  return (
    <div className="space-y-6">
      {adm && adm.locked_users > 0 && (
        <Alert tone="warning" title={`${adm.locked_users} Akun Pengguna Sedang Terkunci`}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>Terdeteksi akun terkunci akibat percobaan login gagal beruntun atau penguncian manual.</span>
            <Link href="/admin/users" className="inline-flex items-center gap-1 font-semibold underline underline-offset-4">
              Tinjau Pengguna <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      )}

      {data.payroll?.awaiting_approval && canApprovePayroll && (
        <Alert tone="info" title={`Payroll ${data.payroll.awaiting_approval.name} Menunggu Persetujuan Director`}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span>
              Total THP <strong className="font-mono">{formatIDR(data.payroll.awaiting_approval.total_net)}</strong> ({data.payroll.awaiting_approval.total_employees} karyawan).
            </span>
            <Link href={`/payroll/${data.payroll.awaiting_approval.id}`} className="inline-flex items-center gap-1 font-semibold underline underline-offset-4">
              Lihat Periode <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      )}

      {/* KPI Sistem & Keamanan */}
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          label="Pengguna Aktif"
          value={adm ? `${adm.active_users}/${adm.total_users}` : "—"}
          hint={
            adm
              ? `Pending ${adm.pending_activation_users} · Terkunci ${adm.locked_users} · Nonaktif ${adm.disabled_users}`
              : "Ringkasan akun sistem"
          }
          icon={<IconKey size={17} />}
          tone={adm && adm.locked_users > 0 ? "warning" : "brand"}
        />
        <StatCard
          label="Adopsi 2FA (TOTP)"
          value={adm ? `${adm.totp_enabled_users} akun` : "—"}
          hint={
            adm
              ? adm.totp_required_missing > 0
                ? `${adm.totp_required_missing} akun role sensitif belum aktivasi 2FA`
                : "Seluruh role wajib 2FA telah patuh"
              : ""
          }
          icon={<IconShield size={17} />}
          tone={adm && adm.totp_required_missing > 0 ? "warning" : "success"}
        />
        <StatCard
          label="Audit Prioritas Tinggi (24j)"
          value={adm ? adm.high_audit_24h : 0}
          hint={`${adm?.total_roles ?? 6} peran aktif dalam matriks RBAC`}
          icon={<IconScroll size={17} />}
          tone={adm && adm.high_audit_24h > 0 ? "warning" : "neutral"}
        />
        <StatCard
          label="Organisasi & Payroll"
          value={data.hr ? `${data.hr.active_headcount} karyawan` : "—"}
          hint={
            data.payroll?.active_period
              ? `Payroll ${data.payroll.active_period.period_code}: ${PERIOD_STATUS_LABEL[data.payroll.active_period.status]}`
              : "Belum ada periode payroll aktif"
          }
          icon={<IconBuilding size={17} />}
          tone="success"
        />
      </section>

      {/* Panel Utama: Log Audit Prioritas Tinggi + Ringkasan Lintas Modul */}
      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
        <section className="card p-5">
          <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
            <div>
              <h2 className="text-[15px] font-semibold text-ink">Aktivitas Sensitif Terbaru (Severity HIGH)</h2>
              <p className="text-xs text-muted">Jejak audit append-only untuk pemantauan keamanan &amp; kepatuhan UU PDP.</p>
            </div>
            <Link href="/admin/audit-logs" className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline">
              Semua Log <IconArrowRight size={12} />
            </Link>
          </div>
          {adm && adm.recent_high_audits.length > 0 ? (
            <ul className="mt-3 divide-y divide-line">
              {adm.recent_high_audits.map((log) => {
                const ts = formatTimestamp(log.created_at);
                return (
                  <li key={log.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                    <div className="min-w-0">
                      <p className="truncate text-[13px] font-medium text-ink">
                        {formatActionTitle(log.action)}
                      </p>
                      <p className="truncate text-xs text-muted">
                        <span className="font-mono">{log.actor_email}</span> · {log.entity_type}
                      </p>
                    </div>
                    <div className="flex shrink-0 items-center gap-2">
                      <span className="badge-danger text-[10.5px]">HIGH</span>
                      <span className="font-mono text-[11px] text-muted tabular-nums">
                        {ts.date} {ts.time}
                      </span>
                    </div>
                  </li>
                );
              })}
            </ul>
          ) : (
            <p className="py-8 text-center text-xs text-muted">Belum ada catatan aktivitas prioritas tinggi.</p>
          )}
        </section>

        <section className="card p-5">
          <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
            <div>
              <h2 className="text-[15px] font-semibold text-ink">Ringkasan Operasional Platform</h2>
              <p className="text-xs text-muted">Pantauan cepat lintas modul SDM, Payroll, dan Infrastruktur.</p>
            </div>
            <Link href="/admin/system" className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline">
              Status Sistem <IconArrowRight size={12} />
            </Link>
          </div>
          <div className="mt-4 space-y-2.5 text-xs">
            <Link href="/employees" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Karyawan Aktif &amp; Kontrak</span>
              <span className="font-mono font-semibold text-ink">
                {data.hr ? `${data.hr.active_headcount} (${data.hr.pkwt_count} PKWT)` : "—"}
              </span>
            </Link>
            <Link href="/attendance/recap" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Kehadiran Hari Ini &amp; Anomali</span>
              <span className="font-mono font-semibold text-ink">
                {data.hr ? `${data.hr.attendance_rate_pct}% · ${data.hr.pending_anomalies} anomali` : "—"}
              </span>
            </Link>
            <Link href="/payroll" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Payroll Periode Aktif</span>
              <span className="font-mono font-semibold text-emerald-700">
                {data.payroll?.active_period ? formatCompactIDR(data.payroll.active_period.total_net) : "—"}
              </span>
            </Link>
            <Link href="/admin/users" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Akun Menunggu Aktivasi Email</span>
              <span className="font-mono font-semibold text-ink">{adm?.pending_activation_users ?? 0} akun</span>
            </Link>
          </div>
        </section>
      </div>

      <FocusedActionsGrid title="Administrasi & Tata Kelola" items={actions} />
    </div>
  );
}

/* ============================================================================
 * 2. DIRECTOR — Dasbor Eksekutif, Strategi & Persetujuan Payroll
 * ==========================================================================*/
function DirectorView({ data }: { data: DashboardResponse }) {
  const actions: QuickActionItem[] = [
    {
      href: "/reports",
      title: "Laporan Strategis",
      desc: "Analisis komposisi SDM, turnover, biaya payroll per departemen, & pajak.",
      badge: "Eksekutif",
      icon: <IconActivity size={18} />,
    },
    {
      href: "/payroll",
      title: "Persetujuan Payroll",
      desc: "Tinjau hasil verifikasi Finance dan berikan persetujuan akhir penggajian.",
      badge: data.payroll?.awaiting_approval ? "Perlu Approval" : "Payroll",
      icon: <IconWallet size={18} />,
    },
    {
      href: "/employees",
      title: "Direktori Karyawan",
      desc: "Tinjau profil seluruh karyawan, struktur jabatan, dan status kontrak.",
      badge: data.hr ? `${data.hr.active_headcount} aktif` : "SDM",
      icon: <IconUsers size={18} />,
    },
    {
      href: "/admin/audit-logs",
      title: "Audit Log Kepatuhan",
      desc: "Pantau aktivitas persetujuan, perubahan gaji, dan kepatuhan UU PDP.",
      badge: "Kepatuhan",
      icon: <IconScroll size={18} />,
    },
  ];

  const activePeriod = data.payroll?.active_period;

  return (
    <div className="space-y-6">
      {data.payroll?.awaiting_approval && (
        <Alert
          tone="warning"
          title={`Payroll ${data.payroll.awaiting_approval.name} Menunggu Persetujuan Anda`}
        >
          <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
            <span>
              Total Take Home Pay{" "}
              <strong className="font-mono">{formatIDR(data.payroll.awaiting_approval.total_net)}</strong> untuk{" "}
              {data.payroll.awaiting_approval.total_employees} karyawan (jadwal bayar{" "}
              {formatDateID(data.payroll.awaiting_approval.payment_date)}).
            </span>
            <Link
              href={`/payroll/${data.payroll.awaiting_approval.id}`}
              className="btn-primary btn-sm"
            >
              Tinjau &amp; Setujui <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      )}

      {/* 4 KPI Eksekutif */}
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          label="Total Karyawan Aktif"
          value={data.hr?.active_headcount ?? 0}
          hint={
            data.hr
              ? `Tetap ${data.hr.permanent_count} · PKWT ${data.hr.pkwt_count} · Probation ${data.hr.probation_count}`
              : ""
          }
          icon={<IconUsers size={17} />}
          tone="brand"
        />
        <StatCard
          label={activePeriod ? `Biaya Payroll ${activePeriod.period_code}` : "Biaya Payroll Aktif"}
          value={activePeriod ? formatCompactIDR(activePeriod.total_company_cost) : "—"}
          hint={
            activePeriod
              ? `THP ${formatCompactIDR(activePeriod.total_net)}${
                  data.payroll?.variance_net_pct !== undefined && data.payroll?.variance_net_pct !== null
                    ? ` · ${data.payroll.variance_net_pct >= 0 ? "+" : ""}${data.payroll.variance_net_pct}% MoM`
                    : ""
                }`
              : "Belum ada periode payroll"
          }
          icon={<IconWallet size={17} />}
          tone={activePeriod?.status === "LOCKED" ? "success" : "brand"}
        />
        <StatCard
          label="Tingkat Turnover (12 Bln)"
          value={`${data.director?.turnover_rate_12m_pct ?? 0}%`}
          hint={
            data.hr
              ? `Kehadiran hari ini ${data.hr.attendance_rate_pct}% (${data.hr.present_today} hadir)`
              : ""
          }
          icon={<IconActivity size={17} />}
          tone={(data.director?.turnover_rate_12m_pct ?? 0) > 15 ? "warning" : "success"}
        />
        <StatCard
          label="Jam Pengali Lembur Bulan Ini"
          value={`${(data.director?.overtime_hours_month ?? 0).toFixed(1)} jam`}
          hint="Total lembur disetujui sesuai PP 35/2021"
          icon={<IconClock size={17} />}
          tone="neutral"
        />
      </section>

      {/* Grafik Tren Payroll + Komposisi Departemen */}
      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.5fr)_minmax(0,1fr)]">
        {data.payroll && data.payroll.trend.length > 0 ? (
          <PayrollTrendCard trend={data.payroll.trend} />
        ) : (
          <section className="card flex items-center justify-center p-8 text-xs text-muted">
            Belum ada histori periode payroll untuk grafik tren.
          </section>
        )}
        {data.hr && (
          <DepartmentHeadcountCard
            departments={data.hr.department_headcount}
            totalActive={data.hr.active_headcount}
          />
        )}
      </div>

      <FocusedActionsGrid title="Menu Eksekutif" items={actions} />
    </div>
  );
}

/* ============================================================================
 * 3. HR — Pusat Operasional SDM, Kontrak & Kehadiran
 * ==========================================================================*/
function HRView({
  data,
  pendingApprovalsCount,
}: {
  data: DashboardResponse;
  pendingApprovalsCount: number;
}) {
  const hr = data.hr;
  const actions: QuickActionItem[] = [
    {
      href: "/employees",
      title: "Direktori Karyawan",
      desc: "Kelola profil, riwayat jabatan/promosi, kontrak PKWT, & dokumen privat.",
      badge: hr ? `${hr.active_headcount} aktif` : "SDM",
      icon: <IconUsers size={18} />,
    },
    {
      href: "/employees/import",
      title: "Import Excel Massal",
      desc: "Onboarding karyawan massal dengan validasi dry-run & aktivasi otomatis.",
      badge: "Onboarding",
      icon: <IconFileText size={18} />,
    },
    {
      href: "/leaves/reports",
      title: "Rekap & Saldo Cuti",
      desc: "Pantau saldo tahunan, terapkan Cuti Bersama, & proses tutup tahun.",
      badge: "Cuti",
      icon: <IconBriefcase size={18} />,
    },
    {
      href: "/organization",
      title: "Organisasi & Geofence",
      desc: "Kelola departemen, jabatan, lokasi kantor, serta koordinat geofence.",
      badge: "Master",
      icon: <IconBuilding size={18} />,
    },
  ];

  return (
    <div className="space-y-6">
      {/* 4 KPI Operasional HR */}
      {hr && (
        <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <StatCard
            label="Karyawan Aktif"
            value={hr.active_headcount}
            hint={`Tetap ${hr.permanent_count} · PKWT ${hr.pkwt_count} · Probation ${hr.probation_count}`}
            icon={<IconUsers size={17} />}
            tone="brand"
          />
          <StatCard
            label="Kehadiran Hari Ini"
            value={`${hr.attendance_rate_pct}%`}
            hint={`${hr.present_today} dari ${hr.active_headcount} karyawan tercatat hadir`}
            icon={<IconClock size={17} />}
            tone="success"
          />
          <StatCard
            label="Anomali Perlu Tinjau"
            value={hr.pending_anomalies}
            hint="Check-in luar geofence / lupa check-out"
            icon={<IconAlertTriangle size={17} />}
            tone={hr.pending_anomalies > 0 ? "warning" : "neutral"}
          />
          <StatCard
            label="Cuti Menunggu Finalisasi HR"
            value={hr.pending_hr_leaves}
            hint={pendingApprovalsCount > 0 ? `${pendingApprovalsCount} total antrean di Approval Inbox` : "Semua antrean cuti terselesaikan"}
            icon={<IconBriefcase size={17} />}
            tone={hr.pending_hr_leaves > 0 ? "warning" : "neutral"}
          />
        </section>
      )}

      {/* Workspace HR: Kontrak PKWT Berakhir + Antrean Tugas HR & Distribusi Departemen */}
      {hr && (
        <div className="grid gap-5 lg:grid-cols-[minmax(0,1.35fr)_minmax(0,1fr)]">
          <div className="space-y-5">
            <section className="card p-5">
              <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
                <div>
                  <h2 className="text-[15px] font-semibold text-ink">Kontrak PKWT Berakhir (≤ 60 Hari)</h2>
                  <p className="text-xs text-muted">
                    Segera evaluasi perpanjangan atau pengangkatan menjadi karyawan tetap.
                  </p>
                </div>
                <span className={hr.expiring_pkwt_60d > 0 ? "badge-warning" : "badge-success"}>
                  {hr.expiring_pkwt_60d} kontrak
                </span>
              </div>
              {hr.expiring_contracts.length > 0 ? (
                <ul className="mt-3 divide-y divide-line">
                  {hr.expiring_contracts.map((ec) => (
                    <li key={ec.employee_id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                      <div className="min-w-0">
                        <Link
                          href={`/employees/${ec.employee_id}`}
                          className="truncate text-[13.5px] font-semibold text-ink hover:text-accent hover:underline"
                        >
                          {ec.full_name}
                        </Link>
                        <p className="truncate text-xs text-muted">
                          <span className="font-mono">{ec.employee_code}</span> · {ec.position_title} ({ec.department_name})
                        </p>
                      </div>
                      <div className="flex shrink-0 items-center gap-2">
                        <span className="font-mono text-xs text-muted">{formatDateID(ec.end_date)}</span>
                        <span className={ec.days_remaining <= 30 ? "badge-danger" : "badge-warning"}>
                          {ec.days_remaining} hari lagi
                        </span>
                      </div>
                    </li>
                  ))}
                </ul>
              ) : (
                <p className="py-7 text-center text-xs text-muted">
                  Tidak ada kontrak PKWT yang akan berakhir dalam 60 hari ke depan.
                </p>
              )}
            </section>

            <DepartmentHeadcountCard
              departments={hr.department_headcount}
              totalActive={hr.active_headcount}
            />
          </div>

          <section className="card p-5">
            <div className="border-b border-line pb-3">
              <h2 className="text-[15px] font-semibold text-ink">Antrean Tugas HR Hari Ini</h2>
              <p className="text-xs text-muted">Prioritas tindak lanjut operasional harian tim HR.</p>
            </div>
            <div className="mt-4 space-y-2.5 text-xs">
              <Link href="/approvals" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <div>
                  <p className="font-semibold text-ink">Persetujuan Cuti Tahap HR</p>
                  <p className="mt-0.5 text-muted">Verifikasi saldo &amp; finalisasi cuti yang disetujui atasan</p>
                </div>
                <span className={hr.pending_hr_leaves > 0 ? "badge-warning" : "badge-neutral"}>
                  {hr.pending_hr_leaves} pending
                </span>
              </Link>
              <Link href="/attendance?review=1" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <div>
                  <p className="font-semibold text-ink">Tinjau Anomali Kehadiran</p>
                  <p className="mt-0.5 text-muted">Validasi check-in luar geofence &amp; status incomplete</p>
                </div>
                <span className={hr.pending_anomalies > 0 ? "badge-warning" : "badge-neutral"}>
                  {hr.pending_anomalies} item
                </span>
              </Link>
              <Link href="/employees?status=PROBATION" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <div>
                  <p className="font-semibold text-ink">Monitoring Masa Probation</p>
                  <p className="mt-0.5 text-muted">Karyawan baru yang sedang menjalani masa percobaan</p>
                </div>
                <span className="badge-info">{hr.probation_count} orang</span>
              </Link>
              <Link href="/attendance/settings" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <div>
                  <p className="font-semibold text-ink">Jadwal Kerja &amp; Hari Libur</p>
                  <p className="mt-0.5 text-muted">Atur jam kerja, cuti bersama, &amp; sinkronisasi Google Calendar</p>
                </div>
                <IconArrowRight size={14} className="text-muted" />
              </Link>
            </div>
          </section>
        </div>
      )}

      {data.employee && <PersonalCompactStrip emp={data.employee} />}
      <FocusedActionsGrid title="Modul SDM" items={actions} />
    </div>
  );
}

/* ============================================================================
 * 4. FINANCE — Pusat Penggajian, Pajak PPh 21, BPJS & Bank Transfer
 * ==========================================================================*/
function FinanceView({ data }: { data: DashboardResponse }) {
  const pay = data.payroll;
  const active = pay?.active_period;
  const missingTotal = (pay?.missing_bank_count ?? 0) + (pay?.missing_salary_count ?? 0);

  const actions: QuickActionItem[] = [
    {
      href: "/payroll",
      title: "Proses Payroll",
      desc: "Jalankan kalkulasi batch, verifikasi, penguncian, & ekspor CSV transfer bank.",
      badge: active ? PERIOD_STATUS_LABEL[active.status] : "Payroll",
      icon: <IconWallet size={18} />,
    },
    {
      href: "/payroll/components",
      title: "Komponen & Struktur Gaji",
      desc: "Kelola komponen penghasilan/BPJS, gaji karyawan, & adjustment rapel.",
      badge: pay && pay.pending_adjustments > 0 ? `${pay.pending_adjustments} rapel` : "Master",
      icon: <IconSliders size={18} />,
    },
    {
      href: "/payroll/payslips",
      title: "Daftar Slip Gaji",
      desc: "Tinjau slip gaji resmi terbit & unduh PDF ber-checksum SHA-256.",
      badge: "Arsip",
      icon: <IconFileText size={18} />,
    },
    {
      href: "/reports",
      title: "Laporan Payroll & Pajak",
      desc: "Rekap biaya per departemen, potongan PPh 21 TER, & iuran BPJS.",
      badge: "Laporan",
      icon: <IconActivity size={18} />,
    },
  ];

  return (
    <div className="space-y-6">
      {/* Banner Kontekstual Tahap Payroll */}
      {pay?.awaiting_lock ? (
        <Alert tone="success" title={`Payroll ${pay.awaiting_lock.name} Disetujui Director — Siap Dikunci`}>
          <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
            <span>
              Unduh CSV transfer bank dan kunci periode untuk menerbitkan slip gaji resmi {pay.awaiting_lock.total_employees} karyawan.
            </span>
            <Link href={`/payroll/${pay.awaiting_lock.id}`} className="btn-primary btn-sm">
              Kunci &amp; Terbitkan <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      ) : pay?.awaiting_verification ? (
        <Alert tone="warning" title={`Payroll ${pay.awaiting_verification.name} Siap Diverifikasi Finance`}>
          <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
            <span>
              Kalkulasi selesai untuk {pay.awaiting_verification.total_employees} karyawan (THP{" "}
              <strong className="font-mono">{formatIDR(pay.awaiting_verification.total_net)}</strong>). Periksa rincian lalu ajukan ke Director.
            </span>
            <Link href={`/payroll/${pay.awaiting_verification.id}`} className="btn-primary btn-sm">
              Verifikasi Sekarang <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      ) : pay?.awaiting_approval ? (
        <Alert tone="info" title={`Payroll ${pay.awaiting_approval.name} Menunggu Persetujuan Director`}>
          <div className="mt-1 flex flex-wrap items-center justify-between gap-2">
            <span>
              Total THP <strong className="font-mono">{formatIDR(pay.awaiting_approval.total_net)}</strong> (jadwal bayar{" "}
              {formatDateID(pay.awaiting_approval.payment_date)}).
            </span>
            <Link href={`/payroll/${pay.awaiting_approval.id}`} className="inline-flex items-center gap-1 font-semibold underline underline-offset-4">
              Lihat Periode <IconArrowRight size={13} />
            </Link>
          </div>
        </Alert>
      ) : null}

      {/* 4 KPI Penggajian & Kesiapan Data */}
      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard
          label={active ? `THP Periode ${active.period_code}` : "THP Periode Aktif"}
          value={active ? formatCompactIDR(active.total_net) : "—"}
          hint={
            active
              ? `${PERIOD_STATUS_LABEL[active.status]}${
                  pay?.variance_net_pct !== undefined && pay?.variance_net_pct !== null
                    ? ` · ${pay.variance_net_pct >= 0 ? "+" : ""}${pay.variance_net_pct}% vs bln lalu`
                    : ""
                }`
              : "Buat periode baru di menu Payroll"
          }
          icon={<IconWallet size={17} />}
          tone={active?.status === "LOCKED" ? "success" : "brand"}
        />
        <StatCard
          label="Total Biaya Perusahaan"
          value={active ? formatCompactIDR(active.total_company_cost) : "—"}
          hint={active ? `Bruto ${formatCompactIDR(active.total_gross)} + iuran BPJS perusahaan` : "Termasuk BPJS Kesehatan & TK"}
          icon={<IconActivity size={17} />}
          tone="neutral"
        />
        <StatCard
          label="Adjustment / Rapel Pending"
          value={pay?.pending_adjustments ?? 0}
          hint="Otomatis masuk kalkulasi periode aktif"
          icon={<IconSliders size={17} />}
          tone={(pay?.pending_adjustments ?? 0) > 0 ? "warning" : "neutral"}
        />
        <StatCard
          label="Kelengkapan Data Payroll"
          value={missingTotal === 0 ? "100% Siap" : `${missingTotal} perlu dilengkapi`}
          hint={`Tanpa rekening: ${pay?.missing_bank_count ?? 0} · Tanpa struktur gaji: ${pay?.missing_salary_count ?? 0}`}
          icon={<IconCheckCircle size={17} />}
          tone={missingTotal > 0 ? "warning" : "success"}
        />
      </section>

      {/* Pipeline Periode Aktif + Checklist Kesiapan */}
      <div className="grid gap-5 lg:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)]">
        {active ? (
          <PayrollPipelineCard period={active} />
        ) : (
          <section className="card flex flex-col items-center justify-center p-6 text-center">
            <p className="text-sm font-semibold text-ink">Belum Ada Periode Payroll</p>
            <p className="mt-1 text-xs text-muted">Mulai buat periode penggajian bulanan untuk menjalankan kalkulasi.</p>
            <Link href="/payroll" className="btn-primary btn-sm mt-4">
              Buka Proses Payroll <IconArrowRight size={14} />
            </Link>
          </section>
        )}

        <section className="card p-5">
          <div className="border-b border-line pb-3">
            <h2 className="text-[15px] font-semibold text-ink">Checklist Kesiapan Transfer &amp; Pajak</h2>
            <p className="text-xs text-muted">Pastikan data lengkap sebelum penguncian periode.</p>
          </div>
          <ul className="mt-3.5 space-y-2.5 text-xs">
            <li className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5">
              <span className="font-medium text-ink">Rekening Bank Karyawan Aktif</span>
              <span className={(pay?.missing_bank_count ?? 0) === 0 ? "badge-success" : "badge-warning"}>
                {(pay?.missing_bank_count ?? 0) === 0 ? "Lengkap" : `${pay?.missing_bank_count} kosong`}
              </span>
            </li>
            <li className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5">
              <span className="font-medium text-ink">Struktur Gaji Aktif</span>
              <span className={(pay?.missing_salary_count ?? 0) === 0 ? "badge-success" : "badge-warning"}>
                {(pay?.missing_salary_count ?? 0) === 0 ? "Lengkap" : `${pay?.missing_salary_count} kosong`}
              </span>
            </li>
            <li className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5">
              <span className="font-medium text-ink">Adjustment / Rapel Menunggu</span>
              <Link href="/payroll/components" className="font-mono font-semibold text-accent hover:underline">
                {pay?.pending_adjustments ?? 0} item →
              </Link>
            </li>
          </ul>
        </section>
      </div>

      {pay && pay.trend.length > 0 && <PayrollTrendCard trend={pay.trend} />}
      {data.employee && <PersonalCompactStrip emp={data.employee} />}
      <FocusedActionsGrid title="Operasional Finance" items={actions} />
    </div>
  );
}

/* ============================================================================
 * 5. MANAGER — Pusat Kendali Tim & Antrean Persetujuan
 * ==========================================================================*/
function ManagerView({
  data,
  pendingApprovalsCount,
}: {
  data: DashboardResponse;
  pendingApprovalsCount: number;
}) {
  const mgr = data.manager;
  const totalMgrPending = mgr
    ? mgr.pending_leaves + mgr.pending_corrections + mgr.pending_overtimes
    : pendingApprovalsCount;

  const actions: QuickActionItem[] = [
    {
      href: "/approvals",
      title: "Approval Inbox",
      desc: "Setujui atau tolak cuti, koreksi absensi, lembur SPL, & atur delegasi.",
      badge: totalMgrPending > 0 ? `${totalMgrPending} menunggu` : "Inbox",
      icon: <IconCheckCircle size={18} />,
    },
    {
      href: "/employees",
      title: "Tim Saya",
      desc: "Lihat daftar bawahan langsung, riwayat jabatan, & profil tim.",
      badge: mgr ? `${mgr.team_size} anggota` : "Tim",
      icon: <IconUsers size={18} />,
    },
    {
      href: "/leaves/calendar",
      title: "Kalender Cuti Tim",
      desc: "Pantau jadwal cuti dan hari libur agar operasional tim tetap seimbang.",
      badge: "Jadwal",
      icon: <IconCalendar size={18} />,
    },
    {
      href: "/reports",
      title: "Laporan Tim",
      desc: "Rekap kehadiran, keterlambatan, dan pemakaian cuti khusus tim Anda.",
      badge: "Laporan",
      icon: <IconActivity size={18} />,
    },
  ];

  return (
    <div className="space-y-6">
      {/* 4 KPI Tim Manager */}
      {mgr && (
        <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <StatCard
            label="Kehadiran Tim Hari Ini"
            value={`${mgr.present_today}/${mgr.team_size}`}
            hint={`Terlambat ${mgr.late_today} · Cuti/Izin ${mgr.on_leave_today}`}
            icon={<IconUsers size={17} />}
            tone="brand"
          />
          <StatCard
            label="Belum Check-In"
            value={mgr.not_checked_in}
            hint="Anggota tim belum tercatat masuk hari ini"
            icon={<IconClock size={17} />}
            tone={mgr.not_checked_in > 0 ? "warning" : "success"}
          />
          <StatCard
            label="Antrean Persetujuan Tim"
            value={totalMgrPending}
            hint={`Cuti ${mgr.pending_leaves} · Koreksi ${mgr.pending_corrections} · Lembur ${mgr.pending_overtimes}`}
            icon={<IconCheckCircle size={17} />}
            tone={totalMgrPending > 0 ? "warning" : "success"}
          />
          <StatCard
            label="Delegasi Approval"
            value={mgr.active_delegation ? "Aktif" : "Tidak Aktif"}
            hint="Pengalihan wewenang saat Anda cuti/dinas"
            icon={<IconBriefcase size={17} />}
            tone={mgr.active_delegation ? "success" : "neutral"}
          />
        </section>
      )}

      {/* Daftar Anggota Tim Hari Ini + Rincian Antrean Persetujuan */}
      {mgr && (
        <div className="grid gap-5 lg:grid-cols-[minmax(0,1.45fr)_minmax(0,1fr)]">
          <section className="card p-5">
            <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
              <div>
                <h2 className="text-[15px] font-semibold text-ink">Status Kehadiran Tim Hari Ini</h2>
                <p className="text-xs text-muted">Pantauan langsung anggota tim di bawah supervisi Anda.</p>
              </div>
              <Link href="/attendance/recap" className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline">
                Rekap Tim <IconArrowRight size={12} />
              </Link>
            </div>
            {mgr.team_members.length > 0 ? (
              <ul className="mt-3 divide-y divide-line">
                {mgr.team_members.map((tm) => {
                  const badge = TEAM_STATUS_BADGE[tm.today_status] ?? TEAM_STATUS_BADGE.NOT_CHECKED_IN;
                  return (
                    <li key={tm.employee_id} className="flex flex-wrap items-center justify-between gap-3 py-2.5">
                      <div className="flex min-w-0 items-center gap-3">
                        <Avatar name={tm.full_name} size="sm" />
                        <div className="min-w-0">
                          <Link
                            href={`/employees/${tm.employee_id}`}
                            className="truncate text-[13.5px] font-semibold text-ink hover:text-accent hover:underline"
                          >
                            {tm.full_name}
                          </Link>
                          <p className="truncate text-xs text-muted">{tm.position_title}</p>
                        </div>
                      </div>
                      <div className="flex shrink-0 items-center gap-2">
                        {tm.check_in_at && (
                          <span className="font-mono text-xs text-muted tabular-nums">
                            {formatTimeWIB(tm.check_in_at)}
                            {tm.work_mode ? ` · ${tm.work_mode}` : ""}
                          </span>
                        )}
                        <StatusBadge tone={badge.tone}>{badge.label}</StatusBadge>
                      </div>
                    </li>
                  );
                })}
              </ul>
            ) : (
              <p className="py-8 text-center text-xs text-muted">Belum ada anggota tim langsung yang terdaftar.</p>
            )}
          </section>

          <section className="card p-5">
            <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
              <div>
                <h2 className="text-[15px] font-semibold text-ink">Pengajuan Menunggu Anda</h2>
                <p className="text-xs text-muted">Tindak lanjuti agar proses cuti &amp; payroll tepat waktu.</p>
              </div>
              <Link href="/approvals" className="btn-primary btn-sm">
                Buka Inbox
              </Link>
            </div>
            <div className="mt-4 space-y-2.5 text-xs">
              <Link href="/approvals" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <span className="font-medium text-ink">Pengajuan Cuti &amp; Izin</span>
                <span className={mgr.pending_leaves > 0 ? "badge-warning" : "badge-neutral"}>
                  {mgr.pending_leaves} menunggu
                </span>
              </Link>
              <Link href="/approvals" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <span className="font-medium text-ink">Koreksi Absensi</span>
                <span className={mgr.pending_corrections > 0 ? "badge-warning" : "badge-neutral"}>
                  {mgr.pending_corrections} menunggu
                </span>
              </Link>
              <Link href="/approvals" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-3 transition hover:border-ink/25">
                <span className="font-medium text-ink">Pengajuan Lembur (SPL)</span>
                <span className={mgr.pending_overtimes > 0 ? "badge-warning" : "badge-neutral"}>
                  {mgr.pending_overtimes} menunggu
                </span>
              </Link>
            </div>
          </section>
        </div>
      )}

      {data.employee && <PersonalCompactStrip emp={data.employee} />}
      <FocusedActionsGrid title="Kelola Tim" items={actions} />
    </div>
  );
}

/* ============================================================================
 * 6. EMPLOYEE — Portal Mandiri Karyawan (Self-Service)
 * ==========================================================================*/
function EmployeeView({ data }: { data: DashboardResponse }) {
  const emp = data.employee;
  const [showPayslipAmount, setShowPayslipAmount] = useState(false);

  if (!emp) {
    return (
      <Alert tone="info" title="Profil Kepegawaian Belum Terhubung">
        Akun Anda belum terhubung dengan data karyawan. Hubungi tim HR untuk melengkapi profil kepegawaian Anda.
      </Alert>
    );
  }

  const attendanceCTA =
    emp.today_status === "NOT_CHECKED_IN"
      ? "Check-In Sekarang"
      : emp.today_status === "CHECKED_IN"
        ? "Lakukan Check-Out"
        : "Lihat Riwayat Absensi";

  return (
    <div className="space-y-6">
      {/* 3 Kartu Utama Karyawan: Absensi Hari Ini + Saldo Cuti + Slip Gaji Bermasking UU PDP */}
      <section className="grid gap-4 md:grid-cols-3">
        <div className="card flex flex-col justify-between p-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-muted">Absensi Hari Ini</span>
              <span
                className={
                  emp.today_status === "CHECKED_OUT" || emp.today_status === "CHECKED_IN"
                    ? "badge-success"
                    : emp.today_status === "NOT_CHECKED_IN"
                      ? "badge-warning"
                      : "badge-info"
                }
              >
                {TODAY_STATUS_LABEL[emp.today_status] ?? emp.today_status}
              </span>
            </div>
            <p className="mt-2 text-lg font-semibold text-ink">
              {emp.check_in_at
                ? `Masuk ${formatTimeWIB(emp.check_in_at)}${
                    emp.check_out_at ? ` · Pulang ${formatTimeWIB(emp.check_out_at)}` : ""
                  }`
                : emp.today_status === "LEAVE"
                  ? "Anda sedang tercatat Cuti / Izin"
                  : emp.today_status === "HOLIDAY"
                    ? "Hari libur nasional / perusahaan"
                    : "Belum tercatat kehadiran hari ini"}
            </p>
          </div>
          <Link href="/attendance" className="btn-primary btn-sm mt-4 w-full justify-center">
            <IconClock size={15} />
            {attendanceCTA}
          </Link>
        </div>

        <div className="card flex flex-col justify-between p-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-muted">Sisa Cuti Tahunan</span>
              <IconBriefcase size={16} className="text-muted" />
            </div>
            <p className="mt-2 font-mono text-2xl font-semibold tabular-nums text-ink">
              {emp.annual_leave_remaining} <span className="text-sm font-normal text-muted">hari</span>
            </p>
            <p className="mt-1 text-xs text-muted">
              {emp.active_requests > 0
                ? `${emp.active_requests} pengajuan Anda sedang diproses`
                : "Tidak ada pengajuan tertunda"}
            </p>
          </div>
          <div className="mt-4 flex gap-2">
            <Link href="/leaves" className="btn-secondary btn-sm flex-1 justify-center">
              Ajukan Cuti
            </Link>
            <Link href="/attendance/requests" className="btn-secondary btn-sm flex-1 justify-center">
              Koreksi / Lembur
            </Link>
          </div>
        </div>

        <div className="card flex flex-col justify-between p-5">
          <div>
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-muted">Slip Gaji Terakhir</span>
              {emp.latest_payslip && (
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
            {emp.latest_payslip ? (
              <>
                <p className="mt-2 font-mono text-2xl font-semibold tabular-nums text-emerald-700">
                  {showPayslipAmount ? formatIDR(emp.latest_payslip.net_take_home_pay) : "Rp ••••••••"}
                </p>
                <p className="mt-1 text-xs text-muted">
                  {emp.latest_payslip.period_name} · Bayar {formatDateID(emp.latest_payslip.payment_date)}
                </p>
              </>
            ) : (
              <>
                <p className="mt-2 text-lg font-semibold text-muted">Belum terbit</p>
                <p className="mt-1 text-xs text-muted">Slip gaji muncul setelah payroll periode dikunci</p>
              </>
            )}
          </div>
          <Link href="/payroll/payslips" className="btn-secondary btn-sm mt-4 w-full justify-center">
            <IconFileText size={15} />
            Lihat &amp; Unduh Slip Gaji
          </Link>
        </div>
      </section>

      {/* Workspace Karyawan: Ringkasan Bulan Ini & Pengajuan + Hari Libur & Layanan Mandiri */}
      <div className="grid gap-5 lg:grid-cols-2">
        <section className="card p-5">
          <div className="border-b border-line pb-3">
            <h2 className="text-[15px] font-semibold text-ink">Ringkasan Bulan Ini &amp; Status Pengajuan</h2>
            <p className="text-xs text-muted">Rekap kehadiran pribadi berjalan dan pengajuan yang menunggu persetujuan.</p>
          </div>
          <div className="mt-4 grid grid-cols-3 gap-3">
            <div className="rounded-xl border border-line bg-subtle/40 p-3 text-center">
              <p className="text-[11px] text-muted">Hari Hadir</p>
              <p className="mt-1 font-mono text-lg font-semibold text-ink tabular-nums">{emp.month_present_days}</p>
            </div>
            <div className="rounded-xl border border-line bg-subtle/40 p-3 text-center">
              <p className="text-[11px] text-muted">Terlambat</p>
              <p className="mt-1 font-mono text-lg font-semibold text-ink tabular-nums">{emp.month_late_days}</p>
            </div>
            <div className="rounded-xl border border-line bg-subtle/40 p-3 text-center">
              <p className="text-[11px] text-muted">Lembur (Jam)</p>
              <p className="mt-1 font-mono text-lg font-semibold text-ink tabular-nums">
                {emp.month_overtime_hours.toFixed(1)}
              </p>
            </div>
          </div>

          <div className="mt-4 space-y-2 text-xs">
            <Link href="/leaves" className="flex items-center justify-between rounded-xl border border-line bg-subtle/30 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Pengajuan Cuti Diproses</span>
              <span className={emp.pending_leaves > 0 ? "badge-info" : "badge-neutral"}>{emp.pending_leaves} pengajuan</span>
            </Link>
            <Link href="/attendance/requests" className="flex items-center justify-between rounded-xl border border-line bg-subtle/30 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Koreksi Absensi Diproses</span>
              <span className={emp.pending_corrections > 0 ? "badge-info" : "badge-neutral"}>{emp.pending_corrections} pengajuan</span>
            </Link>
            <Link href="/attendance/requests" className="flex items-center justify-between rounded-xl border border-line bg-subtle/30 px-3.5 py-2.5 transition hover:border-ink/25">
              <span className="font-medium text-ink">Pengajuan Lembur (SPL) Diproses</span>
              <span className={emp.pending_overtimes > 0 ? "badge-info" : "badge-neutral"}>{emp.pending_overtimes} pengajuan</span>
            </Link>
          </div>
        </section>

        <div className="space-y-5">
          <section className="card p-5">
            <div className="flex items-center justify-between gap-2 border-b border-line pb-3">
              <div>
                <h2 className="text-[15px] font-semibold text-ink">Hari Libur Terdekat</h2>
                <p className="text-xs text-muted">Kalender hari libur nasional dan cuti bersama mendatang.</p>
              </div>
              <IconCalendar size={16} className="text-muted" />
            </div>
            {emp.upcoming_holidays.length > 0 ? (
              <ul className="mt-3 divide-y divide-line">
                {emp.upcoming_holidays.map((h) => (
                  <li key={h.holiday_date + h.name} className="flex items-center justify-between gap-2 py-2.5 text-xs">
                    <div className="min-w-0">
                      <p className="truncate font-medium text-ink">{h.name}</p>
                      <p className="text-muted">{HOLIDAY_TYPE_LABEL[h.holiday_type] ?? h.holiday_type}</p>
                    </div>
                    <span className="shrink-0 font-mono font-medium text-ink">{formatDateID(h.holiday_date)}</span>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="py-6 text-center text-xs text-muted">Belum ada jadwal hari libur mendatang yang tercatat.</p>
            )}
          </section>

          <section className="card p-5">
            <h2 className="text-[15px] font-semibold text-ink">Layanan Mandiri &amp; Privasi (UU PDP)</h2>
            <p className="mt-0.5 text-xs text-muted">Kelola data pribadi, keamanan akun, dan hak akses subjek data Anda.</p>
            <div className="mt-3.5 grid gap-2.5 sm:grid-cols-2">
              <Link href="/employees" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 text-xs font-medium text-ink transition hover:border-ink/25">
                <span className="inline-flex items-center gap-2"><IconUser size={14} /> Data Kepegawaian Saya</span>
                <IconArrowRight size={13} className="text-muted" />
              </Link>
              <Link href="/profile" className="flex items-center justify-between rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 text-xs font-medium text-ink transition hover:border-ink/25">
                <span className="inline-flex items-center gap-2"><IconShield size={14} /> Unduh Data Pribadi (UU PDP)</span>
                <IconArrowRight size={13} className="text-muted" />
              </Link>
            </div>
          </section>
        </div>
      </div>
    </div>
  );
}

/* ============================================================================
 * 7. CUSTOM ROLE FALLBACK — Adaptif terhadap izin khusus yang diberikan Super Admin
 * ==========================================================================*/
function CustomRoleView({
  data,
  canApprovePayroll,
  canManageUsers,
  canReadAudit,
}: {
  data: DashboardResponse;
  canApprovePayroll: boolean;
  canManageUsers: boolean;
  canReadAudit: boolean;
}) {
  const actions: QuickActionItem[] = [];
  if (canManageUsers) {
    actions.push({
      href: "/admin/users",
      title: "Manajemen Pengguna",
      desc: "Kelola pengguna dan hak akses sistem.",
      icon: <IconKey size={18} />,
    });
  }
  if (canReadAudit) {
    actions.push({
      href: "/admin/audit-logs",
      title: "Audit Log",
      desc: "Telusuri riwayat aktivitas keamanan.",
      icon: <IconScroll size={18} />,
    });
  }
  if (data.hr) {
    actions.push({
      href: "/employees",
      title: "Direktori Karyawan",
      desc: "Lihat dan kelola data karyawan.",
      icon: <IconUsers size={18} />,
    });
  }
  if (data.payroll) {
    actions.push({
      href: "/payroll",
      title: "Proses Payroll",
      desc: "Pantau dan kelola penggajian.",
      icon: <IconWallet size={18} />,
    });
  }

  return (
    <div className="space-y-6">
      {data.payroll?.awaiting_approval && canApprovePayroll && (
        <Alert tone="warning" title={`Payroll ${data.payroll.awaiting_approval.name} Menunggu Persetujuan`}>
          <Link href={`/payroll/${data.payroll.awaiting_approval.id}`} className="font-semibold underline">
            Tinjau periode →
          </Link>
        </Alert>
      )}
      {data.admin && (
        <section className="grid gap-4 sm:grid-cols-3">
          <StatCard label="Pengguna Aktif" value={`${data.admin.active_users}/${data.admin.total_users}`} icon={<IconKey size={17} />} tone="brand" />
          <StatCard label="Adopsi 2FA" value={`${data.admin.totp_enabled_users} akun`} icon={<IconShield size={17} />} tone="success" />
          <StatCard label="Audit HIGH (24j)" value={data.admin.high_audit_24h} icon={<IconScroll size={17} />} tone="neutral" />
        </section>
      )}
      {data.hr && (
        <section className="grid gap-4 sm:grid-cols-3">
          <StatCard label="Karyawan Aktif" value={data.hr.active_headcount} icon={<IconUsers size={17} />} tone="brand" />
          <StatCard label="Kehadiran Hari Ini" value={`${data.hr.attendance_rate_pct}%`} icon={<IconClock size={17} />} tone="success" />
          <StatCard label="Anomali Pending" value={data.hr.pending_anomalies} icon={<IconAlertTriangle size={17} />} tone="warning" />
        </section>
      )}
      {data.payroll && data.payroll.trend.length > 0 && <PayrollTrendCard trend={data.payroll.trend} />}
      {data.employee && <PersonalCompactStrip emp={data.employee} />}
      <FocusedActionsGrid items={actions} />
    </div>
  );
}
