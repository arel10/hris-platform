export type DayPortion = "FULL" | "HALF_AM" | "HALF_PM";

export type LeaveRequestStatus =
  | "PENDING_MANAGER"
  | "PENDING_HR"
  | "APPROVED"
  | "REJECTED"
  | "CANCEL_REQUESTED"
  | "CANCELLED";

export interface LeaveType {
  id: string;
  code: string;
  name: string;
  description: string;
  default_annual_quota: number;
  deducts_annual_balance: boolean;
  is_paid: boolean;
  requires_attachment: boolean;
  attachment_after_days: number;
  allow_half_day: boolean;
  count_calendar_days: boolean;
  min_tenure_months: number;
  prorata_enabled: boolean;
  attendance_status: "LEAVE" | "SICK" | "PERMIT";
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface LeaveBalance {
  id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string;
  leave_type_id: string;
  leave_type_code: string;
  leave_type_name: string;
  year: number;
  entitled_days: number;
  used_days: number;
  pending_days: number;
  expired_days: number;
  remaining_days: number;
  updated_at: string;
}

export interface LeaveLedgerEntry {
  id: string;
  leave_balance_id: string;
  leave_request_id?: string | null;
  holiday_id?: string | null;
  entry_type: "ACCRUAL" | "DEDUCTION" | "REFUND" | "JOINT_LEAVE" | "EXPIRED" | "MANUAL_ADJUSTMENT" | string;
  delta_days: number;
  notes: string;
  created_by?: string | null;
  created_by_name?: string;
  created_at: string;
}

export interface ApprovalStep {
  id: string;
  request_type: string;
  request_id: string;
  step_order: number;
  approver_role: string;
  assigned_approver_id?: string | null;
  assigned_approver_name?: string;
  original_approver_id?: string | null;
  original_approver_name?: string;
  acted_by_user_id?: string | null;
  acted_by_name?: string;
  is_delegated: boolean;
  is_escalated: boolean;
  decision: "PENDING" | "APPROVED" | "REJECTED" | "SKIPPED" | string;
  notes: string;
  sla_due_at?: string | null;
  acted_at?: string | null;
  created_at: string;
}

export interface LeaveRequest {
  id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string;
  leave_type_id: string;
  leave_type_code: string;
  leave_type_name: string;
  attendance_status: "LEAVE" | "SICK" | "PERMIT";
  deducts_annual_balance: boolean;
  is_paid: boolean;
  start_date: string;
  end_date: string;
  day_portion: DayPortion;
  total_working_days: number;
  reason: string;
  has_attachment: boolean;
  attachment_name?: string;
  status: LeaveRequestStatus;
  parent_request_id?: string | null;
  cancellation_reason?: string;
  steps?: ApprovalStep[];
  created_at: string;
  updated_at: string;
}

export interface ApprovalDelegation {
  id: string;
  delegator_employee_id: string;
  delegator_code: string;
  delegator_name: string;
  delegatee_employee_id: string;
  delegatee_code: string;
  delegatee_name: string;
  start_date: string;
  end_date: string;
  reason: string;
  is_active: boolean;
  created_at: string;
}

export interface InboxItem {
  request_type: "LEAVE" | "LEAVE_CANCEL" | "ATTENDANCE_CORRECTION" | "OVERTIME";
  request_id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string;
  title: string;
  subtitle: string;
  date_summary: string;
  reason: string;
  original_reason?: string;
  manager_notes?: string;
  day_portion?: DayPortion;
  total_working_days?: number;
  is_paid?: boolean;
  requested_check_in?: string | null;
  requested_check_out?: string | null;
  planned_start_at?: string | null;
  planned_end_at?: string | null;
  planned_minutes?: number;
  multiplier_hours?: number;
  exceeds_limit?: boolean;
  status: string;
  approver_role: string;
  is_delegated: boolean;
  delegated_from_name?: string;
  is_escalated: boolean;
  sla_due_at?: string | null;
  has_attachment: boolean;
  created_at: string;
}

export interface InboxResponse {
  counts: {
    total: number;
    leave: number;
    leave_cancel: number;
    correction: number;
    overtime: number;
  };
  items: InboxItem[];
}

export interface CalendarEvent {
  request_id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name?: string;
  leave_type_code: string;
  leave_type_name: string;
  attendance_status: "LEAVE" | "SICK" | "PERMIT";
  count_calendar_days: boolean;
  start_date: string;
  end_date: string;
  day_portion: DayPortion;
  total_working_days: number;
  status: LeaveRequestStatus;
}

export interface CalendarHoliday {
  id: string;
  holiday_date: string;
  name: string;
  holiday_type: "NATIONAL" | "JOINT_LEAVE" | "COMPANY";
  deducts_annual_leave: boolean;
}

export interface CalendarResponse {
  year: number;
  month: number;
  from: string;
  to: string;
  holidays: CalendarHoliday[];
  events: CalendarEvent[];
}

export interface LeaveReportRow {
  employee_id: string;
  balance_id?: string | null;
  employee_code: string;
  full_name: string;
  department_name: string;
  position_title: string;
  annual_entitled: number;
  annual_used: number;
  annual_pending: number;
  annual_expired: number;
  annual_remaining: number;
  sick_days: number;
  special_days: number;
  unpaid_days: number;
  total_requests: number;
}

export interface LeaveReportResult {
  year: number;
  rows: LeaveReportRow[];
}

export const LEAVE_STATUS_LABEL: Record<string, string> = {
  PENDING_MANAGER: "Menunggu Atasan",
  PENDING_HR: "Menunggu HR",
  APPROVED: "Disetujui",
  REJECTED: "Ditolak",
  CANCEL_REQUESTED: "Minta Dibatalkan",
  CANCELLED: "Dibatalkan",
};

export const LEAVE_STATUS_TONE: Record<string, "success" | "warning" | "danger" | "info" | "neutral"> = {
  PENDING_MANAGER: "warning",
  PENDING_HR: "info",
  APPROVED: "success",
  REJECTED: "danger",
  CANCEL_REQUESTED: "warning",
  CANCELLED: "neutral",
};

export const DAY_PORTION_LABEL: Record<DayPortion, string> = {
  FULL: "Hari penuh",
  HALF_AM: "Setengah hari (Pagi)",
  HALF_PM: "Setengah hari (Siang)",
};

export const LEDGER_TYPE_LABEL: Record<string, string> = {
  ACCRUAL: "Akrual Tahunan",
  DEDUCTION: "Pemakaian Cuti",
  REFUND: "Pengembalian Saldo",
  JOINT_LEAVE: "Potongan Cuti Bersama",
  EXPIRED: "Hangus Akhir Tahun",
  MANUAL_ADJUSTMENT: "Penyesuaian HR",
};

export const STEP_DECISION_LABEL: Record<string, string> = {
  PENDING: "Menunggu",
  APPROVED: "Disetujui",
  REJECTED: "Ditolak",
  SKIPPED: "Dilewati",
};

export function formatDays(v: number): string {
  if (!Number.isFinite(v)) return "0";
  const rounded = Math.round(v * 100) / 100;
  if (Number.isInteger(rounded)) return String(rounded);
  return String(rounded);
}

export function estimateWorkdays(
  startISO: string,
  endISO: string,
  dayPortion: DayPortion,
  countCalendar: boolean,
  holidaySet: Set<string>,
  workDays: number[] = [1, 2, 3, 4, 5],
): number {
  if (!startISO || !endISO || endISO < startISO) return 0;
  const start = new Date(`${startISO}T00:00:00`);
  const end = new Date(`${endISO}T00:00:00`);
  if (Number.isNaN(start.getTime()) || Number.isNaN(end.getTime())) return 0;
  const wdSet = new Set(workDays.length > 0 ? workDays : [1, 2, 3, 4, 5]);
  let count = 0;
  const cur = new Date(start);
  while (cur <= end) {
    const iso = `${cur.getFullYear()}-${String(cur.getMonth() + 1).padStart(2, "0")}-${String(cur.getDate()).padStart(2, "0")}`;
    if (countCalendar) {
      count++;
    } else {
      const jsDay = cur.getDay();
      const isoDay = jsDay === 0 ? 7 : jsDay;
      if (wdSet.has(isoDay) && !holidaySet.has(iso)) {
        count++;
      }
    }
    cur.setDate(cur.getDate() + 1);
  }
  if (count === 0) return 0;
  if (dayPortion === "HALF_AM" || dayPortion === "HALF_PM") return 0.5;
  return count;
}

export function delegationStatusMeta(
  d: Pick<ApprovalDelegation, "is_active" | "start_date" | "end_date">,
  todayISO: string,
): { label: string; tone: "success" | "info" | "neutral" } {
  if (!d.is_active) return { label: "Nonaktif", tone: "neutral" };
  if (d.end_date < todayISO) return { label: "Berakhir", tone: "neutral" };
  if (d.start_date > todayISO) return { label: "Terjadwal", tone: "info" };
  return { label: "Aktif", tone: "success" };
}

export function formatTimeClock(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";
  return new Intl.DateTimeFormat("id-ID", {
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(d);
}

export function formatDateTimeShort(iso?: string | null): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return new Intl.DateTimeFormat("id-ID", {
    day: "2-digit",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(d);
}
