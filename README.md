# HRIS Platform

Aplikasi HR Management (Employee, Attendance, Leave, Payroll) untuk perusahaan. Dokumen kebutuhan ada di [`docs/`](docs/).

## Struktur monorepo

| Direktori | Isi |
|---|---|
| `backend/` | API Go (`net/http`, pgx, Argon2id, JWT, TOTP). Migrasi SQL di `backend/migrations/` |
| `frontend/` | Next.js (App Router) + Tailwind; bertindak sebagai BFF untuk cookie HttpOnly |
| `deploy/` | Docker Compose lokal: PostgreSQL 16, MinIO (+ bucket privat), Mailpit |
| `docs/` | PRD, SRS, ERD, REST API, spesifikasi RBAC & UU PDP |

## Menjalankan secara lokal

Prasyarat: Go 1.26+, Node 22+, Docker.

```bash
cp .env.example .env                                    # lalu ganti rahasia untuk environment non-lokal
docker compose -f deploy/docker-compose.yml --env-file .env up -d

cd backend && go run ./cmd/api                          # migrasi + seed role/permission + Super Admin awal otomatis
cd frontend && npm install && npm run dev               # http://localhost:3000
```

- Login awal: `BOOTSTRAP_ADMIN_EMAIL` / `BOOTSTRAP_ADMIN_PASSWORD` di `.env` (hanya dibuat saat tabel `users` kosong). Karena Super Admin wajib 2FA, login pertama mengarahkan ke pengaturan authenticator + recovery code.
- Email (aktivasi akun) tampil di Mailpit: <http://localhost:8025>. MinIO console: <http://localhost:9001>.

## Tes

```bash
# Integration test DoD Fase 0 — PERINGATAN: schema `public` database target dihapus
TEST_DATABASE_URL="postgres://hris:hris_dev_password@localhost:5432/hris_test?sslmode=disable" \
  go test ./backend/... -v
```

## Fase 0 — yang sudah ada

- **Auth**: Argon2id (64MB/3/2), JWT 15 menit + refresh token opaque 7 hari (rotasi, deteksi reuse → cabut family), cookie `HttpOnly; SameSite=Lax` (+`Secure` via `COOKIE_SECURE`), aktivasi akun via email (token 256-bit, hash SHA-256, 48 jam, sekali pakai), persetujuan privasi UU PDP tercatat di audit, lockout 15 menit setelah 5 gagal, rate limit IP & email.
- **2FA TOTP** (RFC 6238): wajib untuk role `requires_2fa`; secret terenkripsi AES-256-GCM (dengan `key_version`), 8 recovery code sekali pakai (hash), anti-replay kode, reset oleh Super Admin dengan audit `HIGH`.
- **RBAC**: permission granular + access scope (`ALL/DEPARTMENT/DIRECT_REPORTS/SELF/LIMITED/NONE`), `Authenticate` + `Require(permission)` middleware, `ScopeResolver` dengan builder SQL terparameter (aktif penuh saat tabel employee hadir di Fase 1). Matriks bawaan di `backend/internal/rbac/seed.go`.
- **Audit log**: append-only (trigger DB menolak UPDATE/DELETE/TRUNCATE), masking field rahasia, dicatat dalam transaksi yang sama dengan mutasi, termasuk `ACCESS_DENIED`.
- **UI**: login, verifikasi 2FA, aktivasi, setup 2FA (QR + recovery code), layout dengan navigasi sesuai permission, kelola Pengguna, Role & Permission (editor matriks), Audit Log, ganti password.

## Catatan desain / deviasi dari dokumen

- `audit_logs.severity` (`INFO`/`HIGH`) dan `users.full_name`, `users.totp_last_step` ditambahkan di luar ERD (prioritas audit, nama tampilan, anti-replay TOTP).
- `role_permissions.access_scope` menerima `LIMITED` (ada di spesifikasi RBAC, belum ada di CHECK ERD).
- Matriks role bawaan hanya di-seed saat role pertama kali dibuat; perubahan Super Admin tidak ditimpa saat restart. Permission baru untuk fase berikutnya harus diberikan lewat migrasi.
- Grant `INSERT/SELECT`-only untuk user DB aplikasi (ERD §3.2) belum dibuat karena provisioning user DB bagian dari Fase 5 (deploy); sementara append-only dijamin trigger.
- Rate limiter in-memory (satu instance). Ganti ke Redis/DB bila di-scale horizontal.
- Pengiriman email sinkron lewat SMTP; antrean (River) menyusul bersama background job Fase 4.
