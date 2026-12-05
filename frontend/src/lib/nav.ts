import type { Scope } from "./api";

export interface NavItem {
  href: string;
  label: string;
  /** permission yang dibutuhkan; kosong = semua user login */
  permission?: string;
  group: string;
}

// Rute modul Fase 1+ ditambahkan di sini; menu otomatis tersaring sesuai permission pengguna.
export const NAV_ITEMS: NavItem[] = [
  { href: "/dashboard", label: "Dashboard", group: "Umum" },
  { href: "/profile", label: "Profil & Keamanan", group: "Umum" },
  { href: "/employees", label: "Karyawan", permission: "employee.read", group: "SDM" },
  { href: "/organization", label: "Organisasi", permission: "org.manage", group: "SDM" },
  { href: "/admin/users", label: "Pengguna", permission: "system.manage", group: "Administrasi" },
  { href: "/admin/roles", label: "Role & Permission", permission: "system.manage", group: "Administrasi" },
  { href: "/admin/audit-logs", label: "Audit Log", permission: "audit.read", group: "Administrasi" },
];

export function visibleNav(perms: { code: string; scope: Scope }[]): NavItem[] {
  const codes = new Set(perms.map((p) => p.code));
  return NAV_ITEMS.filter((n) => !n.permission || codes.has(n.permission));
}
