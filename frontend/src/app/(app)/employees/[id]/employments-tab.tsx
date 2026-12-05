"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { ManagerSelect } from "@/components/manager-select";
import {
  CHANGE_REASON_LABEL,
  type Department,
  type Employment,
  type OfficeLocation,
  type Position,
} from "@/lib/types";

interface Props {
  employeeId: string;
  canManage: boolean;
  onChanged: () => void;
}

export function EmploymentsTab({ employeeId, canManage, onChanged }: Props) {
  const [items, setItems] = useState<Employment[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [modalErr, setModalErr] = useState<string | null>(null);

  const [depts, setDepts] = useState<Department[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [offices, setOffices] = useState<OfficeLocation[]>([]);
  const [managerLabel, setManagerLabel] = useState("");

  const [form, setForm] = useState({
    department_id: "",
    position_id: "",
    office_location_id: "",
    manager_id: "",
    employment_type: "PERMANENT",
    effective_start_date: new Date().toISOString().slice(0, 10),
    effective_end_date: "",
    change_reason: "PROMOTION",
  });

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { data } = await api<Employment[]>(`/employees/${employeeId}/employments`);
      setItems(data);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat riwayat pekerjaan.");
    } finally {
      setLoading(false);
    }
  }, [employeeId]);

  useEffect(() => {
    load();
  }, [load]);

  function openModal() {
    const cur = items.find((x) => x.is_current) ?? items[0];
    setForm({
      department_id: cur?.department_id ?? "",
      position_id: cur?.position_id ?? "",
      office_location_id: cur?.office_location_id ?? "",
      manager_id: cur?.manager_id ?? "",
      employment_type: cur?.employment_type ?? "PERMANENT",
      effective_start_date: new Date().toISOString().slice(0, 10),
      effective_end_date: "",
      change_reason: "PROMOTION",
    });
    setManagerLabel(cur?.manager_name ?? "");
    setModalErr(null);
    setOpen(true);
    if (depts.length === 0) {
      Promise.all([
        api<Department[]>("/org/departments?active=true&per_page=100").then((r) => setDepts(r.data)),
        api<Position[]>("/org/positions?active=true&per_page=100").then((r) => setPositions(r.data)),
        api<OfficeLocation[]>("/org/office-locations?active=true&per_page=100").then((r) => setOffices(r.data)),
      ]).catch(() => {});
    }
  }

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setModalErr(null);
    try {
      const { data } = await api<Employment[]>(`/employees/${employeeId}/employments`, {
        method: "POST",
        body: { ...form, manager_id: form.manager_id || null },
      });
      setItems(data);
      setOpen(false);
      onChanged();
    } catch (err) {
      setModalErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mencatat perubahan.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-base font-medium text-ink">Riwayat Pekerjaan &amp; Kontrak</h2>
          <p className="text-xs text-muted">Setiap promosi, mutasi, atau perpanjangan PKWT tersimpan kronologis tanpa menimpa riwayat lama.</p>
        </div>
        {canManage && (
          <button type="button" className="btn-primary min-h-10 px-4 text-xs" onClick={openModal}>
            + Catat Perubahan
          </button>
        )}
      </div>

      <FormError message={error} />

      <div className="space-y-3">
        {loading && items.length === 0 ? (
          <div className="card p-6">
            <div className="h-14 animate-pulse rounded bg-surface" />
          </div>
        ) : items.length === 0 ? (
          <div className="card p-8 text-center text-sm text-muted">Belum ada riwayat pekerjaan.</div>
        ) : (
          items.map((item) => (
            <div
              key={item.id}
              className={`card p-5 ${item.is_current ? "border-ink/40" : "opacity-85"}`}
            >
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h3 className="text-[15px] font-medium text-ink">{item.position_title}</h3>
                    {item.is_current && (
                      <span className="badge bg-mint text-ink">Aktif saat ini</span>
                    )}
                    <span className="badge bg-surface text-ink">
                      {CHANGE_REASON_LABEL[item.change_reason] ?? item.change_reason}
                    </span>
                    <span className="badge bg-zinc-100 font-mono text-[11px] text-muted">
                      {item.employment_type === "PERMANENT" ? "Tetap" : "PKWT"}
                    </span>
                  </div>
                  <p className="mt-1 text-sm text-muted">
                    {item.department_name} · {item.office_location_name}
                    {item.manager_name ? ` · Atasan: ${item.manager_name}` : ""}
                  </p>
                </div>
                <div className="font-mono text-xs text-muted">
                  {item.effective_start_date} → {item.effective_end_date ?? "Sekarang"}
                </div>
              </div>
            </div>
          ))
        )}
      </div>

      <Modal
        open={open}
        wide
        title="Catat Perubahan Pekerjaan"
        description="Baris pekerjaan aktif saat ini akan ditutup otomatis sehari sebelum tanggal efektif baru."
        onClose={() => setOpen(false)}
      >
        <form onSubmit={submit} className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="emp-reason">Alasan perubahan *</label>
              <select
                id="emp-reason"
                className="input"
                value={form.change_reason}
                onChange={(e) => setForm({ ...form, change_reason: e.target.value })}
              >
                <option value="PROMOTION">Promosi</option>
                <option value="TRANSFER">Mutasi</option>
                <option value="CONTRACT_RENEWAL">Perpanjangan Kontrak</option>
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-type">Tipe kepegawaian *</label>
              <select
                id="emp-type"
                className="input"
                value={form.employment_type}
                onChange={(e) => setForm({ ...form, employment_type: e.target.value })}
              >
                <option value="PERMANENT">Tetap (Permanent)</option>
                <option value="PKWT">PKWT (Kontrak)</option>
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-dept">Departemen *</label>
              <select id="emp-dept" className="input" required value={form.department_id} onChange={(e) => setForm({ ...form, department_id: e.target.value })}>
                <option value="">Pilih departemen…</option>
                {depts.map((d) => (
                  <option key={d.id} value={d.id}>{d.name}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-pos">Jabatan *</label>
              <select id="emp-pos" className="input" required value={form.position_id} onChange={(e) => setForm({ ...form, position_id: e.target.value })}>
                <option value="">Pilih jabatan…</option>
                {positions.map((p) => (
                  <option key={p.id} value={p.id}>{p.title}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-off">Lokasi kantor *</label>
              <select id="emp-off" className="input" required value={form.office_location_id} onChange={(e) => setForm({ ...form, office_location_id: e.target.value })}>
                <option value="">Pilih lokasi…</option>
                {offices.map((o) => (
                  <option key={o.id} value={o.id}>{o.name}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-mgr">Atasan langsung</label>
              <ManagerSelect
                id="emp-mgr"
                value={form.manager_id}
                initialLabel={managerLabel}
                excludeId={employeeId}
                onChange={(id, label) => {
                  setForm((f) => ({ ...f, manager_id: id }));
                  setManagerLabel(label);
                }}
              />
            </div>
            <div>
              <label className="label" htmlFor="emp-start">Tanggal efektif mulai *</label>
              <input id="emp-start" type="date" className="input" required value={form.effective_start_date} onChange={(e) => setForm({ ...form, effective_start_date: e.target.value })} />
            </div>
            <div>
              <label className="label" htmlFor="emp-end">
                Tanggal berakhir {form.employment_type === "PKWT" ? "*" : "(opsional)"}
              </label>
              <input
                id="emp-end"
                type="date"
                className="input"
                required={form.employment_type === "PKWT"}
                value={form.effective_end_date}
                onChange={(e) => setForm({ ...form, effective_end_date: e.target.value })}
              />
            </div>
          </div>

          <FormError message={modalErr} />

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn-secondary" onClick={() => setOpen(false)}>
              Batal
            </button>
            <button className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan Riwayat"}
            </button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
