import type { Scope } from "./api";
import type { IconName } from "@/components/icons";

export interface NavItem {
  href: string;
  label: string;
  /** permission yang dibutuhkan; kosong = semua user login */
  permission?: string;
  /** cukup memiliki salah satu permission di daftar ini */
  anyPermissions?: string[];
  /** daftar permission dengan syarat scope spesifik (memenuhi salah satu cukup) */
  anyPermissionScopes?: Array<{ code: string; requireAll?: boolean }>;
  /** bila true, permission wajib memiliki scope ALL */
  requireAllScope?: boolean;
  group: string;
  icon: IconName;
  badge?: number;
}

// Rute modul Fase 1+ ditambahkan di sini; menu otomatis tersaring sesuai permission & scope pengguna.
export const NAV_ITEMS: NavItem[] = [
  { href: "/dashboard", label: "Beranda", group: "Utama", icon: "dashboard" },
  { href: "/employees", label: "Karyawan", permission: "employee.read", group: "Manajemen SDM", icon: "users" },
  { href: "/organization", label: "Organisasi", permission: "org.read", group: "Manajemen SDM", icon: "building" },
  {
    href: "/attendance",
    label: "Absensi",
    anyPermissions: ["attendance.checkin", "attendance.read"],
    group: "Kehadiran",
    icon: "clock",
  },
  {
    href: "/attendance/requests",
    label: "Koreksi & Lembur",
    anyPermissions: ["attendance.correction.read", "overtime.read"],
    group: "Kehadiran",
    icon: "fileText",
  },
  {
    href: "/attendance/recap",
    label: "Rekap Absensi",
    permission: "attendance.recap",
    group: "Kehadiran",
    icon: "activity",
  },
  {
    href: "/attendance/settings",
    label: "Jadwal & Libur",
    permission: "attendance.manage",
    group: "Kehadiran",
    icon: "calendar",
  },
  {
    href: "/leaves",
    label: "Cuti & Izin",
    anyPermissions: ["leave.read", "leave.create"],
    group: "Cuti & Approval",
    icon: "briefcase",
  },
  {
    href: "/leaves/calendar",
    label: "Kalender Cuti",
    permission: "leave.calendar",
    group: "Cuti & Approval",
    icon: "calendar",
  },
  {
    href: "/approvals",
    label: "Approval Inbox",
    anyPermissions: [
      "approval.inbox",
      "leave.approve.manager",
      "leave.approve.hr",
      "attendance.correction.approve",
      "overtime.approve",
      "approval.delegate",
    ],
    group: "Cuti & Approval",
    icon: "checkCircle",
  },
  {
    href: "/leaves/reports",
    label: "Rekap Cuti",
    anyPermissions: ["leave.manage", "report.hr"],
    group: "Cuti & Approval",
    icon: "activity",
  },
  {
    href: "/leaves/settings",
    label: "Jenis Cuti",
    permission: "leave.config",
    group: "Cuti & Approval",
    icon: "sliders",
  },
  {
    href: "/payroll",
    label: "Proses Payroll",
    permission: "payroll.read",
    requireAllScope: true,
    group: "Penggajian",
    icon: "wallet",
  },
  {
    href: "/payroll/payslips",
    label: "Slip Gaji",
    permission: "payslip.read",
    group: "Penggajian",
    icon: "fileText",
  },
  {
    href: "/payroll/components",
    label: "Komponen & Gaji",
    anyPermissions: ["payroll.config", "payroll.manage", "payroll.read"],
    group: "Penggajian",
    icon: "sliders",
  },
  {
    href: "/reports",
    label: "Laporan Strategis",
    anyPermissionScopes: [{ code: "report.hr" }, { code: "report.payroll", requireAll: true }],
    group: "Laporan",
    icon: "activity",
  },
  { href: "/admin/users", label: "Pengguna", permission: "system.manage", group: "Administrasi", icon: "key" },
  { href: "/admin/roles", label: "Role & Akses", permission: "system.manage", group: "Administrasi", icon: "shield" },
  { href: "/admin/audit-logs", label: "Audit Log", permission: "audit.read", group: "Administrasi", icon: "scroll" },
  { href: "/admin/system", label: "Status Sistem", permission: "system.manage", group: "Administrasi", icon: "activity" },
];

export function visibleNav(
  perms: { code: string; scope: Scope }[],
  opts?: { hasApprovalInbox?: boolean; pendingApprovalsCount?: number },
): NavItem[] {
  const byCode = new Map(perms.map((p) => [p.code, p.scope]));
  return NAV_ITEMS.filter((n) => {
    if (n.href === "/approvals" && opts?.hasApprovalInbox) {
      return true;
    }
    if (n.anyPermissionScopes && n.anyPermissionScopes.length > 0) {
      return n.anyPermissionScopes.some((rule) =>
        rule.requireAll ? byCode.get(rule.code) === "ALL" : byCode.has(rule.code),
      );
    }
    if (n.anyPermissions && n.anyPermissions.length > 0) {
      return n.anyPermissions.some((code) => byCode.has(code));
    }
    if (!n.permission) return true;
    if (n.requireAllScope) return byCode.get(n.permission) === "ALL";
    return byCode.has(n.permission);
  }).map((item) => {
    if (item.href === "/approvals" && opts?.pendingApprovalsCount && opts.pendingApprovalsCount > 0) {
      return { ...item, badge: opts.pendingApprovalsCount };
    }
    if (item.href === "/employees") {
      const scope = byCode.get("employee.read");
      if (scope === "SELF") {
        return { ...item, label: "Data Saya", group: "Utama", icon: "user" };
      }
      if (scope === "DIRECT_REPORTS") {
        return { ...item, label: "Tim Saya" };
      }
    }
    if (item.href === "/payroll/payslips" && byCode.get("payslip.read") === "SELF") {
      return { ...item, label: "Slip Gaji Saya" };
    }
    if (item.href === "/reports" && byCode.get("report.hr") === "DIRECT_REPORTS" && byCode.get("report.payroll") !== "ALL") {
      return { ...item, label: "Laporan Tim" };
    }
    return item;
  });
}
