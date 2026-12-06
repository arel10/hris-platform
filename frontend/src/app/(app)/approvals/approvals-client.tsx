"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { Alert, Avatar, EmptyState, InfoField, PageHeader, StatusBadge } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconCheckCircle,
  IconClock,
  IconEye,
  IconPlus,
  IconRefresh,
  IconUsers,
} from "@/components/icons";
import {
  DAY_PORTION_LABEL,
  delegationStatusMeta,
  formatDateTimeShort,
  formatDays,
  formatTimeClock,
  type ApprovalDelegation,
  type InboxItem,
  type InboxResponse,
} from "@/lib/leave-types";

interface Props {
  canDelegate: boolean;
  delegateAll: boolean;
  myEmployeeId: string | null;
}

interface Candidate {
  employee_id: string;
  employee_code: string;
  full_name: string;
  department_name: string;
}

const REQ_TYPE_BADGE: Record<InboxItem["request_type"], { label: string; cls: string }> = {
  LEAVE: { label: "Cuti / Izin", cls: "badge-info" },
  LEAVE_CANCEL: { label: "Batal Cuti", cls: "badge-warning" },
  ATTENDANCE_CORRECTION: { label: "Koreksi Absensi", cls: "badge-neutral" },
  OVERTIME: { label: "Lembur (SPL)", cls: "badge-brand" },
};

export function ApprovalsClient({ canDelegate, delegateAll, myEmployeeId }: Props) {
  const todayISO = localDateISO(0);
  const [section, setSection] = useState<"inbox" | "delegations">("inbox");
  const [typeFilter, setTypeFilter] = useState<"ALL" | "LEAVE" | "ATTENDANCE_CORRECTION" | "OVERTIME">("ALL");

  const [inbox, setInbox] = useState<InboxResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [forbidden, setForbidden] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  // Detail & Decision modal
  const [detailItem, setDetailItem] = useState<InboxItem | null>(null);
  const [deciding, setDeciding] = useState<{ item: InboxItem; action: "APPROVED" | "REJECTED" } | null>(null);
  const [approvedMinutes, setApprovedMinutes] = useState("");
  const [notes, setNotes] = useState("");
  const [decBusy, setDecBusy] = useState(false);
  const [decErr, setDecErr] = useState<string | null>(null);

  // Attachment preview
  const [attBusyId, setAttBusyId] = useState<string | null>(null);
  const [attFallback, setAttFallback] = useState<string | null>(null);

  // Delegations
  const [delegations, setDelegations] = useState<ApprovalDelegation[]>([]);
  const [delLoading, setDelLoading] = useState(false);
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [candidatesLoading, setCandidatesLoading] = useState(false);
  const [delModalOpen, setDelModalOpen] = useState(false);
  const [delegatorId, setDelegatorId] = useState("");
  const [delegateeId, setDelegateeId] = useState("");
  const [delStart, setDelStart] = useState(() => localDateISO(0));
  const [delEnd, setDelEnd] = useState(() => localDateISO(0));
  const [delReason, setDelReason] = useState("");
  const [delBusy, setDelBusy] = useState(false);
  const [delErr, setDelErr] = useState<string | null>(null);
  const [deactivateTarget, setDeactivateTarget] = useState<ApprovalDelegation | null>(null);
  const [deactivateBusy, setDeactivateBusy] = useState(false);

  const loadInbox = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const qs = typeFilter !== "ALL" ? `?type=${typeFilter}` : "";
        const { data } = await api<InboxResponse>(`/approvals/inbox${qs}`, { signal });
        setInbox(data);
        setForbidden(false);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        if (e instanceof ApiError && e.status === 403) {
          setForbidden(true);
          setInbox(null);
          setError("Anda tidak memiliki tugas persetujuan atau delegasi aktif saat ini.");
        } else {
          setError(e instanceof ApiError ? e.message : "Gagal memuat Approval Inbox.");
        }
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [typeFilter],
  );

  const loadDelegations = useCallback(async () => {
    if (!canDelegate) return;
    setDelLoading(true);
    setCandidatesLoading(true);
    try {
      const [dRes, cRes] = await Promise.all([
        api<ApprovalDelegation[]>("/approvals/delegations"),
        api<Candidate[]>("/approvals/delegation-candidates"),
      ]);
      setDelegations(dRes.data);
      setCandidates(cRes.data);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat daftar delegasi.");
    } finally {
      setDelLoading(false);
      setCandidatesLoading(false);
    }
  }, [canDelegate]);

  useEffect(() => {
    const ctrl = new AbortController();
    loadInbox(ctrl.signal);
    return () => ctrl.abort();
  }, [loadInbox]);

  useEffect(() => {
    if (section === "delegations") {
      loadDelegations();
    }
  }, [section, loadDelegations]);

  function decisionEndpoint(item: InboxItem): string {
    if (item.request_type === "ATTENDANCE_CORRECTION") {
      return `/attendance/corrections/${item.request_id}/decision`;
    }
    if (item.request_type === "OVERTIME") {
      return `/overtime/requests/${item.request_id}/decision`;
    }
    return `/leaves/requests/${item.request_id}/decision`;
  }

  function openDecision(item: InboxItem, action: "APPROVED" | "REJECTED") {
    setDeciding({ item, action });
    setApprovedMinutes(item.planned_minutes ? String(item.planned_minutes) : "");
    setNotes("");
    setDecErr(null);
  }

  async function submitDecision(e: React.FormEvent) {
    e.preventDefault();
    if (!deciding) return;
    if (deciding.action === "REJECTED" && notes.trim().length < 3) {
      setDecErr("Alasan penolakan wajib diisi minimal 3 karakter.");
      return;
    }
    const body: Record<string, unknown> = { decision: deciding.action, notes: notes.trim() };
    if (deciding.item.request_type === "OVERTIME" && deciding.action === "APPROVED" && approvedMinutes.trim()) {
      const mins = Number(approvedMinutes);
      const maxMin = deciding.item.planned_minutes || 720;
      if (!Number.isInteger(mins) || mins < 15 || mins > maxMin) {
        setDecErr(`Durasi disetujui harus antara 15 hingga ${maxMin} menit.`);
        return;
      }
      body.approved_minutes = mins;
    }

    setDecBusy(true);
    setDecErr(null);
    try {
      await api(decisionEndpoint(deciding.item), { method: "POST", body });
      setInfo(
        `${deciding.item.title} milik ${deciding.item.employee_name} berhasil ${
          deciding.action === "APPROVED" ? "disetujui" : "ditolak"
        }.`,
      );
      setDeciding(null);
      setDetailItem(null);
      setNotes("");
      await loadInbox();
    } catch (err) {
      setDecErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan keputusan.");
    } finally {
      setDecBusy(false);
    }
  }

  async function openAttachment(item: InboxItem) {
    setAttBusyId(item.request_id);
    setAttFallback(null);
    try {
      const urlPath =
        item.request_type === "ATTENDANCE_CORRECTION"
          ? `/attendance/corrections/${item.request_id}/attachment`
          : `/leaves/requests/${item.request_id}/attachment`;
      const { data } = await api<{ url: string }>(urlPath);
      const parsed = new URL(data.url);
      if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
        throw new Error("Tautan lampiran tidak valid.");
      }
      const win = window.open(parsed.toString(), "_blank", "noopener,noreferrer");
      if (!win) setAttFallback(parsed.toString());
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal membuka lampiran.");
    } finally {
      setAttBusyId(null);
    }
  }

  async function submitDelegation(e: React.FormEvent) {
    e.preventDefault();
    const effectiveDelegator = delegateAll ? delegatorId || myEmployeeId || "" : myEmployeeId || "";
    if (delegateAll && !myEmployeeId && !delegatorId) {
      setDelErr("Pilih karyawan pemberi wewenang delegasi.");
      return;
    }
    if (!delegateeId) {
      setDelErr("Pilih rekan penerima delegasi.");
      return;
    }
    if (effectiveDelegator && effectiveDelegator === delegateeId) {
      setDelErr("Penerima delegasi tidak boleh sama dengan pemberi wewenang.");
      return;
    }
    if (delEnd < delStart) {
      setDelErr("Tanggal selesai delegasi harus sama atau setelah tanggal mulai.");
      return;
    }
    if (delEnd < todayISO) {
      setDelErr("Tanggal selesai delegasi tidak boleh di masa lalu.");
      return;
    }
    setDelBusy(true);
    setDelErr(null);
    try {
      const body: Record<string, unknown> = {
        delegatee_employee_id: delegateeId,
        start_date: delStart,
        end_date: delEnd,
        reason: delReason.trim(),
      };
      if (delegateAll && delegatorId) {
        body.delegator_employee_id = delegatorId;
      }
      await api("/approvals/delegations", { method: "POST", body });
      setDelModalOpen(false);
      setDelegatorId("");
      setDelegateeId("");
      setDelStart(localDateISO(0));
      setDelEnd(localDateISO(0));
      setDelReason("");
      setInfo("Delegasi wewenang approval berhasil dibuat.");
      await loadDelegations();
    } catch (err) {
      setDelErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal membuat delegasi.");
    } finally {
      setDelBusy(false);
    }
  }

  async function confirmDeactivate() {
    if (!deactivateTarget) return;
    setDeactivateBusy(true);
    try {
      await api(`/approvals/delegations/${deactivateTarget.id}/deactivate`, { method: "PATCH" });
      setInfo("Delegasi approval berhasil dinonaktifkan dan pengajuan pending dikembalikan ke atasan asal.");
      setDeactivateTarget(null);
      await loadDelegations();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal menonaktifkan delegasi.");
    } finally {
      setDeactivateBusy(false);
    }
  }

  const counts = inbox?.counts ?? { total: 0, leave: 0, leave_cancel: 0, correction: 0, overtime: 0 };

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Cuti & Approval"
        title="Approval Inbox"
        description="Pusat persetujuan terpadu untuk pengajuan Cuti & Izin, Koreksi Absensi, Lembur (SPL), serta pengaturan delegasi."
        actions={
          <div className="flex flex-wrap items-center gap-2">
            {canDelegate && (
              <div
                role="tablist"
                aria-label="Bagian Approval"
                className="inline-flex rounded-xl border border-line bg-surface p-0.5 text-xs font-medium"
              >
                <button
                  type="button"
                  role="tab"
                  aria-selected={section === "inbox"}
                  onClick={() => setSection("inbox")}
                  className={`rounded-lg px-3 py-1.5 transition ${
                    section === "inbox" ? "bg-ink text-white" : "text-muted hover:text-ink"
                  }`}
                >
                  Inbox ({counts.total})
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={section === "delegations"}
                  onClick={() => setSection("delegations")}
                  className={`rounded-lg px-3 py-1.5 transition ${
                    section === "delegations" ? "bg-ink text-white" : "text-muted hover:text-ink"
                  }`}
                >
                  Delegasi
                </button>
              </div>
            )}
            <button
              type="button"
              className="btn-secondary btn-sm"
              onClick={() => (section === "inbox" ? loadInbox() : loadDelegations())}
            >
              <IconRefresh size={14} />
              Muat ulang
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
      {attFallback && (
        <Alert tone="warning" onClose={() => setAttFallback(null)}>
          Pop-up diblokir.{" "}
          <a href={attFallback} target="_blank" rel="noopener noreferrer" className="font-medium underline">
            Buka lampiran
          </a>
        </Alert>
      )}

      {section === "inbox" ? (
        forbidden ? null : (
          <>
            <div role="tablist" aria-label="Filter kategori inbox" className="flex flex-wrap items-center gap-2">
              {(
                [
                  { key: "ALL", label: "Semua", count: counts.total },
                  { key: "LEAVE", label: "Cuti & Izin", count: counts.leave + counts.leave_cancel },
                  { key: "ATTENDANCE_CORRECTION", label: "Koreksi Absensi", count: counts.correction },
                  { key: "OVERTIME", label: "Lembur (SPL)", count: counts.overtime },
                ] as const
              ).map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  role="tab"
                  aria-selected={typeFilter === tab.key}
                  onClick={() => setTypeFilter(tab.key)}
                  className={`inline-flex items-center gap-1.5 rounded-xl border px-3.5 py-2 text-xs font-medium transition ${
                    typeFilter === tab.key
                      ? "border-ink bg-ink text-white"
                      : "border-line bg-surface text-muted hover:border-line-strong hover:text-ink"
                  }`}
                >
                  <span>{tab.label}</span>
                  <span
                    className={`rounded-full px-1.5 py-0.5 font-mono text-[10px] ${
                      typeFilter === tab.key ? "bg-white/20 text-white" : "bg-subtle text-ink"
                    }`}
                  >
                    {tab.count}
                  </span>
                </button>
              ))}
            </div>

            {loading && !inbox ? (
              <div className="space-y-3">
                <div className="skeleton h-28 rounded-2xl" />
                <div className="skeleton h-28 rounded-2xl" />
              </div>
            ) : !inbox || inbox.items.length === 0 ? (
              <section className="card p-6">
                <EmptyState
                  icon={<IconCheckCircle size={24} />}
                  title="Semua persetujuan sudah beres"
                  description="Tidak ada permintaan yang menunggu persetujuan Anda pada kategori ini."
                />
              </section>
            ) : (
              <div className="space-y-3">
                {inbox.items.map((item) => {
                  const badge = REQ_TYPE_BADGE[item.request_type];
                  return (
                    <article
                      key={`${item.request_type}-${item.request_id}`}
                      className="card flex flex-col gap-4 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5"
                    >
                      <div className="min-w-0 flex-1 space-y-2">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className={badge.cls}>{badge.label}</span>
                          {item.is_paid === false && <span className="badge-warning">Unpaid</span>}
                          {item.is_delegated && (
                            <span className="badge-info">
                              Atas Nama {item.delegated_from_name || "Atasan"} (Delegasi)
                            </span>
                          )}
                          {item.is_escalated && <span className="badge-danger">Eskalasi SLA</span>}
                          {item.exceeds_limit && <span className="badge-warning">Melebihi batas PP 35/2021</span>}
                          {item.sla_due_at && (
                            <span className="inline-flex items-center gap-1 text-[11px] font-medium text-amber-700">
                              <IconClock size={12} /> SLA: {formatDateTimeShort(item.sla_due_at)}
                            </span>
                          )}
                        </div>

                        <div className="flex items-start gap-3">
                          <Avatar name={item.employee_name} size="sm" />
                          <div className="min-w-0 space-y-0.5">
                            <p className="text-sm font-semibold text-ink">
                              {item.employee_name}{" "}
                              <span className="text-xs font-normal text-muted">
                                ({item.employee_code}
                                {item.department_name ? ` · ${item.department_name}` : ""})
                              </span>
                            </p>
                            <p className="text-[13px] font-medium text-ink">
                              {item.subtitle} · <span className="font-mono">{item.date_summary}</span>
                            </p>
                            {item.request_type === "ATTENDANCE_CORRECTION" && (
                              <p className="font-mono text-xs text-ink">
                                Usulan jam: Masuk <strong>{formatTimeClock(item.requested_check_in)}</strong> → Pulang{" "}
                                <strong>{formatTimeClock(item.requested_check_out)}</strong>
                              </p>
                            )}
                            {item.request_type === "OVERTIME" && item.planned_start_at && item.planned_end_at && (
                              <p className="font-mono text-xs text-ink">
                                Rencana: {formatTimeClock(item.planned_start_at)}–{formatTimeClock(item.planned_end_at)} (
                                {item.planned_minutes} mnt · pengali {item.multiplier_hours?.toFixed(2)}×)
                              </p>
                            )}
                            <p className="text-xs leading-relaxed text-muted">{item.reason}</p>
                            {item.manager_notes && item.status === "PENDING_HR" && (
                              <p className="text-[11px] text-emerald-700">
                                Catatan Atasan: &ldquo;{item.manager_notes}&rdquo;
                              </p>
                            )}
                          </div>
                        </div>
                      </div>

                      <div className="flex shrink-0 flex-wrap items-center gap-2 sm:justify-end">
                        <button type="button" className="btn-ghost btn-sm" onClick={() => setDetailItem(item)}>
                          Detail
                        </button>
                        {item.has_attachment && (
                          <button
                            type="button"
                            className="btn-secondary btn-sm"
                            disabled={attBusyId === item.request_id}
                            onClick={() => openAttachment(item)}
                          >
                            <IconEye size={14} />
                            Lampiran
                          </button>
                        )}
                        <button
                          type="button"
                          className="btn-secondary btn-sm text-red-700 hover:border-red-300 hover:bg-red-50"
                          onClick={() => openDecision(item, "REJECTED")}
                        >
                          Tolak
                        </button>
                        <button
                          type="button"
                          className="btn-accent btn-sm"
                          onClick={() => openDecision(item, "APPROVED")}
                        >
                          <IconCheckCircle size={14} />
                          Setujui
                        </button>
                      </div>
                    </article>
                  );
                })}
              </div>
            )}
          </>
        )
      ) : (
        <section className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-[13px] text-muted">
              Atur delegasi sementara saat Anda sedang cuti atau dinas luar. Pengajuan cuti tim (termasuk yang masih menunggu) akan otomatis dialihkan ke penerima delegasi.
            </p>
            <button
              type="button"
              className="btn-accent btn-sm"
              onClick={() => {
                setDelErr(null);
                setDelStart(localDateISO(0));
                setDelEnd(localDateISO(0));
                setDelModalOpen(true);
              }}
            >
              <IconPlus size={15} />
              Buat Delegasi
            </button>
          </div>

          <div className="table-shell">
            <div className="overflow-x-auto">
              <table className="table-stack w-full min-w-[700px] text-left max-md:min-w-0">
                <thead className="border-b border-line bg-subtle">
                  <tr>
                    <th className="th-cell">Pemberi Wewenang</th>
                    <th className="th-cell">Penerima Delegasi</th>
                    <th className="th-cell">Periode Aktif</th>
                    <th className="th-cell">Alasan</th>
                    <th className="th-cell">Status</th>
                    <th className="th-cell text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line/80">
                  {delLoading ? (
                    <tr>
                      <td colSpan={6} className="p-6 text-center text-xs text-muted">
                        Memuat daftar delegasi…
                      </td>
                    </tr>
                  ) : delegations.length === 0 ? (
                    <tr>
                      <td colSpan={6} className="table-stack-plain">
                        <EmptyState
                          icon={<IconUsers size={22} />}
                          title="Belum ada delegasi approval"
                          description="Delegasi yang aktif akan mengarahkan persetujuan cuti tim ke rekan yang ditunjuk dengan label 'Atas Nama'."
                        />
                      </td>
                    </tr>
                  ) : (
                    delegations.map((d) => {
                      const st = delegationStatusMeta(d, todayISO);
                      return (
                        <tr key={d.id} className="hover:bg-subtle/40">
                          <td className="td-cell font-medium text-ink" data-label="Pemberi">
                            {d.delegator_name} <span className="text-xs text-muted">({d.delegator_code})</span>
                          </td>
                          <td className="td-cell font-medium text-ink" data-label="Penerima">
                            {d.delegatee_name} <span className="text-xs text-muted">({d.delegatee_code})</span>
                          </td>
                          <td className="td-cell font-mono text-xs tabular-nums text-ink" data-label="Periode">
                            {d.start_date} → {d.end_date}
                          </td>
                          <td className="td-cell text-xs text-muted" data-label="Alasan">
                            {d.reason || "—"}
                          </td>
                          <td className="td-cell" data-label="Status">
                            <StatusBadge tone={st.tone} dot>
                              {st.label}
                            </StatusBadge>
                          </td>
                          <td className="td-cell text-right" data-label="Aksi">
                            {d.is_active &&
                              d.end_date >= todayISO &&
                              (delegateAll || d.delegator_employee_id === myEmployeeId) && (
                                <button
                                  type="button"
                                  className="inline-flex min-h-9 items-center text-xs font-medium text-red-600 hover:underline"
                                  onClick={() => setDeactivateTarget(d)}
                                >
                                  Nonaktifkan
                                </button>
                              )}
                          </td>
                        </tr>
                      );
                    })
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </section>
      )}

      {/* Modal Detail Permintaan Inbox */}
      <Modal
        open={detailItem !== null}
        size="md"
        eyebrow={detailItem ? REQ_TYPE_BADGE[detailItem.request_type].label : ""}
        title={detailItem ? `${detailItem.title} · ${detailItem.employee_name}` : ""}
        description={
          detailItem ? `${detailItem.employee_code} · Diajukan ${formatDateTimeShort(detailItem.created_at)}` : undefined
        }
        onClose={() => setDetailItem(null)}
        footer={
          detailItem && (
            <>
              <button type="button" className="btn-secondary" onClick={() => setDetailItem(null)}>
                Tutup
              </button>
              <button
                type="button"
                className="btn-danger"
                onClick={() => openDecision(detailItem, "REJECTED")}
              >
                Tolak
              </button>
              <button
                type="button"
                className="btn-accent"
                onClick={() => openDecision(detailItem, "APPROVED")}
              >
                Setujui
              </button>
            </>
          )
        }
      >
        {detailItem && (
          <dl className="grid gap-3.5 sm:grid-cols-2">
            <InfoField label="Tanggal" value={detailItem.date_summary} mono />
            <InfoField label="Ringkasan" value={detailItem.subtitle} />
            {detailItem.day_portion && (
              <InfoField
                label="Durasi & Porsi"
                value={`${formatDays(detailItem.total_working_days ?? 0)} hari · ${DAY_PORTION_LABEL[detailItem.day_portion]}`}
              />
            )}
            {detailItem.sla_due_at && (
              <InfoField label="Tenggat SLA" value={formatDateTimeShort(detailItem.sla_due_at)} />
            )}
            {detailItem.request_type === "ATTENDANCE_CORRECTION" && (
              <>
                <InfoField label="Usulan Check-In" value={formatTimeClock(detailItem.requested_check_in)} mono />
                <InfoField label="Usulan Check-Out" value={formatTimeClock(detailItem.requested_check_out)} mono />
              </>
            )}
            {detailItem.request_type === "OVERTIME" && (
              <>
                <InfoField
                  label="Jam Lembur Rencana"
                  value={`${formatTimeClock(detailItem.planned_start_at)} – ${formatTimeClock(detailItem.planned_end_at)}`}
                  mono
                />
                <InfoField
                  label="Estimasi Pengali PP 35"
                  value={`${detailItem.multiplier_hours?.toFixed(2) ?? "0"}× jam`}
                  mono
                />
              </>
            )}
            <InfoField
              label={detailItem.request_type === "LEAVE_CANCEL" ? "Alasan Pembatalan" : "Alasan Pengajuan"}
              value={detailItem.reason}
              className="sm:col-span-2"
            />
            {detailItem.request_type === "LEAVE_CANCEL" && detailItem.original_reason && (
              <InfoField label="Alasan Cuti Awal" value={detailItem.original_reason} className="sm:col-span-2" />
            )}
            {detailItem.manager_notes && (
              <InfoField label="Catatan Tahap Atasan" value={detailItem.manager_notes} className="sm:col-span-2" />
            )}
          </dl>
        )}
      </Modal>

      {/* Modal Keputusan Approve / Reject */}
      <Modal
        open={deciding !== null}
        size="sm"
        eyebrow={deciding?.action === "APPROVED" ? "Konfirmasi persetujuan" : "Konfirmasi penolakan"}
        title={deciding?.action === "APPROVED" ? "Setujui permintaan ini?" : "Tolak permintaan ini?"}
        description={
          deciding
            ? `${deciding.item.employee_name} · ${deciding.item.subtitle} (${deciding.item.date_summary})`
            : undefined
        }
        onClose={() => !decBusy && setDeciding(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={decBusy} onClick={() => setDeciding(null)}>
              Batal
            </button>
            <button
              type="submit"
              form="inbox-decision-form"
              className={deciding?.action === "APPROVED" ? "btn-accent" : "btn-danger"}
              disabled={decBusy}
            >
              {decBusy ? "Menyimpan…" : deciding?.action === "APPROVED" ? "Ya, Setujui" : "Ya, Tolak"}
            </button>
          </>
        }
      >
        <form id="inbox-decision-form" onSubmit={submitDecision} className="space-y-3">
          <FormError message={decErr} />
          {deciding?.item.request_type === "OVERTIME" && deciding.action === "APPROVED" && (
            <div>
              <label className="label" htmlFor="dec-ot-min">
                Durasi lembur disetujui (menit, maks {deciding.item.planned_minutes})
              </label>
              <input
                id="dec-ot-min"
                type="number"
                min={15}
                max={deciding.item.planned_minutes || 720}
                className="input font-mono"
                value={approvedMinutes}
                onChange={(e) => setApprovedMinutes(e.target.value)}
                required
              />
            </div>
          )}
          <div>
            <label className="label" htmlFor="dec-notes">
              Catatan keputusan{" "}
              {deciding?.action === "REJECTED" ? <span className="text-red-600">(wajib)</span> : "(opsional)"}
            </label>
            <textarea
              id="dec-notes"
              rows={3}
              maxLength={500}
              className="input h-auto py-2"
              placeholder={
                deciding?.action === "REJECTED"
                  ? "Jelaskan alasan penolakan…"
                  : "Catatan singkat persetujuan (opsional)…"
              }
              value={notes}
              onChange={(e) => setNotes(e.target.value)}
              required={deciding?.action === "REJECTED"}
            />
          </div>
        </form>
      </Modal>

      {/* Modal Buat Delegasi */}
      <Modal
        open={delModalOpen}
        size="md"
        icon={<IconUsers size={18} />}
        eyebrow="Delegasi wewenang"
        title="Atur Delegasi Approval"
        description="Selama periode aktif, pengajuan cuti bawahan (termasuk yang sudah menunggu) akan otomatis diarahkan ke penerima delegasi."
        onClose={() => !delBusy && setDelModalOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={delBusy} onClick={() => setDelModalOpen(false)}>
              Batal
            </button>
            <button type="submit" form="delegation-form" className="btn-accent" disabled={delBusy || candidatesLoading}>
              {delBusy ? "Menyimpan…" : "Simpan Delegasi"}
            </button>
          </>
        }
      >
        <form id="delegation-form" onSubmit={submitDelegation} className="space-y-4">
          <FormError message={delErr} />
          {delegateAll && (
            <div>
              <label className="label" htmlFor="del-from">
                Pemberi wewenang {!myEmployeeId ? <span className="text-red-600">*</span> : "(kosongkan untuk diri sendiri)"}
              </label>
              <select
                id="del-from"
                className="input"
                value={delegatorId}
                required={!myEmployeeId}
                onChange={(e) => {
                  const val = e.target.value;
                  setDelegatorId(val);
                  if (val && val === delegateeId) setDelegateeId("");
                }}
              >
                {myEmployeeId ? <option value="">Diri sendiri</option> : <option value="">Pilih pemberi wewenang…</option>}
                {candidates.map((c) => (
                  <option key={c.employee_id} value={c.employee_id}>
                    {c.full_name} ({c.employee_code} · {c.department_name || "—"})
                  </option>
                ))}
              </select>
            </div>
          )}
          <div>
            <label className="label" htmlFor="del-to">
              Penerima delegasi <span className="text-red-600">*</span>
            </label>
            <select
              id="del-to"
              className="input"
              disabled={candidatesLoading}
              value={delegateeId}
              onChange={(e) => setDelegateeId(e.target.value)}
              required
            >
              <option value="">{candidatesLoading ? "Memuat daftar karyawan…" : "Pilih karyawan aktif…"}</option>
              {candidates
                .filter((c) => c.employee_id !== (delegatorId || myEmployeeId))
                .map((c) => (
                  <option key={c.employee_id} value={c.employee_id}>
                    {c.full_name} ({c.employee_code} · {c.department_name || "—"})
                  </option>
                ))}
            </select>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="del-start">
                Tanggal mulai <span className="text-red-600">*</span>
              </label>
              <input
                id="del-start"
                type="date"
                min={todayISO}
                className="input"
                value={delStart}
                onChange={(e) => {
                  setDelStart(e.target.value);
                  if (delEnd < e.target.value) setDelEnd(e.target.value);
                }}
                required
              />
            </div>
            <div>
              <label className="label" htmlFor="del-end">
                Tanggal selesai <span className="text-red-600">*</span>
              </label>
              <input
                id="del-end"
                type="date"
                className="input"
                min={delStart < todayISO ? todayISO : delStart}
                value={delEnd}
                onChange={(e) => setDelEnd(e.target.value)}
                required
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="del-reason">
              Alasan delegasi (opsional)
            </label>
            <input
              id="del-reason"
              className="input"
              maxLength={300}
              placeholder="Contoh: Cuti tahunan / dinas luar kota"
              value={delReason}
              onChange={(e) => setDelReason(e.target.value)}
            />
          </div>
        </form>
      </Modal>

      {/* Modal Konfirmasi Nonaktifkan Delegasi */}
      <Modal
        open={deactivateTarget !== null}
        size="sm"
        eyebrow="Konfirmasi pencabutan"
        title="Nonaktifkan delegasi ini?"
        description={
          deactivateTarget
            ? `Delegasi dari ${deactivateTarget.delegator_name} kepada ${deactivateTarget.delegatee_name} akan dicabut, dan pengajuan cuti yang masih tertunda akan dikembalikan ke atasan asal.`
            : undefined
        }
        onClose={() => !deactivateBusy && setDeactivateTarget(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={deactivateBusy} onClick={() => setDeactivateTarget(null)}>
              Batal
            </button>
            <button type="button" className="btn-danger" disabled={deactivateBusy} onClick={confirmDeactivate}>
              {deactivateBusy ? "Memproses…" : "Ya, Nonaktifkan"}
            </button>
          </>
        }
      >
        <p className="text-xs text-muted">
          Tindakan ini dicatat dalam Audit Log dan langsung memulihkan jalur persetujuan standar.
        </p>
      </Modal>
    </div>
  );
}
