export type ComponentCategory = "EARNING" | "DEDUCTION" | "COMPANY_CONTRIBUTION" | "ADJUSTMENT";
export type CalculationType =
  | "FIXED"
  | "PERCENTAGE_BASE"
  | "PERCENTAGE_GROSS"
  | "ATTENDANCE_BASED"
  | "OVERTIME_PP35"
  | "PRORATA"
  | "STATUTORY_BPJS"
  | "STATUTORY_PPH21";
export type PeriodStatus = "DRAFT" | "CALCULATING" | "CALCULATED" | "VERIFIED" | "APPROVED" | "LOCKED";
export type TaxMethod = "GROSS" | "GROSS_UP" | "NET";

export interface PayrollComponent {
  id: string;
  code: string;
  name: string;
  category: ComponentCategory;
  calculation_type: CalculationType;
  is_fixed_wage: boolean;
  is_taxable: boolean;
  default_value: number;
  cap_amount?: number | null;
  is_system: boolean;
  sort_order: number;
  is_active: boolean;
}

export interface EmployeeSalaryComponent {
  id: string;
  employee_id: string;
  component_id: string;
  component_code: string;
  component_name: string;
  category: ComponentCategory;
  calculation_type: CalculationType;
  is_fixed_wage: boolean;
  amount_or_rate: number;
  effective_start_date: string;
  effective_end_date?: string | null;
  notes: string;
  created_at: string;
}

export interface SalaryStructureSummary {
  employee_id: string;
  employee_code: string;
  full_name: string;
  department_name: string;
  position_title: string;
  employment_status: string;
  tax_method: TaxMethod;
  ptkp_status: string;
  has_bank_account: boolean;
  component_count: number;
  total_fixed_wage: number;
  last_effective_date?: string | null;
}

export interface EmployeeStructureResponse {
  employee_id: string;
  employee_code: string;
  full_name: string;
  department_name: string;
  position_title: string;
  tax_method: TaxMethod;
  ptkp_status: string;
  total_fixed_wage: number;
  active: EmployeeSalaryComponent[];
  history: EmployeeSalaryComponent[];
}

export interface PayrollPeriod {
  id: string;
  period_code: string;
  name: string;
  attendance_start_date: string;
  attendance_end_date: string;
  payment_date: string;
  status: PeriodStatus;
  calculation_error?: string;
  total_employees: number;
  total_gross: number;
  total_deductions: number;
  total_net: number;
  total_company_cost: number;
  notes: string;
  verified_by?: string | null;
  verified_by_name?: string | null;
  verified_at?: string | null;
  approved_by?: string | null;
  approved_by_name?: string | null;
  approved_at?: string | null;
  locked_by?: string | null;
  locked_by_name?: string | null;
  locked_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface PeriodVariance {
  previous_period_code: string;
  previous_total_net: number;
  previous_total_gross: number;
  delta_net: number;
  delta_net_pct: number;
  delta_gross: number;
  delta_gross_pct: number;
  flagged: boolean;
}

export interface PeriodDetailResponse {
  period: PayrollPeriod;
  variance?: PeriodVariance | null;
}

export interface EmployeeSnapshot {
  employee_id: string;
  employee_code: string;
  full_name: string;
  email: string;
  department_id: string;
  department_name: string;
  position_title: string;
  employment_type: string;
  join_date: string;
  resign_date?: string | null;
  bank_name: string;
  bank_code: string;
  account_holder_name: string;
  account_number_last4: string;
  ptkp_status: string;
  tax_method: TaxMethod;
  has_npwp: boolean;
}

export interface PayrollRecordItem {
  id: string;
  payroll_record_id: string;
  component_id?: string | null;
  component_code: string;
  component_name: string;
  category: ComponentCategory;
  amount: number;
  formula_note: string;
  sort_order: number;
}

export interface PayrollRecord {
  id: string;
  payroll_period_id: string;
  employee_id: string;
  employee_snapshot: EmployeeSnapshot;
  working_days: number;
  present_days: number;
  paid_leave_days: number;
  unpaid_leave_days: number;
  absent_days: number;
  late_minutes: number;
  overtime_multiplier_hours: number;
  prorata_factor: number;
  gross_earnings: number;
  taxable_gross: number;
  total_deductions: number;
  total_company_contributions: number;
  pph21_amount: number;
  tax_allowance: number;
  tax_method: TaxMethod;
  net_take_home_pay: number;
  is_locked: boolean;
  items?: PayrollRecordItem[];
  created_at: string;
}

export interface Payslip {
  id: string;
  payroll_record_id: string;
  payroll_period_id: string;
  period_code: string;
  period_name: string;
  payment_date: string;
  attendance_start_date: string;
  attendance_end_date: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name: string;
  position_title: string;
  payslip_number: string;
  checksum_sha256: string;
  gross_earnings: number;
  total_deductions: number;
  net_take_home_pay: number;
  tax_method: TaxMethod;
  published_at: string;
  record?: PayrollRecord | null;
}

export interface PayrollAdjustment {
  id: string;
  employee_id: string;
  employee_code: string;
  employee_name: string;
  department_name: string;
  reference_period_id?: string | null;
  reference_period_code?: string | null;
  applied_period_id?: string | null;
  applied_period_code?: string | null;
  adjustment_type: "ADDITION" | "DEDUCTION";
  is_taxable: boolean;
  amount: number;
  reason: string;
  status: "PENDING" | "APPLIED" | "CANCELLED";
  created_at: string;
}

// --- Reports & Dashboard Types ---

export interface PayrollTrendPoint {
  period_code: string;
  period_name: string;
  status: PeriodStatus;
  total_employees: number;
  total_gross: number;
  total_net: number;
  total_pph21: number;
  total_company_cost: number;
}

export interface DashboardPeriodCard {
  id: string;
  period_code: string;
  name: string;
  status: PeriodStatus;
  payment_date: string;
  total_employees: number;
  total_gross: number;
  total_net: number;
  total_company_cost: number;
}

export interface DashboardResponse {
  generated_at: string;
  today_date: string;
  admin?: {
    total_users: number;
    active_users: number;
    pending_activation_users: number;
    locked_users: number;
    disabled_users: number;
    totp_enabled_users: number;
    totp_required_missing: number;
    total_roles: number;
    high_audit_24h: number;
    recent_high_audits: Array<{
      id: string;
      action: string;
      entity_type: string;
      severity: string;
      actor_email: string;
      created_at: string;
    }>;
  } | null;
  employee?: {
    today_status: string;
    check_in_at?: string | null;
    check_out_at?: string | null;
    annual_leave_remaining: number;
    active_requests: number;
    pending_leaves: number;
    pending_corrections: number;
    pending_overtimes: number;
    month_present_days: number;
    month_late_days: number;
    month_overtime_hours: number;
    latest_payslip?: {
      id: string;
      period_code: string;
      period_name: string;
      payment_date: string;
      net_take_home_pay: number;
    } | null;
    upcoming_holidays: Array<{
      holiday_date: string;
      name: string;
      holiday_type: string;
    }>;
  } | null;
  manager?: {
    team_size: number;
    present_today: number;
    late_today: number;
    on_leave_today: number;
    not_checked_in: number;
    active_delegation: boolean;
    pending_leaves: number;
    pending_corrections: number;
    pending_overtimes: number;
    team_members: Array<{
      employee_id: string;
      employee_code: string;
      full_name: string;
      position_title: string;
      today_status: string;
      work_mode?: string;
      check_in_at?: string | null;
    }>;
  } | null;
  hr?: {
    active_headcount: number;
    permanent_count: number;
    pkwt_count: number;
    probation_count: number;
    expiring_pkwt_30d: number;
    expiring_pkwt_60d: number;
    present_today: number;
    attendance_rate_pct: number;
    pending_anomalies: number;
    pending_hr_leaves: number;
    expiring_contracts: Array<{
      employee_id: string;
      employee_code: string;
      full_name: string;
      department_name: string;
      position_title: string;
      end_date: string;
      days_remaining: number;
    }>;
    department_headcount: Array<{
      department_name: string;
      active_count: number;
    }>;
  } | null;
  payroll?: {
    active_period?: DashboardPeriodCard | null;
    awaiting_verification?: DashboardPeriodCard | null;
    awaiting_approval?: DashboardPeriodCard | null;
    awaiting_lock?: DashboardPeriodCard | null;
    variance_net_pct?: number | null;
    pending_adjustments: number;
    missing_bank_count: number;
    missing_salary_count: number;
    trend: PayrollTrendPoint[];
  } | null;
  director?: {
    turnover_rate_12m_pct: number;
    overtime_hours_month: number;
  } | null;
}

export interface HRReportResponse {
  year: number;
  total_active: number;
  permanent_count: number;
  pkwt_count: number;
  joined_this_year: number;
  exited_this_year: number;
  turnover_rate_pct: number;
  departments: Array<{
    department_id: string;
    department_name: string;
    active_count: number;
    permanent_count: number;
    pkwt_count: number;
    late_days_month: number;
    leave_days_year: number;
  }>;
  expiring_contracts: Array<{
    employee_id: string;
    employee_code: string;
    full_name: string;
    department_name: string;
    position_title: string;
    end_date: string;
    days_remaining: number;
  }>;
  monthly_movement: Array<{
    month: string;
    joined: number;
    exited: number;
  }>;
}

export interface PayrollReportResponse {
  year: number;
  period_count: number;
  total_gross: number;
  total_deductions: number;
  total_net: number;
  total_pph21: number;
  total_bpjs_employee: number;
  total_bpjs_company: number;
  total_company_cost: number;
  trend: PayrollTrendPoint[];
  departments: Array<{
    department_name: string;
    employee_count: number;
    total_gross: number;
    total_net: number;
    total_pph21: number;
    total_company_cost: number;
  }>;
  tax_summary: Array<{
    period_code: string;
    period_name: string;
    status: PeriodStatus;
    employee_count: number;
    total_pph21: number;
    bpjs_employee: number;
    bpjs_company: number;
  }>;
}

export const PERIOD_STATUS_LABEL: Record<PeriodStatus, string> = {
  DRAFT: "Draf",
  CALCULATING: "Menghitung…",
  CALCULATED: "Terhitung",
  VERIFIED: "Terverifikasi",
  APPROVED: "Disetujui",
  LOCKED: "Terkunci (Final)",
};

export const PERIOD_STATUS_TONE: Record<PeriodStatus, "neutral" | "info" | "warning" | "success" | "danger"> = {
  DRAFT: "neutral",
  CALCULATING: "warning",
  CALCULATED: "info",
  VERIFIED: "info",
  APPROVED: "success",
  LOCKED: "success",
};

export const CATEGORY_LABEL: Record<ComponentCategory, string> = {
  EARNING: "Pendapatan",
  DEDUCTION: "Potongan",
  COMPANY_CONTRIBUTION: "Iuran Perusahaan",
  ADJUSTMENT: "Penyesuaian / Rapel",
};

export const CALC_TYPE_LABEL: Record<CalculationType, string> = {
  FIXED: "Nominal Tetap",
  PERCENTAGE_BASE: "% Gaji Pokok",
  PERCENTAGE_GROSS: "% Bruto",
  ATTENDANCE_BASED: "Per Hari Hadir",
  OVERTIME_PP35: "Lembur PP 35/2021",
  PRORATA: "Prorata Hari Kerja",
  STATUTORY_BPJS: "BPJS Otomatis (% + Cap)",
  STATUTORY_PPH21: "PPh 21 TER / Psl 17",
};

export const TAX_METHOD_LABEL: Record<TaxMethod, string> = {
  GROSS: "Gross",
  GROSS_UP: "Gross-Up",
  NET: "Net",
};

export function isPercentageCalcType(calcType: CalculationType | string): boolean {
  return (
    calcType === "PERCENTAGE_BASE" ||
    calcType === "PERCENTAGE_GROSS" ||
    calcType === "STATUTORY_BPJS"
  );
}

export function formatComponentRate(amount: number, calcType: CalculationType | string): string {
  if (isPercentageCalcType(calcType)) {
    const val = Number.isFinite(amount) ? amount : 0;
    return `${Number(val.toFixed(4))}%`;
  }
  return formatIDR(amount);
}

const IDR_FMT = new Intl.NumberFormat("id-ID", {
  style: "currency",
  currency: "IDR",
  maximumFractionDigits: 0,
});

export function formatIDR(amount: number): string {
  if (!Number.isFinite(amount)) return IDR_FMT.format(0);
  const rounded = Math.round(amount);
  return IDR_FMT.format(rounded === 0 ? 0 : rounded);
}

export function formatCompactIDR(amount: number): string {
  if (!Number.isFinite(amount)) return formatIDR(0);
  const abs = Math.abs(amount);
  const sign = amount < 0 && abs >= 0.5 ? "-" : "";
  if (abs >= 999_950_000) {
    return `${sign}Rp ${(abs / 1_000_000_000).toFixed(2).replace(".", ",")} M`;
  }
  if (abs >= 1_000_000) {
    return `${sign}Rp ${(abs / 1_000_000).toFixed(1).replace(".", ",")} Jt`;
  }
  return formatIDR(amount);
}
