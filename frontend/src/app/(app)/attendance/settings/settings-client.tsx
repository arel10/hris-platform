"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, EmptyState, PageHeader, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import { IconCalendar, IconClock, IconPencil, IconPlus, IconRefresh, IconTrash } from "@/components/icons";
import {
  DAY_NAMES,
  HOLIDAY_TYPE_LABEL,
  type Holiday,
  type HolidayType,
  type SyncHolidaysResult,
  type WorkSchedule,
} from "@/lib/attendance-types";

type Tab = "schedules" | "holidays";

const EMPTY_SCHED = {
  name: "",
  work_days: [1, 2, 3, 4, 5],
  start_time: "08:00",
  end_time: "17:00",
  break_minutes: 60,
  late_tolerance_minutes: 15,
  is_default: false,
  is_active: true,
};

export function SettingsClient() {
  const [tab, setTab] = useState<Tab>("schedules");
  const [schedules, setSchedules] = useState<WorkSchedule[]>([]);
  const [holidays, setHolidays] = useState<Holiday[]>([]);
  const [year, setYear] = useState<number>(() => new Date().getFullYear());
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  // Modal jadwal kerja
  const [schedModal, setSchedModal] = useState<{ open: boolean; editId: string | null }>({
    open: false,
    editId: null,
  });
  const [schedForm, setSchedForm] = useState(EMPTY_SCHED);

  // Modal hari libur
  const [holModal, setHolModal] = useState(false);
  const [holForm, setHolForm] = useState<{
    holiday_date: string;
    name: string;
    holiday_type: HolidayType;
    deducts_annual_leave: boolean;
  }>({
    holiday_date: "",
    name: "",
    holiday_type: "NATIONAL",
    deducts_annual_leave: false,
  });

  const [deleteHol, setDeleteHol] = useState<Holiday | null>(null);
  const [busy, setBusy] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [modalErr, setModalErr] = useState<string | null>(null);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const [s, h] = await Promise.all([
          api<WorkSchedule[]>("/attendance/schedules", { signal }),
          api<Holiday[]>(`/attendance/holidays?year=${year}`, { signal }),
        ]);
        setSchedules(s.data);
        setHolidays(h.data);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat pengaturan kehadiran.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [year],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  function openNewSchedule() {
    setSchedForm(EMPTY_SCHED);
    setModalErr(null);
    setSchedModal({ open: true, editId: null });
  }

  function openEditSchedule(s: WorkSchedule) {
    setSchedForm({
      name: s.name,
      work_days: [...s.work_days],
      start_time: s.start_time,
      end_time: s.end_time,
      break_minutes: s.break_minutes,
      late_tolerance_minutes: s.late_tolerance_minutes,
      is_default: s.is_default,
      is_active: s.is_active,
    });
    setModalErr(null);
    setSchedModal({ open: true, editId: s.id });
  }

  function toggleWorkDay(day: number) {
    setSchedForm((f) => {
      const exists = f.work_days.includes(day);
      const next = exists ? f.work_days.filter((d) => d !== day) : [...f.work_days, day].sort((a, b) => a - b);
      return { ...f, work_days: next };
    });
  }

  async function saveSchedule(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      const id = schedModal.editId;
      await api(id ? `/attendance/schedules/${id}` : "/attendance/schedules", {
        method: id ? "PATCH" : "POST",
        body: schedForm,
      });
      setSchedModal({ open: false, editId: null });
      setInfo(`Jadwal kerja berhasil ${id ? "diperbarui" : "ditambahkan"}.`);
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan jadwal.");
    } finally {
      setBusy(false);
    }
  }

  async function saveHoliday(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      await api("/attendance/holidays", { method: "POST", body: holForm });
      setHolModal(false);
      setHolForm({ holiday_date: "", name: "", holiday_type: "NATIONAL", deducts_annual_leave: false });
      setInfo("Hari libur berhasil ditambahkan.");
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan hari libur.");
    } finally {
      setBusy(false);
    }
  }

  async function confirmDeleteHoliday() {
    if (!deleteHol) return;
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      await api(`/attendance/holidays/${deleteHol.id}`, { method: "DELETE" });
      setDeleteHol(null);
      setInfo("Hari libur berhasil dihapus.");
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal menghapus hari libur.");
    } finally {
      setBusy(false);
    }
  }

  async function syncGoogleHolidays() {
    setSyncing(true);
    setError(null);
    setInfo(null);
    try {
      const res = await api<SyncHolidaysResult>("/attendance/holidays/sync", {
        method: "POST",
        body: { year },
      });
      const r = res.data;
      setHolidays(r.holidays);
      setInfo(
        r.created > 0
          ? `Sinkronisasi Google Calendar ${r.year} selesai: ${r.created} tanggal merah baru ditambahkan (${r.skipped} sudah terdaftar).`
          : `Kalender hari libur ${r.year} sudah mutakhir (${r.fetched} tanggal merah nasional & cuti bersama diperiksa).`,
      );
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal menyinkronkan hari libur dari Google Calendar.");
    } finally {
      setSyncing(false);
    }
  }

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Kehadiran · Konfigurasi"
        title="Jadwal Kerja & Hari Libur"
        description="Atur jam kerja standar, toleransi keterlambatan, dan kalender hari libur nasional/perusahaan sebagai acuan keterlambatan & lembur PP 35/2021."
        actions={
          tab === "schedules" ? (
            <button type="button" className="btn-primary btn-sm" onClick={openNewSchedule}>
              <IconPlus size={15} />
              Tambah jadwal
            </button>
          ) : (
            <div className="flex flex-wrap items-center gap-2">
              <button
                type="button"
                className="btn-secondary btn-sm"
                disabled={syncing}
                onClick={syncGoogleHolidays}
              >
                <IconRefresh size={14} className={syncing ? "animate-spin" : ""} />
                {syncing ? `Menyinkronkan ${year}…` : `Sinkron Google Calendar (${year})`}
              </button>
              <button
                type="button"
                className="btn-primary btn-sm"
                onClick={() => {
                  setModalErr(null);
                  setHolModal(true);
                }}
              >
                <IconPlus size={15} />
                Tambah hari libur
              </button>
            </div>
          )
        }
      />

      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}
      {error && (
        <Alert tone="danger" title="Terjadi kesalahan" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <section className="card p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex rounded-lg border border-line bg-subtle p-1" role="tablist">
            <button
              type="button"
              role="tab"
              aria-selected={tab === "schedules"}
              onClick={() => setTab("schedules")}
              className={`tab-btn ${tab === "schedules" ? "tab-btn-active" : ""}`}
            >
              <IconClock size={15} />
              Jadwal Kerja
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={tab === "holidays"}
              onClick={() => setTab("holidays")}
              className={`tab-btn ${tab === "holidays" ? "tab-btn-active" : ""}`}
            >
              <IconCalendar size={15} />
              Hari Libur
            </button>
          </div>

          {tab === "holidays" && (
            <div className="flex items-center gap-2">
              <label htmlFor="hol-year" className="text-xs font-medium text-muted">
                Tahun:
              </label>
              <select
                id="hol-year"
                className="input w-28 font-mono"
                value={year}
                onChange={(e) => setYear(Number(e.target.value))}
              >
                {[year - 1, year, year + 1].map((y) => (
                  <option key={y} value={y}>
                    {y}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>
      </section>

      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          {tab === "schedules" ? (
            <table className="table-stack w-full min-w-[780px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Nama Jadwal</th>
                  <th className="th-cell">Hari Kerja</th>
                  <th className="th-cell">Jam Kerja</th>
                  <th className="th-cell">Istirahat / Toleransi</th>
                  <th className="th-cell">Status</th>
                  <th className="th-cell text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && schedules.length === 0 ? (
                  <TableSkeleton cols={6} rows={3} />
                ) : schedules.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="table-stack-plain">
                      <EmptyState icon={<IconClock size={22} />} title="Belum ada jadwal kerja" />
                    </td>
                  </tr>
                ) : (
                  schedules.map((s) => (
                    <tr key={s.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Nama Jadwal">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-medium text-ink">{s.name}</span>
                          {s.is_default && <span className="badge-brand">Default</span>}
                        </div>
                      </td>
                      <td className="td-cell" data-label="Hari Kerja">
                        <div className="flex flex-wrap gap-1">
                          {s.work_days.map((d) => (
                            <span key={d} className="badge-neutral text-[11px]">
                              {DAY_NAMES[d] ?? d}
                            </span>
                          ))}
                        </div>
                      </td>
                      <td className="td-cell font-mono text-[13px] tabular-nums" data-label="Jam Kerja">
                        {s.start_time} – {s.end_time}
                      </td>
                      <td className="td-cell text-muted" data-label="Istirahat / Toleransi">
                        {s.break_minutes} mnt / +{s.late_tolerance_minutes} mnt
                      </td>
                      <td className="td-cell" data-label="Status">
                        <StatusBadge tone={s.is_active ? "success" : "neutral"} dot>
                          {s.is_active ? "Aktif" : "Nonaktif"}
                        </StatusBadge>
                      </td>
                      <td className="td-cell text-right" data-label="Aksi">
                        <button
                          type="button"
                          onClick={() => openEditSchedule(s)}
                          className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                        >
                          <IconPencil size={13} /> Ubah
                        </button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          ) : (
            <table className="table-stack w-full min-w-[720px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Tanggal</th>
                  <th className="th-cell">Keterangan Hari Libur</th>
                  <th className="th-cell">Kategori</th>
                  <th className="th-cell">Potong Cuti Tahunan</th>
                  <th className="th-cell text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && holidays.length === 0 ? (
                  <TableSkeleton cols={5} rows={4} />
                ) : holidays.length === 0 ? (
                  <tr>
                    <td colSpan={5} className="table-stack-plain">
                      <EmptyState
                        icon={<IconCalendar size={22} />}
                        title={`Belum ada hari libur di tahun ${year}`}
                        description="Sinkronkan tanggal merah resmi & cuti bersama dari Google Calendar atau tambahkan secara manual."
                        action={
                          <button
                            type="button"
                            className="btn-secondary btn-sm"
                            disabled={syncing}
                            onClick={syncGoogleHolidays}
                          >
                            <IconRefresh size={14} className={syncing ? "animate-spin" : ""} />
                            {syncing ? "Menyinkronkan…" : `Sinkron Google Calendar (${year})`}
                          </button>
                        }
                      />
                    </td>
                  </tr>
                ) : (
                  holidays.map((h) => (
                    <tr key={h.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell font-mono text-[13px] font-medium text-ink" data-label="Tanggal">
                        {h.holiday_date}
                      </td>
                      <td className="td-cell font-medium text-ink" data-label="Keterangan">
                        {h.name}
                      </td>
                      <td className="td-cell" data-label="Kategori">
                        <span className="badge-info">{HOLIDAY_TYPE_LABEL[h.holiday_type] ?? h.holiday_type}</span>
                      </td>
                      <td className="td-cell" data-label="Potong Cuti">
                        {h.deducts_annual_leave ? (
                          <span className="badge-warning">Ya (potong saldo)</span>
                        ) : (
                          <span className="text-muted">Tidak</span>
                        )}
                      </td>
                      <td className="td-cell text-right" data-label="Aksi">
                        <button
                          type="button"
                          onClick={() => setDeleteHol(h)}
                          className="inline-flex items-center gap-1 text-xs font-medium text-red-600 hover:underline underline-offset-4"
                        >
                          <IconTrash size={13} /> Hapus
                        </button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>
      </section>

      {/* Modal Tambah / Ubah Jadwal Kerja */}
      <Modal
        open={schedModal.open}
        size="md"
        icon={<IconClock size={18} />}
        title={schedModal.editId ? "Ubah jadwal kerja" : "Tambah jadwal kerja"}
        description="Tentukan hari kerja, jam masuk/pulang, durasi istirahat, dan batas toleransi keterlambatan."
        onClose={() => !busy && setSchedModal({ open: false, editId: null })}
        footer={
          <>
            <button
              type="button"
              className="btn-secondary"
              disabled={busy}
              onClick={() => setSchedModal({ open: false, editId: null })}
            >
              Batal
            </button>
            <button type="submit" form="sched-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan jadwal"}
            </button>
          </>
        }
      >
        <form id="sched-form" onSubmit={saveSchedule} className="space-y-4">
          <div>
            <label className="label" htmlFor="sc-name">
              Nama jadwal *
            </label>
            <input
              id="sc-name"
              required
              className="input"
              placeholder="Regular Mon-Fri 08:00-17:00"
              value={schedForm.name}
              onChange={(e) => setSchedForm({ ...schedForm, name: e.target.value })}
            />
          </div>

          <div>
            <span className="label">Hari kerja *</span>
            <div className="flex flex-wrap gap-1.5">
              {[1, 2, 3, 4, 5, 6, 7].map((d) => {
                const on = schedForm.work_days.includes(d);
                return (
                  <button
                    key={d}
                    type="button"
                    onClick={() => toggleWorkDay(d)}
                    className={`rounded-lg border px-3 py-1.5 text-xs font-medium transition ${
                      on
                        ? "border-ink bg-ink text-white"
                        : "border-line bg-surface text-muted hover:border-line-strong hover:text-ink"
                    }`}
                  >
                    {DAY_NAMES[d]}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="sc-start">
                Jam masuk *
              </label>
              <input
                id="sc-start"
                type="time"
                required
                className="input font-mono"
                value={schedForm.start_time}
                onChange={(e) => setSchedForm({ ...schedForm, start_time: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="sc-end">
                Jam pulang *
              </label>
              <input
                id="sc-end"
                type="time"
                required
                className="input font-mono"
                value={schedForm.end_time}
                onChange={(e) => setSchedForm({ ...schedForm, end_time: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="sc-break">
                Istirahat (menit) *
              </label>
              <input
                id="sc-break"
                type="number"
                min={0}
                max={240}
                required
                className="input font-mono"
                value={schedForm.break_minutes}
                onChange={(e) => setSchedForm({ ...schedForm, break_minutes: Number(e.target.value) })}
              />
            </div>
            <div>
              <label className="label" htmlFor="sc-tol">
                Toleransi telat (menit) *
              </label>
              <input
                id="sc-tol"
                type="number"
                min={0}
                max={180}
                required
                className="input font-mono"
                value={schedForm.late_tolerance_minutes}
                onChange={(e) => setSchedForm({ ...schedForm, late_tolerance_minutes: Number(e.target.value) })}
              />
            </div>
          </div>

          <div className="flex flex-wrap gap-4 pt-1">
            <label className="flex items-center gap-2 text-sm text-ink">
              <input
                type="checkbox"
                className="h-4 w-4 accent-brand"
                checked={schedForm.is_default}
                onChange={(e) => setSchedForm({ ...schedForm, is_default: e.target.checked })}
              />
              <span>Jadikan jadwal default perusahaan</span>
            </label>
            {schedModal.editId && (
              <label className="flex items-center gap-2 text-sm text-ink">
                <input
                  type="checkbox"
                  className="h-4 w-4 accent-brand"
                  checked={schedForm.is_active}
                  onChange={(e) => setSchedForm({ ...schedForm, is_active: e.target.checked })}
                />
                <span>Jadwal aktif</span>
              </label>
            )}
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>

      {/* Modal Tambah Hari Libur */}
      <Modal
        open={holModal}
        size="sm"
        icon={<IconCalendar size={18} />}
        title="Tambah hari libur"
        onClose={() => !busy && setHolModal(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setHolModal(false)}>
              Batal
            </button>
            <button type="submit" form="hol-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan hari libur"}
            </button>
          </>
        }
      >
        <form id="hol-form" onSubmit={saveHoliday} className="space-y-4">
          <div>
            <label className="label" htmlFor="hl-date">
              Tanggal *
            </label>
            <input
              id="hl-date"
              type="date"
              required
              className="input"
              value={holForm.holiday_date}
              onChange={(e) => setHolForm({ ...holForm, holiday_date: e.target.value })}
            />
          </div>
          <div>
            <label className="label" htmlFor="hl-name">
              Nama hari libur *
            </label>
            <input
              id="hl-name"
              required
              className="input"
              placeholder="Hari Kemerdekaan RI"
              value={holForm.name}
              onChange={(e) => setHolForm({ ...holForm, name: e.target.value })}
            />
          </div>
          <div>
            <label className="label" htmlFor="hl-type">
              Kategori *
            </label>
            <select
              id="hl-type"
              className="input"
              value={holForm.holiday_type}
              onChange={(e) => setHolForm({ ...holForm, holiday_type: e.target.value as HolidayType })}
            >
              <option value="NATIONAL">Libur Nasional</option>
              <option value="JOINT_LEAVE">Cuti Bersama</option>
              <option value="COMPANY">Libur Perusahaan</option>
            </select>
          </div>
          <label className="flex items-center gap-2 text-sm text-ink">
            <input
              type="checkbox"
              className="h-4 w-4 accent-brand"
              checked={holForm.deducts_annual_leave}
              onChange={(e) => setHolForm({ ...holForm, deducts_annual_leave: e.target.checked })}
            />
            <span>Memotong saldo cuti tahunan (Cuti Bersama)</span>
          </label>
          <FormError message={modalErr} />
        </form>
      </Modal>

      {/* Modal Hapus Hari Libur */}
      <Modal
        open={deleteHol !== null}
        size="sm"
        icon={<IconTrash size={18} />}
        title="Hapus hari libur?"
        description={deleteHol ? `${deleteHol.holiday_date} · ${deleteHol.name}` : undefined}
        onClose={() => !busy && setDeleteHol(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setDeleteHol(null)}>
              Batal
            </button>
            <button type="button" className="btn-danger" disabled={busy} onClick={confirmDeleteHoliday}>
              {busy ? "Menghapus…" : "Ya, hapus"}
            </button>
          </>
        }
      >
        <p className="text-[13px] text-muted">
          Tanggal ini akan kembali dihitung sebagai hari kerja normal (bila jatuh pada hari kerja jadwal).
        </p>
      </Modal>
    </div>
  );
}
