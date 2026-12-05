import { requireMe } from "@/lib/server";
import { visibleNav } from "@/lib/nav";
import { AppShell, type ShellNavGroup } from "@/components/app-shell";

export default async function AppLayout({ children }: { children: React.ReactNode }) {
  const me = await requireMe();
  const nav = visibleNav(me.permissions);
  const groups = [...new Set(nav.map((n) => n.group))];

  const navGroups: ShellNavGroup[] = groups.map((group) => ({
    label: group,
    items: nav
      .filter((item) => item.group === group)
      .map((item) => ({ href: item.href, label: item.label, icon: item.icon })),
  }));

  return (
    <AppShell
      user={{
        id: me.id,
        name: me.full_name,
        email: me.email,
        role: me.role.name,
        roleCode: me.role.code,
        totpEnabled: me.totp_enabled,
        requires2fa: me.requires_2fa,
      }}
      navGroups={navGroups}
    >
      {children}
    </AppShell>
  );
}
