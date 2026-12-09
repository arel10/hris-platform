"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { useDebouncedValue } from "@/lib/use-debounce";
import { Alert, Avatar, EmptyState, InfoField, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconAlertTriangle,
  IconCheckCircle,
  IconClock,
  IconEye,
  IconFileText,
  IconRefresh,
  IconSearch,
} from "@/components/icons";
import {
  ATT_STATUS_LABEL,
  ATT_STATUS_TONE,
  WORK_MODE_LABEL,
  formatMinutes,
  formatTimeShort,
  type AttendanceRecord,
} from "@/lib/attendance-types";
import { CheckinCard } from "./checkin-card";

interface Props {
  canCheckin: boolean;
  readScope: Scope;
  canManage: boolean;
  canRequestCorrection: boolean;
  canRequestOvertime: boolean;
  initialOnlyReview?: boolean;
}

export function AttendanceClient({
  canCheckin,
  readScope,
  canManage,
  canRequestCorrection,
  canRequestOvertime,
  initialOnlyReview = false,
}: Props) {
  const canReadList = readScope !== "NONE";
  const showEmployeeCol = readScope !== "SELF";

  const [items, setItems] = useState<AttendanceRecord[]>([]);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(canReadList);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const [from, setFrom] = useState(() => localDateISO(30));
  const [to, setTo] = useState(() => localDateISO(0));
  const [status, setStatus] = useState("");
  const [workMode, setWorkMode] = useState("");
  const [onlyReview, setOnlyReview] = useState(initialOnlyReview);
  const [q, setQ] = useState("");
  const debouncedQ = useDebouncedValue(q, 250);

  const [selected, setSelected] = useState<AttendanceRecord | null>(null);
  const [reviewNotes, setReviewNotes] = useState("");
  const [reviewBusy, setReviewBusy] = useState(false);
  const [reviewErr, setReviewErr] = useState<string | null>(null);
  const [selfieLoading, setSelfieLoading] = useState<"in" | "out" | null>(null);
  const [selfieFallback, setSelfieFallback] = useState<string | null>(null);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      if (!canReadList) return;
      setLoading(true);
      try {
        const params = new URLSearchParams({ page: String(page), per_page: "20" });
        if (from) params.set("from", from);
        if (to) params.set("to", to);
        if (status) params.set("status", status);
        if (workMode) params.set("work_mode", workMode);
        if (onlyReview) params.set("requires_review", "true");
        if (debouncedQ.trim()) params.set("q", debouncedQ.trim());

        const res = await api<AttendanceRecord[]>(`/attendance/records?${params}`, { signal });
        setItems(res.data);
        setPages(Number(res.meta.total_pages) || 1);
        setTotal(Number(res.meta.total_items) || res.data.length);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat riwayat kehadiran.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [canReadList, page, from, to, status, workMode, onlyReview, debouncedQ],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  async function openSelfie(recId: string, kind: "in" | "out") {
    setSelfieLoading(kind);
    setReviewErr(null);
    setSelfieFallback(null);
    try {
      const { data } = await api<{ url: string }>(`/attendance/records/${recId}/selfie?type=${kind}`);
      const parsed = new URL(data.url);
      if (parsed.protocol !== "https:" && parsed.protocol !== "http:") {
        throw new Error("Tautan foto tidak valid.");
      }
      const win = window.open(parsed.toString(), "_blank", "noopener,noreferrer");
      if (!win) setSelfieFallback(parsed.toString());
    } catch (e) {
      setReviewErr(e instanceof ApiError ? e.message : "Gagal membuka foto selfie.");
    } finally {
      setSelfieLoading(null);
    }
  }

  async function markReviewed(e: React.FormEvent) {
    e.preventDefault();
    if (!selected) return;
    setReviewBusy(true);
    setReviewErr(null);
    try {
      const { data } = await api<AttendanceRecord>(`/attendance/records/${selected.id}/review`, {
        method: "POST",
        body: { notes: reviewNotes },
      });
      setSelected(data);
      setInfo(`Anomali kehadiran ${data.employee_name} (${data.attendance_date}) telah ditandai selesai ditinjau.`);
      await load();
    } catch (err) {
      setReviewErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menandai tinjauan.");
    } finally {
      setReviewBusy(false);
    }
  }

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Kehadiran"
        title="Absensi Harian"
        description="Catat kehadiran harian dengan GPS & geofence kantor, serta pantau riwayat dan anomali kehadiran."
        actions={
          (canRequestCorrection || canRequestOvertime) ? (
            <Link href="/attendance/requests" className="btn-secondary btn-sm">
              <IconFileText size={15} />
              Koreksi &amp; Lembur
            </Link>
          ) : undefined
        }
      />

      {canCheckin && <CheckinCard onMutated={() => load()} />}

      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}
      {error && (
        <Alert tone="danger" title="Gagal memuat data" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {canReadList && (
        <>
          <section className="card p-4">
            <div className="flex flex-wrap items-center gap-2.5">
              {showEmployeeCol && (
                <div className="relative w-full sm:w-56">
                  <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
                    <IconSearch size={15} />
                  </span>
                  <input
                    className="input pl-9"
                    placeholder="Cari nama atau kode…"
                    value={q}
                    onChange={(e) => {
                      setQ(e.target.value);
                      setPage(1);
                    }}
                  />
                </div>
              )}
              <input
                type="date"
                aria-label="Dari tanggal"
                className="input w-40"
                value={from}
                onChange={(e) => {
                  setFrom(e.target.value);
                  setPage(1);
                }}
              />
              <input
                type="date"
                aria-label="Sampai tanggal"
                className="input w-40"
                value={to}
                onChange={(e) => {
                  setTo(e.target.value);
                  setPage(1);
                }}
              />
              <select
                aria-label="Filter status"
                className="input w-40"
                value={status}
                onChange={(e) => {
                  setStatus(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua status</option>
                {Object.entries(ATT_STATUS_LABEL).map(([k, v]) => (
                  <option key={k} value={k}>
                    {v}
                  </option>
                ))}
              </select>
              <select
                aria-label="Filter mode kerja"
                className="input w-36"
                value={workMode}
                onChange={(e) => {
                  setWorkMode(e.target.value);
                  setPage(1);
                }}
              >
                <option value="">Semua mode</option>
                <option value="OFFICE">Kantor</option>
                <option value="FIELD">Lapangan</option>
                <option value="WFH">WFH</option>
              </select>
              {canManage && (
                <button
                  type="button"
                  onClick={() => {
                    setOnlyReview((v) => !v);
                    setPage(1);
                  }}
                  className={`btn-sm rounded-lg border px-3 text-xs font-medium transition ${
                    onlyReview
                      ? "border-amber-300 bg-amber-50 text-amber-800"
                      : "border-line bg-surface text-muted hover:text-ink"
                  }`}
                >
                  <IconAlertTriangle size={14} />
                  Anomali review
                </button>
              )}
              <button
                type="button"
                className="btn-ghost btn-sm ml-auto"
                onClick={() => {
                  setFrom(localDateISO(30));
                  setTo(localDateISO(0));
                  setStatus("");
                  setWorkMode("");
                  setOnlyReview(false);
                  setQ("");
                  setPage(1);
                }}
              >
                <IconRefresh size={14} />
                Reset
              </button>
            </div>
          </section>

          <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
            <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
              <div className="flex items-center gap-2">
                <span className="text-[13px] font-medium text-ink">Riwayat kehadiran</span>
                <span className="badge-neutral">{total} catatan</span>
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="table-stack w-full min-w-[860px] text-left max-md:min-w-0">
                <thead className="border-b border-line bg-subtle">
                  <tr>
                    <th className="th-cell">Tanggal</th>
                    {showEmployeeCol && <th className="th-cell">Karyawan</th>}
                    <th className="th-cell">Mode</th>
                    <th className="th-cell">Masuk / Pulang</th>
                    <th className="th-cell">Durasi</th>
                    <th className="th-cell">Status</th>
                    <th className="th-cell text-right">Detail</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line/80">
                  {loading && items.length === 0 ? (
                    <TableSkeleton cols={showEmployeeCol ? 7 : 6} rows={5} />
                  ) : items.length === 0 ? (
                    <tr>
                      <td colSpan={showEmployeeCol ? 7 : 6} className="table-stack-plain">
                        <EmptyState
                          icon={<IconClock size={22} />}
                          title="Belum ada catatan kehadiran"
                          description="Catatan absensi pada rentang tanggal yang dipilih akan tampil di sini."
                        />
                      </td>
                    </tr>
                  ) : (
                    items.map((r) => (
                      <tr key={r.id} className="transition-colors hover:bg-subtle/50">
                        <td className="td-cell font-mono text-[13px] font-medium text-ink" data-label="Tanggal">
                          {r.attendance_date}
                        </td>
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
                        <td className="td-cell" data-label="Mode">
                          <span className="badge-neutral">{WORK_MODE_LABEL[r.work_mode] ?? r.work_mode}</span>
                          {r.is_outside_geofence && (
                            <span className="ml-1.5 badge-warning">Luar radius</span>
                          )}
                        </td>
                        <td className="td-cell font-mono text-[13px] tabular-nums" data-label="Masuk / Pulang">
                          <span>{formatTimeShort(r.check_in_at)}</span>
                          <span className="mx-1.5 text-faint">→</span>
                          <span>{formatTimeShort(r.check_out_at)}</span>
                          {r.late_minutes > 0 && (
                            <span className="ml-2 text-[11px] font-medium text-amber-700">
                              (+{r.late_minutes}m telat)
                            </span>
                          )}
                        </td>
                        <td className="td-cell text-muted" data-label="Durasi">
                          {formatMinutes(r.work_duration_minutes)}
                        </td>
                        <td className="td-cell" data-label="Status">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <StatusBadge tone={ATT_STATUS_TONE[r.status] ?? "neutral"} dot>
                              {ATT_STATUS_LABEL[r.status] ?? r.status}
                            </StatusBadge>
                            {r.requires_review && <span className="badge-danger">Perlu review</span>}
                          </div>
                        </td>
                        <td className="td-cell text-right" data-label="Detail">
                          <button
                            type="button"
                            onClick={() => {
                              setSelected(r);
                              setReviewNotes(r.review_notes || "");
                              setReviewErr(null);
                              setSelfieFallback(null);
                            }}
                            className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                          >
                            <IconEye size={14} /> Lihat
                          </button>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>

            {items.length > 0 && (
              <Pagination
                page={page}
                pages={pages}
                total={total}
                label="catatan"
                onPrev={() => setPage((p) => p - 1)}
                onNext={() => setPage((p) => p + 1)}
              />
            )}
          </section>
        </>
      )}

      {/* Modal Detail Kehadiran & Tinjau Anomali HR */}
      <Modal
        open={selected !== null}
        size="lg"
        icon={<IconClock size={18} />}
        eyebrow="Detail kehadiran"
        title={selected ? `${selected.employee_name} · ${selected.attendance_date}` : ""}
        description={selected ? `${selected.employee_code} · Mode ${WORK_MODE_LABEL[selected.work_mode]}` : undefined}
        onClose={() => !reviewBusy && setSelected(null)}
        footer={
          <button type="button" className="btn-secondary" disabled={reviewBusy} onClick={() => setSelected(null)}>
            Tutup
          </button>
        }
      >
        {selected && (
          <div className="space-y-5">
            <dl className="grid gap-4 sm:grid-cols-2">
              <InfoField label="Status" value={ATT_STATUS_LABEL[selected.status] ?? selected.status} />
              <InfoField label="Kantor" value={selected.office_location_name ?? "—"} />
              <InfoField label="Check-in" value={formatTimeShort(selected.check_in_at)} mono />
              <InfoField label="Check-out" value={formatTimeShort(selected.check_out_at)} mono />
              <InfoField
                label="Jarak ke kantor"
                value={
                  selected.distance_meters != null
                    ? `${Math.round(selected.distance_meters)} meter${selected.is_outside_geofence ? " (di luar radius)" : ""}`
                    : "—"
                }
              />
              <InfoField
                label="Akurasi GPS"
                value={
                  selected.check_in_accuracy_m != null || selected.check_out_accuracy_m != null
                    ? [
                        selected.check_in_accuracy_m != null
                          ? `Masuk ±${Math.round(selected.check_in_accuracy_m)} m${selected.check_in_accuracy_m > 150 ? " (rendah)" : ""}`
                          : null,
                        selected.check_out_accuracy_m != null
                          ? `Pulang ±${Math.round(selected.check_out_accuracy_m)} m${selected.check_out_accuracy_m > 150 ? " (rendah)" : ""}`
                          : null,
                      ]
                        .filter(Boolean)
                        .join(" · ")
                    : "—"
                }
              />
              <InfoField label="Durasi kerja" value={formatMinutes(selected.work_duration_minutes)} />
              {selected.check_in_notes && (
                <InfoField label="Catatan check-in" value={selected.check_in_notes} className="sm:col-span-2" />
              )}
              {selected.check_out_notes && (
                <InfoField label="Catatan check-out" value={selected.check_out_notes} className="sm:col-span-2" />
              )}
            </dl>

            {(selected.has_check_in_selfie || selected.has_check_out_selfie) && (
              <div className="flex flex-wrap gap-2 border-t border-line pt-4">
                {selected.has_check_in_selfie && (
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={selfieLoading === "in"}
                    onClick={() => openSelfie(selected.id, "in")}
                  >
                    <IconEye size={14} />
                    {selfieLoading === "in" ? "Menyiapkan…" : "Lihat selfie check-in"}
                  </button>
                )}
                {selected.has_check_out_selfie && (
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={selfieLoading === "out"}
                    onClick={() => openSelfie(selected.id, "out")}
                  >
                    <IconEye size={14} />
                    {selfieLoading === "out" ? "Menyiapkan…" : "Lihat selfie check-out"}
                  </button>
                )}
              </div>
            )}

            {selfieFallback && (
              <Alert tone="warning" onClose={() => setSelfieFallback(null)}>
                Pop-up diblokir.{" "}
                <a href={selfieFallback} target="_blank" rel="noopener noreferrer" className="font-medium underline">
                  Buka foto selfie
                </a>
              </Alert>
            )}

            {canManage && selected.requires_review && (
              <form onSubmit={markReviewed} className="space-y-3 rounded-xl border border-amber-200 bg-amber-50/70 p-4">
                <p className="text-xs font-semibold text-amber-900">Tinjauan anomali HR</p>
                <textarea
                  rows={2}
                  className="input h-auto bg-white py-2"
                  placeholder="Catatan hasil verifikasi anomali (opsional)…"
                  value={reviewNotes}
                  onChange={(e) => setReviewNotes(e.target.value)}
                />
                <button type="submit" className="btn-primary btn-sm" disabled={reviewBusy}>
                  <IconCheckCircle size={14} />
                  {reviewBusy ? "Menyimpan…" : "Tandai selesai ditinjau"}
                </button>
              </form>
            )}

            {selected.review_notes && !selected.requires_review && (
              <div className="rounded-xl border border-line bg-subtle/50 px-3.5 py-2.5 text-xs text-muted">
                <strong className="text-ink">Catatan tinjauan:</strong> {selected.review_notes}
              </div>
            )}

            <FormError message={reviewErr} />
          </div>
        )}
      </Modal>
    </div>
  );
}
