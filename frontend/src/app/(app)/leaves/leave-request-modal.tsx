"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { api, apiForm, ApiError } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import { IconCalendar, IconUpload } from "@/components/icons";
import {
  DAY_PORTION_LABEL,
  estimateWorkdays,
  formatDays,
  type DayPortion,
  type LeaveBalance,
  type LeaveRequest,
  type LeaveType,
} from "@/lib/leave-types";
import type { Holiday } from "@/lib/attendance-types";

interface Props {
  open: boolean;
  leaveTypes: LeaveType[];
  workDays: number[];
  myEmployeeId: string | null;
  revising: LeaveRequest | null;
  onClose: () => void;
  onSaved: (req: LeaveRequest, wasRevision: boolean) => void;
}

export function LeaveRequestModal({
  open,
  leaveTypes,
  workDays,
  myEmployeeId,
  revising,
  onClose,
  onSaved,
}: Props) {
  const selectableTypes = useMemo(() => {
    const active = leaveTypes.filter((t) => t.is_active);
    if (revising && !active.some((t) => t.id === revising.leave_type_id)) {
      const existing = leaveTypes.find((t) => t.id === revising.leave_type_id);
      if (existing) return [existing, ...active];
    }
    return active;
  }, [leaveTypes, revising]);

  const [leaveTypeId, setLeaveTypeId] = useState("");
  const [startDate, setStartDate] = useState(() => localDateISO(0));
  const [endDate, setEndDate] = useState(() => localDateISO(0));
  const [dayPortion, setDayPortion] = useState<DayPortion>("FULL");
  const [reason, setReason] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [holidaySet, setHolidaySet] = useState<Set<string>>(() => new Set());
  const [yearBalance, setYearBalance] = useState<LeaveBalance | null>(null);
  const fileRef = useRef<HTMLInputElement>(null);

  // Inisialisasi hanya saat modal dibuka atau target revisi berubah (tidak mereset saat parent re-render).
  useEffect(() => {
    if (!open) return;
    setErr(null);
    setFile(null);
    if (fileRef.current) fileRef.current.value = "";
    if (revising) {
      setLeaveTypeId(revising.leave_type_id);
      setStartDate(revising.start_date);
      setEndDate(revising.end_date);
      setDayPortion(revising.day_portion);
      setReason(revising.reason);
    } else {
      const firstActive = leaveTypes.find((t) => t.is_active)?.id ?? "";
      setLeaveTypeId(firstActive);
      const def = localDateISO(0);
      setStartDate(def);
      setEndDate(def);
      setDayPortion("FULL");
      setReason("");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, revising?.id]);

  // Muat daftar hari libur dinamis untuk seluruh tahun yang tercakup oleh [startDate, endDate].
  const startYear = Number(startDate.slice(0, 4)) || new Date().getFullYear();
  const endYear = Number(endDate.slice(0, 4)) || startYear;
  useEffect(() => {
    if (!open) return;
    const ctrl = new AbortController();
    const years = startYear === endYear ? [startYear] : [startYear, endYear];
    Promise.all(
      years.map((y) =>
        api<Holiday[]>(`/attendance/holidays?year=${y}`, { signal: ctrl.signal }).catch(() => ({
          data: [] as Holiday[],
        })),
      ),
    ).then((results) => {
      if (ctrl.signal.aborted) return;
      const s = new Set<string>();
      for (const r of results) {
        for (const h of r.data) s.add(h.holiday_date);
      }
      setHolidaySet(s);
    });
    return () => ctrl.abort();
  }, [open, startYear, endYear]);

  // Muat saldo tahunan yang tepat sesuai tahun tanggal mulai cuti.
  useEffect(() => {
    if (!open || !myEmployeeId) return;
    const ctrl = new AbortController();
    api<LeaveBalance[]>(`/leaves/balances?year=${startYear}&employee_id=${myEmployeeId}`, { signal: ctrl.signal })
      .then(({ data }) => {
        if (ctrl.signal.aborted) return;
        setYearBalance(data.find((b) => b.leave_type_code === "ANNUAL") ?? data[0] ?? null);
      })
      .catch(() => {
        if (!ctrl.signal.aborted) setYearBalance(null);
      });
    return () => ctrl.abort();
  }, [open, myEmployeeId, startYear]);

  const selectedType = useMemo(
    () => leaveTypes.find((t) => t.id === leaveTypeId) ?? null,
    [leaveTypes, leaveTypeId],
  );

  useEffect(() => {
    if (selectedType && !selectedType.allow_half_day && dayPortion !== "FULL") {
      setDayPortion("FULL");
    }
  }, [selectedType, dayPortion]);

  useEffect(() => {
    if (dayPortion !== "FULL" && startDate && endDate !== startDate) {
      setEndDate(startDate);
    }
  }, [dayPortion, startDate, endDate]);

  const estDays = useMemo(() => {
    if (!selectedType) return 0;
    return estimateWorkdays(startDate, endDate, dayPortion, selectedType.count_calendar_days, holidaySet, workDays);
  }, [selectedType, startDate, endDate, dayPortion, holidaySet, workDays]);

  const crossYearAnnual = Boolean(selectedType?.deducts_annual_balance && startYear !== endYear);
  const exceedsSpecialQuota = Boolean(
    selectedType &&
      !selectedType.deducts_annual_balance &&
      selectedType.default_annual_quota > 0 &&
      estDays > selectedType.default_annual_quota,
  );

  const needsAttachment = Boolean(
    selectedType &&
      selectedType.requires_attachment &&
      estDays > selectedType.attachment_after_days &&
      !(revising && revising.has_attachment),
  );

  const availableAfter = useMemo(() => {
    if (!selectedType?.deducts_annual_balance || !yearBalance) return null;
    const sameYearRev = revising && revising.deducts_annual_balance && Number(revising.start_date.slice(0, 4)) === startYear;
    const base = yearBalance.remaining_days + (sameYearRev ? revising.total_working_days : 0);
    return Math.round((base - estDays) * 100) / 100;
  }, [selectedType, yearBalance, revising, startYear, estDays]);

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    if (!leaveTypeId) {
      setErr("Pilih jenis cuti terlebih dahulu.");
      return;
    }
    if (endDate < startDate) {
      setErr("Tanggal selesai harus sama atau setelah tanggal mulai.");
      return;
    }
    if (crossYearAnnual) {
      setErr("Pengajuan cuti tahunan lintas tahun harap dipisah menjadi dua pengajuan per tahun buku.");
      return;
    }
    if (estDays <= 0) {
      setErr("Rentang tanggal terpilih tidak mengandung hari kerja aktif.");
      return;
    }
    if (exceedsSpecialQuota && selectedType) {
      setErr(
        `Durasi maksimal untuk ${selectedType.name} adalah ${formatDays(selectedType.default_annual_quota)} hari.`,
      );
      return;
    }
    if (needsAttachment && !file) {
      setErr(
        selectedType && selectedType.attachment_after_days > 0
          ? `${selectedType.name} lebih dari ${selectedType.attachment_after_days} hari wajib melampirkan bukti (PDF/JPG/PNG).`
          : "Jenis cuti ini wajib melampirkan dokumen pendukung (PDF/JPG/PNG).",
      );
      return;
    }
    if (file && file.size > 5 * 1024 * 1024) {
      setErr("Ukuran lampiran maksimal 5 MB.");
      return;
    }
    if (reason.trim().length < 5) {
      setErr("Alasan pengajuan minimal 5 karakter.");
      return;
    }

    setBusy(true);
    setErr(null);
    try {
      const endpoint = revising ? `/leaves/requests/${revising.id}/revise` : "/leaves/requests";
      let saved: LeaveRequest;
      if (file) {
        const fd = new FormData();
        fd.append("leave_type_id", leaveTypeId);
        fd.append("start_date", startDate);
        fd.append("end_date", endDate);
        fd.append("day_portion", dayPortion);
        fd.append("reason", reason.trim());
        fd.append("attachment", file);
        const res = await apiForm<LeaveRequest>(endpoint, fd);
        saved = res.data;
      } else {
        const res = await api<LeaveRequest>(endpoint, {
          method: "POST",
          body: {
            leave_type_id: leaveTypeId,
            start_date: startDate,
            end_date: endDate,
            day_portion: dayPortion,
            reason: reason.trim(),
          },
        });
        saved = res.data;
      }
      onSaved(saved, Boolean(revising));
    } catch (e) {
      setErr(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal mengirim pengajuan cuti.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      open={open}
      size="lg"
      icon={<IconCalendar size={18} />}
      eyebrow={revising ? "Revisi pengajuan cuti" : "Pengajuan baru"}
      title={revising ? "Revisi Pengajuan Cuti / Izin" : "Ajukan Cuti / Izin"}
      description={
        revising
          ? "Pengajuan lama akan dibatalkan secara otomatis dan tersimpan sebagai jejak revisi tanpa menghapus histori."
          : "Hari kerja dihitung otomatis sesuai jadwal kerja perusahaan & hari libur nasional, lalu diarahkan ke Atasan dan HR."
      }
      onClose={() => !busy && onClose()}
      footer={
        <>
          <button type="button" className="btn-secondary" disabled={busy} onClick={onClose}>
            Batal
          </button>
          <button type="submit" form="leave-req-form" className="btn-accent" disabled={busy}>
            {busy ? "Menyimpan…" : revising ? "Kirim Revisi" : "Kirim Pengajuan"}
          </button>
        </>
      }
    >
      <form id="leave-req-form" onSubmit={handleSubmit} className="space-y-4">
        <FormError message={err} />

        <div>
          <label className="label" htmlFor="lr-type">
            Jenis cuti / izin <span className="text-red-600">*</span>
          </label>
          <select
            id="lr-type"
            className="input"
            value={leaveTypeId}
            onChange={(e) => setLeaveTypeId(e.target.value)}
            required
          >
            <option value="">Pilih jenis cuti…</option>
            {selectableTypes.map((lt) => (
              <option key={lt.id} value={lt.id}>
                {lt.name}{" "}
                {lt.deducts_annual_balance
                  ? "(Potong cuti tahunan)"
                  : lt.default_annual_quota > 0
                    ? `(Maks ${formatDays(lt.default_annual_quota)} hr)`
                    : lt.is_paid
                      ? "(Berbayar)"
                      : "(Tidak dibayar)"}
              </option>
            ))}
          </select>
          {selectedType?.description && <p className="mt-1 text-xs text-muted">{selectedType.description}</p>}
        </div>

        <div className="grid gap-3 sm:grid-cols-3">
          <div>
            <label className="label" htmlFor="lr-start">
              Tanggal mulai <span className="text-red-600">*</span>
            </label>
            <input
              id="lr-start"
              type="date"
              className="input"
              value={startDate}
              onChange={(e) => {
                setStartDate(e.target.value);
                if (endDate < e.target.value || dayPortion !== "FULL") {
                  setEndDate(e.target.value);
                }
              }}
              required
            />
          </div>
          <div>
            <label className="label" htmlFor="lr-end">
              Tanggal selesai <span className="text-red-600">*</span>
            </label>
            <input
              id="lr-end"
              type="date"
              className="input"
              min={startDate}
              disabled={dayPortion !== "FULL"}
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
              required
            />
          </div>
          <div>
            <label className="label" htmlFor="lr-portion">
              Durasi harian
            </label>
            <select
              id="lr-portion"
              className="input"
              disabled={!selectedType?.allow_half_day}
              value={dayPortion}
              onChange={(e) => setDayPortion(e.target.value as DayPortion)}
            >
              {(["FULL", "HALF_AM", "HALF_PM"] as DayPortion[]).map((p) => (
                <option key={p} value={p} disabled={p !== "FULL" && !selectedType?.allow_half_day}>
                  {DAY_PORTION_LABEL[p]}
                </option>
              ))}
            </select>
          </div>
        </div>

        <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-line bg-subtle/45 px-3.5 py-2.5 text-xs">
          <div>
            <span className="text-muted">Estimasi durasi: </span>
            <strong className={exceedsSpecialQuota ? "font-mono text-red-600" : "font-mono text-ink tabular-nums"}>
              {formatDays(estDays)} {selectedType?.count_calendar_days ? "hari kalender" : "hari kerja"}
            </strong>
          </div>
          {crossYearAnnual ? (
            <span className="font-medium text-red-600">Pisahkan pengajuan lintas tahun ({startYear} &amp; {endYear})</span>
          ) : availableAfter !== null ? (
            <div className={availableAfter < 0 ? "font-medium text-red-600" : "text-muted"}>
              Estimasi sisa saldo {startYear}:{" "}
              <strong className={availableAfter < 0 ? "text-red-600" : "text-emerald-700"}>
                {formatDays(availableAfter)} hari
              </strong>
            </div>
          ) : null}
        </div>

        <div>
          <label className="label" htmlFor="lr-reason">
            Alasan pengajuan <span className="text-red-600">*</span>
          </label>
          <textarea
            id="lr-reason"
            rows={3}
            maxLength={1000}
            className="input h-auto py-2"
            placeholder="Jelaskan keperluan cuti / izin secara ringkas…"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            required
          />
        </div>

        <div>
          <label className="label" htmlFor="lr-file">
            Lampiran dokumen{" "}
            {needsAttachment ? (
              <span className="text-red-600">(wajib, PDF/JPG/PNG maks 5 MB)</span>
            ) : (
              "(opsional, PDF/JPG/PNG maks 5 MB)"
            )}
          </label>
          <label
            htmlFor="lr-file"
            className="flex h-10 cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface px-3 text-[13px] text-muted transition hover:border-line-strong hover:text-ink"
          >
            <IconUpload size={15} className="shrink-0 text-accent" />
            <span className="truncate">
              {file
                ? file.name
                : revising?.has_attachment
                  ? `Lampiran sebelumnya: ${revising.attachment_name || "terlampir"} (pilih file baru untuk mengganti)`
                  : "Pilih surat dokter / dokumen pendukung…"}
            </span>
            <input
              ref={fileRef}
              id="lr-file"
              type="file"
              accept="application/pdf,image/jpeg,image/png,.pdf,.jpg,.jpeg,.png"
              className="sr-only"
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
          </label>
        </div>
      </form>
    </Modal>
  );
}
