import Link from "next/link";
import { requireMe } from "@/lib/server";
import { can, scopeOf } from "@/lib/types";

export default async function DashboardPage() {
  const me = await requireMe();
  const byModule = new Map<string, number>();
  me.permissions.forEach((p) => {
    const mod = p.code.split(".")[0];
    byModule.set(mod, (byModule.get(mod) ?? 0) + 1);
  });

  const quickLinks = [
    {
      href: "/employees",
      title: "Direktori Karyawan",
      desc: "Cari, kelola profil, riwayat jabatan, dokumen privat, dan export data.",
      tag: "SDM",
      show: can(me, "employee.read"),
    },
    {
      href: "/organization",
      title: "Struktur Organisasi",
      desc: "Atur departemen, jabatan, lokasi kantor, koordinat GPS, dan radius geofence.",
      tag: "SDM",
      show: can(me, "org.manage"),
    },
    {
      href: "/employees/import",
      title: "Import Excel Massal",
      desc: "Validasi baris per baris (dry-run) dan aktivasi akun karyawan otomatis.",
      tag: "SDM",
      show: scopeOf(me, "employee.import") === "ALL",
    },
    {
      href: "/admin/users",
      title: "Manajemen Pengguna",
      desc: "Kelola akun login, kirim ulang aktivasi, status akun, dan reset 2FA.",
      tag: "Admin",
      show: can(me, "system.manage"),
    },
    {
      href: "/admin/roles",
      title: "Role & Matriks Scope",
      desc: "Atur permission granular dan data scope (ALL, DIRECT_REPORTS, SELF, LIMITED).",
      tag: "Admin",
      show: can(me, "system.manage"),
    },
    {
      href: "/admin/audit-logs",
      title: "Audit Log",
      desc: "Telusuri jejak aktivitas sensitif append-only sesuai kepatuhan UU PDP.",
      tag: "Keamanan",
      show: can(me, "audit.read"),
    },
  ].filter((q) => q.show);

  return (
    <div className="enter-up space-y-6">
      <div className="border-b border-zinc-200/80 pb-6">
        <p className="font-mono text-[13px] text-muted">Ringkasan · {me.role.name}</p>
        <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
          Halo, {me.full_name || me.email}
        </h1>
        <p className="mt-1.5 text-[15px] text-muted">
          Akses menu dan data Anda menyesuaikan matriks permission serta data scope aktif.
        </p>
      </div>

      {/* Security & Access summary */}
      <section className="grid gap-4 sm:grid-cols-3">
        <div className="card p-5">
          <p className="font-mono text-xs text-muted">Verifikasi 2FA</p>
          <div className="mt-2 flex items-center justify-between gap-2">
            <span
              className={`badge ${
                me.totp_enabled ? "bg-emerald-100 text-emerald-800" : "bg-amber-100 text-amber-800"
              }`}
            >
              {me.totp_enabled ? "Aktif (TOTP)" : "Belum aktif"}
            </span>
            {!me.totp_enabled && (
              <Link href="/setup-2fa" className="text-xs font-medium text-ink underline underline-offset-2">
                Aktifkan →
              </Link>
            )}
          </div>
        </div>
        <div className="card p-5">
          <p className="font-mono text-xs text-muted">Role Aktif</p>
          <p className="mt-1.5 text-lg font-medium text-ink">{me.role.name}</p>
          <p className="font-mono text-xs text-muted">{me.role.code}</p>
        </div>
        <div className="card p-5">
          <p className="font-mono text-xs text-muted">Izin Granular</p>
          <p className="mt-1.5 font-mono text-2xl font-medium text-ink">{me.permissions.length}</p>
          <p className="text-xs text-muted">Tersebar di {byModule.size} modul</p>
        </div>
      </section>

      {/* Quick actions */}
      {quickLinks.length > 0 && (
        <section className="space-y-3">
          <h2 className="font-mono text-xs uppercase tracking-wider text-muted">Akses Cepat</h2>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {quickLinks.map((q) => (
              <Link
                key={q.href}
                href={q.href}
                className="card group flex flex-col justify-between p-5 transition-colors hover:border-ink/40 hover:bg-[#fafaf9]"
              >
                <div>
                  <span className="inline-flex items-center gap-1.5 rounded-full bg-surface px-2.5 py-0.5 font-mono text-[11px] font-medium text-ink">
                    <span className="h-1.5 w-1.5 rounded-full bg-mint ring-1 ring-ink/20" />
                    {q.tag}
                  </span>
                  <h3 className="mt-3 text-base font-medium text-ink group-hover:underline underline-offset-4">
                    {q.title}
                  </h3>
                  <p className="mt-1 text-sm leading-relaxed text-muted">{q.desc}</p>
                </div>
                <span className="mt-4 font-mono text-xs font-medium text-ink">Buka modul →</span>
              </Link>
            ))}
          </div>
        </section>
      )}

      {/* Module breakdown */}
      <section className="card p-5">
        <h2 className="text-sm font-medium text-ink">Cakupan modul yang diizinkan</h2>
        <div className="mt-3 flex flex-wrap gap-2">
          {[...byModule].map(([m, n]) => (
            <span key={m} className="badge bg-surface font-mono text-xs text-ink">
              {m} · {n}
            </span>
          ))}
        </div>
      </section>
    </div>
  );
}
