"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { FormError } from "@/components/auth-shell";
import { Avatar, EmptyState, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import {
  IconAlertTriangle,
  IconChevronRight,
  IconFileText,
  IconFilter,
  IconRefresh,
  IconSearch,
  IconX,
} from "@/components/icons";
import {
  type AuditLog,
  ENTITY_META,
  ENTITY_OPTIONS,
  formatActionTitle,
  formatTimestamp,
  summarizeValues,
} from "./audit-constants";
import { AuditDetailModal } from "./audit-detail-modal";

function nextDayMidnightISO(dateStr: string): string {
  const [y, m, d] = dateStr.split("-").map(Number);
  return new Date(y, m - 1, d + 1, 0, 0, 0, 0).toISOString();
}

export function AuditClient() {
  const [items, setItems] = useState<AuditLog[]>([]);
  const [total, setTotal] = useState(0);
  const [pages, setPages] = useState(1);
  const [page, setPage] = useState(1);
  const [action, setAction] = useState("");
  const [debouncedAction, setDebouncedAction] = useState("");
  const [entityType, setEntityType] = useState("");
  const [severity, setSeverity] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [detail, setDetail] = useState<AuditLog | null>(null);

  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebouncedAction(action.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(t);
  }, [action]);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      setErr(null);
      const params = new URLSearchParams({ page: String(page), per_page: "25" });
      if (debouncedAction) params.set("action", debouncedAction);
      if (entityType) params.set("entity_type", entityType);
      if (severity) params.set("severity", severity);
      if (from) params.set("from", new Date(`${from}T00:00:00`).toISOString());
      if (to) params.set("to", nextDayMidnightISO(to));
      try {
        const res = await api<AuditLog[]>(`/system/audit-logs?${params.toString()}`, { signal });
        setItems(res.data);
        setTotal(Number(res.meta?.total_items ?? res.data.length));
        setPages(Math.max(1, Number(res.meta?.total_pages) || 1));
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setErr(e instanceof ApiError ? e.message : "Gagal memuat catatan audit.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [page, debouncedAction, entityType, severity, from, to],
  );

  useEffect(() => {
    const ac = new AbortController();
    void load(ac.signal);
    return () => ac.abort();
  }, [load]);

  const hasActiveFilter = Boolean(action || entityType || severity || from || to);

  function resetFilters() {
    setAction("");
    setDebouncedAction("");
    setEntityType("");
    setSeverity("");
    setFrom("");
    setTo("");
    setPage(1);
  }

  function applyQuickPreset(preset: "all" | "today" | "week" | "high") {
    setPage(1);
    if (preset === "all") {
      resetFilters();
    } else if (preset === "today") {
      const today = localDateISO(0);
      setFrom(today);
      setTo(today);
      setSeverity("");
    } else if (preset === "week") {
      setFrom(localDateISO(6));
      setTo(localDateISO(0));
      setSeverity("");
    } else if (preset === "high") {
      setSeverity("HIGH");
    }
  }

  const todayStr = localDateISO(0);
  const weekStartStr = localDateISO(6);
  const isTodayPreset = from === todayStr && to === todayStr && !severity;
  const isWeekPreset = from === weekStartStr && to === todayStr && !severity;
  const isHighPreset = severity === "HIGH";

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Kepatuhan & Keamanan"
        title="Riwayat Aktivitas (Audit Log)"
        description="Setiap aktivitas penting tercatat otomatis dan bersifat permanen (append-only). Data rahasia disamarkan untuk kepatuhan UU PDP."
        actions={
          <button type="button" onClick={() => void load()} className="btn-secondary">
            <IconRefresh size={15} />
            <span>Muat ulang</span>
          </button>
        }
      />

      <section className="card space-y-4 p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="mr-1 inline-flex items-center gap-1.5 text-xs font-medium text-muted">
              <IconFilter size={13} />
              <span>Filter cepat:</span>
            </span>
            <button
              type="button"
              onClick={() => applyQuickPreset("all")}
              className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                !hasActiveFilter
                  ? "bg-ink text-white"
                  : "border border-line bg-surface text-muted hover:text-ink"
              }`}
            >
              Semua aktivitas
            </button>
            <button
              type="button"
              onClick={() => applyQuickPreset("today")}
              className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                isTodayPreset
                  ? "bg-ink text-white"
                  : "border border-line bg-surface text-muted hover:text-ink"
              }`}
            >
              Hari ini
            </button>
            <button
              type="button"
              onClick={() => applyQuickPreset("week")}
              className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                isWeekPreset
                  ? "bg-ink text-white"
                  : "border border-line bg-surface text-muted hover:text-ink"
              }`}
            >
              7 hari terakhir
            </button>
            <button
              type="button"
              onClick={() => applyQuickPreset("high")}
              className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium transition ${
                isHighPreset
                  ? "bg-red-600 text-white"
                  : "border border-red-200 bg-red-50 text-red-700 hover:bg-red-100"
              }`}
            >
              <IconAlertTriangle size={12} />
              <span>Prioritas tinggi</span>
            </button>
          </div>

          {hasActiveFilter && (
            <button
              type="button"
              onClick={resetFilters}
              className="inline-flex items-center gap-1 text-xs font-medium text-muted hover:text-ink"
            >
              <IconX size={13} />
              <span>Reset filter</span>
            </button>
          )}
        </div>

        <div className="space-y-3">
          <div className="relative">
            <IconSearch
              size={15}
              className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-faint"
            />
            <input
              type="search"
              placeholder="Cari kode aksi (mis. LOGIN, EMPLOYEE, ROLE)..."
              value={action}
              onChange={(e) => setAction(e.target.value)}
              className="input pl-10"
              aria-label="Cari aksi"
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-entity">
                Kategori objek
              </label>
              <select
                id="audit-entity"
                value={entityType}
                onChange={(e) => {
                  setEntityType(e.target.value);
                  setPage(1);
                }}
                className="input"
              >
                {ENTITY_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-severity">
                Tingkat prioritas
              </label>
              <select
                id="audit-severity"
                value={severity}
                onChange={(e) => {
                  setSeverity(e.target.value);
                  setPage(1);
                }}
                className="input"
              >
                <option value="">Semua tingkat</option>
                <option value="HIGH">Penting (HIGH)</option>
                <option value="INFO">Normal (INFO)</option>
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-from">
                Dari tanggal
              </label>
              <input
                id="audit-from"
                type="date"
                value={from}
                onChange={(e) => {
                  setFrom(e.target.value);
                  setPage(1);
                }}
                className="input"
              />
            </div>

            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-to">
                Sampai tanggal
              </label>
              <input
                id="audit-to"
                type="date"
                value={to}
                onChange={(e) => {
                  setTo(e.target.value);
                  setPage(1);
                }}
                className="input"
              />
            </div>
          </div>
        </div>
      </section>

      <FormError message={err} />

      <div className="table-shell">
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <thead className="border-b border-line bg-subtle/60">
              <tr>
                <th className="th-cell">Aktivitas</th>
                <th className="th-cell">Kategori</th>
                <th className="th-cell">Pelaku</th>
                <th className="th-cell">Waktu</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {loading && items.length === 0 ? (
                <TableSkeleton rows={6} cols={5} />
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={5} className="p-0">
                    <EmptyState
                      icon={<IconFileText size={20} />}
                      title="Tidak ada catatan aktivitas"
                      description={
                        hasActiveFilter
                          ? "Tidak ada log yang cocok dengan filter saat ini. Coba ubah rentang tanggal atau reset filter."
                          : "Aktivitas pengguna akan muncul di sini secara otomatis."
                      }
                      action={
                        hasActiveFilter ? (
                          <button type="button" onClick={resetFilters} className="btn-secondary">
                            Reset filter
                          </button>
                        ) : undefined
                      }
                    />
                  </td>
                </tr>
              ) : (
                items.map((l) => {
                  const ts = formatTimestamp(l.created_at);
                  const entityInfo = ENTITY_META[l.entity_type] ?? {
                    label: l.entity_type,
                    tone: "neutral" as const,
                  };
                  const summary = summarizeValues(l.new_values) ?? summarizeValues(l.old_values);
                  const isHigh = l.severity === "HIGH";

                  return (
                    <tr
                      key={l.id}
                      onClick={() => setDetail(l)}
                      className="cursor-pointer transition-colors hover:bg-subtle/40"
                    >
                      <td className="td-cell max-w-[320px]">
                        <div className="flex items-start gap-2.5">
                          <span
                            className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${
                              isHigh ? "bg-red-500" : "bg-emerald-500"
                            }`}
                            aria-hidden="true"
                          />
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-medium text-ink">{formatActionTitle(l.action)}</span>
                              {isHigh && <StatusBadge tone="danger">Penting</StatusBadge>}
                            </div>
                            <p className="mt-0.5 truncate text-[12px] text-muted">
                              {summary ?? l.action}
                            </p>
                          </div>
                        </div>
                      </td>
                      <td className="td-cell whitespace-nowrap">
                        <StatusBadge tone={entityInfo.tone}>{entityInfo.label}</StatusBadge>
                      </td>
                      <td className="td-cell">
                        <div className="flex items-center gap-2.5">
                          <Avatar name={l.actor_email ?? "Sistem"} size="sm" tone="neutral" />
                          <div className="min-w-0">
                            <p className="truncate text-[13px] font-medium text-ink">
                              {l.actor_email ?? "Sistem otomatis"}
                            </p>
                            {l.ip_address && (
                              <p className="font-mono text-[11px] text-faint">{l.ip_address}</p>
                            )}
                          </div>
                        </div>
                      </td>
                      <td className="td-cell whitespace-nowrap">
                        <p className="font-mono text-[12.5px] text-ink">{ts.date}</p>
                        <p className="font-mono text-[11px] text-muted">{ts.time}</p>
                      </td>
                      <td className="td-cell whitespace-nowrap text-right">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            setDetail(l);
                          }}
                          className="inline-flex items-center gap-1 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs font-medium text-ink transition hover:border-line-strong hover:bg-subtle"
                        >
                          <span>Detail</span>
                          <IconChevronRight size={13} />
                        </button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {total > 0 && (
          <Pagination
            page={page}
            pages={pages}
            total={total}
            onPrev={() => setPage((p) => Math.max(1, p - 1))}
            onNext={() => setPage((p) => Math.min(pages, p + 1))}
            label="catatan aktivitas"
          />
        )}
      </div>

      <AuditDetailModal log={detail} onClose={() => setDetail(null)} />
    </div>
  );
}
