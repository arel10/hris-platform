"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import { Alert, EmptyState, PageHeader, Pagination, StatusBadge, TableSkeleton } from "@/components/ui";
import { IconBuilding, IconPencil, IconPlus, IconRefresh, IconSearch } from "@/components/icons";
import type { Department, OfficeLocation, Position } from "@/lib/types";
import { OrgModals, type OrgModalState } from "./org-modals";

type Tab = "departments" | "positions" | "offices";

const TAB_LABEL: Record<Tab, string> = {
  departments: "Departemen",
  positions: "Jabatan",
  offices: "Lokasi Kantor",
};

const TAB_DESCRIPTION: Record<Tab, string> = {
  departments: "Struktur divisi dan sub-divisi perusahaan.",
  positions: "Daftar jabatan beserta grade dan level.",
  offices: "Lokasi kerja beserta koordinat dan radius geofence.",
};

export function OrgClient({ canManage }: { canManage: boolean }) {
  const [tab, setTab] = useState<Tab>("departments");
  const [search, setSearch] = useState("");
  const debouncedSearch = useDebouncedValue(search, 250);
  const [activeFilter, setActiveFilter] = useState("");
  const [page, setPage] = useState(1);
  const [pages, setPages] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);

  const [depts, setDepts] = useState<Department[]>([]);
  const [allDepts, setAllDepts] = useState<Department[]>([]);
  const [positions, setPositions] = useState<Position[]>([]);
  const [offices, setOffices] = useState<OfficeLocation[]>([]);

  const [modal, setModal] = useState<OrgModalState>({ type: "none" });
  const [error, setError] = useState<string | null>(null);
  const [modalErr, setModalErr] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    async (signal?: AbortSignal) => {
      const q = new URLSearchParams({ page: String(page), per_page: "20" });
      if (debouncedSearch.trim()) q.set("q", debouncedSearch.trim());
      if (activeFilter) q.set("active", activeFilter);
      setLoading(true);
      try {
        if (tab === "departments") {
          const res = await api<Department[]>(`/org/departments?${q}`, { signal });
          setDepts(res.data);
          setPages(Number(res.meta.total_pages) || 1);
          setTotal(Number(res.meta.total_items) || res.data.length);
        } else if (tab === "positions") {
          const res = await api<Position[]>(`/org/positions?${q}`, { signal });
          setPositions(res.data);
          setPages(Number(res.meta.total_pages) || 1);
          setTotal(Number(res.meta.total_items) || res.data.length);
        } else {
          const res = await api<OfficeLocation[]>(`/org/office-locations?${q}`, { signal });
          setOffices(res.data);
          setPages(Number(res.meta.total_pages) || 1);
          setTotal(Number(res.meta.total_items) || res.data.length);
        }
        setError(null);
      } catch (e) {
        if (e instanceof DOMException && e.name === "AbortError") return;
        setError(e instanceof ApiError ? e.message : "Gagal memuat data organisasi.");
      } finally {
        if (!signal?.aborted) setLoading(false);
      }
    },
    [tab, page, debouncedSearch, activeFilter],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  const loadAllDepts = useCallback(async (signal?: AbortSignal) => {
    const res = await api<Department[]>("/org/departments?per_page=100", { signal });
    setAllDepts(res.data);
  }, []);

  useEffect(() => {
    if (!canManage) return;
    const ctrl = new AbortController();
    loadAllDepts(ctrl.signal).catch(() => {});
    return () => ctrl.abort();
  }, [canManage, loadAllDepts]);

  function openAdd() {
    setModalErr(null);
    if (tab === "departments") setModal({ type: "dept", item: null });
    else if (tab === "positions") setModal({ type: "pos", item: null });
    else setModal({ type: "office", item: null });
  }

  async function save(endpoint: string, id: string | null, body: Record<string, unknown>, label: string) {
    setBusy(true);
    setModalErr(null);
    setInfo(null);
    try {
      await api(id ? `${endpoint}/${id}` : endpoint, { method: id ? "PATCH" : "POST", body });
      setModal({ type: "none" });
      setInfo(`${label} berhasil ${id ? "diperbarui" : "ditambahkan"}.`);
      await load();
      if (endpoint === "/org/departments") await loadAllDepts();
    } catch (e) {
      setModalErr(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal menyimpan data.");
    } finally {
      setBusy(false);
    }
  }

  const hasFilter = Boolean(search || activeFilter);
  const currentRows = tab === "departments" ? depts : tab === "positions" ? positions : offices;

  return (
    <div className="enter-up space-y-6">
      <PageHeader
        eyebrow="Manajemen SDM"
        title="Struktur Organisasi"
        description={
          <>
            Kelola departemen, jabatan, dan lokasi kantor beserta radius geofence.{" "}
            <span className="font-medium text-ink">{total} data</span> pada tab aktif.
          </>
        }
        actions={
          canManage ? (
            <button type="button" className="btn-primary btn-sm" onClick={openAdd}>
              <IconPlus size={15} />
              Tambah {TAB_LABEL[tab].toLowerCase()}
            </button>
          ) : undefined
        }
      />

      {info && <Alert tone="success" title="Berhasil disimpan" onClose={() => setInfo(null)}>{info}</Alert>}
      {error && <Alert tone="danger" title="Gagal memuat data" onClose={() => setError(null)}>{error}</Alert>}

      <section className="card p-4 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex flex-wrap rounded-lg border border-line bg-subtle p-1" role="tablist" aria-label="Kategori master organisasi">
            {(Object.keys(TAB_LABEL) as Tab[]).map((t) => (
              <button
                key={t}
                type="button"
                role="tab"
                aria-selected={tab === t}
                onClick={() => {
                  setTab(t);
                  setPage(1);
                  setInfo(null);
                }}
                className={`tab-btn ${tab === t ? "tab-btn-active" : ""}`}
              >
                <IconBuilding size={15} />
                {TAB_LABEL[t]}
              </button>
            ))}
          </div>

          <div className="flex flex-1 flex-wrap items-center justify-end gap-2">
            <div className="relative w-full max-w-xs">
              <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-faint">
                <IconSearch size={16} />
              </span>
              <input
                className="input pl-9"
                placeholder={`Cari kode atau nama ${TAB_LABEL[tab].toLowerCase()}…`}
                value={search}
                onChange={(e) => {
                  setSearch(e.target.value);
                  setPage(1);
                }}
                aria-label="Cari master organisasi"
              />
            </div>
            <select
              className="input w-36"
              value={activeFilter}
              onChange={(e) => {
                setActiveFilter(e.target.value);
                setPage(1);
              }}
              aria-label="Filter status aktif"
            >
              <option value="">Semua status</option>
              <option value="true">Aktif</option>
              <option value="false">Nonaktif</option>
            </select>
            {hasFilter && (
              <button
                type="button"
                className="btn-ghost btn-sm text-brand hover:bg-brand-soft"
                onClick={() => {
                  setSearch("");
                  setActiveFilter("");
                  setPage(1);
                }}
              >
                <IconRefresh size={14} />
                Reset
              </button>
            )}
          </div>
        </div>
        <p className="mt-3 border-t border-line pt-3 text-xs text-muted">{TAB_DESCRIPTION[tab]}</p>
      </section>

      <section className={`table-shell transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="flex items-center justify-between gap-3 border-b border-line px-4 py-3">
          <div className="flex items-center gap-2">
            <span className="text-[13px] font-medium text-ink">{TAB_LABEL[tab]}</span>
            <span className="badge-neutral">{total} data</span>
          </div>
          <span className="text-[11px] text-muted">Kode bersifat permanen setelah dibuat</span>
        </div>

        <div className="overflow-x-auto">
          {tab === "departments" && (
            <table className="table-stack w-full min-w-[760px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Kode</th>
                  <th className="th-cell">Departemen</th>
                  <th className="th-cell">Induk</th>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Status</th>
                  {canManage && <th className="th-cell text-right">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && depts.length === 0 ? (
                  <TableSkeleton cols={canManage ? 6 : 5} rows={4} />
                ) : depts.length === 0 ? (
                  <tr>
                    <td colSpan={canManage ? 6 : 5} className="table-stack-plain">
                      <EmptyState icon={<IconBuilding size={22} />} title="Belum ada data departemen" description="Tambahkan departemen pertama untuk mulai menyusun organisasi." />
                    </td>
                  </tr>
                ) : (
                  depts.map((d) => (
                    <tr key={d.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Kode">
                        <span className="badge-neutral font-mono text-[11px]">{d.code}</span>
                      </td>
                      <td className="td-cell" data-label="Departemen">
                        <p className="font-medium text-ink">{d.name}</p>
                      </td>
                      <td className="td-cell text-muted" data-label="Induk">{d.parent_name ?? "—"}</td>
                      <td className="td-cell font-mono tabular-nums" data-label="Karyawan">{d.employee_count}</td>
                      <td className="td-cell" data-label="Status"><StatusBadge tone={d.is_active ? "success" : "neutral"} dot>{d.is_active ? "Aktif" : "Nonaktif"}</StatusBadge></td>
                      {canManage && (
                        <td className="td-cell text-right" data-label="Aksi">
                          <button
                            type="button"
                            className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                            onClick={() => {
                              setModalErr(null);
                              setModal({ type: "dept", item: d });
                            }}
                          >
                            <IconPencil size={13} /> Ubah
                          </button>
                        </td>
                      )}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}

          {tab === "positions" && (
            <table className="table-stack w-full min-w-[740px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Kode</th>
                  <th className="th-cell">Jabatan</th>
                  <th className="th-cell">Grade / level</th>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Status</th>
                  {canManage && <th className="th-cell text-right">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && positions.length === 0 ? (
                  <TableSkeleton cols={canManage ? 6 : 5} rows={4} />
                ) : positions.length === 0 ? (
                  <tr>
                    <td colSpan={canManage ? 6 : 5} className="table-stack-plain">
                      <EmptyState icon={<IconBuilding size={22} />} title="Belum ada data jabatan" description="Tambahkan jabatan agar karyawan dapat ditempatkan pada struktur yang tepat." />
                    </td>
                  </tr>
                ) : (
                  positions.map((p) => (
                    <tr key={p.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Kode"><span className="badge-neutral font-mono text-[11px]">{p.code}</span></td>
                      <td className="td-cell" data-label="Jabatan"><p className="font-medium text-ink">{p.title}</p></td>
                      <td className="td-cell font-mono text-muted" data-label="Grade / level">{p.grade_level || "—"}</td>
                      <td className="td-cell font-mono tabular-nums" data-label="Karyawan">{p.employee_count}</td>
                      <td className="td-cell" data-label="Status"><StatusBadge tone={p.is_active ? "success" : "neutral"} dot>{p.is_active ? "Aktif" : "Nonaktif"}</StatusBadge></td>
                      {canManage && (
                        <td className="td-cell text-right" data-label="Aksi">
                          <button
                            type="button"
                            className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                            onClick={() => {
                              setModalErr(null);
                              setModal({ type: "pos", item: p });
                            }}
                          >
                            <IconPencil size={13} /> Ubah
                          </button>
                        </td>
                      )}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}

          {tab === "offices" && (
            <table className="table-stack w-full min-w-[820px] text-left max-md:min-w-0">
              <thead className="border-b border-line bg-subtle">
                <tr>
                  <th className="th-cell">Kode</th>
                  <th className="th-cell">Lokasi</th>
                  <th className="th-cell">Koordinat</th>
                  <th className="th-cell">Geofence</th>
                  <th className="th-cell">Karyawan</th>
                  <th className="th-cell">Status</th>
                  {canManage && <th className="th-cell text-right">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-line/80">
                {loading && offices.length === 0 ? (
                  <TableSkeleton cols={canManage ? 7 : 6} rows={4} />
                ) : offices.length === 0 ? (
                  <tr>
                    <td colSpan={canManage ? 7 : 6} className="table-stack-plain">
                      <EmptyState icon={<IconBuilding size={22} />} title="Belum ada lokasi kantor" description="Tambahkan lokasi dan radius geofence untuk validasi absensi berbasis GPS." />
                    </td>
                  </tr>
                ) : (
                  offices.map((o) => (
                    <tr key={o.id} className="transition-colors hover:bg-subtle/50">
                      <td className="td-cell" data-label="Kode"><span className="badge-neutral font-mono text-[11px]">{o.code}</span></td>
                      <td className="td-cell" data-label="Lokasi">
                        <p className="font-medium text-ink">{o.name}</p>
                        {o.address && <p className="mt-0.5 text-xs text-muted">{o.address}</p>}
                      </td>
                      <td className="td-cell font-mono text-[12px] text-muted" data-label="Koordinat">
                        {o.latitude.toFixed(5)}, {o.longitude.toFixed(5)}
                        <div className="text-[10px] text-faint">{o.timezone}</div>
                      </td>
                      <td className="td-cell font-mono tabular-nums" data-label="Geofence">{o.geofence_radius_meters} m</td>
                      <td className="td-cell font-mono tabular-nums" data-label="Karyawan">{o.employee_count}</td>
                      <td className="td-cell" data-label="Status"><StatusBadge tone={o.is_active ? "success" : "neutral"} dot>{o.is_active ? "Aktif" : "Nonaktif"}</StatusBadge></td>
                      {canManage && (
                        <td className="td-cell text-right" data-label="Aksi">
                          <button
                            type="button"
                            className="inline-flex items-center gap-1 text-xs font-medium text-brand hover:underline underline-offset-4"
                            onClick={() => {
                              setModalErr(null);
                              setModal({ type: "office", item: o });
                            }}
                          >
                            <IconPencil size={13} /> Ubah
                          </button>
                        </td>
                      )}
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          )}
        </div>

        {currentRows.length > 0 || loading ? (
          <Pagination page={page} pages={pages} total={total} label={TAB_LABEL[tab].toLowerCase()} onPrev={() => setPage((p) => p - 1)} onNext={() => setPage((p) => p + 1)} />
        ) : null}
      </section>

      <OrgModals
        modal={modal}
        allDepts={allDepts}
        busy={busy}
        error={modalErr}
        onClose={() => !busy && setModal({ type: "none" })}
        onSaveDept={(id, body) => save("/org/departments", id, body, "Departemen")}
        onSavePos={(id, body) => save("/org/positions", id, body, "Jabatan")}
        onSaveOffice={(id, body) => save("/org/office-locations", id, body, "Lokasi kantor")}
      />
    </div>
  );
}
