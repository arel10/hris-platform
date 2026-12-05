"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { Alert, EmptyState, PageHeader, SearchField } from "@/components/ui";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import {
  IconCheck,
  IconKey,
  IconLock,
  IconPlus,
  IconRefresh,
  IconShield,
  IconTrash,
} from "@/components/icons";

interface Perm {
  code: string;
  module: string;
  description: string;
}

interface Role {
  id: string;
  code: string;
  name: string;
  requires_2fa: boolean;
  is_system: boolean;
  user_count: number;
  permissions: { code: string; scope: Scope }[];
}

const SCOPES: Scope[] = ["NONE", "SELF", "DIRECT_REPORTS", "DEPARTMENT", "LIMITED", "ALL"];

const SCOPE_META: Record<
  Scope,
  { short: string; label: string; activeCls: string; dotCls: string }
> = {
  NONE: {
    short: "Nonaktif",
    label: "Tidak ada akses",
    activeCls: "bg-zinc-200 text-zinc-700 font-semibold",
    dotCls: "bg-zinc-300",
  },
  SELF: {
    short: "Diri",
    label: "Diri sendiri",
    activeCls: "bg-ink text-white font-medium",
    dotCls: "bg-ink",
  },
  DIRECT_REPORTS: {
    short: "Tim",
    label: "Bawahan langsung",
    activeCls: "bg-teal-600 text-white font-medium",
    dotCls: "bg-teal-600",
  },
  DEPARTMENT: {
    short: "Dept",
    label: "Satu departemen",
    activeCls: "bg-cyan-700 text-white font-medium",
    dotCls: "bg-cyan-700",
  },
  LIMITED: {
    short: "Terbatas",
    label: "Kolom terbatas",
    activeCls: "bg-amber-600 text-white font-medium",
    dotCls: "bg-amber-500",
  },
  ALL: {
    short: "Semua",
    label: "Seluruh data",
    activeCls: "bg-emerald-600 text-white font-medium",
    dotCls: "bg-emerald-600",
  },
};

const MODULE_META: Record<string, { title: string; subtitle: string }> = {
  employee: { title: "Karyawan", subtitle: "Profil, kontrak, dokumen, rekening, import & export" },
  attendance: { title: "Kehadiran & Lembur", subtitle: "Absensi harian, koreksi, jadwal & SPL" },
  leave: { title: "Cuti & Izin", subtitle: "Jenis cuti, saldo, pengajuan & persetujuan" },
  payroll: { title: "Penggajian", subtitle: "Komponen gaji, periode payroll & slip gaji" },
  report: { title: "Laporan", subtitle: "Dashboard ringkasan, laporan HR & payroll" },
  system: { title: "Organisasi & Sistem", subtitle: "Master organisasi, pengguna, role & audit log" },
};

function sameRole(a: Role | null, b: Role | null): boolean {
  if (!a || !b) return true;
  if (a.name !== b.name || a.requires_2fa !== b.requires_2fa) return false;
  if (a.permissions.length !== b.permissions.length) return false;
  const mapA = new Map(a.permissions.map((p) => [p.code, p.scope]));
  return b.permissions.every((p) => mapA.get(p.code) === p.scope);
}

export function RolesClient() {
  const [roles, setRoles] = useState<Role[]>([]);
  const [perms, setPerms] = useState<Perm[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [activeModule, setActiveModule] = useState<string>("");
  const [draft, setDraft] = useState<Role | null>(null);
  const [query, setQuery] = useState("");
  const [creating, setCreating] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [pendingRoleId, setPendingRoleId] = useState<string | null>(null);
  const [newCode, setNewCode] = useState("");
  const [newName, setNewName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    async (keep?: string, signal?: AbortSignal) => {
      const [r, p] = await Promise.all([
        api<Role[]>("/system/roles", { signal }),
        api<Perm[]>("/system/permissions", { signal }),
      ]);
      setRoles(r.data);
      setPerms(p.data);
      setSelectedId((cur) => keep ?? cur ?? r.data[0]?.id ?? null);
      if (p.data.length > 0) {
        setActiveModule((cur) => cur || p.data[0].module);
      }
    },
    [],
  );

  useEffect(() => {
    const ctrl = new AbortController();
    load(undefined, ctrl.signal).catch((e) => {
      if (e instanceof DOMException && e.name === "AbortError") return;
      setError(e instanceof ApiError ? e.message : "Gagal memuat daftar peran.");
    });
    return () => ctrl.abort();
  }, [load]);

  const original = useMemo(() => roles.find((x) => x.id === selectedId) ?? null, [roles, selectedId]);

  useEffect(() => {
    setDraft(original ? structuredClone(original) : null);
    setSaved(false);
  }, [original]);

  const readonly = draft?.code === "SUPER_ADMIN";
  const dirty = !readonly && !sameRole(original, draft);

  const scopeOf = useCallback(
    (code: string): Scope => {
      if (readonly) return "ALL";
      return draft?.permissions.find((p) => p.code === code)?.scope ?? "NONE";
    },
    [draft, readonly],
  );

  // Daftar semua modul beserta izin-izinnya (untuk tab modul)
  const allModules = useMemo(() => {
    const grouped = new Map<string, Perm[]>();
    perms.forEach((p) => grouped.set(p.module, [...(grouped.get(p.module) ?? []), p]));
    return [...grouped];
  }, [perms]);

  const isSearching = query.trim().length > 0;

  // Baris yang ditampilkan: jika sedang mencari -> lintas semua modul; jika tidak -> hanya modul tab aktif!
  const visiblePerms = useMemo(() => {
    if (isSearching) {
      const q = query.trim().toLowerCase();
      return perms.filter((p) => {
        const meta = MODULE_META[p.module];
        return `${p.code} ${p.description} ${p.module} ${meta?.title ?? ""}`.toLowerCase().includes(q);
      });
    }
    const found = allModules.find(([k]) => k === activeModule);
    return found ? found[1] : (allModules[0]?.[1] ?? []);
  }, [isSearching, query, perms, allModules, activeModule]);

  const totalPerms = perms.length;
  const grantedCount = readonly ? totalPerms : (draft?.permissions.length ?? 0);

  function setScope(code: string, scope: Scope) {
    if (!draft || readonly) return;
    const rest = draft.permissions.filter((p) => p.code !== code);
    setDraft({ ...draft, permissions: scope === "NONE" ? rest : [...rest, { code, scope }] });
    setSaved(false);
  }

  function setModuleBulk(list: Perm[], scope: Scope) {
    if (!draft || readonly) return;
    const codes = new Set(list.map((p) => p.code));
    const rest = draft.permissions.filter((p) => !codes.has(p.code));
    const added = scope === "NONE" ? [] : list.map((p) => ({ code: p.code, scope }));
    setDraft({ ...draft, permissions: [...rest, ...added] });
    setSaved(false);
  }

  async function save() {
    if (!draft) return;
    setBusy(true);
    setError(null);
    setSaved(false);
    try {
      await api(`/system/roles/${draft.id}`, {
        method: "PUT",
        body: {
          name: draft.name,
          requires_2fa: draft.requires_2fa,
          permissions: draft.permissions,
        },
      });
      await load(draft.id);
      setSaved(true);
    } catch (e) {
      setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal menyimpan perubahan peran.");
    } finally {
      setBusy(false);
    }
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const displayName = newName.trim() || newCode.replace(/_/g, " ");
      const { data } = await api<Role>("/system/roles", {
        method: "POST",
        body: { code: newCode, name: displayName, requires_2fa: false, permissions: [] },
      });
      setCreating(false);
      setNewCode("");
      setNewName("");
      await load(data.id);
    } catch (e) {
      setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal membuat peran.");
    } finally {
      setBusy(false);
    }
  }

  async function remove() {
    if (!draft) return;
    setBusy(true);
    setError(null);
    try {
      await api(`/system/roles/${draft.id}`, { method: "DELETE" });
      setConfirmDelete(false);
      setSelectedId(null);
      await load(roles.find((r) => r.id !== draft.id)?.id);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Gagal menghapus peran.");
    } finally {
      setBusy(false);
    }
  }

  const activeModMeta = MODULE_META[activeModule] ?? { title: activeModule, subtitle: "" };

  return (
    <div className="enter-up space-y-5">
      <PageHeader
        eyebrow="Administrasi"
        title="Role & Akses"
        description="Pilih peran lalu pilih tab modul di bawah untuk mengatur izin dengan cepat."
        actions={
          <button
            type="button"
            className="btn-primary btn-sm"
            onClick={() => {
              setError(null);
              setCreating(true);
            }}
          >
            <IconPlus size={15} />
            Peran baru
          </button>
        }
      />

      {error && (
        <Alert tone="danger" title="Terjadi kesalahan" onClose={() => setError(null)}>
          {error}
        </Alert>
      )}
      {saved && (
        <Alert tone="success" title="Perubahan tersimpan" onClose={() => setSaved(false)}>
          Izin untuk <strong>{draft?.name}</strong> telah diperbarui dan dicatat pada Audit Log.
        </Alert>
      )}

      {/* 1. Horizontal Role Switcher */}
      <div
        role="tablist"
        aria-label="Daftar peran"
        className="flex gap-2 overflow-x-auto pb-1"
      >
        {roles.map((r) => {
          const active = r.id === selectedId;
          const count = r.code === "SUPER_ADMIN" ? totalPerms : r.permissions.length;
          return (
            <button
              key={r.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => {
                if (r.id === selectedId) return;
                if (dirty) {
                  setPendingRoleId(r.id);
                } else {
                  setSelectedId(r.id);
                }
              }}
              className={`flex shrink-0 items-center gap-2.5 rounded-xl border px-4 py-2.5 text-left transition-all ${
                active
                  ? "border-ink bg-ink text-white shadow-xs"
                  : "border-line bg-surface text-ink hover:border-line-strong hover:bg-subtle/60"
              }`}
            >
              <span
                className={`h-2 w-2 rounded-full ${
                  r.requires_2fa ? "bg-emerald-400" : active ? "bg-zinc-500" : "bg-zinc-300"
                }`}
                title={r.requires_2fa ? "2FA wajib" : "2FA opsional"}
              />
              <span className="text-[13.5px] font-medium whitespace-nowrap">{r.name}</span>
              <span
                className={`rounded-full px-2 py-0.5 text-[11px] font-medium tabular-nums ${
                  active ? "bg-white/15 text-zinc-200" : "bg-subtle text-muted"
                }`}
              >
                {count}/{totalPerms}
              </span>
            </button>
          );
        })}
      </div>

      {/* 2. Single Compact Workspace Card */}
      {draft ? (
        <section className="card overflow-hidden">
          {/* Top bar: Role settings + actions in one compact row */}
          <div className="flex flex-wrap items-center justify-between gap-4 border-b border-line px-5 py-4">
            <div className="flex flex-wrap items-center gap-3">
              <input
                aria-label="Nama peran"
                className="input h-9 w-52 font-medium"
                disabled={readonly}
                value={draft.name}
                onChange={(e) => {
                  setDraft({ ...draft, name: e.target.value });
                  setSaved(false);
                }}
              />
              <span className="badge-neutral">{draft.code}</span>
              <span className="text-xs text-muted">{draft.user_count} pengguna</span>

              <div className="hidden h-5 w-px bg-line sm:block" />

              <div className="flex items-center gap-2.5">
                <button
                  type="button"
                  role="switch"
                  aria-checked={draft.requires_2fa}
                  aria-label="Wajib 2FA"
                  disabled={readonly}
                  onClick={() => {
                    setDraft({ ...draft, requires_2fa: !draft.requires_2fa });
                    setSaved(false);
                  }}
                  className={`relative inline-flex h-5.5 w-10 shrink-0 items-center rounded-full transition-colors disabled:opacity-50 ${
                    draft.requires_2fa ? "bg-accent" : "bg-zinc-300"
                  }`}
                >
                  <span
                    className={`inline-block h-4 w-4 transform rounded-full bg-white shadow-xs transition-transform ${
                      draft.requires_2fa ? "translate-x-5" : "translate-x-0.5"
                    }`}
                  />
                </button>
                <span className="text-xs font-medium text-ink">Wajib 2FA</span>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              {readonly ? (
                <span className="badge-warning">
                  <IconLock size={12} /> Peran sistem terkunci (akses penuh)
                </span>
              ) : (
                <>
                  {!draft.is_system && draft.user_count === 0 && (
                    <button
                      type="button"
                      className="btn-ghost btn-sm text-red-600 hover:bg-red-50 hover:text-red-700"
                      onClick={() => setConfirmDelete(true)}
                      disabled={busy}
                    >
                      <IconTrash size={14} />
                      Hapus
                    </button>
                  )}
                  {dirty && (
                    <button
                      type="button"
                      className="btn-secondary btn-sm"
                      disabled={busy}
                      onClick={() => setDraft(original ? structuredClone(original) : null)}
                    >
                      <IconRefresh size={14} />
                      Batalkan
                    </button>
                  )}
                  <button
                    type="button"
                    className={dirty ? "btn-accent btn-sm" : "btn-primary btn-sm"}
                    onClick={save}
                    disabled={busy || !dirty}
                  >
                    <IconCheck size={14} />
                    {busy ? "Menyimpan…" : dirty ? "Simpan perubahan" : "Tersimpan"}
                  </button>
                </>
              )}
            </div>
          </div>

          {/* Module Tabs + Search row */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line bg-subtle/40 px-5 py-3">
            <div
              role="tablist"
              aria-label="Pilih modul izin"
              className="flex max-w-full items-center gap-1 overflow-x-auto"
            >
              {allModules.map(([modKey, list]) => {
                const selected = !isSearching && activeModule === modKey;
                const activeCount = list.filter((p) => scopeOf(p.code) !== "NONE").length;
                const title = MODULE_META[modKey]?.title ?? modKey;
                return (
                  <button
                    key={modKey}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => {
                      setQuery("");
                      setActiveModule(modKey);
                    }}
                    className={`inline-flex shrink-0 items-center gap-2 rounded-lg px-3 py-1.5 text-[13px] font-medium transition-colors ${
                      selected
                        ? "bg-surface text-ink shadow-xs ring-1 ring-line"
                        : "text-muted hover:bg-surface/60 hover:text-ink"
                    }`}
                  >
                    <span>{title}</span>
                    <span
                      className={`rounded-full px-1.5 py-0.5 text-[10.5px] tabular-nums ${
                        activeCount > 0
                          ? "bg-emerald-50 text-emerald-700"
                          : "bg-zinc-200/70 text-muted"
                      }`}
                    >
                      {activeCount}/{list.length}
                    </span>
                  </button>
                );
              })}
            </div>

            <SearchField
              value={query}
              onChange={setQuery}
              placeholder="Cari izin di semua modul…"
              label="Cari izin"
              className="w-full sm:w-64"
            />
          </div>

          {/* Active Module Sub-header & Quick Bulk Actions */}
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line/80 bg-white px-5 py-2.5 text-xs">
            <div className="text-muted">
              {isSearching ? (
                <span>
                  Menampilkan <strong className="text-ink">{visiblePerms.length}</strong> izin cocok untuk{" "}
                  <strong className="text-ink">&ldquo;{query}&rdquo;</strong>
                </span>
              ) : (
                <span>
                  <strong className="text-ink">{activeModMeta.title}</strong>
                  {activeModMeta.subtitle ? ` — ${activeModMeta.subtitle}` : ""}
                </span>
              )}
            </div>

            {!readonly && visiblePerms.length > 0 && (
              <div className="flex items-center gap-3">
                <button
                  type="button"
                  onClick={() => setModuleBulk(visiblePerms, "ALL")}
                  className="font-medium text-accent hover:underline underline-offset-4"
                >
                  Aktifkan semua (Semua data)
                </button>
                <span className="text-line-strong">·</span>
                <button
                  type="button"
                  onClick={() => setModuleBulk(visiblePerms, "NONE")}
                  className="font-medium text-muted hover:text-ink hover:underline underline-offset-4"
                >
                  Kosongkan
                </button>
              </div>
            )}
          </div>

          {/* Focused Permission List (only 3-11 items — fits on 1 screen!) */}
          {visiblePerms.length === 0 ? (
            <EmptyState
              icon={<IconKey size={20} />}
              title="Izin tidak ditemukan"
              description="Coba kata kunci lain atau hapus pencarian untuk kembali ke tab modul."
              action={
                isSearching && (
                  <button type="button" className="btn-secondary btn-sm" onClick={() => setQuery("")}>
                    Hapus pencarian
                  </button>
                )
              }
            />
          ) : (
            <ul className="divide-y divide-line/80">
              {visiblePerms.map((p) => {
                const current = scopeOf(p.code);
                const granted = current !== "NONE";
                return (
                  <li
                    key={p.code}
                    className={`flex flex-col gap-2.5 px-5 py-3 transition-colors lg:flex-row lg:items-center lg:justify-between ${
                      granted ? "bg-white" : "bg-canvas/40"
                    }`}
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span
                        className={`h-2 w-2 shrink-0 rounded-full ${SCOPE_META[current].dotCls}`}
                        aria-hidden="true"
                      />
                      <div className="min-w-0">
                        <div className="flex flex-wrap items-center gap-2">
                          <p className={`text-[13.5px] font-medium ${granted ? "text-ink" : "text-muted"}`}>
                            {p.description}
                          </p>
                          {isSearching && (
                            <span className="badge-neutral text-[10.5px]">
                              {MODULE_META[p.module]?.title ?? p.module}
                            </span>
                          )}
                        </div>
                        <p className="text-[11.5px] text-faint">{p.code}</p>
                      </div>
                    </div>

                    {/* 1-click segmented scope selector (desktop) */}
                    <div
                      role="radiogroup"
                      aria-label={`Scope ${p.code}`}
                      className="hidden shrink-0 items-center gap-0.5 rounded-xl border border-line bg-subtle p-0.5 lg:inline-flex"
                    >
                      {SCOPES.map((s) => {
                        const selected = current === s;
                        return (
                          <button
                            key={s}
                            type="button"
                            role="radio"
                            aria-checked={selected}
                            disabled={readonly}
                            title={SCOPE_META[s].label}
                            onClick={() => setScope(p.code, s)}
                            className={`rounded-lg px-2.5 py-1 text-[11.5px] transition-colors disabled:cursor-default ${
                              selected
                                ? SCOPE_META[s].activeCls
                                : "font-medium text-muted hover:bg-white/80 hover:text-ink"
                            }`}
                          >
                            {SCOPE_META[s].short}
                          </button>
                        );
                      })}
                    </div>

                    {/* Mobile / tablet select */}
                    <select
                      aria-label={`Scope ${p.code}`}
                      className="input h-9 w-full text-xs sm:w-56 lg:hidden"
                      disabled={readonly}
                      value={current}
                      onChange={(e) => setScope(p.code, e.target.value as Scope)}
                    >
                      {SCOPES.map((s) => (
                        <option key={s} value={s}>
                          {SCOPE_META[s].short} — {SCOPE_META[s].label}
                        </option>
                      ))}
                    </select>
                  </li>
                );
              })}
            </ul>
          )}

          {/* Compact footer legend */}
          <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line bg-subtle/40 px-5 py-3 text-[11.5px] text-muted">
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1">
              {SCOPES.filter((s) => s !== "NONE").map((s) => (
                <span key={s} className="inline-flex items-center gap-1.5">
                  <span className={`h-2 w-2 rounded-full ${SCOPE_META[s].dotCls}`} />
                  <span>
                    <strong className="font-medium text-ink">{SCOPE_META[s].short}</strong>: {SCOPE_META[s].label}
                  </span>
                </span>
              ))}
            </div>
            <span className="tabular-nums">
              Total aktif: <strong className="text-ink">{grantedCount}/{totalPerms}</strong>
            </span>
          </div>
        </section>
      ) : (
        <div className="card p-8">
          <EmptyState
            icon={<IconShield size={22} />}
            title="Pilih peran"
            description="Pilih peran di atas untuk melihat dan mengatur izin akses."
          />
        </div>
      )}

      {/* Create role modal */}
      <Modal
        open={creating}
        icon={<IconPlus size={18} />}
        eyebrow="Peran Baru"
        title="Buat peran kustom"
        description="Gunakan kode huruf kapital dan garis bawah. Setelah dibuat, pilih izin per modul."
        onClose={() => !busy && setCreating(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setCreating(false)}>
              Batal
            </button>
            <button type="submit" form="role-create-form" className="btn-primary" disabled={busy || !newCode}>
              {busy ? "Membuat…" : "Buat peran"}
            </button>
          </>
        }
      >
        <form id="role-create-form" onSubmit={create} className="space-y-4">
          <div>
            <label className="label" htmlFor="rc">
              Kode peran <span className="text-red-500">*</span>
            </label>
            <input
              id="rc"
              className="input uppercase"
              placeholder="HR_SUPERVISOR"
              required
              pattern="[A-Z][A-Z0-9_]{1,49}"
              value={newCode}
              onChange={(e) => setNewCode(e.target.value.toUpperCase())}
              autoFocus
            />
          </div>
          <div>
            <label className="label" htmlFor="rn-new">
              Nama tampilan (opsional)
            </label>
            <input
              id="rn-new"
              className="input"
              placeholder="HR Supervisor"
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
            />
          </div>
          <FormError message={error} />
        </form>
      </Modal>

      {/* Delete role modal */}
      <Modal
        open={confirmDelete && !!draft}
        size="sm"
        icon={<IconTrash size={18} />}
        eyebrow="Konfirmasi"
        title="Hapus peran?"
        description={
          draft
            ? `Peran ${draft.name} (${draft.code}) akan dihapus permanen. Aksi ini dicatat di Audit Log.`
            : undefined
        }
        onClose={() => !busy && setConfirmDelete(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setConfirmDelete(false)}>
              Batal
            </button>
            <button type="button" className="btn-danger" disabled={busy} onClick={remove}>
              {busy ? "Menghapus…" : "Ya, hapus peran"}
            </button>
          </>
        }
      >
        <div className="rounded-xl border border-red-200 bg-red-50 px-4 py-3 text-[13px] leading-relaxed text-red-800">
          Peran hanya dapat dihapus bila tidak ada pengguna yang memakainya. Tindakan ini tidak dapat dibatalkan.
        </div>
        <div className="mt-4">
          <FormError message={error} />
        </div>
      </Modal>

      {/* Discard unsaved edits modal */}
      <Modal
        open={pendingRoleId !== null}
        size="sm"
        icon={<IconRefresh size={18} />}
        eyebrow="Perubahan belum disimpan"
        title="Buang perubahan peran ini?"
        description="Anda memiliki perubahan izin yang belum disimpan. Pindah peran akan membuang perubahan tersebut."
        onClose={() => setPendingRoleId(null)}
        footer={
          <>
            <button type="button" className="btn-secondary" onClick={() => setPendingRoleId(null)}>
              Tetap di sini
            </button>
            <button
              type="button"
              className="btn-danger"
              onClick={() => {
                if (pendingRoleId) setSelectedId(pendingRoleId);
                setPendingRoleId(null);
              }}
            >
              Buang &amp; pindah
            </button>
          </>
        }
      >
        <p className="text-[13px] leading-relaxed text-muted">
          Klik <strong>Simpan perubahan</strong> terlebih dahulu bila Anda ingin menyimpan konfigurasi izin saat ini.
        </p>
      </Modal>
    </div>
  );
}
