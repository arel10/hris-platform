"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { ManagerSelect } from "@/components/manager-select";
import type {
  Department,
  EmployeeDetail,
  OfficeLocation,
  Position,
  RoleOption,
} from "@/lib/types";

export function NewEmployeeClient({ canAssignRole }: { canAssignRole: boolean }) {
  const router = useRouter();
  const [depts, setDepts] = useState<Department[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [offices, setOffices] = useState<OfficeLocation[]>([]);
  const [roles, setRoles] = useState<RoleOption[]>([]);
  const [managerLabel, setManagerLabel] = useState("");

  const [form, setForm] = useState({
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
    join_date: new Date().toISOString().slice(0, 10),
    employment_status: "ACTIVE",
    employment_type: "PERMANENT",
    effective_end_date: "",
    department_id: "",
    position_id: "",
    office_location_id: "",
    manager_id: "",
    role_id: "",
  });

  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const reqs: Promise<unknown>[] = [
      api<Department[]>("/org/departments?active=true&per_page=100").then((r) => setDepts(r.data)),
      api<Position[]>("/org/positions?active=true&per_page=100").then((r) => setPositions(r.data)),
      api<OfficeLocation[]>("/org/office-locations?active=true&per_page=100").then((r) => setOffices(r.data)),
    ];
    if (canAssignRole) {
      reqs.push(api<RoleOption[]>("/system/roles").then((r) => setRoles(r.data)));
    }
    Promise.all(reqs).catch(() => {});
  }, [canAssignRole]);

  const set =
    (k: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>) =>
      setForm((f) => ({ ...f, [k]: e.target.value }));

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
      const flag = data.activation_email_sent ? "sent" : "failed";
      router.push(`/employees/${data.employee.id}?created=${flag}`);
    } catch (err) {
      setError(
        err instanceof ApiError
          ? err.details.length > 0
            ? err.details.map((d) => `${d.field}: ${d.issue}`).join(" · ")
            : err.message
          : "Gagal menambahkan karyawan.",
      );
      setBusy(false);
    }
  }

  return (
    <div className="enter-up max-w-4xl space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
        <div>
          <p className="font-mono text-[13px] text-muted">
            <Link href="/employees" className="hover:text-ink hover:underline">
              Karyawan
            </Link>{" "}
            / Tambah Baru
          </p>
          <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
            Tambah Karyawan Baru
          </h1>
          <p className="mt-1.5 text-[15px] text-muted">
            Akun login dibuat otomatis dan tautan aktivasi 48 jam dikirim ke email kantor karyawan.
          </p>
        </div>
        <Link href="/employees" className="btn-secondary">
          ← Kembali
        </Link>
      </div>

      <form onSubmit={submit} className="space-y-6">
        {/* Section 1: Profil Umum */}
        <section className="card space-y-4 p-6">
          <div className="border-b border-zinc-100 pb-3">
            <h2 className="text-base font-medium text-ink">1. Profil Umum &amp; Identitas</h2>
            <p className="text-xs text-muted">NIK KTP (opsional) disimpan terenkripsi dengan AES-256-GCM.</p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="full_name">Nama lengkap *</label>
              <input id="full_name" className="input" required value={form.full_name} onChange={set("full_name")} />
            </div>
            <div>
              <label className="label" htmlFor="email">Email kantor (login) *</label>
              <input id="email" type="email" className="input" required value={form.email} onChange={set("email")} />
            </div>
            <div>
              <label className="label" htmlFor="employee_code">Kode karyawan (kosong = otomatis)</label>
              <input
                id="employee_code"
                className="input font-mono uppercase"
                placeholder="EMP00001"
                value={form.employee_code}
                onChange={(e) => setForm({ ...form, employee_code: e.target.value.toUpperCase() })}
              />
            </div>
            <div>
              <label className="label" htmlFor="national_id">NIK KTP (16 digit)</label>
              <input
                id="national_id"
                className="input font-mono"
                maxLength={16}
                placeholder="3171012345678901"
                value={form.national_id}
                onChange={set("national_id")}
              />
            </div>
            <div>
              <label className="label" htmlFor="phone_number">Nomor telepon</label>
              <input id="phone_number" className="input" placeholder="0812xxxxxxxx" value={form.phone_number} onChange={set("phone_number")} />
            </div>
            <div>
              <label className="label" htmlFor="personal_email">Email pribadi</label>
              <input id="personal_email" type="email" className="input" value={form.personal_email} onChange={set("personal_email")} />
            </div>
            <div>
              <label className="label" htmlFor="birth_date">Tanggal lahir</label>
              <input id="birth_date" type="date" className="input" value={form.birth_date} onChange={set("birth_date")} />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="label" htmlFor="gender">Jenis kelamin</label>
                <select id="gender" className="input" value={form.gender} onChange={set("gender")}>
                  <option value="">—</option>
                  <option value="MALE">Laki-laki</option>
                  <option value="FEMALE">Perempuan</option>
                </select>
              </div>
              <div>
                <label className="label" htmlFor="marital_status">Pernikahan</label>
                <select id="marital_status" className="input" value={form.marital_status} onChange={set("marital_status")}>
                  <option value="">—</option>
                  <option value="SINGLE">Belum menikah</option>
                  <option value="MARRIED">Menikah</option>
                  <option value="DIVORCED">Cerai hidup</option>
                  <option value="WIDOWED">Cerai mati</option>
                </select>
              </div>
            </div>
          </div>
          <div>
            <label className="label" htmlFor="address">Alamat domisili</label>
            <textarea
              id="address"
              rows={2}
              className="input h-auto py-2.5"
              value={form.address}
              onChange={set("address")}
            />
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="ec_name">Kontak darurat (nama)</label>
              <input id="ec_name" className="input" value={form.emergency_contact_name} onChange={set("emergency_contact_name")} />
            </div>
            <div>
              <label className="label" htmlFor="ec_phone">Kontak darurat (telepon)</label>
              <input id="ec_phone" className="input" value={form.emergency_contact_phone} onChange={set("emergency_contact_phone")} />
            </div>
          </div>
        </section>

        {/* Section 2: Penempatan & Pekerjaan */}
        <section className="card space-y-4 p-6">
          <div className="border-b border-zinc-100 pb-3">
            <h2 className="text-base font-medium text-ink">2. Penempatan &amp; Kepegawaian Awal</h2>
            <p className="text-xs text-muted">Dicatat sebagai entri pertama pada riwayat pekerjaan karyawan.</p>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="department_id">Departemen *</label>
              <select id="department_id" className="input" required value={form.department_id} onChange={set("department_id")}>
                <option value="">Pilih departemen…</option>
                {depts.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.code} · {d.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="position_id">Jabatan *</label>
              <select id="position_id" className="input" required value={form.position_id} onChange={set("position_id")}>
                <option value="">Pilih jabatan…</option>
                {positions.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.code} · {p.title}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="office_location_id">Lokasi kantor utama *</label>
              <select id="office_location_id" className="input" required value={form.office_location_id} onChange={set("office_location_id")}>
                <option value="">Pilih lokasi kantor…</option>
                {offices.map((o) => (
                  <option key={o.id} value={o.id}>
                    {o.code} · {o.name}
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="manager_id">Atasan langsung (opsional)</label>
              <ManagerSelect
                id="manager_id"
                value={form.manager_id}
                initialLabel={managerLabel}
                onChange={(id, label) => {
                  setForm((f) => ({ ...f, manager_id: id }));
                  setManagerLabel(label);
                }}
              />
            </div>
            <div>
              <label className="label" htmlFor="join_date">Tanggal bergabung *</label>
              <input id="join_date" type="date" className="input" required value={form.join_date} onChange={set("join_date")} />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="label" htmlFor="employment_type">Tipe *</label>
                <select id="employment_type" className="input" value={form.employment_type} onChange={set("employment_type")}>
                  <option value="PERMANENT">Tetap (Permanent)</option>
                  <option value="PKWT">PKWT (Kontrak)</option>
                </select>
              </div>
              <div>
                <label className="label" htmlFor="employment_status">Status awal *</label>
                <select id="employment_status" className="input" value={form.employment_status} onChange={set("employment_status")}>
                  <option value="ACTIVE">Aktif</option>
                  <option value="PROBATION">Probation</option>
                </select>
              </div>
            </div>
            {form.employment_type === "PKWT" && (
              <div>
                <label className="label" htmlFor="effective_end_date">Tanggal berakhir kontrak (PKWT) *</label>
                <input
                  id="effective_end_date"
                  type="date"
                  className="input"
                  required
                  value={form.effective_end_date}
                  onChange={set("effective_end_date")}
                />
              </div>
            )}
          </div>

          {canAssignRole && (
            <div className="border-t border-zinc-100 pt-4">
              <div className="max-w-sm">
                <label className="label" htmlFor="role_id">Role akun (khusus Super Admin)</label>
                <select id="role_id" className="input" value={form.role_id} onChange={set("role_id")}>
                  <option value="">Default (EMPLOYEE)</option>
                  {roles.map((r) => (
                    <option key={r.id} value={r.id}>
                      {r.name} ({r.code})
                    </option>
                  ))}
                </select>
              </div>
            </div>
          )}
        </section>

        <FormError message={error} />

        <div className="flex items-center justify-end gap-3">
          <Link href="/employees" className="btn-secondary">
            Batal
          </Link>
          <button className="btn-primary" disabled={busy}>
            {busy ? "Menyimpan & mengirim aktivasi…" : "Simpan Karyawan"}
          </button>
        </div>
      </form>
    </div>
  );
}
