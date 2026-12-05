"use client";

import { useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { Alert, InfoField, SectionHeading } from "@/components/ui";
import {
  IconCalendar,
  IconMail,
  IconMapPin,
  IconPencil,
  IconPhone,
  IconShield,
  IconUser,
} from "@/components/icons";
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

type FormState = {
  full_name: string;
  national_id: string;
  personal_email: string;
  phone_number: string;
  birth_date: string;
  gender: string;
  marital_status: string;
  address: string;
  emergency_contact_name: string;
  emergency_contact_phone: string;
};

function toForm(employee: EmployeeDetail): FormState {
  return {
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
  };
}

export function ProfileTab({ employee, updateScope, isSelf, onUpdated }: Props) {
  const canEditAll = updateScope === "ALL";
  const canEditSelf = updateScope === "SELF" && isSelf;
  const canEdit = canEditAll || canEditSelf;

  const [editing, setEditing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [form, setForm] = useState<FormState>(() => toForm(employee));

  function startEdit() {
    setForm(toForm(employee));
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
        <Alert tone="warning" title="Mode akses terbatas (LIMITED)">
          Alamat, kontak pribadi, tanggal lahir, dan kontak darurat disembunyikan sesuai kebijakan privasi UU PDP.
        </Alert>
      )}
      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}

      <div className="flex flex-wrap items-center justify-between gap-3">
        <SectionHeading
          title="Profil &amp; kontak"
          description={
            canEditSelf && !canEditAll
              ? "Anda dapat memperbarui kontak, alamat, dan kontak darurat sendiri."
              : "Informasi identitas, kontak, dan data pribadi karyawan."
          }
        />
        {canEdit && (
          <button type="button" className="btn-secondary btn-sm" onClick={startEdit}>
            <IconPencil size={15} />
            Ubah profil
          </button>
        )}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <section className="card p-5 sm:p-6">
          <h3 className="flex items-center gap-2 text-[15px] font-semibold text-ink">
            <span className="icon-tile h-8 w-8">
              <IconUser size={16} />
            </span>
            Identitas kepegawaian
          </h3>
          <dl className="mt-4 grid gap-x-6 gap-y-5 sm:grid-cols-2">
            <InfoField label="Kode karyawan" value={employee.employee_code} mono icon={<IconShield size={13} />} />
            <InfoField label="Email kantor" value={employee.email} icon={<IconMail size={13} />} />
            <InfoField label="NIK KTP" value={employee.national_id_masked ?? "Belum diisi"} mono />
            <InfoField label="Tanggal bergabung" value={employee.join_date} mono icon={<IconCalendar size={13} />} />
            {employee.resign_date && (
              <InfoField label="Tanggal berakhir" value={employee.resign_date} mono icon={<IconCalendar size={13} />} />
            )}
          </dl>
        </section>

        <section className="card p-5 sm:p-6">
          <h3 className="flex items-center gap-2 text-[15px] font-semibold text-ink">
            <span className="icon-tile h-8 w-8">
              <IconMail size={16} />
            </span>
            Kontak &amp; data pribadi
          </h3>
          {employee.limited ? (
            <p className="mt-4 rounded-lg border border-line bg-subtle px-4 py-6 text-center text-[13px] text-muted">
              Data kontak pribadi disembunyikan karena akses terbatas.
            </p>
          ) : (
            <dl className="mt-4 grid gap-x-6 gap-y-5 sm:grid-cols-2">
              <InfoField label="Nomor telepon" value={employee.phone_number || "—"} icon={<IconPhone size={13} />} />
              <InfoField label="Email pribadi" value={employee.personal_email || "—"} icon={<IconMail size={13} />} />
              <InfoField label="Tanggal lahir" value={employee.birth_date || "—"} mono icon={<IconCalendar size={13} />} />
              <InfoField
                label="Jenis kelamin"
                value={employee.gender ? (GENDER_LABEL[employee.gender] ?? employee.gender) : "—"}
              />
              <InfoField
                label="Status pernikahan"
                value={employee.marital_status ? (MARITAL_LABEL[employee.marital_status] ?? employee.marital_status) : "—"}
              />
              <InfoField
                label="Kontak darurat"
                value={
                  employee.emergency_contact_name
                    ? `${employee.emergency_contact_name} (${employee.emergency_contact_phone || "-"})`
                    : "—"
                }
                icon={<IconPhone size={13} />}
              />
              <InfoField
                label="Alamat domisili"
                value={employee.address || "—"}
                icon={<IconMapPin size={13} />}
                className="sm:col-span-2"
              />
            </dl>
          )}
        </section>
      </div>

      <Modal
        open={editing}
        size="lg"
        title="Perbarui profil karyawan"
        description={
          canEditSelf && !canEditAll
            ? "Hanya kolom kontak, alamat, dan kontak darurat yang dapat Anda ubah secara mandiri."
            : "Ubah identitas dan kontak karyawan. Perubahan tercatat di Audit Log."
        }
        icon={<IconPencil size={17} />}
        onClose={() => {
          if (busy) return;
          setEditing(false);
          setForm((f) => ({ ...f, national_id: "" }));
        }}
        footer={
          <>
            <button
              type="button"
              className="btn-secondary"
              disabled={busy}
              onClick={() => {
                setEditing(false);
                setForm((f) => ({ ...f, national_id: "" }));
              }}
            >
              Batal
            </button>
            <button type="submit" form="profile-edit-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan perubahan"}
            </button>
          </>
        }
      >
        <form id="profile-edit-form" onSubmit={save} className="space-y-6">
          {canEditAll && (
            <fieldset className="space-y-4">
              <legend className="mb-1 text-xs font-semibold uppercase tracking-wide text-muted">Identitas</legend>
              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <label className="label" htmlFor="p-name">Nama lengkap *</label>
                  <input
                    id="p-name"
                    className="input"
                    required
                    value={form.full_name}
                    onChange={(e) => setForm({ ...form, full_name: e.target.value })}
                  />
                </div>
                <div>
                  <label className="label" htmlFor="p-nik">NIK KTP baru</label>
                  <input
                    id="p-nik"
                    className="input font-mono"
                    maxLength={16}
                    placeholder={employee.national_id_masked ?? "16 digit angka"}
                    value={form.national_id}
                    onChange={(e) => setForm({ ...form, national_id: e.target.value })}
                  />
                  <p className="field-hint">Kosongkan bila tidak ingin mengubah NIK.</p>
                </div>
                <div>
                  <label className="label" htmlFor="p-birth">Tanggal lahir</label>
                  <input
                    id="p-birth"
                    type="date"
                    className="input"
                    value={form.birth_date}
                    onChange={(e) => setForm({ ...form, birth_date: e.target.value })}
                  />
                </div>
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="label" htmlFor="p-gender">Jenis kelamin</label>
                    <select
                      id="p-gender"
                      className="input"
                      value={form.gender}
                      onChange={(e) => setForm({ ...form, gender: e.target.value })}
                    >
                      <option value="">—</option>
                      <option value="MALE">Laki-laki</option>
                      <option value="FEMALE">Perempuan</option>
                    </select>
                  </div>
                  <div>
                    <label className="label" htmlFor="p-marital">Pernikahan</label>
                    <select
                      id="p-marital"
                      className="input"
                      value={form.marital_status}
                      onChange={(e) => setForm({ ...form, marital_status: e.target.value })}
                    >
                      <option value="">—</option>
                      <option value="SINGLE">Belum menikah</option>
                      <option value="MARRIED">Menikah</option>
                      <option value="DIVORCED">Cerai hidup</option>
                      <option value="WIDOWED">Cerai mati</option>
                    </select>
                  </div>
                </div>
              </div>
            </fieldset>
          )}

          <fieldset className="space-y-4">
            <legend className="mb-1 text-xs font-semibold uppercase tracking-wide text-muted">Kontak &amp; alamat</legend>
            <div className="grid gap-4 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="p-phone">Nomor telepon</label>
                <input
                  id="p-phone"
                  className="input"
                  value={form.phone_number}
                  onChange={(e) => setForm({ ...form, phone_number: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="p-pemail">Email pribadi</label>
                <input
                  id="p-pemail"
                  type="email"
                  className="input"
                  value={form.personal_email}
                  onChange={(e) => setForm({ ...form, personal_email: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="p-ecname">Kontak darurat (nama)</label>
                <input
                  id="p-ecname"
                  className="input"
                  value={form.emergency_contact_name}
                  onChange={(e) => setForm({ ...form, emergency_contact_name: e.target.value })}
                />
              </div>
              <div>
                <label className="label" htmlFor="p-ecphone">Kontak darurat (telepon)</label>
                <input
                  id="p-ecphone"
                  className="input"
                  value={form.emergency_contact_phone}
                  onChange={(e) => setForm({ ...form, emergency_contact_phone: e.target.value })}
                />
              </div>
            </div>
            <div>
              <label className="label" htmlFor="p-addr">Alamat domisili</label>
              <textarea
                id="p-addr"
                rows={3}
                className="input h-auto py-2.5"
                value={form.address}
                onChange={(e) => setForm({ ...form, address: e.target.value })}
              />
            </div>
          </fieldset>

          <FormError message={error} />
        </form>
      </Modal>
    </div>
  );
}
