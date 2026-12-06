"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { localDateISO } from "@/lib/date";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";
import { Alert, Avatar, InfoField } from "@/components/ui";
import {
  IconArrowLeft,
  IconBriefcase,
  IconCalendar,
  IconFileText,
  IconMail,
  IconMapPin,
  IconSliders,
  IconUser,
  IconWallet,
} from "@/components/icons";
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
  canReadSalary: boolean;
  canManageSalary: boolean;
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
  canReadSalary,
  canManageSalary,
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
  const [statusInfo, setStatusInfo] = useState<{ text: string; tone: "success" | "warning" } | null>(null);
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
      setStatusInfo({
        tone: data.activation_email_sent ? "success" : "warning",
        text: data.activation_email_sent
          ? "Tautan aktivasi baru (48 jam) berhasil dikirim ke email karyawan."
          : "Token aktivasi baru dibuat, tetapi pengiriman email gagal. Cek konfigurasi SMTP.",
      });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal mengirim ulang aktivasi.");
    } finally {
      setResending(false);
    }
  }

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const { data } = await api<EmployeeDetail>(`/employees/${employeeId}`, { signal });
      setEmp(data);
      setError(null);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat data karyawan.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, [employeeId]);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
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
      setStatusInfo({
        tone: "success",
        text: TERMINAL.has(data.employment_status)
          ? "Status diperbarui. Akun login karyawan telah dinonaktifkan dan sesi lama dicabut."
          : "Status kepegawaian berhasil diperbarui.",
      });
    } catch (err) {
      setStatusErr(err instanceof ApiError ? (err.details[0]?.issue ?? err.message) : "Gagal mengubah status.");
    } finally {
      setStatusBusy(false);
    }
  }

  if (loading && !emp) {
    return (
      <div className="space-y-5">
        <div className="skeleton h-4 w-40 rounded" />
        <div className="skeleton h-28 rounded-xl" />
        <div className="skeleton h-10 w-96 max-w-full rounded-lg" />
        <div className="skeleton h-64 rounded-xl" />
      </div>
    );
  }

  if (error && !emp) {
    return (
      <div className="space-y-4">
        <Alert tone="danger" title="Gagal memuat karyawan">
          {error}
        </Alert>
        <Link href="/employees" className="btn-secondary btn-sm">
          <IconArrowLeft size={15} />
          Kembali ke daftar karyawan
        </Link>
      </div>
    );
  }

  if (!emp) return null;

  const isSelf = emp.user_id === selfUserId;
  const tabs: { key: Tab; label: string; show: boolean; icon: React.ReactNode }[] = [
    { key: "profile", label: "Profil", show: true, icon: <IconUser size={15} /> },
    { key: "employments", label: "Pekerjaan & Kontrak", show: true, icon: <IconBriefcase size={15} /> },
    {
      key: "bank_tax",
      label: canReadSalary ? "Gaji, Bank & Pajak" : "Rekening & Pajak",
      show: canReadBankTax,
      icon: <IconWallet size={15} />,
    },
    { key: "documents", label: "Dokumen", show: canReadDocs, icon: <IconFileText size={15} /> },
  ];
  const currentEmployment = emp.employment;

  return (
    <div className="enter-up space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <nav aria-label="Breadcrumb" className="flex items-center gap-1.5 text-[13px] text-muted">
          <Link href="/employees" className="inline-flex items-center gap-1.5 hover:text-ink">
            <IconArrowLeft size={14} />
            Karyawan
          </Link>
          <span className="text-faint">/</span>
          <span className="font-mono text-[12px] text-ink">{emp.employee_code}</span>
        </nav>
        <Link href="/employees" className="btn-secondary btn-sm">
          <IconArrowLeft size={15} />
          Daftar karyawan
        </Link>
      </div>

      {createdFlag === "sent" && (
        <Alert tone="success" title="Karyawan berhasil ditambahkan">
          Email aktivasi akun (berlaku 48 jam) telah dikirim ke <strong>{emp.email}</strong>.
        </Alert>
      )}
      {createdFlag === "failed" && (
        <Alert tone="warning" title="Email aktivasi gagal dikirim">
          Karyawan berhasil ditambahkan. Gunakan tombol <strong>Kirim Ulang Aktivasi</strong> setelah konfigurasi SMTP siap.
        </Alert>
      )}
      <FormError message={error} />
      {statusInfo && (
        <Alert tone={statusInfo.tone} onClose={() => setStatusInfo(null)}>
          {statusInfo.text}
        </Alert>
      )}

      {/* Clean Identity Card */}
      <section className="card p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex min-w-0 items-center gap-4">
            <Avatar name={emp.full_name} size="xl" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h1 className="text-xl font-semibold leading-tight tracking-tight text-ink sm:text-[22px]">
                  {emp.full_name}
                </h1>
                <span className={EMP_STATUS_STYLE[emp.employment_status] ?? "badge-neutral"}>
                  {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
                </span>
                {emp.user_status === "PENDING_ACTIVATION" && (
                  <span className="badge-warning">Akun belum diaktifkan</span>
                )}
                {emp.user_status === "DISABLED" && <span className="badge-neutral">Login nonaktif</span>}
              </div>
              <p className="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[13px] text-muted">
                <span className="font-medium text-ink tabular-nums">{emp.employee_code}</span>
                <span className="text-faint">·</span>
                <span className="inline-flex items-center gap-1">
                  <IconMail size={13} />
                  {emp.email}
                </span>
              </p>
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {canResendActivation && emp.user_status === "PENDING_ACTIVATION" && (
              <button type="button" className="btn-secondary btn-sm" disabled={resending} onClick={resendActivation}>
                <IconMail size={15} />
                {resending ? "Mengirim…" : "Kirim ulang aktivasi"}
              </button>
            )}
            {canStatus && !isSelf && (
              <button
                type="button"
                className="btn-secondary btn-sm border-red-200 text-red-700 hover:border-red-300 hover:bg-red-50"
                onClick={() => {
                  setStatusForm({
                    status: emp.employment_status,
                    resign_date: emp.resign_date ?? localDateISO(),
                    reason: "",
                  });
                  setStatusErr(null);
                  setStatusModal(true);
                }}
              >
                <IconSliders size={15} />
                Ubah status / offboarding
              </button>
            )}
          </div>
        </div>

        <dl className="mt-5 grid gap-4 border-t border-line pt-5 sm:grid-cols-2 lg:grid-cols-4">
          <InfoField
            label="Posisi"
            value={currentEmployment?.position_title ?? "—"}
            icon={<IconBriefcase size={13} />}
          />
          <InfoField
            label="Departemen"
            value={currentEmployment?.department_name ?? "—"}
            icon={<IconBriefcase size={13} />}
          />
          <InfoField
            label="Lokasi kerja"
            value={currentEmployment?.office_location_name ?? "—"}
            icon={<IconMapPin size={13} />}
          />
          <InfoField
            label="Bergabung"
            value={emp.join_date}
            mono
            icon={<IconCalendar size={13} />}
          />
        </dl>
      </section>

      {/* Tabs */}
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div
          role="tablist"
          aria-label="Bagian data karyawan"
          className="flex w-full gap-1 overflow-x-auto rounded-lg border border-line bg-subtle p-1 sm:w-auto"
        >
          {tabs
            .filter((t) => t.show)
            .map((t) => (
              <button
                key={t.key}
                type="button"
                role="tab"
                aria-selected={tab === t.key}
                onClick={() => setTab(t.key)}
                className={`tab-btn shrink-0 justify-center sm:justify-start ${tab === t.key ? "tab-btn-active" : ""}`}
              >
                {t.icon}
                {t.label}
              </button>
            ))}
        </div>
      </div>

      {tab === "profile" && (
        <ProfileTab employee={emp} updateScope={updateScope} isSelf={isSelf} onUpdated={setEmp} />
      )}
      {tab === "employments" && (
        <EmploymentsTab employeeId={emp.id} canManage={updateScope === "ALL"} onChanged={load} />
      )}
      {tab === "bank_tax" && canReadBankTax && (
        <BankTaxTab
          employeeId={emp.id}
          canUpdate={canUpdateBankTax}
          canReadSalary={canReadSalary}
          canManageSalary={canManageSalary}
        />
      )}
      {tab === "documents" && canReadDocs && (
        <DocumentsTab employeeId={emp.id} canManage={canManageDocs} />
      )}

      {/* Offboarding / status modal */}
      <Modal
        open={statusModal}
        title="Ubah status kepegawaian"
        description="Status RESIGNED, TERMINATED, atau RETIRED akan langsung menonaktifkan akun login dan mencabut seluruh sesi aktif."
        icon={<IconSliders size={17} />}
        onClose={() => !statusBusy && setStatusModal(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={statusBusy} onClick={() => setStatusModal(false)}>
              Batal
            </button>
            <button
              type="submit"
              form="employee-status-form"
              className={TERMINAL.has(statusForm.status) ? "btn-danger" : "btn-primary"}
              disabled={statusBusy}
            >
              {statusBusy ? "Memproses…" : "Simpan status"}
            </button>
          </>
        }
      >
        <form id="employee-status-form" onSubmit={submitStatus} className="space-y-4">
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
        </form>
      </Modal>
    </div>
  );
}
