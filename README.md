# HRIS Platform

Aplikasi HR Management (**Employee, Attendance, Leave, Payroll**) untuk perusahaan. Seluruh dokumen kebutuhan, ERD, kontrak REST API, dan spesifikasi keamanan/UU PDP berada di folder [`docs/`](docs/).

---

## 1. Struktur Monorepo

```text
hris-platform/
├── backend/                          # REST API Go (net/http, pgx/v5, Argon2id, JWT, TOTP)
│   ├── cmd/api/main.go               # Entrypoint: config -> DB -> migrate -> seed -> bootstrap -> HTTP server
│   ├── migrations/                   # Embedded SQL migrations (forward-only, advisory lock)
│   │   ├── 0001_init_auth_rbac_audit.sql
│   │   ├── 0002_indexes.sql
│   │   ├── 0003_org_employee.sql     # Fase 1: departments, positions, offices, employees, employments, bank/tax, documents
│   │   └── 0004_phase1_indexes.sql   # Partial index position_id & office_location_id (WHERE is_current)
│   ├── internal/
│   │   ├── config/                   # Loader env + validasi rahasia, encryption keys & S3/MinIO
│   │   ├── store/                    # Koneksi pgxpool & runner migrasi otomatis
│   │   ├── storage/                  # ObjectStore (MinIO/S3) untuk upload & pre-signed URL dokumen privat
│   │   ├── security/                 # Argon2id, AES-256-GCM (key_version + AAD), BlindIndex HMAC, JWT HS256
│   │   ├── httpx/                    # Envelope JSON standar, error mapping, middleware, rate limiter, paging
│   │   ├── audit/                    # Append-only audit logger + recursive masking field rahasia
│   │   ├── rbac/                     # Principal loader, middleware Authenticate/Require, ScopeResolver + PGEmployeeLookup
│   │   ├── mailer/                   # SMTP client (STARTTLS + timeout; Mailpit lokal)
│   │   ├── auth/                     # Modul autentikasi, aktivasi akun, sesi & 2FA TOTP (Layered Architecture)
│   │   ├── admin/                    # Modul administrasi sistem: roles, users, audit-logs (Layered Architecture)
│   │   ├── org/                      # Modul Fase 1: master Departemen, Jabatan, Lokasi Kantor (Layered Architecture)
│   │   ├── employee/                 # Modul Fase 1: CRUD Karyawan, Riwayat, Bank/Pajak, Dokumen, Import/Export
│   │   └── server/                   # Perakitan dependency, routing /api/v1, & integration test Fase 0 + Fase 1
│   └── Dockerfile
├── frontend/                         # Next.js 16 (App Router) + Tailwind CSS v4 (bertindak sebagai BFF)
│   └── src/
│       ├── proxy.ts                  # BFF middleware: auto-refresh access token & proteksi route
│       ├── lib/                      # Client API (single-flight refresh), server auth guard, menu RBAC
│       ├── components/               # Komponen shell auth, navigasi aktif, tombol logout
│       └── app/                      # Halaman publik (/login, /activate, /setup-2fa) & terproteksi ((app)/)
├── deploy/
│   └── docker-compose.yml            # PostgreSQL 16, MinIO (+ 3 bucket privat + lifecycle 365d), Mailpit
├── docs/                             # PRD, SRS, ERD, REST API Spec, RBAC & UU PDP Spec
├── .env.example
└── .gitignore
```

---

## 2. Alur Kode & Arsitektur

### A. Alur Request End-to-End (BFF → Backend Layered Architecture)

```mermaid
flowchart LR
    B["Browser"] -->|"Cookie HttpOnly (same-origin)"| P["Next.js proxy.ts\n(Auto-refresh token & route guard)"]
    P -->|"Rewrite /api/v1/*"| MW["Go HTTP Middleware\nRequestContext -> Recover -> SecurityHeaders -> OriginCheck"]
    MW -->|"Auth + RBAC"| RBAC["rbac.Middleware\nAuthenticate(Stage) -> Require(Permission) -> ScopeResolver"]
    RBAC --> H["Handler Layer\nDecode JSON / Query / PathUUID"]
    H --> S["Service Layer\nAturan bisnis & orkestrasi transaksi"]
    S -->|"domain.Repository"| R["Repository Layer\nParameterized SQL (pgx) + WithTx"]
    R --> DB[("PostgreSQL 16\n+ Audit Log Append-Only")]
```

**Penjelasan alur per langkah:**
1. **Startup (`backend/cmd/api/main.go`):** Memuat konfigurasi `.env` → konek ke PostgreSQL (`store.Connect`) → menjalankan migrasi SQL dengan advisory lock (`store.Migrate`) → seed 6 role & 47 permission (`rbac.Seed`) → merakit seluruh modul di `server.New` → membuat Super Admin awal jika tabel `users` kosong (`BootstrapSuperAdmin`) → menjalankan HTTP server dengan graceful shutdown.
2. **Next.js BFF (`frontend/src/proxy.ts` & `next.config.ts`):** Browser hanya berkomunikasi ke origin frontend (`http://localhost:3000`). Path `/api/v1/*` diteruskan ke Go backend via rewrite sehingga cookie `HttpOnly` tetap same-origin. Bila cookie `hris_access` (15 menit) habis tetapi `hris_refresh` masih ada, `proxy.ts` otomatis melakukan rotasi token sebelum merender Server Component.
3. **Middleware Chain (`internal/httpx` & `internal/rbac`):**
   - `RequestContext` membuat `request_id`, membaca IP klien (hanya percaya `X-Forwarded-For` dari proxy lokal/privat), dan `User-Agent`.
   - `Recover` menangkap panic agar server tidak crash.
   - `SecurityHeaders` menyisipkan `X-Content-Type-Options`, `X-Frame-Options`, `CSP`, `HSTS`.
   - `OriginCheck` menolak request mutasi lintas origin (proteksi CSRF di atas `SameSite=Lax`).
   - `rbac.Authenticate` memverifikasi JWT & *stage* sesi (`full`, `setup_2fa`, `pending_2fa`) lalu memuat `Principal` + daftar permission terbaru dari DB.
   - `rbac.Require(permission)` mengecek pasangan `(permission_code, access_scope)`, menjalankan `ScopeResolver`, dan mencatat `ACCESS_DENIED` ke `audit_logs` bila ditolak.
4. **Layered Module (`internal/admin`):**
   - `handler/` hanya menangani HTTP (decode input, parse query/UUID, panggil service, tulis response JSON).
   - `service/` menjalankan aturan bisnis (validasi, proteksi Super Admin/self-modify, penegakan scope `LIMITED`, pencabutan sesi, audit) tanpa tahu detail HTTP maupun SQL.
   - `repository/` menjalankan SQL terparameter & transaksi (`WithTx`), sekaligus menulis audit log di dalam transaksi yang sama (`LogAudit`).
   - `domain/` menjadi pusat kontrak (entity, DTO, validasi, error sentinel, interface `Repository` & `ActivationSender`) agar tidak ada *circular import*.

### B. Alur Autentikasi, Aktivasi Akun & 2FA

```mermaid
flowchart TD
    A["Admin buat user (PENDING_ACTIVATION)"] --> B["Generate token 256-bit -> simpan SHA-256 hash (48 jam)"]
    B --> C["Kirim link aktivasi ke email (SMTP / Mailpit)"]
    C --> D["User buka /activate: set password + setujui privasi UU PDP"]
    D --> E{"Role requires_2fa?"}
    E -- "Ya" --> F["Terbitkan sesi stage=setup_2fa -> /setup-2fa"]
    E -- "Tidak" --> G["Akun ACTIVE -> login normal (/login)"]
    F --> H["Scan QR TOTP -> Konfirmasi 6 digit -> Terima 8 recovery code"]
    H --> I["Cabut sesi setup -> Terbitkan sesi stage=full -> /dashboard"]

    L["POST /auth/login"] --> M{"Cek lockout & Argon2id"}
    M -- "Gagal 5x" --> N["Akun LOCKED 15 menit + Audit HIGH"]
    M -- "Cocok & TOTP aktif" --> O["Cookie hris_pending (5m) -> POST /auth/2fa/verify"]
    M -- "Cocok & wajib 2FA belum aktif" --> F
    M -- "Cocok & non-2FA" --> I
    O --> I
```

---

## 3. Fitur yang Sudah Selesai (Fase 0 & Fase 1)

### Fase 0 — Fondasi, Autentikasi, RBAC & Audit Log
- **Infrastruktur & Database:** Monorepo (`backend/`, `frontend/`, `docs/`, `deploy/`), Docker Compose (PostgreSQL 16, MinIO + 3 bucket privat + lifecycle 365 hari selfie, Mailpit), migrasi SQL otomatis + trigger append-only `audit_logs`, seeder 6 role bawaan & 47 permission granular.
- **Autentikasi, Keamanan & UU PDP:** Argon2id (`64MB`, 3 iterasi, 2 paralel), JWT HS256 (15m) + refresh token rotation (7h) + reuse detection, aktivasi akun via email (token 256-bit SHA-256, 48 jam, persetujuan privasi UU PDP), 2FA TOTP wajib untuk role sensitif + 8 recovery code + reset 2FA oleh Super Admin, brute-force lockout 5× + rate limiting, CSRF `OriginCheck`, CSP headers, dan audit log masking rekursif.

### Fase 1 — Master Organisasi & Employee Management
- **Migrasi DB (`0003_org_employee.sql`):** `departments`, `positions`, `office_locations`, `employees`, `employee_employments`, `employee_bank_accounts`, `employee_tax_profiles`, `employee_documents`, serta sequence `employee_code_seq`.
- **Master Organisasi (`internal/org`):** CRUD Departemen (dengan deteksi siklus hierarki rekursif), Jabatan (grade/level), dan Lokasi Kantor (validasi koordinat GPS, radius geofence 10–5000 m, dan zona waktu IANA).
- **Employee Management (`internal/employee`):**
  - **Auto-Provisioning & Aktivasi Mandiri:** Menambah karyawan otomatis membuat akun `PENDING_ACTIVATION` dan mengirim tautan aktivasi via email. Hanya pemegang `system.manage` yang dapat menentukan role selain `EMPLOYEE`.
  - **Scope RBAC Aktif (`rbac.NewPGEmployeeLookup`):** `ALL`, `DIRECT_REPORTS` (Manager hanya melihat bawahan langsung), `SELF` (karyawan hanya melihat dirinya dan hanya boleh ubah kontak/alamat), dan `LIMITED` (Finance melihat daftar/profil tanpa data pribadi non-esensial).
  - **Pencarian NIK Tanpa Dekripsi:** Pencarian 16 digit menggunakan `BlindIndex` (HMAC-SHA256) pada `national_id_hash`.
  - **Riwayat Pekerjaan (`employee_employments`):** Promosi, mutasi, dan perpanjangan PKWT dicatat kronologis dengan validasi tanggal efektif & anti-siklus atasan.
  - **Offboarding (`PATCH /employees/{id}/status`):** Status terminal (`RESIGNED`, `TERMINATED`, `RETIRED`) langsung menonaktifkan akun login dan mencabut seluruh refresh token.
  - **Rekening Bank, Pajak & BPJS Terenkripsi:** AES-256-GCM per-field dengan AAD (`employee_id + field`), setiap pembacaan & perubahan dicatat ke `audit_logs` (UU PDP).
  - **Dokumen Privat (MinIO/S3):** Validasi *magic bytes* (PDF/JPG/PNG, maks 5 MB), penamaan object UUID acak, dan unduhan via Pre-signed URL 3 menit + audit log.
  - **Import Excel Massal & Export Excel/PDF:** Template `.xlsx` siap unduh, mode `dry_run=true` (validasi baris per baris + cek duplikat DB & siklus atasan dalam file), commit atomik (`dry_run=false`) + pengiriman email aktivasi di latar belakang, serta export `.xlsx` (anti formula-injection) & `.pdf` sesuai filter dan scope.

### Endpoint API (`/api/v1`)
| Grup | Endpoint | Deskripsi |
|---|---|---|
| **Health** | `GET /healthz` | Cek kesehatan API & koneksi database |
| **Auth** | `POST /auth/login`, `/auth/2fa/verify`, `/auth/2fa/setup`, `/auth/2fa/confirm`, `/auth/activate`, `/auth/refresh`, `/auth/logout` | Siklus autentikasi, aktivasi email, 2FA, dan rotasi sesi |
| **Profile** | `GET /auth/me`, `PATCH /auth/me/password` | Profil sesi aktif, permission, dan ubah password mandiri |
| **Roles** | `GET /system/permissions`, `GET/POST /system/roles`, `GET/PUT/DELETE /system/roles/{id}` | Kelola matriks role, permission, scope, dan flag wajib 2FA |
| **Users** | `GET/POST /system/users`, `POST /system/users/{id}/resend-activation`, `POST /system/users/{id}/reset-2fa`, `PATCH /system/users/{id}/status`, `PATCH /system/users/{id}/role` | Kelola akun user, kirim ulang aktivasi, reset 2FA, status, & role |
| **Audit** | `GET /system/audit-logs` | Telusuri audit log (filter multi-kriteria + paginasi) |
| **Organisasi** | `GET/POST /org/departments`, `PATCH /org/departments/{id}`, `GET/POST/PATCH /org/positions`, `GET/POST/PATCH /org/office-locations` | Master departemen (hierarki), jabatan, dan lokasi kantor geofence (`org.read` / `org.manage`) |
| **Karyawan** | `GET /employees/me`, `GET/POST /employees`, `GET/PATCH /employees/{id}`, `POST /employees/{id}/resend-activation`, `GET/POST /employees/{id}/employments`, `PATCH /employees/{id}/status` | Profil, daftar tersaring scope, kirim ulang aktivasi oleh HR, riwayat pekerjaan, dan offboarding |
| **Finansial & Dokumen** | `GET/PUT /employees/{id}/bank-tax`, `GET/POST /employees/{id}/documents`, `GET /employees/{id}/documents/{docId}/download`, `DELETE /employees/{id}/documents/{docId}` | Rekening/NPWP/PTKP/BPJS terenkripsi & dokumen privat S3 (termasuk soft-delete) |
| **Import & Export** | `GET /employees/import/template`, `POST /employees/import?dry_run=true\|false`, `GET /employees/export?format=xlsx\|pdf` | Import massal dengan dry-run & export Excel/PDF |

### Antarmuka Web (Frontend Next.js)
- **Publik & Auth:** `/login`, `/activate`, `/setup-2fa`
- **Umum:** `/dashboard` (ringkasan keamanan + akses cepat per permission), `/profile` (kartu data kepegawaian sendiri via `/employees/me`, status 2FA, ubah password)
- **SDM (Fase 1):** `/organization` (tab Departemen, Jabatan, Lokasi Kantor), `/employees` (pencarian + NIK, multi-filter, export Excel/PDF), `/employees/new`, `/employees/[id]` (tab Profil, Pekerjaan & Kontrak, Rekening & Pajak ter-masking, Dokumen + badge kedaluwarsa, modal Offboarding), `/employees/import` (template, dry-run preview, commit)
- **Administrasi:** `/admin/users`, `/admin/roles`, `/admin/audit-logs`

---

## 4. Evaluasi Best Practice & Scalability (Status Saat Ini)

### Yang Sudah Baik
- **Keamanan berlapis (Defense in Depth):** Argon2id, AES-256-GCM dengan key rotation (`key_version`), JWT pendek + refresh rotation + reuse detection, CSRF origin check, CSP headers, 100% parameterized SQL, dan audit append-only.
- **Modular & testable (`internal/auth`, `internal/admin`, `internal/org`, `internal/employee`):** Seluruh modul backend memakai pemisahan seragam `domain` / `repository` / `service` / `handler` + `module.go` sehingga bisnis logic independen dari HTTP & SQL, teruji lewat unit test cepat tanpa DB, serta integration test end-to-end (`phase0_test.go`, `phase1_test.go`).

### Catatan & Area yang Perlu Ditingkatkan
| Area | Kondisi Saat Ini | Rekomendasi (Fase Berikutnya / Sebelum Produksi) |
|---|---|---|
| **Rate Limiter** | In-memory (`httpx.RateLimiter`), goroutine `time.Tick` tanpa stop channel | Cocok untuk 1 instance (<500 user). Ganti ke Redis/PostgreSQL bila multi-instance, dan tambahkan `context`/stop channel |
| **Email & Background Job** | SMTP sinkron tanpa TLS/auth (cukup untuk Mailpit lokal) | Tambahkan konfigurasi SMTP TLS/auth + pindahkan pengiriman email ke background queue (River) |
| **Caching Permission RBAC** | `rbac.Loader` query DB di setiap request | Aman untuk <500 user & perubahan langsung berlaku. Tambahkan cache TTL singkat + invalidasi bila trafik membesar |
| **DB Role Separation** | Append-only `audit_logs` dijaga trigger DB | Di Fase 5 (deploy), buat DB user aplikasi khusus dengan hak `INSERT/SELECT` saja pada `audit_logs` |
| **CI/CD & Testing** | Baru ada Go unit & integration test; `frontend/Dockerfile`, ESLint/golangci-lint, dan CI workflow belum dibuat | Tambahkan `frontend/Dockerfile`, linter config, E2E frontend, dan GitHub Actions CI sebelum masuk produksi |

### Deviasi Minor dari Dokumen Desain
- Menambahkan kolom `audit_logs.severity`, `users.full_name`, dan `users.totp_last_step` di luar ERD awal untuk prioritas audit, tampilan nama, dan proteksi anti-replay TOTP.
- Mengizinkan nilai `LIMITED` pada constraint `role_permissions.access_scope` agar selaras dengan matriks di dokumen spesifikasi RBAC.
- Endpoint mutasi `/org/office-locations` menggunakan permission `org.manage` (sehingga baik Super Admin maupun HR dapat mengelola lokasi kantor bersama departemen & jabatan).

---

## 5. Menjalankan Secara Lokal

**Prasyarat:** Go 1.26+, Node 22+, Docker Desktop.

```bash
cp .env.example .env                                    # ganti rahasia untuk environment non-lokal
docker compose -f deploy/docker-compose.yml --env-file .env up -d

cd backend && go run ./cmd/api                          # migrasi + seed + Super Admin awal otomatis
cd backend && go run ./cmd/seed                         # (opsional) isi data demo departemen, jabatan, kantor, user & karyawan
cd frontend && npm install && npm run dev               # http://localhost:3000
```

- **Login pertama:** gunakan `BOOTSTRAP_ADMIN_EMAIL` / `BOOTSTRAP_ADMIN_PASSWORD` dari `.env` (otomatis diarahkan ke `/setup-2fa`), atau jalankan `go run ./cmd/seed` lalu login dengan salah satu akun demo (`admin@ranah.id`, `direktur@ranah.id`, `hr@ranah.id`, `finance@ranah.id`, `manager@ranah.id`, `budi@ranah.id`, `siti@ranah.id`) dengan password default **`Password_123`**.
- **Mailpit UI:** <http://localhost:8025> (untuk melihat email aktivasi).
- **MinIO Console:** <http://localhost:9001>.

### Menjalankan Tes

```bash
# Unit test cepat (tanpa database)
cd backend && go test ./internal/admin/... ./internal/auth/... ./internal/org/... ./internal/employee/... -v

# Full integration test DoD Fase 0 & Fase 1 (PERINGATAN: schema `public` DB target akan dihapus & dibuat ulang)
cd backend
TEST_DATABASE_URL="postgres://hris:hris_dev_password@localhost:5432/hris_test?sslmode=disable" \
  go test ./... -count=1 -v
```
