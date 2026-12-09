# Panduan Deployment Full Vercel + Neon (100% Gratis, Tanpa Kartu Kredit)

Panduan lengkap langkah demi langkah untuk men-deploy seluruh aplikasi **Ranah HRIS** (**Frontend Next.js 16 + Backend Go 1.26**) langsung di **1 akun Vercel** dan database **PostgreSQL 17 di Neon** — **100% gratis dan tanpa kartu kredit sama sekali**.

### Ringkasan Stack

| Komponen | Platform | Konfigurasi | Kartu Kredit? |
| --- | --- | --- | --- |
| **Backend API (Go 1.26)** | **Vercel** *(Project 1: `ranah-hris-api`)* | Root Directory: `backend` · Go Preset + Fluid Compute (maks 300 dtk) · Region Singapore (`sin1`) | **Tidak perlu** |
| **Frontend (Next.js 16)** | **Vercel** *(Project 2: `ranah-hris`)* | Root Directory: `frontend` · Next.js App Router + BFF rewrite | **Tidak perlu** |
| **Database (PostgreSQL 17)** | **Neon** (`neon.tech`) | Free Tier 0.5 GB · Region Singapore (`ap-southeast-1`) | **Tidak perlu** |
| **Object Storage** *(Opsional)* | **Supabase Storage** (`supabase.com`) | 1 GB gratis *(boleh dilewati — PDF slip gaji tetap jalan tanpa S3!)* | **Tidak perlu** |
| **Email SMTP** *(Opsional)* | **Brevo** (`brevo.com`) | 300 email/hari gratis *(boleh dilewati dulu!)* | **Tidak perlu** |

> **Catatan Produksi Perusahaan Nyata:** Stack Vercel Hobby + Neon sangat ideal untuk demo, portofolio, dan uji coba tim. Untuk penggunaan komersial perusahaan dengan data KTP/NPWP/gaji karyawan sungguhan dan kepatuhan *data residency* Indonesia, gunakan VPS/Cloud Jakarta sesuai [docs/runbooks/go-live-checklist.md](docs/runbooks/go-live-checklist.md).

---

## Arsitektur Full Vercel + Neon

```mermaid
flowchart LR
    User["Browser Pengunjung"] -->|"HTTPS (Same-Origin Cookie)"| FE["Vercel Project 2 (Frontend)\nNext.js 16 BFF\nhttps://ranah-hris.vercel.app"]
    FE -->|"Server-side Rewrite /api/v1/*\nvia BACKEND_URL"| BE["Vercel Project 1 (Backend)\nGo 1.26 (sin1 Singapore)\nhttps://ranah-hris-api.vercel.app"]
    BE -->|"PostgreSQL SSL\n(-pooler, IPv4-first)"| Neon[("Neon PostgreSQL 17\nSingapore ap-southeast-1")]
    BE -.->|"Opsional"| Supa["Supabase Storage\n(Dokumen & Selfie)"]
```

**Kenapa arsitektur 2 Project di 1 Akun Vercel ini mulus?**
- Browser hanya membuka domain **Frontend** (`https://ranah-hris.vercel.app`). Semua panggilan `/api/v1/*` diteruskan di sisi server oleh [`frontend/next.config.ts`](frontend/next.config.ts) ke `BACKEND_URL` (Project Backend Vercel).
- Cookie autentikasi `HttpOnly; Secure; SameSite=Lax` dan proteksi CSRF `OriginCheck` bekerja sempurna di Chrome, Safari, Edge, dan Firefox tanpa kendala cookie lintas domain.
- Backend sudah otomatis mendeteksi environment `VERCEL=1` untuk:
  - Menjalankan kalkulasi batch payroll secara sinkron (aman dari serverless *freeze*).
  - Menyesuaikan koneksi pool (`MinConns=0, MaxConns=5`) & PgBouncer `-pooler` agar ramah kuota Neon Free Tier.
  - Menggunakan `backend/vercel.json` dan `backend/go.mod` (`go 1.26.0`) secara otomatis.

---

## Persiapan — Push Kode Terbaru ke GitHub

Pastikan seluruh perubahan terbaru sudah masuk ke repository GitHub Anda (**public** atau **private**, keduanya gratis di Vercel):

1. Buka terminal PowerShell di folder root `hris-platform/`.
2. Cek `git status` dan pastikan file `.env` **TIDAK** ikut ter-commit (sudah diblokir oleh [`.gitignore`](.gitignore)):
   ```powershell
   git status
   ```
3. Commit dan push ke branch `main`:
   ```powershell
   git add .
   git commit -m "Siapkan konfigurasi deployment Full Vercel + Neon"
   git push origin main
   ```
   *(Jika belum pernah `git init`, buat repo baru di <https://github.com/new>, lalu jalankan `git init`, `git add .`, `git commit -m "Initial commit"`, `git branch -M main`, `git remote add origin https://github.com/<username>/hris-platform.git`, `git push -u origin main`.)*

---

## Langkah 1 — Siapkan Database PostgreSQL 17 di Neon

*(Jika Anda sudah punya project Neon di region Singapore, langsung loncat ke poin 4 untuk menyalin 2 jenis connection string.)*

1. Buka **<https://neon.tech>** → **Sign Up / Log in with GitHub** (tanpa kartu kredit).
2. Klik **New Project**:
   - **Project Name:** `ranah-hris`
   - **Postgres Version:** **`17`**
   - **Cloud Provider:** `AWS`
   - **Region:** **`Asia Pacific (Singapore) — aws-ap-southeast-1`**
3. Klik **Create Project**.
4. Di Dashboard Neon → klik tombol **Connect**:
   - Salin **2 Connection String** berikut ke Notepad sementara Anda:
     1. **Pooled connection** *(toggle "Connection pooling" **ON**, ada `-pooler` di hostname)* → untuk **Vercel Backend (`DATABASE_URL`)**:
        ```text
        postgresql://neondb_owner:PASSWORD@ep-xxxx-pooler.ap-southeast-1.aws.neon.tech/neondb?sslmode=require
        ```
     2. **Direct connection** *(toggle "Connection pooling" **OFF**, **tanpa** `-pooler`)* → untuk menjalankan **Seeder** dari laptop di Langkah 5:
        ```text
        postgresql://neondb_owner:PASSWORD@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require
        ```

---

## Langkah 2 — Buat 3 Kunci Kriptografi Rahasia Baru

Pada mode `APP_ENV=production`, backend Ranah **menolak berjalan** jika memakai kunci placeholder dari `.env.example` atau jika `BLIND_INDEX_KEY` belum terpisah.

Jalankan blok berikut di **Windows PowerShell**:

```powershell
$rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
function New-B64([int]$len) { $b = New-Object byte[] $len; $rng.GetBytes($b); [Convert]::ToBase64String($b) }

"JWT_SECRET=" + (New-B64 48)
"ENCRYPTION_KEYS=1:" + (New-B64 32)
"BLIND_INDEX_KEY=" + (New-B64 32)
```

*(Jika memakai macOS / Linux / Git Bash:)*
```bash
echo "JWT_SECRET=$(openssl rand -base64 48 | tr -d '\n')"
echo "ENCRYPTION_KEYS=1:$(openssl rand -base64 32 | tr -d '\n')"
echo "BLIND_INDEX_KEY=$(openssl rand -base64 32 | tr -d '\n')"
```

> **Simpan ketiga baris hasil output di Notepad!** Kunci ini **WAJIB 100% sama** saat dimasukkan ke **Vercel Backend (Langkah 3)** dan saat menjalankan **Seeder (Langkah 5)**.

---

## Langkah 3 — Deploy Backend Go 1.26 di Vercel (Project 1)

1. Buka **<https://vercel.com>** → login dengan **GitHub** (pilih plan **Hobby — Free**, tanpa kartu kredit).
2. Klik tombol **Add New…** → pilih **Project**.
3. Cari repository `hris-platform` Anda → klik **Import**.
4. Atur konfigurasi **Project 1 (Backend)**:
   - **Project Name:** `ranah-hris-api` *(bebas, contoh ini dipakai di langkah berikutnya)*
   - **Root Directory:** klik **Edit** → pilih folder **`backend`** → klik **Continue**.
   - **Framework Preset:** pastikan terdeteksi **`Go`** *(jika tampil "Other", klik dropdown dan pilih **`Go`** — Vercel akan otomatis membaca `backend/cmd/api/main.go`, `backend/go.mod`, dan `backend/vercel.json`)*.
5. Buka bagian **Environment Variables**, lalu masukkan tabel berikut satu per satu:

| Key | Value | Catatan Penting |
| --- | --- | --- |
| `APP_ENV` | `production` | Mengaktifkan validasi keamanan produksi |
| `DATABASE_URL` | `postgresql://neondb_owner:...@ep-xxxx-pooler...neon.tech/neondb?sslmode=require` | Pakai **Pooled connection** Neon dari Langkah 1 |
| `JWT_SECRET` | *(salin dari Langkah 2)* | Min. 32 karakter acak |
| `ENCRYPTION_KEYS` | `1:<salin dari Langkah 2>` | Kunci AES-256-GCM enkripsi NIK, NPWP, BPJS, Rekening |
| `BLIND_INDEX_KEY` | *(salin dari Langkah 2)* | Wajib terpisah pada mode production |
| `COOKIE_SECURE` | `true` | Wajib HTTPS |
| `FRONTEND_URL` | `https://temp.vercel.app` | **Sementara** — akan diganti URL Frontend asli di Langkah 4b |
| `ALLOWED_ORIGINS` | `https://temp.vercel.app` | **Sementara** — akan diganti URL Frontend asli di Langkah 4b |
| `TRUSTED_PROXIES` | `0.0.0.0/0,::/0` | Karena trafik masuk lewat edge proxy Vercel |
| `SMTP_TLS_MODE` | `opportunistic` | Aman saat belum memakai SMTP |
| `MAIL_FROM` | `Ranah HRIS <no-reply@ranah.id>` | Nama pengirim email |
| `PRIVACY_NOTICE_VERSION` | `2026-01` | Versi persetujuan UU PDP |
| `TOTP_ISSUER` | `Ranah HRIS` | Nama issuer aplikasi 2FA |

> **JANGAN tambahkan `HTTP_ADDR`!** Biarkan tidak diisi agar backend otomatis membaca `PORT` yang disuntikkan oleh Vercel.
> **Biarkan `S3_ENDPOINT` tidak diisi** dulu jika belum memakai object storage — PDF slip gaji & semua export tetap jalan normal.

6. Klik **Deploy** dan tunggu ~1–2 menit hingga selesai.
7. **Atur Region ke Singapore (Wajib agar cepat ke Neon Singapore!):**
   - Masuk ke project `ranah-hris-api` → tab **Settings** → menu kiri **Functions**.
   - Pada **Function Region**, ubah ke **`Singapore, Singapore (sin1)`** → klik **Save**.
8. **Pastikan Backend Publik (Tidak Terkunci Vercel Auth):**
   - Masih di **Settings** → menu kiri **Deployment Protection**.
   - Pastikan **Vercel Authentication** pada Production dalam kondisi **Disabled** (atau hanya aktif untuk *Standard Protection / Preview Deployments*), agar rewrite dari Project Frontend tidak terblokir halaman login Vercel.
9. Jika Anda baru mengubah Function Region, buka tab **Deployments** → klik ikon `⋯` pada deployment teratas → **Redeploy**.
10. **Salin URL Produksi Backend** Anda (misalnya `https://ranah-hris-api.vercel.app`), lalu **tes di tab browser baru**:
    ```text
    https://ranah-hris-api.vercel.app/api/v1/readyz
    ```
    Harus menampilkan JSON:
    ```json
    {"data":{"checks":{"database":"ok","storage":"disabled"},"status":"ok"}}
    ```
    *(Jika muncul JSON tersebut, artinya Backend Go di Vercel sudah sukses konek ke Neon dan otomatis menjalankan seluruh 10 migrasi SQL + seed RBAC!)*

---

## Langkah 4 — Deploy Frontend Next.js 16 di Vercel (Project 2)

1. Kembali ke halaman utama Dashboard Vercel (<https://vercel.com/dashboard>).
2. Klik **Add New…** → **Project** → klik **Import** pada repository `hris-platform` **yang sama**.
3. Atur konfigurasi **Project 2 (Frontend)**:
   - **Project Name:** `ranah-hris`
   - **Root Directory:** klik **Edit** → pilih folder **`frontend`** → klik **Continue**.
   - **Framework Preset:** otomatis **`Next.js`**.
4. Buka bagian **Environment Variables**, lalu tambahkan **3 variabel** ini:

| Key | Value | Catatan |
| --- | --- | --- |
| `BACKEND_URL` | `https://ranah-hris-api.vercel.app` | URL Project 1 dari Langkah 3 **TANPA `/` dan TANPA `/api/v1` di akhir!** |
| `NEXT_PUBLIC_DEMO_MODE` | `true` | Menampilkan panel **Akun Demo 1-Klik** di halaman `/login` |
| `NEXT_PUBLIC_DEMO_PASSWORD` | `Password_123` | Harus sama dengan `SEED_PASSWORD` di Langkah 5 |

5. Klik **Deploy** dan tunggu ~1–2 menit hingga selesai.
6. Salin **URL Produksi Frontend** Anda (misalnya `https://ranah-hris.vercel.app`).

### Langkah 4b — WAJIB: Sambungkan URL Frontend ke Project Backend

Agar login tidak terkena error `403 CSRF_REJECTED`:

1. Buka kembali **Project 1 (`ranah-hris-api`)** di Vercel → tab **Settings** → **Environment Variables**.
2. Edit 2 variabel berikut dari `https://temp.vercel.app` menjadi URL Frontend asli Anda (**tanpa `/` di ujung**):
   - `FRONTEND_URL` = `https://ranah-hris.vercel.app`
   - `ALLOWED_ORIGINS` = `https://ranah-hris.vercel.app`
3. Buka tab **Deployments** pada `ranah-hris-api` → klik `⋯` pada deployment teratas → **Redeploy** (tunggu ~30 detik).

> **Catatan Custom Domain:** Jika nanti menambahkan custom domain (mis. `hris.domainanda.com`), masukkan kedua origin dipisahkan koma di `ALLOWED_ORIGINS`:
> `https://ranah-hris.vercel.app,https://hris.domainanda.com`

---

## Langkah 5 — Isi Data Demo Realistis ke Neon (Sekali Jalan dari Laptop)

Jalankan seeder `backend/cmd/seed` **1 kali dari laptop Anda** mengarah ke Neon agar aplikasi langsung terisi 15 karyawan realistis, 307 riwayat absensi, cuti, lembur SPL, 3 periode payroll, 28 slip gaji, dan 6 akun demo siap klik.

> **PERINGATAN KRITIS:** Nilai `ENCRYPTION_KEYS` dan `BLIND_INDEX_KEY` di bawah **WAJIB 100% SAMA** dengan yang Anda masukkan di **Vercel Backend (Langkah 3)**!

Buka **Windows PowerShell** di folder `hris-platform/backend`:

```powershell
cd backend

$env:APP_ENV = "production"
# Gunakan Direct URL Neon (tanpa -pooler) dari Langkah 1
$env:DATABASE_URL = "postgresql://neondb_owner:PASSWORD@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require"
$env:JWT_SECRET = "<SALIN_JWT_SECRET_LANGKAH_2>"
$env:ENCRYPTION_KEYS = "1:<SALIN_ENCRYPTION_KEY_LANGKAH_2>"
$env:BLIND_INDEX_KEY = "<SALIN_BLIND_INDEX_KEY_LANGKAH_2>"
$env:COOKIE_SECURE = "true"
$env:FRONTEND_URL = "https://ranah-hris.vercel.app"
$env:ALLOWED_ORIGINS = "https://ranah-hris.vercel.app"
$env:TRUSTED_PROXIES = "0.0.0.0/0,::/0"
$env:S3_ENDPOINT = ""
$env:SEED_PASSWORD = "Password_123"

# Jalankan seeder (--demo-mode menonaktifkan wajib 2FA agar 6 akun demo bisa login 1-klik)
go run ./cmd/seed --allow-non-dev --demo-mode
```

> **Tip Jika Ingin Reset Total Ulang Data di Neon:** Jika sebelumnya Anda sudah pernah mengisi data testing dengan kunci enkripsi lama di Neon, hapus tabel lama lewat **Neon Console → SQL Editor** dengan menjalankan `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`, lalu jalankan perintah `go run ./cmd/seed --allow-non-dev --demo-mode` di atas.

### Optimasi Opsional (Cold-Start Lebih Ngebut!)
Setelah seeder sukses, Anda bisa menambahkan 1 Environment Variable lagi di **Vercel Project 1 (`ranah-hris-api`)** lalu Redeploy:
- `SKIP_STARTUP_MIGRATE` = `true`

Karena tabel & role sudah dibuat di Neon, flag ini melewati pengecekan migrasi saat cold-start sehingga respons pertama Vercel jauh lebih cepat. *(Jika nanti ada migrasi SQL baru di update kode masa depan, ubah sementara ke `false` lalu deploy sekali.)*

---

## Langkah 6 — Uji Coba Aplikasi Live!

Buka **`https://ranah-hris.vercel.app/login`** di browser Anda. Klik salah satu dari **6 kartu Akun Demo** (Password: `Password_123`) untuk menguji setiap role:

| Role | Email | Yang Bisa Langsung Diuji |
| --- | --- | --- |
| **Super Admin** | `admin@ranah.id` | Dashboard keamanan & 2FA, Audit Log `HIGH`, Role 47 izin, Status Sistem |
| **Director** | `direktur@ranah.id` | Dashboard eksekutif, tren payroll 3 periode, komposisi departemen, Export PDF/Excel |
| **HR Admin** | `hr@ranah.id` | Kontrak PKWT Siti Rahmawati (≤60 hari), review anomali geofence, direktori 15 karyawan |
| **Finance** | `finance@ranah.id` | Pipeline payroll berjalan (`CALCULATED`), kalkulasi ulang (sinkron di Vercel), verifikasi, CSV Bank |
| **Manager** | `manager@ranah.id` | Kehadiran 4 anggota tim hari ini, Approval Inbox (cuti/koreksi/lembur), delegasi |
| **Karyawan** | `budi@ranah.id` | Check-In hari ini, sisa cuti, buka masking nominal slip gaji & unduh PDF resmi |

---

## Langkah 7 — (Opsional) Upload File & Email Gratis Tanpa Kartu Kredit

> **Boleh dilewati dulu!** Tanpa langkah ini pun, hampir semua fitur — termasuk **Unduh PDF Slip Gaji, Export Laporan PDF/Excel, CSV Bank Transfer, Absensi GPS, Cuti, Approval, dan Ekspor Data UU PDP** — sudah berfungsi 100%.

### Opsi A: Upload Dokumen KTP/Kontrak & Foto Selfie — Supabase Storage (1 GB Gratis)
1. Daftar gratis di **<https://supabase.com>** dengan GitHub (tanpa kartu kredit) → buat project di region **Singapore**.
2. Buka menu **Storage** → buat 3 bucket dengan status **Private**:
   - `hris-documents`, `hris-selfies`, `hris-payslips`
3. Buka **Project Settings → Storage → S3 Access Keys** → klik **New access key**.
4. Tambahkan ke **Environment Variables** pada **Vercel Project 1 (`ranah-hris-api`)**, lalu Redeploy:
   ```text
   S3_ENDPOINT=<project-ref>.supabase.co/storage/v1/s3
   S3_PUBLIC_ENDPOINT=<project-ref>.supabase.co/storage/v1/s3
   S3_ACCESS_KEY=<supabase_s3_access_key>
   S3_SECRET_KEY=<supabase_s3_secret_key>
   S3_REGION=ap-southeast-1
   S3_USE_SSL=true
   S3_PUBLIC_USE_SSL=true
   S3_BUCKET_DOCUMENTS=hris-documents
   S3_BUCKET_SELFIES=hris-selfies
   S3_BUCKET_PAYSLIPS=hris-payslips
   S3_SSE=
   ```

### Opsi B: Email Aktivasi & Notifikasi — Brevo SMTP (300 Email/Hari Gratis)
1. Daftar gratis di **<https://www.brevo.com>** (tanpa kartu kredit).
2. Buka **SMTP & API → tab SMTP** → buat SMTP Key.
3. Tambahkan ke **Environment Variables** pada **Vercel Project 1 (`ranah-hris-api`)**, lalu Redeploy:
   ```text
   SMTP_ADDR=smtp-relay.brevo.com:587
   SMTP_USER=<email-login-brevo>
   SMTP_PASS=<smtp-key-brevo>
   SMTP_TLS_MODE=required
   MAIL_FROM=Ranah HRIS <email-terverifikasi-di-brevo>
   ```

---

## Troubleshooting Khusus Full Vercel + Neon

1. **Request `/api/v1/*` mengembalikan halaman HTML "Authentication Required" atau 401 Vercel:**
   - Buka **Project 1 (`ranah-hris-api`) → Settings → Deployment Protection** → matikan *Vercel Authentication* untuk Production (lihat Langkah 3 poin 8).
2. **Error `CSRF_REJECTED` (HTTP 403) saat login:**
   - Pastikan `FRONTEND_URL` dan `ALLOWED_ORIGINS` di Project 1 **sama persis** dengan URL di address bar browser (`https://ranah-hris.vercel.app`, **tanpa `/` di akhir**), lalu **Redeploy** Project 1.
   - Selalu buka **Production URL** Vercel, bukan URL Preview sementara (`*-git-main-*.vercel.app`).
3. **Error `502 Bad Gateway` atau `404` saat login:**
   - Cek `BACKEND_URL` di **Project 2 (`ranah-hris`)**: harus `https://ranah-hris-api.vercel.app` (tanpa `/` dan tanpa `/api/v1` di belakang). Setiap kali mengubah Environment Variables di Vercel, **wajib klik Redeploy**.
   - Pastikan `https://ranah-hris-api.vercel.app/api/v1/readyz` bisa dibuka dan mengembalikan `"status":"ok"`.
4. **Build Backend di Vercel gagal karena versi Go atau `main.go` tidak ditemukan:**
   - Pastikan **Root Directory** pada Project 1 sudah diset ke **`backend`** (bukan root repo!) dan **Framework Preset** adalah **`Go`**.
5. **Seeder dari laptop gagal `context deadline exceeded` saat konek ke Neon:**
   - Beberapa Wi-Fi/ISP lokal memblokir port keluar **5432**. Cek di PowerShell:
     ```powershell
     nslookup -type=A ep-xxxx.ap-southeast-1.aws.neon.tech
     Test-NetConnection -ComputerName <IP_V4_HASIL_NSLOOKUP> -Port 5432
     ```
   - Jika `TcpTestSucceeded : False`, sambungkan laptop sementara ke **hotspot HP** atau aktifkan **Cloudflare WARP (1.1.1.1)** saat menjalankan `go run ./cmd/seed ...`.
6. **Error dekripsi NIK/NPWP/Rekening saat membuka detail karyawan:**
   - Artinya `ENCRYPTION_KEYS` / `BLIND_INDEX_KEY` saat menjalankan seeder berbeda dengan yang dipasang di Vercel Backend. Samakan nilainya, reset schema Neon (`DROP SCHEMA public CASCADE; CREATE SCHEMA public;`), lalu jalankan seeder ulang.
7. **Beralih dari Mode Demo ke Produksi Nyata:**
   - Di Vercel Frontend, ubah `NEXT_PUBLIC_DEMO_MODE` → `false` lalu Redeploy.
   - Aktifkan kembali kewajiban 2FA di menu **Administrasi → Role & Akses** (atau SQL: `UPDATE roles SET requires_2fa = true WHERE code IN ('SUPER_ADMIN','HR','FINANCE','DIRECTOR');`).
   - Ikuti daftar lengkap di [docs/runbooks/go-live-checklist.md](docs/runbooks/go-live-checklist.md).
