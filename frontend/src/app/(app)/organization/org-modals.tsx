"use client";

import { useEffect, useState } from "react";
import { Modal } from "@/components/modal";
import { FormError } from "@/components/auth-shell";
import { OsmLocationPicker } from "@/components/osm-location-picker";
import { IconBriefcase, IconBuilding, IconMapPin } from "@/components/icons";
import type { Department, OfficeLocation, Position } from "@/lib/types";

const TIMEZONES = ["Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura", "UTC"];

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
        onClose={onClose}
        footer={
          <>
            <button type="button" className="btn-secondary" onClick={onClose}>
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
        onClose={onClose}
        footer={
          <>
            <button type="button" className="btn-secondary" onClick={onClose}>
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
        size="xl"
        title={modal.type === "office" && modal.item ? "Ubah lokasi kantor" : "Tambah lokasi kantor"}
        description="Pilih titik kantor langsung di OpenStreetMap atau masukkan koordinat manual untuk validasi geofence (10–5000 m)."
        icon={<IconMapPin size={17} />}
        onClose={onClose}
        footer={
          <>
            <button type="button" className="btn-secondary" onClick={onClose}>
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
          className="space-y-4"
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
          <div className="grid gap-4 sm:grid-cols-2">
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
              {modal.type === "office" && !!modal.item && <p className="field-hint">Kode tidak dapat diubah.</p>}
            </div>
            <div>
              <label className="label" htmlFor="off-name">Nama lokasi *</label>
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
            <label className="label" htmlFor="off-addr">Alamat</label>
            <input
              id="off-addr"
              className="input"
              placeholder="Jl. Jenderal Sudirman Kav. 10"
              value={office.address}
              onChange={(e) => setOffice({ ...office, address: e.target.value })}
            />
          </div>
          {modal.type === "office" && (
            <OsmLocationPicker
              latitude={office.latitude}
              longitude={office.longitude}
              radiusMeters={Number(office.geofence_radius_meters) || 100}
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
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="off-lat">Latitude (-90 s.d. 90) *</label>
              <input
                id="off-lat"
                type="number"
                step="any"
                min={-90}
                max={90}
                className="input font-mono"
                required
                value={office.latitude}
                onChange={(e) => setOffice({ ...office, latitude: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="off-lng">Longitude (-180 s.d. 180) *</label>
              <input
                id="off-lng"
                type="number"
                step="any"
                min={-180}
                max={180}
                className="input font-mono"
                required
                value={office.longitude}
                onChange={(e) => setOffice({ ...office, longitude: e.target.value })}
              />
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label className="label" htmlFor="off-rad">Radius geofence (meter) *</label>
              <input
                id="off-rad"
                type="number"
                min={10}
                max={5000}
                className="input font-mono"
                required
                value={office.geofence_radius_meters}
                onChange={(e) => setOffice({ ...office, geofence_radius_meters: e.target.value })}
              />
            </div>
            <div>
              <label className="label" htmlFor="off-tz">Zona waktu</label>
              <select
                id="off-tz"
                className="input font-mono"
                value={office.timezone}
                onChange={(e) => setOffice({ ...office, timezone: e.target.value })}
              >
                {TIMEZONES.map((tz) => (
                  <option key={tz} value={tz}>
                    {tz}
                  </option>
                ))}
              </select>
            </div>
          </div>
          {modal.type === "office" && modal.item && (
            <label className="flex items-center gap-2.5 text-sm text-ink">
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
        </form>
      </Modal>
    </>
  );
}
