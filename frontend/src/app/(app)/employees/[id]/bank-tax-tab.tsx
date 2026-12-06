"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { Alert, EmptyState, InfoField, SectionHeading } from "@/components/ui";
import { IconArrowRight, IconEye, IconEyeOff, IconLock, IconPencil, IconWallet } from "@/components/icons";
import type { BankTax } from "@/lib/types";
import {
  CATEGORY_LABEL,
  TAX_METHOD_LABEL,
  formatComponentRate,
  formatIDR,
  type EmployeeStructureResponse,
  type TaxMethod,
} from "@/lib/payroll-types";
import { formatDateID } from "@/lib/date";

interface Props {
  employeeId: string;
  canUpdate: boolean;
  canReadSalary?: boolean;
  canManageSalary?: boolean;
}

const PTKP_OPTIONS = ["TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3", "HB/0", "HB/1", "HB/2", "HB/3"];

function maskValue(v: string, reveal: boolean): string {
  if (!v) return "Belum diisi";
  if (reveal) return v;
  if (v.length <= 4) return "•".repeat(v.length);
  return "•".repeat(Math.min(10, v.length - 4)) + v.slice(-4);
}

const EMPTY_FORM = {
  bank_name: "",
  bank_code: "",
  account_number: "",
  account_holder_name: "",
  npwp: "",
  ptkp_status: "TK/0",
  tax_method: "GROSS",
  bpjs_kesehatan_no: "",
  bpjs_ketenagakerjaan_no: "",
};

export function BankTaxTab({ employeeId, canUpdate, canReadSalary = false, canManageSalary = false }: Props) {
  const [data, setData] = useState<BankTax | null>(null);
  const [salary, setSalary] = useState<EmployeeStructureResponse | null>(null);
  const [salaryError, setSalaryError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [reveal, setReveal] = useState(false);
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [modalErr, setModalErr] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const [form, setForm] = useState(EMPTY_FORM);

  // Auto-re-mask angka sensitif setelah 30 detik (UU PDP).
  useEffect(() => {
    if (!reveal) return;
    const t = setTimeout(() => setReveal(false), 30_000);
    return () => clearTimeout(t);
  }, [reveal]);

  useEffect(() => {
    const ctrl = new AbortController();
    setReveal(false);
    setData(null);
    setSalary(null);
    setSalaryError(null);
    setError(null);
    setInfo(null);
    setLoading(true);
    api<BankTax>(`/employees/${employeeId}/bank-tax`, { signal: ctrl.signal })
      .then((res) => {
        setData(res.data);
        setError(null);
      })
      .catch((e) => {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat data rekening & pajak.");
      })
      .finally(() => {
        if (!ctrl.signal.aborted) setLoading(false);
      });
    if (canReadSalary) {
      api<EmployeeStructureResponse>(`/payroll/employees/${employeeId}/structure`, { signal: ctrl.signal })
        .then((res) => {
          setSalary(res.data);
          setSalaryError(null);
        })
        .catch((e) => {
          if (e instanceof DOMException && e.name === "AbortError") return;
          setSalaryError(e instanceof ApiError ? e.message : "Gagal memuat struktur gaji karyawan.");
        });
    }
    return () => ctrl.abort();
  }, [employeeId, canReadSalary]);

  function startEdit() {
    setForm(
      data
        ? {
            bank_name: data.bank_name,
            bank_code: data.bank_code,
            account_number: data.account_number,
            account_holder_name: data.account_holder_name,
            npwp: data.npwp,
            ptkp_status: data.ptkp_status || "TK/0",
            tax_method: data.tax_method || "GROSS",
            bpjs_kesehatan_no: data.bpjs_kesehatan_no,
            bpjs_ketenagakerjaan_no: data.bpjs_ketenagakerjaan_no,
          }
        : EMPTY_FORM,
    );
    setModalErr(null);
    setInfo(null);
    setEditing(true);
  }

  function closeEdit() {
    if (busy) return;
    setEditing(false);
    setForm(EMPTY_FORM);
    setModalErr(null);
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      const res = await api<BankTax>(`/employees/${employeeId}/bank-tax`, {
        method: "PUT",
        body: form,
      });
      setData(res.data);
      setEditing(false);
      setForm(EMPTY_FORM);
      setInfo("Data rekening bank, pajak, dan BPJS berhasil disimpan terenkripsi.");
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan data.");
    } finally {
      setBusy(false);
    }
  }

  if (loading) {
    return (
      <div className="space-y-4">
        <div className="skeleton h-12 rounded-lg" />
        <div className="skeleton h-56 rounded-xl" />
      </div>
    );
  }

  const hasSensitiveData = Boolean(
    data && (data.account_number || data.npwp || data.bpjs_kesehatan_no || data.bpjs_ketenagakerjaan_no),
  );

  return (
    <div className="space-y-4">
      <Alert tone="info" title="Data terenkripsi">
        Seluruh nomor rekening, NPWP, dan nomor BPJS dienkripsi AES-256-GCM. Setiap akses pembacaan dan perubahan
        tercatat di Audit Log (UU PDP).
      </Alert>

      <FormError message={error} />
      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <SectionHeading
          title="Rekening bank, pajak &amp; BPJS"
          description={
            data?.updated_at
              ? `Terakhir diperbarui ${formatDateID(data.updated_at)}.${reveal ? " Angka akan disembunyikan otomatis dalam 30 detik." : ""}`
              : "Lengkapi data payroll dan kewajiban pajak karyawan."
          }
        />
        <div className="flex flex-wrap items-center gap-2">
          {hasSensitiveData && (
            <button type="button" className="btn-secondary btn-sm" onClick={() => setReveal((v) => !v)}>
              {reveal ? <IconEyeOff size={15} /> : <IconEye size={15} />}
              {reveal ? "Sembunyikan angka" : "Tampilkan angka"}
            </button>
          )}
          {canUpdate && (
            <button type="button" className="btn-primary btn-sm" onClick={startEdit}>
              <IconPencil size={15} />
              {data?.has_bank ? "Ubah data" : "Lengkapi data"}
            </button>
          )}
        </div>
      </div>

      {data ? (
        <div className="grid gap-4 lg:grid-cols-3">
          <section className="card p-5 sm:p-6 lg:col-span-2">
            <h3 className="flex items-center gap-2 text-[15px] font-semibold text-ink">
              <span className="icon-tile h-8 w-8">
                <IconWallet size={16} />
              </span>
              Rekening bank
            </h3>
            <dl className="mt-4 grid gap-x-6 gap-y-5 sm:grid-cols-2">
              <InfoField
                label="Nama bank"
                value={data.bank_name ? `${data.bank_name}${data.bank_code ? ` (${data.bank_code})` : ""}` : "Belum diisi"}
              />
              <InfoField label="Nomor rekening" value={maskValue(data.account_number, reveal)} mono />
              <InfoField label="Nama pemilik rekening" value={data.account_holder_name || "Belum diisi"} />
              <InfoField
                label="Metode PPh 21"
                value={TAX_METHOD_LABEL[(data.tax_method || "GROSS") as TaxMethod] ?? data.tax_method ?? "Gross"}
              />
            </dl>
          </section>

          <section className="card p-5 sm:p-6">
            <h3 className="flex items-center gap-2 text-[15px] font-semibold text-ink">
              <span className="icon-tile h-8 w-8">
                <IconLock size={16} />
              </span>
              Pajak &amp; BPJS
            </h3>
            <dl className="mt-4 grid gap-4">
              <InfoField label="NPWP" value={maskValue(data.npwp, reveal)} mono />
              <InfoField label="Status PTKP" value={data.ptkp_status || "TK/0"} mono />
              <InfoField label="No. BPJS Kesehatan" value={maskValue(data.bpjs_kesehatan_no, reveal)} mono />
              <InfoField
                label="No. BPJS Ketenagakerjaan"
                value={maskValue(data.bpjs_ketenagakerjaan_no, reveal)}
                mono
              />
            </dl>
          </section>
        </div>
      ) : (
        <div className="card">
          <EmptyState
            icon={<IconWallet size={22} />}
            title="Belum ada data rekening & pajak"
            description="Lengkapi data bank, NPWP, dan BPJS agar proses payroll dapat berjalan."
            action={
              canUpdate ? (
                <button type="button" className="btn-primary btn-sm" onClick={startEdit}>
                  <IconPencil size={15} />
                  Lengkapi data
                </button>
              ) : undefined
            }
          />
        </div>
      )}

      {canReadSalary && (
        <section className="card p-5 sm:p-6">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line pb-4">
            <div>
              <h3 className="text-[15px] font-semibold text-ink">Struktur Gaji Aktif</h3>
              {!salaryError && (
                <p className="text-xs text-muted">
                  Total upah tetap dasar lembur PP 35/2021 &amp; BPJS:{" "}
                  <span className="font-mono font-semibold text-ink">
                    {salary ? formatIDR(salary.total_fixed_wage) : "—"}
                  </span>
                </p>
              )}
            </div>
            {canManageSalary && (
              <Link href="/payroll/components?tab=structures" className="btn-secondary btn-sm">
                Atur Struktur Gaji
                <IconArrowRight size={13} />
              </Link>
            )}
          </div>
          {salaryError ? (
            <Alert tone="danger" title="Gagal memuat struktur gaji" className="mt-4">
              {salaryError}
            </Alert>
          ) : !salary || salary.active.length === 0 ? (
            <p className="mt-4 text-xs text-muted">Belum ada komponen gaji aktif yang ditetapkan untuk karyawan ini.</p>
          ) : (
            <ul className="mt-3 divide-y divide-line">
              {salary.active.map((it) => (
                <li key={it.id} className="flex items-center justify-between gap-3 py-2.5 text-[13px]">
                  <div>
                    <p className="font-medium text-ink">{it.component_name}</p>
                    <p className="text-[11px] text-muted">
                      {CATEGORY_LABEL[it.category]} · Efektif {formatDateID(it.effective_start_date)}
                    </p>
                  </div>
                  <span className="font-mono font-semibold tabular-nums text-ink">
                    {formatComponentRate(it.amount_or_rate, it.calculation_type)}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}

      <Modal
        open={editing}
        size="lg"
        title={data?.has_bank ? "Ubah data rekening & pajak" : "Lengkapi data rekening & pajak"}
        description="Data disimpan terenkripsi. Perubahan akan tercatat di Audit Log."
        icon={<IconWallet size={17} />}
        onClose={closeEdit}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={closeEdit}>
              Batal
            </button>
            <button type="submit" form="bank-tax-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan data"}
            </button>
          </>
        }
      >
        <form id="bank-tax-form" onSubmit={save} className="space-y-6">
          <fieldset className="space-y-4">
            <legend className="mb-1 text-xs font-semibold uppercase tracking-wide text-muted">Rekening bank</legend>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="bt-bank">Nama bank *</label>
                <input
                  id="bt-bank"
                  className="input"
                  required
                  placeholder="Bank Mandiri / BCA"
                  value={form.bank_name}
                  onChange={(e) => setForm({ ...form, bank_name: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="bt-bcode">Kode bank (opsional)</label>
                <input
                  id="bt-bcode"
                  inputMode="numeric"
                  className="input font-mono"
                  placeholder="008 / 014"
                  value={form.bank_code}
                  onChange={(e) => setForm({ ...form, bank_code: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="bt-acc">Nomor rekening *</label>
                <input
                  id="bt-acc"
                  inputMode="numeric"
                  className="input font-mono"
                  required
                  placeholder="4–30 digit angka"
                  value={form.account_number}
                  onChange={(e) => setForm({ ...form, account_number: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="bt-holder">Nama pemilik rekening *</label>
                <input
                  id="bt-holder"
                  className="input"
                  required
                  value={form.account_holder_name}
                  onChange={(e) => setForm({ ...form, account_holder_name: e.target.value })}
                />
              </div>
            </div>
          </fieldset>

          <fieldset className="space-y-4">
            <legend className="mb-1 text-xs font-semibold uppercase tracking-wide text-muted">Pajak</legend>
            <div className="grid gap-4 sm:grid-cols-3">
              <div>
                <label className="label" htmlFor="bt-npwp">NPWP</label>
                <input
                  id="bt-npwp"
                  inputMode="numeric"
                  className="input font-mono"
                  placeholder="15/16 digit, opsional"
                  value={form.npwp}
                  onChange={(e) => setForm({ ...form, npwp: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="bt-ptkp">Status PTKP</label>
                <select
                  id="bt-ptkp"
                  className="input font-mono"
                  value={form.ptkp_status}
                  onChange={(e) => setForm({ ...form, ptkp_status: e.target.value })}
                >
                  {PTKP_OPTIONS.map((p) => (
                    <option key={p} value={p}>{p}</option>
                  ))}
                </select>
              </div>
              <div>
                <label className="label" htmlFor="bt-method">Metode PPh 21</label>
                <select
                  id="bt-method"
                  className="input font-mono"
                  value={form.tax_method}
                  onChange={(e) => setForm({ ...form, tax_method: e.target.value })}
                >
                  <option value="GROSS">GROSS</option>
                  <option value="GROSS_UP">GROSS_UP</option>
                  <option value="NET">NET</option>
                </select>
              </div>
            </div>
          </fieldset>

          <fieldset className="space-y-4">
            <legend className="mb-1 text-xs font-semibold uppercase tracking-wide text-muted">BPJS</legend>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="bt-kes">No. BPJS Kesehatan</label>
                <input
                  id="bt-kes"
                  inputMode="numeric"
                  className="input font-mono"
                  value={form.bpjs_kesehatan_no}
                  onChange={(e) => setForm({ ...form, bpjs_kesehatan_no: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="bt-ket">No. BPJS Ketenagakerjaan</label>
                <input
                  id="bt-ket"
                  inputMode="numeric"
                  className="input font-mono"
                  value={form.bpjs_ketenagakerjaan_no}
                  onChange={(e) => setForm({ ...form, bpjs_ketenagakerjaan_no: e.target.value })}
                />
              </div>
            </div>
          </fieldset>

          <FormError message={modalErr} />
        </form>
      </Modal>
    </div>
  );
}
