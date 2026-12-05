"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { EMP_STATUS_LABEL, EMP_STATUS_STYLE, type EmployeeDetail } from "@/lib/types";
import { ProfileTab } from "./profile-tab";
import { EmploymentsTab } from "./employments-tab";
import { BankTaxTab } from "./bank-tax-tab";
import { DocumentsTab } from "./documents-tab";

interface Props {
  employeeId: string;
  selfUserId: string;
  updateScope: Scope;
  canResendActivation: boolean;
  canStatus: boolean;
  canReadBankTax: boolean;
  canUpdateBankTax: boolean;
  canReadDocs: boolean;
  canManageDocs: boolean;
}

type Tab = "profile" | "employments" | "bank_tax" | "documents";

const TERMINAL = new Set(["RESIGNED", "TERMINATED", "RETIRED"]);

export function EmployeeDetailClient({
  employeeId,
  selfUserId,
  updateScope,
  canResendActivation,
  canStatus,
  canReadBankTax,
  canUpdateBankTax,
  canReadDocs,
  canManageDocs,
}: Props) {
  const sp = useSearchParams();
  const createdFlag = sp.get("created");

  const [emp, setEmp] = useState<EmployeeDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("profile");

  const [statusModal, setStatusModal] = useState(false);
  const [statusForm, setStatusForm] = useState({ status: "ACTIVE", resign_date: "", reason: "" });
  const [statusErr, setStatusErr] = useState<string | null>(null);
  const [statusBusy, setStatusBusy] = useState(false);
  const [statusInfo, setStatusInfo] = useState<string | null>(null);
  const [resending, setResending] = useState(false);

  async function resendActivation() {
    setResending(true);
    setStatusInfo(null);
    setError(null);
    try {
      const { data } = await api<{ activation_email_sent: boolean }>(
        `/employees/${employeeId}/resend-activation`,
        { method: "POST" },
      );
      setStatusInfo(
        data.activation_email_sent
          ? "Tautan aktivasi baru (48 jam) berhasil dikirim ke email karyawan."
          : "Token aktivasi baru dibuat, tetapi pengiriman email gagal. Cek konfigurasi SMTP.",
      );
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengirim ulang aktivasi.");
    } finally {
      setResending(false);
    }
  }

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { data } = await api<EmployeeDetail>(`/employees/${employeeId}`);
      setEmp(data);
      setError(null);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal memuat data karyawan.");
    } finally {
      setLoading(false);
    }
  }, [employeeId]);

  useEffect(() => {
    load();
  }, [load]);

  async function submitStatus(e: React.FormEvent) {
    e.preventDefault();
    setStatusBusy(true);
    setStatusErr(null);
    try {
      const { data } = await api<EmployeeDetail>(`/employees/${employeeId}/status`, {
        method: "PATCH",
        body: statusForm,
      });
      setEmp(data);
      setStatusModal(false);
      setStatusInfo(
        TERMINAL.has(data.employment_status)
          ? "Status diperbarui. Akun login karyawan telah dinonaktifkan dan sesi lama dicabut."
          : "Status kepegawaian berhasil diperbarui.",
      );
    } catch (err) {
      setStatusErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengubah status.");
    } finally {
      setStatusBusy(false);
    }
  }

  if (loading && !emp) {
    return (
      <div className="space-y-4">
        <div className="h-24 animate-pulse rounded-xl bg-surface" />
        <div className="h-48 animate-pulse rounded-xl bg-surface" />
      </div>
    );
  }

  if (error && !emp) {
    return (
      <div className="space-y-4">
        <FormError message={error} />
        <Link href="/employees" className="btn-secondary">
          ← Kembali ke Daftar Karyawan
        </Link>
      </div>
    );
  }

  if (!emp) return null;

  const isSelf = emp.user_id === selfUserId;
  const tabs: { key: Tab; label: string; show: boolean }[] = [
    { key: "profile", label: "Profil", show: true },
    { key: "employments", label: "Pekerjaan & Kontrak", show: true },
    { key: "bank_tax", label: "Rekening & Pajak", show: canReadBankTax },
    { key: "documents", label: "Dokumen", show: canReadDocs },
  ];

  return (
    <div className="enter-up space-y-6">
      {createdFlag === "sent" && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
          Karyawan berhasil ditambahkan. Email aktivasi akun (berlaku 48 jam) telah dikirim ke <strong>{emp.email}</strong>.
        </div>
      )}
      {createdFlag === "failed" && (
        <div className="rounded-xl border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900">
          Karyawan berhasil ditambahkan, tetapi pengiriman email aktivasi gagal. Gunakan tombol <strong>Kirim Ulang Aktivasi</strong> di bawah setelah SMTP siap.
        </div>
      )}
      <FormError message={error} />
      {statusInfo && (
        <div className="rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
          {statusInfo}
        </div>
      )}

      {/* Header */}
      <div className="flex flex-wrap items-start justify-between gap-4 border-b border-zinc-200/80 pb-6">
        <div>
          <p className="font-mono text-[13px] text-muted">
            <Link href="/employees" className="hover:text-ink hover:underline">
              Karyawan
            </Link>{" "}
            / {emp.employee_code}
          </p>
          <div className="mt-1.5 flex flex-wrap items-center gap-3">
            <h1 className="text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
              {emp.full_name}
            </h1>
            <span className={`badge ${EMP_STATUS_STYLE[emp.employment_status] ?? "bg-zinc-100 text-zinc-700"}`}>
              {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
            </span>
            {emp.user_status === "PENDING_ACTIVATION" && (
              <span className="badge bg-amber-50 text-amber-700">Akun belum diaktifkan</span>
            )}
            {emp.user_status === "DISABLED" && (
              <span className="badge bg-zinc-200 text-zinc-700">Login nonaktif</span>
            )}
          </div>
          <p className="mt-1.5 text-[15px] text-muted">
            {emp.employment
              ? `${emp.employment.position_title} · ${emp.employment.department_name} · ${emp.employment.office_location_name}`
              : emp.email}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <Link href="/employees" className="btn-secondary">
            ← Daftar
          </Link>
          {canResendActivation && emp.user_status === "PENDING_ACTIVATION" && (
            <button
              type="button"
              className="btn-secondary"
              disabled={resending}
              onClick={resendActivation}
            >
              {resending ? "Mengirim…" : "Kirim Ulang Aktivasi"}
            </button>
          )}
          {canStatus && !isSelf && (
            <button
              type="button"
              className="btn-secondary border-red-200 text-red-700 hover:border-red-300 hover:bg-red-50"
              onClick={() => {
                setStatusForm({
                  status: emp.employment_status,
                  resign_date: emp.resign_date ?? new Date().toISOString().slice(0, 10),
                  reason: "",
                });
                setStatusErr(null);
                setStatusModal(true);
              }}
            >
              Ubah Status / Offboarding
            </button>
          )}
        </div>
      </div>

      {/* Tabs */}
      <div className="flex flex-wrap gap-1 border-b border-zinc-200 pb-px" role="tablist">
        {tabs
          .filter((t) => t.show)
          .map((t) => (
            <button
              key={t.key}
              type="button"
              role="tab"
              aria-selected={tab === t.key}
              onClick={() => setTab(t.key)}
              className={`-mb-px border-b-2 px-4 py-2.5 text-sm font-medium transition-colors ${
                tab === t.key
                  ? "border-ink text-ink"
                  : "border-transparent text-muted hover:text-ink"
              }`}
            >
              {t.label}
            </button>
          ))}
      </div>

      {tab === "profile" && (
        <ProfileTab employee={emp} updateScope={updateScope} isSelf={isSelf} onUpdated={setEmp} />
      )}
      {tab === "employments" && (
        <EmploymentsTab employeeId={emp.id} canManage={updateScope === "ALL"} onChanged={load} />
      )}
      {tab === "bank_tax" && canReadBankTax && (
        <BankTaxTab employeeId={emp.id} canUpdate={canUpdateBankTax} />
      )}
      {tab === "documents" && canReadDocs && (
        <DocumentsTab employeeId={emp.id} canManage={canManageDocs} />
      )}

      {/* Offboarding / Status Modal */}
      <Modal
        open={statusModal}
        title="Ubah Status Kepegawaian"
        description="Status RESIGNED, TERMINATED, atau RETIRED akan langsung menonaktifkan akun login dan mencabut seluruh sesi aktif."
        onClose={() => setStatusModal(false)}
      >
        <form onSubmit={submitStatus} className="space-y-4">
          <div>
            <label className="label" htmlFor="st-val">Status baru *</label>
            <select
              id="st-val"
              className="input"
              value={statusForm.status}
              onChange={(e) => setStatusForm({ ...statusForm, status: e.target.value })}
            >
              {Object.entries(EMP_STATUS_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v} ({k})
                </option>
              ))}
            </select>
          </div>

          {TERMINAL.has(statusForm.status) && (
            <div>
              <label className="label" htmlFor="st-date">Tanggal efektif berakhir</label>
              <input
                id="st-date"
                type="date"
                className="input"
                value={statusForm.resign_date}
                onChange={(e) => setStatusForm({ ...statusForm, resign_date: e.target.value })}
              />
            </div>
          )}

          <div>
            <label className="label" htmlFor="st-reason">
              Alasan / catatan {TERMINAL.has(statusForm.status) ? "*" : "(opsional)"}
            </label>
            <textarea
              id="st-reason"
              rows={3}
              className="input h-auto py-2.5"
              required={TERMINAL.has(statusForm.status)}
              placeholder="Catat alasan perubahan status untuk jejak audit…"
              value={statusForm.reason}
              onChange={(e) => setStatusForm({ ...statusForm, reason: e.target.value })}
            />
          </div>

          <FormError message={statusErr} />

          <div className="flex justify-end gap-2 pt-2">
            <button type="button" className="btn-secondary" onClick={() => setStatusModal(false)}>
              Batal
            </button>
            <button className={TERMINAL.has(statusForm.status) ? "btn-danger" : "btn-primary"} disabled={statusBusy}>
              {statusBusy ? "Memproses…" : "Simpan Status"}
            </button>
          </div>
        </form>
      </Modal>
    </div>
  );
}
