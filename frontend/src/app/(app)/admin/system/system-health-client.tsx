"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { Alert, InfoField, PageHeader } from "@/components/ui";
import {
  IconActivity,
  IconCheckCircle,
  IconClock,
  IconKey,
  IconLock,
  IconRefresh,
  IconShield,
  IconSliders,
} from "@/components/icons";

interface SystemHealth {
  status: string;
  env: string;
  started_at: string;
  uptime_seconds: number;
  build: {
    version: string;
    commit: string;
    built_at: string;
    go_version: string;
  };
  database: {
    status: string;
    total_conns: number;
    idle_conns: number;
    acquired_conns: number;
    max_conns: number;
    migrations_applied: number;
    latest_migration: string;
  };
  storage: {
    configured: boolean;
    status: string;
    documents_bucket: string;
    selfies_bucket: string;
    payslips_bucket: string;
    sse_enabled: boolean;
  };
  runtime: {
    goroutines: number;
    alloc_mb: number;
    sys_mb: number;
    num_gc: number;
  };
  security: {
    cookie_secure: boolean;
    encryption_current_version: number;
    encryption_key_count: number;
    blind_index_isolated: boolean;
    smtp_tls_mode: string;
    trusted_proxies_count: number;
  };
}

function formatUptime(sec: number): string {
  if (sec < 60) return `${sec} detik`;
  const days = Math.floor(sec / 86400);
  const hours = Math.floor((sec % 86400) / 3600);
  const mins = Math.floor((sec % 3600) / 60);
  const parts: string[] = [];
  if (days > 0) parts.push(`${days}h`);
  if (hours > 0) parts.push(`${hours}j`);
  parts.push(`${mins}m`);
  return parts.join(" ");
}

function statusBadge(status: string): { cls: string; label: string } {
  if (status === "ok") return { cls: "badge-success", label: "Sehat" };
  if (status === "disabled") return { cls: "badge-warning", label: "Nonaktif" };
  return { cls: "badge-danger", label: "Bermasalah" };
}

export function SystemHealthClient() {
  const [data, setData] = useState<SystemHealth | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [refreshedAt, setRefreshedAt] = useState<string>("");

  const load = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const res = await api<SystemHealth>("/system/health", { signal });
      setData(res.data);
      setError(null);
      setRefreshedAt(new Date().toLocaleTimeString("id-ID", { hour: "2-digit", minute: "2-digit", second: "2-digit" }));
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat status operasional sistem.");
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, []);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  const overall = statusBadge(data?.status ?? "");
  const dbBadge = statusBadge(data?.database.status ?? "");
  const storageBadge = statusBadge(data?.storage.status ?? "");

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Administrasi · Operasional"
        title="Status Sistem & Keamanan"
        description={
          refreshedAt
            ? `Pemantauan langsung kesehatan database, object storage, runtime, dan konfigurasi enkripsi · Diperbarui ${refreshedAt}`
            : "Pemantauan langsung kesehatan database, object storage, runtime, dan konfigurasi enkripsi."
        }
        actions={
          <button type="button" className="btn-secondary btn-sm" disabled={loading} onClick={() => load()}>
            <IconRefresh size={15} className={loading ? "animate-spin" : ""} />
            {loading ? "Memuat…" : "Segarkan"}
          </button>
        }
      />

      {error && (
        <Alert tone="danger" title="Gagal memuat diagnostik">
          {error}
        </Alert>
      )}

      {loading && !data ? (
        <div className="grid gap-5 md:grid-cols-2">
          <div className="skeleton h-48 rounded-xl" />
          <div className="skeleton h-48 rounded-xl" />
          <div className="skeleton h-48 rounded-xl" />
          <div className="skeleton h-48 rounded-xl" />
        </div>
      ) : data ? (
        <>
          {/* Top summary KPI strip */}
          <section className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <div className="card p-4">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">Status Layanan</span>
                <span className={overall.cls}>{overall.label}</span>
              </div>
              <p className="mt-2 font-mono text-lg font-semibold text-ink">{data.env}</p>
              <p className="mt-0.5 text-xs text-muted">Versi {data.build.version}</p>
            </div>

            <div className="card p-4">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">Uptime Server</span>
                <IconClock size={15} className="text-muted" />
              </div>
              <p className="mt-2 text-lg font-semibold tabular-nums text-ink">{formatUptime(data.uptime_seconds)}</p>
              <p className="mt-0.5 font-mono text-xs text-muted">
                {new Date(data.started_at).toLocaleString("id-ID")}
              </p>
            </div>

            <div className="card p-4">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">Koneksi PostgreSQL</span>
                <span className={dbBadge.cls}>{dbBadge.label}</span>
              </div>
              <p className="mt-2 text-lg font-semibold tabular-nums text-ink">
                {data.database.acquired_conns} aktif / {data.database.max_conns} maks
              </p>
              <p className="mt-0.5 text-xs text-muted">
                Total pool: {data.database.total_conns} · Idle: {data.database.idle_conns}
              </p>
            </div>

            <div className="card p-4">
              <div className="flex items-center justify-between">
                <span className="text-xs font-medium text-muted">Runtime &amp; Memori</span>
                <IconActivity size={15} className="text-muted" />
              </div>
              <p className="mt-2 text-lg font-semibold tabular-nums text-ink">{data.runtime.alloc_mb} MB</p>
              <p className="mt-0.5 text-xs text-muted">
                Sys {data.runtime.sys_mb} MB · {data.runtime.goroutines} goroutine · {data.runtime.num_gc} GC
              </p>
            </div>
          </section>

          {/* Detail cards */}
          <div className="grid gap-5 lg:grid-cols-2">
            {/* Database & Build */}
            <section className="card p-5 sm:p-6">
              <div className="flex items-center justify-between border-b border-line pb-3.5">
                <div>
                  <h2 className="text-[15px] font-semibold text-ink">Database &amp; Rilis Build</h2>
                  <p className="text-xs text-muted">Skema migrasi dan metadata kompilasi biner API.</p>
                </div>
                <span className={dbBadge.cls}>{dbBadge.label}</span>
              </div>
              <dl className="mt-4 grid gap-4 sm:grid-cols-2">
                <InfoField label="Migrasi diterapkan" value={`${data.database.migrations_applied} file`} mono />
                <InfoField label="Migrasi terakhir" value={data.database.latest_migration || "—"} mono />
                <InfoField label="Versi / Commit" value={`${data.build.version} (${data.build.commit})`} mono />
                <InfoField label="Go Runtime" value={data.build.go_version} mono />
                <InfoField label="Waktu Build" value={data.build.built_at} mono />
                <InfoField
                  label="Pool Koneksi"
                  value={`${data.database.total_conns} / ${data.database.max_conns} (idle ${data.database.idle_conns})`}
                  mono
                />
              </dl>
            </section>

            {/* Object Storage */}
            <section className="card p-5 sm:p-6">
              <div className="flex items-center justify-between border-b border-line pb-3.5">
                <div>
                  <h2 className="text-[15px] font-semibold text-ink">Object Storage Privat (S3 / MinIO)</h2>
                  <p className="text-xs text-muted">Bucket privat dokumen karyawan, selfie absensi, dan PDF slip gaji.</p>
                </div>
                <span className={storageBadge.cls}>{storageBadge.label}</span>
              </div>
              <dl className="mt-4 grid gap-4 sm:grid-cols-2">
                <InfoField label="Bucket Dokumen" value={data.storage.documents_bucket || "—"} mono />
                <InfoField label="Bucket Selfie Absensi" value={data.storage.selfies_bucket || "—"} mono />
                <InfoField label="Bucket Slip Gaji" value={data.storage.payslips_bucket || "—"} mono />
                <InfoField
                  label="Enkripsi SSE-S3"
                  value={data.storage.sse_enabled ? "Aktif (AES-256)" : "Mengikuti default server/bucket"}
                  icon={<IconLock size={13} />}
                />
              </dl>
            </section>

            {/* Security Posture */}
            <section className="card p-5 sm:p-6">
              <div className="flex items-center justify-between border-b border-line pb-3.5">
                <div>
                  <h2 className="text-[15px] font-semibold text-ink">Postur Keamanan &amp; Enkripsi PII</h2>
                  <p className="text-xs text-muted">Kepatuhan enkripsi berlapis AES-256-GCM dan transportasi HTTPS.</p>
                </div>
                <IconShield size={18} className="text-brand" />
              </div>
              <dl className="mt-4 grid gap-4 sm:grid-cols-2">
                <InfoField
                  label="Versi Kunci AES Aktif"
                  value={`v${data.security.encryption_current_version} (${data.security.encryption_key_count} kunci terdaftar)`}
                  mono
                  icon={<IconKey size={13} />}
                />
                <InfoField
                  label="Isolasi Blind Index Key"
                  value={data.security.blind_index_isolated ? "Terpisah (siap rotasi)" : "Fallback dari kunci AES"}
                  icon={<IconCheckCircle size={13} />}
                />
                <InfoField
                  label="Cookie Secure (HTTPS)"
                  value={data.security.cookie_secure ? "Aktif (wajib HTTPS)" : "Nonaktif (mode dev)"}
                  icon={<IconLock size={13} />}
                />
                <InfoField
                  label="Mode TLS SMTP"
                  value={data.security.smtp_tls_mode}
                  mono
                  icon={<IconSliders size={13} />}
                />
                <InfoField
                  label="Trusted Proxies"
                  value={`${data.security.trusted_proxies_count} CIDR`}
                  mono
                />
              </dl>
            </section>

            {/* Operational CLI Runbook Reminder */}
            <section className="card p-5 sm:p-6">
              <div className="border-b border-line pb-3.5">
                <h2 className="text-[15px] font-semibold text-ink">Operasional Pemeliharaan &amp; UU PDP</h2>
                <p className="text-xs text-muted">Utilitas CLI terjadwal untuk rotasi kunci, retensi data, dan pemulihan.</p>
              </div>
              <ul className="mt-4 space-y-3 text-xs leading-relaxed text-muted">
                <li className="rounded-lg border border-line bg-subtle/50 p-3">
                  <p className="font-semibold text-ink">Rotasi Kunci Enkripsi (Zero-Downtime)</p>
                  <p className="mt-1">
                    Tambahkan kunci versi baru di <code className="font-mono text-ink">ENCRYPTION_KEYS</code>, lalu jalankan{" "}
                    <code className="font-mono text-ink">rotate-keys --dry-run=false</code> untuk re-enkripsi PII sebelum mencabut kunci lama.
                  </p>
                </li>
                <li className="rounded-lg border border-line bg-subtle/50 p-3">
                  <p className="font-semibold text-ink">Retensi Pajak 10 Tahun &amp; Anonimisasi Massal</p>
                  <p className="mt-1">
                    Gunakan <code className="font-mono text-ink">pdp-anonymize --dry-run</code> untuk meninjau karyawan non-aktif
                    yang telah melewati masa retensi 10 tahun sesuai UU PDP &amp; UU KUP.
                  </p>
                </li>
                <li className="rounded-lg border border-line bg-subtle/50 p-3">
                  <p className="font-semibold text-ink">Backup Terenkripsi Harian &amp; Drill Pemulihan</p>
                  <p className="mt-1">
                    Jadwalkan <code className="font-mono text-ink">deploy/backup/backup_postgres.sh</code> (retensi 30 harian + 12 bulanan)
                    dengan target RPO ≤ 24 jam dan RTO ≤ 4 jam.
                  </p>
                </li>
              </ul>
            </section>
          </div>
        </>
      ) : null}
    </div>
  );
}
