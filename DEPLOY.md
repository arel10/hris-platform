# Panduan Deployment Gratis — Ranah HRIS (Vercel + Render/Koyeb + Neon)

Dokumen ini memandu cara men-deploy **Ranah HRIS** secara **100% gratis (tanpa kartu kredit untuk setup dasar)** agar bisa langsung dibuka publik sebagai demo atau portofolio:

- **Frontend (Next.js 16):** **Vercel** (Free Hobby Plan)
- **Backend (Go 1.26 Docker):** **Render** (Free Web Service — *alternatif: Koyeb*)
- **Database (PostgreSQL 17):** **Neon** (Free Tier — region Singapore `ap-southeast-1`)
- **Object Storage S3 (Opsional):** **Cloudflare R2** atau **Supabase Storage** *(boleh dikosongkan dulu saat demo awal — PDF Slip Gaji tetap bisa diunduh otomatis melalui streaming backend!)*
- **SMTP Email (Opsional):** **Brevo** (300 email/hari gratis)

> Untuk deployment produksi perusahaan nyata di Cloud Indonesia (VPS + Docker Compose + Caddy TLS 1.3 + Backup Otomatis), gunakan [docs/runbooks/go-live-checklist.md](docs/runbooks/go-live-checklist.md).

---

## Arsitektur Deployment Gratis

```mermaid
flowchart LR
    User["Pengunjung / Browser"] -->|"HTTPS (Same-Origin Cookie)"| Vercel["Vercel\nNext.js 16 BFF\nhttps://ranah-hris.vercel.app"]
    Vercel -->|"Rewrite /api/v1/*\nvia BACKEND_URL"| Render["Render (Docker Go)\nhttps://ranah-api.onrender.com"]
    Render -->|"PostgreSQL SSL\n(sslmode=require)"| Neon[("Neon PostgreSQL 17\nSingapore ap-southeast-1")]
    Render -.->|"Opsional"| R2["Cloudflare R2 / S3\n(Dokumen & Selfie)"]
```

**Kenapa kombinasi ini berjalan mulus tanpa kendala cookie lintas-domain?**
File [frontend/next.config.ts](frontend/next.config.ts) sudah meneruskan semua request `/api/v1/*` di sisi server Vercel menuju `BACKEND_URL`. Akibatnya, browser hanya melihat satu domain (`*.vercel.app`), sehingga cookie `HttpOnly; Secure; SameSite=Lax` dan proteksi CSRF `OriginCheck` bekerja sempurna di Chrome, Safari iOS/macOS, Edge, dan Firefox.

---

## Langkah 1 — Buat Database PostgreSQL di Neon (Gratis)

1. Daftar / login ke **<https://neon.tech>** (gratis, tanpa kartu kredit).
2. Klik **New Project**:
   - **Project Name:** `ranah-hris`
   - **Postgres Version:** `17` (atau `16`)
   - **Region:** pilih **Asia Pacific (Singapore) — `aws-ap-southeast-1`** (latensi terendah ke Indonesia).
3. Di dashboard project Neon → klik **Connect** → salin **Connection String** (pilih tab **Pooled connection** untuk `DATABASE_URL` aplikasi, dan siapkan juga **Direct connection** bila ingin menjalankan backup/seeder cepat).
4. Pastikan di ujung connection string terdapat `sslmode=require`, contoh:
   ```text
   postgres://neondb_owner:PASSWORD@ep-xxxx-pooler.ap-southeast-1.aws.neon.tech/neondb?sslmode=require
   ```

---

## Langkah 2 — Hasilkan Kunci Kriptografi Rahasia

Backend menolak startup pada `APP_ENV=production` jika memakai rahasia bawaan `.env.example` atau tidak memisahkan `BLIND_INDEX_KEY`. Hasilkan 3 kunci acak baru di terminal lokal Anda lalu simpan sementara di catatan aman:

**Windows PowerShell:**
```powershell
$rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
function New-B64([int]$len) { $b = New-Object byte[] $len; $rng.GetBytes($b); [Convert]::ToBase64String($b) }

"JWT_SECRET=" + (New-B64 48)
"ENCRYPTION_KEYS=1:" + (New-B64 32)
"BLIND_INDEX_KEY=" + (New-B64 32)
```

**macOS / Linux / Git Bash:**
```bash
echo "JWT_SECRET=$(openssl rand -base64 48 | tr -d '\n')"
echo "ENCRYPTION_KEYS=1:$(openssl rand -base64 32 | tr -d '\n')"
echo "BLIND_INDEX_KEY=$(openssl rand -base64 32 | tr -d '\n')"
```

---

## Langkah 3 — Deploy Backend Go ke Render (Gratis, Tanpa Kartu Kredit)

1. Pastikan repo GitHub Anda sudah ter-push (jangan push `.env`! Cek `.gitignore`).
2. Daftar / login ke **<https://render.com>** menggunakan akun GitHub.
3. Klik **New +** → **Web Service** → hubungkan repository `hris-platform` Anda.
4. Isi pengaturan build:
   - **Name:** `ranah-hris-api` (URL Anda akan menjadi `https://ranah-hris-api.onrender.com`)
   - **Region:** **Singapore (Southeast Asia)**
   - **Branch:** `main`
   - **Root Directory:** `backend`
   - **Language / Runtime:** **Docker** *(Render otomatis memakai `backend/Dockerfile`)*
   - **Instance Type:** **Free**
5. Buka **Advanced** → isi **Health Check Path:** `/api/v1/readyz`.
6. Tambahkan **Environment Variables** berikut di Render:

| Key | Nilai | Catatan |
|---|---|---|
| `APP_ENV` | `production` | Mengaktifkan validasi keamanan produksi |
| `DATABASE_URL` | `postgres://...neon.tech/neondb?sslmode=require` | Connection string Neon dari Langkah 1 |
| `DB_MIN_CONNS` | `1` | Hemat koneksi di Neon Free Tier |
| `DB_MAX_CONNS` | `10` | Aman untuk instance gratis |
| `JWT_SECRET` | *(hasil Langkah 2)* | Min. 32 karakter acak |
| `ENCRYPTION_KEYS` | `1:<hasil Langkah 2>` | Kunci AES-256-GCM enkripsi PII |
| `BLIND_INDEX_KEY` | *(hasil Langkah 2)* | Wajib terpisah pada production |
| `COOKIE_SECURE` | `true` | Wajib HTTPS |
| `FRONTEND_URL` | `https://<project-anda>.vercel.app` | *Isi sementara, perbarui setelah Langkah 4* |
| `ALLOWED_ORIGINS` | `https://<project-anda>.vercel.app` | *Sama persis dengan URL Vercel tanpa `/` akhir* |
| `TRUSTED_PROXIES` | `0.0.0.0/0,::/0` | Karena Render & Vercel berada di balik edge proxy dinamis |
| `S3_ENDPOINT` | *(kosongkan)* | Kosongkan jika belum memakai R2/S3 (PDF slip gaji tetap berfungsi!) |
| `SMTP_ADDR` | *(kosongkan / isi Brevo)* | Kosongkan bila belum ingin kirim email aktivasi |
| `SMTP_TLS_MODE` | `opportunistic` | Ubah ke `required` jika sudah mengisi SMTP Brevo |
| `MAIL_FROM` | `Ranah HRIS <no-reply@ranah.id>` | Nama pengirim email |
| `PRIVACY_NOTICE_VERSION` | `2026-01` | Versi persetujuan UU PDP |
| `TOTP_ISSUER` | `Ranah HRIS` | Nama issuer aplikasi 2FA |

7. Klik **Create Web Service**. Tunggu proses build Docker Go selesai (~2–3 menit).
8. Verifikasi backend hidup dengan membuka di browser:
   `https://<nama-service-anda>.onrender.com/api/v1/readyz` → harus mengembalikan:
   ```json
   {"data":{"checks":{"database":"ok","storage":"disabled"},"status":"ok"}}
   ```

> **Alternatif Backend Gratis Lain — Koyeb (`koyeb.com`):**
> Langkahnya identik: pilih **Create Web Service → GitHub → Root Directory: `backend` → Builder: Dockerfile**, region **Singapore**, port **8080**, lalu masukkan tabel Environment Variables yang sama persis.

---

## Langkah 4 — Deploy Frontend Next.js ke Vercel (Gratis)

1. Login ke **<https://vercel.com>** menggunakan akun GitHub.
2. Klik **Add New… → Project** → pilih repository `hris-platform`.
3. Isi konfigurasi project:
   - **Framework Preset:** `Next.js`
   - **Root Directory:** klik **Edit** → pilih **`frontend`**
4. Tambahkan **Environment Variables** di Vercel:

| Key | Nilai | Catatan |
|---|---|---|
| `BACKEND_URL` | `https://ranah-hris-api.onrender.com` | URL backend Render (tanpa `/` di akhir!) |
| `NEXT_PUBLIC_DEMO_MODE` | `true` | Menampilkan kartu **Akun Demo 1-Klik** di `/login` (`false` untuk produksi perusahaan nyata) |
| `NEXT_PUBLIC_DEMO_PASSWORD` | `Password_123` | Harus sama dengan `SEED_PASSWORD` di Langkah 5 |

5. Klik **Deploy**. Setelah selesai, salin URL produksi Vercel Anda (mis. `https://ranah-hris.vercel.app`).
6. **PENTING — Kembali ke Render (Backend):**
   Perbarui `FRONTEND_URL` dan `ALLOWED_ORIGINS` di Render agar persis sama dengan URL Vercel final Anda (mis. `https://ranah-hris.vercel.app`), lalu simpan (Render akan redeploy cepat ~15 detik).

> **Catatan Jika Pakai Custom Domain:** Jika nanti menambahkan custom domain (mis. `hris.domainanda.com`), masukkan kedua origin dipisahkan koma di `ALLOWED_ORIGINS`:
> `https://ranah-hris.vercel.app,https://hris.domainanda.com`

---

## Langkah 5 — Isi Data Demo Realistis ke Neon (Sekali Jalan)

Jalankan seeder `backend/cmd/seed` **1 kali dari komputer lokal Anda** mengarah ke database Neon menggunakan kunci `ENCRYPTION_KEYS` & `BLIND_INDEX_KEY` yang **persis sama** dengan yang Anda pasang di Render!

> **Peringatan Penting:** Nilai `ENCRYPTION_KEYS` dan `BLIND_INDEX_KEY` saat menjalankan seeder **WAJIB 100% identik** dengan yang ada di Render, karena NIK, NPWP, rekening bank, dan nomor BPJS dienkripsi langsung oleh seeder sebelum disimpan ke Neon!

**Windows PowerShell (di folder `backend/`):**
```powershell
cd backend

$env:APP_ENV = "production"
$env:DATABASE_URL = "postgres://neondb_owner:PASSWORD@ep-xxxx.ap-southeast-1.aws.neon.tech/neondb?sslmode=require"
$env:JWT_SECRET = "<JWT_SECRET_YANG_SAMA_DENGAN_RENDER>"
$env:ENCRYPTION_KEYS = "1:<KEY_V1_YANG_SAMA_DENGAN_RENDER>"
$env:BLIND_INDEX_KEY = "<BLIND_KEY_YANG_SAMA_DENGAN_RENDER>"
$env:COOKIE_SECURE = "true"
$env:FRONTEND_URL = "https://ranah-hris.vercel.app"
$env:ALLOWED_ORIGINS = "https://ranah-hris.vercel.app"
$env:TRUSTED_PROXIES = "0.0.0.0/0,::/0"
$env:S3_ENDPOINT = ""
$env:SEED_PASSWORD = "Password_123"

# Jalankan dengan --allow-non-dev --demo-mode (menonaktifkan wajib 2FA agar semua 6 akun demo bisa login 1-klik)
go run ./cmd/seed --allow-non-dev --demo-mode
```

> Jika Anda **ingin tetap memaksa 2FA** (mis. untuk uji coba privat sendiri), hapus flag `--demo-mode` dari perintah di atas.

Setelah selesai, buka **`https://ranah-hris.vercel.app/login`** dan klik salah satu dari 6 akun demo (**Super Admin, Director, HR Admin, Finance, Manager, Karyawan**)!

---

## Langkah 6 — (Opsional) Mengaktifkan Upload File & Email Gratis

Saat `S3_ENDPOINT` kosong, seluruh fitur inti tetap berjalan normal **termasuk unduh PDF Slip Gaji, Export Excel/PDF, Bank Transfer CSV, Absensi GPS, Cuti, Approval, Laporan, dan Ekspor UU PDP**. Anda baru membutuhkan Object Storage jika ingin mengaktifkan **upload dokumen KTP/Kontrak, foto selfie absensi, dan lampiran surat sakit**.

### Opsi A: Object Storage Gratis — Cloudflare R2 (10 GB gratis/bulan)
1. Buat 3 bucket privat di Cloudflare R2: `hris-documents`, `hris-selfies`, `hris-payslips`.
2. Buat R2 API Token (Object Read & Write) dan tambahkan ke Environment Variables Render:
   ```text
   S3_ENDPOINT=<account_id>.r2.cloudflarestorage.com
   S3_PUBLIC_ENDPOINT=<account_id>.r2.cloudflarestorage.com
   S3_ACCESS_KEY=<r2_access_key>
   S3_SECRET_KEY=<r2_secret_key>
   S3_USE_SSL=true
   S3_PUBLIC_USE_SSL=true
   S3_BUCKET_DOCUMENTS=hris-documents
   S3_BUCKET_SELFIES=hris-selfies
   S3_BUCKET_PAYSLIPS=hris-payslips
   S3_SSE=
   S3_REGION=auto
   ```

### Opsi B: Email SMTP Gratis — Brevo (300 email/hari gratis)
Tambahkan ke Environment Variables Render:
```text
SMTP_ADDR=smtp-relay.brevo.com:587
SMTP_USER=<email-login-brevo>
SMTP_PASS=<smtp-key-brevo>
SMTP_TLS_MODE=required
MAIL_FROM=Ranah HRIS <email-terverifikasi-anda>
```

---

## Tips Penting & Troubleshooting Free Tier

1. **Cold Start Render Free Tier (Tidur Setelah 15 Menit Idle):**
   - Instance gratis Render akan *spin down* setelah 15 menit tanpa trafik; permintaan pertama bisa memakan waktu 20–45 detik (bahkan kadang memicu timeout pertama di Vercel).
   - **Solusi Gratis:** Daftarkan monitor gratis di **UptimeRobot** (<https://uptimerobot.com>) atau **cron-job.org** untuk melakukan HTTP `GET` ke `https://<backend-anda>.onrender.com/api/v1/livez` setiap **10–14 menit**. *(Gunakan `/livez`, bukan `/readyz`, agar database Neon tidak perlu terus menyala dan kuota compute hours Neon tetap hemat!)*
2. **Error `CSRF_REJECTED` (403) saat Login:**
   - Pastikan `ALLOWED_ORIGINS` dan `FRONTEND_URL` di Render **sama persis** dengan URL di address bar browser (termasuk `https://` dan **tanpa** tanda `/` di belakang).
   - Jika membuka *Vercel Preview URL* (`https://ranah-hris-git-xxx.vercel.app`), origin tersebut akan ditolak kecuali ditambahkan ke `ALLOWED_ORIGINS` — selalu buka URL produksi utama Vercel.
3. **Beralih dari Demo ke Produksi Perusahaan Nyata:**
   - Set `NEXT_PUBLIC_DEMO_MODE=false` di Vercel lalu redeploy.
   - Aktifkan kembali kewajiban 2FA di menu **Administrasi → Role & Akses** (atau SQL `UPDATE roles SET requires_2fa = true WHERE code IN ('SUPER_ADMIN','HR','FINANCE','DIRECTOR')`).
   - Ikuti daftar lengkap di [docs/runbooks/go-live-checklist.md](docs/runbooks/go-live-checklist.md).
