"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, apiForm, ApiError } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { Alert, Avatar, EmptyState, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconAlertTriangle,
  IconCheckCircle,
  IconClock,
  IconEye,
  IconFileText,
  IconPlus,
  IconUpload,
  IconXCircle,
} from "@/components/icons";
import {
  REQ_STATUS_LABEL,
  REQ_STATUS_TONE,
  estimatePP35Multiplier,
  formatMinutes,
  formatTimeShort,
  type AttendanceCorrection,
  type OvertimeRequest,
} from "@/lib/attendance-types";

interface Props {
  canReadCorr: boolean;
  canCreateCorr: boolean;
  canApproveCorr: boolean;
  canReadOt: boolean;
  canCreateOt: boolean;
  canApproveOt: boolean;
}

type Tab = "corrections" | "overtime";

type DecisionModal =
  | null
  | {
      kind: Tab;
      id: string;
      employeeName: string;
      date: string;
      decision: "APPROVED" | "REJECTED";
      plannedMinutes?: number;
      dayType?: "WORKDAY" | "REST_OR_HOLIDAY";
    };

export function RequestsClient({
  canReadCorr,
  canCreateCorr,
  canApproveCorr,
  canReadOt,
  canCreateOt,
  canApproveOt,
}: Props) {
  const [tab, setTab] = useState<Tab>(canReadCorr ? "corrections" : "overtime");
  const [statusFilter, setStatusFilter] = useState("");
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [attachFallback, setAttachFallback] = useState<string | null>(null);

  const [selfEmployeeId, setSelfEmployeeId] = useState<string | null>(null);
  const [corrections, setCorrections] = useState<AttendanceCorrection[]>([]);
  const [overtimes, setOvertimes] = useState<OvertimeRequest[]>([]);

  // Modal ajukan koreksi
  const [corrOpen, setCorrOpen] = useState(false);
  const [corrDate, setCorrDate] = useState(() => localDateISO(1));
  const [corrIn, setCorrIn] = useState("08:00");
  const [corrOut, setCorrOut] = useState("17:00");
  const [corrReason, setCorrReason] = useState("");
  const [corrFile, setCorrFile] = useState<File | null>(null);

  // Modal ajukan lembur
  const [otOpen, setOtOpen] = useState(false);
  const [otDate, setOtDate] = useState(() => localDateISO(0));
  const [otStart, setOtStart] = useState("17:30");
  const [otEnd, setOtEnd] = useState("19:30");
  const [otReason, setOtReason] = useState("");

  // Modal keputusan Approve/Reject
  const [decModal, setDecModal] = useState<DecisionModal>(null);
  const [decNotes, setDecNotes] = useState("");
  const [decMinutes, setDecMinutes] = useState("");

  const [busy, setBusy] = useState(false);
  const [modalErr, setModalErr] = useState<string | null>(null);

  useEffect(() => {
    const ctrl = new AbortController();
    api<{ id: string }>("/employees/me", { signal: ctrl.signal })
      .then((res) => setSelfEmployeeId(res.data.id))
      .catch(() => setSelfEmployeeId(null));
    return () => ctrl.abort();
  }, []);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const params = new URLSearchParams({ page: String(page), per_page: "20" });
        if (statusFilter) params.set("status", statusFilter);
        if (tab === "corrections" && canReadCorr) {
          const res = await api<AttendanceCorrection[]>(`/attendance/corrections?${params}`, { signal });
          setCorrections(res.data);
          setPages(Number(res.meta.total_pages) || 1);
          setTotal(Number(res.meta.total_items) || res.data.length);
        } else if (tab === "overtime" && canReadOt) {
          const res = await api<OvertimeRequest[]>(`/overtime/requests?${params}`, { signal });
          setOvertimes(res.data);
          setPages(Number(res.meta.total_pages) || 1);
          setTotal(Number(res.meta.total_items) || res.data.length);
        }
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar pengajuan.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [tab, page, statusFilter, canReadCorr, canReadOt],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  // Estimasi durasi & jam pengali PP 35/2021 pada modal pengajuan lembur
  const otPreview = useMemo(() => {
    if (!otDate || !otStart || !otEnd) return null;
    const s = new Date(`${otDate}T${otStart}:00`);
    const e = new Date(`${otDate}T${otEnd}:00`);
    if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime()) || e <= s) return null;
    const mins = Math.round((e.getTime() - s.getTime()) / 60000);
    const wd = s.getDay(); // 0=Sun, 6=Sat
    const isWeekend = wd === 0 || wd === 6;
    const mult = estimatePP35Multiplier(isWeekend, mins);
    return { mins, isWeekend, mult, exceedsDaily: mins > 240 };
  }, [otDate, otStart, otEnd]);

  function toLocalOffsetISO(dateStr: string, timeStr: string): string {
    const d = new Date(`${dateStr}T${timeStr}:00`);
    return d.toISOString();
  }

  async function submitCorrection(e: React.FormEvent) {
    e.preventDefault();
    if (!corrIn && !corrOut) {
      setModalErr("Isi minimal jam masuk atau jam pulang usulan.");
      return;
    }
    if (corrFile && corrFile.size > 5 * 1024 * 1024) {
      setModalErr("Ukuran lampiran maksimal 5 MB.");
      return;
    }
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      const ciISO = corrIn ? toLocalOffsetISO(corrDate, corrIn) : null;
      const coISO = corrOut ? toLocalOffsetISO(corrDate, corrOut) : null;
      if (corrFile) {
        const fd = new FormData();
        fd.append("attendance_date", corrDate);
        if (ciISO) fd.append("requested_check_in", ciISO);
        if (coISO) fd.append("requested_check_out", coISO);
        fd.append("reason", corrReason);
        fd.append("attachment", corrFile);
        await apiForm("/attendance/corrections", fd);
      } else {
        await api("/attendance/corrections", {
          method: "POST",
          body: {
            attendance_date: corrDate,
            requested_check_in: ciISO,
            requested_check_out: coISO,
            reason: corrReason,
          },
        });
      }
      setCorrOpen(false);
      setCorrReason("");
      setCorrFile(null);
      setInfo("Pengajuan koreksi absensi berhasil dikirim.");
      setTab("corrections");
      setPage(1);
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengirim koreksi.");
    } finally {
      setBusy(false);
    }
  }

  async function submitOvertime(e: React.FormEvent) {
    e.preventDefault();
    if (!otPreview) {
      setModalErr("Jam selesai lembur harus lebih akhir dari jam mulai.");
      return;
    }
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      await api("/overtime/requests", {
        method: "POST",
        body: {
          overtime_date: otDate,
          planned_start_at: toLocalOffsetISO(otDate, otStart),
          planned_end_at: toLocalOffsetISO(otDate, otEnd),
          reason: otReason,
        },
      });
      setOtOpen(false);
      setOtReason("");
      setInfo("Surat Perintah Lembur (SPL) berhasil diajukan.");
      setTab("overtime");
      setPage(1);
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengajukan lembur.");
    } finally {
      setBusy(false);
    }
  }

  async function submitDecision(e: React.FormEvent) {
    e.preventDefault();
    if (!decModal) return;
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      const endpoint =
        decModal.kind === "corrections"
          ? `/attendance/corrections/${decModal.id}/decision`
          : `/overtime/requests/${decModal.id}/decision`;
      const body: Record<string, unknown> = { decision: decModal.decision, notes: decNotes };
      if (decModal.kind === "overtime" && decModal.decision === "APPROVED" && decMinutes.trim()) {
        body.approved_minutes = Number(decMinutes);
      }
      await api(endpoint, { method: "POST", body });
      setDecModal(null);
      setDecNotes("");
      setDecMinutes("");
      setInfo(
        decModal.decision === "APPROVED"
          ? `Pengajuan ${decModal.employeeName} (${decModal.date}) disetujui.`
          : `Pengajuan ${decModal.employeeName} (${decModal.date}) ditolak.`,
      );
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal memproses keputusan.");
    } finally {
      setBusy(false);
    }
  }

  async function cancelRequest(kind: Tab, id: string) {
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      const endpoint =
        kind === "corrections" ? `/attendance/corrections/${id}/cancel` : `/overtime/requests/${id}/cancel`;
      await api(endpoint, { method: "POST" });
      setInfo("Pengajuan berhasil dibatalkan.");
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal membatalkan pengajuan.");
    } finally {
      setBusy(false);
    }
  }

  async function openAttachment(id: string) {
    setAttachFallback(null);
    setError(null);
    try {
      const { data } = await api<{ url: string }>(`/attendance/corrections/${id}/attachment`);
      const parsed = new URL(data.url);
      if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
        throw new Error("Tautan lampiran tidak valid.");
      }
      const win = window.open(parsed.toString(), "_blank", "noopener,noreferrer");
      if (!win) setAttachFallback(parsed.toString());
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal membuka lampiran.");
    }
  }

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Kehadiran"
        title="Koreksi Absensi & Lembur (SPL)"
        description="Ajukan dan tinjau koreksi kehadiran serta Surat Perintah Lembur dengan perhitungan pengali jam resmi PP No. 35 Tahun 2021."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {canCreateCorr && (
              <button
                type="button"
                className="btn-secondary btn-sm"
                onClick={() => {
                  setModalErr(null);
                  setCorrDate(localDateISO(1));
                  setCorrOpen(true);
                }}
              >
                <IconPlus size={15} />
                Ajukan koreksi
              </button>
            )}
            {canCreateOt && (
              <button
                type="button"
                className="btn-primary btn-sm"
                onClick={() => {
                  setModalErr(null);
                  setOtDate(localDateISO(0));
                  setOtOpen(true);
                }}
              >
                <IconPlus size={15} />
                Ajukan lembur (SPL)
              </button>
            )}
          </div>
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
      {attachFallback && (
        <Alert tone="warning" title="Pop-up diblokir browser" onClose={() => setAttachFallback(null)}>
          <a href={attachFallback} target="_blank" rel="noopener noreferrer" className="font-medium underline">
            Klik di sini untuk membuka lampiran bukti
          </a>
        </Alert>
      )}

      <section className="card p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex rounded-lg border border-line bg-subtle p-1" role="tablist">
            {canReadCorr && (
              <button
                type="button"
                role="tab"
                aria-selected={tab === "corrections"}
                onClick={() => {
                  setTab("corrections");
                  setPage(1);
                }}
                className={`tab-btn ${tab === "corrections" ? "tab-btn-active" : ""}`}
              >
                <IconFileText size={15} />
                Koreksi Absensi
              </button>
            )}
            {canReadOt && (
              <button
                type="button"
                role="tab"
                aria-selected={tab === "overtime"}
                onClick={() => {
                  setTab("overtime");
                  setPage(1);
                }}
                className={`tab-btn ${tab === "overtime" ? "tab-btn-active" : ""}`}
              >
                <IconClock size={15} />
                Lembur (SPL)
              </button>
            )}
          </div>

          <select
            aria-label="Filter status pengajuan"
            className="input w-44"
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value);
              setPage(1);
            }}
          >
            <option value="">Semua status</option>
            <option value="PENDING">Menunggu persetujuan</option>
            <option value="APPROVED">Disetujui</option>
            <option value="REJECTED">Ditolak</option>
            <option value="CANCELLED">Dibatalkan</option>
          </select>
        </div>
      </section>

      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="flex items-center justify-between border-b border-line px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="text-[13px] font-medium text-ink">
              {tab === "corrections" ? "Daftar koreksi absensi" : "Daftar Surat Perintah Lembur (SPL)"}
            </span>
            <span className="badge-neutral">{total} pengajuan</span>
          </div>
        </div>

        <div className="overflow-x-auto">
          {tab === "corrections" ? (
            <table className="table-stack w-full min-w-[880px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Tanggal</th>
                  <th className="th-cell">Usulan Masuk / Pulang</th>
                  <th className="th-cell">Alasan</th>
                  <th className="th-cell">Status</th>
                  <th className="th-cell text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && corrections.length === 0 ? (
                  <TableSkeleton cols={6} rows={4} />
                ) : corrections.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="table-stack-plain">
                      <EmptyState
                        icon={<IconFileText size={22} />}
                        title="Belum ada pengajuan koreksi"
                        description="Pengajuan koreksi lupa check-in atau check-out akan tampil di sini."
                      />
                    </td>
                  </tr>
                ) : (
                  corrections.map((c) => {
                    const isSelf = selfEmployeeId === c.employee_id;
                    return (
                      <tr key={c.id} className="transition-colors hover:bg-subtle/50">
                        <td className="td-cell" data-label="Karyawan">
                          <div className="flex items-center gap-2.5">
                            <Avatar name={c.employee_name} size="sm" />
                            <div className="min-w-0">
                              <p className="truncate font-medium text-ink">{c.employee_name}</p>
                              <p className="truncate text-[11px] text-muted">{c.employee_code}</p>
                            </div>
                          </div>
                        </td>
                        <td className="td-cell font-mono text-[13px]" data-label="Tanggal">
                          {c.attendance_date}
                        </td>
                        <td className="td-cell font-mono text-[13px] tabular-nums" data-label="Usulan">
                          {formatTimeShort(c.requested_check_in)} → {formatTimeShort(c.requested_check_out)}
                        </td>
                        <td className="td-cell max-w-xs" data-label="Alasan">
                          <p className="line-clamp-2 text-[13px] text-ink">{c.reason}</p>
                          {c.has_attachment && (
                            <button
                              type="button"
                              onClick={() => openAttachment(c.id)}
                              className="mt-1 inline-flex items-center gap-1 text-[11.5px] font-medium text-accent hover:underline"
                            >
                              <IconEye size={12} /> Lihat bukti ({c.attachment_name || "lampiran"})
                            </button>
                          )}
                          {c.decision_notes && (
                            <p className="mt-0.5 text-[11.5px] text-muted">Catatan: {c.decision_notes}</p>
                          )}
                        </td>
                        <td className="td-cell" data-label="Status">
                          <StatusBadge tone={REQ_STATUS_TONE[c.status] ?? "neutral"} dot>
                            {REQ_STATUS_LABEL[c.status] ?? c.status}
                          </StatusBadge>
                        </td>
                        <td className="td-cell text-right" data-label="Aksi">
                          <div className="inline-flex flex-wrap items-center justify-end gap-2">
                            {c.status === "PENDING" && canApproveCorr && !isSelf && (
                              <>
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() => {
                                    setModalErr(null);
                                    setDecNotes("");
                                    setDecModal({
                                      kind: "corrections",
                                      id: c.id,
                                      employeeName: c.employee_name,
                                      date: c.attendance_date,
                                      decision: "APPROVED",
                                    });
                                  }}
                                  className="inline-flex items-center gap-1 text-xs font-medium text-emerald-700 hover:underline underline-offset-4"
                                >
                                  <IconCheckCircle size={14} /> Setujui
                                </button>
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() => {
                                    setModalErr(null);
                                    setDecNotes("");
                                    setDecModal({
                                      kind: "corrections",
                                      id: c.id,
                                      employeeName: c.employee_name,
                                      date: c.attendance_date,
                                      decision: "REJECTED",
                                    });
                                  }}
                                  className="inline-flex items-center gap-1 text-xs font-medium text-red-600 hover:underline underline-offset-4"
                                >
                                  <IconXCircle size={14} /> Tolak
                                </button>
                              </>
                            )}
                            {c.status === "PENDING" && isSelf && (
                              <button
                                type="button"
                                disabled={busy}
                                onClick={() => cancelRequest("corrections", c.id)}
                                className="text-xs font-medium text-muted hover:text-ink hover:underline"
                              >
                                Batalkan
                              </button>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          ) : (
            <table className="table-stack w-full min-w-[920px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Tanggal &amp; Tipe</th>
                  <th className="th-cell">Durasi &amp; Pengali PP 35</th>
                  <th className="th-cell">Alasan</th>
                  <th className="th-cell">Status</th>
                  <th className="th-cell text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && overtimes.length === 0 ? (
                  <TableSkeleton cols={6} rows={4} />
                ) : overtimes.length === 0 ? (
                  <tr>
                    <td colSpan={6} className="table-stack-plain">
                      <EmptyState
                        icon={<IconClock size={22} />}
                        title="Belum ada pengajuan lembur (SPL)"
                        description="Ajukan Surat Perintah Lembur untuk menghitung jam pengali resmi PP 35/2021."
                      />
                    </td>
                  </tr>
                ) : (
                  overtimes.map((o) => {
                    const isSelf = selfEmployeeId === o.employee_id;
                    return (
                      <tr key={o.id} className="transition-colors hover:bg-subtle/50">
                        <td className="td-cell" data-label="Karyawan">
                          <div className="flex items-center gap-2.5">
                            <Avatar name={o.employee_name} size="sm" />
                            <div className="min-w-0">
                              <p className="truncate font-medium text-ink">{o.employee_name}</p>
                              <p className="truncate text-[11px] text-muted">{o.employee_code}</p>
                            </div>
                          </div>
                        </td>
                        <td className="td-cell" data-label="Tanggal">
                          <p className="font-mono text-[13px] font-medium text-ink">{o.overtime_date}</p>
                          <p className="text-[11px] text-muted">
                            {o.day_type === "REST_OR_HOLIDAY" ? "Hari Libur / Istirahat" : "Hari Kerja"} ·{" "}
                            {formatTimeShort(o.planned_start_at)}–{formatTimeShort(o.planned_end_at)}
                          </p>
                        </td>
                        <td className="td-cell" data-label="Durasi & Pengali">
                          <p className="font-mono text-[13px] font-medium text-ink tabular-nums">
                            {formatMinutes(o.status === "APPROVED" ? o.approved_minutes : o.planned_minutes)}
                            <span className="ml-1.5 text-emerald-700">
                              ({o.calculated_multiplier_hours.toFixed(2)}× jam)
                            </span>
                          </p>
                          {(o.exceeds_daily_limit || o.exceeds_weekly_limit) && (
                            <p className="mt-0.5 inline-flex items-center gap-1 text-[11px] font-medium text-amber-700">
                              <IconAlertTriangle size={12} />
                              {o.exceeds_daily_limit ? ">4 jam/hari" : ""}
                              {o.exceeds_daily_limit && o.exceeds_weekly_limit ? " · " : ""}
                              {o.exceeds_weekly_limit ? ">18 jam/minggu" : ""}
                            </p>
                          )}
                        </td>
                        <td className="td-cell max-w-xs" data-label="Alasan">
                          <p className="line-clamp-2 text-[13px] text-ink">{o.reason}</p>
                          {o.decision_notes && (
                            <p className="mt-0.5 text-[11.5px] text-muted">Catatan: {o.decision_notes}</p>
                          )}
                        </td>
                        <td className="td-cell" data-label="Status">
                          <StatusBadge tone={REQ_STATUS_TONE[o.status] ?? "neutral"} dot>
                            {REQ_STATUS_LABEL[o.status] ?? o.status}
                          </StatusBadge>
                        </td>
                        <td className="td-cell text-right" data-label="Aksi">
                          <div className="inline-flex flex-wrap items-center justify-end gap-2">
                            {o.status === "PENDING" && canApproveOt && !isSelf && (
                              <>
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() => {
                                    setModalErr(null);
                                    setDecNotes("");
                                    setDecMinutes(String(o.planned_minutes));
                                    setDecModal({
                                      kind: "overtime",
                                      id: o.id,
                                      employeeName: o.employee_name,
                                      date: o.overtime_date,
                                      decision: "APPROVED",
                                      plannedMinutes: o.planned_minutes,
                                      dayType: o.day_type,
                                    });
                                  }}
                                  className="inline-flex items-center gap-1 text-xs font-medium text-emerald-700 hover:underline underline-offset-4"
                                >
                                  <IconCheckCircle size={14} /> Setujui
                                </button>
                                <button
                                  type="button"
                                  disabled={busy}
                                  onClick={() => {
                                    setModalErr(null);
                                    setDecNotes("");
                                    setDecMinutes("");
                                    setDecModal({
                                      kind: "overtime",
                                      id: o.id,
                                      employeeName: o.employee_name,
                                      date: o.overtime_date,
                                      decision: "REJECTED",
                                    });
                                  }}
                                  className="inline-flex items-center gap-1 text-xs font-medium text-red-600 hover:underline underline-offset-4"
                                >
                                  <IconXCircle size={14} /> Tolak
                                </button>
                              </>
                            )}
                            {o.status === "PENDING" && isSelf && (
                              <button
                                type="button"
                                disabled={busy}
                                onClick={() => cancelRequest("overtime", o.id)}
                                className="text-xs font-medium text-muted hover:text-ink hover:underline"
                              >
                                Batalkan
                              </button>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          )}
        </div>

        {total > 0 && (
          <Pagination
            page={page}
            pages={pages}
            total={total}
            label="pengajuan"
            onPrev={() => setPage((p) => p - 1)}
            onNext={() => setPage((p) => p + 1)}
          />
        )}
      </section>

      {/* Modal Ajukan Koreksi */}
      <Modal
        open={corrOpen}
        size="md"
        icon={<IconFileText size={18} />}
        eyebrow="Koreksi absensi"
        title="Ajukan koreksi kehadiran"
        description="Gunakan form ini jika lupa check-in, lupa check-out, atau terdapat kendala perangkat."
        onClose={() => {
          if (busy) return;
          setCorrOpen(false);
          setCorrFile(null);
          setModalErr(null);
        }}
        footer={
          <>
            <button
              type="button"
              className="btn-secondary"
              disabled={busy}
              onClick={() => {
                setCorrOpen(false);
                setCorrFile(null);
              }}
            >
              Batal
            </button>
            <button type="submit" form="corr-form" className="btn-primary" disabled={busy}>
              {busy ? "Mengirim…" : "Kirim pengajuan"}
            </button>
          </>
        }
      >
        <form id="corr-form" onSubmit={submitCorrection} className="space-y-4">
          <div>
            <label className="label" htmlFor="corr-date">
              Tanggal kehadiran *
            </label>
            <input
              id="corr-date"
              type="date"
              max={localDateISO(0)}
              required
              className="input"
              value={corrDate}
              onChange={(e) => setCorrDate(e.target.value)}
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="corr-in">
                Usulan jam masuk
              </label>
              <input
                id="corr-in"
                type="time"
                className="input font-mono"
                value={corrIn}
                onChange={(e) => setCorrIn(e.target.value)}
              />
            </div>
            <div>
              <label className="label" htmlFor="corr-out">
                Usulan jam pulang
              </label>
              <input
                id="corr-out"
                type="time"
                className="input font-mono"
                value={corrOut}
                onChange={(e) => setCorrOut(e.target.value)}
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="corr-reason">
              Alasan koreksi *
            </label>
            <textarea
              id="corr-reason"
              rows={3}
              required
              minLength={5}
              maxLength={500}
              className="input h-auto py-2"
              placeholder="Jelaskan alasan koreksi (minimal 5 karakter)…"
              value={corrReason}
              onChange={(e) => setCorrReason(e.target.value)}
            />
          </div>
          <div>
            <label className="label" htmlFor="corr-file">
              Bukti pendukung (opsional · PDF/JPG/PNG, maks 5 MB)
            </label>
            <label
              htmlFor="corr-file"
              className="flex h-10 cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface px-3 text-[13px] text-muted hover:border-line-strong hover:text-ink"
            >
              <IconUpload size={15} className="shrink-0 text-accent" />
              <span className="truncate">{corrFile ? corrFile.name : "Pilih file lampiran…"}</span>
              <input
                id="corr-file"
                type="file"
                accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
                className="sr-only"
                onChange={(e) => setCorrFile(e.target.files?.[0] ?? null)}
              />
            </label>
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>

      {/* Modal Ajukan Lembur (SPL PP 35/2021) */}
      <Modal
        open={otOpen}
        size="md"
        icon={<IconClock size={18} />}
        eyebrow="PP No. 35 Tahun 2021"
        title="Ajukan Surat Perintah Lembur (SPL)"
        description="Jam pengali dihitung otomatis berdasarkan hari kerja (1,5× / 2×) atau hari libur/istirahat (2× / 3× / 4×)."
        onClose={() => !busy && setOtOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setOtOpen(false)}>
              Batal
            </button>
            <button type="submit" form="ot-form" className="btn-primary" disabled={busy}>
              {busy ? "Mengirim…" : "Ajukan SPL"}
            </button>
          </>
        }
      >
        <form id="ot-form" onSubmit={submitOvertime} className="space-y-4">
          <div>
            <label className="label" htmlFor="ot-date">
              Tanggal lembur *
            </label>
            <input
              id="ot-date"
              type="date"
              required
              className="input"
              value={otDate}
              onChange={(e) => setOtDate(e.target.value)}
            />
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="ot-start">
                Jam mulai *
              </label>
              <input
                id="ot-start"
                type="time"
                required
                className="input font-mono"
                value={otStart}
                onChange={(e) => setOtStart(e.target.value)}
              />
            </div>
            <div>
              <label className="label" htmlFor="ot-end">
                Jam selesai *
              </label>
              <input
                id="ot-end"
                type="time"
                required
                className="input font-mono"
                value={otEnd}
                onChange={(e) => setOtEnd(e.target.value)}
              />
            </div>
          </div>

          {otPreview && (
            <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 px-3.5 py-2.5 text-xs text-emerald-950">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span>
                  Durasi: <strong>{formatMinutes(otPreview.mins)}</strong> (
                  {otPreview.isWeekend ? "Akhir pekan" : "Hari kerja"})
                </span>
                <span className="font-mono font-semibold text-emerald-700">
                  Estimasi pengali: {otPreview.mult.toFixed(2)}× jam
                </span>
              </div>
              {otPreview.exceedsDaily && (
                <p className="mt-1 font-medium text-amber-800">
                  Peringatan PP 35/2021: durasi melebihi batas standar 4 jam per hari.
                </p>
              )}
            </div>
          )}

          <div>
            <label className="label" htmlFor="ot-reason">
              Rincian pekerjaan lembur *
            </label>
            <textarea
              id="ot-reason"
              rows={3}
              required
              minLength={5}
              maxLength={500}
              className="input h-auto py-2"
              placeholder="Contoh: Penyelesaian closing laporan bulanan / deployment rilis sistem…"
              value={otReason}
              onChange={(e) => setOtReason(e.target.value)}
            />
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>

      {/* Modal Keputusan Approve / Reject */}
      <Modal
        open={decModal !== null}
        size="sm"
        icon={decModal?.decision === "APPROVED" ? <IconCheckCircle size={18} /> : <IconXCircle size={18} />}
        eyebrow={decModal?.kind === "corrections" ? "Keputusan koreksi" : "Keputusan SPL"}
        title={decModal?.decision === "APPROVED" ? "Setujui pengajuan?" : "Tolak pengajuan?"}
        description={
          decModal ? `${decModal.employeeName} · Tanggal ${decModal.date}` : undefined
        }
        onClose={() => !busy && setDecModal(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setDecModal(null)}>
              Batal
            </button>
            <button
              type="submit"
              form="dec-form"
              disabled={busy}
              className={decModal?.decision === "APPROVED" ? "btn-accent" : "btn-danger"}
            >
              {busy ? "Memproses…" : decModal?.decision === "APPROVED" ? "Ya, setujui" : "Ya, tolak"}
            </button>
          </>
        }
      >
        <form id="dec-form" onSubmit={submitDecision} className="space-y-4">
          {decModal?.kind === "overtime" && decModal.decision === "APPROVED" && (
            <div>
              <label className="label" htmlFor="dec-min">
                Durasi disetujui (menit, maks {decModal.plannedMinutes} mnt)
              </label>
              <input
                id="dec-min"
                type="number"
                min={15}
                max={decModal.plannedMinutes}
                className="input font-mono"
                value={decMinutes}
                onChange={(e) => setDecMinutes(e.target.value)}
              />
              <p className="field-hint">
                Bila check-out aktual lebih singkat, sistem otomatis memakai durasi minimum sesuai PP 35/2021.
              </p>
            </div>
          )}
          <div>
            <label className="label" htmlFor="dec-notes">
              Catatan {decModal?.decision === "REJECTED" ? "*" : "(opsional)"}
            </label>
            <textarea
              id="dec-notes"
              rows={3}
              required={decModal?.decision === "REJECTED"}
              minLength={decModal?.decision === "REJECTED" ? 3 : 0}
              className="input h-auto py-2"
              placeholder={
                decModal?.decision === "REJECTED"
                  ? "Tuliskan alasan penolakan…"
                  : "Catatan tambahan untuk karyawan (opsional)…"
              }
              value={decNotes}
              onChange={(e) => setDecNotes(e.target.value)}
            />
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>
    </div>
  );
}
