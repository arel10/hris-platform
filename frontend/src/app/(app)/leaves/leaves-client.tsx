"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { useDebouncedValue } from "@/lib/use-debounce";
import {
  Alert,
  Avatar,
  EmptyState,
  InfoField,
  PageHeader,
  Pagination,
  StatCard,
  StatusBadge,
  TableSkeleton,
} from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconBriefcase,
  IconCalendar,
  IconCheckCircle,
  IconClock,
  IconEye,
  IconFileText,
  IconPlus,
  IconRefresh,
  IconSearch,
} from "@/components/icons";
import {
  DAY_PORTION_LABEL,
  LEAVE_STATUS_LABEL,
  LEAVE_STATUS_TONE,
  LEDGER_TYPE_LABEL,
  STEP_DECISION_LABEL,
  formatDateTimeShort,
  formatDays,
  type LeaveBalance,
  type LeaveLedgerEntry,
  type LeaveRequest,
  type LeaveType,
} from "@/lib/leave-types";
import type { WorkSchedule } from "@/lib/attendance-types";
import { LeaveRequestModal } from "./leave-request-modal";

interface Props {
  readScope: Scope;
  canCreate: boolean;
  canManage: boolean;
  myEmployeeId: string | null;
}

export function LeavesClient({ readScope, canCreate, canManage, myEmployeeId }: Props) {
  const curYear = new Date().getFullYear();

  const [year, setYear] = useState(curYear);
  const [status, setStatus] = useState("");
  const [leaveTypeId, setLeaveTypeId] = useState("");
  const [q, setQ] = useState("");
  const debouncedQ = useDebouncedValue(q, 250);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);

  const [leaveTypes, setLeaveTypes] = useState<LeaveType[]>([]);
  const [workDays, setWorkDays] = useState<number[]>([1, 2, 3, 4, 5]);
  const [myBalance, setMyBalance] = useState<LeaveBalance | null>(null);
  const [balanceLoaded, setBalanceLoaded] = useState(false);
  const [items, setItems] = useState<LeaveRequest[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  // Modals
  const [reqModalOpen, setReqModalOpen] = useState(false);
  const [revising, setRevising] = useState<LeaveRequest | null>(null);
  const [selected, setSelected] = useState<LeaveRequest | null>(null);
  const [ledgerOpen, setLedgerOpen] = useState(false);
  const [ledgerEntries, setLedgerEntries] = useState<LeaveLedgerEntry[]>([]);
  const [ledgerLoading, setLedgerLoading] = useState(false);
  const [ledgerErr, setLedgerErr] = useState<string | null>(null);

  // Cancel flow
  const [cancelTarget, setCancelTarget] = useState<LeaveRequest | null>(null);
  const [cancelReason, setCancelReason] = useState("");
  const [cancelBusy, setCancelBusy] = useState(false);
  const [cancelErr, setCancelErr] = useState<string | null>(null);

  // Attachment preview
  const [attBusy, setAttBusy] = useState(false);
  const [attErr, setAttErr] = useState<string | null>(null);
  const [attFallback, setAttFallback] = useState<string | null>(null);

  const showEmployeeCol =
    readScope !== "SELF" || items.some((r) => myEmployeeId !== null && r.employee_id !== myEmployeeId);

  const loadMeta = useCallback(async (signal?: AbortSignal) => {
    try {
      const [typesRes, schedRes] = await Promise.all([
        api<LeaveType[]>("/leaves/types", { signal }),
        api<WorkSchedule[]>("/attendance/schedules?active_only=true", { signal }).catch(() => ({
          data: [] as WorkSchedule[],
        })),
      ]);
      if (signal?.aborted) return;
      setLeaveTypes(typesRes.data);
      const defSched = schedRes.data.find((s) => s.is_default) ?? schedRes.data[0];
      if (defSched?.work_days?.length) {
        setWorkDays(defSched.work_days);
      }
    } catch {
      /* ditangani oleh load utama */
    }
  }, []);

  const loadBalances = useCallback(
    async (signal?: AbortSignal) => {
      if (!myEmployeeId) {
        setMyBalance(null);
        setBalanceLoaded(true);
        return;
      }
      try {
        const { data } = await api<LeaveBalance[]>(`/leaves/balances?year=${year}&employee_id=${myEmployeeId}`, {
          signal,
        });
        if (signal?.aborted) return;
        const annual = data.find((b) => b.leave_type_code === "ANNUAL") ?? data[0] ?? null;
        setMyBalance(annual);
        setBalanceLoaded(true);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setMyBalance(null);
        setBalanceLoaded(true);
      }
    },
    [myEmployeeId, year],
  );

  const loadRequests = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const params = new URLSearchParams({
          page: String(page),
          per_page: "20",
          year: String(year),
        });
        if (status) params.set("status", status);
        if (leaveTypeId) params.set("leave_type_id", leaveTypeId);
        if (debouncedQ.trim()) params.set("q", debouncedQ.trim());

        const res = await api<LeaveRequest[]>(`/leaves/requests?${params}`, { signal });
        setItems(res.data);
        setPages(Number(res.meta.total_pages) || 1);
        setTotal(Number(res.meta.total_items) || res.data.length);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar pengajuan cuti.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [page, year, status, leaveTypeId, debouncedQ],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    loadMeta(ctrl.signal);
    return () => ctrl.abort();
  }, [loadMeta]);

  useEffect(() => {
    const ctrl = new AbortController();
    loadBalances(ctrl.signal);
    return () => ctrl.abort();
  }, [loadBalances]);

  useEffect(() => {
    const ctrl = new AbortController();
    loadRequests(ctrl.signal);
    return () => ctrl.abort();
  }, [loadRequests]);

  async function openLedger() {
    if (!myBalance) return;
    setLedgerOpen(true);
    setLedgerLoading(true);
    setLedgerErr(null);
    try {
      const { data } = await api<{ balance: LeaveBalance; entries: LeaveLedgerEntry[] }>(
        `/leaves/balances/${myBalance.id}/ledger`,
      );
      setMyBalance(data.balance);
      setLedgerEntries(data.entries);
    } catch (e) {
      setLedgerErr(e instanceof ApiError ? e.message : "Gagal memuat buku besar saldo cuti.");
    } finally {
      setLedgerLoading(false);
    }
  }

  async function openAttachment(reqId: string) {
    setAttBusy(true);
    setAttErr(null);
    setAttFallback(null);
    try {
      const { data } = await api<{ url: string }>(`/leaves/requests/${reqId}/attachment`);
      const parsed = new URL(data.url);
      if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
        throw new Error("Tautan lampiran tidak valid.");
      }
      const win = window.open(parsed.toString(), "_blank", "noopener,noreferrer");
      if (!win) setAttFallback(parsed.toString());
    } catch (e) {
      setAttErr(e instanceof ApiError ? e.message : "Gagal membuka lampiran cuti.");
    } finally {
      setAttBusy(false);
    }
  }

  async function submitCancel(e: React.FormEvent) {
    e.preventDefault();
    if (!cancelTarget) return;
    if (cancelTarget.status === "APPROVED" && cancelReason.trim().length < 3) {
      setCancelErr("Alasan pembatalan cuti yang sudah disetujui minimal 3 karakter.");
      return;
    }
    setCancelBusy(true);
    setCancelErr(null);
    try {
      const { data } = await api<LeaveRequest>(`/leaves/requests/${cancelTarget.id}/cancel`, {
        method: "POST",
        body: { reason: cancelReason.trim() },
      });
      setCancelTarget(null);
      setCancelReason("");
      setSelected(data);
      setInfo(
        data.status === "CANCEL_REQUESTED"
          ? "Permintaan pembatalan telah dikirim ke HR untuk konfirmasi pengembalian saldo."
          : "Pengajuan cuti berhasil dibatalkan.",
      );
      await Promise.all([loadRequests(), loadBalances()]);
    } catch (err) {
      setCancelErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal membatalkan pengajuan.");
    } finally {
      setCancelBusy(false);
    }
  }

  const yearOptions = useMemo(() => [curYear - 3, curYear - 2, curYear - 1, curYear, curYear + 1], [curYear]);
  const todayISO = localDateISO(0);

  const canUserCancel = (r: LeaveRequest) => {
    const isOwner = myEmployeeId !== null && r.employee_id === myEmployeeId;
    if (r.status === "PENDING_MANAGER" || r.status === "PENDING_HR") {
      return isOwner || canManage;
    }
    if (r.status === "APPROVED") {
      if (canManage && !isOwner) return true;
      return isOwner && r.start_date >= todayISO;
    }
    return false;
  };

  const canUserRevise = (r: LeaveRequest) =>
    myEmployeeId !== null &&
    r.employee_id === myEmployeeId &&
    (r.status === "PENDING_MANAGER" || r.status === "PENDING_HR");

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Cuti & Approval"
        title="Cuti & Izin"
        description="Pantau saldo cuti tahunan, ajukan cuti atau izin, serta lacak persetujuan berjenjang Atasan → HR."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <Link href="/leaves/calendar" className="btn-secondary btn-sm">
              <IconCalendar size={15} />
              Kalender Cuti
            </Link>
            {canCreate && myEmployeeId && (
              <button
                type="button"
                className="btn-accent btn-sm"
                onClick={() => {
                  setRevising(null);
                  setReqModalOpen(true);
                }}
              >
                <IconPlus size={15} />
                Ajukan Cuti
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

      {/* Kartu Saldo Cuti Tahunan Pribadi */}
      {myBalance ? (
        <section className="space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-xs font-semibold uppercase tracking-wider text-muted">
              Saldo Cuti Tahunan Anda · {year}
            </h2>
            <button type="button" className="btn-ghost btn-sm text-xs" onClick={openLedger}>
              <IconFileText size={14} />
              Buku Besar Mutasi
            </button>
          </div>
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <StatCard
              label="Sisa saldo tersedia"
              value={`${formatDays(myBalance.remaining_days)} hari`}
              hint="Hangus akhir tahun (no carry-over)"
              tone="brand"
              icon={<IconBriefcase size={18} />}
            />
            <StatCard
              label="Hak cuti tahun ini"
              value={`${formatDays(myBalance.entitled_days)} hari`}
              hint={`Periode buku ${year}`}
              icon={<IconCalendar size={18} />}
            />
            <StatCard
              label="Sudah terpakai"
              value={`${formatDays(myBalance.used_days)} hari`}
              hint={myBalance.expired_days > 0 ? `Hangus: ${formatDays(myBalance.expired_days)} hari` : "Termasuk cuti bersama"}
              icon={<IconCheckCircle size={18} />}
            />
            <StatCard
              label="Menunggu persetujuan"
              value={`${formatDays(myBalance.pending_days)} hari`}
              hint="Direservasi hingga diputuskan"
              tone={myBalance.pending_days > 0 ? "warning" : "neutral"}
              icon={<IconClock size={18} />}
            />
          </div>
        </section>
      ) : (
        myEmployeeId &&
        balanceLoaded && (
          <Alert tone="info">
            Belum ada catatan saldo cuti tahunan untuk tahun buku <strong>{year}</strong>. Saldo tahun berjalan otomatis diinisialisasi sesuai masa kerja Anda.
          </Alert>
        )
      )}

      {/* Filter Bar */}
      <section className="card p-4">
        <div className="flex flex-wrap items-center gap-2.5">
          {showEmployeeCol && (
            <div className="relative w-full sm:w-56">
              <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
                <IconSearch size={15} />
              </span>
              <input
                className="input pl-9"
                placeholder="Cari nama, kode, jenis cuti…"
                value={q}
                onChange={(e) => {
                  setQ(e.target.value);
                  setPage(1);
                }}
              />
            </div>
          )}
          <select
            aria-label="Filter tahun"
            className="input w-28"
            value={year}
            onChange={(e) => {
              setYear(Number(e.target.value));
              setPage(1);
            }}
          >
            {yearOptions.map((y) => (
              <option key={y} value={y}>
                {y}
              </option>
            ))}
          </select>
          <select
            aria-label="Filter status"
            className="input w-44"
            value={status}
            onChange={(e) => {
              setStatus(e.target.value);
              setPage(1);
            }}
          >
            <option value="">Semua status</option>
            {Object.entries(LEAVE_STATUS_LABEL).map(([k, v]) => (
              <option key={k} value={k}>
                {v}
              </option>
            ))}
          </select>
          <select
            aria-label="Filter jenis cuti"
            className="input w-48"
            value={leaveTypeId}
            onChange={(e) => {
              setLeaveTypeId(e.target.value);
              setPage(1);
            }}
          >
            <option value="">Semua jenis cuti</option>
            {leaveTypes.map((lt) => (
              <option key={lt.id} value={lt.id}>
                {lt.name}
              </option>
            ))}
          </select>
          <button
            type="button"
            className="btn-ghost btn-sm ml-auto"
            onClick={() => {
              setYear(curYear);
              setStatus("");
              setLeaveTypeId("");
              setQ("");
              setPage(1);
            }}
          >
            <IconRefresh size={14} />
            Reset
          </button>
        </div>
      </section>

      {/* Tabel Riwayat Pengajuan */}
      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="text-[13px] font-medium text-ink">Riwayat pengajuan cuti &amp; izin</span>
            <span className="badge-neutral">{total} pengajuan</span>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[820px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                {showEmployeeCol && <th className="th-cell">Karyawan</th>}
                <th className="th-cell">Jenis Cuti</th>
                <th className="th-cell">Tanggal</th>
                <th className="th-cell">Durasi</th>
                <th className="th-cell">Status</th>
                <th className="th-cell text-right">Detail</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && items.length === 0 ? (
                <TableSkeleton cols={showEmployeeCol ? 6 : 5} rows={5} />
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={showEmployeeCol ? 6 : 5} className="table-stack-plain">
                    <EmptyState
                      icon={<IconBriefcase size={22} />}
                      title="Belum ada pengajuan cuti"
                      description="Pengajuan cuti atau izin pada tahun terpilih akan tampil di sini."
                    />
                  </td>
                </tr>
              ) : (
                items.map((r) => {
                  const hasEscalation = r.steps?.some((s) => s.is_escalated);
                  const hasDelegation = r.steps?.some((s) => s.is_delegated);
                  return (
                    <tr key={r.id} className="transition-colors hover:bg-subtle/50">
                      {showEmployeeCol && (
                        <td className="td-cell" data-label="Karyawan">
                          <div className="flex items-center gap-2.5">
                            <Avatar name={r.employee_name} size="sm" />
                            <div className="min-w-0">
                              <p className="truncate font-medium text-ink">{r.employee_name}</p>
                              <p className="truncate text-[11px] text-muted">
                                {r.employee_code}
                                {r.department_name ? ` · ${r.department_name}` : ""}
                              </p>
                            </div>
                          </div>
                        </td>
                      )}
                      <td className="td-cell" data-label="Jenis Cuti">
                        <p className="font-medium text-ink">{r.leave_type_name}</p>
                        <p className="text-[11px] text-muted">
                          {r.day_portion !== "FULL" ? DAY_PORTION_LABEL[r.day_portion] : r.is_paid ? "Berbayar" : "Tidak dibayar"}
                          {r.parent_request_id ? " · Revisi" : ""}
                        </p>
                      </td>
                      <td className="td-cell font-mono text-[13px] tabular-nums text-ink" data-label="Tanggal">
                        {r.start_date === r.end_date ? r.start_date : `${r.start_date} → ${r.end_date}`}
                      </td>
                      <td className="td-cell font-mono text-[13px] font-medium tabular-nums text-ink" data-label="Durasi">
                        {formatDays(r.total_working_days)} hari
                      </td>
                      <td className="td-cell" data-label="Status">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <StatusBadge tone={LEAVE_STATUS_TONE[r.status] ?? "neutral"} dot>
                            {LEAVE_STATUS_LABEL[r.status] ?? r.status}
                          </StatusBadge>
                          {hasDelegation && <span className="badge-info">Delegasi</span>}
                          {hasEscalation && <span className="badge-warning">Eskalasi</span>}
                        </div>
                      </td>
                      <td className="td-cell text-right" data-label="Detail">
                        <button
                          type="button"
                          onClick={() => {
                            setSelected(r);
                            setAttFallback(null);
                          }}
                          className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                        >
                          <IconEye size={14} /> Lihat
                        </button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {items.length > 0 && (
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

      {/* Modal Ajukan / Revisi Cuti */}
      <LeaveRequestModal
        open={reqModalOpen}
        leaveTypes={leaveTypes}
        workDays={workDays}
        myEmployeeId={myEmployeeId}
        revising={revising}
        onClose={() => {
          setReqModalOpen(false);
          setRevising(null);
        }}
        onSaved={async (_saved, wasRev) => {
          setReqModalOpen(false);
          setRevising(null);
          setInfo(wasRev ? "Revisi pengajuan cuti berhasil dikirim." : "Pengajuan cuti berhasil dikirim.");
          await Promise.all([loadRequests(), loadBalances()]);
        }}
      />

      {/* Modal Detail Pengajuan & Timeline Approval */}
      <Modal
        open={selected !== null}
        size="lg"
        icon={<IconBriefcase size={18} />}
        eyebrow="Detail pengajuan cuti"
        title={selected ? `${selected.leave_type_name} · ${selected.employee_name}` : ""}
        description={selected ? `${selected.employee_code} · Diajukan ${formatDateTimeShort(selected.created_at)}` : undefined}
        onClose={() => setSelected(null)}
        footer={
          selected && (
            <>
              {canUserRevise(selected) && (
                <button
                  type="button"
                  className="btn-secondary"
                  onClick={() => {
                    const target = selected;
                    setSelected(null);
                    setRevising(target);
                    setReqModalOpen(true);
                  }}
                >
                  Revisi
                </button>
              )}
              {canUserCancel(selected) && (
                <button
                  type="button"
                  className="btn-danger"
                  onClick={() => {
                    setCancelTarget(selected);
                    setCancelReason("");
                    setCancelErr(null);
                  }}
                >
                  {selected.status === "APPROVED" && (!canManage || selected.employee_id === myEmployeeId)
                    ? "Ajukan Pembatalan"
                    : "Batalkan"}
                </button>
              )}
              <button type="button" className="btn-secondary" onClick={() => setSelected(null)}>
                Tutup
              </button>
            </>
          )
        }
      >
        {selected && (
          <div className="space-y-5">
            <div className="flex flex-wrap items-center gap-2">
              <StatusBadge tone={LEAVE_STATUS_TONE[selected.status] ?? "neutral"} dot>
                {LEAVE_STATUS_LABEL[selected.status] ?? selected.status}
              </StatusBadge>
              {selected.parent_request_id && <span className="badge-neutral">Hasil revisi</span>}
              {!selected.is_paid && <span className="badge-warning">Tidak dibayar (Unpaid)</span>}
            </div>

            <dl className="grid gap-4 sm:grid-cols-2">
              <InfoField
                label="Tanggal cuti"
                value={selected.start_date === selected.end_date ? selected.start_date : `${selected.start_date} s.d. ${selected.end_date}`}
                mono
              />
              <InfoField
                label="Durasi"
                value={`${formatDays(selected.total_working_days)} hari (${DAY_PORTION_LABEL[selected.day_portion]})`}
              />
              <InfoField label="Alasan" value={selected.reason} className="sm:col-span-2" />
              {selected.cancellation_reason && (
                <InfoField label="Alasan pembatalan" value={selected.cancellation_reason} className="sm:col-span-2" />
              )}
            </dl>

            {selected.has_attachment && (
              <div className="flex flex-wrap items-center gap-2 border-t border-line pt-4">
                <button
                  type="button"
                  className="btn-secondary btn-sm"
                  disabled={attBusy}
                  onClick={() => openAttachment(selected.id)}
                >
                  <IconEye size={14} />
                  {attBusy ? "Menyiapkan…" : `Lihat lampiran (${selected.attachment_name || "dokumen"})`}
                </button>
              </div>
            )}

            {attErr && (
              <Alert tone="danger" onClose={() => setAttErr(null)}>
                {attErr}
              </Alert>
            )}
            {attFallback && (
              <Alert tone="warning" onClose={() => setAttFallback(null)}>
                Pop-up diblokir.{" "}
                <a href={attFallback} target="_blank" rel="noopener noreferrer" className="font-medium underline">
                  Buka lampiran
                </a>
              </Alert>
            )}

            {/* Timeline Approval */}
            {selected.steps && selected.steps.length > 0 && (
              <div className="space-y-2.5 border-t border-line pt-4">
                <p className="text-xs font-semibold uppercase tracking-wider text-muted">Alur Persetujuan</p>
                <ol className="space-y-2.5">
                  {selected.steps.map((st) => (
                    <li
                      key={st.id}
                      className="flex flex-wrap items-start justify-between gap-2 rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5 text-xs"
                    >
                      <div className="space-y-0.5">
                        <div className="flex flex-wrap items-center gap-1.5 font-medium text-ink">
                          <span>
                            Tahap {st.step_order}: {st.approver_role === "MANAGER" ? "Atasan Langsung" : "HR"}
                          </span>
                          {st.is_delegated && (
                            <span className="badge-info">
                              Atas Nama {st.original_approver_name || "Atasan"}
                            </span>
                          )}
                          {st.is_escalated && <span className="badge-warning">Eskalasi SLA</span>}
                        </div>
                        <p className="text-muted">
                          {st.acted_by_name
                            ? `Diputuskan oleh ${st.acted_by_name} · ${formatDateTimeShort(st.acted_at)}`
                            : st.assigned_approver_name
                              ? `Ditugaskan ke ${st.assigned_approver_name}`
                              : "Menunggu tim HR"}
                        </p>
                        {st.sla_due_at && st.decision === "PENDING" && (
                          <p className="text-[11px] text-amber-700">
                            Tenggat SLA: {formatDateTimeShort(st.sla_due_at)}
                          </p>
                        )}
                        {st.notes && <p className="pt-0.5 text-ink">&ldquo;{st.notes}&rdquo;</p>}
                      </div>
                      <StatusBadge
                        tone={
                          st.decision === "APPROVED"
                            ? "success"
                            : st.decision === "REJECTED"
                              ? "danger"
                              : st.decision === "PENDING"
                                ? "warning"
                                : "neutral"
                        }
                      >
                        {STEP_DECISION_LABEL[st.decision] ?? st.decision}
                      </StatusBadge>
                    </li>
                  ))}
                </ol>
              </div>
            )}
          </div>
        )}
      </Modal>

      {/* Modal Konfirmasi Pembatalan */}
      <Modal
        open={cancelTarget !== null}
        size="sm"
        eyebrow="Konfirmasi pembatalan"
        title={cancelTarget?.status === "APPROVED" && !canManage ? "Ajukan Pembatalan Cuti?" : "Batalkan Pengajuan Cuti?"}
        description={
          cancelTarget?.status === "APPROVED" && !canManage
            ? "Karena cuti sudah disetujui, permintaan pembatalan akan dikirim ke HR untuk verifikasi & pengembalian saldo (REFUND)."
            : "Riwayat pengajuan tetap tersimpan utuh dan saldo yang terpotong/terkunci akan dikembalikan."
        }
        onClose={() => !cancelBusy && setCancelTarget(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={cancelBusy} onClick={() => setCancelTarget(null)}>
              Kembali
            </button>
            <button type="submit" form="cancel-leave-form" className="btn-danger" disabled={cancelBusy}>
              {cancelBusy ? "Memproses…" : "Ya, Lanjutkan"}
            </button>
          </>
        }
      >
        <form id="cancel-leave-form" onSubmit={submitCancel} className="space-y-3">
          <FormError message={cancelErr} />
          <div>
            <label className="label" htmlFor="cancel-reason">
              Alasan pembatalan {cancelTarget?.status === "APPROVED" ? <span className="text-red-600">*</span> : "(opsional)"}
            </label>
            <textarea
              id="cancel-reason"
              rows={3}
              maxLength={500}
              className="input h-auto py-2"
              placeholder="Tuliskan alasan pembatalan…"
              value={cancelReason}
              onChange={(e) => setCancelReason(e.target.value)}
              required={cancelTarget?.status === "APPROVED"}
            />
          </div>
        </form>
      </Modal>

      {/* Modal Buku Besar Mutasi Saldo */}
      <Modal
        open={ledgerOpen}
        size="lg"
        icon={<IconFileText size={18} />}
        eyebrow="Buku besar mutasi (append-only)"
        title={`Mutasi Saldo Cuti Tahunan · ${year}`}
        description="Seluruh penambahan akrual, pemakaian cuti, pengembalian (refund), potongan cuti bersama, dan penyesuaian HR tercatat permanen."
        onClose={() => setLedgerOpen(false)}
        footer={
          <button type="button" className="btn-secondary" onClick={() => setLedgerOpen(false)}>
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
          <EmptyState title="Belum ada mutasi saldo" description="Belum ada catatan transaksi saldo untuk tahun ini." />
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
    </div>
  );
}
