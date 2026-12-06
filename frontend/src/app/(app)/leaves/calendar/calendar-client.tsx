"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, apiDownload, ApiError } from "@/lib/api";
import { Alert, Avatar, EmptyState, PageHeader, StatusBadge } from "@/components/ui";
import { Modal } from "@/components/modal";
import { IconCalendar, IconChevronLeft, IconChevronRight, IconDownload, IconRefresh } from "@/components/icons";
import type { SyncHolidaysResult } from "@/lib/attendance-types";
import {
  LEAVE_STATUS_LABEL,
  LEAVE_STATUS_TONE,
  formatDays,
  type CalendarEvent,
  type CalendarHoliday,
  type CalendarResponse,
} from "@/lib/leave-types";

interface DepartmentOpt {
  id: string;
  name: string;
}

const MONTH_NAMES = [
  "Januari", "Februari", "Maret", "April", "Mei", "Juni",
  "Juli", "Agustus", "September", "Oktober", "November", "Desember",
];
const DAY_HEADERS = ["Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"];

function pad2(n: number) {
  return String(n).padStart(2, "0");
}

function eventPillClass(ev: CalendarEvent): string {
  const pending = ev.status !== "APPROVED";
  if (ev.attendance_status === "SICK") {
    return pending
      ? "border border-dashed border-amber-300 bg-amber-50/70 text-amber-800"
      : "border border-amber-200 bg-amber-50 text-amber-900";
  }
  if (ev.attendance_status === "PERMIT") {
    return pending
      ? "border border-dashed border-sky-300 bg-sky-50/70 text-sky-800"
      : "border border-sky-200 bg-sky-50 text-sky-900";
  }
  return pending
    ? "border border-dashed border-emerald-300 bg-emerald-50/60 text-emerald-800"
    : "border border-emerald-200 bg-emerald-50 text-emerald-900";
}

export function CalendarClient({
  canFilterDept,
  canSyncHolidays,
}: {
  canFilterDept: boolean;
  canSyncHolidays: boolean;
}) {
  const now = new Date();
  const [year, setYear] = useState(now.getFullYear());
  const [month, setMonth] = useState(now.getMonth() + 1);
  const [deptId, setDeptId] = useState("");
  const [depts, setDepts] = useState<DepartmentOpt[]>([]);
  const [data, setData] = useState<CalendarResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [syncing, setSyncing] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [selectedDay, setSelectedDay] = useState<{
    iso: string;
    holiday?: CalendarHoliday;
    events: CalendarEvent[];
  } | null>(null);

  useEffect(() => {
    if (!canFilterDept) return;
    api<DepartmentOpt[]>("/org/departments?per_page=100")
      .then((res) => setDepts(res.data))
      .catch(() => {});
  }, [canFilterDept]);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const params = new URLSearchParams({ year: String(year), month: String(month) });
        if (deptId) params.set("department_id", deptId);
        const res = await api<CalendarResponse>(`/leaves/calendar?${params}`, { signal });
        setData(res.data);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat kalender cuti.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [year, month, deptId],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  function stepMonth(delta: number) {
    const d = new Date(year, month - 1 + delta, 1);
    setYear(d.getFullYear());
    setMonth(d.getMonth() + 1);
  }

  async function syncHolidays() {
    setSyncing(true);
    setError(null);
    setInfo(null);
    try {
      const res = await api<SyncHolidaysResult>("/attendance/holidays/sync", {
        method: "POST",
        body: { year },
      });
      const r = res.data;
      setInfo(
        r.created > 0
          ? `Sinkronisasi Google Calendar ${r.year} selesai: ${r.created} tanggal merah baru ditambahkan (${r.skipped} sudah terdaftar).`
          : `Tanggal merah tahun ${r.year} sudah sinkron dengan Google Calendar (${r.fetched} hari libur diperiksa).`,
      );
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal menyinkronkan tanggal merah dari Google Calendar.");
    } finally {
      setSyncing(false);
    }
  }

  async function exportICS() {
    setExporting(true);
    setError(null);
    try {
      const params = new URLSearchParams({ year: String(year), month: String(month) });
      if (deptId) params.set("department_id", deptId);
      await apiDownload(
        `/leaves/calendar/export.ics?${params}`,
        `kalender-cuti-${year}-${pad2(month)}.ics`,
      );
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengekspor kalender (.ics).");
    } finally {
      setExporting(false);
    }
  }

  const holidayMap = useMemo(() => {
    const m = new Map<string, CalendarHoliday>();
    for (const h of data?.holidays ?? []) {
      m.set(h.holiday_date, h);
    }
    return m;
  }, [data?.holidays]);

  const cells = useMemo(() => {
    const first = new Date(year, month - 1, 1);
    const daysInMonth = new Date(year, month, 0).getDate();
    const offset = (first.getDay() + 6) % 7;
    const out: Array<{ iso: string | null; day: number | null; isWeekend: boolean }> = [];
    for (let i = 0; i < offset; i++) {
      out.push({ iso: null, day: null, isWeekend: false });
    }
    for (let d = 1; d <= daysInMonth; d++) {
      const wd = new Date(year, month - 1, d).getDay();
      out.push({
        iso: `${year}-${pad2(month)}-${pad2(d)}`,
        day: d,
        isWeekend: wd === 0 || wd === 6,
      });
    }
    while (out.length % 7 !== 0) {
      out.push({ iso: null, day: null, isWeekend: false });
    }
    return out;
  }, [year, month]);

  const todayISO = `${now.getFullYear()}-${pad2(now.getMonth() + 1)}-${pad2(now.getDate())}`;

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Cuti & Approval"
        title="Kalender Cuti"
        description="Pantau jadwal cuti, sakit, izin tim, dan hari libur nasional dalam satu tampilan bulanan. Klik tanggal untuk melihat rincian."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {canSyncHolidays && (
              <button
                type="button"
                className="btn-secondary btn-sm"
                disabled={syncing}
                onClick={syncHolidays}
              >
                <IconRefresh size={14} className={syncing ? "animate-spin" : ""} />
                {syncing ? `Menyinkronkan ${year}…` : `Sinkron Tanggal Merah (${year})`}
              </button>
            )}
            <button
              type="button"
              className="btn-secondary btn-sm"
              disabled={exporting}
              onClick={exportICS}
            >
              <IconDownload size={14} />
              {exporting ? "Mengekspor…" : "Export (.ics)"}
            </button>
          </div>
        }
      />

      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}
      {error && (
        <Alert tone="danger" title="Gagal memuat kalender" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <section className="card flex flex-wrap items-center justify-between gap-3 p-4">
        <div className="flex items-center gap-2">
          <button type="button" className="btn-secondary btn-sm" onClick={() => stepMonth(-1)} aria-label="Bulan sebelumnya">
            <IconChevronLeft size={15} />
          </button>
          <span className="min-w-[150px] text-center text-sm font-semibold text-ink">
            {MONTH_NAMES[month - 1]} {year}
          </span>
          <button type="button" className="btn-secondary btn-sm" onClick={() => stepMonth(1)} aria-label="Bulan berikutnya">
            <IconChevronRight size={15} />
          </button>
          <button
            type="button"
            className="btn-ghost btn-sm text-xs"
            onClick={() => {
              setYear(now.getFullYear());
              setMonth(now.getMonth() + 1);
            }}
          >
            Bulan ini
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          <div className="flex flex-wrap items-center gap-2 text-[11px] text-muted">
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-full bg-emerald-500" /> Cuti
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-full bg-amber-500" /> Sakit
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-full bg-sky-500" /> Izin
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-full bg-rose-500" /> Libur
            </span>
          </div>
          {canFilterDept && (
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
          )}
        </div>
      </section>

      {/* Grid Kalender (scroll horizontal aman di mobile agar tidak hancur) */}
      <section className={`card overflow-x-auto transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="min-w-[680px]">
          <div className="grid grid-cols-7 border-b border-line bg-subtle text-center text-[11px] font-semibold uppercase tracking-wider text-muted">
            {DAY_HEADERS.map((d) => (
              <div key={d} className="py-2.5">
                {d}
              </div>
            ))}
          </div>

          <div className="grid grid-cols-7 divide-x divide-y divide-line/80">
            {cells.map((cell, idx) => {
              if (!cell.iso || cell.day === null) {
                return <div key={`empty-${idx}`} className="min-h-[96px] bg-subtle/25" />;
              }
              const hol = holidayMap.get(cell.iso);
              // Lewati akhir pekan & hari libur nasional untuk cuti berbasis hari kerja (non-kalender).
              const dayEvents = (data?.events ?? []).filter((ev) => {
                if (ev.start_date > cell.iso! || ev.end_date < cell.iso!) return false;
                if (!ev.count_calendar_days && (cell.isWeekend || hol)) return false;
                return true;
              });
              const isToday = cell.iso === todayISO;
              const interactive = Boolean(hol || dayEvents.length > 0);

              return (
                <button
                  type="button"
                  key={cell.iso}
                  disabled={!interactive}
                  onClick={() => interactive && setSelectedDay({ iso: cell.iso!, holiday: hol, events: dayEvents })}
                  className={`min-h-[104px] p-1.5 text-left align-top transition sm:p-2 ${
                    cell.isWeekend || hol ? "bg-subtle/40" : "bg-surface"
                  } ${interactive ? "cursor-pointer hover:bg-subtle/70" : "cursor-default"}`}
                >
                  <div className="flex items-center justify-between gap-1">
                    <span
                      className={`inline-flex h-6 w-6 items-center justify-center rounded-full font-mono text-xs font-medium ${
                        isToday
                          ? "bg-ink text-white"
                          : hol || cell.isWeekend
                            ? "text-rose-600"
                            : "text-ink"
                      }`}
                    >
                      {cell.day}
                    </span>
                    {hol && (
                      <span className="truncate rounded bg-rose-50 px-1.5 py-0.5 text-[10px] font-medium text-rose-700">
                        {hol.name}
                      </span>
                    )}
                  </div>

                  <div className="mt-1.5 space-y-1">
                    {dayEvents.slice(0, 3).map((ev) => (
                      <div
                        key={`${cell.iso}-${ev.request_id}`}
                        className={`truncate rounded px-1.5 py-0.5 text-[11px] font-medium ${eventPillClass(ev)}`}
                      >
                        {ev.employee_name.split(" ")[0]} · {ev.leave_type_code === "ANNUAL" ? "Cuti" : ev.leave_type_name}
                      </div>
                    ))}
                    {dayEvents.length > 3 && (
                      <p className="px-1 text-[10px] font-medium text-brand">+{dayEvents.length - 3} lainnya</p>
                    )}
                  </div>
                </button>
              );
            })}
          </div>
        </div>
      </section>

      {/* Daftar Ringkas Cuti Bulan Ini */}
      <section className="card p-4 sm:p-5">
        <div className="mb-3 flex items-center justify-between">
          <h2 className="text-[13px] font-semibold text-ink">
            Daftar Cuti &amp; Izin — {MONTH_NAMES[month - 1]} {year}
          </h2>
          <span className="badge-neutral">{data?.events.length ?? 0} jadwal</span>
        </div>

        {!data || data.events.length === 0 ? (
          <EmptyState
            icon={<IconCalendar size={20} />}
            title="Tidak ada jadwal cuti di bulan ini"
            description="Cuti yang disetujui atau sedang menunggu persetujuan pada bulan ini akan tampil di sini."
          />
        ) : (
          <div className="divide-y divide-line">
            {data.events.map((ev) => (
              <div key={ev.request_id} className="flex flex-wrap items-center justify-between gap-3 py-2.5 text-[13px]">
                <div className="flex items-center gap-2.5">
                  <Avatar name={ev.employee_name} size="sm" />
                  <div>
                    <p className="font-medium text-ink">
                      {ev.employee_name}{" "}
                      <span className="text-xs font-normal text-muted">
                        ({ev.department_name || ev.employee_code})
                      </span>
                    </p>
                    <p className="text-xs text-muted">
                      {ev.leave_type_name} ·{" "}
                      <span className="font-mono">
                        {ev.start_date === ev.end_date ? ev.start_date : `${ev.start_date} → ${ev.end_date}`}
                      </span>{" "}
                      ({formatDays(ev.total_working_days)} hari)
                    </p>
                  </div>
                </div>
                <StatusBadge tone={LEAVE_STATUS_TONE[ev.status] ?? "neutral"} dot>
                  {LEAVE_STATUS_LABEL[ev.status] ?? ev.status}
                </StatusBadge>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Modal Detail Jadwal Tanggal */}
      <Modal
        open={selectedDay !== null}
        size="md"
        icon={<IconCalendar size={18} />}
        eyebrow="Detail tanggal"
        title={selectedDay ? selectedDay.iso : ""}
        onClose={() => setSelectedDay(null)}
        footer={
          <button type="button" className="btn-secondary" onClick={() => setSelectedDay(null)}>
            Tutup
          </button>
        }
      >
        {selectedDay && (
          <div className="space-y-4">
            {selectedDay.holiday && (
              <Alert tone="info" title="Hari Libur">
                {selectedDay.holiday.name}
                {selectedDay.holiday.deducts_annual_leave ? " (Cuti Bersama — memotong cuti tahunan)" : ""}
              </Alert>
            )}
            {selectedDay.events.length === 0 ? (
              <p className="text-xs text-muted">Tidak ada karyawan yang cuti pada tanggal ini.</p>
            ) : (
              <ul className="divide-y divide-line">
                {selectedDay.events.map((ev) => (
                  <li key={ev.request_id} className="flex items-center justify-between gap-3 py-2.5 text-xs">
                    <div className="flex items-center gap-2.5">
                      <Avatar name={ev.employee_name} size="sm" />
                      <div>
                        <p className="font-medium text-ink">{ev.employee_name}</p>
                        <p className="text-muted">
                          {ev.leave_type_name} ({formatDays(ev.total_working_days)} hr · {ev.start_date} → {ev.end_date})
                        </p>
                      </div>
                    </div>
                    <StatusBadge tone={LEAVE_STATUS_TONE[ev.status] ?? "neutral"} dot>
                      {LEAVE_STATUS_LABEL[ev.status] ?? ev.status}
                    </StatusBadge>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </Modal>
    </div>
  );
}
