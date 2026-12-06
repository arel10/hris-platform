export type WorkMode = "OFFICE" | "FIELD" | "WFH";
export type AttendanceStatus =
  | "PRESENT"
  | "LATE"
  | "INCOMPLETE"
  | "ABSENT"
  | "LEAVE"
  | "SICK"
  | "PERMIT"
  | "HOLIDAY";
export type RequestStatus = "PENDING" | "APPROVED" | "REJECTED" | "CANCELLED";
export type HolidayType = "NATIONAL" | "JOINT_LEAVE" | "COMPANY";

export interface WorkSchedule {
  id: string;
  name: string;
  work_days: number[];
  start_time: string;
  end_time: string;
  break_minutes: number;
  late_tolerance_minutes: number;
  is_default: boolean;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface Holiday {
  id: string;
  holiday_date: string;
  name: string;
  holiday_type: HolidayType;
  deducts_annual_leave: boolean;
  created_at: string;
}

export interface SyncHolidaysResult {
  year: number;
  source: string;
  fetched: number;
  created: number;
  updated: number;
  skipped: number;
  holidays: Holiday[];
}

export interface OfficeSummary {
  id: string;
  code: string;
  name: string;
  address: string;
  latitude: number;
  longitude: number;
  geofence_radius_meters: number;
  timezone: string;
}

export interface AttendanceRecord {
  id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string | null;
  attendance_date: string;
  work_schedule_id?: string | null;
  work_schedule_name?: string | null;
  work_mode: WorkMode;
  check_in_at: string | null;
  check_in_lat?: number | null;
  check_in_lng?: number | null;
  check_in_accuracy_m?: number | null;
  has_check_in_selfie: boolean;
  check_in_notes: string;
  check_out_at: string | null;
  check_out_lat?: number | null;
  check_out_lng?: number | null;
  check_out_accuracy_m?: number | null;
  has_check_out_selfie: boolean;
  check_out_notes: string;
  office_location_id?: string | null;
  office_location_name?: string | null;
  distance_meters?: number | null;
  is_outside_geofence: boolean;
  requires_review: boolean;
  reviewed_by?: string | null;
  reviewed_at?: string | null;
  review_notes: string;
  late_minutes: number;
  work_duration_minutes: number;
  status: AttendanceStatus;
  client_ip?: string;
}

export interface TodayStatus {
  attendance_date: string;
  server_time: string;
  timezone: string;
  is_workday: boolean;
  holiday?: Holiday | null;
  schedule?: WorkSchedule | null;
  office?: OfficeSummary | null;
  record?: AttendanceRecord | null;
}

export interface AttendanceCorrection {
  id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string | null;
  attendance_record_id?: string | null;
  attendance_date: string;
  requested_check_in?: string | null;
  requested_check_out?: string | null;
  reason: string;
  has_attachment: boolean;
  attachment_name?: string;
  status: RequestStatus;
  decided_by?: string | null;
  decided_by_name?: string | null;
  decision_notes: string;
  decided_at?: string | null;
  created_at: string;
}

export interface OvertimeRequest {
  id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string | null;
  overtime_date: string;
  day_type: "WORKDAY" | "REST_OR_HOLIDAY";
  planned_start_at: string;
  planned_end_at: string;
  planned_minutes: number;
  approved_minutes: number;
  calculated_multiplier_hours: number;
  exceeds_daily_limit: boolean;
  exceeds_weekly_limit: boolean;
  reason: string;
  status: RequestStatus;
  decided_by?: string | null;
  decided_by_name?: string | null;
  decision_notes: string;
  decided_at?: string | null;
  created_at: string;
}

export interface RecapRow {
  employee_id: string;
  employee_code: string;
  full_name: string;
  department_name: string;
  position_title: string;
  office_location_name: string;
  working_days: number;
  present_days: number;
  late_days: number;
  total_late_minutes: number;
  incomplete_days: number;
  absent_days: number;
  leave_days: number;
  outside_geofence_count: number;
  pending_review_count: number;
  total_work_minutes: number;
  overtime_approved_minutes: number;
  overtime_multiplier_hours: number;
}

export interface RecapResult {
  from: string;
  to: string;
  working_days: number;
  rows: RecapRow[];
}

export const WORK_MODE_LABEL: Record<WorkMode, string> = {
  OFFICE: "Kantor",
  FIELD: "Lapangan",
  WFH: "WFH",
};

export const ATT_STATUS_LABEL: Record<string, string> = {
  PRESENT: "Hadir",
  LATE: "Terlambat",
  INCOMPLETE: "Belum Check-Out",
  ABSENT: "Alpa",
  LEAVE: "Cuti",
  SICK: "Sakit",
  PERMIT: "Izin",
  HOLIDAY: "Libur",
};

export const ATT_STATUS_TONE: Record<string, "success" | "warning" | "danger" | "info" | "neutral"> = {
  PRESENT: "success",
  LATE: "warning",
  INCOMPLETE: "warning",
  ABSENT: "danger",
  LEAVE: "info",
  SICK: "info",
  PERMIT: "info",
  HOLIDAY: "neutral",
};

export const REQ_STATUS_LABEL: Record<string, string> = {
  PENDING: "Menunggu",
  APPROVED: "Disetujui",
  REJECTED: "Ditolak",
  CANCELLED: "Dibatalkan",
};

export const REQ_STATUS_TONE: Record<string, "success" | "warning" | "danger" | "neutral"> = {
  PENDING: "warning",
  APPROVED: "success",
  REJECTED: "danger",
  CANCELLED: "neutral",
};

export const HOLIDAY_TYPE_LABEL: Record<HolidayType, string> = {
  NATIONAL: "Libur Nasional",
  JOINT_LEAVE: "Cuti Bersama",
  COMPANY: "Libur Perusahaan",
};

export const DAY_NAMES: Record<number, string> = {
  1: "Sen",
  2: "Sel",
  3: "Rab",
  4: "Kam",
  5: "Jum",
  6: "Sab",
  7: "Min",
};

export function haversineMeters(lat1: number, lng1: number, lat2: number, lng2: number): number {
  const R = 6371000;
  const rad = Math.PI / 180;
  const dLat = (lat2 - lat1) * rad;
  const dLng = (lng2 - lng1) * rad;
  const a =
    Math.sin(dLat / 2) * Math.sin(dLat / 2) +
    Math.cos(lat1 * rad) * Math.cos(lat2 * rad) * Math.sin(dLng / 2) * Math.sin(dLng / 2);
  return Math.round(R * 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1 - a)));
}

export function estimatePP35Multiplier(isRestOrHoliday: boolean, minutes: number): number {
  if (minutes <= 0) return 0;
  const h = minutes / 60;
  let total = 0;
  if (isRestOrHoliday) {
    total += Math.min(h, 8) * 2.0;
    if (h > 8) total += Math.min(h - 8, 1) * 3.0;
    if (h > 9) total += (h - 9) * 4.0;
  } else {
    total += Math.min(h, 1) * 1.5;
    if (h > 1) total += (h - 1) * 2.0;
  }
  return Math.round(total * 100) / 100;
}

export function formatMinutes(mins: number): string {
  if (!mins || mins <= 0) return "—";
  const h = Math.floor(mins / 60);
  const m = mins % 60;
  if (h === 0) return `${m} mnt`;
  if (m === 0) return `${h} jam`;
  return `${h}j ${m}m`;
}

export function formatTimeShort(iso: string | null | undefined, tz = "Asia/Jakarta"): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  try {
    return new Intl.DateTimeFormat("id-ID", {
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
      timeZone: tz,
    }).format(d);
  } catch {
    return d.toTimeString().slice(0, 5);
  }
}

export function defaultCutoffRange(now = new Date()): { from: string; to: string } {
  const fmt = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  const y = now.getFullYear();
  const m = now.getMonth();
  if (now.getDate() <= 20) {
    return { from: fmt(new Date(y, m - 1, 21)), to: fmt(new Date(y, m, 20)) };
  }
  return { from: fmt(new Date(y, m, 21)), to: fmt(new Date(y, m + 1, 20)) };
}
