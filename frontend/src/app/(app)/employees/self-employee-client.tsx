"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { Alert, Avatar, EmptyState, InfoField, PageHeader } from "@/components/ui";
import {
  IconBriefcase,
  IconCalendar,
  IconFileText,
  IconMail,
  IconMapPin,
  IconShield,
  IconUser,
  IconUsers,
  IconWallet,
} from "@/components/icons";
import { EMP_STATUS_LABEL, EMP_STATUS_STYLE, type EmployeeDetail } from "@/lib/types";
import { ProfileTab } from "./[id]/profile-tab";
import { EmploymentsTab } from "./[id]/employments-tab";
import { BankTaxTab } from "./[id]/bank-tax-tab";
import { DocumentsTab } from "./[id]/documents-tab";

interface SelfEmployeeProps {
  selfUserId: string;
  updateScope: Scope;
  canReadBankTax: boolean;
  canUpdateBankTax: boolean;
  canReadSalary?: boolean;
  canManageSalary?: boolean;
  canReadDocs: boolean;
  canManageDocs: boolean;
}

type Tab = "profile" | "employments" | "bank_tax" | "documents";

export function SelfEmployeeClient({
  selfUserId,
  updateScope,
  canReadBankTax,
  canUpdateBankTax,
  canReadSalary = false,
  canManageSalary = false,
  canReadDocs,
  canManageDocs,
}: SelfEmployeeProps) {
  const [emp, setEmp] = useState<EmployeeDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [notLinked, setNotLinked] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [tab, setTab] = useState<Tab>("profile");

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const { data } = await api<EmployeeDetail>("/employees/me", { signal });
      setEmp(data);
      setNotLinked(false);
      setError(null);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      if (e instanceof ApiError && e.status === 404) {
        setNotLinked(true);
        setError(null);
      } else {
        setError(e instanceof ApiError ? e.message : "Gagal memuat data kepegawaian Anda.");
      }
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, []);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  if (loading && !emp) {
    return (
      <div className="space-y-6">
        <div className="skeleton h-14 w-72 rounded-xl" />
        <div className="skeleton h-48 rounded-2xl" />
        <div className="skeleton h-11 w-96 max-w-full rounded-xl" />
        <div className="skeleton h-64 rounded-2xl" />
      </div>
    );
  }

  if (notLinked) {
    return (
      <div className="enter-up space-y-6">
        <PageHeader
          eyebrow="Portal Mandiri"
          title="Data Kepegawaian Saya"
          description="Informasi profil, riwayat pekerjaan, rekening, dan dokumen pribadi Anda di Ranah."
        />
        <div className="card">
          <EmptyState
            icon={<IconUser size={22} />}
            title="Data kepegawaian belum terhubung"
            description="Akun login Anda belum dikaitkan dengan profil karyawan. Hubungi tim HR bila Anda seharusnya memiliki data karyawan."
            action={
              <Link href="/profile" className="btn-secondary btn-sm">
                Buka profil &amp; keamanan
              </Link>
            }
          />
        </div>
      </div>
    );
  }

  if (error && !emp) {
    return (
      <div className="enter-up space-y-4">
        <PageHeader eyebrow="Portal Mandiri" title="Data Kepegawaian Saya" />
        <Alert tone="danger" title="Gagal memuat data">
          {error}
        </Alert>
      </div>
    );
  }

  if (!emp) return null;

  const isSelf = emp.user_id === selfUserId;
  const cur = emp.employment;
  const tabs: { key: Tab; label: string; show: boolean; icon: React.ReactNode }[] = [
    { key: "profile", label: "Profil Saya", show: true, icon: <IconUser size={15} /> },
    { key: "employments", label: "Riwayat Pekerjaan", show: true, icon: <IconBriefcase size={15} /> },
    {
      key: "bank_tax",
      label: canReadSalary ? "Gaji, Bank & Pajak" : "Rekening & Pajak",
      show: canReadBankTax,
      icon: <IconWallet size={15} />,
    },
    { key: "documents", label: "Dokumen Saya", show: canReadDocs, icon: <IconFileText size={15} /> },
  ];

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Portal Mandiri"
        title="Data Kepegawaian Saya"
        description="Lihat informasi pribadi, riwayat penempatan, dan dokumen sesuai izin yang diberikan pada akun Anda."
        actions={
          <Link href="/profile" className="btn-secondary btn-sm">
            <IconShield size={15} />
            Keamanan akun
          </Link>
        }
      />

      {/* Clean Personal Identity Card */}
      <section className="card p-5 sm:p-6">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex min-w-0 items-center gap-4">
            <Avatar name={emp.full_name} size="xl" />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <h2 className="text-xl font-semibold leading-tight tracking-tight text-ink sm:text-[22px]">
                  {emp.full_name}
                </h2>
                <span className={EMP_STATUS_STYLE[emp.employment_status] ?? "badge-neutral"}>
                  {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
                </span>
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

          {cur?.employment_type && (
            <span className="badge-info">
              {cur.employment_type === "PERMANENT" ? "Karyawan Tetap" : "Kontrak (PKWT)"}
            </span>
          )}
        </div>

        <dl className="mt-5 grid gap-4 border-t border-line pt-5 sm:grid-cols-2 lg:grid-cols-5">
          <InfoField
            label="Jabatan"
            value={cur?.position_title ?? "—"}
            icon={<IconBriefcase size={13} />}
          />
          <InfoField
            label="Departemen"
            value={cur?.department_name ?? "—"}
            icon={<IconBriefcase size={13} />}
          />
          <InfoField
            label="Lokasi kerja"
            value={cur?.office_location_name ?? "—"}
            icon={<IconMapPin size={13} />}
          />
          <InfoField
            label="Atasan langsung"
            value={cur?.manager_name ?? "—"}
            icon={<IconUsers size={13} />}
          />
          <InfoField
            label="Bergabung sejak"
            value={emp.join_date}
            mono
            icon={<IconCalendar size={13} />}
          />
        </dl>
      </section>

      {/* Permission-aware Tabs */}
      <div
        role="tablist"
        aria-label="Bagian data kepegawaian saya"
        className="inline-flex max-w-full gap-1 overflow-x-auto rounded-xl border border-line bg-subtle p-1"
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
              className={`tab-btn shrink-0 ${tab === t.key ? "tab-btn-active" : ""}`}
            >
              {t.icon}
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
    </div>
  );
}
