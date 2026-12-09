import Link from "next/link";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { Avatar } from "@/components/ui";
import { DashboardLivePanel } from "./dashboard-live-panel";
import {
  IconActivity,
  IconArrowRight,
  IconCheckCircle,
  IconClock,
  IconShield,
  IconUserPlus,
  IconUsers,
  IconWallet,
} from "@/components/icons";

const ROLE_SUBTITLE: Record<string, string> = {
  SUPER_ADMIN:
    "Pusat kendali akses, tata kelola pengguna, jejak audit keamanan UU PDP, dan status operasional sistem.",
  DIRECTOR:
    "Ringkasan eksekutif pertumbuhan SDM, tren biaya penggajian, tingkat turnover, serta persetujuan akhir payroll.",
  HR:
    "Pantau kehadiran harian, kontrak PKWT mendekati berakhir, anomali geofence, dan antrean finalisasi cuti.",
  FINANCE:
    "Kelola siklus penggajian bulanan, kalkulasi PPh 21 TER & BPJS, kesiapan transfer bank, dan adjustment rapel.",
  MANAGER:
    "Pantau kehadiran anggota tim Anda hari ini, proses pengajuan cuti/lembur/koreksi, serta atur delegasi approval.",
  EMPLOYEE:
    "Lakukan check-in/out harian, cek sisa cuti tahunan, pantau status pengajuan, dan unduh slip gaji resmi Anda.",
};

export default async function DashboardPage() {
  const me = await requireMe();
  const roleCode = me.role.code;
  const pendingCount = me.pending_approvals_count ?? 0;
  const canApprovePayroll = scopeOf(me, "payroll.approve") === "ALL";
  const canManageUsers = scopeOf(me, "system.manage") === "ALL";
  const canReadAudit = can(me, "audit.read");

  const todayFormatted = new Intl.DateTimeFormat("id-ID", {
    weekday: "long",
    day: "numeric",
    month: "long",
    year: "numeric",
    timeZone: "Asia/Jakarta",
  }).format(new Date());

  return (
    <div className="enter-up space-y-6">
      {/* Role-Aware Welcome Header */}
      <section className="card p-6 sm:p-7">
        <div className="flex flex-wrap items-center justify-between gap-5">
          <div className="flex min-w-0 items-center gap-4">
            <Avatar name={me.full_name || me.email} size="xl" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="badge-brand">{me.role.name}</span>
                <span className="text-xs text-muted">{todayFormatted}</span>
                {me.requires_2fa && !me.totp_enabled && (
                  <span className="badge-warning">2FA disarankan aktif</span>
                )}
              </div>
              <h1 className="mt-1.5 text-2xl font-semibold leading-tight tracking-[-0.02em] text-ink sm:text-[26px]">
                Halo, {me.full_name || me.email}
              </h1>
              <p className="mt-1 max-w-2xl text-[13.5px] leading-relaxed text-muted">
                {ROLE_SUBTITLE[roleCode] ??
                  "Ringkasan operasional dan tindakan utama disesuaikan otomatis dengan peran serta izin Anda."}
              </p>
            </div>
          </div>

          {/* Primary Role-Specific Header Actions */}
          <div className="flex flex-wrap items-center gap-2">
            {roleCode === "SUPER_ADMIN" && (
              <>
                <Link href="/admin/users" className="btn-primary btn-sm">
                  <IconUsers size={15} /> Kelola Pengguna
                </Link>
                <Link href="/admin/system" className="btn-secondary btn-sm">
                  <IconActivity size={15} /> Status Sistem
                </Link>
              </>
            )}

            {roleCode === "DIRECTOR" && (
              <>
                <Link href="/reports" className="btn-primary btn-sm">
                  <IconActivity size={15} /> Laporan Strategis
                </Link>
                <Link href="/payroll" className="btn-secondary btn-sm">
                  <IconWallet size={15} /> Proses Payroll
                </Link>
              </>
            )}

            {roleCode === "HR" && (
              <>
                {pendingCount > 0 && (
                  <Link href="/approvals" className="btn-accent btn-sm">
                    <IconCheckCircle size={15} /> {pendingCount} Menunggu Approval
                  </Link>
                )}
                <Link href="/employees/new" className="btn-primary btn-sm">
                  <IconUserPlus size={15} /> Tambah Karyawan
                </Link>
                <Link href="/attendance/recap" className="btn-secondary btn-sm">
                  <IconClock size={15} /> Rekap Absensi
                </Link>
              </>
            )}

            {roleCode === "FINANCE" && (
              <>
                <Link href="/payroll" className="btn-primary btn-sm">
                  <IconWallet size={15} /> Proses Payroll
                </Link>
                <Link href="/payroll/components" className="btn-secondary btn-sm">
                  Komponen &amp; Gaji
                </Link>
              </>
            )}

            {roleCode === "MANAGER" && (
              <>
                <Link href="/approvals" className={pendingCount > 0 ? "btn-accent btn-sm" : "btn-primary btn-sm"}>
                  <IconCheckCircle size={15} />
                  {pendingCount > 0 ? `${pendingCount} Approval Tim` : "Approval Inbox"}
                  <IconArrowRight size={14} />
                </Link>
                <Link href="/employees" className="btn-secondary btn-sm">
                  <IconUsers size={15} /> Tim Saya
                </Link>
              </>
            )}

            {roleCode === "EMPLOYEE" && (
              <>
                <Link href="/attendance" className="btn-primary btn-sm">
                  <IconClock size={15} /> Absensi Hari Ini
                </Link>
                <Link href="/payroll/payslips" className="btn-secondary btn-sm">
                  <IconWallet size={15} /> Slip Gaji
                </Link>
              </>
            )}

            {!ROLE_SUBTITLE[roleCode] && (
              <Link href="/profile" className="btn-secondary btn-sm">
                Profil &amp; Keamanan
              </Link>
            )}

            {!me.totp_enabled && (
              <Link href="/setup-2fa" className="btn-secondary btn-sm">
                <IconShield size={15} /> Aktifkan 2FA
              </Link>
            )}
          </div>
        </div>
      </section>

      {/* Role-Specific Live Workspace */}
      <DashboardLivePanel
        roleCode={roleCode}
        pendingApprovalsCount={pendingCount}
        canApprovePayroll={canApprovePayroll}
        canManageUsers={canManageUsers}
        canReadAudit={canReadAudit}
      />
    </div>
  );
}
