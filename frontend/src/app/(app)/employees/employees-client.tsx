"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { api, apiDownload, ApiError, type Scope } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import { EmployeeCreateModal } from "@/components/employee-create-modal";
import { Alert, Avatar, EmptyState, PageHeader, Pagination, StatCard, TableSkeleton } from "@/components/ui";
import {
  IconDownload,
  IconFileText,
  IconFilter,
  IconList,
  IconPlus,
  IconRefresh,
  IconSearch,
  IconUsers,
} from "@/components/icons";
import {
  EMP_STATUS_LABEL,
  EMP_STATUS_STYLE,
  type Department,
  type EmployeeListItem,
  type OfficeLocation,
  type Position,
} from "@/lib/types";

interface Props {
  readScope: Scope;
  canCreate: boolean;
  canImport: boolean;
  canExport: boolean;
  canAssignRole: boolean;
  initialStatus?: string;
}

const EMPTY_FILTERS = {
  q: "",
  department_id: "",
  position_id: "",
  office_location_id: "",
  employment_type: "",
  status: "",
};

const SCOPE_LABEL: Partial<Record<Scope, string>> = {
  ALL: "Seluruh organisasi",
  DEPARTMENT: "Departemen Anda",
  DIRECT_REPORTS: "Bawahan langsung",
  SELF: "Data pribadi",
  LIMITED: "Akses terbatas",
};

const SCOPE_HINT: Partial<Record<Scope, string>> = {
  DIRECT_REPORTS: "Menampilkan bawahan langsung dalam tim Anda.",
  SELF: "Menampilkan data kepegawaian Anda sendiri.",
  LIMITED: "Akses terbatas: kolom kontak pribadi disembunyikan sesuai kebijakan privasi.",
};

export function EmployeesClient({
  readScope,
  canCreate,
  canImport,
  canExport,
  canAssignRole,
  initialStatus = "",
}: Props) {
  const router = useRouter();
  const [items, setItems] = useState<EmployeeListItem[]>([]);
  const [depts, setDepts] = useState<Department[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [offices, setOffices] = useState<OfficeLocation[]>([]);
  const [filters, setFilters] = useState(() => ({ ...EMPTY_FILTERS, status: initialStatus }));
  const debouncedQ = useDebouncedValue(filters.q, 250);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [perPage, setPerPage] = useState(20);
  const [density, setDensity] = useState<"compact" | "comfortable">("compact");
  const [loading, setLoading] = useState(true);
  const [exporting, setExporting] = useState<"xlsx" | "pdf" | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);

  useEffect(() => {
    const ctrl = new AbortController();
    Promise.all([
      api<Department[]>("/org/departments?per_page=100", { signal: ctrl.signal }),
      api<Position[]>("/org/positions?per_page=100", { signal: ctrl.signal }),
      api<OfficeLocation[]>("/org/office-locations?per_page=100", { signal: ctrl.signal }),
    ])
      .then(([d, p, o]) => {
        setDepts(d.data);
        setPositions(p.data);
        setOffices(o.data);
      })
      .catch(() => {});
    return () => ctrl.abort();
  }, []);

  const buildQuery = useCallback(
    (extra: Record<string, string> = {}, qOverride?: string) => {
      const q = new URLSearchParams(extra);
      const effective = { ...filters, q: qOverride ?? filters.q };
      Object.entries(effective).forEach(([k, v]) => {
        if (v.trim()) q.set(k, v.trim());
      });
      return q.toString();
    },
    [filters],
  );

  const load = useCallback(
    async (signal?: AbortSignal) => {
      setLoading(true);
      try {
        const body: Record<string, string | number> = {
          page,
          per_page: perPage,
        };
        const effective = { ...filters, q: debouncedQ };
        for (const [k, v] of Object.entries(effective)) {
          if (v.trim()) body[k] = v.trim();
        }
        const { data, meta } = await api<EmployeeListItem[]>("/employees/search", {
          method: "POST",
          body,
          signal,
        });
        setItems(data);
        setPages(Number(meta.total_pages) || 1);
        setTotal(Number(meta.total_items) || data.length);
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat daftar karyawan.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [page, perPage, debouncedQ, filters],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  const setField =
    (k: keyof typeof filters) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => {
      setPage(1);
      setFilters((f) => ({ ...f, [k]: e.target.value }));
    };

  async function doExport(format: "xlsx" | "pdf") {
    setExporting(format);
    setError(null);
    try {
      await apiDownload(`/employees/export?${buildQuery({ format })}`, `karyawan.${format}`);
    } catch (e) {
      setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal mengekspor data.");
    } finally {
      setExporting(null);
    }
  }

  const hasFilter = Object.values(filters).some(Boolean);
  const activeFilterCount = Object.values(filters).filter(Boolean).length;
  const rowPadding = density === "compact" ? "py-2.5" : "py-3.5";

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Manajemen SDM"
        title={readScope === "DIRECT_REPORTS" ? "Tim Saya" : "Karyawan"}
        description={
          <>
            {total} karyawan terdata.{SCOPE_HINT[readScope] ? ` ${SCOPE_HINT[readScope]}` : ""}
          </>
        }
        actions={
          <>
            {canExport && (
              <>
                <button type="button" className="btn-secondary btn-sm" disabled={exporting !== null} onClick={() => doExport("xlsx")}>
                  <IconDownload size={15} />
                  {exporting === "xlsx" ? "Mengekspor…" : "Excel"}
                </button>
                <button type="button" className="btn-secondary btn-sm" disabled={exporting !== null} onClick={() => doExport("pdf")}>
                  <IconFileText size={15} />
                  {exporting === "pdf" ? "Mengekspor…" : "PDF"}
                </button>
              </>
            )}
            {canImport && (
              <Link href="/employees/import" className="btn-secondary btn-sm">
                <IconFileText size={15} />
                Import Excel
              </Link>
            )}
            {canCreate && (
              <button type="button" className="btn-primary btn-sm" onClick={() => setCreateOpen(true)}>
                <IconPlus size={15} />
                Tambah karyawan
              </button>
            )}
          </>
        }
      />

      <div className="grid gap-4 sm:grid-cols-3">
        <StatCard label="Total karyawan" value={total} hint="Sesuai cakupan akses dan filter aktif." icon={<IconUsers size={17} />} />
        <StatCard label="Cakupan data" value={SCOPE_LABEL[readScope] ?? readScope} hint="Data scope pada sesi ini." icon={<IconFilter size={17} />} tone="info" />
        <StatCard label="Filter aktif" value={activeFilterCount} hint={hasFilter ? "Klik reset untuk menampilkan semua data." : "Belum ada filter yang diterapkan."} icon={<IconList size={17} />} tone="neutral" />
      </div>

      <section className="card p-4 sm:p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-[15px] font-semibold text-ink">Filter &amp; pencarian</h2>
            <p className="text-xs text-muted">Cari berdasarkan nama, kode karyawan, email, atau NIK.</p>
          </div>
          {hasFilter && (
            <button
              type="button"
              className="btn-ghost btn-sm text-brand hover:bg-brand-soft"
              onClick={() => {
                setFilters(EMPTY_FILTERS);
                setPage(1);
              }}
            >
              <IconRefresh size={14} />
              Reset filter
            </button>
          )}
        </div>

        <div className="grid gap-3 md:grid-cols-3 xl:grid-cols-6">
          <div className="relative md:col-span-2">
            <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
              <IconSearch size={16} />
            </span>
            <input
              className="input pl-9"
              placeholder="Cari nama, kode, email, atau NIK…"
              value={filters.q}
              onChange={setField("q")}
              aria-label="Cari karyawan"
            />
          </div>
          <select className="input" value={filters.department_id} onChange={setField("department_id")} aria-label="Filter departemen">
            <option value="">Semua departemen</option>
            {depts.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
          <select className="input" value={filters.position_id} onChange={setField("position_id")} aria-label="Filter jabatan">
            <option value="">Semua jabatan</option>
            {positions.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
              </option>
            ))}
          </select>
          <select className="input" value={filters.office_location_id} onChange={setField("office_location_id")} aria-label="Filter lokasi kantor">
            <option value="">Semua lokasi</option>
            {offices.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
          <div className="grid grid-cols-2 gap-2">
            <select className="input" value={filters.employment_type} onChange={setField("employment_type")} aria-label="Filter tipe kontrak">
              <option value="">Tipe</option>
              <option value="PERMANENT">Tetap</option>
              <option value="PKWT">PKWT</option>
            </select>
            <select className="input" value={filters.status} onChange={setField("status")} aria-label="Filter status">
              <option value="">Status</option>
              {Object.entries(EMP_STATUS_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </div>
        </div>
      </section>

      {error && <Alert tone="danger" title="Gagal memuat data" onClose={() => setError(null)}>{error}</Alert>}

      <section className={`table-shell transition-opacity ${loading && items.length > 0 ? "opacity-70" : ""}`}>
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="text-[13px] font-medium text-ink">Daftar karyawan</span>
            <span className="badge-neutral">{total} data</span>
          </div>
          <div className="flex items-center gap-2">
            <label className="flex items-center gap-1.5 text-xs text-muted">
              Tampilkan
              <select
                className="h-8 rounded-md border border-line bg-white px-1.5 text-xs text-ink"
                value={perPage}
                onChange={(e) => {
                  setPerPage(Number(e.target.value));
                  setPage(1);
                }}
                aria-label="Jumlah baris per halaman"
              >
                <option value={20}>20</option>
                <option value={50}>50</option>
                <option value={100}>100</option>
              </select>
            </label>
            <div className="flex rounded-md border border-line p-0.5" role="group" aria-label="Kepadatan tabel">
              <button
                type="button"
                onClick={() => setDensity("compact")}
                aria-pressed={density === "compact"}
                className={`rounded px-2 py-1 text-[11px] font-medium transition-colors ${density === "compact" ? "bg-brand-soft text-brand" : "text-muted hover:text-ink"}`}
              >
                Compact
              </button>
              <button
                type="button"
                onClick={() => setDensity("comfortable")}
                aria-pressed={density === "comfortable"}
                className={`rounded px-2 py-1 text-[11px] font-medium transition-colors ${density === "comfortable" ? "bg-brand-soft text-brand" : "text-muted hover:text-ink"}`}
              >
                Nyaman
              </button>
            </div>
          </div>
        </div>

        <div className="overflow-x-auto">
          <table className="table-stack w-full min-w-[880px] text-left max-md:min-w-0">
            <thead className="border-b border-line bg-subtle">
              <tr>
                <th className="th-cell">Karyawan</th>
                <th className="th-cell">Departemen &amp; jabatan</th>
                <th className="th-cell">Lokasi</th>
                <th className="th-cell">Tipe</th>
                <th className="th-cell">Status</th>
                <th className="th-cell text-right">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line/80">
              {loading && items.length === 0 ? (
                <TableSkeleton cols={6} rows={5} />
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="table-stack-plain">
                    <EmptyState
                      icon={<IconUsers size={22} />}
                      title="Belum ada karyawan yang cocok"
                      description="Coba ubah kata kunci atau reset filter untuk melihat seluruh data."
                      action={
                        hasFilter ? (
                          <button
                            type="button"
                            className="btn-secondary btn-sm"
                            onClick={() => {
                              setFilters(EMPTY_FILTERS);
                              setPage(1);
                            }}
                          >
                            <IconRefresh size={14} />
                            Reset filter
                          </button>
                        ) : undefined
                      }
                    />
                  </td>
                </tr>
              ) : (
                items.map((emp) => (
                  <tr key={emp.id} className="group transition-colors hover:bg-subtle/50">
                    <td className={`td-cell ${rowPadding}`} data-label="Karyawan">
                      <div className="flex min-w-0 items-center gap-3">
                        <Avatar name={emp.full_name} size="md" />
                        <div className="min-w-0">
                          <Link href={`/employees/${emp.id}`} className="font-medium text-ink hover:text-brand hover:underline underline-offset-4">
                            {emp.full_name}
                          </Link>
                          <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 font-mono text-[11px] text-muted">
                            <span>{emp.employee_code}</span>
                            <span className="text-faint">·</span>
                            <span className="truncate">{emp.email}</span>
                          </div>
                        </div>
                      </div>
                    </td>
                    <td className={`td-cell ${rowPadding}`} data-label="Departemen & jabatan">
                      <p className="text-ink">{emp.position_title ?? "—"}</p>
                      <p className="text-xs text-muted">{emp.department_name ?? "—"}</p>
                    </td>
                    <td className={`td-cell ${rowPadding} text-muted`} data-label="Lokasi">
                      {emp.office_location_name ?? "—"}
                    </td>
                    <td className={`td-cell ${rowPadding}`} data-label="Tipe">
                      <span className="badge-neutral font-mono text-[11px]">{emp.employment_type === "PERMANENT" ? "Tetap" : emp.employment_type ?? "—"}</span>
                    </td>
                    <td className={`td-cell ${rowPadding}`} data-label="Status">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className={EMP_STATUS_STYLE[emp.employment_status] ?? "badge border-line bg-subtle text-muted"}>
                          {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
                        </span>
                        {emp.user_status === "PENDING_ACTIVATION" && <span className="badge-warning">Belum aktivasi</span>}
                      </div>
                    </td>
                    <td className={`td-cell ${rowPadding} text-right`} data-label="Aksi">
                      <Link href={`/employees/${emp.id}`} className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4">
                        Buka
                        <span aria-hidden="true">→</span>
                      </Link>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        <Pagination page={page} pages={pages} total={total} label="karyawan" onPrev={() => setPage((p) => p - 1)} onNext={() => setPage((p) => p + 1)} />
      </section>

      <EmployeeCreateModal
        open={createOpen}
        canAssignRole={canAssignRole}
        onClose={() => setCreateOpen(false)}
        onCreated={(id, activationSent) => {
          setCreateOpen(false);
          router.push(`/employees/${id}?created=${activationSent ? "sent" : "failed"}`);
        }}
      />
    </div>
  );
}
