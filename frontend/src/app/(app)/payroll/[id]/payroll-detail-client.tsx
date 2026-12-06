"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, apiDownload, ApiError } from "@/lib/api";
import {
  Alert,
  Avatar,
  EmptyState,
  PageHeader,
  Pagination,
  StatCard,
  StatusBadge,
  TableSkeleton,
} from "@/components/ui";
import { Modal } from "@/components/modal";
import { Drawer } from "@/components/drawer";
import { FormError } from "@/components/auth-shell";
import {
  IconAlertTriangle,
  IconArrowLeft,
  IconCheck,
  IconCheckCircle,
  IconDownload,
  IconEye,
  IconLock,
  IconRefresh,
  IconSearch,
  IconWallet,
  IconXCircle,
} from "@/components/icons";
import {
  CATEGORY_LABEL,
  TAX_METHOD_LABEL,
  formatCompactIDR,
  formatIDR,
  type PayrollRecord,
  type PeriodDetailResponse,
  type PeriodStatus,
} from "@/lib/payroll-types";
import { formatDateID, formatDateTimeWIB } from "@/lib/date";

interface Props {
  periodId: string;
  currentUserId: string;
  canBypassSoD: boolean;
  canManage: boolean;
  canCalculate: boolean;
  canVerify: boolean;
  canApprove: boolean;
  canLock: boolean;
  canExport: boolean;
}

interface DeptOpt {
  id: string;
  name: string;
}

const STEPS: Array<{ key: PeriodStatus; label: string; sub: string }> = [
  { key: "DRAFT", label: "1. Draf", sub: "Cut-off tgl 20" },
  { key: "CALCULATED", label: "2. Terhitung", sub: "Batch gaji" },
  { key: "VERIFIED", label: "3. Verifikasi", sub: "Finance" },
  { key: "APPROVED", label: "4. Disetujui", sub: "Director" },
  { key: "LOCKED", label: "5. Terkunci", sub: "Slip terbit" },
];

function stepIndex(status: PeriodStatus): number {
  switch (status) {
    case "DRAFT":
    case "CALCULATING":
      return 0;
    case "CALCULATED":
      return 1;
    case "VERIFIED":
      return 2;
    case "APPROVED":
      return 3;
    case "LOCKED":
      return 4;
    default:
      return 0;
  }
}

export function PayrollDetailClient({
  periodId,
  currentUserId,
  canBypassSoD,
  canManage,
  canCalculate,
  canVerify,
  canApprove,
  canLock,
  canExport,
}: Props) {
  const [detail, setDetail] = useState<PeriodDetailResponse | null>(null);
  const [records, setRecords] = useState<PayrollRecord[]>([]);
  const [total, setTotal] = useState(0);
  const [totalPages, setTotalPages] = useState(1);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(20);
  const [deptId, setDeptId] = useState("");
  const [search, setSearch] = useState("");
  const [debouncedSearch, setDebouncedSearch] = useState("");
  const [depts, setDepts] = useState<DeptOpt[]>([]);
  const [compact, setCompact] = useState(true);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [exporting, setExporting] = useState<string | null>(null);

  // Side Drawer Rincian 1 Karyawan
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerRec, setDrawerRec] = useState<PayrollRecord | null>(null);
  const [drawerLoading, setDrawerLoading] = useState(false);
  const drawerAbortRef = useRef<AbortController | null>(null);
  const prevStatusRef = useRef<PeriodStatus | null>(null);

  // Modals Aksi Status & Export
  const [actionModal, setActionModal] = useState<"verify" | "approve" | "reject" | "lock" | "bank" | "recalculate" | null>(null);
  const [actionNotes, setActionNotes] = useState("");
  const [bankFormat, setBankFormat] = useState<"generic" | "bca" | "mandiri">("generic");
  const [modalErr, setModalErr] = useState<string | null>(null);

  useEffect(() => {
    const t = setTimeout(() => setDebouncedSearch(search.trim()), 300);
    return () => clearTimeout(t);
  }, [search]);

  useEffect(() => {
    api<DeptOpt[]>("/org/departments?per_page=100")
      .then((res) => setDepts(res.data))
      .catch(() => {});
  }, []);

  const loadPeriod = useCallback(
    async (signal?: AbortSignal) => {
      const dRes = await api<PeriodDetailResponse>(`/payroll/periods/${periodId}`, { signal });
      setDetail(dRes.data);
      return dRes.data;
    },
    [periodId],
  );

  const loadRecords = useCallback(
    async (signal?: AbortSignal, silent = false) => {
      if (!silent) setLoading(true);
      try {
        const params = new URLSearchParams({
          page: String(page),
          per_page: String(perPage),
        });
        if (deptId) params.set("department_id", deptId);
        if (debouncedSearch) params.set("q", debouncedSearch);

        const rRes = await api<PayrollRecord[]>(`/payroll/periods/${periodId}/records?${params}`, { signal });
        setRecords(rRes.data);
        const totalItems = Number(rRes.meta.total_items ?? rRes.data.length);
        setTotal(totalItems);
        setTotalPages(Math.max(1, Number(rRes.meta.total_pages ?? Math.ceil(totalItems / perPage))));
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat rincian payroll.");
      } finally {
        if (!signal?.aborted && !silent) setLoading(false);
      }
    },
    [periodId, page, perPage, deptId, debouncedSearch],
  );

  const refreshAll = useCallback(
    async (signal?: AbortSignal, silent = false) => {
      if (!silent) setLoading(true);
      try {
        await Promise.all([loadPeriod(signal), loadRecords(signal, true)]);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat detail periode payroll.");
      } finally {
        if (!signal?.aborted && !silent) setLoading(false);
      }
    },
    [loadPeriod, loadRecords],
  );

  // Muat metadata periode saat mount / ganti periodId
  useEffect(() => {
    const ctrl = new AbortController();
    loadPeriod(ctrl.signal).catch((e) => {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat detail periode payroll.");
    });
    return () => ctrl.abort();
  }, [loadPeriod]);

  // Muat ulang hanya tabel records saat filter / search / pagination berubah
  useEffect(() => {
    const ctrl = new AbortController();
    loadRecords(ctrl.signal);
    return () => ctrl.abort();
  }, [loadRecords]);

  // Sequential silent polling setiap 1.5 detik selama background worker CALCULATING berjalan (bebas tumpang tindih & flicker).
  useEffect(() => {
    const curStatus = detail?.period.status ?? null;
    if (prevStatusRef.current === "CALCULATING" && curStatus && curStatus !== "CALCULATING") {
      if (curStatus === "CALCULATED") {
        setInfo("Kalkulasi batch payroll selesai. Silakan periksa rincian gaji karyawan di bawah.");
      } else {
        setInfo(null);
      }
    }
    prevStatusRef.current = curStatus;

    if (curStatus !== "CALCULATING") return;
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | null = null;
    const ctrl = new AbortController();

    const tick = async () => {
      try {
        const next = await loadPeriod(ctrl.signal);
        if (!cancelled && next.period.status !== "CALCULATING") {
          await loadRecords(ctrl.signal, true);
          return;
        }
      } catch {
        // Biarkan polling mencoba lagi kecuali dibatalkan
      }
      if (!cancelled) {
        timer = setTimeout(tick, 1500);
      }
    };
    timer = setTimeout(tick, 1500);
    return () => {
      cancelled = true;
      ctrl.abort();
      if (timer) clearTimeout(timer);
    };
  }, [detail?.period.status, loadPeriod, loadRecords]);

  useEffect(() => {
    return () => {
      drawerAbortRef.current?.abort();
    };
  }, []);

  function closeDrawer() {
    drawerAbortRef.current?.abort();
    drawerAbortRef.current = null;
    setDrawerOpen(false);
    setDrawerLoading(false);
    setDrawerRec(null);
  }

  async function openDrawer(recId: string) {
    drawerAbortRef.current?.abort();
    const ctrl = new AbortController();
    drawerAbortRef.current = ctrl;
    setDrawerOpen(true);
    setDrawerRec(null);
    setDrawerLoading(true);
    try {
      const res = await api<PayrollRecord>(`/payroll/periods/${periodId}/records/${recId}`, { signal: ctrl.signal });
      if (!ctrl.signal.aborted) {
        setDrawerRec(res.data);
      }
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setDrawerOpen(false);
      setError(e instanceof ApiError ? e.message : "Gagal memuat rincian perhitungan karyawan.");
    } finally {
      if (!ctrl.signal.aborted) setDrawerLoading(false);
    }
  }

  async function triggerCalculate() {
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      await api(`/payroll/periods/${periodId}/calculate`, { method: "POST" });
      setInfo("Kalkulasi batch payroll sedang diproses di latar belakang…");
      await refreshAll(undefined, true);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memulai kalkulasi payroll.");
    } finally {
      setBusy(false);
    }
  }

  async function submitAction(e: React.FormEvent) {
    e.preventDefault();
    if (!actionModal) return;
    setBusy(true);
    setModalErr(null);
    setError(null);
    setInfo(null);
    try {
      if (actionModal === "recalculate") {
        await api(`/payroll/periods/${periodId}/calculate`, { method: "POST" });
        setInfo("Hitung ulang batch payroll sedang diproses di latar belakang…");
      } else if (actionModal === "verify") {
        await api(`/payroll/periods/${periodId}/verify`, { method: "POST", body: { notes: actionNotes } });
        setInfo("Periode berhasil diverifikasi Finance dan siap disetujui Director.");
      } else if (actionModal === "approve") {
        await api(`/payroll/periods/${periodId}/approve`, {
          method: "POST",
          body: { decision: "APPROVED", notes: actionNotes },
        });
        setInfo("Periode payroll telah disetujui Director. Silakan kunci permanen untuk menerbitkan slip gaji.");
      } else if (actionModal === "reject") {
        await api(`/payroll/periods/${periodId}/approve`, {
          method: "POST",
          body: { decision: "REJECTED", notes: actionNotes },
        });
        setInfo("Periode dikembalikan ke Finance untuk revisi.");
      } else if (actionModal === "lock") {
        await api(`/payroll/periods/${periodId}/lock`, { method: "POST" });
        setInfo("Periode telah dikunci permanen (immutable) dan seluruh PDF slip gaji telah diterbitkan.");
      } else if (actionModal === "bank") {
        await apiDownload(
          `/payroll/periods/${periodId}/export?type=bank&bank_format=${bankFormat}`,
          `transfer-bank-${bankFormat}-${detail?.period.period_code ?? "payroll"}.csv`,
        );
        setInfo(`Berkas CSV transfer bank (${bankFormat.toUpperCase()}) berhasil diunduh dan tercatat di Audit Log.`);
      }
      setActionModal(null);
      setActionNotes("");
      await refreshAll(undefined, true);
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Operasi gagal diproses.");
    } finally {
      setBusy(false);
    }
  }

  async function exportSummary(type: "summary" | "tax", fmt: "xlsx" | "pdf") {
    const key = `${type}-${fmt}`;
    setExporting(key);
    setError(null);
    try {
      const code = detail?.period.period_code ?? "payroll";
      const file =
        type === "tax"
          ? `rekap-pajak-bpjs-${code}.xlsx`
          : `rekap-payroll-${code}.${fmt}`;
      await apiDownload(`/payroll/periods/${periodId}/export?type=${type}&format=${fmt}`, file);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengekspor laporan payroll.");
    } finally {
      setExporting(null);
    }
  }

  const period = detail?.period;
  const variance = detail?.variance;
  const curStep = period ? stepIndex(period.status) : 0;
  const isSameVerifier =
    Boolean(period?.verified_by && period.verified_by === currentUserId) && !canBypassSoD;
  const hasFilter = Boolean(deptId || debouncedSearch);

  const drawerGroups = useMemo(() => {
    const items = drawerRec?.items ?? [];
    return {
      earnings: items.filter((i) => i.category === "EARNING" || (i.category === "ADJUSTMENT" && i.amount >= 0)),
      deductions: items.filter((i) => i.category === "DEDUCTION" || (i.category === "ADJUSTMENT" && i.amount < 0)),
      company: items.filter((i) => i.category === "COMPANY_CONTRIBUTION"),
    };
  }, [drawerRec]);

  return (
    <div className="enter-up space-y-6">
      <div className="flex items-center gap-2">
        <Link href="/payroll" className="btn-ghost btn-sm -ml-2 text-muted hover:text-ink">
          <IconArrowLeft size={14} /> Kembali ke daftar periode
        </Link>
      </div>

      <PageHeader
        eyebrow={
          period
            ? `Periode ${period.period_code} · Cut-off ${formatDateID(period.attendance_start_date)} s.d. ${formatDateID(period.attendance_end_date)}`
            : "Detail Payroll"
        }
        title={period ? period.name : "Memuat periode…"}
        description={
          period
            ? `Tanggal pembayaran: ${formatDateID(period.payment_date)}${period.notes ? ` · ${period.notes}` : ""}`
            : undefined
        }
        actions={
          period && (
            <div className="flex flex-wrap items-center gap-2">
              {canCalculate && (period.status === "DRAFT" || period.status === "CALCULATED" || period.status === "VERIFIED") && (
                <button
                  type="button"
                  className={period.status === "DRAFT" ? "btn-primary btn-sm" : "btn-secondary btn-sm"}
                  disabled={busy}
                  onClick={() => {
                    if (period.status === "DRAFT") {
                      triggerCalculate();
                    } else {
                      setModalErr(null);
                      setActionModal("recalculate");
                    }
                  }}
                >
                  <IconRefresh size={14} className={busy ? "animate-spin" : ""} />
                  {period.status === "DRAFT" ? "Hitung Gaji Batch" : "Hitung Ulang"}
                </button>
              )}
              {canVerify && period.status === "CALCULATED" && period.total_employees > 0 && (
                <button
                  type="button"
                  className="btn-primary btn-sm"
                  onClick={() => {
                    setModalErr(null);
                    setActionNotes("");
                    setActionModal("verify");
                  }}
                >
                  <IconCheckCircle size={14} />
                  Verifikasi (Finance)
                </button>
              )}
              {canApprove && period.status === "VERIFIED" && (
                <>
                  <button
                    type="button"
                    className="btn-secondary btn-sm text-red-600"
                    onClick={() => {
                      setModalErr(null);
                      setActionNotes("");
                      setActionModal("reject");
                    }}
                  >
                    <IconXCircle size={14} />
                    Kembalikan Revisi
                  </button>
                  <button
                    type="button"
                    className="btn-accent btn-sm"
                    disabled={isSameVerifier}
                    title={isSameVerifier ? "Verifikator dan penyetuju harus berbeda (Segregation of Duties)" : undefined}
                    onClick={() => {
                      setModalErr(null);
                      setActionNotes("");
                      setActionModal("approve");
                    }}
                  >
                    <IconCheck size={14} />
                    Setujui (Director)
                  </button>
                </>
              )}
              {canLock && period.status === "APPROVED" && (
                <button
                  type="button"
                  className="btn-accent btn-sm"
                  onClick={() => {
                    setModalErr(null);
                    setActionModal("lock");
                  }}
                >
                  <IconLock size={14} />
                  Kunci &amp; Terbitkan Slip Gaji
                </button>
              )}
              {canExport && (period.status === "APPROVED" || period.status === "LOCKED") && (
                <button
                  type="button"
                  className="btn-primary btn-sm"
                  onClick={() => {
                    setModalErr(null);
                    setActionModal("bank");
                  }}
                >
                  <IconDownload size={14} />
                  Export Bank (CSV)
                </button>
              )}
              {canExport && period.total_employees > 0 && (
                <>
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={exporting !== null}
                    onClick={() => exportSummary("summary", "xlsx")}
                  >
                    <IconDownload size={14} />
                    {exporting === "summary-xlsx" ? "Menyiapkan…" : "Excel"}
                  </button>
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={exporting !== null}
                    onClick={() => exportSummary("summary", "pdf")}
                  >
                    <IconDownload size={14} />
                    {exporting === "summary-pdf" ? "Menyiapkan…" : "PDF"}
                  </button>
                  <button
                    type="button"
                    className="btn-secondary btn-sm"
                    disabled={exporting !== null}
                    onClick={() => exportSummary("tax", "xlsx")}
                  >
                    <IconDownload size={14} />
                    {exporting === "tax-xlsx" ? "Menyiapkan…" : "Pajak/BPJS"}
                  </button>
                </>
              )}
            </div>
          )
        }
      />

      {/* Horizontal 5-Step Stepper */}
      {period && (
        <section className="card p-4 sm:p-5">
          <div className="grid gap-3 sm:grid-cols-5">
            {STEPS.map((st, idx) => {
              const done = idx < curStep || (idx === 4 && period.status === "LOCKED");
              const active = idx === curStep && period.status !== "LOCKED";
              return (
                <div
                  key={st.key}
                  className={`flex items-center gap-3 rounded-xl border px-3 py-2.5 transition ${
                    done
                      ? "border-emerald-200 bg-emerald-50/60"
                      : active
                        ? "border-ink bg-ink text-white"
                        : "border-line bg-subtle/40 text-muted"
                  }`}
                >
                  <span
                    className={`grid h-6 w-6 shrink-0 place-items-center rounded-full text-xs font-semibold ${
                      done
                        ? "bg-emerald-600 text-white"
                        : active
                          ? "bg-white text-ink"
                          : "bg-line text-muted"
                    }`}
                  >
                    {done ? <IconCheck size={13} /> : idx + 1}
                  </span>
                  <div className="min-w-0">
                    <p className={`truncate text-xs font-semibold ${done ? "text-emerald-900" : active ? "text-white" : "text-ink"}`}>
                      {st.label}
                    </p>
                    <p className={`truncate text-[11px] ${active ? "text-white/75" : "text-muted"}`}>{st.sub}</p>
                  </div>
                </div>
              );
            })}
          </div>
          {(period.verified_by_name || period.approved_by_name || period.locked_by_name) && (
            <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1 border-t border-line/70 pt-2.5 text-[11px] text-muted">
              {period.verified_by_name && (
                <span>
                  Verifikasi: <strong className="font-medium text-ink">{period.verified_by_name}</strong>{" "}
                  ({formatDateTimeWIB(period.verified_at)})
                </span>
              )}
              {period.approved_by_name && (
                <span>
                  Disetujui: <strong className="font-medium text-ink">{period.approved_by_name}</strong>{" "}
                  ({formatDateTimeWIB(period.approved_at)})
                </span>
              )}
              {period.locked_by_name && (
                <span>
                  Dikunci: <strong className="font-medium text-ink">{period.locked_by_name}</strong>{" "}
                  ({formatDateTimeWIB(period.locked_at)})
                </span>
              )}
            </div>
          )}
        </section>
      )}

      {/* Banners: Progress / Locked / Error / Variance */}
      {period?.status === "CALCULATING" && (
        <Alert tone="info" title="Kalkulasi batch payroll sedang berjalan">
          Sistem sedang menarik rekap absensi, lembur PP 35/2021, potongan BPJS &amp; PPh 21. Halaman akan diperbarui otomatis.
        </Alert>
      )}
      {period?.calculation_error && (
        <Alert tone="danger" title="Kalkulasi terakhir gagal">
          {period.calculation_error}
        </Alert>
      )}
      {period?.status === "LOCKED" && (
        <Alert tone="success" title="Periode Terkunci Permanen (Immutable)">
          Dikunci oleh {period.locked_by_name ?? "Finance/Admin"} pada{" "}
          {formatDateTimeWIB(period.locked_at)}. Seluruh slip gaji telah diterbitkan.
          {canManage ? (
            <>
              {" "}Bila ditemukan selisih, buat entri baru di{" "}
              <Link href="/payroll/components?tab=adjustments" className="font-semibold underline underline-offset-4">
                Adjustment / Rapel
              </Link>
              .
            </>
          ) : (
            " Bila ditemukan selisih, hubungi Finance untuk pencatatan Adjustment / Rapel pada periode berikutnya."
          )}
        </Alert>
      )}
      {isSameVerifier && canApprove && period?.status === "VERIFIED" && (
        <Alert tone="warning" title="Segregation of Duties aktif">
          Anda memverifikasi periode ini sehingga tidak dapat sekaligus menyetujuinya. Persetujuan harus dilakukan oleh pengguna berwenang lain (Director).
        </Alert>
      )}
      {variance && (
        <Alert
          tone={variance.flagged ? "warning" : "info"}
          title={`Perbandingan terhadap periode ${variance.previous_period_code}${variance.flagged ? " (Selisih > 5%)" : ""}`}
        >
          Total Take Home Pay {variance.delta_net >= 0 ? "naik" : "turun"}{" "}
          <span className="font-mono font-semibold">
            {formatIDR(Math.abs(variance.delta_net))} ({variance.delta_net_pct >= 0 ? "+" : ""}
            {variance.delta_net_pct}%)
          </span>{" "}
          dibanding {variance.previous_period_code} ({formatIDR(variance.previous_total_net)}).
        </Alert>
      )}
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

      {/* 4 KPI Cards */}
      {period && (
        <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <StatCard
            label="Total Pendapatan Bruto"
            value={formatCompactIDR(period.total_gross)}
            hint={formatIDR(period.total_gross)}
            icon={<IconWallet size={17} />}
            tone="neutral"
          />
          <StatCard
            label="Total Potongan"
            value={formatCompactIDR(period.total_deductions)}
            hint={formatIDR(period.total_deductions)}
            icon={<IconAlertTriangle size={17} />}
            tone="warning"
          />
          <StatCard
            label="Total Take Home Pay"
            value={formatCompactIDR(period.total_net)}
            hint={`${period.total_employees} karyawan · ${formatIDR(period.total_net)}`}
            icon={<IconCheckCircle size={17} />}
            tone="success"
          />
          <StatCard
            label="Total Biaya Perusahaan"
            value={formatCompactIDR(period.total_company_cost)}
            hint="Termasuk BPJS & PPh Net perusahaan"
            icon={<IconLock size={17} />}
            tone="brand"
          />
        </section>
      )}

      {/* Filter & Dual-Density Toggle */}
      <section className="card flex flex-wrap items-center justify-between gap-3 p-4">
        <div className="flex flex-1 flex-wrap items-center gap-2.5">
          <div className="relative min-w-[200px] flex-1 sm:max-w-xs">
            <IconSearch size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
            <input
              type="search"
              className="input pl-9"
              placeholder="Cari nama atau kode karyawan…"
              value={search}
              onChange={(e) => {
                setSearch(e.target.value);
                setPage(1);
              }}
            />
          </div>
          <select
            aria-label="Filter departemen"
            className="input w-48"
            value={deptId}
            onChange={(e) => {
              setDeptId(e.target.value);
              setPage(1);
            }}
          >
            <option value="">Semua departemen</option>
            {depts.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <select
            aria-label="Baris per halaman"
            className="input w-28 text-xs font-mono"
            value={perPage}
            onChange={(e) => {
              setPerPage(Number(e.target.value));
              setPage(1);
            }}
          >
            <option value={20}>20 / hal</option>
            <option value={50}>50 / hal</option>
            <option value={100}>100 / hal</option>
          </select>
          <div className="inline-flex rounded-lg border border-line bg-subtle p-0.5 text-xs">
            <button
              type="button"
              onClick={() => setCompact(true)}
              className={`rounded-md px-2.5 py-1 font-medium transition ${compact ? "bg-surface text-ink shadow-xs" : "text-muted"}`}
            >
              Compact
            </button>
            <button
              type="button"
              onClick={() => setCompact(false)}
              className={`rounded-md px-2.5 py-1 font-medium transition ${!compact ? "bg-surface text-ink shadow-xs" : "text-muted"}`}
            >
              Comfortable
            </button>
          </div>
        </div>
      </section>

      {/* Tabel Rincian Gaji */}
      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[940px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell md:sticky md:left-0 md:z-10 bg-subtle">Karyawan</th>
                <th className="th-cell">Departemen</th>
                <th className="th-cell text-center">Hadir / Lembur</th>
                <th className="th-cell">Pajak</th>
                <th className="th-cell text-right">Bruto</th>
                <th className="th-cell text-right">Potongan</th>
                <th className="th-cell text-right">PPh 21</th>
                <th className="th-cell text-right">Take Home Pay</th>
                <th className="th-cell text-right">Rincian</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && records.length === 0 ? (
                <TableSkeleton cols={9} rows={5} />
              ) : records.length === 0 ? (
                <tr>
                  <td colSpan={9} className="table-stack-plain">
                    {hasFilter ? (
                      <EmptyState
                        icon={<IconSearch size={22} />}
                        title="Tidak ada karyawan yang cocok dengan filter"
                        description="Ubah kata kunci pencarian atau pilih departemen lain."
                        action={
                          <button
                            type="button"
                            className="btn-secondary btn-sm"
                            onClick={() => {
                              setSearch("");
                              setDebouncedSearch("");
                              setDeptId("");
                              setPage(1);
                            }}
                          >
                            Reset Filter
                          </button>
                        }
                      />
                    ) : (
                      <EmptyState
                        icon={<IconWallet size={22} />}
                        title="Belum ada hasil kalkulasi payroll"
                        description="Klik tombol 'Hitung Gaji Batch' di kanan atas untuk menghitung gaji seluruh karyawan aktif pada periode ini."
                      />
                    )}
                  </td>
                </tr>
              ) : (
                records.map((rec) => {
                  const pad = compact ? "py-2 px-3 text-[13px]" : "py-3.5 px-4 text-sm";
                  return (
                    <tr
                      key={rec.id}
                      onClick={() => openDrawer(rec.id)}
                      className="group cursor-pointer transition-colors hover:bg-subtle/60"
                    >
                      <td className={`${pad} bg-surface transition-colors group-hover:bg-subtle/60 md:sticky md:left-0 md:z-[1]`} data-label="Karyawan">
                        <div className="flex items-center gap-2.5">
                          <Avatar name={rec.employee_snapshot.full_name} size="sm" />
                          <div className="min-w-0">
                            <p className="truncate font-medium text-ink">{rec.employee_snapshot.full_name}</p>
                            <p className="font-mono text-[11px] text-muted">
                              {rec.employee_snapshot.employee_code}
                              {rec.prorata_factor < 1 ? ` · Prorata ${Math.round(rec.prorata_factor * 100)}%` : ""}
                            </p>
                          </div>
                        </div>
                      </td>
                      <td className={`${pad} text-muted`} data-label="Departemen">
                        <p className="truncate text-ink">{rec.employee_snapshot.department_name || "—"}</p>
                        <p className="truncate text-[11px] text-muted">{rec.employee_snapshot.position_title}</p>
                      </td>
                      <td className={`${pad} text-center font-mono text-xs tabular-nums`} data-label="Hadir / Lembur">
                        <span>
                          {rec.present_days}/{rec.working_days} hr
                        </span>
                        {rec.overtime_multiplier_hours > 0 && (
                          <span className="ml-1.5 rounded bg-emerald-50 px-1.5 py-0.5 text-[10px] font-medium text-emerald-700">
                            +{rec.overtime_multiplier_hours}j
                          </span>
                        )}
                      </td>
                      <td className={pad} data-label="Pajak">
                        <span className="badge-neutral text-[11px]">
                          {rec.employee_snapshot.ptkp_status} · {TAX_METHOD_LABEL[rec.tax_method]}
                        </span>
                      </td>
                      <td className={`${pad} text-right font-mono tabular-nums text-muted`} data-label="Bruto">
                        {formatIDR(rec.gross_earnings)}
                      </td>
                      <td className={`${pad} text-right font-mono tabular-nums text-muted`} data-label="Potongan">
                        {formatIDR(rec.total_deductions)}
                      </td>
                      <td className={`${pad} text-right font-mono tabular-nums text-muted`} data-label="PPh 21">
                        {formatIDR(rec.pph21_amount)}
                      </td>
                      <td className={`${pad} text-right font-mono font-semibold tabular-nums text-emerald-700`} data-label="Take Home Pay">
                        {formatIDR(rec.net_take_home_pay)}
                      </td>
                      <td className={`${pad} text-right`} data-label="Rincian">
                        <button
                          type="button"
                          onClick={(ev) => {
                            ev.stopPropagation();
                            openDrawer(rec.id);
                          }}
                          className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline underline-offset-4"
                        >
                          <IconEye size={13} /> Detail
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
            pages={totalPages}
            total={total}
            label="karyawan"
            onPrev={() => setPage((p) => Math.max(1, p - 1))}
            onNext={() => setPage((p) => Math.min(totalPages, p + 1))}
          />
        )}
      </section>

      {/* Side-Over Drawer Rincian Perhitungan Karyawan */}
      <Drawer
        open={drawerOpen}
        width="lg"
        eyebrow={drawerRec ? `${drawerRec.employee_snapshot.employee_code} · ${drawerRec.employee_snapshot.department_name}` : "Rincian"}
        title={drawerRec ? drawerRec.employee_snapshot.full_name : "Memuat rincian…"}
        description={
          drawerRec
            ? `${drawerRec.employee_snapshot.position_title} · PTKP ${drawerRec.employee_snapshot.ptkp_status} · Metode ${TAX_METHOD_LABEL[drawerRec.tax_method]}`
            : undefined
        }
        onClose={closeDrawer}
        footer={
          <button type="button" className="btn-secondary" onClick={closeDrawer}>
            Tutup
          </button>
        }
      >
        {drawerLoading || !drawerRec ? (
          <div className="space-y-3">
            <div className="h-16 animate-pulse rounded-xl bg-subtle" />
            <div className="h-40 animate-pulse rounded-xl bg-subtle" />
          </div>
        ) : (
          <div className="space-y-5">
            {/* Ringkasan THP */}
            <div className="rounded-xl border border-emerald-200 bg-emerald-50/70 p-4">
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs font-semibold uppercase tracking-wide text-emerald-800">Take Home Pay</span>
                <StatusBadge tone={drawerRec.is_locked ? "success" : "info"} dot={!drawerRec.is_locked}>
                  {drawerRec.is_locked && <IconLock size={11} className="mr-1 inline-block" />}
                  {drawerRec.is_locked ? "Terkunci" : "Draf / Review"}
                </StatusBadge>
              </div>
              <p className="mt-1 font-mono text-2xl font-bold tabular-nums text-emerald-900">
                {formatIDR(drawerRec.net_take_home_pay)}
              </p>
              <p className="mt-1 text-xs text-emerald-800/80">
                Rekening: {drawerRec.employee_snapshot.bank_name || "Belum diisi"}{" "}
                {drawerRec.employee_snapshot.account_number_last4 ? `•••• ${drawerRec.employee_snapshot.account_number_last4}` : ""}
              </p>
            </div>

            {/* Ringkasan Kehadiran */}
            <div className="grid grid-cols-3 gap-2.5 text-center">
              <div className="rounded-lg border border-line bg-subtle/50 p-2.5">
                <p className="text-[11px] text-muted">Hadir / Hari Kerja</p>
                <p className="mt-0.5 font-mono text-sm font-semibold text-ink">
                  {drawerRec.present_days}/{drawerRec.working_days}
                </p>
              </div>
              <div className="rounded-lg border border-line bg-subtle/50 p-2.5">
                <p className="text-[11px] text-muted">Unpaid / Alpa</p>
                <p className="mt-0.5 font-mono text-sm font-semibold text-ink">
                  {drawerRec.unpaid_leave_days} / {drawerRec.absent_days}
                </p>
              </div>
              <div className="rounded-lg border border-line bg-subtle/50 p-2.5">
                <p className="text-[11px] text-muted">Jam Pengali Lembur</p>
                <p className="mt-0.5 font-mono text-sm font-semibold text-ink">
                  {drawerRec.overtime_multiplier_hours.toFixed(2)} jam
                </p>
              </div>
            </div>

            {/* Daftar Komponen */}
            {[
              { title: "Pendapatan (Earnings)", list: drawerGroups.earnings, total: drawerRec.gross_earnings, sign: "" },
              { title: "Potongan (Deductions)", list: drawerGroups.deductions, total: drawerRec.total_deductions, sign: "-" },
              { title: "Iuran Ditanggung Perusahaan (Non-THP)", list: drawerGroups.company, total: drawerRec.total_company_contributions, sign: "" },
            ].map((grp) => (
              <div key={grp.title} className="rounded-xl border border-line">
                <div className="flex items-center justify-between border-b border-line bg-subtle/60 px-3.5 py-2">
                  <span className="text-xs font-semibold text-ink">{grp.title}</span>
                  <span className="font-mono text-xs font-semibold tabular-nums text-ink">
                    {grp.sign && grp.total > 0 ? grp.sign : ""}
                    {formatIDR(grp.total)}
                  </span>
                </div>
                {grp.list.length === 0 ? (
                  <p className="px-3.5 py-3 text-xs text-muted">Tidak ada item pada kategori ini.</p>
                ) : (
                  <ul className="divide-y divide-line/70">
                    {grp.list.map((it) => (
                      <li key={it.id} className="flex items-start justify-between gap-3 px-3.5 py-2.5">
                        <div className="min-w-0">
                          <p className="text-[13px] font-medium text-ink">{it.component_name}</p>
                          <p className="text-[11px] text-muted">
                            {CATEGORY_LABEL[it.category]} {it.formula_note ? `· ${it.formula_note}` : ""}
                          </p>
                        </div>
                        <span className="shrink-0 font-mono text-[13px] font-medium tabular-nums text-ink">
                          {formatIDR(Math.abs(it.amount))}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </div>
            ))}
          </div>
        )}
      </Drawer>

      {/* Modal Aksi: Recalculate / Verifikasi / Approve / Reject / Lock / Bank Export */}
      <Modal
        open={actionModal !== null}
        size="sm"
        icon={
          actionModal === "lock" ? (
            <IconLock size={18} />
          ) : actionModal === "bank" ? (
            <IconDownload size={18} />
          ) : actionModal === "reject" ? (
            <IconXCircle size={18} />
          ) : actionModal === "recalculate" ? (
            <IconRefresh size={18} />
          ) : (
            <IconCheckCircle size={18} />
          )
        }
        title={
          actionModal === "recalculate"
            ? "Hitung Ulang Payroll Periode Ini?"
            : actionModal === "verify"
              ? "Verifikasi Payroll (Finance)"
              : actionModal === "approve"
                ? "Setujui Payroll (Director)"
                : actionModal === "reject"
                  ? "Kembalikan ke Revisi Finance"
                  : actionModal === "lock"
                    ? "Kunci Permanen & Terbitkan Slip Gaji?"
                    : "Export File Transfer Bank (CSV)"
        }
        description={
          period
            ? `${period.name} · ${period.total_employees} karyawan · Total THP ${formatIDR(period.total_net)}`
            : undefined
        }
        onClose={() => !busy && setActionModal(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setActionModal(null)}>
              Batal
            </button>
            <button
              type="submit"
              form="period-action-form"
              className={
                actionModal === "reject"
                  ? "btn-danger"
                  : actionModal === "lock"
                    ? "btn-accent"
                    : "btn-primary"
              }
              disabled={busy}
            >
              {busy
                ? "Memproses…"
                : actionModal === "recalculate"
                  ? "Ya, Hitung Ulang"
                  : actionModal === "verify"
                    ? "Tandai Terverifikasi"
                    : actionModal === "approve"
                      ? "Setujui Payroll"
                      : actionModal === "reject"
                        ? "Kembalikan ke Finance"
                        : actionModal === "lock"
                          ? "Ya, Kunci Permanen"
                          : "Unduh CSV Bank"}
            </button>
          </>
        }
      >
        <form id="period-action-form" onSubmit={submitAction} className="space-y-4">
          {actionModal === "recalculate" && (
            <Alert tone="warning" title={period?.status === "VERIFIED" ? "Status verifikasi akan direset" : "Timpa hasil kalkulasi sebelumnya"}>
              {period?.status === "VERIFIED"
                ? "Periode ini sudah diverifikasi oleh Finance. Menjalankan hitung ulang akan mereset status verifikasi sehingga Finance wajib memverifikasi ulang sebelum persetujuan Director."
                : "Seluruh angka perhitungan payroll pada periode ini akan dihitung ulang berdasarkan data absensi, lembur, struktur gaji, dan adjustment terbaru."}
            </Alert>
          )}
          {actionModal === "lock" && (
            <Alert tone="warning" title="Tindakan permanen (Immutable)">
              Setelah dikunci, seluruh data payroll periode <strong>{period?.period_code}</strong> tidak dapat diubah atau dihapus di aplikasi maupun database. Koreksi di kemudian hari wajib dilakukan melalui Payroll Adjustment / Rapel pada periode berikutnya.
            </Alert>
          )}
          {actionModal === "bank" && (
            <div className="space-y-3">
              <p className="text-xs text-muted">
                Nomor rekening karyawan akan didekripsi (AES-256-GCM) hanya untuk pembentukan file transfer ini dan dicatat pada Audit Log berprioritas tinggi (UU PDP).
              </p>
              <div>
                <label className="label" htmlFor="bank-fmt">
                  Format Template Bank *
                </label>
                <select
                  id="bank-fmt"
                  className="input"
                  value={bankFormat}
                  onChange={(e) => setBankFormat(e.target.value as "generic" | "bca" | "mandiri")}
                >
                  <option value="generic">Standar Umum (CSV Lengkap)</option>
                  <option value="bca">Format KlikBCA Bisnis (CSV)</option>
                  <option value="mandiri">Format Kopra / MCM Mandiri (CSV)</option>
                </select>
              </div>
            </div>
          )}
          {(actionModal === "verify" || actionModal === "approve" || actionModal === "reject") && (
            <div>
              <label className="label" htmlFor="act-notes">
                {actionModal === "reject" ? "Catatan revisi (wajib, min. 5 karakter) *" : "Catatan (opsional)"}
              </label>
              <textarea
                id="act-notes"
                rows={3}
                required={actionModal === "reject"}
                minLength={actionModal === "reject" ? 5 : undefined}
                className="input"
                placeholder={
                  actionModal === "reject"
                    ? "Jelaskan komponen / karyawan yang perlu diperbaiki Finance…"
                    : "Catatan persetujuan / verifikasi…"
                }
                value={actionNotes}
                onChange={(e) => setActionNotes(e.target.value)}
              />
            </div>
          )}
          <FormError message={modalErr} />
        </form>
      </Modal>
    </div>
  );
}
