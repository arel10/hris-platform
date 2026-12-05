"use client";

import { Fragment, useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";

interface Log {
  id: string;
  actor_email: string | null;
  action: string;
  entity_type: string;
  entity_id: string | null;
  severity: "INFO" | "HIGH";
  old_values: unknown;
  new_values: unknown;
  ip_address: string | null;
  created_at: string;
}

const EMPTY_FILTERS = { action: "", entity_type: "", severity: "", from: "", to: "" };

export function AuditClient() {
  const [logs, setLogs] = useState<Log[]>([]);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [filters, setFilters] = useState(EMPTY_FILTERS);
  const [open, setOpen] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    const q = new URLSearchParams({ page: String(page), per_page: "25" });
    Object.entries(filters).forEach(([k, v]) => v && q.set(k, v));
    setLoading(true);
    try {
      const { data, meta } = await api<Log[]>(`/system/audit-logs?${q}`);
      setLogs(data);
      setPages(Number(meta.total_pages) || 1);
      setTotal(Number(meta.total_items) || data.length);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal memuat audit log.");
    } finally {
      setLoading(false);
    }
  }, [page, filters]);
  useEffect(() => {
    load();
  }, [load]);

  const set = (k: keyof typeof filters) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => {
    setPage(1);
    setFilters({ ...filters, [k]: e.target.value });
  };
  const hasFilter = Object.values(filters).some(Boolean);

  return (
    <div className="enter-up space-y-6">
      <div className="border-b border-zinc-200/80 pb-6">
        <p className="font-mono text-[13px] text-muted">Administrasi · Keamanan</p>
        <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">Audit log</h1>
        <p className="mt-1.5 text-[15px] text-muted">
          Catatan append-only seluruh aksi sensitif ({total} entri). Field rahasia disamarkan otomatis.
        </p>
      </div>

      <div className="card p-4">
        <div className="grid gap-3 sm:grid-cols-5">
          <input className="input" placeholder="Action (mis. ROLE_UPDATED)" value={filters.action} onChange={set("action")} aria-label="Filter action" />
          <input className="input" placeholder="Entity (mis. USER)" value={filters.entity_type} onChange={set("entity_type")} aria-label="Filter entity" />
          <select className="input" value={filters.severity} onChange={set("severity")} aria-label="Filter severity">
            <option value="">Semua severity</option>
            <option value="HIGH">HIGH</option>
            <option value="INFO">INFO</option>
          </select>
          <input type="date" className="input" value={filters.from} onChange={set("from")} aria-label="Dari tanggal" />
          <input type="date" className="input" value={filters.to} onChange={set("to")} aria-label="Sampai tanggal" />
        </div>
        {hasFilter && (
          <button
            className="mt-3 text-[13px] font-medium text-muted underline-offset-2 hover:text-ink hover:underline"
            onClick={() => {
              setFilters(EMPTY_FILTERS);
              setPage(1);
            }}
          >
            Reset filter
          </button>
        )}
      </div>

      <FormError message={error} />

      <div className="card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-[12px] text-muted">
              <tr>
                <th className="px-5 py-3.5 font-medium">Waktu</th>
                <th className="px-4 py-3.5 font-medium">Aktor</th>
                <th className="px-4 py-3.5 font-medium">Aksi</th>
                <th className="px-4 py-3.5 font-medium">Entity</th>
                <th className="px-5 py-3.5 font-medium">IP</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-100">
              {loading && logs.length === 0
                ? Array.from({ length: 5 }).map((_, i) => (
                    <tr key={i}>
                      <td colSpan={5} className="px-5 py-4">
                        <div className="h-5 animate-pulse rounded bg-surface" />
                      </td>
                    </tr>
                  ))
                : logs.map((l) => (
                    <Fragment key={l.id}>
                      <tr
                        className="cursor-pointer transition-colors hover:bg-[#fafaf9]"
                        onClick={() => setOpen(open === l.id ? null : l.id)}
                        aria-expanded={open === l.id}
                      >
                        <td className="whitespace-nowrap px-5 py-3 font-mono text-[12px] text-muted">
                          {new Date(l.created_at).toLocaleString("id-ID")}
                        </td>
                        <td className="px-4 py-3">
                          {l.actor_email ?? <span className="font-mono text-[12px] text-muted">sistem</span>}
                        </td>
                        <td className="px-4 py-3">
                          <span className="font-mono text-[12px] font-medium text-ink">{l.action}</span>{" "}
                          {l.severity === "HIGH" && (
                            <span className="badge bg-red-100 font-mono text-red-800">HIGH</span>
                          )}
                        </td>
                        <td className="px-4 py-3">
                          <span className="rounded-md border border-zinc-200 bg-white px-2 py-0.5 font-mono text-[12px] text-ink">
                            {l.entity_type}
                          </span>
                        </td>
                        <td className="px-5 py-3 font-mono text-[12px] text-muted">{l.ip_address ?? "—"}</td>
                      </tr>
                      {open === l.id && (
                        <tr className="bg-[#fafaf9]">
                          <td colSpan={5} className="px-5 py-4">
                            <div className="grid gap-3 md:grid-cols-2">
                              {[
                                ["Sebelum", l.old_values],
                                ["Sesudah", l.new_values],
                              ].map(([label, v]) => (
                                <div key={label as string}>
                                  <p className="mb-1.5 font-mono text-[12px] text-muted">{label as string}</p>
                                  <pre className="max-h-64 overflow-auto rounded-lg border border-zinc-200 bg-white p-3 font-mono text-[12px] text-ink">
                                    {JSON.stringify(v, null, 2) ?? "—"}
                                  </pre>
                                </div>
                              ))}
                            </div>
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  ))}
              {!loading && logs.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-5 py-10 text-center text-sm text-muted">
                    Tidak ada data audit untuk filter ini.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
        <div className="flex items-center justify-between border-t border-zinc-200 bg-[#fafaf9] px-5 py-3">
          <button className="btn-secondary min-h-9 px-3.5 text-[13px]" disabled={page <= 1} onClick={() => setPage(page - 1)}>
            Sebelumnya
          </button>
          <span className="font-mono text-[13px] text-muted">
            Halaman {page} / {pages}
          </span>
          <button className="btn-secondary min-h-9 px-3.5 text-[13px]" disabled={page >= pages} onClick={() => setPage(page + 1)}>
            Berikutnya
          </button>
        </div>
      </div>
    </div>
  );
}
