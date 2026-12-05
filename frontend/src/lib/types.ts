import type { Me, Scope } from "./api";

export interface Department {
  id: string;
  code: string;
  name: string;
  parent_department_id: string | null;
  parent_name: string | null;
  is_active: boolean;
  employee_count: number;
  created_at: string;
}

export interface Position {
  id: string;
  code: string;
  title: string;
  grade_level: string;
  is_active: boolean;
  employee_count: number;
  created_at: string;
}

export interface OfficeLocation {
  id: string;
  code: string;
  name: string;
  address: string;
  latitude: number;
  longitude: number;
  geofence_radius_meters: number;
  timezone: string;
  is_active: boolean;
  employee_count: number;
  created_at: string;
}

export interface Employment {
  id: string;
  department_id: string;
  department_name: string;
  position_id: string;
  position_title: string;
  office_location_id: string;
  office_location_name: string;
  manager_id: string | null;
  manager_name: string | null;
  employment_type: "PERMANENT" | "PKWT";
  effective_start_date: string;
  effective_end_date: string | null;
  is_current: boolean;
  change_reason: string;
}

export interface EmployeeListItem {
  id: string;
  employee_code: string;
  full_name: string;
  email: string;
  user_status: string;
  employment_status: string;
  join_date: string;
  department_id: string | null;
  department_name: string | null;
  position_id: string | null;
  position_title: string | null;
  office_location_id: string | null;
  office_location_name: string | null;
  manager_id: string | null;
  manager_name: string | null;
  employment_type: string | null;
  phone_number: string;
}

export interface EmployeeDetail {
  id: string;
  user_id: string;
  employee_code: string;
  full_name: string;
  email: string;
  user_status: string;
  personal_email: string | null;
  phone_number: string;
  birth_date: string | null;
  gender: string | null;
  marital_status: string | null;
  address: string;
  emergency_contact_name: string;
  emergency_contact_phone: string;
  join_date: string;
  resign_date: string | null;
  employment_status: string;
  national_id_masked: string | null;
  employment: Employment | null;
  limited: boolean;
}

export interface BankTax {
  bank_name: string;
  bank_code: string;
  account_number: string;
  account_number_last4: string;
  account_holder_name: string;
  npwp: string;
  ptkp_status: string;
  tax_method: string;
  bpjs_kesehatan_no: string;
  bpjs_ketenagakerjaan_no: string;
  has_bank: boolean;
  updated_at: string | null;
}

export interface EmployeeDocument {
  id: string;
  employee_id: string;
  document_type: string;
  file_name: string;
  mime_type: string;
  file_size_bytes: number;
  expires_at: string | null;
  uploaded_by: string | null;
  created_at: string;
}

export interface ImportRowError {
  row: number;
  field: string;
  issue: string;
}

export interface ImportResult {
  dry_run: boolean;
  total_rows: number;
  valid_rows: number;
  created: number;
  committed: boolean;
  activation_emails_queued: number;
  errors: ImportRowError[];
}

export interface RoleOption {
  id: string;
  code: string;
  name: string;
}

export function scopeOf(me: Me, code: string): Scope {
  return me.permissions.find((p) => p.code === code)?.scope ?? "NONE";
}

export function can(me: Me, code: string): boolean {
  return scopeOf(me, code) !== "NONE";
}

export const EMP_STATUS_LABEL: Record<string, string> = {
  ACTIVE: "Aktif",
  PROBATION: "Masa Percobaan",
  ON_LEAVE: "Cuti Panjang",
  RESIGNED: "Resign",
  TERMINATED: "Berhenti",
  RETIRED: "Pensiun",
};

export const EMP_STATUS_STYLE: Record<string, string> = {
  ACTIVE: "badge border-emerald-200 bg-emerald-50 text-emerald-700",
  PROBATION: "badge border-amber-200 bg-amber-50 text-amber-800",
  ON_LEAVE: "badge border-teal-200 bg-teal-50 text-teal-800",
  RESIGNED: "badge border-line bg-subtle text-muted",
  TERMINATED: "badge border-red-200 bg-red-50 text-red-700",
  RETIRED: "badge border-line bg-subtle text-muted",
};

export const DOC_TYPE_LABEL: Record<string, string> = {
  KTP: "KTP",
  NPWP: "NPWP",
  CONTRACT: "Kontrak Kerja",
  DIPLOMA: "Ijazah",
  MEDICAL_CERT: "Surat Kesehatan",
  OTHER: "Lainnya",
};

export const CHANGE_REASON_LABEL: Record<string, string> = {
  ONBOARDING: "Onboarding",
  PROMOTION: "Promosi",
  TRANSFER: "Mutasi",
  CONTRACT_RENEWAL: "Perpanjangan Kontrak",
  OFFBOARDING: "Offboarding",
};

export function formatBytes(n: number): string {
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`;
  return `${(n / (1024 * 1024)).toFixed(2)} MB`;
}
