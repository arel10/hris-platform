"use client";

import { useCallback, useEffect, useState } from "react";
import { api, ApiError } from "@/lib/api";
import { useDebouncedValue } from "@/lib/use-debounce";
import { FormError } from "@/components/auth-shell";
import type { Department, OfficeLocation, Position } from "@/lib/types";
import { OrgModals, type OrgModalState } from "./org-modals";

type Tab = "departments" | "positions" | "offices";

const TAB_LABEL: Record<Tab, string> = {
  departments: "Departemen",
  positions: "Jabatan",
  offices: "Lokasi Kantor",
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

  const load = useCallback(async (signal?: AbortSignal) => {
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
  }, [tab, page, debouncedSearch, activeFilter]);

  useEffect(() => {
    const ctrl = new AbortController();
    load(ctrl.signal);
    return () => ctrl.abort();
  }, [load]);

  const loadAllDepts = useCallback(async () => {
    const res = await api<Department[]>("/org/departments?per_page=100");
    setAllDepts(res.data);
  }, []);

  useEffect(() => {
    loadAllDepts().catch(() => {});
  }, [loadAllDepts]);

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

  return (
    <div className="enter-up space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4 border-b border-zinc-200/80 pb-6">
        <div>
          <p className="font-mono text-[13px] text-muted">SDM · Master Organisasi</p>
          <h1 className="mt-1 text-[28px] font-medium leading-tight tracking-[-0.028em] text-ink">
            Struktur Organisasi
          </h1>
          <p className="mt-1.5 text-[15px] text-muted">
            Kelola departemen, jabatan, dan lokasi kantor beserta radius geofence ({total} data).
          </p>
        </div>
        {canManage && (
          <button className="btn-primary" onClick={openAdd}>
            + Tambah {TAB_LABEL[tab]}
          </button>
        )}
      </div>

      {/* Tabs */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="inline-flex rounded-lg border border-zinc-200 bg-surface p-1" role="tablist">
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
              className={`min-h-9 rounded-md px-4 text-sm font-medium transition-colors ${
                tab === t ? "bg-ink text-white" : "text-muted hover:text-ink"
              }`}
            >
              {TAB_LABEL[t]}
            </button>
          ))}
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <input
            className="input w-64"
            placeholder={`Cari kode atau nama ${TAB_LABEL[tab].toLowerCase()}…`}
            value={search}
            onChange={(e) => {
              setSearch(e.target.value);
              setPage(1);
            }}
            aria-label="Cari master organisasi"
          />
          <select
            className="input w-40"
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
        </div>
      </div>

      <FormError message={error} />
      {info && (
        <p className="rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-2.5 text-sm text-emerald-800">
          {info}
        </p>
      )}

      <div className={`card overflow-hidden transition-opacity ${loading ? "opacity-70" : ""}`}>
        <div className="overflow-x-auto">
          {tab === "departments" && (
            <table className="w-full text-left text-sm">
              <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-[12px] text-muted">
                <tr>
                  <th className="px-5 py-3.5 font-medium">Kode</th>
                  <th className="px-4 py-3.5 font-medium">Departemen</th>
                  <th className="px-4 py-3.5 font-medium">Induk</th>
                  <th className="px-4 py-3.5 font-medium">Karyawan</th>
                  <th className="px-4 py-3.5 font-medium">Status</th>
                  {canManage && <th className="px-5 py-3.5 text-right font-medium">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading && depts.length === 0 ? (
                  <SkeletonRows cols={canManage ? 6 : 5} />
                ) : depts.length === 0 ? (
                  <EmptyRow cols={canManage ? 6 : 5} text="Belum ada data departemen." />
                ) : (
                  depts.map((d) => (
                    <tr key={d.id} className="transition-colors hover:bg-[#fafaf9]">
                      <td className="px-5 py-3.5 font-mono text-[13px] font-medium text-ink">{d.code}</td>
                      <td className="px-4 py-3.5 font-medium text-ink">{d.name}</td>
                      <td className="px-4 py-3.5 text-muted">{d.parent_name ?? "—"}</td>
                      <td className="px-4 py-3.5 font-mono text-[13px]">{d.employee_count}</td>
                      <td className="px-4 py-3.5">
                        <StatusPill active={d.is_active} />
                      </td>
                      {canManage && (
                        <td className="px-5 py-3.5 text-right">
                          <button
                            className="text-sm font-medium text-ink underline-offset-4 hover:underline"
                            onClick={() => {
                              setModalErr(null);
                              setModal({ type: "dept", item: d });
                            }}
                          >
                            Ubah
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
            <table className="w-full text-left text-sm">
              <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-[12px] text-muted">
                <tr>
                  <th className="px-5 py-3.5 font-medium">Kode</th>
                  <th className="px-4 py-3.5 font-medium">Jabatan</th>
                  <th className="px-4 py-3.5 font-medium">Grade / Level</th>
                  <th className="px-4 py-3.5 font-medium">Karyawan</th>
                  <th className="px-4 py-3.5 font-medium">Status</th>
                  {canManage && <th className="px-5 py-3.5 text-right font-medium">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading && positions.length === 0 ? (
                  <SkeletonRows cols={canManage ? 6 : 5} />
                ) : positions.length === 0 ? (
                  <EmptyRow cols={canManage ? 6 : 5} text="Belum ada data jabatan." />
                ) : (
                  positions.map((p) => (
                    <tr key={p.id} className="transition-colors hover:bg-[#fafaf9]">
                      <td className="px-5 py-3.5 font-mono text-[13px] font-medium text-ink">{p.code}</td>
                      <td className="px-4 py-3.5 font-medium text-ink">{p.title}</td>
                      <td className="px-4 py-3.5 font-mono text-[13px] text-muted">{p.grade_level || "—"}</td>
                      <td className="px-4 py-3.5 font-mono text-[13px]">{p.employee_count}</td>
                      <td className="px-4 py-3.5">
                        <StatusPill active={p.is_active} />
                      </td>
                      {canManage && (
                        <td className="px-5 py-3.5 text-right">
                          <button
                            className="text-sm font-medium text-ink underline-offset-4 hover:underline"
                            onClick={() => {
                              setModalErr(null);
                              setModal({ type: "pos", item: p });
                            }}
                          >
                            Ubah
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
            <table className="w-full text-left text-sm">
              <thead className="border-b border-zinc-200 bg-[#fafaf9] font-mono text-[12px] text-muted">
                <tr>
                  <th className="px-5 py-3.5 font-medium">Kode</th>
                  <th className="px-4 py-3.5 font-medium">Lokasi</th>
                  <th className="px-4 py-3.5 font-medium">Koordinat</th>
                  <th className="px-4 py-3.5 font-medium">Geofence</th>
                  <th className="px-4 py-3.5 font-medium">Karyawan</th>
                  <th className="px-4 py-3.5 font-medium">Status</th>
                  {canManage && <th className="px-5 py-3.5 text-right font-medium">Aksi</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-zinc-100">
                {loading && offices.length === 0 ? (
                  <SkeletonRows cols={canManage ? 7 : 6} />
                ) : offices.length === 0 ? (
                  <EmptyRow cols={canManage ? 7 : 6} text="Belum ada lokasi kantor." />
                ) : (
                  offices.map((o) => (
                    <tr key={o.id} className="transition-colors hover:bg-[#fafaf9]">
                      <td className="px-5 py-3.5 font-mono text-[13px] font-medium text-ink">{o.code}</td>
                      <td className="px-4 py-3.5">
                        <p className="font-medium text-ink">{o.name}</p>
                        {o.address && <p className="text-xs text-muted">{o.address}</p>}
                      </td>
                      <td className="px-4 py-3.5 font-mono text-[12px] text-muted">
                        {o.latitude.toFixed(5)}, {o.longitude.toFixed(5)}
                        <div className="text-[11px]">{o.timezone}</div>
                      </td>
                      <td className="px-4 py-3.5 font-mono text-[13px]">{o.geofence_radius_meters} m</td>
                      <td className="px-4 py-3.5 font-mono text-[13px]">{o.employee_count}</td>
                      <td className="px-4 py-3.5">
                        <StatusPill active={o.is_active} />
                      </td>
                      {canManage && (
                        <td className="px-5 py-3.5 text-right">
                          <button
                            className="text-sm font-medium text-ink underline-offset-4 hover:underline"
                            onClick={() => {
                              setModalErr(null);
                              setModal({ type: "office", item: o });
                            }}
                          >
                            Ubah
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

        {pages > 1 && (
          <div className="flex items-center justify-between border-t border-zinc-200 px-5 py-3 text-sm">
            <span className="font-mono text-xs text-muted">
              Halaman {page} dari {pages}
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

      <OrgModals
        modal={modal}
        allDepts={allDepts}
        busy={busy}
        error={modalErr}
        onClose={() => setModal({ type: "none" })}
        onSaveDept={(id, body) => save("/org/departments", id, body, "Departemen")}
        onSavePos={(id, body) => save("/org/positions", id, body, "Jabatan")}
        onSaveOffice={(id, body) => save("/org/office-locations", id, body, "Lokasi kantor")}
      />
    </div>
  );
}

function StatusPill({ active }: { active: boolean }) {
  return (
    <span className={`badge ${active ? "bg-emerald-100 text-emerald-800" : "bg-zinc-200 text-zinc-700"}`}>
      {active ? "Aktif" : "Nonaktif"}
    </span>
  );
}

function SkeletonRows({ cols }: { cols: number }) {
  return (
    <>
      {Array.from({ length: 4 }).map((_, i) => (
        <tr key={i}>
          <td colSpan={cols} className="px-5 py-4">
            <div className="h-5 animate-pulse rounded bg-surface" />
          </td>
        </tr>
      ))}
    </>
  );
}

function EmptyRow({ cols, text }: { cols: number; text: string }) {
  return (
    <tr>
      <td colSpan={cols} className="px-5 py-10 text-center text-sm text-muted">
        {text}
      </td>
    </tr>
  );
}
