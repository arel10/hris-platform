"use client";

import { useCallback, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, ApiError } from "@/lib/api";
import { Alert, Avatar, EmptyState, PageHeader, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { Drawer } from "@/components/drawer";
import { FormError } from "@/components/auth-shell";
import { localDateISO } from "@/lib/date";
import {
  IconPencil,
  IconPlus,
  IconSearch,
  IconSliders,
  IconTrash,
  IconUsers,
  IconWallet,
} from "@/components/icons";
import {
  CALC_TYPE_LABEL,
  CATEGORY_LABEL,
  TAX_METHOD_LABEL,
  formatIDR,
  type CalculationType,
  type ComponentCategory,
  type EmployeeStructureResponse,
  type PayrollAdjustment,
  type PayrollComponent,
  type PayrollPeriod,
  type SalaryStructureSummary,
} from "@/lib/payroll-types";

type Tab = "structures" | "components" | "adjustments";

const EMPTY_COMP = {
  code: "",
  name: "",
  category: "EARNING" as ComponentCategory,
  calculation_type: "FIXED" as CalculationType,
  is_fixed_wage: false,
  is_taxable: true,
  default_value: 0,
  cap_amount: "",
  sort_order: 100,
  is_active: true,
};

export function ComponentsClient({
  canConfig,
  canManage,
  canAdjustments,
}: {
  canConfig: boolean;
  canManage: boolean;
  canAdjustments: boolean;
}) {
  const sp = useSearchParams();
  const initialTab = (sp.get("tab") as Tab) || "structures";
  const [tab, setTab] = useState<Tab>(
    initialTab === "adjustments" && !canAdjustments ? "structures" : initialTab,
  );

  const [components, setComponents] = useState<PayrollComponent[]>([]);
  const [summaries, setSummaries] = useState<SalaryStructureSummary[]>([]);
  const [adjustments, setAdjustments] = useState<PayrollAdjustment[]>([]);
  const [periods, setPeriods] = useState<PayrollPeriod[]>([]);
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  // Modal Komponen Master
  const [compModal, setCompModal] = useState<{ open: boolean; edit: PayrollComponent | null }>({
    open: false,
    edit: null,
  });
  const [compForm, setCompForm] = useState(EMPTY_COMP);

  // Drawer Struktur Gaji Karyawan
  const [structDrawer, setStructDrawer] = useState<EmployeeStructureResponse | null>(null);
  const [structLoading, setStructLoading] = useState(false);
  const [structTab, setStructTab] = useState<"active" | "history">("active");
  const [effDate, setEffDate] = useState(() => localDateISO());
  const [structNotes, setStructNotes] = useState("");
  const [structAmounts, setStructAmounts] = useState<Record<string, string>>({});

  // Modal Tambah Adjustment / Rapel
  const [adjModal, setAdjModal] = useState(false);
  const [adjForm, setAdjForm] = useState({
    employee_id: "",
    reference_period_id: "",
    applied_period_id: "",
    adjustment_type: "ADDITION" as "ADDITION" | "DEDUCTION",
    is_taxable: true,
    amount: "",
    reason: "",
  });

  const [busy, setBusy] = useState(false);
  const [modalErr, setModalErr] = useState<string | null>(null);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const reqs: Promise<unknown>[] = [
          api<PayrollComponent[]>("/payroll/components", { signal }).then((r) => setComponents(r.data)),
          api<SalaryStructureSummary[]>(
            `/payroll/employees/structures${search.trim() ? `?q=${encodeURIComponent(search.trim())}` : ""}`,
            { signal },
          ).then((r) => setSummaries(r.data)),
        ];
        if (canAdjustments) {
          reqs.push(
            api<PayrollAdjustment[]>("/payroll/adjustments", { signal }).then((r) => setAdjustments(r.data)),
            api<PayrollPeriod[]>("/payroll/periods", { signal }).then((r) => setPeriods(r.data)),
          );
        }
        await Promise.all(reqs);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat konfigurasi gaji.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [search, canAdjustments],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  function openEditComp(c: PayrollComponent) {
    setCompForm({
      code: c.code,
      name: c.name,
      category: c.category,
      calculation_type: c.calculation_type,
      is_fixed_wage: c.is_fixed_wage,
      is_taxable: c.is_taxable,
      default_value: c.default_value,
      cap_amount: c.cap_amount ? String(c.cap_amount) : "",
      sort_order: c.sort_order,
      is_active: c.is_active,
    });
    setModalErr(null);
    setCompModal({ open: true, edit: c });
  }

  async function saveComp(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      const payload = {
        ...compForm,
        default_value: Number(compForm.default_value) || 0,
        cap_amount: compForm.cap_amount.trim() ? Number(compForm.cap_amount) : null,
        sort_order: Number(compForm.sort_order) || 100,
      };
      if (compModal.edit) {
        await api(`/payroll/components/${compModal.edit.id}`, { method: "PATCH", body: payload });
        setInfo(`Komponen ${compForm.name} berhasil diperbarui.`);
      } else {
        await api("/payroll/components", { method: "POST", body: payload });
        setInfo(`Komponen ${compForm.name} berhasil ditambahkan.`);
      }
      setCompModal({ open: false, edit: null });
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan komponen.");
    } finally {
      setBusy(false);
    }
  }

  async function openEmployeeStruct(empId: string) {
    setStructLoading(true);
    setModalErr(null);
    setStructTab("active");
    try {
      const res = await api<EmployeeStructureResponse>(`/payroll/employees/${empId}/structure`);
      setStructDrawer(res.data);
      const map: Record<string, string> = {};
      for (const a of res.data.active) {
        map[a.component_id] = String(a.amount_or_rate);
      }
      setStructAmounts(map);
      setEffDate(localDateISO());
      setStructNotes("");
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat struktur gaji karyawan.");
    } finally {
      setStructLoading(false);
    }
  }

  async function saveEmployeeStruct(e: React.FormEvent) {
    e.preventDefault();
    if (!structDrawer) return;
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      const items = Object.entries(structAmounts)
        .map(([component_id, val]) => ({ component_id, amount_or_rate: Number(val) || 0 }))
        .filter((it) => it.amount_or_rate > 0);
      await api(`/payroll/employees/${structDrawer.employee_id}/structure`, {
        method: "PUT",
        body: {
          effective_start_date: effDate,
          notes: structNotes,
          items,
        },
      });
      setInfo(`Struktur gaji ${structDrawer.full_name} berhasil diperbarui (efektif ${effDate}).`);
      setStructDrawer(null);
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan struktur gaji.");
    } finally {
      setBusy(false);
    }
  }

  async function saveAdjustment(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      await api("/payroll/adjustments", {
        method: "POST",
        body: {
          employee_id: adjForm.employee_id,
          reference_period_id: adjForm.reference_period_id || null,
          applied_period_id: adjForm.applied_period_id || null,
          adjustment_type: adjForm.adjustment_type,
          is_taxable: adjForm.is_taxable,
          amount: Math.round(Number(adjForm.amount) || 0),
          reason: adjForm.reason,
        },
      });
      setAdjModal(false);
      setAdjForm({
        employee_id: "",
        reference_period_id: "",
        applied_period_id: "",
        adjustment_type: "ADDITION",
        is_taxable: true,
        amount: "",
        reason: "",
      });
      setInfo("Adjustment / rapel berhasil dicatat dan akan otomatis diterapkan pada periode target.");
      await load();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan adjustment.");
    } finally {
      setBusy(false);
    }
  }

  async function cancelAdj(id: string) {
    setBusy(true);
    setError(null);
    try {
      await api(`/payroll/adjustments/${id}/cancel`, { method: "PATCH" });
      setInfo("Adjustment berhasil dibatalkan.");
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal membatalkan adjustment.");
    } finally {
      setBusy(false);
    }
  }

  // Komponen yang bisa diatur per individu karyawan (non-otomatis lembur/unpaid/PPh21)
  const assignableComps = components.filter(
    (c) =>
      c.is_active &&
      c.calculation_type !== "OVERTIME_PP35" &&
      c.calculation_type !== "PRORATA" &&
      c.calculation_type !== "STATUTORY_PPH21" &&
      c.calculation_type !== "STATUTORY_BPJS",
  );

  const lockedPeriods = periods.filter((p) => p.status === "LOCKED");
  const openPeriods = periods.filter((p) => p.status === "DRAFT" || p.status === "CALCULATED");

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Penggajian · Konfigurasi"
        title="Komponen, Struktur Gaji & Rapel"
        description="Atur master komponen pendapatan/potongan/BPJS, struktur gaji individu dengan riwayat efektif, dan adjustment pasca-penguncian."
        actions={
          tab === "components" && canConfig ? (
            <button
              type="button"
              className="btn-primary btn-sm"
              onClick={() => {
                setCompForm(EMPTY_COMP);
                setModalErr(null);
                setCompModal({ open: true, edit: null });
              }}
            >
              <IconPlus size={15} />
              Tambah Komponen
            </button>
          ) : tab === "adjustments" && canManage ? (
            <button
              type="button"
              className="btn-primary btn-sm"
              onClick={() => {
                setModalErr(null);
                setAdjModal(true);
              }}
            >
              <IconPlus size={15} />
              Buat Adjustment / Rapel
            </button>
          ) : undefined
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

      {/* Tabs + Search */}
      <section className="card flex flex-wrap items-center justify-between gap-3 p-4">
        <div className="inline-flex flex-wrap rounded-lg border border-line bg-subtle p-1" role="tablist">
          <button
            type="button"
            role="tab"
            aria-selected={tab === "structures"}
            onClick={() => setTab("structures")}
            className={`tab-btn ${tab === "structures" ? "tab-btn-active" : ""}`}
          >
            <IconUsers size={14} />
            Struktur Gaji Karyawan
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={tab === "components"}
            onClick={() => setTab("components")}
            className={`tab-btn ${tab === "components" ? "tab-btn-active" : ""}`}
          >
            <IconSliders size={14} />
            Master Komponen ({components.length})
          </button>
          {canAdjustments && (
            <button
              type="button"
              role="tab"
              aria-selected={tab === "adjustments"}
              onClick={() => setTab("adjustments")}
              className={`tab-btn ${tab === "adjustments" ? "tab-btn-active" : ""}`}
            >
              <IconWallet size={14} />
              Adjustment &amp; Rapel ({adjustments.filter((a) => a.status === "PENDING").length})
            </button>
          )}
        </div>

        {tab === "structures" && (
          <div className="relative min-w-[220px] flex-1 sm:max-w-xs">
            <IconSearch size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
            <input
              type="search"
              className="input pl-9"
              placeholder="Cari karyawan…"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
            />
          </div>
        )}
      </section>

      {/* Tab Content */}
      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          {tab === "structures" ? (
            <table className="table-stack w-full min-w-[820px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Departemen &amp; Jabatan</th>
                  <th className="th-cell">PTKP / PPh 21</th>
                  <th className="th-cell">Rekening</th>
                  <th className="th-cell text-right">Total Upah Tetap</th>
                  <th className="th-cell">Efektif Sejak</th>
                  <th className="th-cell text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && summaries.length === 0 ? (
                  <TableSkeleton cols={7} rows={5} />
                ) : summaries.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="table-stack-plain">
                      <EmptyState icon={<IconUsers size={22} />} title="Belum ada karyawan aktif" />
                    </td>
                  </tr>
                ) : (
                  summaries.map((s) => (
                    <tr key={s.employee_id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Karyawan">
                        <div className="flex items-center gap-2.5">
                          <Avatar name={s.full_name} size="sm" />
                          <div>
                            <p className="font-medium text-ink">{s.full_name}</p>
                            <p className="font-mono text-[11px] text-muted">{s.employee_code}</p>
                          </div>
                        </div>
                      </td>
                      <td className="td-cell" data-label="Departemen">
                        <p className="text-ink">{s.department_name || "—"}</p>
                        <p className="text-xs text-muted">{s.position_title}</p>
                      </td>
                      <td className="td-cell" data-label="Pajak">
                        <span className="badge-neutral text-[11px]">
                          {s.ptkp_status} · {TAX_METHOD_LABEL[s.tax_method]}
                        </span>
                      </td>
                      <td className="td-cell" data-label="Rekening">
                        <StatusBadge tone={s.has_bank_account ? "success" : "warning"} dot>
                          {s.has_bank_account ? "Tersedia" : "Belum diisi"}
                        </StatusBadge>
                      </td>
                      <td className="td-cell text-right font-mono font-semibold tabular-nums text-ink" data-label="Upah Tetap">
                        {formatIDR(s.total_fixed_wage)}
                        <p className="text-[11px] font-normal text-muted">{s.component_count} komponen</p>
                      </td>
                      <td className="td-cell font-mono text-xs text-muted" data-label="Efektif">
                        {s.last_effective_date ?? "Belum diatur"}
                      </td>
                      <td className="td-cell text-right" data-label="Aksi">
                        <button
                          type="button"
                          onClick={() => openEmployeeStruct(s.employee_id)}
                          className="inline-flex items-center gap-1 text-xs font-semibold text-accent hover:underline underline-offset-4"
                        >
                          <IconPencil size={13} /> {canManage ? "Atur Gaji" : "Lihat"}
                        </button>
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          ) : tab === "components" ? (
            <table className="table-stack w-full min-w-[840px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Kode &amp; Nama Komponen</th>
                  <th className="th-cell">Kategori</th>
                  <th className="th-cell">Tipe Kalkulasi</th>
                  <th className="th-cell text-right">Default / Cap</th>
                  <th className="th-cell">Atribut</th>
                  <th className="th-cell">Status</th>
                  {canConfig && <th className="th-cell text-right">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {components.map((c) => (
                  <tr key={c.id} className="transition-colors hover:bg-subtle/50">
                    <td className="td-cell" data-label="Komponen">
                      <p className="font-medium text-ink">{c.name}</p>
                      <p className="font-mono text-[11px] text-muted">
                        {c.code} {c.is_system ? "· Sistem" : ""}
                      </p>
                    </td>
                    <td className="td-cell" data-label="Kategori">
                      <span
                        className={
                          c.category === "EARNING"
                            ? "badge-success"
                            : c.category === "DEDUCTION"
                              ? "badge-warning"
                              : "badge-info"
                        }
                      >
                        {CATEGORY_LABEL[c.category]}
                      </span>
                    </td>
                    <td className="td-cell text-xs text-muted" data-label="Kalkulasi">
                      {CALC_TYPE_LABEL[c.calculation_type]}
                    </td>
                    <td className="td-cell text-right font-mono text-xs tabular-nums text-ink" data-label="Default">
                      {c.calculation_type === "STATUTORY_BPJS" ||
                      c.calculation_type === "PERCENTAGE_BASE" ||
                      c.calculation_type === "PERCENTAGE_GROSS"
                        ? `${c.default_value}%`
                        : c.default_value > 0
                          ? formatIDR(c.default_value)
                          : "—"}
                      {c.cap_amount ? <p className="text-[11px] text-muted">Cap: {formatIDR(c.cap_amount)}</p> : null}
                    </td>
                    <td className="td-cell" data-label="Atribut">
                      <div className="flex flex-wrap gap-1">
                        {c.is_fixed_wage && <span className="badge-brand text-[10px]">Upah Tetap</span>}
                        {c.is_taxable && <span className="badge-neutral text-[10px]">Kena PPh 21</span>}
                      </div>
                    </td>
                    <td className="td-cell" data-label="Status">
                      <StatusBadge tone={c.is_active ? "success" : "neutral"} dot>
                        {c.is_active ? "Aktif" : "Nonaktif"}
                      </StatusBadge>
                    </td>
                    {canConfig && (
                      <td className="td-cell text-right" data-label="Aksi">
                        <button
                          type="button"
                          onClick={() => openEditComp(c)}
                          className="inline-flex items-center gap-1 text-xs font-medium text-accent hover:underline underline-offset-4"
                        >
                          <IconPencil size={13} /> Ubah
                        </button>
                      </td>
                    )}
                  </tr>
                ))}
              </tbody>
            </table>
          ) : (
            <table className="table-stack w-full min-w-[780px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Tipe</th>
                  <th className="th-cell text-right">Nominal</th>
                  <th className="th-cell">Ref / Target Periode</th>
                  <th className="th-cell">Alasan</th>
                  <th className="th-cell">Status</th>
                  {canManage && <th className="th-cell text-right">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {adjustments.length === 0 ? (
                  <tr>
                    <td colSpan={canManage ? 7 : 6} className="table-stack-plain">
                      <EmptyState
                        icon={<IconWallet size={22} />}
                        title="Belum ada adjustment / rapel"
                        description="Gunakan fitur ini jika ditemukan koreksi pada periode payroll yang sudah terkunci (LOCKED)."
                      />
                    </td>
                  </tr>
                ) : (
                  adjustments.map((a) => (
                    <tr key={a.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Karyawan">
                        <p className="font-medium text-ink">{a.employee_name}</p>
                        <p className="font-mono text-[11px] text-muted">{a.employee_code}</p>
                      </td>
                      <td className="td-cell" data-label="Tipe">
                        <span className={a.adjustment_type === "ADDITION" ? "badge-success" : "badge-warning"}>
                          {a.adjustment_type === "ADDITION" ? "Penambahan (+)" : "Potongan (-)"}
                        </span>
                      </td>
                      <td className="td-cell text-right font-mono font-semibold tabular-nums text-ink" data-label="Nominal">
                        {a.adjustment_type === "DEDUCTION" ? "-" : "+"}
                        {formatIDR(a.amount)}
                      </td>
                      <td className="td-cell font-mono text-xs text-muted" data-label="Periode">
                        Ref: {a.reference_period_code ?? "—"} · Target: {a.applied_period_code ?? "Berikutnya"}
                      </td>
                      <td className="td-cell text-xs text-ink" data-label="Alasan">
                        {a.reason}
                      </td>
                      <td className="td-cell" data-label="Status">
                        <StatusBadge
                          tone={a.status === "APPLIED" ? "success" : a.status === "CANCELLED" ? "neutral" : "warning"}
                          dot
                        >
                          {a.status === "APPLIED" ? "Diterapkan" : a.status === "CANCELLED" ? "Dibatalkan" : "Menunggu"}
                        </StatusBadge>
                      </td>
                      {canManage && (
                        <td className="td-cell text-right" data-label="Aksi">
                          {a.status === "PENDING" && (
                            <button
                              type="button"
                              disabled={busy}
                              onClick={() => cancelAdj(a.id)}
                              className="inline-flex items-center gap-1 text-xs font-medium text-red-600 hover:underline underline-offset-4"
                            >
                              <IconTrash size={13} /> Batalkan
                            </button>
                          )}
                        </td>
                      )}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>
      </section>

      {/* Drawer Struktur Gaji Individu */}
      <Drawer
        open={structDrawer !== null || structLoading}
        width="lg"
        eyebrow={structDrawer ? `${structDrawer.employee_code} · ${structDrawer.department_name}` : "Struktur Gaji"}
        title={structDrawer ? structDrawer.full_name : "Memuat struktur gaji…"}
        description={
          structDrawer
            ? `${structDrawer.position_title} · PTKP ${structDrawer.ptkp_status} · ${TAX_METHOD_LABEL[structDrawer.tax_method]}`
            : undefined
        }
        onClose={() => !busy && setStructDrawer(null)}
        footer={
          structDrawer && (
            <>
              <button type="button" className="btn-secondary" disabled={busy} onClick={() => setStructDrawer(null)}>
                Tutup
              </button>
              {canManage && structTab === "active" && (
                <button type="submit" form="emp-struct-form" className="btn-primary" disabled={busy}>
                  {busy ? "Menyimpan…" : "Simpan Perubahan Gaji"}
                </button>
              )}
            </>
          )
        }
      >
        {structLoading || !structDrawer ? (
          <div className="h-40 animate-pulse rounded-xl bg-subtle" />
        ) : (
          <div className="space-y-5">
            <div className="inline-flex rounded-lg border border-line bg-subtle p-1">
              <button
                type="button"
                onClick={() => setStructTab("active")}
                className={`tab-btn ${structTab === "active" ? "tab-btn-active" : ""}`}
              >
                Komponen Aktif
              </button>
              <button
                type="button"
                onClick={() => setStructTab("history")}
                className={`tab-btn ${structTab === "history" ? "tab-btn-active" : ""}`}
              >
                Riwayat Perubahan ({structDrawer.history.length})
              </button>
            </div>

            {structTab === "active" ? (
              <form id="emp-struct-form" onSubmit={saveEmployeeStruct} className="space-y-4">
                {canManage && (
                  <div className="grid gap-3 rounded-xl border border-line bg-subtle/40 p-3.5 sm:grid-cols-2">
                    <div>
                      <label className="label" htmlFor="st-eff">
                        Tanggal Efektif Perubahan *
                      </label>
                      <input
                        id="st-eff"
                        type="date"
                        required
                        className="input font-mono"
                        value={effDate}
                        onChange={(e) => setEffDate(e.target.value)}
                      />
                    </div>
                    <div>
                      <label className="label" htmlFor="st-notes">
                        Keterangan (mis. Promosi / Review Tahunan)
                      </label>
                      <input
                        id="st-notes"
                        className="input"
                        placeholder="Penyesuaian gaji berkala…"
                        value={structNotes}
                        onChange={(e) => setStructNotes(e.target.value)}
                      />
                    </div>
                  </div>
                )}

                <div className="space-y-3">
                  {assignableComps.map((c) => {
                    const isPct = c.calculation_type === "PERCENTAGE_BASE" || c.calculation_type === "PERCENTAGE_GROSS";
                    return (
                      <div key={c.id} className="rounded-xl border border-line p-3.5">
                        <div className="flex items-center justify-between gap-2">
                          <div>
                            <p className="text-[13px] font-medium text-ink">{c.name}</p>
                            <p className="text-[11px] text-muted">
                              {CATEGORY_LABEL[c.category]} · {CALC_TYPE_LABEL[c.calculation_type]}
                              {c.is_fixed_wage ? " · Dasar Lembur & BPJS" : ""}
                            </p>
                          </div>
                          <span className="font-mono text-[11px] text-muted">{c.code}</span>
                        </div>
                        <div className="mt-2.5 flex items-center gap-2">
                          <span className="text-xs font-medium text-muted">{isPct ? "%" : "Rp"}</span>
                          <input
                            type="number"
                            min={0}
                            step={isPct ? "0.01" : "1000"}
                            disabled={!canManage}
                            className="input font-mono text-right tabular-nums"
                            placeholder="0"
                            value={structAmounts[c.id] ?? ""}
                            onChange={(e) => setStructAmounts({ ...structAmounts, [c.id]: e.target.value })}
                          />
                        </div>
                      </div>
                    );
                  })}
                </div>
                <p className="text-[11px] text-muted">
                  Komponen otomatis seperti Lembur PP 35/2021, Potongan Unpaid/Alpa, BPJS (dengan Cap), dan PPh 21 dihitung otomatis oleh mesin payroll.
                </p>
                <FormError message={modalErr} />
              </form>
            ) : structDrawer.history.length === 0 ? (
              <EmptyState icon={<IconWallet size={20} />} title="Belum ada riwayat perubahan gaji sebelumnya" />
            ) : (
              <ul className="divide-y divide-line rounded-xl border border-line">
                {structDrawer.history.map((h) => (
                  <li key={h.id} className="flex items-center justify-between gap-3 px-3.5 py-3 text-xs">
                    <div>
                      <p className="font-medium text-ink">{h.component_name}</p>
                      <p className="font-mono text-[11px] text-muted">
                        {h.effective_start_date} → {h.effective_end_date ?? "Sekarang"}
                        {h.notes ? ` · ${h.notes}` : ""}
                      </p>
                    </div>
                    <span className="font-mono font-semibold tabular-nums text-ink">{formatIDR(h.amount_or_rate)}</span>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </Drawer>

      {/* Modal Tambah/Ubah Master Komponen */}
      <Modal
        open={compModal.open}
        size="md"
        icon={<IconSliders size={18} />}
        title={compModal.edit ? `Ubah Komponen ${compModal.edit.code}` : "Tambah Komponen Gaji Baru"}
        onClose={() => !busy && setCompModal({ open: false, edit: null })}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setCompModal({ open: false, edit: null })}>
              Batal
            </button>
            <button type="submit" form="comp-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan Komponen"}
            </button>
          </>
        }
      >
        <form id="comp-form" onSubmit={saveComp} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="cp-code">
                Kode *
              </label>
              <input
                id="cp-code"
                required
                disabled={Boolean(compModal.edit)}
                className="input font-mono uppercase"
                placeholder="ALLOW_COMM"
                value={compForm.code}
                onChange={(e) => setCompForm({ ...compForm, code: e.target.value.toUpperCase() })}
              />
            </div>
            <div>
              <label className="label" htmlFor="cp-name">
                Nama Komponen *
              </label>
              <input
                id="cp-name"
                required
                className="input"
                placeholder="Tunjangan Komunikasi"
                value={compForm.name}
                onChange={(e) => setCompForm({ ...compForm, name: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="cp-cat">
                Kategori *
              </label>
              <select
                id="cp-cat"
                disabled={Boolean(compModal.edit?.is_system)}
                className="input"
                value={compForm.category}
                onChange={(e) => setCompForm({ ...compForm, category: e.target.value as ComponentCategory })}
              >
                <option value="EARNING">Pendapatan (EARNING)</option>
                <option value="DEDUCTION">Potongan (DEDUCTION)</option>
                <option value="COMPANY_CONTRIBUTION">Iuran Perusahaan</option>
              </select>
            </div>
            <div>
              <label className="label" htmlFor="cp-calc">
                Tipe Kalkulasi *
              </label>
              <select
                id="cp-calc"
                disabled={Boolean(compModal.edit?.is_system)}
                className="input"
                value={compForm.calculation_type}
                onChange={(e) => setCompForm({ ...compForm, calculation_type: e.target.value as CalculationType })}
              >
                <option value="FIXED">Nominal Tetap</option>
                <option value="ATTENDANCE_BASED">Per Hari Hadir</option>
                <option value="PERCENTAGE_BASE">% dari Gaji Pokok</option>
                <option value="PERCENTAGE_GROSS">% dari Bruto</option>
                <option value="STATUTORY_BPJS">BPJS Otomatis (% + Cap)</option>
              </select>
            </div>
            <div>
              <label className="label" htmlFor="cp-def">
                Nilai Default (Rp atau %)
              </label>
              <input
                id="cp-def"
                type="number"
                step="0.01"
                min={0}
                className="input font-mono"
                value={compForm.default_value}
                onChange={(e) => setCompForm({ ...compForm, default_value: Number(e.target.value) })}
              />
            </div>
            <div>
              <label className="label" htmlFor="cp-cap">
                Batas Atas / Cap BPJS (Rp, opsional)
              </label>
              <input
                id="cp-cap"
                type="number"
                min={0}
                className="input font-mono"
                placeholder="12000000"
                value={compForm.cap_amount}
                onChange={(e) => setCompForm({ ...compForm, cap_amount: e.target.value })}
              />
            </div>
          </div>
          <div className="flex flex-wrap gap-4">
            <label className="flex items-center gap-2 text-sm text-ink">
              <input
                type="checkbox"
                className="h-4 w-4 accent-brand"
                disabled={compModal.edit?.code === "BASIC_SALARY"}
                checked={compForm.is_fixed_wage}
                onChange={(e) => setCompForm({ ...compForm, is_fixed_wage: e.target.checked })}
              />
              <span>Termasuk Upah Tetap (dasar lembur 1/173 &amp; BPJS)</span>
            </label>
            <label className="flex items-center gap-2 text-sm text-ink">
              <input
                type="checkbox"
                className="h-4 w-4 accent-brand"
                disabled={compModal.edit?.code === "BASIC_SALARY"}
                checked={compForm.is_taxable}
                onChange={(e) => setCompForm({ ...compForm, is_taxable: e.target.checked })}
              />
              <span>Objek PPh 21 (Taxable)</span>
            </label>
            <label className="flex items-center gap-2 text-sm text-ink">
              <input
                type="checkbox"
                className="h-4 w-4 accent-brand"
                disabled={compModal.edit?.code === "BASIC_SALARY"}
                checked={compForm.is_active}
                onChange={(e) => setCompForm({ ...compForm, is_active: e.target.checked })}
              />
              <span>Aktif digunakan pada kalkulasi</span>
            </label>
          </div>
          <FormError message={modalErr} />
        </form>
      </Modal>

      {/* Modal Tambah Adjustment / Rapel */}
      <Modal
        open={adjModal}
        size="md"
        icon={<IconWallet size={18} />}
        title="Buat Adjustment / Rapel Payroll"
        description="Untuk koreksi gaji setelah periode sebelumnya terkunci permanen atau bonus/potongan khusus."
        onClose={() => !busy && setAdjModal(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setAdjModal(false)}>
              Batal
            </button>
            <button type="submit" form="adj-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan Adjustment"}
            </button>
          </>
        }
      >
        <form id="adj-form" onSubmit={saveAdjustment} className="space-y-4">
          <div>
            <label className="label" htmlFor="aj-emp">
              Karyawan *
            </label>
            <select
              id="aj-emp"
              required
              className="input"
              value={adjForm.employee_id}
              onChange={(e) => setAdjForm({ ...adjForm, employee_id: e.target.value })}
            >
              <option value="">Pilih karyawan…</option>
              {summaries.map((s) => (
                <option key={s.employee_id} value={s.employee_id}>
                  {s.employee_code} — {s.full_name}
                </option>
              ))}
            </select>
          </div>
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="aj-type">
                Tipe *
              </label>
              <select
                id="aj-type"
                className="input"
                value={adjForm.adjustment_type}
                onChange={(e) => setAdjForm({ ...adjForm, adjustment_type: e.target.value as "ADDITION" | "DEDUCTION" })}
              >
                <option value="ADDITION">Penambahan / Rapel (+)</option>
                <option value="DEDUCTION">Potongan / Koreksi (-)</option>
              </select>
            </div>
            <div>
              <label className="label" htmlFor="aj-amt">
                Nominal (Rp) *
              </label>
              <input
                id="aj-amt"
                type="number"
                required
                min={1}
                className="input font-mono"
                placeholder="500000"
                value={adjForm.amount}
                onChange={(e) => setAdjForm({ ...adjForm, amount: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="aj-ref">
                Periode Referensi (Terkunci, opsional)
              </label>
              <select
                id="aj-ref"
                className="input"
                value={adjForm.reference_period_id}
                onChange={(e) => setAdjForm({ ...adjForm, reference_period_id: e.target.value })}
              >
                <option value="">Tidak merujuk periode tertentu</option>
                {lockedPeriods.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.period_code} — {p.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="aj-app">
                Terapkan di Periode
              </label>
              <select
                id="aj-app"
                className="input"
                value={adjForm.applied_period_id}
                onChange={(e) => setAdjForm({ ...adjForm, applied_period_id: e.target.value })}
              >
                <option value="">Otomatis pada periode berikutnya</option>
                {openPeriods.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.period_code} — {p.name}
                  </option>
                ))}
              </select>
            </div>
          </div>
          <div>
            <label className="label" htmlFor="aj-reason">
              Alasan / Keterangan *
            </label>
            <textarea
              id="aj-reason"
              required
              minLength={5}
              rows={2}
              className="input"
              placeholder="Rapel lembur periode sebelumnya yang baru terverifikasi…"
              value={adjForm.reason}
              onChange={(e) => setAdjForm({ ...adjForm, reason: e.target.value })}
            />
          </div>
          <label className="flex items-center gap-2 text-sm text-ink">
            <input
              type="checkbox"
              className="h-4 w-4 accent-brand"
              checked={adjForm.is_taxable}
              onChange={(e) => setAdjForm({ ...adjForm, is_taxable: e.target.checked })}
            />
            <span>Masuk perhitungan objek pajak PPh 21</span>
          </label>
          <FormError message={modalErr} />
        </form>
      </Modal>
    </div>
  );
}
