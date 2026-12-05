"use client";

import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import type { BankTax } from "@/lib/types";

interface Props {
  employeeId: string;
  canUpdate: boolean;
}

const PTKP_OPTIONS = ["TK/0", "TK/1", "TK/2", "TK/3", "K/0", "K/1", "K/2", "K/3", "HB/0", "HB/1", "HB/2", "HB/3"];

function maskValue(v: string, reveal: boolean): string {
  if (!v) return "Belum diisi";
  if (reveal) return v;
  if (v.length <= 4) return "•".repeat(v.length);
  return "•".repeat(Math.min(10, v.length - 4)) + v.slice(-4);
}

export function BankTaxTab({ employeeId, canUpdate }: Props) {
  const [data, setData] = useState<BankTax | null>(null);
  const [loading, setLoading] = useState(true);
  const [reveal, setReveal] = useState(false);
  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const [form, setForm] = useState({
    bank_name: "",
    bank_code: "",
    account_number: "",
    account_holder_name: "",
    npwp: "",
    ptkp_status: "TK/0",
    tax_method: "GROSS",
    bpjs_kesehatan_no: "",
    bpjs_ketenagakerjaan_no: "",
  });

  useEffect(() => {
    let alive = true;
    setLoading(true);
    api<BankTax>(`/employees/${employeeId}/bank-tax`)
      .then((res) => {
        if (!alive) return;
        setData(res.data);
        setError(null);
      })
      .catch((e) => {
        if (!alive) return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat data rekening & pajak.");
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [employeeId]);

  function startEdit() {
    if (!data) return;
    setForm({
      bank_name: data.bank_name,
      bank_code: data.bank_code,
      account_number: data.account_number,
      account_holder_name: data.account_holder_name,
      npwp: data.npwp,
      ptkp_status: data.ptkp_status || "TK/0",
      tax_method: data.tax_method || "GROSS",
      bpjs_kesehatan_no: data.bpjs_kesehatan_no,
      bpjs_ketenagakerjaan_no: data.bpjs_ketenagakerjaan_no,
    });
    setError(null);
    setInfo(null);
    setEditing(true);
  }

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      const res = await api<BankTax>(`/employees/${employeeId}/bank-tax`, {
        method: "PUT",
        body: form,
      });
      setData(res.data);
      setEditing(false);
      setInfo("Data rekening bank, pajak, dan BPJS berhasil disimpan terenkripsi.");
    } catch (err) {
      setError(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan data.");
    } finally {
      setBusy(false);
    }
  }

  if (loading) {
    return (
      <div className="card p-6">
        <div className="h-24 animate-pulse rounded bg-surface" />
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-zinc-200 bg-[#fafaf9] px-4 py-3 text-xs text-muted">
        Seluruh nomor rekening, NPWP, dan nomor BPJS dienkripsi AES-256-GCM. Setiap akses pembacaan dan perubahan tercatat di Audit Log (UU PDP).
      </div>

      <FormError message={error} />
      {info && (
        <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-sm text-emerald-800">
          {info}
        </p>
      )}

      {!editing && data ? (
        <div className="card p-6">
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3 border-b border-zinc-100 pb-4">
            <div>
              <h2 className="text-base font-medium text-ink">Rekening Bank, Pajak &amp; BPJS</h2>
              {data.updated_at && (
                <p className="font-mono text-xs text-muted">Terakhir diperbarui: {data.updated_at.slice(0, 10)}</p>
              )}
            </div>
            <div className="flex gap-2">
              <button
                type="button"
                className="btn-secondary min-h-9 px-3.5 text-xs"
                onClick={() => setReveal((v) => !v)}
              >
                {reveal ? "Sembunyikan angka" : "Tampilkan angka"}
              </button>
              {canUpdate && (
                <button type="button" className="btn-primary min-h-9 px-4 text-xs" onClick={startEdit}>
                  {data.has_bank ? "Ubah Data" : "Lengkapi Data"}
                </button>
              )}
            </div>
          </div>

          <dl className="grid gap-x-8 gap-y-5 text-sm sm:grid-cols-2 lg:grid-cols-3">
            <Item label="Nama Bank" value={data.bank_name ? `${data.bank_name}${data.bank_code ? ` (${data.bank_code})` : ""}` : "Belum diisi"} />
            <Item label="Nomor Rekening" value={maskValue(data.account_number, reveal)} mono />
            <Item label="Nama Pemilik Rekening" value={data.account_holder_name || "Belum diisi"} />
            <Item label="NPWP" value={maskValue(data.npwp, reveal)} mono />
            <Item label="Status PTKP" value={data.ptkp_status || "TK/0"} mono />
            <Item label="Metode PPh 21" value={data.tax_method || "GROSS"} mono />
            <Item label="No. BPJS Kesehatan" value={maskValue(data.bpjs_kesehatan_no, reveal)} mono />
            <Item label="No. BPJS Ketenagakerjaan" value={maskValue(data.bpjs_ketenagakerjaan_no, reveal)} mono />
          </dl>
        </div>
      ) : (
        <form onSubmit={save} className="card space-y-4 p-6">
          <h2 className="border-b border-zinc-100 pb-3 text-base font-medium text-ink">
            Perbarui Rekening Bank, Pajak &amp; BPJS
          </h2>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="bt-bank">Nama bank *</label>
              <input id="bt-bank" className="input" required placeholder="Bank Mandiri / BCA" value={form.bank_name} onChange={(e) => setForm({ ...form, bank_name: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="bt-bcode">Kode bank (opsional)</label>
              <input id="bt-bcode" className="input font-mono" placeholder="008 / 014" value={form.bank_code} onChange={(e) => setForm({ ...form, bank_code: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="bt-acc">Nomor rekening *</label>
              <input id="bt-acc" className="input font-mono" required placeholder="4–30 digit angka" value={form.account_number} onChange={(e) => setForm({ ...form, account_number: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="bt-holder">Nama pemilik rekening *</label>
              <input id="bt-holder" className="input" required value={form.account_holder_name} onChange={(e) => setForm({ ...form, account_holder_name: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="bt-npwp">NPWP (15/16 digit, opsional)</label>
              <input id="bt-npwp" className="input font-mono" value={form.npwp} onChange={(e) => setForm({ ...form, npwp: e.target.value })} />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="label" htmlFor="bt-ptkp">Status PTKP</label>
                <select id="bt-ptkp" className="input font-mono" value={form.ptkp_status} onChange={(e) => setForm({ ...form, ptkp_status: e.target.value })}>
                  {PTKP_OPTIONS.map((p) => (
                    <option key={p} value={p}>{p}</option>
                  ))}
                </select>
              </div>
              <div>
                <label className="label" htmlFor="bt-method">Metode PPh 21</label>
                <select id="bt-method" className="input font-mono" value={form.tax_method} onChange={(e) => setForm({ ...form, tax_method: e.target.value })}>
                  <option value="GROSS">GROSS</option>
                  <option value="GROSS_UP">GROSS_UP</option>
                  <option value="NET">NET</option>
                </select>
              </div>
            </div>
            <div>
              <label className="label" htmlFor="bt-kes">No. BPJS Kesehatan</label>
              <input id="bt-kes" className="input font-mono" value={form.bpjs_kesehatan_no} onChange={(e) => setForm({ ...form, bpjs_kesehatan_no: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="bt-ket">No. BPJS Ketenagakerjaan</label>
              <input id="bt-ket" className="input font-mono" value={form.bpjs_ketenagakerjaan_no} onChange={(e) => setForm({ ...form, bpjs_ketenagakerjaan_no: e.target.value })} />
            </div>
          </div>

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn-secondary" onClick={() => setEditing(false)}>
              Batal
            </button>
            <button className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan Data"}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}

function Item({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <dt className="font-mono text-xs text-muted">{label}</dt>
      <dd className={`mt-1 text-ink ${mono ? "font-mono text-[13px]" : ""}`}>{value}</dd>
    </div>
  );
}
