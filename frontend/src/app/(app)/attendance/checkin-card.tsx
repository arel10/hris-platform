"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { api, apiForm, ApiError } from "@/lib/api";
import { Alert, StatusBadge } from "@/components/ui";
import { Modal } from "@/components/modal";
import {
  IconCheckCircle,
  IconClock,
  IconMapPin,
  IconRefresh,
  IconUpload,
} from "@/components/icons";
import {
  ATT_STATUS_LABEL,
  ATT_STATUS_TONE,
  WORK_MODE_LABEL,
  formatMinutes,
  formatTimeShort,
  haversineMeters,
  type AttendanceRecord,
  type TodayStatus,
  type WorkMode,
} from "@/lib/attendance-types";

interface Props {
  onMutated: () => void;
}

interface GeoPos {
  lat: number;
  lng: number;
  accuracy: number;
}

export function CheckinCard({ onMutated }: Props) {
  const [today, setToday] = useState<TodayStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [notLinked, setNotLinked] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);

  const [workMode, setWorkMode] = useState<WorkMode>("OFFICE");
  const [notes, setNotes] = useState("");
  const [selfie, setSelfie] = useState<File | null>(null);
  const [pos, setPos] = useState<GeoPos | null>(null);
  const [locating, setLocating] = useState(false);
  const [geoErr, setGeoErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmOutOpen, setConfirmOutOpen] = useState(false);
  const [clockText, setClockText] = useState("--:--:--");

  const fileInputRef = useRef<HTMLInputElement>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const loadToday = useCallback(async (signal?: AbortSignal) => {
    setLoading(true);
    try {
      const { data } = await api<TodayStatus>("/attendance/today", { signal });
      setToday(data);
      setNotLinked(false);
      setError(null);
    } catch (e) {
      if (e instanceof DOMException && e.name === "AbortError") return;
      if (e instanceof ApiError && e.code === "EMPLOYEE_NOT_LINKED") {
        setNotLinked(true);
        setError(null);
      } else {
        setError(e instanceof ApiError ? e.message : "Gagal memuat status kehadiran hari ini.");
      }
    } finally {
      if (!signal?.aborted) setLoading(false);
    }
  }, []);

  useEffect(() => {
    const ctrl = new AbortController();
    loadToday(ctrl.signal);
    return () => ctrl.abort();
  }, [loadToday]);

  // Jam berjalan sesuai timezone kantor
  useEffect(() => {
    const tz = today?.timezone || "Asia/Jakarta";
    const fmt = () => {
      try {
        return new Intl.DateTimeFormat("id-ID", {
          hour: "2-digit",
          minute: "2-digit",
          second: "2-digit",
          hour12: false,
          timeZone: tz,
        }).format(new Date());
      } catch {
        return new Date().toTimeString().slice(0, 8);
      }
    };
    setClockText(fmt());
    const id = window.setInterval(() => setClockText(fmt()), 1000);
    return () => window.clearInterval(id);
  }, [today?.timezone]);

  const detectLocation = useCallback(() => {
    if (typeof navigator === "undefined" || !navigator.geolocation) {
      setGeoErr("Browser ini tidak mendukung GPS / geolokasi.");
      return;
    }
    setLocating(true);
    setGeoErr(null);
    navigator.geolocation.getCurrentPosition(
      (p) => {
        if (!mountedRef.current) return;
        setPos({
          lat: p.coords.latitude,
          lng: p.coords.longitude,
          accuracy: Math.round(p.coords.accuracy),
        });
        setLocating(false);
      },
      (err) => {
        if (!mountedRef.current) return;
        setGeoErr(
          err.code === 1
            ? "Izin lokasi ditolak browser. Aktifkan izin lokasi untuk melakukan absensi."
            : "Tidak dapat membaca koordinat GPS. Pastikan layanan lokasi perangkat aktif.",
        );
        setLocating(false);
      },
      { enableHighAccuracy: true, timeout: 10000, maximumAge: 15000 },
    );
  }, []);

  // Deteksi lokasi otomatis saat kartu siap dan karyawan belum selesai absen hari ini
  const doneToday = Boolean(today?.record?.check_in_at && today?.record?.check_out_at);
  useEffect(() => {
    if (!loading && today && !doneToday && !pos && !geoErr) {
      detectLocation();
    }
  }, [loading, today, doneToday, pos, geoErr, detectLocation]);

  const distance = useMemo(() => {
    if (!pos || !today?.office) return null;
    return haversineMeters(pos.lat, pos.lng, today.office.latitude, today.office.longitude);
  }, [pos, today?.office]);

  const lowGPSAccuracy = pos !== null && pos.accuracy > 150;

  const outsideGeofence =
    workMode === "OFFICE" &&
    distance !== null &&
    today?.office != null &&
    distance > today.office.geofence_radius_meters;

  async function submitAction(kind: "check-in" | "check-out") {
    if (!pos) {
      setError("Koordinat GPS belum terbaca. Tekan tombol 'Perbarui GPS' terlebih dahulu.");
      return;
    }
    if (kind === "check-in" && (workMode === "FIELD" || workMode === "WFH") && !notes.trim() && !selfie) {
      setError("Mode Lapangan atau WFH wajib menyertakan catatan singkat atau foto selfie.");
      return;
    }
    if (selfie && selfie.size > 5 * 1024 * 1024) {
      setError("Ukuran foto selfie maksimal 5 MB.");
      return;
    }
    setBusy(true);
    setError(null);
    setInfo(null);
    try {
      let rec: AttendanceRecord;
      if (selfie) {
        const fd = new FormData();
        if (kind === "check-in") fd.append("work_mode", workMode);
        fd.append("latitude", String(pos.lat));
        fd.append("longitude", String(pos.lng));
        fd.append("gps_accuracy_meters", String(pos.accuracy));
        if (notes.trim()) fd.append("notes", notes.trim());
        fd.append("selfie", selfie);
        const res = await apiForm<AttendanceRecord>(`/attendance/${kind}`, fd);
        rec = res.data;
      } else {
        const body: Record<string, unknown> = {
          latitude: pos.lat,
          longitude: pos.lng,
          gps_accuracy_meters: pos.accuracy,
          notes: notes.trim(),
        };
        if (kind === "check-in") body.work_mode = workMode;
        const res = await api<AttendanceRecord>(`/attendance/${kind}`, { method: "POST", body });
        rec = res.data;
      }

      setNotes("");
      setSelfie(null);
      setConfirmOutOpen(false);
      if (fileInputRef.current) fileInputRef.current.value = "";
      setInfo(
        kind === "check-in"
          ? rec.requires_review
            ? rec.is_outside_geofence
              ? "Check-in berhasil dicatat di luar radius geofence (ditandai untuk tinjauan HR)."
              : "Check-in berhasil dicatat dengan akurasi GPS rendah (ditandai untuk tinjauan HR)."
            : "Check-in berhasil dicatat. Selamat bekerja!"
          : rec.requires_review && lowGPSAccuracy
            ? `Check-out berhasil dicatat dengan akurasi GPS rendah (ditandai review HR). Durasi kerja: ${formatMinutes(rec.work_duration_minutes)}.`
            : `Check-out berhasil dicatat. Durasi kerja: ${formatMinutes(rec.work_duration_minutes)}.`,
      );
      await loadToday();
      onMutated();
    } catch (e) {
      setError(e instanceof ApiError ? (e.details[0]?.issue ?? e.message) : "Gagal menyimpan absensi.");
    } finally {
      setBusy(false);
    }
  }

  if (loading && !today) {
    return <div className="skeleton h-52 rounded-2xl" />;
  }

  if (notLinked) {
    return (
      <Alert tone="info" title="Akun administrasi non-karyawan">
        Akun Anda belum terhubung dengan profil karyawan sehingga fitur check-in mandiri tidak aktif. Anda tetap dapat
        memantau riwayat absensi di bawah.
      </Alert>
    );
  }

  if (!today) {
    return error ? (
      <Alert tone="danger" title="Gagal memuat absensi hari ini" onClose={() => setError(null)}>
        {error}
      </Alert>
    ) : null;
  }

  const rec = today.record;
  const checkedIn = Boolean(rec?.check_in_at);
  const checkedOut = Boolean(rec?.check_out_at);
  const requiresProofOnCheckIn = !checkedIn && (workMode === "FIELD" || workMode === "WFH");

  // Cek apakah saat ini lebih awal dari jam pulang jadwal (untuk peringatan sebelum check-out)
  const isEarlyCheckout = (() => {
    if (!checkedIn || checkedOut || !today.schedule?.end_time) return false;
    const nowHM = clockText.slice(0, 5);
    return /^\d{2}:\d{2}$/.test(nowHM) && nowHM < today.schedule.end_time;
  })();

  return (
    <section className="card overflow-hidden">
      <div className="grid gap-6 p-5 sm:p-6 lg:grid-cols-12 lg:items-center">
        {/* Kiri: Jam, jadwal & status hari ini */}
        <div className="space-y-4 lg:col-span-5">
          <div className="flex flex-wrap items-center gap-2">
            <span className="badge-brand">
              <IconClock size={12} /> {today.attendance_date}
            </span>
            <span className="badge-neutral">{today.timezone}</span>
            {today.holiday && <span className="badge-info">Libur: {today.holiday.name}</span>}
          </div>

          <div>
            <p className="font-mono text-4xl font-semibold tracking-tight text-ink tabular-nums sm:text-[42px]">
              {clockText}
            </p>
            <p className="mt-1.5 text-[13px] text-muted">
              {today.schedule
                ? `Jadwal: ${today.schedule.name} (${today.schedule.start_time}–${today.schedule.end_time} · toleransi ${today.schedule.late_tolerance_minutes} mnt)`
                : "Jadwal kerja standar"}
            </p>
            {today.office && (
              <p className="mt-1 flex items-center gap-1.5 text-xs text-muted">
                <IconMapPin size={13} className="shrink-0 text-accent" />
                <span>
                  {today.office.name} · Radius geofence {today.office.geofence_radius_meters} m
                </span>
              </p>
            )}
          </div>

          {/* Ringkasan check-in / check-out hari ini */}
          <div className="grid grid-cols-2 gap-3 pt-1">
            <div className="rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5">
              <p className="text-[11px] font-medium text-muted">Check-in</p>
              <p className="mt-0.5 font-mono text-base font-semibold text-ink tabular-nums">
                {formatTimeShort(rec?.check_in_at, today.timezone)}
              </p>
              {rec && (
                <div className="mt-1">
                  <StatusBadge tone={ATT_STATUS_TONE[rec.status] ?? "neutral"} dot>
                    {ATT_STATUS_LABEL[rec.status] ?? rec.status}
                  </StatusBadge>
                </div>
              )}
            </div>
            <div className="rounded-xl border border-line bg-subtle/40 px-3.5 py-2.5">
              <p className="text-[11px] font-medium text-muted">Check-out</p>
              <p className="mt-0.5 font-mono text-base font-semibold text-ink tabular-nums">
                {formatTimeShort(rec?.check_out_at, today.timezone)}
              </p>
              {rec?.work_duration_minutes ? (
                <p className="mt-1 text-[11px] font-medium text-muted">
                  Durasi: {formatMinutes(rec.work_duration_minutes)}
                </p>
              ) : null}
            </div>
          </div>
        </div>

        {/* Kanan: Kontrol absen GPS + mode + selfie */}
        <div className="space-y-4 rounded-2xl border border-line bg-subtle/35 p-4 sm:p-5 lg:col-span-7">
          {info && (
            <Alert tone="success" onClose={() => setInfo(null)}>
              {info}
            </Alert>
          )}
          {error && (
            <Alert tone="danger" onClose={() => setError(null)}>
              {error}
            </Alert>
          )}

          {checkedIn && checkedOut ? (
            <div className="flex flex-col items-center justify-center gap-2.5 py-5 text-center">
              <span className="grid h-12 w-12 place-items-center rounded-full border border-emerald-200 bg-emerald-50 text-emerald-600">
                <IconCheckCircle size={24} />
              </span>
              <p className="text-[15px] font-semibold text-ink">Absensi hari ini sudah selesai</p>
              <p className="max-w-md text-[13px] leading-relaxed text-muted">
                Check-in &amp; check-out hari ini telah tercatat ({WORK_MODE_LABEL[rec!.work_mode]} · durasi{" "}
                <strong className="text-ink">{formatMinutes(rec!.work_duration_minutes)}</strong>). Anda tidak dapat
                melakukan check-in atau check-out ulang pada tanggal yang sama.
              </p>
              <Link href="/attendance/requests" className="btn-secondary btn-sm mt-1">
                Ada kesalahan jam? Ajukan koreksi absensi
              </Link>
            </div>
          ) : (
            <>
              {!checkedIn && (
                <div>
                  <label className="label">Mode kerja hari ini</label>
                  <div className="grid grid-cols-3 gap-2">
                    {(["OFFICE", "FIELD", "WFH"] as WorkMode[]).map((m) => (
                      <button
                        key={m}
                        type="button"
                        onClick={() => setWorkMode(m)}
                        className={`rounded-xl border px-3 py-2 text-[13px] font-medium transition ${
                          workMode === m
                            ? "border-ink bg-ink text-white shadow-xs"
                            : "border-line bg-surface text-muted hover:border-line-strong hover:text-ink"
                        }`}
                      >
                        {WORK_MODE_LABEL[m]}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {/* Status GPS & Geofence */}
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-line bg-surface px-3.5 py-2.5">
                <div className="min-w-0 text-xs">
                  {pos ? (
                    <>
                      <p className="font-medium text-ink">
                        GPS terbaca (±{pos.accuracy} m)
                        {distance !== null && (
                          <span className="ml-1.5 text-muted">
                            · Jarak ke kantor <strong className="text-ink tabular-nums">{distance} m</strong>
                          </span>
                        )}
                      </p>
                      <p className="mt-0.5 font-mono text-[11px] text-muted tabular-nums">
                        {pos.lat.toFixed(6)}, {pos.lng.toFixed(6)}
                        {outsideGeofence && (
                          <span className="ml-2 font-sans font-medium text-amber-700">
                            · Di luar radius (ditandai review HR)
                          </span>
                        )}
                        {lowGPSAccuracy && (
                          <span className="ml-2 font-sans font-medium text-amber-700">
                            · Akurasi GPS rendah (&gt;150 m, ditandai review HR)
                          </span>
                        )}
                      </p>
                    </>
                  ) : geoErr ? (
                    <p className="text-red-600">{geoErr}</p>
                  ) : (
                    <p className="text-muted">Mendeteksi lokasi GPS perangkat…</p>
                  )}
                </div>
                <button
                  type="button"
                  onClick={detectLocation}
                  disabled={locating}
                  className="btn-secondary btn-sm shrink-0"
                >
                  <IconRefresh size={13} />
                  {locating ? "Mencari…" : "Perbarui GPS"}
                </button>
              </div>

              {/* Catatan & Selfie */}
              <div className="grid gap-3 sm:grid-cols-2">
                <div>
                  <label className="label" htmlFor="att-notes">
                    {requiresProofOnCheckIn ? "Catatan (wajib bila tanpa selfie)" : "Catatan (opsional)"}
                  </label>
                  <input
                    id="att-notes"
                    className="input"
                    maxLength={500}
                    placeholder={
                      workMode === "FIELD"
                        ? "Contoh: Kunjungan klien di Sudirman"
                        : workMode === "WFH"
                          ? "Contoh: Penyelesaian laporan dari rumah"
                          : "Catatan singkat…"
                    }
                    value={notes}
                    onChange={(e) => setNotes(e.target.value)}
                  />
                </div>
                <div>
                  <label className="label" htmlFor="att-selfie">
                    {requiresProofOnCheckIn ? "Foto selfie (atau isi catatan, maks 5 MB)" : "Foto selfie (opsional, maks 5 MB)"}
                  </label>
                  <label
                    htmlFor="att-selfie"
                    className="flex h-10 cursor-pointer items-center gap-2 rounded-lg border border-line bg-surface px-3 text-[13px] text-muted transition hover:border-line-strong hover:text-ink"
                  >
                    <IconUpload size={15} className="shrink-0 text-accent" />
                    <span className="truncate">{selfie ? selfie.name : "Ambil / pilih foto JPG/PNG"}</span>
                    <input
                      ref={fileInputRef}
                      id="att-selfie"
                      type="file"
                      accept="image/jpeg,image/png,.jpg,.jpeg,.png"
                      capture="user"
                      className="sr-only"
                      onChange={(e) => setSelfie(e.target.files?.[0] ?? null)}
                    />
                  </label>
                </div>
              </div>

              <div className="flex flex-wrap items-center justify-end gap-2 pt-1">
                {!checkedIn ? (
                  <button
                    type="button"
                    disabled={busy || !pos}
                    onClick={() => submitAction("check-in")}
                    className="btn-accent w-full sm:w-auto"
                  >
                    <IconCheckCircle size={16} />
                    {busy ? "Mencatat check-in…" : `Check-in (${WORK_MODE_LABEL[workMode]})`}
                  </button>
                ) : (
                  <button
                    type="button"
                    disabled={busy || !pos}
                    onClick={() => setConfirmOutOpen(true)}
                    className="btn-primary w-full sm:w-auto"
                  >
                    <IconClock size={16} />
                    {busy ? "Mencatat check-out…" : "Check-out sekarang"}
                  </button>
                )}
              </div>
            </>
          )}
        </div>
      </div>

      <Modal
        open={confirmOutOpen}
        size="sm"
        icon={<IconClock size={18} />}
        eyebrow="Konfirmasi check-out"
        title="Akhiri kehadiran hari ini?"
        description="Setelah check-out dicatat, Anda tidak dapat melakukan check-in atau check-out lagi pada tanggal yang sama."
        onClose={() => !busy && setConfirmOutOpen(false)}
        footer={
          <>
            <button type="button" className="btn-secondary" disabled={busy} onClick={() => setConfirmOutOpen(false)}>
              Batal
            </button>
            <button
              type="button"
              className="btn-primary"
              disabled={busy || !pos}
              onClick={() => submitAction("check-out")}
            >
              {busy ? "Memproses…" : "Ya, check-out sekarang"}
            </button>
          </>
        }
      >
        <div className="space-y-3 text-[13px] leading-relaxed text-muted">
          {isEarlyCheckout && today.schedule && (
            <div className="rounded-xl border border-amber-200 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
              <strong>Pulang lebih awal:</strong> Jadwal pulang Anda pukul{" "}
              <span className="font-mono font-semibold">{today.schedule.end_time}</span> (sekarang{" "}
              <span className="font-mono font-semibold">{clockText.slice(0, 5)}</span>). Pastikan Anda memang sudah
              selesai bekerja hari ini.
            </div>
          )}
          <p>
            Jika nanti terjadi kesalahan pencatatan jam, penyesuaian hanya dapat dilakukan melalui pengajuan{" "}
            <strong className="text-ink">Koreksi Absensi</strong> dengan persetujuan atasan.
          </p>
        </div>
      </Modal>
    </section>
  );
}
