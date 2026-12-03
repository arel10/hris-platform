"use client";

import { Fragment, useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";

interface Log {
  id: string; actor_email: string | null; action: string; entity_type: string; entity_id: string | null;
  severity: "INFO" | "HIGH"; old_values: unknown; new_values: unknown; ip_address: string | null; created_at: string;
}

export function AuditClient() {
  const [logs, setLogs] = useState<Log[]>([]);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [filters, setFilters] = useState({ action: "", entity_type: "", severity: "", from: "", to: "" });
  const [open, setOpen] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    const q = new URLSearchParams({ page: String(page), per_page: "25" });
    Object.entries(filters).forEach(([k, v]) => v && q.set(k, v));
    try {
      const { data, meta } = await api<Log[]>(`/system/audit-logs?${q}`);
      setLogs(data);
      setPages(Number(meta.total_pages) || 1);
      setError(null);
    } catch (e) { setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal memuat audit log."); }
  }, [page, filters]);
  useEffect(() => { load(); }, [load]);

  const set = (k: keyof typeof filters) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => {
    setPage(1);
    setFilters({ ...filters, [k]: e.target.value });
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">Audit Log</h1>
        <p className="text-sm text-zinc-600">Catatan append-only seluruh aksi sensitif. Field rahasia disamarkan.</p>
      </div>

      <div className="card grid gap-3 p-4 sm:grid-cols-5">
        <input className="input" placeholder="Action (mis. ROLE_UPDATED)" value={filters.action} onChange={set("action")} aria-label="Filter action" />
        <input className="input" placeholder="Entity (mis. USER)" value={filters.entity_type} onChange={set("entity_type")} aria-label="Filter entity" />
        <select className="input" value={filters.severity} onChange={set("severity")} aria-label="Filter severity">
          <option value="">Semua severity</option><option value="HIGH">HIGH</option><option value="INFO">INFO</option>
        </select>
        <input type="date" className="input" value={filters.from} onChange={set("from")} aria-label="Dari tanggal" />
        <input type="date" className="input" value={filters.to} onChange={set("to")} aria-label="Sampai tanggal" />
      </div>

      <FormError message={error} />

      <div className="card overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-zinc-200 text-xs uppercase tracking-wide text-zinc-500">
            <tr><th className="px-4 py-3">Waktu</th><th className="px-4 py-3">Aktor</th><th className="px-4 py-3">Aksi</th><th className="px-4 py-3">Entity</th><th className="px-4 py-3">IP</th></tr>
          </thead>
          <tbody className="divide-y divide-zinc-100">
            {logs.map((l) => (
              <Fragment key={l.id}>
                <tr className="cursor-pointer hover:bg-zinc-50" onClick={() => setOpen(open === l.id ? null : l.id)}>
                  <td className="whitespace-nowrap px-4 py-2.5 text-zinc-600">{new Date(l.created_at).toLocaleString("id-ID")}</td>
                  <td className="px-4 py-2.5">{l.actor_email ?? <span className="text-zinc-400">sistem</span>}</td>
                  <td className="px-4 py-2.5">
                    <span className="font-mono text-xs">{l.action}</span>{" "}
                    {l.severity === "HIGH" && <span className="badge bg-red-100 text-red-700">HIGH</span>}
                  </td>
                  <td className="px-4 py-2.5 text-zinc-600">{l.entity_type}</td>
                  <td className="px-4 py-2.5 font-mono text-xs text-zinc-500">{l.ip_address ?? "—"}</td>
                </tr>
                {open === l.id && (
                  <tr className="bg-zinc-50">
                    <td colSpan={5} className="px-4 py-3">
                      <div className="grid gap-3 md:grid-cols-2">
                        <div><p className="mb-1 text-xs font-medium text-zinc-500">Sebelum</p><pre className="overflow-auto rounded-lg bg-white p-3 text-xs">{JSON.stringify(l.old_values, null, 2) ?? "—"}</pre></div>
                        <div><p className="mb-1 text-xs font-medium text-zinc-500">Sesudah</p><pre className="overflow-auto rounded-lg bg-white p-3 text-xs">{JSON.stringify(l.new_values, null, 2) ?? "—"}</pre></div>
                      </div>
                    </td>
                  </tr>
                )}
              </Fragment>
            ))}
            {logs.length === 0 && <tr><td colSpan={5} className="px-4 py-8 text-center text-zinc-500">Tidak ada data.</td></tr>}
          </tbody>
        </table>
      </div>

      <div className="flex items-center justify-between text-sm">
        <button className="btn-secondary" disabled={page <= 1} onClick={() => setPage(page - 1)}>Sebelumnya</button>
        <span className="text-zinc-600">Halaman {page} dari {pages}</span>
        <button className="btn-secondary" disabled={page >= pages} onClick={() => setPage(page + 1)}>Berikutnya</button>
      </div>
    </div>
  );
}
