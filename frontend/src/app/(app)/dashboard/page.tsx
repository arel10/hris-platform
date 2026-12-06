import Link from "next/link";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";
import { Avatar } from "@/components/ui";
import { DashboardLivePanel } from "./dashboard-live-panel";
import {
  IconActivity,
  IconArrowRight,
  IconBriefcase,
  IconBuilding,
  IconCalendar,
  IconCheckCircle,
  IconClock,
  IconFileText,
  IconKey,
  IconShield,
  IconSliders,
  IconUser,
  IconUsers,
  IconWallet,
} from "@/components/icons";

const MODULE_INFO: Record<string, { label: string; icon: typeof IconUsers }> = {
  employee: { label: "Karyawan", icon: IconUsers },
  attendance: { label: "Kehadiran & Lembur", icon: IconCheckCircle },
  overtime: { label: "Lembur (SPL)", icon: IconClock },
  leave: { label: "Cuti & Izin", icon: IconBriefcase },
  approval: { label: "Approval & Delegasi", icon: IconCheckCircle },
  payroll: { label: "Penggajian", icon: IconWallet },
  report: { label: "Laporan", icon: IconActivity },
  org: { label: "Organisasi", icon: IconBuilding },
  system: { label: "Sistem & Akses", icon: IconShield },
  audit: { label: "Audit Log", icon: IconActivity },
};

export default async function DashboardPage() {
  const me = await requireMe();
  const byModule = new Map<string, number>();
  me.permissions.forEach((p) => {
    const mod = p.code.split(".")[0];
    byModule.set(mod, (byModule.get(mod) ?? 0) + 1);
  });

  const empScope = scopeOf(me, "employee.read");
  const isSelfEmp = empScope === "SELF";

  const pendingCount = me.pending_approvals_count ?? 0;

  const quickLinks = [
    {
      href: "/payroll",
      title: "Proses Payroll",
      desc: "Kelola periode gaji bulanan, kalkulasi batch BPJS/PPh 21, verifikasi Finance, approval Director, dan transfer bank.",
      tag: "Payroll",
      icon: IconWallet,
      show: scopeOf(me, "payroll.read") === "ALL",
    },
    {
      href: "/payroll/components",
      title: "Komponen & Struktur Gaji",
      desc: "Kelola master komponen pendapatan/BPJS, struktur gaji efektif tiap karyawan, dan adjustment / rapel.",
      tag: "Payroll",
      icon: IconSliders,
      show: can(me, "payroll.config") || can(me, "payroll.manage") || can(me, "payroll.read"),
    },
    {
      href: "/payroll/payslips",
      title: scopeOf(me, "payslip.read") === "ALL" ? "Daftar Slip Gaji" : "Slip Gaji Saya",
      desc: "Lihat rincian pendapatan & potongan serta unduh PDF slip gaji resmi ber-verifikasi SHA-256.",
      tag: "Payroll",
      icon: IconFileText,
      show: can(me, "payslip.read"),
    },
    {
      href: "/reports",
      title: "Laporan Strategis",
      desc: "Analisis headcount, komposisi Tetap/PKWT, kontrak berakhir, tren biaya payroll, dan rekap BPJS/PPh 21.",
      tag: "Laporan",
      icon: IconActivity,
      show: can(me, "report.hr") || scopeOf(me, "report.payroll") === "ALL",
    },
    {
      href: "/approvals",
      title: pendingCount > 0 ? `Approval Inbox (${pendingCount} menunggu)` : "Approval Inbox",
      desc: "Setujui atau tolak pengajuan cuti, koreksi absensi, lembur (SPL), serta kelola delegasi approval.",
      tag: pendingCount > 0 ? `${pendingCount} Tertunda` : "Approval",
      icon: IconCheckCircle,
      show: Boolean(me.has_approval_inbox) || can(me, "approval.inbox") || can(me, "approval.delegate"),
    },
    {
      href: "/leaves",
      title: "Cuti & Izin",
      desc: "Lihat saldo cuti tahunan, buku besar mutasi, ajukan cuti/izin, dan pantau status persetujuan.",
      tag: "Cuti",
      icon: IconBriefcase,
      show: can(me, "leave.read") || can(me, "leave.create"),
    },
    {
      href: "/leaves/calendar",
      title: "Kalender Cuti",
      desc: "Pantau jadwal cuti, sakit, izin tim, dan hari libur nasional dalam tampilan bulanan.",
      tag: "Cuti",
      icon: IconCalendar,
      show: can(me, "leave.calendar"),
    },
    {
      href: "/leaves/reports",
      title: "Rekap & Saldo Cuti",
      desc: "Laporan pemakaian cuti, sisa saldo, potongan cuti bersama, serta ekspor Excel & PDF.",
      tag: "Cuti",
      icon: IconActivity,
      show: can(me, "report.hr") || can(me, "leave.manage"),
    },
    {
      href: "/attendance",
      title: "Absensi Harian",
      desc: "Check-in & check-out GPS dengan validasi geofence kantor serta pantau riwayat kehadiran.",
      tag: "Kehadiran",
      icon: IconClock,
      show: can(me, "attendance.checkin") || can(me, "attendance.read"),
    },
    {
      href: "/attendance/recap",
      title: "Rekap & Export Absensi",
      desc: "Rekap periode cut-off tanggal 21–20, anomali geofence, dan total jam pengali lembur PP 35/2021.",
      tag: "Kehadiran",
      icon: IconActivity,
      show: can(me, "attendance.recap"),
    },
    {
      href: "/employees",
      title: isSelfEmp ? "Data Kepegawaian Saya" : empScope === "DIRECT_REPORTS" ? "Tim Saya" : "Direktori Karyawan",
      desc: isSelfEmp
        ? "Lihat profil, riwayat pekerjaan, rekening, dan dokumen pribadi Anda."
        : "Cari, kelola profil, riwayat jabatan, dokumen privat, dan ekspor data karyawan.",
      tag: isSelfEmp ? "Mandiri" : "SDM",
      icon: isSelfEmp ? IconUser : IconUsers,
      show: can(me, "employee.read"),
    },
    {
      href: "/organization",
      title: "Struktur Organisasi",
      desc: "Atur departemen, jabatan, lokasi kantor, koordinat GPS, dan radius geofence.",
      tag: "SDM",
      icon: IconBuilding,
      show: can(me, "org.read") || can(me, "org.manage"),
    },
    {
      href: "/employees/import",
      title: "Import Excel Massal",
      desc: "Validasi baris per baris (dry-run) dan aktivasi akun karyawan otomatis.",
      tag: "SDM",
      icon: IconFileText,
      show: scopeOf(me, "employee.import") === "ALL",
    },
    {
      href: "/admin/users",
      title: "Manajemen Pengguna",
      desc: "Kelola akun login, kirim ulang aktivasi, status akun, dan reset 2FA.",
      tag: "Admin",
      icon: IconKey,
      show: can(me, "system.manage"),
    },
    {
      href: "/admin/roles",
      title: "Role & Akses",
      desc: "Atur izin granular dan cakupan data tiap peran secara fleksibel.",
      tag: "Admin",
      icon: IconShield,
      show: can(me, "system.manage"),
    },
    {
      href: "/admin/audit-logs",
      title: "Audit Log",
      desc: "Telusuri jejak aktivitas sensitif append-only sesuai kepatuhan UU PDP.",
      tag: "Keamanan",
      icon: IconActivity,
      show: can(me, "audit.read"),
    },
  ].filter((q) => q.show);

  return (
    <div className="enter-up space-y-7">
      {/* Clean Executive Welcome Header */}
      <section className="card p-6 sm:p-7">
        <div className="flex flex-wrap items-center justify-between gap-6">
          <div className="flex min-w-0 items-center gap-4">
            <Avatar name={me.full_name || me.email} size="xl" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <span className="badge-brand">{me.role.name}</span>
                <span className={me.totp_enabled ? "badge-success" : "badge-warning"}>
                  <span
                    className={`h-1.5 w-1.5 rounded-full ${me.totp_enabled ? "bg-emerald-500" : "bg-amber-500"}`}
                  />
                  {me.totp_enabled ? "2FA aktif" : "2FA belum aktif"}
                </span>
              </div>
              <h1 className="mt-2 text-2xl font-semibold leading-tight tracking-[-0.02em] text-ink sm:text-[26px]">
                Halo, {me.full_name || me.email}
              </h1>
              <p className="mt-1 max-w-xl text-[13.5px] leading-relaxed text-muted">
                Menu dan cakupan data Anda menyesuaikan izin peran aktif. Seluruh aktivitas sensitif tercatat otomatis di Audit Log.
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            {pendingCount > 0 && (
              <Link href="/approvals" className="btn-accent btn-sm">
                <IconCheckCircle size={15} />
                {pendingCount} Menunggu Approval
                <IconArrowRight size={14} />
              </Link>
            )}
            {can(me, "employee.read") && (
              <Link href="/employees" className="btn-primary btn-sm">
                {isSelfEmp ? <IconUser size={15} /> : <IconUsers size={15} />}
                {isSelfEmp ? "Data saya" : empScope === "DIRECT_REPORTS" ? "Tim saya" : "Direktori karyawan"}
                <IconArrowRight size={14} />
              </Link>
            )}
            <Link href="/profile" className="btn-secondary btn-sm">
              Profil &amp; keamanan
            </Link>
            {!me.totp_enabled && (
              <Link href="/setup-2fa" className="btn-accent btn-sm">
                <IconShield size={15} />
                Aktifkan 2FA
              </Link>
            )}
          </div>
        </div>
      </section>

      {/* Live Role-Based KPI & Tren */}
      <DashboardLivePanel canApprovePayroll={scopeOf(me, "payroll.approve") === "ALL"} />

      {/* Quick links */}
      {quickLinks.length > 0 && (
        <section className="space-y-3.5">
          <div>
            <h2 className="text-base font-semibold tracking-tight text-ink">Akses cepat</h2>
            <p className="text-[13px] text-muted">Modul yang tersedia sesuai peran dan hak akses Anda.</p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
            {quickLinks.map((q) => {
              const Icon = q.icon;
              return (
                <Link key={q.href} href={q.href} className="card-hover group flex flex-col p-5">
                  <div className="flex items-start justify-between gap-3">
                    <span className="grid h-10 w-10 place-items-center rounded-xl border border-line bg-subtle text-ink transition-colors group-hover:border-emerald-200 group-hover:bg-emerald-50 group-hover:text-accent">
                      <Icon size={19} />
                    </span>
                    <span className="badge-neutral">{q.tag}</span>
                  </div>
                  <h3 className="mt-4 text-[15px] font-semibold text-ink">{q.title}</h3>
                  <p className="mt-1 flex-1 text-[13px] leading-relaxed text-muted">{q.desc}</p>
                  <span className="mt-4 inline-flex items-center gap-1.5 text-xs font-semibold text-accent">
                    Buka halaman
                    <IconArrowRight size={14} className="transition-transform duration-150 group-hover:translate-x-0.5" />
                  </span>
                </Link>
              );
            })}
          </div>
        </section>
      )}

      {/* Module coverage */}
      <section className="card p-5 sm:p-6">
        <div className="flex flex-wrap items-end justify-between gap-3 border-b border-line pb-4">
          <div>
            <h2 className="text-[15px] font-semibold text-ink">Cakupan modul yang diizinkan</h2>
            <p className="mt-0.5 text-[13px] text-muted">Ringkasan izin aktif per modul pada sesi ini.</p>
          </div>
          <span className="badge-info">{byModule.size} modul</span>
        </div>
        <div className="mt-4 grid gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
          {[...byModule].map(([mod, count]) => {
            const info = MODULE_INFO[mod] ?? { label: mod, icon: IconActivity };
            const Icon = info.icon;
            return (
              <div
                key={mod}
                className="flex items-center justify-between gap-3 rounded-xl border border-line bg-subtle/40 px-4 py-3"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span className="grid h-8 w-8 shrink-0 place-items-center rounded-lg border border-line bg-surface text-ink">
                    <Icon size={15} />
                  </span>
                  <span className="truncate text-[13px] font-medium text-ink">{info.label}</span>
                </div>
                <span className="shrink-0 text-xs text-muted">
                  <span className="font-semibold text-ink tabular-nums">{count}</span> izin
                </span>
              </div>
            );
          })}
        </div>
      </section>
    </div>
  );
}
