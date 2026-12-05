"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, apiDownload, ApiError } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import { Alert, EmptyState, PageHeader, StatCard, TableSkeleton } from "@/components/ui";
import {
  IconActivity,
  IconAlertTriangle,
  IconCalendar,
  IconClock,
  IconDownload,
  IconSearch,
  IconUsers,
} from "@/components/icons";
import type { Department } from "@/lib/types";
import { defaultCutoffRange, formatMinutes, type RecapResult } from "@/lib/attendance-types";

export function RecapClient({ canExport }: { canExport: boolean }) {
  const [res, setRes] = useState<RecapResult | null>(null);
  const [depts, setDepts] = useState<Department[]>([]);
  const [from, setFrom] = useState(() => defaultCutoffRange().from);
  const [to, setTo] = useState(() => defaultCutoffRange().to);
  const [deptId, setDeptId] = useState("");
  const [q, setQ] = useState("");
  const debouncedQ = useDebouncedValue(q, 250);
  const [loading, setLoading] = useState(true);
  const [exporting, setExporting] = useState<"xlsx" | "pdf" | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const ctrl = new AbortController();
    api<Department[]>("/org/departments?per_page=100", { signal: ctrl.signal })
      .then((r) => setDepts(r.data))
      .catch(() => {});
    return () => ctrl.abort();
  }, []);

  const buildQuery = useCallback(
    (extra: Record<string, string> = {}) => {
      const p = new URLSearchParams(extra);
      if (from) p.set("from", from);
      if (to) p.set("to", to);
      if (deptId) p.set("department_id", deptId);
      if (debouncedQ.trim()) p.set("q", debouncedQ.trim());
      return p.toString();
    },
    [from, to, deptId, debouncedQ],
  );

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const qs = buildQuery();
        const { data } = await api<RecapResult>(`/attendance/recap${qs ? `?${qs}` : ""}`, { signal });
        setRes(data);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat rekap kehadiran.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [buildQuery],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  const totals = useMemo(() => {
    const rows = res?.rows ?? [];
    return {
      employees: rows.length,
      lateDays: rows.reduce((s, r) => s + r.late_days, 0),
      anomalies: rows.reduce((s, r) => s + r.pending_review_count + r.outside_geofence_count, 0),
      otMult: rows.reduce((s, r) => s + r.overtime_multiplier_hours, 0),
    };
  }, [res]);

  async function doExport(format: "xlsx" | "pdf") {
    setExporting(format);
    setError(null);
    try {
      const qs = buildQuery({ format });
      await apiDownload(`/attendance/export?${qs}`, `rekap-absensi.${format}`);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengekspor rekap absensi.");
    } finally {
      setExporting(null);
    }
  }

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Kehadiran · Periode Cut-off"
        title="Rekap & Export Absensi"
        description="Rekap kehadiran bulanan (default cut-off tanggal 21 bulan lalu s.d. tanggal 20 bulan berjalan) lengkap dengan jam pengali lembur PP 35/2021."
        actions={
          canExport ? (
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                className="btn-secondary btn-sm"
                disabled={exporting !== null}
                onClick={() => doExport("xlsx")}
              >
                <IconDownload size={14} />
                {exporting === "xlsx" ? "Menyiapkan…" : "Export Excel"}
              </button>
              <button
                type="button"
                className="btn-primary btn-sm"
                disabled={exporting !== null}
                onClick={() => doExport("pdf")}
              >
                <IconDownload size={14} />
                {exporting === "pdf" ? "Menyiapkan…" : "Export PDF"}
              </button>
            </div>
          ) : undefined
        }
      />

      {error && (
        <Alert tone="danger" title="Gagal memuat rekap" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Karyawan tercakup" value={totals.employees} icon={<IconUsers size={17} />} tone="neutral" />
        <StatCard
          label="Hari kerja periode"
          value={res ? `${res.working_days} hari` : "—"}
          hint={res ? `${res.from} s.d. ${res.to}` : undefined}
          icon={<IconCalendar size={17} />}
          tone="info"
        />
        <StatCard
          label="Keterlambatan / Anomali"
          value={`${totals.lateDays} / ${totals.anomalies}`}
          hint="Hari telat / flag luar radius & review"
          icon={<IconAlertTriangle size={17} />}
          tone={totals.anomalies > 0 ? "warning" : "success"}
        />
        <StatCard
          label="Total pengali lembur"
          value={`${totals.otMult.toFixed(2)}×`}
          hint="Jam pengali terverifikasi PP 35/2021"
          icon={<IconClock size={17} />}
          tone="brand"
        />
      </section>

      <section className="card p-4">
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="relative w-full sm:w-56">
            <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
              <IconSearch size={15} />
            </span>
            <input
              className="input pl-9"
              placeholder="Cari nama / kode…"
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
          </div>
          <input
            type="date"
            aria-label="Mulai periode"
            className="input w-40"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
          />
          <span className="text-xs text-muted">s.d.</span>
          <input
            type="date"
            aria-label="Akhir periode"
            className="input w-40"
            value={to}
            onChange={(e) => setTo(e.target.value)}
          />
          <select
            aria-label="Filter departemen"
            className="input w-48"
            value={deptId}
            onChange={(e) => setDeptId(e.target.value)}
          >
            <option value="">Semua departemen</option>
            {depts.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
        </div>
      </section>

      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="flex items-center justify-between border-b border-line px-4 py-3">
          <span className="text-[13px] font-medium text-ink">Rekap per karyawan</span>
          {res && (
            <span className="font-mono text-xs text-muted">
              {res.from} → {res.to}
            </span>
          )}
        </div>

        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[960px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Karyawan</th>
                <th className="th-cell">Departemen</th>
                <th className="th-cell text-right">Hadir</th>
                <th className="th-cell text-right">Telat</th>
                <th className="th-cell text-right">Tdk Lengkap</th>
                <th className="th-cell text-right">Alpa</th>
                <th className="th-cell text-right">Luar Radius</th>
                <th className="th-cell text-right">Lembur (PP 35)</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && !res ? (
                <TableSkeleton cols={8} rows={5} />
              ) : !res || res.rows.length === 0 ? (
                <tr>
                  <td colSpan={8} className="table-stack-plain">
                    <EmptyState
                      icon={<IconActivity size={22} />}
                      title="Tidak ada data rekap"
                      description="Ubah rentang tanggal atau filter departemen untuk melihat rekap karyawan."
                    />
                  </td>
                </tr>
              ) : (
                res.rows.map((r) => (
                  <tr key={r.employee_id} className="transition-colors hover:bg-subtle/50">
                    <td className="td-cell" data-label="Karyawan">
                      <p className="font-medium text-ink">{r.full_name}</p>
                      <p className="font-mono text-[11px] text-muted">{r.employee_code}</p>
                    </td>
                    <td className="td-cell text-muted" data-label="Departemen">
                      <p className="text-ink">{r.department_name || "—"}</p>
                      <p className="text-[11px] text-muted">{r.office_location_name || "—"}</p>
                    </td>
                    <td className="td-cell text-right font-mono tabular-nums" data-label="Hadir">
                      <span className="font-semibold text-emerald-700">{r.present_days}</span>
                      <span className="text-muted">/{r.working_days}</span>
                    </td>
                    <td className="td-cell text-right font-mono tabular-nums" data-label="Telat">
                      {r.late_days > 0 ? (
                        <span className="text-amber-700">
                          {r.late_days}h ({r.total_late_minutes}m)
                        </span>
                      ) : (
                        <span className="text-muted">0</span>
                      )}
                    </td>
                    <td className="td-cell text-right font-mono tabular-nums" data-label="Tdk Lengkap">
                      {r.incomplete_days}
                    </td>
                    <td className="td-cell text-right font-mono tabular-nums" data-label="Alpa">
                      <span className={r.absent_days > 0 ? "font-medium text-red-600" : "text-muted"}>
                        {r.absent_days}
                      </span>
                    </td>
                    <td className="td-cell text-right font-mono tabular-nums" data-label="Luar Radius">
                      {r.outside_geofence_count > 0 ? (
                        <span className="badge-warning">{r.outside_geofence_count}</span>
                      ) : (
                        <span className="text-muted">0</span>
                      )}
                    </td>
                    <td className="td-cell text-right font-mono tabular-nums" data-label="Lembur">
                      {r.overtime_approved_minutes > 0 ? (
                        <div>
                          <span className="font-semibold text-ink">{r.overtime_multiplier_hours.toFixed(2)}×</span>
                          <span className="ml-1 text-[11px] text-muted">
                            ({formatMinutes(r.overtime_approved_minutes)})
                          </span>
                        </div>
                      ) : (
                        <span className="text-muted">—</span>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
