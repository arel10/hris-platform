"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, apiDownload, ApiError } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import { Alert, EmptyState, PageHeader, StatCard, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconBriefcase,
  IconCalendar,
  IconDownload,
  IconFileText,
  IconRefresh,
  IconSearch,
  IconSliders,
  IconUsers,
} from "@/components/icons";
import type { Department } from "@/lib/types";
import type { Holiday } from "@/lib/attendance-types";
import {
  LEDGER_TYPE_LABEL,
  formatDateTimeShort,
  formatDays,
  type LeaveBalance,
  type LeaveLedgerEntry,
  type LeaveReportResult,
  type LeaveReportRow,
} from "@/lib/leave-types";

interface ActiveEmployeeOpt {
  employee_id: string;
  employee_code: string;
  full_name: string;
  department_name: string;
}

export function LeaveReportsClient({
  canManage,
  canFilterDept,
}: {
  canManage: boolean;
  canFilterDept: boolean;
}) {
  const now = new Date();
  const curYear = now.getFullYear();
  const defaultYearEndTarget = now.getMonth() === 0 ? curYear : curYear + 1;

  const [year, setYear] = useState(curYear);
  const [deptId, setDeptId] = useState("");
  const [q, setQ] = useState("");
  const debouncedQ = useDebouncedValue(q, 250);

  const [depts, setDepts] = useState<Department[]>([]);
  const [allEmployees, setAllEmployees] = useState<ActiveEmployeeOpt[]>([]);
  const [holidays, setHolidays] = useState<Holiday[]>([]);
  const [holidaysLoading, setHolidaysLoading] = useState(false);
  const [res, setRes] = useState<LeaveReportResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [exporting, setExporting] = useState<"xlsx" | "pdf" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  // Modal Buku Besar Mutasi Karyawan (HR / Manager)
  const [ledgerTarget, setLedgerTarget] = useState<{ row: LeaveReportRow; balance: LeaveBalance | null } | null>(null);
  const [ledgerEntries, setLedgerEntries] = useState<LeaveLedgerEntry[]>([]);
  const [ledgerLoading, setLedgerLoading] = useState(false);
  const [ledgerErr, setLedgerErr] = useState<string | null>(null);

  // Modal Penyesuaian Saldo Manual
  const [adjOpen, setAdjOpen] = useState(false);
  const [adjEmpId, setAdjEmpId] = useState("");
  const [adjSearch, setAdjSearch] = useState("");
  const [adjDelta, setAdjDelta] = useState("1");
  const [adjNotes, setAdjNotes] = useState("");
  const [adjBusy, setAdjBusy] = useState(false);
  const [adjErr, setAdjErr] = useState<string | null>(null);

  // Modal Potong Cuti Bersama (memakai allEmployees tak terfilter!)
  const [jlOpen, setJlOpen] = useState(false);
  const [jlHolId, setJlHolId] = useState("");
  const [jlSearch, setJlSearch] = useState("");
  const [jlExcluded, setJlExcluded] = useState<string[]>([]);
  const [jlNotes, setJlNotes] = useState("");
  const [jlBusy, setJlBusy] = useState(false);
  const [jlErr, setJlErr] = useState<string | null>(null);

  // Modal Tutup Tahun
  const [yeOpen, setYeOpen] = useState(false);
  const [yeNewYear, setYeNewYear] = useState(defaultYearEndTarget);
  const [yeConfirmText, setYeConfirmText] = useState("");
  const [yeBusy, setYeBusy] = useState(false);
  const [yeErr, setYeErr] = useState<string | null>(null);

  useEffect(() => {
    if (!canFilterDept) return;
    api<Department[]>("/org/departments?per_page=100")
      .then((r) => setDepts(r.data))
      .catch(() => {});
  }, [canFilterDept]);

  useEffect(() => {
    if (!canManage) return;
    api<ActiveEmployeeOpt[]>("/leaves/balances/candidates")
      .then((r) => setAllEmployees(r.data))
      .catch(() => {});
  }, [canManage]);

  useEffect(() => {
    if (!canManage) return;
    const ctrl = new AbortController();
    setHolidaysLoading(true);
    setHolidays([]);
    api<Holiday[]>(`/attendance/holidays?year=${year}`, { signal: ctrl.signal })
      .then((r) => {
        if (!ctrl.signal.aborted) {
          setHolidays(r.data.filter((h) => h.deducts_annual_leave));
        }
      })
      .catch(() => {})
      .finally(() => {
        if (!ctrl.signal.aborted) setHolidaysLoading(false);
      });
    return () => ctrl.abort();
  }, [canManage, year]);

  const buildQuery = useCallback(
    (extra: Record<string, string> = {}) => {
      const p = new URLSearchParams({ year: String(year), ...extra });
      if (deptId) p.set("department_id", deptId);
      if (debouncedQ.trim()) p.set("q", debouncedQ.trim());
      return p.toString();
    },
    [year, deptId, debouncedQ],
  );

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const { data } = await api<LeaveReportResult>(`/leaves/report?${buildQuery()}`, { signal });
        setRes(data);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat laporan cuti.");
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
      used: rows.reduce((s, r) => s + r.annual_used, 0),
      remaining: rows.reduce((s, r) => s + r.annual_remaining, 0),
      unpaid: rows.reduce((s, r) => s + r.unpaid_days, 0),
    };
  }, [res]);

  const filteredAdjEmps = useMemo(() => {
    const term = adjSearch.trim().toLowerCase();
    if (!term) return allEmployees;
    return allEmployees.filter(
      (e) =>
        e.full_name.toLowerCase().includes(term) ||
        e.employee_code.toLowerCase().includes(term) ||
        e.department_name.toLowerCase().includes(term),
    );
  }, [allEmployees, adjSearch]);

  const filteredJlEmps = useMemo(() => {
    const term = jlSearch.trim().toLowerCase();
    if (!term) return allEmployees;
    return allEmployees.filter(
      (e) =>
        e.full_name.toLowerCase().includes(term) ||
        e.employee_code.toLowerCase().includes(term) ||
        e.department_name.toLowerCase().includes(term),
    );
  }, [allEmployees, jlSearch]);

  async function openEmployeeLedger(row: LeaveReportRow) {
    if (!row.balance_id) return;
    setLedgerTarget({ row, balance: null });
    setLedgerEntries([]);
    setLedgerErr(null);
    setLedgerLoading(true);
    try {
      const { data } = await api<{ balance: LeaveBalance; entries: LeaveLedgerEntry[] }>(
        `/leaves/balances/${row.balance_id}/ledger`,
      );
      setLedgerTarget({ row, balance: data.balance });
      setLedgerEntries(data.entries);
    } catch (e) {
      setLedgerErr(e instanceof ApiError ? e.message : "Gagal memuat buku besar saldo.");
    } finally {
      setLedgerLoading(false);
    }
  }

  async function doExport(format: "xlsx" | "pdf") {
    setExporting(format);
    setError(null);
    try {
      await apiDownload(`/leaves/export?${buildQuery({ format })}`, `rekap-cuti-${year}.${format}`);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengekspor laporan cuti.");
    } finally {
      setExporting(null);
    }
  }

  async function submitAdjust(e: React.FormEvent) {
    e.preventDefault();
    const delta = Number(adjDelta);
    if (!adjEmpId || !Number.isFinite(delta) || delta === 0) {
      setAdjErr("Pilih karyawan dan masukkan nilai penyesuaian yang valid (bukan 0).");
      return;
    }
    if (adjNotes.trim().length < 3) {
      setAdjErr("Alasan penyesuaian saldo minimal 3 karakter.");
      return;
    }
    setAdjBusy(true);
    setAdjErr(null);
    try {
      await api("/leaves/balances/adjust", {
        method: "POST",
        body: { employee_id: adjEmpId, year, delta_days: delta, notes: adjNotes.trim() },
      });
      setAdjOpen(false);
      setAdjNotes("");
      setInfo("Penyesuaian saldo cuti berhasil dicatat pada buku besar mutasi.");
      await load();
    } catch (err) {
      setAdjErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyesuaikan saldo.");
    } finally {
      setAdjBusy(false);
    }
  }

  async function submitJointLeave(e: React.FormEvent) {
    e.preventDefault();
    if (!jlHolId) {
      setJlErr("Pilih hari libur Cuti Bersama terlebih dahulu.");
      return;
    }
    setJlBusy(true);
    setJlErr(null);
    try {
      const { data } = await api<{ holiday_name: string; deducted_count: number; skipped_count: number }>(
        "/leaves/balances/apply-joint-leave",
        {
          method: "POST",
          body: { holiday_id: jlHolId, excluded_employee_ids: jlExcluded, notes: jlNotes.trim() },
        },
      );
      setJlOpen(false);
      setJlExcluded([]);
      setJlNotes("");
      setInfo(
        `Cuti Bersama "${data.holiday_name}" diterapkan: ${data.deducted_count} karyawan terpotong, ${data.skipped_count} dilewati.`,
      );
      await load();
    } catch (err) {
      setJlErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menerapkan potongan Cuti Bersama.");
    } finally {
      setJlBusy(false);
    }
  }

  async function submitYearEnd(e: React.FormEvent) {
    e.preventDefault();
    if (yeConfirmText.trim() !== String(yeNewYear)) {
      setYeErr(`Ketik "${yeNewYear}" untuk mengonfirmasi proses tutup tahun.`);
      return;
    }
    setYeBusy(true);
    setYeErr(null);
    try {
      const { data } = await api<{
        expired_year: number;
        expired_balances: number;
        new_year: number;
        accrued_balances: number;
      }>("/leaves/balances/run-year-end", {
        method: "POST",
        body: { new_year: yeNewYear },
      });
      setYeOpen(false);
      setYeConfirmText("");
      setInfo(
        `Tutup tahun selesai: ${data.expired_balances} saldo tahun ${data.expired_year} dihanguskan, ${data.accrued_balances} saldo tahun ${data.new_year} diinisialisasi.`,
      );
      await load();
    } catch (err) {
      setYeErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menjalankan tutup tahun.");
    } finally {
      setYeBusy(false);
    }
  }

  const rows = res?.rows ?? [];

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Cuti & Approval"
        title="Rekap & Saldo Cuti"
        description="Laporan penggunaan cuti tahunan, sakit, cuti khusus, dan unpaid leave per karyawan beserta pengelolaan saldo HR."
        actions={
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
        }
      />

      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}
      {error && (
        <Alert tone="danger" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <StatCard label="Karyawan aktif" value={String(totals.employees)} hint={`Tahun buku ${year}`} icon={<IconUsers size={18} />} />
        <StatCard label="Cuti tahunan terpakai" value={`${formatDays(totals.used)} hr`} hint="Termasuk potongan cuti bersama" icon={<IconBriefcase size={18} />} />
        <StatCard label="Total sisa saldo" value={`${formatDays(totals.remaining)} hr`} hint="Saldo tersedia saat ini" tone="brand" icon={<IconCalendar size={18} />} />
        <StatCard
          label="Total Unpaid Leave"
          value={`${formatDays(totals.unpaid)} hr`}
          hint="Input prorata potongan gaji"
          tone={totals.unpaid > 0 ? "warning" : "neutral"}
          icon={<IconSliders size={18} />}
        />
      </div>

      <section className="card p-4">
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="relative w-full sm:w-56">
            <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
              <IconSearch size={15} />
            </span>
            <input
              className="input pl-9"
              placeholder="Cari nama atau kode…"
              value={q}
              onChange={(e) => setQ(e.target.value)}
            />
          </div>
          <select aria-label="Tahun" className="input w-28" value={year} onChange={(e) => setYear(Number(e.target.value))}>
            {[curYear - 3, curYear - 2, curYear - 1, curYear, curYear + 1].map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
          {canFilterDept && (
            <select aria-label="Departemen" className="input w-48" value={deptId} onChange={(e) => setDeptId(e.target.value)}>
              <option value="">Semua departemen</option>
              {depts.map((d) => (
                <option key={d.id} value={d.id}>
                  {d.name}
                </option>
              ))}
            </select>
          )}

          {canManage && (
            <div className="flex flex-wrap items-center gap-2 sm:ml-auto">
              <button
                type="button"
                className="btn-secondary btn-sm"
                onClick={() => {
                  setAdjEmpId(allEmployees[0]?.employee_id ?? "");
                  setAdjSearch("");
                  setAdjDelta("1");
                  setAdjNotes("");
                  setAdjErr(null);
                  setAdjOpen(true);
                }}
              >
                Sesuaikan Saldo
              </button>
              <button
                type="button"
                className="btn-secondary btn-sm"
                onClick={() => {
                  setJlHolId(holidays[0]?.id ?? "");
                  setJlSearch("");
                  setJlExcluded([]);
                  setJlNotes("");
                  setJlErr(null);
                  setJlOpen(true);
                }}
              >
                Potong Cuti Bersama
              </button>
              <button
                type="button"
                className="btn-secondary btn-sm"
                onClick={() => {
                  setYeNewYear(defaultYearEndTarget);
                  setYeConfirmText("");
                  setYeErr(null);
                  setYeOpen(true);
                }}
              >
                <IconRefresh size={13} />
                Tutup Tahun
              </button>
            </div>
          )}
        </div>
      </section>

      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[960px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Karyawan</th>
                <th className="th-cell">Departemen</th>
                <th className="th-cell text-right">Hak</th>
                <th className="th-cell text-right">Terpakai</th>
                <th className="th-cell text-right">Menunggu</th>
                <th className="th-cell text-right">Hangus</th>
                <th className="th-cell text-right">Sisa Saldo</th>
                <th className="th-cell text-right">Sakit</th>
                <th className="th-cell text-right">Khusus</th>
                <th className="th-cell text-right">Unpaid</th>
                <th className="th-cell text-right">Mutasi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && rows.length === 0 ? (
                <TableSkeleton cols={11} rows={5} />
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={11} className="table-stack-plain">
                    <EmptyState title="Tidak ada data rekap cuti" description="Ubah filter tahun atau departemen untuk melihat data." />
                  </td>
                </tr>
              ) : (
                rows.map((r) => (
                  <tr key={r.employee_id} className="hover:bg-subtle/40">
                    <td className="td-cell" data-label="Karyawan">
                      <p className="font-medium text-ink">{r.full_name}</p>
                      <p className="text-[11px] text-muted">{r.employee_code}</p>
                    </td>
                    <td className="td-cell text-xs text-muted" data-label="Departemen">
                      {r.department_name || "—"}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums" data-label="Hak">
                      {formatDays(r.annual_entitled)}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums" data-label="Terpakai">
                      {formatDays(r.annual_used)}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums text-amber-700" data-label="Menunggu">
                      {formatDays(r.annual_pending)}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums text-muted" data-label="Hangus">
                      {formatDays(r.annual_expired)}
                    </td>
                    <td className="td-cell text-right" data-label="Sisa Saldo">
                      <span
                        className={`inline-flex rounded-full px-2 py-0.5 font-mono text-xs font-semibold tabular-nums ${
                          r.annual_remaining <= 2 && r.annual_entitled > 0
                            ? "bg-amber-50 text-amber-800"
                            : "bg-emerald-50 text-emerald-700"
                        }`}
                      >
                        {formatDays(r.annual_remaining)} hr
                      </span>
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums" data-label="Sakit">
                      {formatDays(r.sick_days)}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums" data-label="Khusus">
                      {formatDays(r.special_days)}
                    </td>
                    <td
                      className={`td-cell text-right font-mono text-xs tabular-nums ${
                        r.unpaid_days > 0 ? "font-semibold text-red-600" : "text-muted"
                      }`}
                      data-label="Unpaid"
                    >
                      {formatDays(r.unpaid_days)}
                    </td>
                    <td className="td-cell text-right" data-label="Mutasi">
                      {r.balance_id ? (
                        <button
                          type="button"
                          onClick={() => openEmployeeLedger(r)}
                          className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                        >
                          <IconFileText size={13} /> Buku Besar
                        </button>
                      ) : (
                        <span className="text-xs text-faint">—</span>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      {/* Modal Buku Besar Saldo Karyawan */}
      <Modal
        open={ledgerTarget !== null}
        size="lg"
        icon={<IconFileText size={18} />}
        eyebrow={`Buku besar mutasi · ${year}`}
        title={ledgerTarget ? `${ledgerTarget.row.full_name} (${ledgerTarget.row.employee_code})` : ""}
        description={
          ledgerTarget?.balance
            ? `Hak ${formatDays(ledgerTarget.balance.entitled_days)} hr · Terpakai ${formatDays(ledgerTarget.balance.used_days)} hr · Sisa ${formatDays(ledgerTarget.balance.remaining_days)} hr`
            : undefined
        }
        onClose={() => setLedgerTarget(null)}
        footer={
          <button type="button" className="btn-secondary" onClick={() => setLedgerTarget(null)}>
            Tutup
          </button>
        }
      >
        {ledgerLoading ? (
          <div className="space-y-2">
            <div className="skeleton h-12 rounded-xl" />
            <div className="skeleton h-12 rounded-xl" />
          </div>
        ) : ledgerErr ? (
          <Alert tone="danger" onClose={() => setLedgerErr(null)}>
            {ledgerErr}
          </Alert>
        ) : ledgerEntries.length === 0 ? (
          <EmptyState title="Belum ada mutasi saldo" description="Belum ada catatan transaksi saldo tahunan untuk karyawan ini." />
        ) : (
          <ul className="divide-y divide-line">
            {ledgerEntries.map((e) => (
              <li key={e.id} className="flex items-start justify-between gap-3 py-3 text-xs">
                <div className="space-y-0.5">
                  <p className="font-medium text-ink">{LEDGER_TYPE_LABEL[e.entry_type] ?? e.entry_type}</p>
                  <p className="text-muted">{e.notes || "—"}</p>
                  <p className="text-[11px] text-faint">
                    {formatDateTimeShort(e.created_at)} · Oleh {e.created_by_name || "Sistem"}
                  </p>
                </div>
                <span
                  className={`shrink-0 font-mono text-sm font-semibold tabular-nums ${
                    e.delta_days >= 0 ? "text-emerald-700" : "text-red-600"
                  }`}
                >
                  {e.delta_days > 0 ? `+${formatDays(e.delta_days)}` : formatDays(e.delta_days)} hr
                </span>
              </li>
            ))}
          </ul>
        )}
      </Modal>

      {/* Modal Penyesuaian Saldo (memakai seluruh karyawan aktif, bebas filter tabel) */}
      <Modal
        open={adjOpen}
        size="sm"
        eyebrow="Manajemen saldo HR"
        title="Penyesuaian Saldo Cuti Tahunan"
        description={`Menambah (+) atau mengurangi (-) hak cuti tahun ${year} dengan jejak permanen di buku besar mutasi.`}
        onClose={() => !adjBusy && setAdjOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={adjBusy} onClick={() => setAdjOpen(false)}>
              Batal
            </button>
            <button type="submit" form="adj-bal-form" className="btn-accent" disabled={adjBusy}>
              {adjBusy ? "Menyimpan…" : "Simpan Penyesuaian"}
            </button>
          </>
        }
      >
        <form id="adj-bal-form" onSubmit={submitAdjust} className="space-y-3">
          <FormError message={adjErr} />
          <div>
            <label className="label" htmlFor="adj-search">
              Cari karyawan
            </label>
            <input
              id="adj-search"
              className="input"
              placeholder="Filter nama / kode karyawan…"
              value={adjSearch}
              onChange={(e) => setAdjSearch(e.target.value)}
            />
          </div>
          <div>
            <label className="label" htmlFor="adj-emp">
              Karyawan <span className="text-red-600">*</span>
            </label>
            <select id="adj-emp" className="input" value={adjEmpId} onChange={(e) => setAdjEmpId(e.target.value)} required>
              <option value="">Pilih karyawan…</option>
              {filteredAdjEmps.map((e) => (
                <option key={e.employee_id} value={e.employee_id}>
                  {e.full_name} ({e.employee_code} · {e.department_name || "—"})
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="label" htmlFor="adj-delta">
              Perubahan hari (+/-) <span className="text-red-600">*</span>
            </label>
            <input
              id="adj-delta"
              type="number"
              step="0.5"
              min="-60"
              max="60"
              className="input font-mono"
              value={adjDelta}
              onChange={(e) => setAdjDelta(e.target.value)}
              required
            />
          </div>
          <div>
            <label className="label" htmlFor="adj-notes">
              Alasan penyesuaian <span className="text-red-600">*</span>
            </label>
            <textarea
              id="adj-notes"
              rows={2}
              className="input h-auto py-2"
              placeholder="Contoh: Koreksi masa kerja / kompensasi hari libur"
              value={adjNotes}
              onChange={(e) => setAdjNotes(e.target.value)}
              required
            />
          </div>
        </form>
      </Modal>

      {/* Modal Potongan Cuti Bersama (seluruh karyawan aktif + filter pencarian pengecualian) */}
      <Modal
        open={jlOpen}
        size="md"
        eyebrow="Cuti bersama"
        title="Terapkan Potongan Cuti Bersama"
        description="Memotong 1 hari cuti tahunan secara idempoten untuk SELURUH karyawan aktif perusahaan, kecuali karyawan yang dicentang di bawah."
        onClose={() => !jlBusy && setJlOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={jlBusy} onClick={() => setJlOpen(false)}>
              Batal
            </button>
            <button
              type="submit"
              form="jl-form"
              className="btn-accent"
              disabled={jlBusy || holidaysLoading || holidays.length === 0}
            >
              {jlBusy ? "Memproses…" : "Terapkan Potongan"}
            </button>
          </>
        }
      >
        <form id="jl-form" onSubmit={submitJointLeave} className="space-y-4">
          <FormError message={jlErr} />
          <Alert tone="warning">
            Berlaku bagi seluruh <strong>{allEmployees.length} karyawan aktif</strong> di perusahaan (tidak terpengaruh filter tabel).
            {jlExcluded.length > 0 ? ` Saat ini ${jlExcluded.length} karyawan dikecualikan.` : ""}
          </Alert>
          {holidaysLoading ? (
            <div className="skeleton h-12 rounded-xl" />
          ) : holidays.length === 0 ? (
            <Alert tone="info">
              Belum ada hari libur tahun {year} bertanda <strong>Potong Cuti Tahunan</strong>. Tambahkan terlebih dahulu di menu{" "}
              <strong>Jadwal &amp; Libur</strong>.
            </Alert>
          ) : (
            <>
              <div>
                <label className="label" htmlFor="jl-hol">
                  Pilih tanggal Cuti Bersama <span className="text-red-600">*</span>
                </label>
                <select id="jl-hol" className="input" value={jlHolId} onChange={(e) => setJlHolId(e.target.value)} required>
                  {holidays.map((h) => (
                    <option key={h.id} value={h.id}>
                      {h.holiday_date} — {h.name}
                    </option>
                  ))}
                </select>
              </div>
              <div className="space-y-2">
                <label className="label" htmlFor="jl-search">
                  Pengecualian (karyawan yang tetap bekerja)
                </label>
                <input
                  id="jl-search"
                  className="input"
                  placeholder="Cari karyawan untuk dikecualikan…"
                  value={jlSearch}
                  onChange={(e) => setJlSearch(e.target.value)}
                />
                <div className="max-h-44 space-y-1.5 overflow-y-auto rounded-xl border border-line bg-subtle/30 p-3 text-xs">
                  {filteredJlEmps.map((e) => {
                    const checked = jlExcluded.includes(e.employee_id);
                    return (
                      <label key={e.employee_id} className="flex cursor-pointer items-center gap-2">
                        <input
                          type="checkbox"
                          checked={checked}
                          onChange={(ev) =>
                            setJlExcluded((prev) =>
                              ev.target.checked ? [...prev, e.employee_id] : prev.filter((id) => id !== e.employee_id),
                            )
                          }
                        />
                        <span className="font-medium text-ink">{e.full_name}</span>
                        <span className="text-muted">
                          ({e.employee_code}
                          {e.department_name ? ` · ${e.department_name}` : ""})
                        </span>
                      </label>
                    );
                  })}
                </div>
              </div>
              <div>
                <label className="label" htmlFor="jl-notes">
                  Catatan tambahan (opsional)
                </label>
                <input
                  id="jl-notes"
                  className="input"
                  placeholder="Contoh: SKB 3 Menteri"
                  value={jlNotes}
                  onChange={(e) => setJlNotes(e.target.value)}
                />
              </div>
            </>
          )}
        </form>
      </Modal>

      {/* Modal Tutup Tahun (Berisiko Tinggi -> konfirmasi ketik tahun + btn-danger) */}
      <Modal
        open={yeOpen}
        size="sm"
        eyebrow="Tindakan permanen · No carry-over"
        title="Proses Tutup Tahun Saldo Cuti"
        description="Sisa saldo cuti tahunan tahun sebelumnya akan dicatat HANGUS (EXPIRED) secara permanen dan jatah tahun baru akan diinisialisasi (ACCRUAL)."
        onClose={() => !yeBusy && setYeOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={yeBusy} onClick={() => setYeOpen(false)}>
              Batal
            </button>
            <button
              type="submit"
              form="ye-form"
              className="btn-danger"
              disabled={yeBusy || yeConfirmText.trim() !== String(yeNewYear)}
            >
              {yeBusy ? "Memproses…" : "Hanguskan & Tutup Tahun"}
            </button>
          </>
        }
      >
        <form id="ye-form" onSubmit={submitYearEnd} className="space-y-3">
          <FormError message={yeErr} />
          <div>
            <label className="label" htmlFor="ye-year">
              Tahun buku baru
            </label>
            <input
              id="ye-year"
              type="number"
              min={2020}
              max={2100}
              className="input font-mono"
              value={yeNewYear}
              onChange={(e) => {
                setYeNewYear(Number(e.target.value));
                setYeConfirmText("");
              }}
              required
            />
            <p className="mt-1 text-xs text-muted">
              Akan menghanguskan seluruh sisa saldo tahun <strong>{yeNewYear - 1}</strong> dan mengakrual jatah tahun{" "}
              <strong>{yeNewYear}</strong>.
            </p>
          </div>
          <div>
            <label className="label" htmlFor="ye-confirm">
              Ketik <strong className="font-mono text-ink">{yeNewYear}</strong> untuk konfirmasi
            </label>
            <input
              id="ye-confirm"
              className="input font-mono"
              placeholder={String(yeNewYear)}
              value={yeConfirmText}
              onChange={(e) => setYeConfirmText(e.target.value)}
              required
            />
          </div>
        </form>
      </Modal>
    </div>
  );
}
