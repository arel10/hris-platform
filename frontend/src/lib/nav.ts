import type { Scope } from "./api";
import type { IconName } from "@/components/icons";

export interface NavItem {
  href: string;
  label: string;
  /** permission yang dibutuhkan; kosong = semua user login */
  permission?: string;
  group: string;
  icon: IconName;
}

// Rute modul Fase 1+ ditambahkan di sini; menu otomatis tersaring sesuai permission & scope pengguna.
export const NAV_ITEMS: NavItem[] = [
  { href: "/dashboard", label: "Beranda", group: "Utama", icon: "dashboard" },
  { href: "/employees", label: "Karyawan", permission: "employee.read", group: "Manajemen SDM", icon: "users" },
  { href: "/organization", label: "Organisasi", permission: "org.manage", group: "Manajemen SDM", icon: "building" },
  { href: "/admin/users", label: "Pengguna", permission: "system.manage", group: "Administrasi", icon: "key" },
  { href: "/admin/roles", label: "Role & Akses", permission: "system.manage", group: "Administrasi", icon: "shield" },
  { href: "/admin/audit-logs", label: "Audit Log", permission: "audit.read", group: "Administrasi", icon: "scroll" },
];

export function visibleNav(perms: { code: string; scope: Scope }[]): NavItem[] {
  const byCode = new Map(perms.map((p) => [p.code, p.scope]));
  return NAV_ITEMS.filter((n) => !n.permission || byCode.has(n.permission)).map((item) => {
    if (item.href === "/employees") {
      const scope = byCode.get("employee.read");
      if (scope === "SELF") {
        return { ...item, label: "Data Saya", group: "Utama", icon: "user" };
      }
      if (scope === "DIRECT_REPORTS") {
        return { ...item, label: "Tim Saya" };
      }
    }
    return item;
  });
}
