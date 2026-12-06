"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, EmptyState, PageHeader, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import { IconPlus, IconSliders } from "@/components/icons";
import { formatDays, type LeaveType } from "@/lib/leave-types";

interface FormState {
  code: string;
  name: string;
  description: string;
  default_annual_quota: string;
  deducts_annual_balance: boolean;
  is_paid: boolean;
  requires_attachment: boolean;
  attachment_after_days: string;
  allow_half_day: boolean;
  count_calendar_days: boolean;
  min_tenure_months: string;
  prorata_enabled: boolean;
  attendance_status: "LEAVE" | "SICK" | "PERMIT";
  is_active: boolean;
}

const EMPTY_FORM: FormState = {
  code: "",
  name: "",
  description: "",
  default_annual_quota: "0",
  deducts_annual_balance: false,
  is_paid: true,
  requires_attachment: false,
  attachment_after_days: "0",
  allow_half_day: false,
  count_calendar_days: false,
  min_tenure_months: "0",
  prorata_enabled: false,
  attendance_status: "LEAVE",
  is_active: true,
};

export function LeaveSettingsClient() {
  const [items, setItems] = useState<LeaveType[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<LeaveType | null>(null);
  const [form, setForm] = useState<FormState>(EMPTY_FORM);
  const [busy, setBusy] = useState(false);
  const [formErr, setFormErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { data } = await api<LeaveType[]>("/leaves/types?include_inactive=true");
      setItems(data);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat jenis cuti.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  function openCreate() {
    setEditing(null);
    setForm(EMPTY_FORM);
    setFormErr(null);
    setModalOpen(true);
  }

  function openEdit(lt: LeaveType) {
    setEditing(lt);
    setForm({
      code: lt.code,
      name: lt.name,
      description: lt.description,
      default_annual_quota: String(lt.default_annual_quota),
      deducts_annual_balance: lt.deducts_annual_balance,
      is_paid: lt.is_paid,
      requires_attachment: lt.requires_attachment,
      attachment_after_days: String(lt.attachment_after_days),
      allow_half_day: lt.allow_half_day,
      count_calendar_days: lt.count_calendar_days,
      min_tenure_months: String(lt.min_tenure_months),
      prorata_enabled: lt.prorata_enabled,
      attendance_status: lt.attendance_status,
      is_active: lt.is_active,
    });
    setFormErr(null);
    setModalOpen(true);
  }

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setFormErr(null);
    try {
      const payload = {
        code: form.code.trim().toUpperCase(),
        name: form.name.trim(),
        description: form.description.trim(),
        default_annual_quota: Number(form.default_annual_quota) || 0,
        deducts_annual_balance: form.deducts_annual_balance,
        is_paid: form.is_paid,
        requires_attachment: form.requires_attachment,
        attachment_after_days: Number(form.attachment_after_days) || 0,
        allow_half_day: form.allow_half_day,
        count_calendar_days: form.count_calendar_days,
        min_tenure_months: Number(form.min_tenure_months) || 0,
        prorata_enabled: form.prorata_enabled,
        attendance_status: form.attendance_status,
        is_active: form.is_active,
      };
      if (editing) {
        await api(`/leaves/types/${editing.id}`, { method: "PATCH", body: payload });
        setInfo(`Konfigurasi jenis cuti "${payload.name}" berhasil diperbarui.`);
      } else {
        await api("/leaves/types", { method: "POST", body: payload });
        setInfo(`Jenis cuti "${payload.name}" berhasil ditambahkan.`);
      }
      setModalOpen(false);
      await load();
    } catch (err) {
      setFormErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal menyimpan jenis cuti.");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Cuti & Approval"
        title="Pengaturan Jenis Cuti"
        description="Konfigurasi kuota cuti tahunan (12 hari / prorata), cuti sakit, melahirkan, cuti khusus Pasal 93 UU 13/2003, dan izin tidak dibayar."
        actions={
          <button type="button" className="btn-accent btn-sm" onClick={openCreate}>
            <IconPlus size={15} />
            Tambah Jenis Cuti
          </button>
        }
      />

      {info && (
        <Alert tone="success" onClose={() => setInfo(null)}>
          {info}
        </Alert>
      )}
      {error && (
        <Alert tone="danger" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}

      <section className="table-shell">
        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[840px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Kode &amp; Nama</th>
                <th className="th-cell">Kuota &amp; Aturan</th>
                <th className="th-cell">Lampiran</th>
                <th className="th-cell">Sinkron Absensi</th>
                <th className="th-cell">Status</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && items.length === 0 ? (
                <TableSkeleton cols={6} rows={6} />
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="table-stack-plain">
                    <EmptyState icon={<IconSliders size={22} />} title="Belum ada jenis cuti" description="Tambahkan master jenis cuti perusahaan." />
                  </td>
                </tr>
              ) : (
                items.map((lt) => (
                  <tr key={lt.id} className="hover:bg-subtle/40">
                    <td className="td-cell" data-label="Jenis Cuti">
                      <p className="font-medium text-ink">{lt.name}</p>
                      <p className="font-mono text-[11px] text-muted">{lt.code}</p>
                    </td>
                    <td className="td-cell text-xs text-muted" data-label="Aturan">
                      <div className="flex flex-wrap gap-1.5">
                        {lt.default_annual_quota > 0 && (
                          <span className="badge-neutral">{formatDays(lt.default_annual_quota)} hr</span>
                        )}
                        {lt.deducts_annual_balance && <span className="badge-brand">Potong Tahunan</span>}
                        {lt.prorata_enabled && <span className="badge-info">Prorata</span>}
                        {lt.min_tenure_months > 0 && <span className="badge-neutral">Min {lt.min_tenure_months} bln</span>}
                        {lt.allow_half_day && <span className="badge-neutral">Setengah hari</span>}
                        {lt.count_calendar_days && <span className="badge-info">Hari kalender</span>}
                        {!lt.is_paid && <span className="badge-warning">Unpaid</span>}
                      </div>
                    </td>
                    <td className="td-cell text-xs text-muted" data-label="Lampiran">
                      {lt.requires_attachment
                        ? lt.attachment_after_days > 0
                          ? `Wajib jika > ${lt.attachment_after_days} hr`
                          : "Wajib"
                        : "Opsional"}
                    </td>
                    <td className="td-cell font-mono text-xs text-ink" data-label="Sinkron">
                      {lt.attendance_status}
                    </td>
                    <td className="td-cell" data-label="Status">
                      <StatusBadge tone={lt.is_active ? "success" : "neutral"} dot>
                        {lt.is_active ? "Aktif" : "Nonaktif"}
                      </StatusBadge>
                    </td>
                    <td className="td-cell text-right" data-label="Aksi">
                      <button
                        type="button"
                        onClick={() => openEdit(lt)}
                        className="text-xs font-medium text-brand hover:underline underline-offset-4"
                      >
                        Ubah
                      </button>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      <Modal
        open={modalOpen}
        size="lg"
        icon={<IconSliders size={18} />}
        eyebrow="Master jenis cuti"
        title={editing ? `Ubah Jenis Cuti · ${editing.code}` : "Tambah Jenis Cuti Baru"}
        onClose={() => !busy && setModalOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setModalOpen(false)}>
              Batal
            </button>
            <button type="submit" form="lt-form" className="btn-accent" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan"}
            </button>
          </>
        }
      >
        <form id="lt-form" onSubmit={handleSubmit} className="space-y-4">
          <FormError message={formErr} />
          <div className="grid gap-3 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="lt-code">
                Kode <span className="text-red-600">*</span>
              </label>
              <input
                id="lt-code"
                className="input font-mono uppercase"
                disabled={Boolean(editing)}
                placeholder="MIS. STUDY_LEAVE"
                value={form.code}
                onChange={(e) => setForm((f) => ({ ...f, code: e.target.value.toUpperCase() }))}
                required
              />
            </div>
            <div>
              <label className="label" htmlFor="lt-name">
                Nama jenis cuti <span className="text-red-600">*</span>
              </label>
              <input
                id="lt-name"
                className="input"
                placeholder="Contoh: Cuti Ujian / Studi"
                value={form.name}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                required
              />
            </div>
          </div>

          <div>
            <label className="label" htmlFor="lt-desc">
              Deskripsi kebijakan
            </label>
            <input
              id="lt-desc"
              className="input"
              maxLength={500}
              value={form.description}
              onChange={(e) => setForm((f) => ({ ...f, description: e.target.value }))}
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-4">
            <div>
              <label className="label" htmlFor="lt-quota">
                Kuota default (hari)
              </label>
              <input
                id="lt-quota"
                type="number"
                step="0.5"
                min="0"
                max="365"
                className="input font-mono"
                value={form.default_annual_quota}
                onChange={(e) => setForm((f) => ({ ...f, default_annual_quota: e.target.value }))}
              />
            </div>
            <div>
              <label className="label" htmlFor="lt-tenure">
                Min. masa kerja (bln)
              </label>
              <input
                id="lt-tenure"
                type="number"
                min="0"
                max="120"
                className="input font-mono"
                value={form.min_tenure_months}
                onChange={(e) => setForm((f) => ({ ...f, min_tenure_months: e.target.value }))}
              />
            </div>
            <div>
              <label className="label" htmlFor="lt-att-after">
                Wajib lampiran &gt; (hr)
              </label>
              <input
                id="lt-att-after"
                type="number"
                min="0"
                max="60"
                disabled={!form.requires_attachment}
                className="input font-mono"
                value={form.attachment_after_days}
                onChange={(e) => setForm((f) => ({ ...f, attachment_after_days: e.target.value }))}
              />
            </div>
            <div>
              <label className="label" htmlFor="lt-status">
                Status sinkron absensi
              </label>
              <select
                id="lt-status"
                className="input"
                value={form.attendance_status}
                onChange={(e) =>
                  setForm((f) => ({ ...f, attendance_status: e.target.value as "LEAVE" | "SICK" | "PERMIT" }))
                }
              >
                <option value="LEAVE">LEAVE (Cuti)</option>
                <option value="SICK">SICK (Sakit)</option>
                <option value="PERMIT">PERMIT (Izin)</option>
              </select>
            </div>
          </div>

          <div className="grid gap-2.5 rounded-xl border border-line bg-subtle/35 p-3.5 text-xs sm:grid-cols-2">
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                disabled={editing?.code === "ANNUAL"}
                checked={form.deducts_annual_balance}
                onChange={(e) => setForm((f) => ({ ...f, deducts_annual_balance: e.target.checked }))}
              />
              <span>Memotong saldo cuti tahunan{editing?.code === "ANNUAL" ? " (terkunci)" : ""}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                disabled={editing?.code === "ANNUAL"}
                checked={form.is_paid}
                onChange={(e) => setForm((f) => ({ ...f, is_paid: e.target.checked }))}
              />
              <span>Berbayar{editing?.code === "ANNUAL" ? " (terkunci)" : " (lepas = Unpaid Leave)"}</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.requires_attachment}
                onChange={(e) => setForm((f) => ({ ...f, requires_attachment: e.target.checked }))}
              />
              <span>Wajib lampiran bukti (mis. surat dokter)</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.allow_half_day}
                onChange={(e) => setForm((f) => ({ ...f, allow_half_day: e.target.checked }))}
              />
              <span>Izinkan pengajuan setengah hari (0.5)</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.prorata_enabled}
                onChange={(e) => setForm((f) => ({ ...f, prorata_enabled: e.target.checked }))}
              />
              <span>Aktifkan akrual prorata bulanan</span>
            </label>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={form.count_calendar_days}
                onChange={(e) => setForm((f) => ({ ...f, count_calendar_days: e.target.checked }))}
              />
              <span>Hitung hari kalender penuh (mis. melahirkan)</span>
            </label>
            {editing && editing.code !== "ANNUAL" && (
              <label className="flex cursor-pointer items-center gap-2">
                <input
                  type="checkbox"
                  checked={form.is_active}
                  onChange={(e) => setForm((f) => ({ ...f, is_active: e.target.checked }))}
                />
                <span>Jenis cuti aktif</span>
              </label>
            )}
          </div>
        </form>
      </Modal>
    </div>
  );
}
