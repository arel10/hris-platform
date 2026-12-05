"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { api, ApiError, type Scope } from "@/lib/api";
import { FormError } from "@/components/auth-shell";
import { Modal } from "@/components/modal";

interface Perm { code: string; module: string; description: string }
interface Role {
  id: string; code: string; name: string; requires_2fa: boolean; is_system: boolean; user_count: number;
  permissions: { code: string; scope: Scope }[];
}

const SCOPES: Scope[] = ["NONE", "SELF", "DIRECT_REPORTS", "DEPARTMENT", "LIMITED", "ALL"];

export function RolesClient() {
  const [roles, setRoles] = useState<Role[]>([]);
  const [perms, setPerms] = useState<Perm[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [draft, setDraft] = useState<Role | null>(null);
  const [creating, setCreating] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [newCode, setNewCode] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async (keep?: string) => {
    const [r, p] = await Promise.all([api<Role[]>("/system/roles"), api<Perm[]>("/system/permissions")]);
    setRoles(r.data);
    setPerms(p.data);
    const id = keep ?? selectedId ?? r.data[0]?.id ?? null;
    setSelectedId(id);
  }, [selectedId]);

  useEffect(() => { load().catch((e) => setError(e.message)); }, []); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    const r = roles.find((x) => x.id === selectedId);
    setDraft(r ? structuredClone(r) : null);
    setSaved(false);
  }, [selectedId, roles]);

  const modules = useMemo(() => {
    const m = new Map<string, Perm[]>();
    perms.forEach((p) => m.set(p.module, [...(m.get(p.module) ?? []), p]));
    return [...m];
  }, [perms]);

  const readonly = draft?.code === "SUPER_ADMIN";
  const scopeOf = (code: string): Scope => draft?.permissions.find((p) => p.code === code)?.scope ?? "NONE";

  function setScope(code: string, scope: Scope) {
    if (!draft) return;
    const rest = draft.permissions.filter((p) => p.code !== code);
    setDraft({ ...draft, permissions: scope === "NONE" ? rest : [...rest, { code, scope }] });
    setSaved(false);
  }

  async function save() {
    if (!draft) return;
    setBusy(true); setError(null); setSaved(false);
    try {
      await api(`/system/roles/${draft.id}`, { method: "PUT", body: {
        name: draft.name, requires_2fa: draft.requires_2fa, permissions: draft.permissions } });
      await load(draft.id);
      setSaved(true);
    } catch (e) { setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal menyimpan."); }
    finally { setBusy(false); }
  }

  async function create(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setError(null);
    try {
      const { data } = await api<Role>("/system/roles", { method: "POST", body: {
        code: newCode, name: newCode.replace(/_/g, " "), requires_2fa: false, permissions: [] } });
      setCreating(false); setNewCode("");
      await load(data.id);
    } catch (e) { setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal membuat role."); }
    finally { setBusy(false); }
  }

  async function remove() {
    if (!draft) return;
    setBusy(true); setError(null);
    try {
      await api(`/system/roles/${draft.id}`, { method: "DELETE" });
      setConfirmDelete(false);
      setSelectedId(null);
      await load(roles.find((r) => r.id !== draft.id)?.id);
    } catch (e) { setError(e instanceof ApiError ? e.message : "Gagal menghapus."); }
    finally { setBusy(false); }
  }

  return (
    <div className="space-y-6">
      <div className="flex items-end justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">Role & Permission</h1>
          <p className="text-sm text-zinc-600">Atur matriks permission dan access scope per role. Perubahan berlaku pada request berikutnya dan dicatat di audit log.</p>
        </div>
        <button className="btn-secondary" onClick={() => setCreating((v) => !v)}>Role baru</button>
      </div>

      {creating && (
        <form onSubmit={create} className="card flex flex-wrap items-end gap-3 p-4">
          <div className="min-w-56 flex-1">
            <label className="label" htmlFor="rc">Kode role</label>
            <input id="rc" className="input font-mono" placeholder="HR_SUPERVISOR" required pattern="[A-Z][A-Z0-9_]{1,49}"
              value={newCode} onChange={(e) => setNewCode(e.target.value.toUpperCase())} />
          </div>
          <button className="btn-primary" disabled={busy}>Buat</button>
        </form>
      )}

      <FormError message={error} />

      <div className="grid gap-6 lg:grid-cols-[16rem_1fr]">
        <ul className="card divide-y divide-zinc-100 self-start">
          {roles.map((r) => (
            <li key={r.id}>
              <button onClick={() => setSelectedId(r.id)}
                className={`flex w-full items-center justify-between px-4 py-3 text-left text-sm ${r.id === selectedId ? "bg-brand-50 font-medium text-brand-700" : "hover:bg-zinc-50"}`}>
                <span>
                  {r.name}
                  <span className="block text-xs font-normal text-zinc-500">{r.code}</span>
                </span>
                <span className="badge bg-zinc-100 text-zinc-600">{r.user_count} user</span>
              </button>
            </li>
          ))}
        </ul>

        {draft && (
          <section className="card p-5">
            <div className="flex flex-wrap items-end gap-4">
              <div className="min-w-56 flex-1">
                <label className="label" htmlFor="rn">Nama role</label>
                <input id="rn" className="input" disabled={readonly} value={draft.name}
                  onChange={(e) => setDraft({ ...draft, name: e.target.value })} />
              </div>
              <label className="flex items-center gap-2 pb-2 text-sm">
                <input type="checkbox" disabled={readonly} checked={draft.requires_2fa}
                  onChange={(e) => setDraft({ ...draft, requires_2fa: e.target.checked })} />
                Wajib 2FA
              </label>
            </div>
            {readonly && <p className="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-sm text-amber-800">Super Admin selalu memiliki seluruh permission (ALL) dan tidak dapat diubah.</p>}

            <div className="mt-5 space-y-6">
              {modules.map(([module, list]) => (
                <div key={module}>
                  <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-zinc-500">{module}</h3>
                  <ul className="divide-y divide-zinc-100 rounded-lg border border-zinc-200">
                    {list.map((p) => (
                      <li key={p.code} className="flex items-center justify-between gap-3 px-3 py-2">
                        <div className="min-w-0">
                          <p className="truncate font-mono text-sm">{p.code}</p>
                          <p className="truncate text-xs text-zinc-500">{p.description}</p>
                        </div>
                        <select aria-label={`Scope ${p.code}`} className="input w-44 shrink-0" disabled={readonly}
                          value={readonly ? "ALL" : scopeOf(p.code)} onChange={(e) => setScope(p.code, e.target.value as Scope)}>
                          {SCOPES.map((s) => <option key={s} value={s}>{s}</option>)}
                        </select>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>

            {!readonly && (
              <div className="sticky bottom-0 mt-5 flex items-center gap-3 border-t border-zinc-200 bg-white pt-4">
                <button className="btn-primary" onClick={save} disabled={busy}>{busy ? "Menyimpan…" : "Simpan perubahan"}</button>
                {!draft.is_system && draft.user_count === 0 && (
                  <button className="btn-danger" onClick={() => setConfirmDelete(true)} disabled={busy}>Hapus role</button>
                )}
                {saved && <span className="text-sm text-emerald-700">Tersimpan.</span>}
              </div>
            )}
          </section>
        )}
      </div>

      <Modal
        open={confirmDelete && !!draft}
        title="Hapus Role"
        description={draft ? `Role ${draft.name} (${draft.code}) akan dihapus permanen. Aksi ini dicatat di audit log.` : undefined}
        onClose={() => !busy && setConfirmDelete(false)}
      >
        <div className="flex justify-end gap-2">
          <button type="button" className="btn-secondary" disabled={busy} onClick={() => setConfirmDelete(false)}>
            Batal
          </button>
          <button type="button" className="btn-danger" disabled={busy} onClick={remove}>
            {busy ? "Menghapus…" : "Hapus role"}
          </button>
        </div>
      </Modal>
    </div>
  );
}
