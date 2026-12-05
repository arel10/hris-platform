"use client";

import { useEffect, useState } from "react";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import { OsmLocationPicker } from "@/components/osm-location-picker";
import { IconBriefcase, IconBuilding, IconMapPin } from "@/components/icons";
import type { Department, OfficeLocation, Position } from "@/lib/types";

const TIMEZONES = [
  { value: "Asia/Jakarta", label: "WIB — Asia/Jakarta" },
  { value: "Asia/Makassar", label: "WITA — Asia/Makassar" },
  { value: "Asia/Jayapura", label: "WIT — Asia/Jayapura" },
  { value: "UTC", label: "UTC" },
];

const RADIUS_PRESETS = [
  { value: 50, label: "50 m" },
  { value: 100, label: "100 m" },
  { value: 250, label: "250 m" },
  { value: 500, label: "500 m" },
  { value: 1000, label: "1 km" },
];

export type OrgModalState =
  | { type: "none" }
  | { type: "dept"; item: Department | null }
  | { type: "pos"; item: Position | null }
  | { type: "office"; item: OfficeLocation | null };

interface OrgModalsProps {
  modal: OrgModalState;
  allDepts: Department[];
  busy: boolean;
  error: string | null;
  onClose: () => void;
  onSaveDept: (id: string | null, body: Record<string, unknown>) => Promise<void>;
  onSavePos: (id: string | null, body: Record<string, unknown>) => Promise<void>;
  onSaveOffice: (id: string | null, body: Record<string, unknown>) => Promise<void>;
}

export function OrgModals({
  modal,
  allDepts,
  busy,
  error,
  onClose,
  onSaveDept,
  onSavePos,
  onSaveOffice,
}: OrgModalsProps) {
  const [dept, setDept] = useState({ code: "", name: "", parent_department_id: "", is_active: true });
  const [pos, setPos] = useState({ code: "", title: "", grade_level: "", is_active: true });
  const [office, setOffice] = useState({
    code: "",
    name: "",
    address: "",
    latitude: "-6.2088",
    longitude: "106.8456",
    geofence_radius_meters: "100",
    timezone: "Asia/Jakarta",
    is_active: true,
  });
  const [showManualCoords, setShowManualCoords] = useState(false);

  useEffect(() => {
    if (modal.type === "dept") {
      setDept(
        modal.item
          ? {
              code: modal.item.code,
              name: modal.item.name,
              parent_department_id: modal.item.parent_department_id ?? "",
              is_active: modal.item.is_active,
            }
          : { code: "", name: "", parent_department_id: "", is_active: true },
      );
    } else if (modal.type === "pos") {
      setPos(
        modal.item
          ? {
              code: modal.item.code,
              title: modal.item.title,
              grade_level: modal.item.grade_level,
              is_active: modal.item.is_active,
            }
          : { code: "", title: "", grade_level: "", is_active: true },
      );
    } else if (modal.type === "office") {
      setShowManualCoords(false);
      setOffice(
        modal.item
          ? {
              code: modal.item.code,
              name: modal.item.name,
              address: modal.item.address,
              latitude: String(modal.item.latitude),
              longitude: String(modal.item.longitude),
              geofence_radius_meters: String(modal.item.geofence_radius_meters),
              timezone: modal.item.timezone,
              is_active: modal.item.is_active,
            }
          : {
              code: "",
              name: "",
              address: "",
              latitude: "-6.2088",
              longitude: "106.8456",
              geofence_radius_meters: "100",
              timezone: "Asia/Jakarta",
              is_active: true,
            },
      );
    }
  }, [modal]);

  return (
    <>
      <Modal
        open={modal.type === "dept"}
        title={modal.type === "dept" && modal.item ? "Ubah departemen" : "Tambah departemen"}
        description="Kode bersifat permanen setelah dibuat. Pilih departemen induk bila termasuk sub-divisi."
        icon={<IconBuilding size={17} />}
        onClose={() => !busy && onClose()}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={onClose}>
              Batal
            </button>
            <button type="submit" form="dept-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan departemen"}
            </button>
          </>
        }
      >
        <form
          id="dept-form"
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            const id = modal.type === "dept" ? (modal.item?.id ?? null) : null;
            onSaveDept(id, {
              code: dept.code,
              name: dept.name,
              parent_department_id: dept.parent_department_id || null,
              is_active: dept.is_active,
            });
          }}
        >
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="dept-code">Kode *</label>
              <input
                id="dept-code"
                className="input font-mono uppercase"
                required
                disabled={modal.type === "dept" && !!modal.item}
                placeholder="ENG"
                value={dept.code}
                onChange={(e) => setDept({ ...dept, code: e.target.value.toUpperCase() })}
              />
              {modal.type === "dept" && !!modal.item && <p className="field-hint">Kode tidak dapat diubah.</p>}
            </div>
            <div>
              <label className="label" htmlFor="dept-name">Nama departemen *</label>
              <input
                id="dept-name"
                className="input"
                required
                placeholder="Engineering"
                value={dept.name}
                onChange={(e) => setDept({ ...dept, name: e.target.value })}
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="dept-parent">Departemen induk (opsional)</label>
            <select
              id="dept-parent"
              className="input"
              value={dept.parent_department_id}
              onChange={(e) => setDept({ ...dept, parent_department_id: e.target.value })}
            >
              <option value="">— Tanpa induk —</option>
              {allDepts
                .filter((d) => !(modal.type === "dept" && modal.item && d.id === modal.item.id))
                .map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.code} · {d.name}
                  </option>
                ))}
            </select>
          </div>
          {modal.type === "dept" && modal.item && (
            <label className="flex items-center gap-2.5 text-sm text-ink">
              <input
                type="checkbox"
                checked={dept.is_active}
                onChange={(e) => setDept({ ...dept, is_active: e.target.checked })}
                className="h-4 w-4 accent-brand"
              />
              <span>Departemen aktif</span>
            </label>
          )}
          <FormError message={error} />
        </form>
      </Modal>

      <Modal
        open={modal.type === "pos"}
        title={modal.type === "pos" && modal.item ? "Ubah jabatan" : "Tambah jabatan"}
        description="Gunakan kode singkat konsisten untuk memudahkan impor massal Excel."
        icon={<IconBriefcase size={17} />}
        onClose={() => !busy && onClose()}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={onClose}>
              Batal
            </button>
            <button type="submit" form="pos-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan jabatan"}
            </button>
          </>
        }
      >
        <form
          id="pos-form"
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            const id = modal.type === "pos" ? (modal.item?.id ?? null) : null;
            onSavePos(id, {
              code: pos.code,
              title: pos.title,
              grade_level: pos.grade_level,
              is_active: pos.is_active,
            });
          }}
        >
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="pos-code">Kode *</label>
              <input
                id="pos-code"
                className="input font-mono uppercase"
                required
                disabled={modal.type === "pos" && !!modal.item}
                placeholder="SWE"
                value={pos.code}
                onChange={(e) => setPos({ ...pos, code: e.target.value.toUpperCase() })}
              />
              {modal.type === "pos" && !!modal.item && <p className="field-hint">Kode tidak dapat diubah.</p>}
            </div>
            <div>
              <label className="label" htmlFor="pos-grade">Grade / level (opsional)</label>
              <input
                id="pos-grade"
                className="input font-mono"
                placeholder="IC3 / M1"
                value={pos.grade_level}
                onChange={(e) => setPos({ ...pos, grade_level: e.target.value })}
              />
            </div>
          </div>
          <div>
            <label className="label" htmlFor="pos-title">Nama jabatan *</label>
            <input
              id="pos-title"
              className="input"
              required
              placeholder="Software Engineer"
              value={pos.title}
              onChange={(e) => setPos({ ...pos, title: e.target.value })}
            />
          </div>
          {modal.type === "pos" && modal.item && (
            <label className="flex items-center gap-2.5 text-sm text-ink">
              <input
                type="checkbox"
                checked={pos.is_active}
                onChange={(e) => setPos({ ...pos, is_active: e.target.checked })}
                className="h-4 w-4 accent-brand"
              />
              <span>Jabatan aktif</span>
            </label>
          )}
          <FormError message={error} />
        </form>
      </Modal>

      <Modal
        open={modal.type === "office"}
        size="2xl"
        title={modal.type === "office" && modal.item ? "Ubah lokasi kantor" : "Tambah lokasi kantor"}
        description="Lengkapi informasi kantor di sebelah kiri dan tentukan titik koordinat geofence pada peta di sebelah kanan."
        icon={<IconMapPin size={17} />}
        onClose={() => !busy && onClose()}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={onClose}>
              Batal
            </button>
            <button type="submit" form="office-form" className="btn-primary" disabled={busy}>
              {busy ? "Menyimpan…" : "Simpan lokasi"}
            </button>
          </>
        }
      >
        <form
          id="office-form"
          className="grid gap-5 md:grid-cols-12 md:items-start"
          onSubmit={(e) => {
            e.preventDefault();
            const id = modal.type === "office" ? (modal.item?.id ?? null) : null;
            onSaveOffice(id, {
              code: office.code,
              name: office.name,
              address: office.address,
              latitude: Number(office.latitude),
              longitude: Number(office.longitude),
              geofence_radius_meters: Number(office.geofence_radius_meters),
              timezone: office.timezone,
              is_active: office.is_active,
            });
          }}
        >
          {/* Kolom kiri: Detail & parameter kantor */}
          <div className="space-y-3.5 md:col-span-5">
            <div className="grid gap-3 sm:grid-cols-2">
              <div>
                <label className="label" htmlFor="off-code">Kode *</label>
                <input
                  id="off-code"
                  className="input font-mono uppercase"
                  required
                  disabled={modal.type === "office" && !!modal.item}
                  placeholder="HQ-JKT"
                  value={office.code}
                  onChange={(e) => setOffice({ ...office, code: e.target.value.toUpperCase() })}
                />
                {modal.type === "office" && !!modal.item && <p className="field-hint">Kode permanen.</p>}
              </div>
              <div>
                <label className="label" htmlFor="off-name">Nama kantor *</label>
                <input
                  id="off-name"
                  className="input"
                  required
                  placeholder="Kantor Pusat Jakarta"
                  value={office.name}
                  onChange={(e) => setOffice({ ...office, name: e.target.value })}
                />
              </div>
            </div>

            <div>
              <label className="label" htmlFor="off-addr">Alamat lengkap</label>
              <textarea
                id="off-addr"
                rows={2}
                className="input h-auto py-2"
                placeholder="Otomatis terisi saat memilih dari pencarian peta…"
                value={office.address}
                onChange={(e) => setOffice({ ...office, address: e.target.value })}
              />
            </div>

            {/* Radius geofence dengan preset cepat + slider */}
            <div className="rounded-xl border border-line bg-subtle/40 p-3 space-y-2.5">
              <div className="flex items-center justify-between gap-2">
                <label className="text-[12.5px] font-medium text-ink" htmlFor="off-rad">
                  Radius absensi (geofence) *
                </label>
                <span className="rounded-full bg-emerald-50 px-2.5 py-0.5 text-[11.5px] font-semibold text-emerald-700 tabular-nums">
                  {Number(office.geofence_radius_meters) || 0} meter
                </span>
              </div>

              <div className="flex flex-wrap gap-1.5">
                {RADIUS_PRESETS.map((p) => {
                  const active = Number(office.geofence_radius_meters) === p.value;
                  return (
                    <button
                      key={p.value}
                      type="button"
                      onClick={() => setOffice({ ...office, geofence_radius_meters: String(p.value) })}
                      className={`rounded-lg border px-2.5 py-1 text-[11.5px] font-medium transition ${
                        active
                          ? "border-ink bg-ink text-white"
                          : "border-line bg-surface text-muted hover:border-line-strong hover:text-ink"
                      }`}
                    >
                      {p.label}
                    </button>
                  );
                })}
              </div>

              <div className="flex items-center gap-3">
                <input
                  type="range"
                  min={10}
                  max={2000}
                  step={10}
                  aria-label="Geser radius geofence"
                  value={Math.min(2000, Math.max(10, Number(office.geofence_radius_meters) || 100))}
                  onChange={(e) => setOffice({ ...office, geofence_radius_meters: e.target.value })}
                  className="h-1.5 flex-1 cursor-pointer accent-emerald-600"
                />
                <input
                  id="off-rad"
                  type="number"
                  min={10}
                  max={5000}
                  className="input h-8 w-20 px-2 text-center font-mono text-xs"
                  required
                  value={office.geofence_radius_meters}
                  onChange={(e) => setOffice({ ...office, geofence_radius_meters: e.target.value })}
                />
              </div>
            </div>

            <div>
              <label className="label" htmlFor="off-tz">Zona waktu</label>
              <select
                id="off-tz"
                className="input"
                value={office.timezone}
                onChange={(e) => setOffice({ ...office, timezone: e.target.value })}
              >
                {TIMEZONES.map((tz) => (
                  <option key={tz.value} value={tz.value}>
                    {tz.label}
                  </option>
                ))}
              </select>
            </div>

            {/* Koordinat GPS ringkas + opsi input manual */}
            <div className="rounded-xl border border-line bg-surface px-3 py-2.5">
              <div className="flex items-center justify-between gap-2">
                <div className="min-w-0">
                  <p className="text-[11.5px] font-medium text-muted">Koordinat terpilih</p>
                  <p className="truncate font-mono text-[12.5px] font-medium text-ink tabular-nums">
                    {office.latitude || "—"}, {office.longitude || "—"}
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => setShowManualCoords((v) => !v)}
                  className="shrink-0 text-[11.5px] font-medium text-accent hover:underline underline-offset-4"
                >
                  {showManualCoords ? "Sembunyikan" : "Ubah manual"}
                </button>
              </div>
              {showManualCoords && (
                <div className="mt-2.5 grid gap-2.5 border-t border-line pt-2.5 sm:grid-cols-2">
                  <div>
                    <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="off-lat">
                      Latitude *
                    </label>
                    <input
                      id="off-lat"
                      type="number"
                      step="any"
                      min={-90}
                      max={90}
                      className="input h-9 font-mono text-xs"
                      required
                      value={office.latitude}
                      onChange={(e) => setOffice({ ...office, latitude: e.target.value })}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-[11.5px] font-medium text-muted" htmlFor="off-lng">
                      Longitude *
                    </label>
                    <input
                      id="off-lng"
                      type="number"
                      step="any"
                      min={-180}
                      max={180}
                      className="input h-9 font-mono text-xs"
                      required
                      value={office.longitude}
                      onChange={(e) => setOffice({ ...office, longitude: e.target.value })}
                    />
                  </div>
                </div>
              )}
            </div>

            {modal.type === "office" && modal.item && (
              <label className="flex items-center gap-2.5 rounded-xl border border-line bg-subtle/30 px-3 py-2.5 text-[13px] font-medium text-ink">
                <input
                  type="checkbox"
                  checked={office.is_active}
                  onChange={(e) => setOffice({ ...office, is_active: e.target.checked })}
                  className="h-4 w-4 accent-brand"
                />
                <span>Lokasi kantor aktif</span>
              </label>
            )}

            <FormError message={error} />
          </div>

          {/* Kolom kanan: Peta interaktif & pencarian lokasi */}
          <div className="rounded-2xl border border-line bg-subtle/40 p-3.5 md:col-span-7">
            {modal.type === "office" && (
              <OsmLocationPicker
                key={modal.item?.id ?? "new"}
                latitude={office.latitude}
                longitude={office.longitude}
                radiusMeters={Number(office.geofence_radius_meters) || 100}
                mapHeightClass="h-[260px] md:h-[325px]"
                onChange={({ latitude, longitude, address }) =>
                  setOffice((prev) => ({
                    ...prev,
                    latitude,
                    longitude,
                    address: address ? address : prev.address,
                  }))
                }
              />
            )}
          </div>
        </form>
      </Modal>
    </>
  );
}
