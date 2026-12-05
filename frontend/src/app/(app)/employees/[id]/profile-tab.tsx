"use client";

import { useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import type { EmployeeDetail } from "@/lib/types";

interface Props {
  employee: EmployeeDetail;
  updateScope: Scope;
  isSelf: boolean;
  onUpdated: (d: EmployeeDetail) => void;
}

const GENDER_LABEL: Record<string, string> = { MALE: "Laki-laki", FEMALE: "Perempuan" };
const MARITAL_LABEL: Record<string, string> = {
  SINGLE: "Belum menikah",
  MARRIED: "Menikah",
  DIVORCED: "Cerai hidup",
  WIDOWED: "Cerai mati",
};

export function ProfileTab({ employee, updateScope, isSelf, onUpdated }: Props) {
  const canEditAll = updateScope === "ALL";
  const canEditSelf = updateScope === "SELF" && isSelf;
  const canEdit = canEditAll || canEditSelf;

  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [form, setForm] = useState({
    full_name: employee.full_name,
    national_id: "",
    personal_email: employee.personal_email ?? "",
    phone_number: employee.phone_number,
    birth_date: employee.birth_date ?? "",
    gender: employee.gender ?? "",
    marital_status: employee.marital_status ?? "",
    address: employee.address,
    emergency_contact_name: employee.emergency_contact_name,
    emergency_contact_phone: employee.emergency_contact_phone,
  });

  function startEdit() {
    setForm({
      full_name: employee.full_name,
      national_id: "",
      personal_email: employee.personal_email ?? "",
      phone_number: employee.phone_number,
      birth_date: employee.birth_date ?? "",
      gender: employee.gender ?? "",
      marital_status: employee.marital_status ?? "",
      address: employee.address,
      emergency_contact_name: employee.emergency_contact_name,
      emergency_contact_phone: employee.emergency_contact_phone,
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
      const body: Record<string, string> = {
        personal_email: form.personal_email,
        phone_number: form.phone_number,
        address: form.address,
        emergency_contact_name: form.emergency_contact_name,
        emergency_contact_phone: form.emergency_contact_phone,
      };
      if (canEditAll) {
        body.full_name = form.full_name;
        body.birth_date = form.birth_date;
        body.gender = form.gender;
        body.marital_status = form.marital_status;
        if (form.national_id.trim() !== "") {
          body.national_id = form.national_id.trim();
        }
      }
      const { data } = await api<EmployeeDetail>(`/employees/${employee.id}`, {
        method: "PATCH",
        body,
      });
      onUpdated(data);
      setEditing(false);
      setInfo("Profil karyawan berhasil diperbarui.");
    } catch (err) {
      setError(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal memperbarui profil.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      {employee.limited && (
        <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
          Mode akses terbatas (<strong>LIMITED</strong>): alamat, kontak pribadi, tanggal lahir, dan kontak darurat disembunyikan sesuai kebijakan privasi UU PDP.
        </div>
      )}
      {info && (
        <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-sm text-emerald-800">
          {info}
        </p>
      )}

      {!editing ? (
        <div className="card p-6">
          <div className="mb-5 flex items-center justify-between border-b border-zinc-100 pb-4">
            <div>
              <h2 className="text-base font-medium text-ink">Profil Umum &amp; Kontak</h2>
              <p className="text-xs text-muted">
                {canEditSelf && !canEditAll
                  ? "Anda dapat memperbarui kontak, alamat, dan kontak darurat sendiri."
                  : "Informasi identitas dan kontak karyawan."}
              </p>
            </div>
            {canEdit && (
              <button type="button" className="btn-secondary min-h-9 px-4 text-xs" onClick={startEdit}>
                Ubah Profil
              </button>
            )}
          </div>

          <dl className="grid gap-x-8 gap-y-5 text-sm sm:grid-cols-2 lg:grid-cols-3">
            <InfoItem label="Kode Karyawan" value={employee.employee_code} mono />
            <InfoItem label="Email Kantor" value={employee.email} />
            <InfoItem label="NIK KTP" value={employee.national_id_masked ?? "Belum diisi"} mono />
            <InfoItem label="Tanggal Bergabung" value={employee.join_date} mono />
            {employee.resign_date && <InfoItem label="Tanggal Berakhir" value={employee.resign_date} mono />}
            {!employee.limited && (
              <>
                <InfoItem label="Nomor Telepon" value={employee.phone_number || "—"} />
                <InfoItem label="Email Pribadi" value={employee.personal_email || "—"} />
                <InfoItem label="Tanggal Lahir" value={employee.birth_date || "—"} mono />
                <InfoItem label="Jenis Kelamin" value={employee.gender ? (GENDER_LABEL[employee.gender] ?? employee.gender) : "—"} />
                <InfoItem label="Status Pernikahan" value={employee.marital_status ? (MARITAL_LABEL[employee.marital_status] ?? employee.marital_status) : "—"} />
                <InfoItem label="Kontak Darurat" value={employee.emergency_contact_name ? `${employee.emergency_contact_name} (${employee.emergency_contact_phone || "-"})` : "—"} />
                <div className="sm:col-span-2 lg:col-span-3">
                  <dt className="font-mono text-xs text-muted">Alamat Domisili</dt>
                  <dd className="mt-1 text-ink">{employee.address || "—"}</dd>
                </div>
              </>
            )}
          </dl>
        </div>
      ) : (
        <form onSubmit={save} className="card space-y-4 p-6">
          <div className="border-b border-zinc-100 pb-3">
            <h2 className="text-base font-medium text-ink">Perbarui Profil</h2>
            {canEditSelf && !canEditAll && (
              <p className="text-xs text-muted">Hanya kolom kontak dan alamat yang dapat diubah secara mandiri.</p>
            )}
          </div>

          {canEditAll && (
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="p-name">Nama lengkap *</label>
                <input id="p-name" className="input" required value={form.full_name} onChange={(e) => setForm({ ...form, full_name: e.target.value })} />
              </div>
              <div>
                <label className="label" htmlFor="p-nik">NIK KTP baru (kosongkan bila tidak diubah)</label>
                <input
                  id="p-nik"
                  className="input font-mono"
                  maxLength={16}
                  placeholder={employee.national_id_masked ?? "16 digit angka"}
                  value={form.national_id}
                  onChange={(e) => setForm({ ...form, national_id: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="p-birth">Tanggal lahir</label>
                <input id="p-birth" type="date" className="input" value={form.birth_date} onChange={(e) => setForm({ ...form, birth_date: e.target.value })} />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="label" htmlFor="p-gender">Jenis kelamin</label>
                  <select id="p-gender" className="input" value={form.gender} onChange={(e) => setForm({ ...form, gender: e.target.value })}>
                    <option value="">—</option>
                    <option value="MALE">Laki-laki</option>
                    <option value="FEMALE">Perempuan</option>
                  </select>
                </div>
                <div>
                  <label className="label" htmlFor="p-marital">Pernikahan</label>
                  <select id="p-marital" className="input" value={form.marital_status} onChange={(e) => setForm({ ...form, marital_status: e.target.value })}>
                    <option value="">—</option>
                    <option value="SINGLE">Belum menikah</option>
                    <option value="MARRIED">Menikah</option>
                    <option value="DIVORCED">Cerai hidup</option>
                    <option value="WIDOWED">Cerai mati</option>
                  </select>
                </div>
              </div>
            </div>
          )}

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="p-phone">Nomor telepon</label>
              <input id="p-phone" className="input" value={form.phone_number} onChange={(e) => setForm({ ...form, phone_number: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="p-pemail">Email pribadi</label>
              <input id="p-pemail" type="email" className="input" value={form.personal_email} onChange={(e) => setForm({ ...form, personal_email: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="p-ecname">Kontak darurat (nama)</label>
              <input id="p-ecname" className="input" value={form.emergency_contact_name} onChange={(e) => setForm({ ...form, emergency_contact_name: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="p-ecphone">Kontak darurat (telepon)</label>
              <input id="p-ecphone" className="input" value={form.emergency_contact_phone} onChange={(e) => setForm({ ...form, emergency_contact_phone: e.target.value })} />
            </div>
          </div>

          <div>
            <label className="label" htmlFor="p-addr">Alamat domisili</label>
            <textarea
              id="p-addr"
              rows={2}
              className="input h-auto py-2.5"
              value={form.address}
              onChange={(e) => setForm({ ...form, address: e.target.value })}
            />
          </div>

          <FormError message={error} />

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn-secondary" onClick={() => setEditing(false)}>
              Batal
            </button>
            <button className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan Perubahan"}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}

function InfoItem({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <div>
      <dt className="font-mono text-xs text-muted">{label}</dt>
      <dd className={`mt-1 text-ink ${mono ? "font-mono text-[13px]" : ""}`}>{value}</dd>
    </div>
  );
}
