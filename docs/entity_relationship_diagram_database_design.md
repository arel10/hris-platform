# Entity Relationship Diagram (ERD) & Desain Database

**DBMS:** PostgreSQL 16  
**Standar Teknis:** Primary Key `UUID` (UUIDv7 disarankan agar ramah indeks B-Tree), Timestamp `TIMESTAMPTZ` (simpan UTC, tampilkan WIB/Asia/Jakarta), Nilai Uang `NUMERIC(15,2)`.

---

## 1. Diagram ERD Lengkap

```mermaid
erDiagram
    ROLES ||--o{ ROLE_PERMISSIONS : has
    PERMISSIONS ||--o{ ROLE_PERMISSIONS : granted_via
    ROLES ||--o{ USERS : assigned_to
    USERS ||--o{ REFRESH_TOKENS : holds
    USERS ||--o{ AUDIT_LOGS : performs
    USERS ||--o| EMPLOYEES : linked_to

    DEPARTMENTS ||--o{ EMPLOYEE_EMPLOYMENTS : belongs_to
    POSITIONS ||--o{ EMPLOYEE_EMPLOYMENTS : holds
    OFFICE_LOCATIONS ||--o{ EMPLOYEE_EMPLOYMENTS : assigned_to
    EMPLOYEES ||--o{ EMPLOYEE_EMPLOYMENTS : has_history
    EMPLOYEES ||--o{ EMPLOYEE_EMPLOYMENTS : manages

    EMPLOYEES ||--o| EMPLOYEE_BANK_ACCOUNTS : has_primary
    EMPLOYEES ||--o| EMPLOYEE_TAX_PROFILES : has_tax_profile
    EMPLOYEES ||--o{ EMPLOYEE_DOCUMENTS : owns

    WORK_SCHEDULES ||--o{ ATTENDANCE_RECORDS : governs
    OFFICE_LOCATIONS ||--o{ ATTENDANCE_RECORDS : checked_at
    EMPLOYEES ||--o{ ATTENDANCE_RECORDS : logs
    ATTENDANCE_RECORDS ||--o{ ATTENDANCE_CORRECTIONS : corrected_by
    EMPLOYEES ||--o{ OVERTIME_REQUESTS : requests

    LEAVE_TYPES ||--o{ LEAVE_BALANCES : defines
    EMPLOYEES ||--o{ LEAVE_BALANCES : owns
    LEAVE_BALANCES ||--o{ LEAVE_BALANCE_LEDGER : tracks
    LEAVE_TYPES ||--o{ LEAVE_REQUESTS : categorizes
    EMPLOYEES ||--o{ LEAVE_REQUESTS : submits

    EMPLOYEES ||--o{ APPROVAL_DELEGATIONS : delegates
    USERS ||--o{ APPROVAL_STEPS : acts_on

    PAYROLL_COMPONENTS ||--o{ EMPLOYEE_SALARY_COMPONENTS : template_for
    EMPLOYEES ||--o{ EMPLOYEE_SALARY_COMPONENTS : receives_structure
    PAYROLL_PERIODS ||--o{ PAYROLL_RECORDS : contains
    EMPLOYEES ||--o{ PAYROLL_RECORDS : paid_in
    PAYROLL_RECORDS ||--o{ PAYROLL_RECORD_ITEMS : itemized_by
    PAYROLL_RECORDS ||--o| PAYSLIPS : generates
    PAYROLL_PERIODS ||--o{ PAYROLL_ADJUSTMENTS : applied_in
    EMPLOYEES ||--o{ PAYROLL_ADJUSTMENTS : adjusted_for
```

---

## 2. Spesifikasi Tabel per Domain

### Domain A: Auth, RBAC & Audit

#### `roles`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `code` | `VARCHAR(50)` | UNIQUE NOT NULL (`SUPER_ADMIN`, `HR`, `MANAGER`, `EMPLOYEE`, `FINANCE`, `DIRECTOR`) |
| `name` | `VARCHAR(100)` | NOT NULL |
| `requires_2fa` | `BOOLEAN` | NOT NULL DEFAULT false (true untuk Super Admin, HR, Finance, Director) |
| `is_system` | `BOOLEAN` | NOT NULL DEFAULT true (mencegah penghapusan role bawaan) |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

#### `permissions`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `code` | `VARCHAR(100)` | UNIQUE NOT NULL (contoh: `employee.read`, `payroll.approve`, `leave.approve.hr`) |
| `module` | `VARCHAR(50)` | NOT NULL (`employee`, `attendance`, `leave`, `payroll`, `report`, `system`) |
| `description` | `TEXT` | Deskripsi fungsi izin |

#### `role_permissions`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `role_id` | `UUID` | PK, FK → `roles(id)` ON DELETE CASCADE |
| `permission_id` | `UUID` | PK, FK → `permissions(id)` ON DELETE CASCADE |
| `access_scope` | `VARCHAR(30)` | NOT NULL (`ALL`, `DEPARTMENT`, `DIRECT_REPORTS`, `SELF`, `NONE`) |

#### `users`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `role_id` | `UUID` | FK → `roles(id)` NOT NULL |
| `email` | `VARCHAR(255)` | UNIQUE NOT NULL (lowercase) |
| `password_hash` | `TEXT` | NULLABLE (kosong saat `PENDING_ACTIVATION`, hash Argon2id setelah aktif) |
| `status` | `VARCHAR(30)` | NOT NULL (`PENDING_ACTIVATION`, `ACTIVE`, `LOCKED`, `DISABLED`) |
| `activation_token_hash` | `TEXT` | Hash SHA-256 token aktivasi akun sekali pakai |
| `activation_expires_at` | `TIMESTAMPTZ` | Masa berlaku tautan aktivasi (48 jam) |
| `totp_secret_enc` | `BYTEA` | Secret TOTP terenkripsi AES-256-GCM |
| `totp_enabled` | `BOOLEAN` | NOT NULL DEFAULT false |
| `recovery_codes_hash` | `JSONB` | Array hash recovery codes 2FA |
| `failed_login_attempts` | `SMALLINT` | NOT NULL DEFAULT 0 |
| `locked_until` | `TIMESTAMPTZ` | NULLABLE |
| `last_login_at` | `TIMESTAMPTZ` | NULLABLE |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

#### `refresh_tokens`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `user_id` | `UUID` | FK → `users(id)` ON DELETE CASCADE |
| `token_hash` | `TEXT` | UNIQUE NOT NULL |
| `family_id` | `UUID` | NOT NULL (untuk deteksi *token reuse attack*) |
| `ip_address` | `INET` | |
| `user_agent` | `TEXT` | |
| `expires_at` | `TIMESTAMPTZ` | NOT NULL |
| `revoked_at` | `TIMESTAMPTZ` | NULLABLE |
| `created_at` | `TIMESTAMPTZ` | NOT NULL |

#### `audit_logs` *(Append-Only)*
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `actor_user_id` | `UUID` | FK → `users(id)` NULLABLE (null jika aksi sistem/cron) |
| `action` | `VARCHAR(100)` | NOT NULL (contoh: `PAYROLL_LOCKED`, `EMPLOYEE_SALARY_UPDATED`, `PAYSLIP_DOWNLOADED`) |
| `entity_type` | `VARCHAR(50)` | NOT NULL |
| `entity_id` | `UUID` | NULLABLE |
| `old_values` | `JSONB` | Snapshot sebelum perubahan (field rahasia di-mask) |
| `new_values` | `JSONB` | Snapshot sesudah perubahan (field rahasia di-mask) |
| `ip_address` | `INET` | |
| `user_agent` | `TEXT` | |
| `created_at` | `TIMESTAMPTZ` | NOT NULL DEFAULT NOW() |

---

### Domain B: Organisasi & Karyawan

#### `departments`, `positions`, `office_locations`, `holidays`
* **`departments`:** `id` (PK), `code` (UNIQUE), `name`, `parent_department_id` (FK self, nullable), `is_active`, `created_at`, `updated_at`.
* **`positions`:** `id` (PK), `code` (UNIQUE), `title`, `grade_level`, `is_active`, `created_at`, `updated_at`.
* **`office_locations`:** `id` (PK), `code` (UNIQUE), `name`, `address`, `latitude` (`NUMERIC(10,7)`), `longitude` (`NUMERIC(10,7)`), `geofence_radius_meters` (`INTEGER` DEFAULT 100), `timezone` (`VARCHAR(50)` DEFAULT `'Asia/Jakarta'`), `is_active`.
* **`holidays`:** `id` (PK), `holiday_date` (`DATE` UNIQUE), `name`, `holiday_type` (`NATIONAL`, `JOINT_LEAVE`, `COMPANY`), `deducts_annual_leave` (`BOOLEAN` DEFAULT false), `created_at`.

#### `employees` *(Profil Umum — Tanpa Data Gaji)*
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `user_id` | `UUID` | UNIQUE FK → `users(id)` |
| `employee_code` | `VARCHAR(30)` | UNIQUE NOT NULL (NIK internal perusahaan) |
| `full_name` | `VARCHAR(150)` | NOT NULL |
| `national_id_enc` | `BYTEA` | NIK KTP terenkripsi AES-256-GCM |
| `national_id_hash` | `VARCHAR(64)` | Blind index HMAC-SHA256 untuk cek duplikasi tanpa dekripsi |
| `personal_email` | `VARCHAR(255)` | NULLABLE |
| `phone_number` | `VARCHAR(30)` | |
| `birth_date` | `DATE` | |
| `gender` | `VARCHAR(20)` | `MALE`, `FEMALE` |
| `marital_status` | `VARCHAR(20)` | `SINGLE`, `MARRIED`, `DIVORCED`, `WIDOWED` |
| `address` | `TEXT` | |
| `emergency_contact_name` | `VARCHAR(150)` | |
| `emergency_contact_phone` | `VARCHAR(30)` | |
| `join_date` | `DATE` | NOT NULL |
| `resign_date` | `DATE` | NULLABLE |
| `employment_status` | `VARCHAR(30)` | NOT NULL (`PROBATION`, `ACTIVE`, `RESIGNED`, `TERMINATED`, `RETIRED`) |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

#### `employee_employments` *(Riwayat Jabatan, Departemen & Kontrak)*
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `employee_id` | `UUID` | FK → `employees(id)` NOT NULL |
| `department_id` | `UUID` | FK → `departments(id)` NOT NULL |
| `position_id` | `UUID` | FK → `positions(id)` NOT NULL |
| `office_location_id` | `UUID` | FK → `office_locations(id)` NOT NULL |
| `manager_id` | `UUID` | FK → `employees(id)` NULLABLE (atasan langsung) |
| `employment_type` | `VARCHAR(20)` | NOT NULL (`PERMANENT`, `PKWT`) |
| `effective_start_date` | `DATE` | NOT NULL |
| `effective_end_date` | `DATE` | NULLABLE (terisi untuk kontrak PKWT atau saat mutasi) |
| `is_current` | `BOOLEAN` | NOT NULL DEFAULT true (Unique partial index: 1 baris `is_current = true` per `employee_id`) |
| `change_reason` | `VARCHAR(100)` | (`ONBOARDING`, `PROMOTION`, `TRANSFER`, `CONTRACT_RENEWAL`, `OFFBOARDING`) |
| `created_at` | `TIMESTAMPTZ` | NOT NULL |

#### `employee_bank_accounts` & `employee_tax_profiles` *(Akses Terbatas HR & Finance)*
* **`employee_bank_accounts`:** `id` (PK), `employee_id` (UNIQUE FK), `bank_name`, `bank_code`, `account_number_enc` (`BYTEA` AES-256-GCM), `account_number_last4` (`VARCHAR(4)` untuk tampilan tersamar), `account_holder_name`, `updated_at`.
* **`employee_tax_profiles`:** `id` (PK), `employee_id` (UNIQUE FK), `npwp_enc` (`BYTEA`), `ptkp_status` (`VARCHAR(10)`, misal `TK/0`, `K/1`), `tax_method` (`VARCHAR(20)`: `GROSS`, `GROSS_UP`, `NET`), `bpjs_kesehatan_no_enc` (`BYTEA`), `bpjs_ketenagakerjaan_no_enc` (`BYTEA`), `updated_at`.

#### `employee_documents`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `employee_id` | `UUID` | FK → `employees(id)` NOT NULL |
| `document_type` | `VARCHAR(50)` | (`KTP`, `NPWP`, `CONTRACT`, `DIPLOMA`, `MEDICAL_CERT`, `OTHER`) |
| `file_name` | `VARCHAR(255)` | NOT NULL |
| `storage_key` | `TEXT` | Path object di S3 privat (bukan URL publik) |
| `mime_type` | `VARCHAR(100)` | NOT NULL |
| `file_size_bytes` | `BIGINT` | NOT NULL |
| `expires_at` | `DATE` | NULLABLE |
| `uploaded_by` | `UUID` | FK → `users(id)` |
| `deleted_at` | `TIMESTAMPTZ` | Soft delete untuk pemulihan dokumen terhapus tidak sengaja |
| `created_at` | `TIMESTAMPTZ` | NOT NULL |

---

### Domain C: Attendance & Overtime

#### `work_schedules`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `name` | `VARCHAR(100)` | Default: `"Regular Mon-Fri 08:00-17:00"` |
| `work_days` | `SMALLINT[]` | Default `{1,2,3,4,5}` (ISO 1=Senin s.d. 5=Jumat) |
| `start_time` | `TIME` | `08:00:00` |
| `end_time` | `TIME` | `17:00:00` |
| `break_minutes` | `INTEGER` | `60` |
| `late_tolerance_minutes` | `INTEGER` | `15` |
| `is_default` | `BOOLEAN` | DEFAULT false |

#### `attendance_records`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `employee_id` | `UUID` | FK → `employees(id)` NOT NULL |
| `attendance_date` | `DATE` | NOT NULL |
| `work_schedule_id` | `UUID` | FK → `work_schedules(id)` |
| `work_mode` | `VARCHAR(20)` | (`OFFICE`, `FIELD`, `WFH`) |
| `check_in_at` | `TIMESTAMPTZ` | NULLABLE |
| `check_in_lat`, `check_in_lng` | `NUMERIC(10,7)` | Koordinat masuk |
| `check_in_accuracy_m` | `NUMERIC(8,2)` | Akurasi GPS dalam meter |
| `check_in_selfie_key` | `TEXT` | Object key S3 (opsional) |
| `check_out_at` | `TIMESTAMPTZ` | NULLABLE |
| `check_out_lat`, `check_out_lng` | `NUMERIC(10,7)` | Koordinat pulang |
| `check_out_selfie_key` | `TEXT` | Object key S3 (opsional) |
| `office_location_id` | `UUID` | FK → `office_locations(id)` NULLABLE |
| `is_outside_geofence` | `BOOLEAN` | DEFAULT false |
| `requires_review` | `BOOLEAN` | DEFAULT false (flag anomali untuk HR) |
| `late_minutes` | `INTEGER` | DEFAULT 0 |
| `work_duration_minutes` | `INTEGER` | DEFAULT 0 |
| `status` | `VARCHAR(30)` | (`PRESENT`, `LATE`, `INCOMPLETE`, `ABSENT`, `LEAVE`, `SICK`, `PERMIT`, `HOLIDAY`) |
| `client_ip` | `INET` | |
| `user_agent` | `TEXT` | |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

*Constraint:* `UNIQUE (employee_id, attendance_date)`.

#### `attendance_corrections`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `employee_id` | `UUID` | FK → `employees(id)` NOT NULL |
| `attendance_record_id` | `UUID` | FK → `attendance_records(id)` NULLABLE (null jika lupa check-in total) |
| `attendance_date` | `DATE` | NOT NULL |
| `requested_check_in` | `TIMESTAMPTZ` | |
| `requested_check_out` | `TIMESTAMPTZ` | |
| `reason` | `TEXT` | NOT NULL |
| `attachment_key` | `TEXT` | Bukti pendukung opsional |
| `status` | `VARCHAR(30)` | (`PENDING`, `APPROVED`, `REJECTED`, `CANCELLED`) |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

#### `overtime_requests`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `employee_id` | `UUID` | FK → `employees(id)` NOT NULL |
| `overtime_date` | `DATE` | NOT NULL |
| `day_type` | `VARCHAR(20)` | (`WORKDAY`, `REST_OR_HOLIDAY`) |
| `planned_start_at`, `planned_end_at` | `TIMESTAMPTZ` | NOT NULL |
| `approved_minutes` | `INTEGER` | Durasi final setelah validasi check-out |
| `calculated_multiplier_hours` | `NUMERIC(6,2)` | Total jam pengali sesuai PP 35/2021 (misal 2 jam hari kerja = 1.5 + 2.0 = 3.5 jam pengali) |
| `reason` | `TEXT` | NOT NULL |
| `status` | `VARCHAR(30)` | (`PENDING`, `APPROVED`, `REJECTED`, `CANCELLED`) |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

---

### Domain D: Leave & Approval Workflow

#### `leave_types`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `code` | `VARCHAR(30)` | UNIQUE (`ANNUAL`, `SICK`, `MATERNITY`, `MARRIAGE`, `BEREAVEMENT`, `UNPAID`, dll.) |
| `name` | `VARCHAR(100)` | NOT NULL |
| `default_annual_quota` | `NUMERIC(5,2)` | `12.00` untuk tahunan |
| `deducts_annual_balance` | `BOOLEAN` | DEFAULT false |
| `is_paid` | `BOOLEAN` | DEFAULT true (`false` untuk `UNPAID`) |
| `requires_attachment` | `BOOLEAN` | DEFAULT false (misal surat dokter) |
| `min_tenure_months` | `SMALLINT` | DEFAULT 0 (`12` untuk cuti tahunan standar UU, dapat diubah ke `3` bila prorata) |
| `is_active` | `BOOLEAN` | DEFAULT true |

#### `leave_balances` & `leave_balance_ledger`
* **`leave_balances`:** `id` (PK), `employee_id` (FK), `leave_type_id` (FK), `year` (`SMALLINT`), `entitled_days` (`NUMERIC(5,2)`), `used_days` (`NUMERIC(5,2)`), `pending_days` (`NUMERIC(5,2)`), `expired_days` (`NUMERIC(5,2)`), `updated_at`. *Constraint:* `UNIQUE (employee_id, leave_type_id, year)`.
* **`leave_balance_ledger` *(Append-Only)*:** `id` (PK), `leave_balance_id` (FK), `leave_request_id` (FK nullable), `entry_type` (`ACCRUAL`, `DEDUCTION`, `REFUND`, `JOINT_LEAVE`, `EXPIRED`, `MANUAL_ADJUSTMENT`), `delta_days` (`NUMERIC(5,2)`), `notes`, `created_by`, `created_at`.

#### `leave_requests`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `employee_id` | `UUID` | FK → `employees(id)` NOT NULL |
| `leave_type_id` | `UUID` | FK → `leave_types(id)` NOT NULL |
| `start_date`, `end_date` | `DATE` | NOT NULL |
| `total_working_days` | `NUMERIC(5,2)` | Dihitung otomatis melewati akhir pekan & `holidays` |
| `reason` | `TEXT` | NOT NULL |
| `attachment_key` | `TEXT` | S3 key (opsional/wajib tergantung `leave_types`) |
| `status` | `VARCHAR(30)` | (`PENDING_MANAGER`, `PENDING_HR`, `APPROVED`, `REJECTED`, `CANCELLED`) |
| `parent_request_id` | `UUID` | FK self (nullable, untuk jejak revisi) |
| `created_at`, `updated_at` | `TIMESTAMPTZ` | NOT NULL |

#### `approval_steps` & `approval_delegations`
* **`approval_steps`:** `id` (PK), `request_type` (`LEAVE`, `ATTENDANCE_CORRECTION`, `OVERTIME`, `PAYROLL`), `request_id` (`UUID` NOT NULL), `step_order` (`SMALLINT`), `approver_role` (`MANAGER`, `HR`, `FINANCE`, `DIRECTOR`), `assigned_approver_id` (FK → `users(id)`), `acted_by_user_id` (FK → `users(id)` nullable, diisi jika disetujui oleh delegasi/eskalasi), `is_delegated` (`BOOLEAN`), `is_escalated` (`BOOLEAN`), `decision` (`PENDING`, `APPROVED`, `REJECTED`, `SKIPPED`), `notes`, `sla_due_at` (`TIMESTAMPTZ`), `acted_at` (`TIMESTAMPTZ`).
* **`approval_delegations`:** `id` (PK), `delegator_employee_id` (FK), `delegatee_employee_id` (FK), `start_date` (`DATE`), `end_date` (`DATE`), `is_active` (`BOOLEAN`), `created_at`.

---

### Domain E: Payroll (Immutable Ledger)

#### `payroll_components` & `employee_salary_components`
* **`payroll_components`:** `id` (PK), `code` (UNIQUE), `name`, `category` (`EARNING`, `DEDUCTION`, `COMPANY_CONTRIBUTION`), `calculation_type` (`FIXED`, `PERCENTAGE_BASE`, `PERCENTAGE_GROSS`, `ATTENDANCE_BASED`, `OVERTIME_PP35`), `is_fixed_wage` (`BOOLEAN` — penanda dasar hitung lembur $1/173$), `is_taxable` (`BOOLEAN`), `default_value` (`NUMERIC(15,4)`), `is_active`.
* **`employee_salary_components`:** `id` (PK), `employee_id` (FK), `component_id` (FK), `amount_or_rate` (`NUMERIC(15,4)`), `effective_start_date` (`DATE`), `effective_end_date` (`DATE` nullable — menjaga riwayat kenaikan gaji), `created_by`, `created_at`.

#### `payroll_periods`
| Kolom | Tipe Data | Constraint / Keterangan |
|---|---|---|
| `id` | `UUID` | PK |
| `period_code` | `VARCHAR(20)` | UNIQUE NOT NULL (contoh: `2026-12`) |
| `attendance_start_date` | `DATE` | Tgl 21 bulan sebelumnya |
| `attendance_end_date` | `DATE` | Tgl 20 bulan berjalan (cut-off) |
| `payment_date` | `DATE` | Tgl 25 bulan berjalan |
| `status` | `VARCHAR(20)` | (`DRAFT`, `CALCULATED`, `VERIFIED`, `APPROVED`, `LOCKED`) |
| `verified_by`, `verified_at` | `UUID`, `TIMESTAMPTZ` | Finance |
| `approved_by`, `approved_at` | `UUID`, `TIMESTAMPTZ` | Director / Authorized |
| `locked_at` | `TIMESTAMPTZ` | Waktu penguncian permanen |

#### `payroll_records`, `payroll_record_items`, `payslips`, `payroll_adjustments`
* **`payroll_records`:** `id` (PK), `payroll_period_id` (FK), `employee_id` (FK), `employee_snapshot` (`JSONB` — membekukan jabatan, departemen, bank last4, metode PPh 21 saat payroll diproses), `working_days`, `present_days`, `unpaid_leave_days`, `overtime_multiplier_hours` (`NUMERIC(6,2)`), `gross_earnings` (`NUMERIC(15,2)`), `total_deductions` (`NUMERIC(15,2)`), `tax_method` (`VARCHAR(20)`), `net_take_home_pay` (`NUMERIC(15,2)`), `is_locked` (`BOOLEAN` DEFAULT false), `created_at`. *Constraint:* `UNIQUE (payroll_period_id, employee_id)`.
* **`payroll_record_items`:** `id` (PK), `payroll_record_id` (FK), `component_id` (FK nullable), `component_code`, `component_name`, `category` (`EARNING`, `DEDUCTION`, `ADJUSTMENT`), `amount` (`NUMERIC(15,2)` NOT NULL), `formula_note` (`TEXT`).
* **`payslips`:** `id` (PK), `payroll_record_id` (UNIQUE FK), `payslip_number` (UNIQUE), `pdf_storage_key` (`TEXT` — S3 privat), `published_at` (`TIMESTAMPTZ`), `checksum_sha256` (`VARCHAR(64)`).
* **`payroll_adjustments`:** `id` (PK), `employee_id` (FK), `reference_period_id` (FK → periode yang dikoreksi), `applied_period_id` (FK → periode pembayaran rapel/koreksi), `adjustment_type` (`ADDITION`, `DEDUCTION`), `amount` (`NUMERIC(15,2)` NOT NULL), `reason` (`TEXT` NOT NULL), `created_by`, `approved_by`, `created_at`.

---

## 3. Aturan Integritas Database & Indeks Kunci

1. **Proteksi Immutability Payroll di Level Database:** Buat PostgreSQL `BEFORE UPDATE OR DELETE` trigger pada tabel `payroll_records` dan `payroll_record_items` yang menolak modifikasi apabila `is_locked = true`.
2. **Proteksi Append-Only Audit Log:** User database aplikasi hanya diberi hak `INSERT` dan `SELECT` pada tabel `audit_logs` dan `leave_balance_ledger` (tanpa hak `UPDATE` dan `DELETE`).
3. **Indeks Prioritas:**
   * `idx_emp_employments_current` — `UNIQUE (employee_id) WHERE is_current = true`
   * `idx_emp_employments_manager` — `(manager_id) WHERE is_current = true` (mempercepat pengecekan scope tim Manager)
   * `idx_attendance_date_emp` — `(attendance_date, employee_id)`
   * `idx_attendance_review` — `(requires_review, attendance_date) WHERE requires_review = true`
   * `idx_approval_pending` — `(assigned_approver_id, decision) WHERE decision = 'PENDING'`
   * `idx_audit_entity` — `(entity_type, entity_id, created_at DESC)`