export interface AuditLog {
  id: string;
  actor_user_id: string | null;
  actor_email: string | null;
  action: string;
  entity_type: string;
  entity_id: string | null;
  severity: "INFO" | "HIGH" | string;
  old_values: unknown;
  new_values: unknown;
  ip_address: string | null;
  user_agent: string | null;
  created_at: string;
}

export const ACTION_LABELS: Record<string, string> = {
  LOGIN_SUCCESS: "Berhasil masuk ke sistem",
  LOGIN_FAILED: "Percobaan masuk gagal",
  LOGIN_BLOCKED: "Login ditolak (akun terkunci)",
  ACCOUNT_LOCKED: "Akun dikunci (terlalu banyak gagal masuk)",
  LOGOUT: "Keluar dari sistem",
  REFRESH_TOKEN_REUSE_DETECTED: "Deteksi penyalahgunaan sesi (token reuse)",
  ACCOUNT_ACTIVATED: "Aktivasi akun selesai",
  PRIVACY_NOTICE_ACCEPTED: "Persetujuan pemberitahuan privasi (UU PDP)",
  ACTIVATION_RESENT: "Mengirim ulang tautan aktivasi",
  SUPER_ADMIN_BOOTSTRAPPED: "Inisialisasi akun Super Admin awal",
  "2FA_SETUP_STARTED": "Memulai pengaturan 2FA",
  "2FA_ENABLED": "Mengaktifkan autentikasi 2FA",
  "2FA_RESET": "Mereset autentikasi 2FA pengguna",
  RECOVERY_CODE_USED: "Masuk menggunakan kode pemulihan 2FA",
  PASSWORD_CHANGED: "Mengubah kata sandi",
  ACCESS_DENIED: "Akses ditolak (izin tidak mencukupi)",
  ROLE_CREATED: "Membuat peran baru",
  ROLE_UPDATED: "Memperbarui izin peran",
  ROLE_DELETED: "Menghapus peran",
  USER_CREATED: "Menambahkan akun pengguna",
  USER_STATUS_CHANGED: "Mengubah status akun pengguna",
  USER_ROLE_CHANGED: "Mengubah peran pengguna",
  DEPARTMENT_CREATED: "Menambahkan departemen",
  DEPARTMENT_UPDATED: "Memperbarui departemen",
  POSITION_CREATED: "Menambahkan jabatan",
  POSITION_UPDATED: "Memperbarui jabatan",
  OFFICE_LOCATION_CREATED: "Menambahkan lokasi kantor",
  OFFICE_LOCATION_UPDATED: "Memperbarui lokasi kantor",
  EMPLOYEE_CREATED: "Menambahkan data karyawan",
  EMPLOYEE_UPDATED: "Memperbarui profil karyawan",
  EMPLOYEE_EMPLOYMENT_CHANGED: "Mencatat perubahan pekerjaan/kontrak",
  EMPLOYEE_STATUS_CHANGED: "Mengubah status kepegawaian",
  EMPLOYEE_ACTIVATION_RESENT: "Mengirim ulang aktivasi karyawan",
  EMPLOYEE_PAYROLL_INFO_READ: "Melihat data rekening & pajak",
  EMPLOYEE_PAYROLL_INFO_UPDATED: "Memperbarui data rekening & pajak",
  EMPLOYEE_DOCUMENT_UPLOADED: "Mengunggah dokumen karyawan",
  EMPLOYEE_DOCUMENT_DOWNLOADED: "Mengunduh dokumen karyawan",
  EMPLOYEE_DOCUMENT_DELETED: "Menghapus dokumen karyawan",
  EMPLOYEE_IMPORTED: "Import massal data karyawan",
  EMPLOYEE_EXPORTED: "Export data karyawan",
  ATTENDANCE_CHECK_IN: "Check-in kehadiran",
  ATTENDANCE_CHECK_OUT: "Check-out kehadiran",
  ATTENDANCE_ANOMALY_REVIEWED: "Meninjau anomali kehadiran",
  ATTENDANCE_SELFIE_VIEWED: "Melihat foto selfie kehadiran",
  ATTENDANCE_EXPORTED: "Export rekap kehadiran",
  ATTENDANCE_CORRECTION_CREATED: "Mengajukan koreksi absensi",
  ATTENDANCE_CORRECTION_APPROVED: "Menyetujui koreksi absensi",
  ATTENDANCE_CORRECTION_REJECTED: "Menolak koreksi absensi",
  ATTENDANCE_CORRECTION_CANCELLED: "Membatalkan koreksi absensi",
  ATTENDANCE_CORRECTION_ATTACHMENT_VIEWED: "Melihat lampiran koreksi absensi",
  OVERTIME_REQUEST_CREATED: "Mengajukan lembur (SPL)",
  OVERTIME_REQUEST_APPROVED: "Menyetujui lembur (SPL)",
  OVERTIME_REQUEST_REJECTED: "Menolak lembur (SPL)",
  OVERTIME_REQUEST_CANCELLED: "Membatalkan pengajuan lembur",
  WORK_SCHEDULE_CREATED: "Menambahkan jadwal kerja",
  WORK_SCHEDULE_UPDATED: "Memperbarui jadwal kerja",
  HOLIDAY_CREATED: "Menambahkan hari libur",
  HOLIDAY_DELETED: "Menghapus hari libur",
};

export const ENTITY_OPTIONS: Array<{ value: string; label: string }> = [
  { value: "", label: "Semua kategori" },
  { value: "USER", label: "Pengguna" },
  { value: "ROLE", label: "Peran & Akses" },
  { value: "AUTH", label: "Autentikasi" },
  { value: "PERMISSION", label: "Kontrol Akses" },
  { value: "EMPLOYEE", label: "Karyawan" },
  { value: "DEPARTMENT", label: "Departemen" },
  { value: "POSITION", label: "Jabatan" },
  { value: "OFFICE_LOCATION", label: "Lokasi Kantor" },
  { value: "ATTENDANCE", label: "Kehadiran" },
  { value: "ATTENDANCE_CORRECTION", label: "Koreksi Absensi" },
  { value: "OVERTIME", label: "Lembur (SPL)" },
  { value: "WORK_SCHEDULE", label: "Jadwal Kerja" },
  { value: "HOLIDAY", label: "Hari Libur" },
];

export const ENTITY_META: Record<
  string,
  { label: string; tone: "neutral" | "brand" | "info" | "success" | "warning" }
> = {
  USER: { label: "Pengguna", tone: "info" },
  ROLE: { label: "Peran", tone: "brand" },
  AUTH: { label: "Autentikasi", tone: "info" },
  PERMISSION: { label: "Kontrol Akses", tone: "warning" },
  EMPLOYEE: { label: "Karyawan", tone: "success" },
  DEPARTMENT: { label: "Departemen", tone: "neutral" },
  POSITION: { label: "Jabatan", tone: "neutral" },
  OFFICE_LOCATION: { label: "Lokasi Kantor", tone: "warning" },
  ATTENDANCE: { label: "Kehadiran", tone: "success" },
  ATTENDANCE_CORRECTION: { label: "Koreksi Absensi", tone: "warning" },
  OVERTIME: { label: "Lembur", tone: "brand" },
  WORK_SCHEDULE: { label: "Jadwal Kerja", tone: "neutral" },
  HOLIDAY: { label: "Hari Libur", tone: "info" },
};

const FIELD_LABELS: Record<string, string> = {
  email: "Email",
  full_name: "Nama lengkap",
  name: "Nama",
  title: "Nama jabatan",
  code: "Kode",
  status: "Status",
  employment_status: "Status kerja",
  employment_type: "Tipe kerja",
  role_code: "Kode peran",
  role_id: "ID Peran",
  department_id: "ID Departemen",
  position_id: "ID Jabatan",
  office_location_id: "ID Lokasi kantor",
  manager_id: "ID Atasan",
  effective_start_date: "Tanggal mulai efektif",
  effective_end_date: "Tanggal berakhir",
  reason: "Alasan",
  bank_name: "Nama bank",
  account_number_last4: "4 digit akhir rekening",
  ptkp_status: "Status PTKP",
  tax_method: "Metode pajak",
  document_type: "Jenis dokumen",
  document_id: "ID Dokumen",
  size_bytes: "Ukuran (byte)",
  format: "Format berkas",
  rows: "Jumlah baris",
  rows_created: "Baris disimpan",
  changed_fields: "Kolom diubah",
  field_count: "Jumlah kolom",
  login_disabled: "Login dinonaktifkan",
  sent: "Email terkirim",
  fields: "Data yang diakses",
  permission: "Izin",
  method: "Metode HTTP",
  path: "Endpoint",
  requires_2fa: "Wajib 2FA",
  is_active: "Status aktif",
  latitude: "Latitude",
  longitude: "Longitude",
  geofence_radius_meters: "Radius geofence (m)",
  timezone: "Zona waktu",
  grade_level: "Level/Grade",
  recovery_codes_count: "Jumlah kode pemulihan",
  locked_minutes: "Durasi kunci (menit)",
  attempts: "Jumlah percobaan",
};

const DATE_FMT = new Intl.DateTimeFormat("id-ID", { day: "2-digit", month: "short", year: "numeric" });
const TIME_FMT = new Intl.DateTimeFormat("id-ID", { hour: "2-digit", minute: "2-digit", second: "2-digit" });

export function formatActionTitle(action: string): string {
  if (ACTION_LABELS[action]) return ACTION_LABELS[action];
  return action
    .toLowerCase()
    .split("_")
    .map((w) => (w ? w[0].toUpperCase() + w.slice(1) : ""))
    .join(" ");
}

export function formatFieldLabel(key: string): string {
  if (FIELD_LABELS[key]) return FIELD_LABELS[key];
  return key.replace(/_/g, " ").replace(/\b\w/g, (c) => c.toUpperCase());
}

export function formatVal(val: unknown): string {
  if (val === null || val === undefined || val === "") return "—";
  if (typeof val === "boolean") return val ? "Ya" : "Tidak";
  if (typeof val === "number") return String(val);
  if (typeof val === "string") return val;
  if (Array.isArray(val)) return val.map((item) => formatVal(item)).join(", ");
  try {
    return JSON.stringify(val);
  } catch {
    return String(val);
  }
}

export function toRecord(val: unknown): Record<string, unknown> | null {
  if (!val || typeof val !== "object" || Array.isArray(val)) return null;
  return val as Record<string, unknown>;
}

export function summarizeValues(val: unknown): string | null {
  const rec = toRecord(val);
  if (!rec) return null;
  const parts: string[] = [];
  const priorityKeys = [
    "email",
    "full_name",
    "name",
    "title",
    "code",
    "employment_status",
    "status",
    "changed_fields",
    "permission",
    "reason",
    "fields",
    "format",
    "rows_created",
    "rows",
  ];
  for (const k of priorityKeys) {
    if (rec[k] !== undefined && rec[k] !== null && rec[k] !== "") {
      parts.push(`${formatFieldLabel(k)}: ${formatVal(rec[k])}`);
      if (parts.length >= 2) break;
    }
  }
  return parts.length > 0 ? parts.join(" · ") : null;
}

export function formatTimestamp(iso: string): { date: string; time: string } {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return { date: iso, time: "" };
  return { date: DATE_FMT.format(d), time: TIME_FMT.format(d) };
}
