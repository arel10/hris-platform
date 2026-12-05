"use client";

import { useEffect, useRef, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { FormError } from "./auth-shell";
import { Modal } from "./modal";
import { ManagerSelect } from "./manager-select";
import {
  IconBriefcase,
  IconInfo,
  IconUser,
  IconUserPlus,
} from "./icons";
import type { Department, EmployeeDetail, OfficeLocation, Position, RoleOption } from "@/lib/types";

interface Props {
  open: boolean;
  canAssignRole: boolean;
  onClose: () => void;
  onCreated: (id: string, activationSent: boolean) => void;
}

const EMPTY_FORM = {
  email: "",
  full_name: "",
  employee_code: "",
  national_id: "",
  personal_email: "",
  phone_number: "",
  birth_date: "",
  gender: "",
  marital_status: "",
  address: "",
  emergency_contact_name: "",
  emergency_contact_phone: "",
  join_date: "",
  employment_status: "ACTIVE",
  employment_type: "PERMANENT",
  effective_end_date: "",
  department_id: "",
  position_id: "",
  office_location_id: "",
  manager_id: "",
  role_id: "",
};

export function EmployeeCreateModal({ open, canAssignRole, onClose, onCreated }: Props) {
  const [form, setForm] = useState(EMPTY_FORM);
  const [depts, setDepts] = useState<Department[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [offices, setOffices] = useState<OfficeLocation[]>([]);
  const [roles, setRoles] = useState<RoleOption[]>([]);
  const [managerLabel, setManagerLabel] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const loaded = useRef(false);

  useEffect(() => {
    if (!open) return;
    setForm({ ...EMPTY_FORM, join_date: localDateISO() });
    setManagerLabel("");
    setError(null);
    if (loaded.current) return;

    const ctrl = new AbortController();
    const reqs: Promise<unknown>[] = [
      api<Department[]>("/org/departments?active=true&per_page=100", { signal: ctrl.signal }).then((r) => setDepts(r.data)),
      api<Position[]>("/org/positions?active=true&per_page=100", { signal: ctrl.signal }).then((r) => setPositions(r.data)),
      api<OfficeLocation[]>("/org/office-locations?active=true&per_page=100", { signal: ctrl.signal }).then((r) => setOffices(r.data)),
    ];
    if (canAssignRole) {
      reqs.push(api<RoleOption[]>("/system/roles", { signal: ctrl.signal }).then((r) => setRoles(r.data)));
    }
    Promise.all(reqs)
      .then(() => {
        if (!ctrl.signal.aborted) loaded.current = true;
      })
      .catch((err) => {
        if (err instanceof DOMException && err.name === "AbortError") return;
        setError(err instanceof ApiError ? err.message : "Gagal memuat data master organisasi.");
      });
    return () => ctrl.abort();
  }, [open, canAssignRole]);

  const set =
    (key: keyof typeof form) =>
    (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) =>
      setForm((f) => ({ ...f, [key]: e.target.value }));

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const payload: Record<string, unknown> = {
        ...form,
        manager_id: form.manager_id || null,
        role_id: canAssignRole && form.role_id ? form.role_id : null,
      };
      const { data } = await api<{ employee: EmployeeDetail; activation_email_sent: boolean }>("/employees", {
        method: "POST",
        body: payload,
      });
      onCreated(data.employee.id, data.activation_email_sent);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.details.length > 0
            ? err.details.map((d) => `${d.field}: ${d.issue}`).join(" · ")
            : err.message
          : "Gagal menambahkan karyawan.",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal
      open={open}
      size="xl"
      icon={<IconUserPlus size={18} />}
      eyebrow="Karyawan baru"
      title="Tambah karyawan"
      description="Akun login dibuat otomatis dan tautan aktivasi 48 jam dikirim ke email kantor karyawan."
      onClose={() => !busy && onClose()}
      footer={
        <>
          <button type="button" className="btn-secondary" disabled={busy} onClick={onClose}>
            Batal
          </button>
          <button type="submit" form="employee-create-form" className="btn-primary" disabled={busy}>
            {busy ? "Menyimpan…" : "Simpan & kirim aktivasi"}
          </button>
        </>
      }
    >
      <form id="employee-create-form" onSubmit={submit} className="space-y-6">
        <section className="space-y-4">
          <div className="flex items-start gap-3 border-b border-line pb-3">
            <span className="icon-tile h-8 w-8 text-brand">
              <IconUser size={16} />
            </span>
            <div>
              <h3 className="text-sm font-semibold text-ink">Profil &amp; identitas</h3>
              <p className="text-xs text-muted">NIK KTP opsional dan disimpan terenkripsi AES-256-GCM.</p>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="ef-name">
                Nama lengkap <span className="text-red-500">*</span>
              </label>
              <input id="ef-name" className="input" required value={form.full_name} onChange={set("full_name")} autoFocus />
            </div>
            <div>
              <label className="label" htmlFor="ef-email">
                Email kantor (login) <span className="text-red-500">*</span>
              </label>
              <input id="ef-email" type="email" className="input" required value={form.email} onChange={set("email")} />
            </div>
            <div>
              <label className="label" htmlFor="ef-code">Kode karyawan</label>
              <input
                id="ef-code"
                className="input font-mono uppercase"
                placeholder="Kosong = otomatis"
                value={form.employee_code}
                onChange={(e) => setForm({ ...form, employee_code: e.target.value.toUpperCase() })}
              />
            </div>
            <div>
              <label className="label" htmlFor="ef-nik">NIK KTP (16 digit)</label>
              <input id="ef-nik" className="input font-mono" maxLength={16} placeholder="3171012345678901" value={form.national_id} onChange={set("national_id")} />
            </div>
            <div>
              <label className="label" htmlFor="ef-phone">Nomor telepon</label>
              <input id="ef-phone" className="input" placeholder="0812xxxxxxxx" value={form.phone_number} onChange={set("phone_number")} />
            </div>
            <div>
              <label className="label" htmlFor="ef-pemail">Email pribadi</label>
              <input id="ef-pemail" type="email" className="input" value={form.personal_email} onChange={set("personal_email")} />
            </div>
            <div>
              <label className="label" htmlFor="ef-birth">Tanggal lahir</label>
              <input id="ef-birth" type="date" className="input" value={form.birth_date} onChange={set("birth_date")} />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="label" htmlFor="ef-gender">Jenis kelamin</label>
                <select id="ef-gender" className="input" value={form.gender} onChange={set("gender")}>
                  <option value="">—</option>
                  <option value="MALE">Laki-laki</option>
                  <option value="FEMALE">Perempuan</option>
                </select>
              </div>
              <div>
                <label className="label" htmlFor="ef-marital">Pernikahan</label>
                <select id="ef-marital" className="input" value={form.marital_status} onChange={set("marital_status")}>
                  <option value="">—</option>
                  <option value="SINGLE">Belum menikah</option>
                  <option value="MARRIED">Menikah</option>
                  <option value="DIVORCED">Cerai hidup</option>
                  <option value="WIDOWED">Cerai mati</option>
                </select>
              </div>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="ef-addr">Alamat domisili</label>
              <textarea id="ef-addr" rows={2} className="input h-auto py-2.5" value={form.address} onChange={set("address")} />
            </div>
            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="ef-ecname">Kontak darurat (nama)</label>
                <input id="ef-ecname" className="input" value={form.emergency_contact_name} onChange={set("emergency_contact_name")} />
              </div>
              <div>
                <label className="label" htmlFor="ef-ecphone">Kontak darurat (telepon)</label>
                <input id="ef-ecphone" className="input" value={form.emergency_contact_phone} onChange={set("emergency_contact_phone")} />
              </div>
            </div>
          </div>
        </section>

        <section className="space-y-4">
          <div className="flex items-start gap-3 border-b border-line pb-3">
            <span className="icon-tile h-8 w-8 text-brand">
              <IconBriefcase size={16} />
            </span>
            <div>
              <h3 className="text-sm font-semibold text-ink">Penempatan &amp; kepegawaian awal</h3>
              <p className="text-xs text-muted">Dicatat sebagai entri pertama pada riwayat pekerjaan karyawan.</p>
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="ef-dept">
                Departemen <span className="text-red-500">*</span>
              </label>
              <select id="ef-dept" className="input" required value={form.department_id} onChange={set("department_id")}>
                <option value="">Pilih departemen…</option>
                {depts.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.code} · {d.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="ef-pos">
                Jabatan <span className="text-red-500">*</span>
              </label>
              <select id="ef-pos" className="input" required value={form.position_id} onChange={set("position_id")}>
                <option value="">Pilih jabatan…</option>
                {positions.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.code} · {p.title}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="ef-office">
                Lokasi kantor utama <span className="text-red-500">*</span>
              </label>
              <select id="ef-office" className="input" required value={form.office_location_id} onChange={set("office_location_id")}>
                <option value="">Pilih lokasi kantor…</option>
                {offices.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.code} · {o.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="ef-manager">Atasan langsung (opsional)</label>
              <ManagerSelect
                id="ef-manager"
                value={form.manager_id}
                initialLabel={managerLabel}
                onChange={(id, label) => {
                  setForm((f) => ({ ...f, manager_id: id }));
                  setManagerLabel(label);
                }}
              />
            </div>
            <div>
              <label className="label" htmlFor="ef-join">
                Tanggal bergabung <span className="text-red-500">*</span>
              </label>
              <input id="ef-join" type="date" className="input" required value={form.join_date} onChange={set("join_date")} />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="label" htmlFor="ef-type">Tipe kontrak</label>
                <select id="ef-type" className="input" value={form.employment_type} onChange={set("employment_type")}>
                  <option value="PERMANENT">Tetap</option>
                  <option value="PKWT">PKWT</option>
                </select>
              </div>
              <div>
                <label className="label" htmlFor="ef-status">Status awal</label>
                <select id="ef-status" className="input" value={form.employment_status} onChange={set("employment_status")}>
                  <option value="ACTIVE">Aktif</option>
                  <option value="PROBATION">Masa Percobaan</option>
                </select>
              </div>
            </div>
            {form.employment_type === "PKWT" && (
              <div>
                <label className="label" htmlFor="ef-end">
                  Tanggal berakhir kontrak <span className="text-red-500">*</span>
                </label>
                <input id="ef-end" type="date" className="input" required value={form.effective_end_date} onChange={set("effective_end_date")} />
              </div>
            )}
            {canAssignRole && (
              <div>
                <label className="label" htmlFor="ef-role">Role akun (khusus Super Admin)</label>
                <select id="ef-role" className="input" value={form.role_id} onChange={set("role_id")}>
                  <option value="">Default (EMPLOYEE)</option>
                  {roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.code})
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>
        </section>

        <div className="flex items-start gap-2.5 rounded-xl border border-emerald-200 bg-emerald-50 px-3.5 py-3 text-xs leading-relaxed text-emerald-900">
          <IconInfo size={15} className="mt-0.5 shrink-0 text-accent" />
          <span>Pastikan email kantor aktif — tautan aktivasi hanya berlaku 48 jam dan dapat dikirim ulang dari halaman detail karyawan.</span>
        </div>

        <FormError message={error} />
      </form>
    </Modal>
  );
}
