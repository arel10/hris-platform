"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { api, apiDownload, ApiError, type Scope } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import { FormError } from "@/components/auth-shell";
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
}

const EMPTY_FILTERS = {
  q: "",
  department_id: "",
  position_id: "",
  office_location_id: "",
  employment_type: "",
  status: "",
};

const SCOPE_HINT: Partial<Record<Scope, string>> = {
  DIRECT_REPORTS: "Menampilkan bawahan langsung dalam tim Anda.",
  SELF: "Menampilkan data kepegawaian Anda sendiri.",
  LIMITED: "Akses terbatas: kolom kontak pribadi disembunyikan sesuai kebijakan privasi.",
};

export function EmployeesClient({ readScope, canCreate, canImport, canExport }: Props) {
  const [items, setItems] = useState<EmployeeListItem[]>([]);
  const [depts, setDepts] = useState<Department[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [offices, setOffices] = useState<OfficeLocation[]>([]);
  const [filters, setFilters] = useState(EMPTY_FILTERS);
  const debouncedQ = useDebouncedValue(filters.q, 250);
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [exporting, setExporting] = useState<"xlsx" | "pdf" | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    Promise.all([
      api<Department[]>("/org/departments?per_page=100"),
      api<Position[]>("/org/positions?per_page=100"),
      api<OfficeLocation[]>("/org/office-locations?per_page=100"),
    ])
      .then(([d, p, o]) => {
        setDepts(d.data);
        setPositions(p.data);
        setOffices(o.data);
      })
      .catch(() => {});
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
        const { data, meta } = await api<EmployeeListItem[]>(
          `/employees?${buildQuery({ page: String(page), per_page: "20" }, debouncedQ)}`,
          { signal },
        );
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
    [page, debouncedQ, buildQuery],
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

  return (
    <div className="enter-up space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
        <div>
          <p className="font-mono text-[13px] text-muted">SDM · Direktori Karyawan</p>
          <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
            Karyawan
          </h1>
          <p className="mt-1.5 text-[15px] text-muted">
            {total} karyawan terdata.{SCOPE_HINT[readScope] ? ` ${SCOPE_HINT[readScope]}` : ""}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {canExport && (
            <>
              <button
                type="button"
                className="btn-secondary"
                disabled={exporting !== null}
                onClick={() => doExport("xlsx")}
              >
                {exporting === "xlsx" ? "Mengekspor…" : "Export Excel"}
              </button>
              <button
                type="button"
                className="btn-secondary"
                disabled={exporting !== null}
                onClick={() => doExport("pdf")}
              >
                {exporting === "pdf" ? "Mengekspor…" : "Export PDF"}
              </button>
            </>
          )}
          {canImport && (
            <Link href="/employees/import" className="btn-secondary">
              Import Excel
            </Link>
          )}
          {canCreate && (
            <Link href="/employees/new" className="btn-primary">
              + Tambah Karyawan
            </Link>
          )}
        </div>
      </div>

      {/* Filters */}
      <div className="card space-y-3 p-4">
        <div className="grid gap-3 md:grid-cols-3 lg:grid-cols-6">
          <input
            className="input md:col-span-2"
            placeholder="Cari nama, kode, email, atau NIK 16 digit…"
            value={filters.q}
            onChange={setField("q")}
            aria-label="Cari karyawan"
          />
          <select
            className="input"
            value={filters.department_id}
            onChange={setField("department_id")}
            aria-label="Filter departemen"
          >
            <option value="">Semua departemen</option>
            {depts.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </select>
          <select
            className="input"
            value={filters.position_id}
            onChange={setField("position_id")}
            aria-label="Filter jabatan"
          >
            <option value="">Semua jabatan</option>
            {positions.map((p) => (
              <option key={p.id} value={p.id}>
                {p.title}
              </option>
            ))}
          </select>
          <select
            className="input"
            value={filters.office_location_id}
            onChange={setField("office_location_id")}
            aria-label="Filter lokasi kantor"
          >
            <option value="">Semua lokasi</option>
            {offices.map((o) => (
              <option key={o.id} value={o.id}>
                {o.name}
              </option>
            ))}
          </select>
          <div className="grid grid-cols-2 gap-2">
            <select
              className="input px-2.5"
              value={filters.employment_type}
              onChange={setField("employment_type")}
              aria-label="Filter tipe kontrak"
            >
              <option value="">Tipe</option>
              <option value="PERMANENT">Tetap</option>
              <option value="PKWT">PKWT</option>
            </select>
            <select
              className="input px-2.5"
              value={filters.status}
              onChange={setField("status")}
              aria-label="Filter status"
            >
              <option value="">Status</option>
              {Object.entries(EMP_STATUS_LABEL).map(([k, v]) => (
                <option key={k} value={k}>
                  {v}
                </option>
              ))}
            </select>
          </div>
        </div>
        {hasFilter && (
          <button
            type="button"
            className="text-[13px] font-medium text-muted underline-offset-2 hover:text-ink hover:underline"
            onClick={() => {
              setFilters(EMPTY_FILTERS);
              setPage(1);
            }}
          >
            Reset semua filter
          </button>
        )}
      </div>

      <FormError message={error} />

      <div className={`card overflow-hidden transition-opacity ${loading && items.length > 0 ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-[12px] text-muted">
              <tr>
                <th className="px-5 py-3.5 font-medium">Karyawan</th>
                <th className="px-4 py-3.5 font-medium">Departemen &amp; Jabatan</th>
                <th className="px-4 py-3.5 font-medium">Lokasi</th>
                <th className="px-4 py-3.5 font-medium">Tipe</th>
                <th className="px-4 py-3.5 font-medium">Status</th>
                <th className="px-5 py-3.5 text-right font-medium">Detail</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-100">
              {loading && items.length === 0 ? (
                Array.from({ length: 5 }).map((_, i) => (
                  <tr key={i}>
                    <td colSpan={6} className="px-5 py-4">
                      <div className="h-5 animate-pulse rounded bg-surface" />
                    </td>
                  </tr>
                ))
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={6} className="px-5 py-12 text-center text-sm text-muted">
                    Tidak ada karyawan yang cocok dengan kriteria pencarian.
                  </td>
                </tr>
              ) : (
                items.map((emp) => (
                  <tr key={emp.id} className="transition-colors hover:bg-[#fafaf9]">
                    <td className="px-5 py-3.5">
                      <Link href={`/employees/${emp.id}`} className="font-medium text-ink hover:underline">
                        {emp.full_name}
                      </Link>
                      <div className="mt-0.5 flex flex-wrap items-center gap-2 font-mono text-xs text-muted">
                        <span>{emp.employee_code}</span>
                        <span>·</span>
                        <span>{emp.email}</span>
                      </div>
                    </td>
                    <td className="px-4 py-3.5">
                      <p className="text-ink">{emp.position_title ?? "—"}</p>
                      <p className="text-xs text-muted">{emp.department_name ?? "—"}</p>
                    </td>
                    <td className="px-4 py-3.5 text-muted">{emp.office_location_name ?? "—"}</td>
                    <td className="px-4 py-3.5 font-mono text-xs text-ink">
                      {emp.employment_type === "PERMANENT" ? "Tetap" : emp.employment_type ?? "—"}
                    </td>
                    <td className="px-4 py-3.5">
                      <span className={`badge ${EMP_STATUS_STYLE[emp.employment_status] ?? "bg-zinc-100 text-zinc-700"}`}>
                        {EMP_STATUS_LABEL[emp.employment_status] ?? emp.employment_status}
                      </span>
                      {emp.user_status === "PENDING_ACTIVATION" && (
                        <span className="ml-1.5 badge bg-amber-50 text-amber-700">Belum aktivasi</span>
                      )}
                    </td>
                    <td className="px-5 py-3.5 text-right">
                      <Link
                        href={`/employees/${emp.id}`}
                        className="text-sm font-medium text-ink underline-offset-4 hover:underline"
                      >
                        Buka →
                      </Link>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>

        {pages > 1 && (
          <div className="flex items-center justify-between border-t border-zinc-200 px-5 py-3 text-sm">
            <span className="font-mono text-xs text-muted">
              Halaman {page} dari {pages} ({total} karyawan)
            </span>
            <div className="flex gap-2">
              <button className="btn-secondary min-h-9 px-3 text-xs" disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
                Sebelumnya
              </button>
              <button className="btn-secondary min-h-9 px-3 text-xs" disabled={page >= pages} onClick={() => setPage((p) => p + 1)}>
                Berikutnya
              </button>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
