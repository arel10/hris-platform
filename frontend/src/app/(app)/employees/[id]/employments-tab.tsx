"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { ManagerSelect } from "@/components/manager-select";
import { Alert, EmptyState, SectionHeading, StatusBadge } from "@/components/ui";
import { IconBriefcase, IconClock, IconMapPin, IconPlus, IconUser } from "@/components/icons";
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
    effective_start_date: "",
    effective_end_date: "",
    change_reason: "PROMOTION",
  });

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const { data } = await api<Employment[]>(`/employees/${employeeId}/employments`, { signal });
      setItems(data);
      setError(null);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat riwayat pekerjaan.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [employeeId]);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  function openModal() {
    const cur = items.find((x) => x.is_current) ?? items[0];
    setForm({
      department_id: cur?.department_id ?? "",
      position_id: cur?.position_id ?? "",
      office_location_id: cur?.office_location_id ?? "",
      manager_id: cur?.manager_id ?? "",
      employment_type: cur?.employment_type ?? "PERMANENT",
      effective_start_date: localDateISO(),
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
        <SectionHeading
          title="Riwayat pekerjaan &amp; kontrak"
          description="Setiap promosi, mutasi, atau perpanjangan PKWT tersimpan kronologis tanpa menimpa riwayat lama."
        />
        {canManage && (
          <button type="button" className="btn-primary btn-sm" onClick={openModal}>
            <IconPlus size={15} />
            Catat perubahan
          </button>
        )}
      </div>

      {error && (
        <Alert tone="danger" title="Gagal memuat riwayat" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      {loading && items.length === 0 ? (
        <div className="card space-y-3 p-5">
          {[0, 1, 2].map((i) => (
            <div key={i} className="skeleton h-16 rounded-lg" />
          ))}
        </div>
      ) : items.length === 0 ? (
        <div className="card">
          <EmptyState
            icon={<IconBriefcase size={22} />}
            title="Belum ada riwayat pekerjaan"
            description="Riwayat akan terbentuk saat karyawan ditempatkan pada departemen dan jabatan."
            action={
              canManage ? (
                <button type="button" className="btn-secondary btn-sm" onClick={openModal}>
                  <IconPlus size={15} />
                  Catat perubahan
                </button>
              ) : undefined
            }
          />
        </div>
      ) : (
        <ol className="relative space-y-3 pl-6 before:absolute before:bottom-4 before:left-[7px] before:top-4 before:w-px before:bg-line">
          {items.map((item) => (
            <li key={item.id} className="relative">
              <span
                className={`absolute -left-[22px] top-5 grid h-4 w-4 place-items-center rounded-full border-2 bg-surface ${
                  item.is_current ? "border-brand" : "border-line-strong"
                }`}
                aria-hidden="true"
              >
                <span className={`h-1.5 w-1.5 rounded-full ${item.is_current ? "bg-brand" : "bg-line-strong"}`} />
              </span>
              <article
                className={`card p-4 transition-colors sm:p-5 ${
                  item.is_current ? "border-brand-200 bg-brand-soft/20" : "hover:border-line-strong"
                }`}
              >
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2">
                      <h3 className="text-[15px] font-semibold text-ink">{item.position_title}</h3>
                      {item.is_current && (
                        <StatusBadge tone="brand" dot>
                          Aktif saat ini
                        </StatusBadge>
                      )}
                      <span className="badge-neutral">{CHANGE_REASON_LABEL[item.change_reason] ?? item.change_reason}</span>
                      <span className="badge-neutral font-mono text-[11px]">
                        {item.employment_type === "PERMANENT" ? "Tetap" : item.employment_type}
                      </span>
                    </div>
                    <p className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[13px] text-muted">
                      <span className="inline-flex items-center gap-1">
                        <IconBriefcase size={13} />
                        {item.department_name}
                      </span>
                      <span className="inline-flex items-center gap-1">
                        <IconMapPin size={13} />
                        {item.office_location_name}
                      </span>
                      {item.manager_name && (
                        <span className="inline-flex items-center gap-1">
                          <IconUser size={13} />
                          Atasan: {item.manager_name}
                        </span>
                      )}
                    </p>
                  </div>
                  <div className="inline-flex items-center gap-1.5 rounded-md border border-line bg-surface px-2.5 py-1 font-mono text-[11px] text-muted">
                    <IconClock size={12} />
                    {item.effective_start_date} → {item.effective_end_date ?? "Sekarang"}
                  </div>
                </div>
              </article>
            </li>
          ))}
        </ol>
      )}

      <Modal
        open={open}
        size="lg"
        title="Catat perubahan pekerjaan"
        description="Baris pekerjaan aktif saat ini akan ditutup otomatis sehari sebelum tanggal efektif baru."
        icon={<IconBriefcase size={17} />}
        onClose={() => !busy && setOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setOpen(false)}>
              Batal
            </button>
            <button type="submit" form="employment-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan riwayat"}
            </button>
          </>
        }
      >
        <form id="employment-form" onSubmit={submit} className="space-y-4">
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
              <select
                id="emp-dept"
                className="input"
                required
                value={form.department_id}
                onChange={(e) => setForm({ ...form, department_id: e.target.value })}
              >
                <option value="">Pilih departemen…</option>
                {depts.map((d) => (
                  <option key={d.id} value={d.id}>{d.name}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-pos">Jabatan *</label>
              <select
                id="emp-pos"
                className="input"
                required
                value={form.position_id}
                onChange={(e) => setForm({ ...form, position_id: e.target.value })}
              >
                <option value="">Pilih jabatan…</option>
                {positions.map((p) => (
                  <option key={p.id} value={p.id}>{p.title}</option>
                ))}
              </select>
            </div>
            <div>
              <label className="label" htmlFor="emp-off">Lokasi kantor *</label>
              <select
                id="emp-off"
                className="input"
                required
                value={form.office_location_id}
                onChange={(e) => setForm({ ...form, office_location_id: e.target.value })}
              >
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
              <input
                id="emp-start"
                type="date"
                className="input"
                required
                value={form.effective_start_date}
                onChange={(e) => setForm({ ...form, effective_start_date: e.target.value })}
              />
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
        </form>
      </Modal>
    </div>
  );
}
