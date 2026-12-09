"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { logout } from "@/lib/api";
import type { IconName } from "./icons";
import {
  IconCheckCircle,
  IconChevronDown,
  IconChevronLeft,
  IconChevronRight,
  IconGrid,
  IconLogOut,
  IconMenu,
  IconShield,
  IconUser,
  IconX,
  NavIcon,
} from "./icons";
import { Avatar } from "./ui";
import { BrandMark } from "./auth-shell";

export interface ShellUser {
  id: string;
  name: string;
  email: string;
  role: string;
  roleCode: string;
  totpEnabled: boolean;
  requires2fa: boolean;
}

export interface ShellNavItem {
  href: string;
  label: string;
  icon: IconName;
  badge?: number;
}

export interface ShellNavGroup {
  label: string;
  items: ShellNavItem[];
}

const CRUMB_LABELS: Record<string, string> = {
  dashboard: "Beranda",
  attendance: "Absensi",
  requests: "Koreksi & Lembur",
  recap: "Rekap Absensi",
  settings: "Pengaturan",
  leaves: "Cuti & Izin",
  calendar: "Kalender Cuti",
  reports: "Rekap Cuti",
  approvals: "Approval Inbox",
  payroll: "Penggajian",
  payslips: "Slip Gaji",
  components: "Komponen & Gaji",
  employees: "Karyawan",
  new: "Tambah Karyawan",
  import: "Import Excel",
  profile: "Profil & Keamanan",
  organization: "Organisasi",
  admin: "Administrasi",
  users: "Pengguna",
  roles: "Role & Akses",
  "audit-logs": "Audit Log",
  system: "Status Sistem",
};

const PATH_CRUMB_LABELS: Record<string, string> = {
  "/attendance/settings": "Jadwal & Libur",
  "/leaves/settings": "Jenis Cuti",
  "/reports": "Laporan Strategis",
};

const NON_ROUTABLE_CRUMBS = new Set(["/admin"]);

function useCrumbs(employeesLabel: string, allowedHrefs: Set<string>) {
  const pathname = usePathname();
  const parts = pathname.split("/").filter(Boolean);
  const crumbs: { label: string; href: string; linkable: boolean }[] = [];
  let href = "";
  parts.forEach((part, idx) => {
    href += `/${part}`;
    const isId = /^[0-9a-f-]{16,}$/i.test(part);
    const prevPart = idx > 0 ? parts[idx - 1] : "";
    const label = isId
      ? prevPart === "payroll"
        ? "Detail Periode Payroll"
        : "Detail Karyawan"
      : PATH_CRUMB_LABELS[href]
        ? PATH_CRUMB_LABELS[href]
        : part === "employees"
          ? employeesLabel
          : CRUMB_LABELS[part] ?? part;
    const isPayrollRootBlocked = href === "/payroll" && !allowedHrefs.has("/payroll");
    crumbs.push({ label, href, linkable: !NON_ROUTABLE_CRUMBS.has(href) && !isPayrollRootBlocked });
  });
  if (crumbs.length === 0) crumbs.push({ label: "Beranda", href: "/dashboard", linkable: true });
  return crumbs;
}

export function AppShell({
  user,
  navGroups,
  children,
}: {
  user: ShellUser;
  navGroups: ShellNavGroup[];
  children: React.ReactNode;
}) {
  const pathname = usePathname();
  const allHrefs = navGroups.flatMap((g) => g.items.map((i) => i.href));
  const allowedHrefSet = new Set(allHrefs);
  const empNav = navGroups.flatMap((g) => g.items).find((i) => i.href === "/employees");
  const crumbs = useCrumbs(empNav?.label ?? "Karyawan", allowedHrefSet);
  const [collapsed, setCollapsed] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [accountOpen, setAccountOpen] = useState(false);
  const accountRef = useRef<HTMLDivElement>(null);
  const mobileAsideRef = useRef<HTMLElement>(null);
  const mobileCloseRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    try {
      setCollapsed(window.localStorage.getItem("ranah.sidebar.collapsed") === "1");
    } catch {
      /* ignore */
    }
  }, []);

  useEffect(() => {
    setMobileOpen(false);
    setAccountOpen(false);
  }, [pathname]);

  useEffect(() => {
    if (!mobileOpen) return;
    const prev = document.body.style.overflow;
    const prevActive = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    document.body.style.overflow = "hidden";
    mobileCloseRef.current?.focus();

    const onTrap = (e: KeyboardEvent) => {
      if (e.key !== "Tab" || !mobileAsideRef.current) return;
      const nodes = mobileAsideRef.current.querySelectorAll<HTMLElement>(
        'a[href], button:not([disabled]), [tabindex]:not([tabindex="-1"])',
      );
      if (nodes.length === 0) return;
      const first = nodes[0];
      const last = nodes[nodes.length - 1];
      if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      }
    };
    window.addEventListener("keydown", onTrap);
    return () => {
      window.removeEventListener("keydown", onTrap);
      document.body.style.overflow = prev;
      if (prevActive && document.contains(prevActive)) {
        prevActive.focus();
      }
    };
  }, [mobileOpen]);

  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (accountRef.current && !accountRef.current.contains(e.target as Node)) setAccountOpen(false);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setAccountOpen(false);
        setMobileOpen(false);
      }
    };
    document.addEventListener("mousedown", onDown);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onDown);
      document.removeEventListener("keydown", onKey);
    };
  }, []);

  function toggleCollapsed() {
    setCollapsed((v) => {
      const next = !v;
      try {
        window.localStorage.setItem("ranah.sidebar.collapsed", next ? "1" : "0");
      } catch {
        /* ignore */
      }
      return next;
    });
  }

  const isActive = (href: string) => {
    if (pathname === href) return true;
    if (!pathname.startsWith(href + "/")) return false;
    return !allHrefs.some((other) => other !== href && other.startsWith(href + "/") && (pathname === other || pathname.startsWith(other + "/")));
  };

  const flatItems = navGroups.flatMap((g) => g.items);
  // Tampilkan 4 shortcut utama + tombol Menu (total 5 tab proporsional di mobile bottom nav).
  const preferredMobileHrefs = ["/dashboard", "/attendance", "/leaves", "/approvals", "/payroll", "/payroll/payslips"];
  const pickedMobile: ShellNavItem[] = [];
  for (const h of preferredMobileHrefs) {
    const found = flatItems.find((i) => i.href === h);
    if (found && pickedMobile.length < 4) pickedMobile.push(found);
  }
  for (const item of flatItems) {
    if (pickedMobile.length >= 4) break;
    if (item.href !== "/profile" && !pickedMobile.some((p) => p.href === item.href)) {
      pickedMobile.push(item);
    }
  }
  const bottomItems: ShellNavItem[] = pickedMobile;

  return (
    <div className="min-h-screen bg-canvas lg:flex">
      {/* ------------------------------- sidebar ------------------------------- */}
      <aside
        className={`sticky top-0 z-40 hidden h-screen shrink-0 flex-col border-r border-line bg-surface transition-[width] duration-200 lg:flex ${collapsed ? "w-[78px]" : "w-[260px]"
          }`}
      >
        <div className={`flex h-16 shrink-0 items-center border-b border-line ${collapsed ? "justify-center px-2" : "px-5"}`}>
          <Link href="/dashboard" className="flex min-w-0 items-center gap-3" title="Ranah">
            <BrandMark />
            {!collapsed && (
              <div className="min-w-0">
                <p className="truncate text-[16px] font-semibold leading-tight tracking-[-0.02em] text-ink">Ranah</p>
                <p className="truncate text-[11px] font-medium text-muted">Manajemen SDM</p>
              </div>
            )}
          </Link>
        </div>

        <nav className="flex-1 space-y-6 overflow-y-auto px-3 py-5" aria-label="Navigasi utama">
          {navGroups.map((group) => (
            <div key={group.label}>
              {!collapsed && (
                <p className="mb-2 px-3 text-[10.5px] font-semibold uppercase tracking-[0.08em] text-faint">
                  {group.label}
                </p>
              )}
              {collapsed && <div className="mx-2 mb-2.5 h-px bg-line" />}
              <ul className="space-y-1">
                {group.items.map((item) => {
                  const active = isActive(item.href);
                  return (
                    <li key={item.href}>
                      <Link
                        href={item.href}
                        title={collapsed ? item.label : undefined}
                        aria-current={active ? "page" : undefined}
                        className={`group flex items-center rounded-xl text-[13.5px] font-medium transition-all duration-150 ${collapsed ? "justify-center px-2 py-2.5" : "gap-3 px-3 py-2.5"
                          } ${active
                            ? "bg-ink text-white shadow-xs"
                            : "text-muted hover:bg-subtle hover:text-ink"
                          }`}
                      >
                        <NavIcon
                          name={item.icon}
                          size={18}
                          className={active ? "text-emerald-400" : "text-faint transition-colors group-hover:text-ink"}
                        />
                        {!collapsed && <span className="truncate">{item.label}</span>}
                        {!collapsed && item.badge && item.badge > 0 ? (
                          <span
                            className={`ml-auto inline-flex min-w-[20px] items-center justify-center rounded-full px-1.5 py-0.5 font-mono text-[10px] font-semibold ${
                              active ? "bg-emerald-500 text-white" : "bg-amber-100 text-amber-800"
                            }`}
                          >
                            {item.badge > 99 ? "99+" : item.badge}
                          </span>
                        ) : (
                          !collapsed && active && <span className="ml-auto h-1.5 w-1.5 rounded-full bg-emerald-400" />
                        )}
                      </Link>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </nav>

        <div className="shrink-0 border-t border-line p-3">
          <button
            type="button"
            onClick={toggleCollapsed}
            className={`flex w-full items-center rounded-xl px-3 py-2 text-xs font-medium text-muted transition-colors hover:bg-subtle hover:text-ink ${collapsed ? "justify-center" : "gap-2.5"
              }`}
            title={collapsed ? "Perluas menu" : "Ciutkan menu"}
            aria-label={collapsed ? "Perluas menu samping" : "Ciutkan menu samping"}
          >
            <IconChevronLeft size={16} className={`transition-transform duration-200 ${collapsed ? "rotate-180" : ""}`} />
            {!collapsed && <span>Ciutkan menu</span>}
          </button>
        </div>
      </aside>

      {/* ------------------------------ main column ---------------------------- */}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex min-h-screen min-w-0 flex-1 flex-col">
          {/* topbar */}
          <header className="sticky top-0 z-30 flex h-16 items-center gap-3 border-b border-line bg-surface/90 px-4 backdrop-blur-md sm:px-6 lg:px-8">
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              className="inline-grid h-10 w-10 place-items-center rounded-xl border border-line text-muted transition-colors hover:bg-subtle hover:text-ink lg:hidden"
              aria-label="Buka menu navigasi"
              aria-expanded={mobileOpen}
            >
              <IconMenu size={19} />
            </button>

            <nav aria-label="Breadcrumb" className="hidden min-w-0 items-center gap-1.5 text-[13px] sm:flex">
              {crumbs.map((crumb, i) => {
                const last = i === crumbs.length - 1;
                return (
                  <span key={`${crumb.href}-${i}`} className="flex min-w-0 items-center gap-1.5">
                    {i > 0 && <IconChevronRight size={13} className="shrink-0 text-faint" />}
                    {last ? (
                      <span className="truncate font-semibold text-ink" aria-current="page">
                        {crumb.label}
                      </span>
                    ) : crumb.linkable ? (
                      <Link href={crumb.href} className="truncate text-muted transition-colors hover:text-ink">
                        {crumb.label}
                      </Link>
                    ) : (
                      <span className="truncate text-muted">{crumb.label}</span>
                    )}
                  </span>
                );
              })}
            </nav>
            <span className="min-w-0 truncate text-sm font-semibold text-ink sm:hidden">
              {crumbs[crumbs.length - 1]?.label}
            </span>

            <div className="ml-auto flex items-center gap-2.5">
              <span className="hidden items-center gap-1.5 rounded-full border border-line bg-subtle px-3 py-1 text-[11.5px] font-medium text-muted md:inline-flex">
                <span className="h-1.5 w-1.5 rounded-full bg-accent" />
                {user.role}
              </span>

              <div ref={accountRef} className="relative">
                <button
                  type="button"
                  onClick={() => setAccountOpen((v) => !v)}
                  aria-expanded={accountOpen}
                  aria-haspopup="menu"
                  className="flex items-center gap-2.5 rounded-xl border border-transparent p-1 pr-2 transition-colors hover:border-line hover:bg-subtle/70"
                >
                  <Avatar name={user.name || user.email} size="sm" />
                  <span className="hidden min-w-0 text-left lg:block">
                    <span className="block max-w-[150px] truncate text-[13px] font-medium leading-4 text-ink">
                      {user.name || user.email}
                    </span>
                    <span className="block max-w-[150px] truncate text-[11px] leading-4 text-muted">{user.email}</span>
                  </span>
                  <IconChevronDown size={14} className="hidden text-faint sm:block" />
                </button>

                {accountOpen && (
                  <div role="menu" className="absolute right-0 mt-2 w-72 animate-fade overflow-hidden rounded-2xl border border-line bg-surface shadow-pop">
                    <div className="flex items-center gap-3 border-b border-line bg-subtle/50 px-4 py-3.5">
                      <Avatar name={user.name || user.email} size="md" />
                      <div className="min-w-0">
                        <p className="truncate text-sm font-semibold text-ink">{user.name || user.email}</p>
                        <p className="truncate text-xs text-muted">{user.email}</p>
                        <p className="mt-1 inline-flex items-center gap-1 text-[11px] font-medium text-accent">
                          <IconShield size={11} /> {user.role}
                        </p>
                      </div>
                    </div>
                    <div className="p-1.5">
                      <Link
                        href="/profile"
                        role="menuitem"
                        onClick={() => setAccountOpen(false)}
                        className="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] text-ink transition-colors hover:bg-subtle"
                      >
                        <IconUser size={16} className="text-muted" /> Profil &amp; keamanan
                      </Link>
                      <Link
                        href={user.totpEnabled ? "/profile" : "/setup-2fa"}
                        role="menuitem"
                        onClick={() => setAccountOpen(false)}
                        className="flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] text-ink transition-colors hover:bg-subtle"
                      >
                        <IconCheckCircle size={16} className={user.totpEnabled ? "text-emerald-600" : "text-amber-600"} />
                        <span className="flex-1">Verifikasi 2FA</span>
                        <span className={`badge ${user.totpEnabled ? "badge-success" : "badge-warning"}`}>
                          {user.totpEnabled ? "Aktif" : user.requires2fa ? "Wajib" : "Belum"}
                        </span>
                      </Link>
                    </div>
                    <div className="border-t border-line p-1.5">
                      <button
                        type="button"
                        role="menuitem"
                        onClick={() => logout()}
                        className="flex w-full items-center gap-2.5 rounded-xl px-3 py-2 text-[13.5px] font-medium text-red-600 transition-colors hover:bg-red-50"
                      >
                        <IconLogOut size={16} /> Keluar
                      </button>
                    </div>
                  </div>
                )}
              </div>
            </div>
          </header>

          <main className="mx-auto w-full max-w-[1400px] flex-1 px-4 py-6 pb-28 sm:px-6 lg:px-8 lg:py-8 lg:pb-10">
            {children}
          </main>
        </div>
      </div>

      {/* ----------------------------- mobile drawer --------------------------- */}
      {mobileOpen && (
        <div
          className="fixed inset-0 z-[60] lg:hidden"
          role="dialog"
          aria-modal="true"
          aria-label="Menu navigasi"
        >
          <div className="absolute inset-0 animate-fade bg-zinc-950/45 backdrop-blur-[2px]" onClick={() => setMobileOpen(false)} aria-hidden="true" />
          <aside
            ref={mobileAsideRef}
            className="animate-modal absolute left-0 top-0 flex h-full w-[290px] max-w-[85vw] flex-col border-r border-line bg-surface shadow-2xl"
          >
            <div className="flex h-16 items-center justify-between border-b border-line px-4">
              <Link href="/dashboard" className="flex items-center gap-3" onClick={() => setMobileOpen(false)}>
                <BrandMark />
                <div>
                  <p className="text-[15px] font-semibold tracking-tight text-ink">Ranah</p>
                  <p className="text-[11px] text-muted">Manajemen SDM</p>
                </div>
              </Link>
              <button
                ref={mobileCloseRef}
                type="button"
                onClick={() => setMobileOpen(false)}
                className="grid h-9 w-9 place-items-center rounded-xl text-muted hover:bg-subtle hover:text-ink"
                aria-label="Tutup menu navigasi"
              >
                <IconX size={18} />
              </button>
            </div>
            <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-4" aria-label="Navigasi mobile">
              {navGroups.map((group) => (
                <div key={group.label}>
                  <p className="mb-1.5 px-3 text-[10.5px] font-semibold uppercase tracking-[0.08em] text-faint">{group.label}</p>
                  <ul className="space-y-1">
                    {group.items.map((item) => {
                      const active = isActive(item.href);
                      return (
                        <li key={item.href}>
                          <Link
                            href={item.href}
                            onClick={() => setMobileOpen(false)}
                            aria-current={active ? "page" : undefined}
                            className={`flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium transition-colors ${active ? "bg-ink text-white" : "text-muted hover:bg-subtle hover:text-ink"
                              }`}
                          >
                            <NavIcon name={item.icon} size={18} className={active ? "text-emerald-400" : "text-faint"} />
                            <span className="truncate">{item.label}</span>
                            {item.badge && item.badge > 0 ? (
                              <span
                                className={`ml-auto inline-flex min-w-[20px] items-center justify-center rounded-full px-1.5 py-0.5 font-mono text-[10px] font-semibold ${
                                  active ? "bg-emerald-500 text-white" : "bg-amber-100 text-amber-800"
                                }`}
                              >
                                {item.badge > 99 ? "99+" : item.badge}
                              </span>
                            ) : null}
                          </Link>
                        </li>
                      );
                    })}
                  </ul>
                </div>
              ))}
            </nav>
            <div className="border-t border-line p-4 text-xs leading-relaxed text-muted">
              <p className="font-semibold text-ink">Ranah</p>
              <p className="mt-0.5">Hubungi tim HR atau administrator bila butuh bantuan akses.</p>
            </div>
          </aside>
        </div>
      )}

      {/* --------------------------- mobile bottom nav ------------------------- */}
      <nav
        className="fixed inset-x-0 bottom-0 z-30 border-t border-line bg-surface/95 pb-[env(safe-area-inset-bottom)] backdrop-blur-md lg:hidden"
        aria-label="Navigasi cepat"
      >
        <ul
          className="grid"
          style={{ gridTemplateColumns: `repeat(${bottomItems.length + 1}, minmax(0, 1fr))` }}
        >
          {bottomItems.map((item) => {
            const active = isActive(item.href);
            return (
              <li key={item.href}>
                <Link
                  href={item.href}
                  aria-current={active ? "page" : undefined}
                  className={`relative flex min-h-14 flex-col items-center justify-center gap-1 px-1 text-[10.5px] font-medium transition-colors ${active ? "text-ink font-semibold" : "text-muted"
                    }`}
                >
                  <span className="relative">
                    <NavIcon name={item.icon} size={19} className={active ? "text-accent" : ""} />
                    {item.badge && item.badge > 0 ? (
                      <span className="absolute -right-2.5 -top-1.5 inline-flex min-w-[16px] items-center justify-center rounded-full bg-amber-500 px-1 font-mono text-[9px] font-bold leading-4 text-white">
                        {item.badge > 99 ? "99+" : item.badge}
                      </span>
                    ) : null}
                  </span>
                  <span className="max-w-full truncate">{item.label}</span>
                </Link>
              </li>
            );
          })}
          <li>
            <button
              type="button"
              onClick={() => setMobileOpen(true)}
              className="flex min-h-14 w-full flex-col items-center justify-center gap-1 px-1 text-[10.5px] font-medium text-muted"
              aria-label="Buka semua menu"
            >
              <IconGrid size={19} />
              <span>Menu</span>
            </button>
          </li>
        </ul>
      </nav>
    </div>
  );
}
