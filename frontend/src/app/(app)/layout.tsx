import Link from "next/link";
import { requireMe } from "@/lib/server";
import { visibleNav } from "@/lib/nav";
import { LogoutButton } from "@/components/logout-button";
import { NavLink } from "@/components/nav-link";

export default async function AppLayout({ children }: { children: React.ReactNode }) {
  const me = await requireMe();
  const nav = visibleNav(me.permissions);
  const groups = [...new Set(nav.map((n) => n.group))];

  return (
    <div className="flex min-h-screen">
      <aside className="hidden w-60 shrink-0 flex-col border-r border-zinc-200 bg-white md:flex">
        <Link href="/dashboard" className="flex items-center gap-2 px-5 py-4">
          <span className="grid h-8 w-8 place-items-center rounded-lg bg-brand-600 text-sm font-bold text-white">H</span>
          <span className="font-semibold tracking-tight">HRIS Platform</span>
        </Link>
        <nav className="flex-1 space-y-5 overflow-y-auto px-3 py-2" aria-label="Navigasi utama">
          {groups.map((g) => (
            <div key={g}>
              <p className="px-2 pb-1 text-xs font-medium uppercase tracking-wide text-zinc-400">{g}</p>
              <ul className="space-y-0.5">
                {nav.filter((n) => n.group === g).map((n) => (
                  <li key={n.href}><NavLink href={n.href}>{n.label}</NavLink></li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
        <div className="border-t border-zinc-200 p-4 text-sm">
          <p className="truncate font-medium">{me.full_name || me.email}</p>
          <p className="truncate text-xs text-zinc-500">{me.role.name}</p>
          <LogoutButton />
        </div>
      </aside>
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="flex items-center justify-between border-b border-zinc-200 bg-white px-4 py-3 md:hidden">
          <span className="font-semibold">HRIS Platform</span>
          <LogoutButton />
        </header>
        {/* navigasi ringkas di mobile */}
        <nav className="flex gap-1 overflow-x-auto border-b border-zinc-200 bg-white px-3 py-2 md:hidden" aria-label="Navigasi mobile">
          {nav.map((n) => <NavLink key={n.href} href={n.href}>{n.label}</NavLink>)}
        </nav>
        <main className="mx-auto w-full max-w-6xl flex-1 p-4 md:p-8">{children}</main>
      </div>
    </div>
  );
}
