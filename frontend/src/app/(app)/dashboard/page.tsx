import { requireMe } from "@/lib/server";

export default async function DashboardPage() {
  const me = await requireMe();
  const byModule = new Map<string, number>();
  me.permissions.forEach((p) => byModule.set(p.code.split(".")[0], (byModule.get(p.code.split(".")[0]) ?? 0) + 1));

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Halo, {me.full_name || me.email}</h1>
        <p className="text-sm text-zinc-600">Anda masuk sebagai {me.role.name}.</p>
      </div>

      <section className="card p-5">
        <h2 className="font-medium">Status keamanan</h2>
        <dl className="mt-3 grid gap-3 text-sm sm:grid-cols-2">
          <div>
            <dt className="text-zinc-500">Verifikasi dua langkah (2FA)</dt>
            <dd className="mt-0.5">
              <span className={`badge ${me.totp_enabled ? "bg-emerald-100 text-emerald-700" : "bg-amber-100 text-amber-700"}`}>
                {me.totp_enabled ? "Aktif" : "Belum aktif"}
              </span>
            </dd>
          </div>
          <div>
            <dt className="text-zinc-500">Jumlah permission</dt>
            <dd className="mt-0.5 font-medium">{me.permissions.length}</dd>
          </div>
        </dl>
      </section>

      <section className="card p-5">
        <h2 className="font-medium">Hak akses Anda</h2>
        <p className="mt-1 text-sm text-zinc-600">Menu dan data yang tampil mengikuti permission dan access scope berikut.</p>
        <div className="mt-3 flex flex-wrap gap-2">
          {[...byModule].map(([m, n]) => (
            <span key={m} className="badge bg-zinc-100 text-zinc-700">{m} · {n}</span>
          ))}
        </div>
      </section>
    </div>
  );
}
