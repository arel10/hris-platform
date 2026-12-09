# Ranah — Platform HRIS Indonesia (End-to-End)

**Ranah** adalah platform **Human Resource Information System (HRIS)** modern berbasis web dan PWA yang dirancang khusus mengikuti regulasi ketenagakerjaan, perpajakan, jaminan sosial, dan pelindungan data pribadi di Indonesia:

- **UU Ketenagakerjaan & PP No. 35 Tahun 2021** — Kalkulasi upah lembur (SPL) otomatis (1,5× / 2× / 3× / 4× & batas 75% upah), masa kerja hak cuti tahunan, serta jenis cuti khusus berbayar (Pasal 93 UU 13/2003).
- **PPh 21 TER (PP No. 58/2023 & PMK 168/2023)** — Perhitungan otomatis PPh 21 bulanan (Jan–Nov) dan rekonsiliasi Pasal 17 (Desember, termasuk Lebih Bayar) untuk metode **GROSS**, **NET**, dan **GROSS_UP** lintas seluruh PTKP (`TK/0`–`K/3`, `HB/0`–`HB/3`).
- **BPJS Kesehatan & Ketenagakerjaan** — 5 komponen otomatis (Kesehatan 1%/4%, JHT 2%/3,7%, JP 1%/2%, JKK, JKM) lengkap dengan batas atas (cap) dinamis.
- **UU PDP No. 27 Tahun 2022** — Enkripsi PII berlapis (`AES-256-GCM` + AAD per-entitas + `BlindIndex` HMAC), persetujuan privasi, audit log append-only, **Ekspor Salinan Data Pribadi (JSON)**, **Anonimisasi PII Pasca-Retensi**, serta CLI **Zero-Downtime Key Rotation**.

---

## Ringkasan Fitur (Fase 0 – Fase 5)

| Modul | Fitur Utama |
|---|---|
| **Autentikasi, RBAC & Audit** | Login Argon2id, JWT pendek + Refresh Token Rotation & Reuse Detection, 2FA TOTP + 8 recovery codes, lockout 5× brute-force, **6 peran RBAC × 47 permission granular** (`ALL`, `DEPARTMENT`, `DIRECT_REPORTS`, `SELF`, `LIMITED`), serta Audit Log append-only yang dijaga trigger PostgreSQL. |
| **Organisasi & Karyawan** | Master Departemen (hierarki anti-siklus), Jabatan & Grade, Lokasi Kantor Geofence (peta Leaflet), profil karyawan terenkripsi, pencarian NIK 16 digit tanpa dekripsi, riwayat pekerjaan/promosi/PKWT, offboarding otomatis cabut sesi, dokumen privat S3 (magic-byte check + Pre-signed URL 3 menit), serta Import Excel (`dry-run`) & Export Excel/PDF. |
| **Absensi & Lembur (SPL)** | Check-in/Check-out GPS Haversine + Geofence + Selfie, deteksi anomali & tinjauan HR, Koreksi Absensi dengan approval atasan, pengajuan & kalkulasi pengali Lembur PP 35/2021, jadwal kerja, serta sinkronisasi hari libur nasional dari Google Calendar. |
| **Cuti & Approval Engine** | 9 jenis cuti standar RI, saldo & ledger mutasi cuti, Cuti Bersama & Tutup Tahun, alur persetujuan bertingkat (**Manager → HR**), Approval Inbox terpadu, Delegasi Approval sementara, eskalasi SLA, dan sinkronisasi otomatis ke catatan absensi. |
| **Payroll Engine & Laporan** | Struktur gaji per karyawan efektif bertanggal, batch calculation asinkron, **Segregation of Duties** (`Finance Verify → Director Approve → Lock & Publish`), ledger payroll **immutable** (7 trigger PostgreSQL), Rapel/Adjustment, Slip Gaji PDF deterministik, Export CSV Transfer Bank (BCA, Mandiri, BNI, BRI, Generic), serta Dashboard & Laporan Strategis HR/Payroll. |
| **Hardening & Operasional** | Probe `/livez`, `/readyz`, `/system/health` + halaman **Status Sistem** (`/admin/system`), Ekspor Data Pribadi & Anonimisasi PII (UU PDP), CLI `rotate-keys` & `pdp-anonymize`, backup/restore PostgreSQL terenkripsi, CI GitHub Actions, serta suite OWASP Top 10 & Load Testing 500 karyawan. |

---

## Arsitektur Sistem

```mermaid
flowchart LR
    Browser["Browser / Mobile PWA"] -->|"HttpOnly Cookie (Same-Origin)"| Next["Next.js 16 BFF\n(proxy.ts + /api/v1 rewrite)"]
    Next -->|"Reverse Proxy / Rewrite"| Go["Go 1.26 REST API\n(Clean Layered Architecture)"]
    Go --> PG[("PostgreSQL 16/17\n+ 7 Immutability Triggers")]
    Go -.->|"Opsional (Dokumen, Selfie, Slip PDF)"| S3["S3 / MinIO / Cloudflare R2\n(Private Buckets + SSE)"]
    Go -.->|"Opsional (Aktivasi & Notifikasi)"| SMTP["SMTP TLS / Brevo / Mailpit"]
```

- **BFF Same-Origin Pattern:** Browser hanya mengirim permintaan ke origin Next.js; path `/api/v1/*` diteruskan ke Go backend melalui `next.config.ts` sehingga cookie `HttpOnly` + `SameSite=Lax` + CSRF `OriginCheck` bekerja aman tanpa perlu mengekspor token ke `localStorage`.
- **Clean Layered Backend:** Setiap modul domain (`auth`, `admin`, `org`, `employee`, `attendance`, `leave`, `payroll`, `report`) terpisah tegas menjadi `domain/` → `repository/` → `service/` → `handler/`.

---

## Tech Stack

| Lapisan | Teknologi |
|---|---|
| **Backend** | Go 1.26 (`net/http`), `pgx/v5`, `argon2`, `golang-jwt/v5`, `otp/totp`, `minio-go/v7`, `excelize/v2`, `fpdf` |
| **Frontend** | Next.js 16.5 (App Router, Turbopack, `standalone`), React 19, TypeScript (strict), Tailwind CSS v4, Leaflet |
| **Database** | PostgreSQL 16 / 17 (migrasi SQL forward-only tertanam via `embed.FS`, `pg_trgm`, advisory locks, 7 trigger immutability) |
| **Storage & Mail** | MinIO / AWS S3 / Cloudflare R2 (opsional saat demo), SMTP TLS / Mailpit |
| **Infra & CI** | Docker (distroless Go + Node 22 Alpine), Caddy TLS 1.3, GitHub Actions, k6 |

---

## Struktur Monorepo

```text
hris-platform/
├── backend/
│   ├── cmd/
│   │   ├── api/                 # Server HTTP utama (+ flag -healthcheck untuk distroless)
│   │   ├── seed/                # Seeder PT Ranah Nusantara (15 karyawan, 3 kantor, 3 periode payroll)
│   │   ├── rotate-keys/         # CLI zero-downtime rotasi kunci enkripsi AES-256-GCM
│   │   └── pdp-anonymize/       # CLI anonimisasi PII pasca-retensi pajak 10 tahun (UU PDP)
│   ├── migrations/              # 10 migrasi SQL forward-only (0001 s.d. 0010)
│   ├── internal/                # Modul domain: auth, admin, org, employee, attendance, leave, payroll, report, security, rbac, audit, server
│   └── Dockerfile
├── frontend/
│   ├── src/
│   │   ├── proxy.ts             # BFF auto-refresh token & route guard
│   │   ├── lib/                 # API client (single-flight refresh), server guard, RBAC nav, tipe data
│   │   ├── components/          # AppShell, Modal, Drawer, Peta Leaflet, UI primitives
│   │   └── app/                 # /login (dengan akun demo), /activate, /setup-2fa, dan seluruh halaman (app)/
│   └── Dockerfile
├── deploy/
│   ├── docker-compose.yml       # Stack lokal (PostgreSQL, MinIO, Mailpit)
│   ├── docker-compose.prod.yml  # Stack produksi hardened (Caddy TLS 1.3 + Backend + Frontend)
│   ├── Caddyfile
│   └── backup/                  # Skrip backup & restore terenkripsi (.sh & .ps1)
├── tests/load/                  # Skrip load test k6 (500 check-in & 500 payroll)
├── docs/                        # PRD, SRS, ERD, API Spec, RBAC & UU PDP Spec, serta runbooks/
├── .github/workflows/ci.yml     # Pipeline CI (Go test + race + govulncheck, Next.js build, Docker)
├── DEPLOY.md                    # Panduan deploy 100% gratis tanpa kartu kredit (Full Vercel + Neon)
└── .env.example
```

---

## Akun Demo (Data PT Ranah Nusantara Teknologi)

Setelah menjalankan seeder (`cmd/seed`), tersedia **6 akun peran RBAC** beserta 15 karyawan realistis di 3 kantor (Jakarta SCBD, Bandung, Surabaya), riwayat absensi 30 hari, antrean approval cuti/lembur/koreksi, dan 3 periode payroll (2 terkunci + 1 berjalan).

Password default seluruh akun demo: **`Password_123`** (dapat diubah via `SEED_PASSWORD`).

| Peran | Email | Nama | Cakupan Akses Utama |
|---|---|---|---|
| **Super Admin** | `admin@ranah.id` | Administrator Ranah | Role & izin, pengguna, audit log global, anonimisasi PII, Status Sistem |
| **Director** | `direktur@ranah.id` | Hendra Wijaya | Dashboard & laporan eksekutif, persetujuan akhir payroll |
| **HR Admin** | `hr@ranah.id` | Nadia Kusuma | Organisasi, karyawan, dokumen, absensi, cuti, approval tahap HR |
| **Finance** | `finance@ranah.id` | Dimas Pratama | Komponen & struktur gaji, kalkulasi/verifikasi/lock payroll, CSV bank, PPh 21 & BPJS |
| **Manager** | `manager@ranah.id` | Raka Mahendra | Data tim langsung, approval koreksi/lembur/cuti tahap Manager, delegasi |
| **Karyawan** | `budi@ranah.id` | Budi Santoso | Check-in/out GPS, koreksi, lembur, cuti, slip gaji PDF, ekspor data pribadi UU PDP |

> Pada halaman `/login`, kartu **Akun Demo** muncul saat `NEXT_PUBLIC_DEMO_MODE` tidak bernilai `"false"`. Untuk produksi perusahaan nyata, pastikan `NEXT_PUBLIC_DEMO_MODE=false` dan jalankan aplikasi tanpa `--demo-mode` agar kewajiban 2FA tetap aktif.

---

## Menjalankan Secara Lokal

**Prasyarat:** Go 1.26+, Node.js 22+, Docker Desktop (atau PostgreSQL 16/17 lokal).

```bash
# 1. Salin konfigurasi contoh
cp .env.example .env

# 2. Nyalakan PostgreSQL, MinIO, dan Mailpit lokal
docker compose -f deploy/docker-compose.yml --env-file .env up -d

# 3. Isi data demo realistis (tambahkan --demo-mode agar semua role bisa login 1-klik tanpa 2FA)
cd backend
go run ./cmd/seed --demo-mode

# 4. Jalankan Go REST API (port 8080)
go run ./cmd/api
```

Di terminal kedua, jalankan frontend Next.js (port 3000):

```bash
cd frontend
npm install
npm run dev
```

Akses aplikasi di **<http://localhost:3000>** (Mailpit UI: <http://localhost:8025>, MinIO Console: <http://localhost:9001>).

---

## Pengujian & Benchmark Performa (Terverifikasi di PostgreSQL 17)

```bash
# Unit test cepat (tanpa database)
cd backend && go test ./internal/... -count=1

# Suite integrasi penuh Fase 0–5 + OWASP Top 10 + UU PDP & Rotasi Kunci
cd backend
TEST_DATABASE_URL="postgres://hris:hris_dev_password@localhost:5432/hris_test?sslmode=disable" \
  go test -count=1 ./...

# Benchmark beban 500 karyawan (SRS NFR-001 & NFR-002)
RUN_LOAD_TEST=1 TEST_DATABASE_URL="postgres://hris:hris_dev_password@localhost:5432/hris_test?sslmode=disable" \
  go test -v -timeout 5m -run TestPhase5Load ./internal/server
```

| Skenario Uji | Target SRS | Hasil Terukur (PG 17) |
|---|---|---|
| **500 Concurrent Check-in** (puncak 08:00 WIB) | P95 `< 500 ms`, 0% 5xx | **P50 30 ms · P95 374 ms · 472 req/s · 0% error** |
| **Batch Payroll 502 Karyawan** (BPJS + PPh 21 TER/Gross-Up) | `< 15 detik`, selisih Rp 0 | **637 ms** (selisih Rp 0) |
| **Lock & Publish 502 PDF Slip Gaji** | `< 30 detik` | **578 ms** (502/502 PDF valid + SHA-256) |
| **200 Concurrent Mixed Reads Lintas Peran** | P95 `< 500 ms`, 0% 5xx | **P50 38 ms · P95 182 ms · 0% error** |
| **Live Encrypted Backup & Restore Drill** | RPO ≤ 24 jam, RTO ≤ 4 jam | **Backup 3,5 dtk · Restore + cek 7 trigger 3,9 dtk** |

---

## Deployment & Dokumentasi

- **Deploy 100% Gratis Tanpa Kartu Kredit (Full Vercel + Neon):** lihat **[DEPLOY.md](DEPLOY.md)**.
- **Deploy Produksi VPS / Cloud Indonesia (Docker + Caddy TLS 1.3):** lihat [docs/runbooks/go-live-checklist.md](docs/runbooks/go-live-checklist.md).
- **Panduan UAT & Parallel Run Payroll:** lihat [docs/runbooks/uat-test-script.md](docs/runbooks/uat-test-script.md).
- **SOP Respons Insiden UU PDP (3×24 Jam):** lihat [docs/runbooks/incident-response-uu-pdp.md](docs/runbooks/incident-response-uu-pdp.md).
- **Spesifikasi Lengkap (PRD, SRS, ERD, API, RBAC & UU PDP):** lihat folder [docs/](docs/).
