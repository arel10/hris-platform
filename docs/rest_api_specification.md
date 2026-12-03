# REST API Specification — Aplikasi HR Management (HRIS)

**Base URL:** `/api/v1`  
**Format:** JSON (`Content-Type: application/json`), kecuali upload file (`multipart/form-data`)  
**Zona Waktu:** Input & output timestamp menggunakan ISO-8601 UTC (`2026-12-03T01:00:00Z`); tanggal kalender menggunakan `YYYY-MM-DD`.

---

## 1. Standar Response, Pagination & Error

### Response Sukses (Single Resource)
```json
{
  "data": {
    "id": "01938a4c-...",
    "full_name": "Budi Santoso"
  },
  "meta": {
    "request_id": "req_9f82a1"
  }
}
```

### Response Sukses (List + Pagination)
```json
{
  "data": [],
  "meta": {
    "page": 1,
    "per_page": 20,
    "total_items": 245,
    "total_pages": 13,
    "request_id": "req_9f82a2"
  }
}
```

### Response Error Standar
```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "Data yang dikirim tidak valid.",
    "details": [
      { "field": "start_date", "issue": "Tidak boleh kurang dari hari ini" }
    ]
  },
  "meta": {
    "request_id": "req_9f82a3"
  }
}
```

### Kode Status HTTP Utama
* `200 OK` / `201 Created` / `202 Accepted` (untuk background job seperti batch payroll & import Excel)
* `400 Bad Request` — Validasi gagal / pelanggaran *business rule*
* `401 Unauthorized` — Token tidak valid, kedaluwarsa, atau belum menyelesaikan verifikasi 2FA
* `403 Forbidden` — Tidak memiliki permission atau di luar *access scope* (misal Manager mengakses karyawan tim lain)
* `404 Not Found` — Resource tidak ditemukan (juga dipakai untuk mencegah enumerasi data sensitif di luar scope)
* `409 Conflict` — Duplikasi data (email/NIK), overlap tanggal cuti, atau percobaan ubah payroll yang sudah `LOCKED`
* `429 Too Many Requests` — Rate limit terlampaui

---

## 2. Daftar Endpoint per Modul

### A. Authentication, Onboarding & 2FA (`/auth`)

| Method | Endpoint | Deskripsi | Akses |
|---|---|---|---|
| `POST` | `/auth/login` | Login email + password. Jika 2FA aktif, kembalikan `requires_2fa: true` dan `temp_token` | Publik |
| `POST` | `/auth/2fa/verify` | Verifikasi kode TOTP 6 digit (atau recovery code) untuk menerbitkan sesi penuh | Temp Token |
| `POST` | `/auth/2fa/setup` | Menghasilkan QR URI & secret TOTP untuk aktivasi 2FA | Authenticated |
| `POST` | `/auth/2fa/confirm` | Konfirmasi kode TOTP pertama kali & kembalikan daftar recovery codes | Authenticated |
| `POST` | `/auth/activate` | Aktivasi akun karyawan baru via token email & set password awal (+ redirect setup 2FA jika role wajib) | Publik (Token) |
| `POST` | `/auth/refresh` | Rotasi access token menggunakan refresh token dari `HttpOnly` cookie | Cookie |
| `POST` | `/auth/logout` | Mencabut refresh token aktif & membersihkan cookie | Authenticated |
| `GET` | `/auth/me` | Profil user aktif, role, daftar permission + scope, dan status 2FA | Authenticated |
| `PATCH` | `/auth/me/password` | Ubah password mandiri oleh karyawan | Authenticated |

**Contoh Payload `POST /auth/activate`:**
```json
{
  "token": "raw_one_time_activation_token",
  "new_password": "StrongPassword!2026"
}
```

---

### B. Master Organisasi & Pengaturan Sistem (`/system`, `/org`)

| Method | Endpoint | Deskripsi | Permission |
|---|---|---|---|
| `GET/POST` | `/org/departments` | Daftar & tambah departemen | `org.read` / `org.manage` |
| `PATCH` | `/org/departments/:id` | Ubah departemen | `org.manage` |
| `GET/POST` | `/org/positions` | Daftar & tambah jabatan | `org.read` / `org.manage` |
| `GET/POST` | `/org/office-locations` | Daftar & tambah lokasi kantor (lat, lng, radius geofence) | `org.read` / `system.manage` |
| `GET/POST` | `/org/holidays` | Daftar & tambah hari libur nasional/cuti bersama | `org.read` / `attendance.manage` |
| `GET/POST` | `/system/roles` | Daftar role & konfigurasi matriks permission + scope | `system.manage` |
| `GET` | `/system/audit-logs` | Telusuri log audit (filter: actor, action, entity, date range) | `audit.read` |

---

### C. Employee Management (`/employees`)

| Method | Endpoint | Deskripsi | Permission |
|---|---|---|---|
| `GET` | `/employees` | Daftar karyawan (otomatis difilter sesuai *scope*: `ALL` / `DIRECT_REPORTS` / `SELF`) | `employee.read` |
| `POST` | `/employees` | Tambah karyawan baru + otomatis buat akun login & antrekan email aktivasi | `employee.create` |
| `GET` | `/employees/:id` | Detail profil & pekerjaan karyawan (field sensitif disembunyikan jika tak berhak) | `employee.read` |
| `PATCH` | `/employees/:id` | Perbarui profil umum karyawan (karyawan bisa update kontak/alamat sendiri via `/employees/me`) | `employee.update` |
| `POST` | `/employees/:id/employments` | Catat mutasi, promosi, perpanjangan PKWT, atau perubahan atasan (membuat baris histori baru) | `employee.update` |
| `PATCH` | `/employees/:id/status` | Ubah status kepegawaian (termasuk Offboarding → otomatis menonaktifkan akun login) | `employee.status` |
| `GET/PUT` | `/employees/:id/bank-tax` | Lihat/ubah data rekening bank, NPWP, PTKP, BPJS, metode PPh 21 | `employee.payroll_info.read/update` |
| `GET/POST` | `/employees/:id/documents` | Daftar dokumen & unggah dokumen privat ke S3 | `employee.document.read/manage` |
| `GET` | `/employees/:id/documents/:docId/download` | Hasilkan *Pre-signed URL* (berlaku 3 menit) + catat di audit log | `employee.document.read` |
| `POST` | `/employees/import` | Upload Excel massal (mode `dry_run=true` untuk pratinjau validasi, `false` untuk eksekusi) | `employee.import` |
| `GET` | `/employees/export` | Export daftar karyawan ke `.xlsx` atau `.pdf` | `employee.export` |

---

### D. Attendance & Overtime (`/attendance`, `/overtime`)

| Method | Endpoint | Deskripsi | Permission |
|---|---|---|---|
| `POST` | `/attendance/check-in` | Catat check-in (work_mode, lat, lng, accuracy_m, selfie opsional) | `attendance.checkin` |
| `POST` | `/attendance/check-out` | Catat check-out (lat, lng, accuracy_m, selfie opsional) | `attendance.checkin` |
| `GET` | `/attendance/records` | Riwayat absensi (filter: tanggal, employee_id, status, `requires_review=true`) | `attendance.read` |
| `GET` | `/attendance/recap` | Rekap kehadiran periode cut-off (hadir, telat, izin, sakit, cuti, alpa, lembur) | `attendance.recap` |
| `GET` | `/attendance/export` | Export laporan/rekap absensi ke Excel | `attendance.export` |
| `POST` | `/attendance/corrections` | Ajukan koreksi absensi | `attendance.correction.create` |
| `GET` | `/attendance/corrections` | Daftar pengajuan koreksi | `attendance.correction.read` |
| `POST` | `/attendance/corrections/:id/decision` | Approve / Reject koreksi (`{ "decision": "APPROVED", "notes": "..." }`) | `attendance.correction.approve` |
| `GET/POST` | `/overtime/requests` | Daftar & ajukan lembur (SPL) | `overtime.read` / `overtime.create` |
| `POST` | `/overtime/requests/:id/decision` | Approve / Reject pengajuan lembur | `overtime.approve` |

**Contoh Payload `POST /attendance/check-in`:**
```json
{
  "work_mode": "OFFICE",
  "latitude": 0.5070677,
  "longitude": 101.4477793,
  "gps_accuracy_meters": 18.5,
  "notes": "Masuk kantor pusat"
}
```

---

### E. Leave & Approval Delegation (`/leaves`, `/approvals`)

| Method | Endpoint | Deskripsi | Permission |
|---|---|---|---|
| `GET/POST` | `/leaves/types` | Daftar & konfigurasi jenis cuti | `leave.read` / `leave.config` |
| `GET` | `/leaves/balances` | Lihat saldo & buku besar mutasi cuti (filter tahun & karyawan sesuai scope) | `leave.read` |
| `GET/POST` | `/leaves/requests` | Daftar & ajukan cuti baru | `leave.read` / `leave.create` |
| `POST` | `/leaves/requests/:id/cancel` | Batalkan pengajuan cuti (otomatis refund saldo jika memenuhi syarat) | `leave.create` / `leave.manage` |
| `POST` | `/leaves/requests/:id/decision` | Approve / Reject cuti pada step aktif (Manager atau HR) | `leave.approve.manager` / `leave.approve.hr` |
| `GET` | `/leaves/calendar` | Kalender cuti terverifikasi untuk tampilan bulan (per tim / perusahaan) | `leave.calendar` |
| `GET/POST` | `/approvals/delegations` | Atur delegasi wewenang approval saat Manager cuti | `approval.delegate` |
| `GET` | `/approvals/inbox` | Daftar gabungan seluruh permintaan `PENDING` (cuti, koreksi, lembur) bagi approver | `approval.inbox` |

---

### F. Payroll & Reports (`/payroll`, `/reports`)

| Method | Endpoint | Deskripsi | Permission |
|---|---|---|---|
| `GET/POST` | `/payroll/components` | Master komponen pendapatan & potongan | `payroll.config` |
| `GET/PUT` | `/payroll/employees/:id/structure` | Pengaturan komponen gaji individu karyawan (menyimpan histori efektif) | `payroll.manage` |
| `GET/POST` | `/payroll/periods` | Daftar & buat periode payroll baru (default cut-off tgl 20, bayar tgl 25) | `payroll.read` / `payroll.manage` |
| `POST` | `/payroll/periods/:id/calculate` | Memicu *background job* kalkulasi gaji seluruh karyawan (`202 Accepted`) | `payroll.calculate` |
| `GET` | `/payroll/periods/:id/records` | Daftar hasil kalkulasi per karyawan dalam periode | `payroll.read` |
| `POST` | `/payroll/periods/:id/verify` | Finance menandai periode sebagai `VERIFIED` | `payroll.verify` |
| `POST` | `/payroll/periods/:id/approve` | Pihak berwenang menyetujui periode (`APPROVED`) | `payroll.approve` |
| `POST` | `/payroll/periods/:id/lock` | Kunci permanen (`LOCKED`) & antrekan generate PDF slip gaji | `payroll.lock` |
| `GET/POST` | `/payroll/adjustments` | Buat & lihat koreksi/rapel untuk periode yang sudah terkunci | `payroll.manage` |
| `GET` | `/payroll/payslips` | Daftar slip gaji (Employee hanya melihat miliknya sendiri) | `payslip.read` |
| `GET` | `/payroll/payslips/:id/download` | *Pre-signed URL* (3 menit) untuk unduh PDF slip gaji + audit log | `payslip.read` |
| `GET` | `/payroll/periods/:id/export` | Export format transfer bank (`type=bank`) atau laporan payroll (`type=summary`) | `payroll.export` |
| `GET` | `/reports/dashboard` | Ringkasan KPI sesuai role (headcount, absensi hari ini, pending approval, tren payroll) | `report.dashboard` |
| `GET` | `/reports/hr` | Laporan turnover, komposisi PKWT/Tetap, rekap cuti & keterlambatan | `report.hr` |