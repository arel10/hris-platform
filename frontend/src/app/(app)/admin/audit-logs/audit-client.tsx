"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Avatar, EmptyState, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import { Modal } from "@/components/modal";
import {
  IconAlertTriangle,
  IconChevronRight,
  IconFileText,
  IconFilter,
  IconRefresh,
  IconSearch,
  IconShield,
  IconX,
} from "@/components/icons";

interface AuditLog {
  id: string;
  actor_user_id: string | null;
  actor_email: string | null;
  action: string;
  entity_type: string;
  entity_id: string | null;
  severity: "INFO" | "HIGH" | string;
  old_values: unknown;
  new_values: unknown;
  ip_address: string | null;
  user_agent: string | null;
  created_at: string;
}

const ACTION_LABELS: Record<string, string> = {
  LOGIN_SUCCESS: "Berhasil masuk ke sistem",
  LOGIN_FAILED: "Percobaan masuk gagal",
  LOGIN_LOCKED: "Akun dikunci (terlalu banyak gagal masuk)",
  LOGOUT: "Keluar dari sistem",
  ACCOUNT_ACTIVATED: "Aktivasi akun selesai",
  "2FA_ENABLED": "Mengaktifkan autentikasi 2FA",
  "2FA_RESET": "Mereset autentikasi 2FA pengguna",
  "2FA_FAILED": "Verifikasi kode 2FA gagal",
  PASSWORD_CHANGED: "Mengubah kata sandi",
  ACCESS_DENIED: "Akses ditolak (izin tidak mencukupi)",
  ROLE_CREATED: "Membuat peran baru",
  ROLE_UPDATED: "Memperbarui izin peran",
  ROLE_DELETED: "Menghapus peran",
  USER_CREATED: "Menambahkan akun pengguna",
  USER_STATUS_CHANGED: "Mengubah status akun pengguna",
  USER_ROLE_CHANGED: "Mengubah peran pengguna",
  USER_ACTIVATION_RESENT: "Mengirim ulang tautan aktivasi",
  DEPARTMENT_CREATED: "Menambahkan departemen",
  DEPARTMENT_UPDATED: "Memperbarui departemen",
  POSITION_CREATED: "Menambahkan jabatan",
  POSITION_UPDATED: "Memperbarui jabatan",
  OFFICE_LOCATION_CREATED: "Menambahkan lokasi kantor",
  OFFICE_LOCATION_UPDATED: "Memperbarui lokasi kantor",
  EMPLOYEE_CREATED: "Menambahkan data karyawan",
  EMPLOYEE_UPDATED: "Memperbarui profil karyawan",
  EMPLOYEE_EMPLOYMENT_CHANGED: "Mencatat perubahan pekerjaan/kontrak",
  EMPLOYEE_STATUS_CHANGED: "Mengubah status kepegawaian",
  EMPLOYEE_ACTIVATION_RESENT: "Mengirim ulang aktivasi karyawan",
  EMPLOYEE_PAYROLL_INFO_READ: "Melihat data rekening & pajak",
  EMPLOYEE_PAYROLL_INFO_UPDATED: "Memperbarui data rekening & pajak",
  EMPLOYEE_DOCUMENT_UPLOADED: "Mengunggah dokumen karyawan",
  EMPLOYEE_DOCUMENT_DOWNLOADED: "Mengunduh dokumen karyawan",
  EMPLOYEE_DOCUMENT_DELETED: "Menghapus dokumen karyawan",
  EMPLOYEE_IMPORTED: "Import massal data karyawan",
  EMPLOYEE_EXPORTED: "Export data karyawan",
};

const ENTITY_OPTIONS: Array<{ value: string; label: string }> = [
  { value: "", label: "Semua kategori" },
  { value: "USER", label: "Pengguna" },
  { value: "ROLE", label: "Peran & Akses" },
  { value: "EMPLOYEE", label: "Karyawan" },
  { value: "DEPARTMENT", label: "Departemen" },
  { value: "POSITION", label: "Jabatan" },
  { value: "OFFICE_LOCATION", label: "Lokasi Kantor" },
];

const ENTITY_META: Record<string, { label: string; tone: "neutral" | "brand" | "info" | "success" | "warning" }> = {
  USER: { label: "Pengguna", tone: "info" },
  ROLE: { label: "Peran", tone: "brand" },
  EMPLOYEE: { label: "Karyawan", tone: "success" },
  DEPARTMENT: { label: "Departemen", tone: "neutral" },
  POSITION: { label: "Jabatan", tone: "neutral" },
  OFFICE_LOCATION: { label: "Lokasi Kantor", tone: "warning" },
  AUTH: { label: "Autentikasi", tone: "info" },
};

const FIELD_LABELS: Record<string, string> = {
  email: "Email",
  full_name: "Nama lengkap",
  name: "Nama",
  title: "Nama jabatan",
  code: "Kode",
  status: "Status",
  employment_status: "Status kerja",
  employment_type: "Tipe kerja",
  role_code: "Kode peran",
  role_id: "ID Peran",
  department_id: "ID Departemen",
  position_id: "ID Jabatan",
  office_location_id: "ID Lokasi kantor",
  manager_id: "ID Atasan",
  effective_start_date: "Tanggal mulai efektif",
  effective_end_date: "Tanggal berakhir",
  reason: "Alasan",
  phone_number: "Nomor telepon",
  personal_email: "Email pribadi",
  address: "Alamat",
  bank_name: "Nama bank",
  account_number_last4: "4 digit akhir rekening",
  ptkp_status: "Status PTKP",
  tax_method: "Metode pajak",
  document_type: "Jenis dokumen",
  file_name: "Nama berkas",
  format: "Format berkas",
  row_count: "Jumlah baris",
  inserted_count: "Berhasil disimpan",
  login_disabled: "Login dinonaktifkan",
  sent: "Email terkirim",
  fields: "Data yang diakses",
  permission_count: "Jumlah izin",
  requires_2fa: "Wajib 2FA",
  is_active: "Status aktif",
  latitude: "Latitude",
  longitude: "Longitude",
  geofence_radius_meters: "Radius geofence (m)",
  timezone: "Zona waktu",
  grade_level: "Level/Grade",
};

function formatActionTitle(action: string): string {
  if (ACTION_LABELS[action]) return ACTION_LABELS[action];
  return action
    .toLowerCase()
    .split("_")
    .map((w) => (w ? w[0].toUpperCase() + w.slice(1) : ""))
    .join(" ");
}

function formatFieldLabel(key: string): string {
  if (FIELD_LABELS[key]) return FIELD_LABELS[key];
  return key
    .replace(/_/g, " ")
    .replace(/\b\w/g, (c) => c.toUpperCase());
}

function formatVal(val: unknown): string {
  if (val === null || val === undefined || val === "") return "—";
  if (typeof val === "boolean") return val ? "Ya" : "Tidak";
  if (typeof val === "number") return String(val);
  if (typeof val === "string") return val;
  try {
    return JSON.stringify(val);
  } catch {
    return String(val);
  }
}

function toRecord(val: unknown): Record<string, unknown> | null {
  if (!val || typeof val !== "object" || Array.isArray(val)) return null;
  return val as Record<string, unknown>;
}

function summarizeValues(val: unknown): string | null {
  const rec = toRecord(val);
  if (!rec) return null;
  const parts: string[] = [];
  const priorityKeys = [
    "email",
    "full_name",
    "name",
    "title",
    "code",
    "file_name",
    "employment_status",
    "status",
    "role_code",
    "reason",
    "fields",
    "format",
  ];
  for (const k of priorityKeys) {
    if (rec[k] !== undefined && rec[k] !== null && rec[k] !== "") {
      parts.push(`${formatFieldLabel(k)}: ${formatVal(rec[k])}`);
      if (parts.length >= 2) break;
    }
  }
  return parts.length > 0 ? parts.join(" · ") : null;
}

function formatTimestamp(iso: string): { date: string; time: string } {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return { date: iso, time: "" };
  return {
    date: d.toLocaleDateString("id-ID", { day: "2-digit", month: "short", year: "numeric" }),
    time: d.toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit", second: "2-digit" }),
  };
}

function isoDateOffset(daysAgo: number): string {
  const d = new Date();
  d.setDate(d.getDate() - daysAgo);
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

export function AuditClient() {
  const [items, setItems] = useState<AuditLog[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const perPage = 25;
  const [action, setAction] = useState("");
  const [debouncedAction, setDebouncedAction] = useState("");
  const [entityType, setEntityType] = useState("");
  const [severity, setSeverity] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [loading, setLoading] = useState(true);
  const [err, setErr] = useState<string | null>(null);
  const [detail, setDetail] = useState<AuditLog | null>(null);
  const [showRawJson, setShowRawJson] = useState(false);

  // Debounce action search
  useEffect(() => {
    const t = window.setTimeout(() => {
      setDebouncedAction(action.trim());
      setPage(1);
    }, 300);
    return () => window.clearTimeout(t);
  }, [action]);

  const load = useCallback(async () => {
    setLoading(true);
    setErr(null);
    const params = new URLSearchParams({ page: String(page), per_page: "25" });
    if (debouncedAction) params.set("action", debouncedAction);
    if (entityType) params.set("entity_type", entityType);
    if (severity) params.set("severity", severity);
    if (from) params.set("from", new Date(`${from}T00:00:00`).toISOString());
    if (to) params.set("to", new Date(`${to}T23:59:59`).toISOString());
    try {
      const res = await api<AuditLog[]>(`/system/audit-logs?${params.toString()}`);
      setItems(res.data);
      setTotal(Number(res.meta?.total ?? res.data.length));
    } catch (e) {
      setErr(e instanceof ApiError ? e.message : "Gagal memuat catatan audit.");
    } finally {
      setLoading(false);
    }
  }, [page, debouncedAction, entityType, severity, from, to]);

  useEffect(() => {
    void load();
  }, [load]);

  const hasActiveFilter = Boolean(action || entityType || severity || from || to);

  function resetFilters() {
    setAction("");
    setDebouncedAction("");
    setEntityType("");
    setSeverity("");
    setFrom("");
    setTo("");
    setPage(1);
  }

  function applyQuickPreset(preset: "all" | "today" | "week" | "high") {
    setPage(1);
    if (preset === "all") {
      resetFilters();
    } else if (preset === "today") {
      const today = isoDateOffset(0);
      setFrom(today);
      setTo(today);
      setSeverity("");
    } else if (preset === "week") {
      setFrom(isoDateOffset(6));
      setTo(isoDateOffset(0));
      setSeverity("");
    } else if (preset === "high") {
      setSeverity("HIGH");
    }
  }

  const todayStr = isoDateOffset(0);
  const weekStartStr = isoDateOffset(6);
  const isTodayPreset = from === todayStr && to === todayStr && !severity;
  const isWeekPreset = from === weekStartStr && to === todayStr && !severity;
  const isHighPreset = severity === "HIGH";

  return (
    <div className="space-y-6">
      <PageHeader
        eyebrow="Kepatuhan & Keamanan"
        title="Riwayat Aktivitas (Audit Log)"
        description="Setiap aktivitas penting tercatat otomatis dan bersifat permanen (append-only). Data rahasia disamarkan untuk kepatuhan UU PDP."
        actions={
          <button type="button" onClick={() => void load()} className="btn-secondary">
            <IconRefresh size={15} />
            <span>Muat ulang</span>
          </button>
        }
      />

      {/* Quick preset pills + Filter bar */}
      <section className="card p-4 sm:p-5 space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="inline-flex items-center gap-1.5 text-xs font-medium text-muted mr-1">
              <IconFilter size={13} />
              <span>Filter cepat:</span>
            </span>
            <button
              type="button"
              onClick={() => applyQuickPreset("all")}
              className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                !hasActiveFilter
                  ? "bg-ink text-white"
                  : "border border-line bg-surface text-muted hover:text-ink"
              }`}
            >
              Semua aktivitas
            </button>
            <button
              type="button"
              onClick={() => applyQuickPreset("today")}
              className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                isTodayPreset
                  ? "bg-ink text-white"
                  : "border border-line bg-surface text-muted hover:text-ink"
              }`}
            >
              Hari ini
            </button>
            <button
              type="button"
              onClick={() => applyQuickPreset("week")}
              className={`rounded-full px-3 py-1 text-xs font-medium transition ${
                isWeekPreset
                  ? "bg-ink text-white"
                  : "border border-line bg-surface text-muted hover:text-ink"
              }`}
            >
              7 hari terakhir
            </button>
            <button
              type="button"
              onClick={() => applyQuickPreset("high")}
              className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium transition ${
                isHighPreset
                  ? "bg-red-600 text-white"
                  : "border border-red-200 bg-red-50 text-red-700 hover:bg-red-100"
              }`}
            >
              <IconAlertTriangle size={12} />
              <span>Prioritas tinggi</span>
            </button>
          </div>

          {hasActiveFilter && (
            <button
              type="button"
              onClick={resetFilters}
              className="inline-flex items-center gap-1 text-xs font-medium text-muted hover:text-ink"
            >
              <IconX size={13} />
              <span>Reset filter</span>
            </button>
          )}
        </div>

        <div className="space-y-3">
          <div className="relative">
            <IconSearch
              size={15}
              className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-faint"
            />
            <input
              type="search"
              placeholder="Cari kode aksi (mis. LOGIN, EMPLOYEE, ROLE)..."
              value={action}
              onChange={(e) => setAction(e.target.value)}
              className="input pl-10"
              aria-label="Cari aksi"
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-entity">
                Kategori objek
              </label>
              <select
                id="audit-entity"
                value={entityType}
                onChange={(e) => {
                  setEntityType(e.target.value);
                  setPage(1);
                }}
                className="input"
              >
                {ENTITY_OPTIONS.map((opt) => (
                  <option key={opt.value} value={opt.value}>
                    {opt.label}
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-severity">
                Tingkat prioritas
              </label>
              <select
                id="audit-severity"
                value={severity}
                onChange={(e) => {
                  setSeverity(e.target.value);
                  setPage(1);
                }}
                className="input"
              >
                <option value="">Semua tingkat</option>
                <option value="HIGH">Penting (HIGH)</option>
                <option value="INFO">Normal (INFO)</option>
              </select>
            </div>

            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-from">
                Dari tanggal
              </label>
              <input
                id="audit-from"
                type="date"
                value={from}
                onChange={(e) => {
                  setFrom(e.target.value);
                  setPage(1);
                }}
                className="input"
              />
            </div>

            <div>
              <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="audit-to">
                Sampai tanggal
              </label>
              <input
                id="audit-to"
                type="date"
                value={to}
                onChange={(e) => {
                  setTo(e.target.value);
                  setPage(1);
                }}
                className="input"
              />
            </div>
          </div>
        </div>
      </section>

      <FormError message={err} />

      {/* Table */}
      <div className="table-shell">
        <div className="overflow-x-auto">
          <table className="w-full text-left">
            <thead className="border-b border-line bg-subtle/60">
              <tr>
                <th className="th-cell">Aktivitas</th>
                <th className="th-cell">Kategori</th>
                <th className="th-cell">Pelaku</th>
                <th className="th-cell">Waktu</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {loading && items.length === 0 ? (
                <TableSkeleton rows={6} cols={5} />
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={5} className="p-0">
                    <EmptyState
                      icon={<IconFileText size={20} />}
                      title="Tidak ada catatan aktivitas"
                      description={
                        hasActiveFilter
                          ? "Tidak ada log yang cocok dengan filter saat ini. Coba ubah rentang tanggal atau reset filter."
                          : "Aktivitas pengguna akan muncul di sini secara otomatis."
                      }
                      action={
                        hasActiveFilter ? (
                          <button type="button" onClick={resetFilters} className="btn-secondary">
                            Reset filter
                          </button>
                        ) : undefined
                      }
                    />
                  </td>
                </tr>
              ) : (
                items.map((l) => {
                  const ts = formatTimestamp(l.created_at);
                  const entityInfo = ENTITY_META[l.entity_type] ?? {
                    label: l.entity_type,
                    tone: "neutral" as const,
                  };
                  const summary = summarizeValues(l.new_values) ?? summarizeValues(l.old_values);
                  const isHigh = l.severity === "HIGH";

                  return (
                    <tr
                      key={l.id}
                      onClick={() => {
                        setDetail(l);
                        setShowRawJson(false);
                      }}
                      className="cursor-pointer transition-colors hover:bg-subtle/40"
                    >
                      <td className="td-cell max-w-[320px]">
                        <div className="flex items-start gap-2.5">
                          <span
                            className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${
                              isHigh ? "bg-red-500" : "bg-emerald-500"
                            }`}
                            aria-hidden="true"
                          />
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-medium text-ink">
                                {formatActionTitle(l.action)}
                              </span>
                              {isHigh && <StatusBadge tone="danger">Penting</StatusBadge>}
                            </div>
                            <p className="mt-0.5 truncate text-[12px] text-muted">
                              {summary ?? l.action}
                            </p>
                          </div>
                        </div>
                      </td>
                      <td className="td-cell whitespace-nowrap">
                        <StatusBadge tone={entityInfo.tone}>{entityInfo.label}</StatusBadge>
                      </td>
                      <td className="td-cell">
                        <div className="flex items-center gap-2.5">
                          <Avatar
                            name={l.actor_email ?? "Sistem"}
                            size="sm"
                            tone="neutral"
                          />
                          <div className="min-w-0">
                            <p className="truncate text-[13px] font-medium text-ink">
                              {l.actor_email ?? "Sistem otomatis"}
                            </p>
                            {l.ip_address && (
                              <p className="font-mono text-[11px] text-faint">{l.ip_address}</p>
                            )}
                          </div>
                        </div>
                      </td>
                      <td className="td-cell whitespace-nowrap">
                        <p className="font-mono text-[12.5px] text-ink">{ts.date}</p>
                        <p className="font-mono text-[11px] text-muted">{ts.time}</p>
                      </td>
                      <td className="td-cell whitespace-nowrap text-right">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            setDetail(l);
                            setShowRawJson(false);
                          }}
                          className="inline-flex items-center gap-1 rounded-lg border border-line bg-surface px-2.5 py-1.5 text-xs font-medium text-ink transition hover:border-line-strong hover:bg-subtle"
                        >
                          <span>Detail</span>
                          <IconChevronRight size={13} />
                        </button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>

        {total > 0 && (
          <Pagination
            page={page}
            pages={Math.max(1, Math.ceil(total / perPage))}
            total={total}
            onPrev={() => setPage((p) => Math.max(1, p - 1))}
            onNext={() => setPage((p) => Math.min(Math.max(1, Math.ceil(total / perPage)), p + 1))}
            label="catatan aktivitas"
          />
        )}
      </div>

      {/* Detail Modal */}
      <Modal
        open={detail !== null}
        onClose={() => setDetail(null)}
        title={detail ? formatActionTitle(detail.action) : "Detail Audit"}
        description={detail ? `Kode aksi: ${detail.action}` : undefined}
        icon={<IconShield size={17} />}
        size="lg"
        footer={
          <button type="button" onClick={() => setDetail(null)} className="btn-primary">
            Tutup
          </button>
        }
      >
        {detail && (
          <AuditDetailBody
            log={detail}
            showRawJson={showRawJson}
            onToggleRawJson={() => setShowRawJson((v) => !v)}
          />
        )}
      </Modal>
    </div>
  );
}

function AuditDetailBody({
  log,
  showRawJson,
  onToggleRawJson,
}: {
  log: AuditLog;
  showRawJson: boolean;
  onToggleRawJson: () => void;
}) {
  const ts = formatTimestamp(log.created_at);
  const entityInfo = ENTITY_META[log.entity_type] ?? {
    label: log.entity_type,
    tone: "neutral" as const,
  };
  const oldRec = toRecord(log.old_values);
  const newRec = toRecord(log.new_values);
  const allKeys = Array.from(
    new Set([...(oldRec ? Object.keys(oldRec) : []), ...(newRec ? Object.keys(newRec) : [])])
  );
  const hasDiff = Boolean(oldRec && newRec && allKeys.length > 0);
  const hasSinglePayload = !hasDiff && allKeys.length > 0;

  return (
    <div className="space-y-5">
      {/* Metadata ringkas */}
      <div className="grid gap-3 rounded-xl border border-line bg-canvas p-4 sm:grid-cols-2">
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Pelaku</p>
          <p className="mt-0.5 text-[13.5px] font-medium text-ink">
            {log.actor_email ?? "Sistem otomatis"}
          </p>
        </div>
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Waktu Kejadian</p>
          <p className="mt-0.5 font-mono text-[13px] text-ink">
            {ts.date}, {ts.time}
          </p>
        </div>
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Kategori &amp; Prioritas</p>
          <div className="mt-1 flex flex-wrap items-center gap-2">
            <StatusBadge tone={entityInfo.tone}>{entityInfo.label}</StatusBadge>
            <StatusBadge tone={log.severity === "HIGH" ? "danger" : "neutral"}>
              {log.severity === "HIGH" ? "Prioritas Tinggi" : "Normal"}
            </StatusBadge>
          </div>
        </div>
        <div>
          <p className="text-[11px] font-medium uppercase tracking-wider text-faint">Alamat IP</p>
          <p className="mt-0.5 font-mono text-[13px] text-ink">{log.ip_address ?? "—"}</p>
        </div>
        {log.entity_id && (
          <div className="sm:col-span-2">
            <p className="text-[11px] font-medium uppercase tracking-wider text-faint">ID Objek</p>
            <p className="mt-0.5 font-mono text-[12px] text-muted break-all">{log.entity_id}</p>
          </div>
        )}
      </div>

      {/* Human-readable diff / data table */}
      {hasDiff ? (
        <div className="space-y-2">
          <p className="text-[13px] font-semibold text-ink">Perbandingan Perubahan Data</p>
          <div className="overflow-hidden rounded-xl border border-line">
            <table className="w-full text-left text-[13px]">
              <thead className="border-b border-line bg-subtle/70 text-[11px] font-semibold uppercase tracking-wider text-muted">
                <tr>
                  <th className="px-3.5 py-2.5">Kolom</th>
                  <th className="px-3.5 py-2.5">Sebelum</th>
                  <th className="px-3.5 py-2.5">Sesudah</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {allKeys.map((k) => {
                  const before = formatVal(oldRec?.[k]);
                  const after = formatVal(newRec?.[k]);
                  const changed = before !== after;
                  return (
                    <tr key={k} className={changed ? "bg-surface" : "bg-canvas/40"}>
                      <td className="px-3.5 py-2.5 font-medium text-ink">
                        {formatFieldLabel(k)}
                      </td>
                      <td className="px-3.5 py-2.5 text-muted">
                        <span
                          className={
                            changed && before !== "—"
                              ? "rounded bg-red-50 px-1.5 py-0.5 text-red-700"
                              : ""
                          }
                        >
                          {before}
                        </span>
                      </td>
                      <td className="px-3.5 py-2.5 text-ink">
                        <span
                          className={
                            changed && after !== "—"
                              ? "rounded bg-emerald-50 px-1.5 py-0.5 font-medium text-emerald-800"
                              : ""
                          }
                        >
                          {after}
                        </span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      ) : hasSinglePayload ? (
        <div className="space-y-2">
          <p className="text-[13px] font-semibold text-ink">Detail Data Tercatat</p>
          <div className="overflow-hidden rounded-xl border border-line">
            <table className="w-full text-left text-[13px]">
              <tbody className="divide-y divide-line">
                {allKeys.map((k) => {
                  const val = formatVal((newRec ?? oldRec)?.[k]);
                  return (
                    <tr key={k}>
                      <td className="w-2/5 bg-subtle/60 px-3.5 py-2.5 font-medium text-muted">
                        {formatFieldLabel(k)}
                      </td>
                      <td className="px-3.5 py-2.5 text-ink break-words">{val}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
      ) : (
        <p className="rounded-xl border border-line bg-canvas px-4 py-3 text-[13px] text-muted">
          Tidak ada detail perubahan data tambahan untuk aktivitas ini.
        </p>
      )}

      {/* Collapsible raw JSON for technical inspection */}
      {(log.old_values !== null || log.new_values !== null) && (
        <div className="border-t border-line pt-3">
          <button
            type="button"
            onClick={onToggleRawJson}
            className="text-xs font-medium text-muted hover:text-ink underline underline-offset-4"
          >
            {showRawJson ? "Sembunyikan data JSON mentah" : "Lihat data JSON mentah (teknis)"}
          </button>

          {showRawJson && (
            <div className="mt-3 grid gap-3 sm:grid-cols-2">
              <div>
                <p className="mb-1 text-[11px] font-medium uppercase tracking-wider text-faint">
                  Nilai Sebelum
                </p>
                <pre className="max-h-56 overflow-auto rounded-xl border border-line bg-canvas p-3 font-mono text-[11.5px] leading-relaxed text-ink">
                  {log.old_values ? JSON.stringify(log.old_values, null, 2) : "—"}
                </pre>
              </div>
              <div>
                <p className="mb-1 text-[11px] font-medium uppercase tracking-wider text-faint">
                  Nilai Sesudah
                </p>
                <pre className="max-h-56 overflow-auto rounded-xl border border-line bg-canvas p-3 font-mono text-[11.5px] leading-relaxed text-ink">
                  {log.new_values ? JSON.stringify(log.new_values, null, 2) : "—"}
                </pre>
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  );
}
