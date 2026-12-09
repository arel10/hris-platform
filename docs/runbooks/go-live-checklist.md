# Go-Live Checklist & Deployment Runbook — Ranah HRIS

Runbook ini menjadi panduan operasional cutover produksi platform HRIS **Ranah** di infrastruktur Cloud Indonesia (`ap-southeast-3` / IDCloudHost / Biznet Gio) sesuai [PRD §Fase 5](file:///d:/Project/hris-platform/docs/product_requirements_document_prd.md#L123-L130) dan [SRS §3](file:///d:/Project/hris-platform/docs/software_requirements_specification_srs.md#L175-L190).

---

## 1. Provisioning Infrastruktur (Region Indonesia — UU PDP)

- [ ] **Lokasi Data:** Pastikan VM/container, Managed PostgreSQL, dan Object Storage (S3/MinIO) berada di data center Indonesia (Jakarta `ap-southeast-3` / IDCloudHost / Biznet Gio) untuk memenuhi kepatuhan transfer lintas batas UU PDP No. 27/2022.
- [ ] **Firewall / Security Group:**
  - Publik hanya membuka port `80/TCP` (redirect ACME/HTTPS) dan `443/TCP+UDP` (TLS 1.3 Caddy).
  - Port `8080` (Go API), `3000` (Next.js), `5432` (PostgreSQL), dan `9000` (S3 internal) **tidak pernah diekspos ke internet publik**.
- [ ] **Database PostgreSQL 16/17:**
  - SSL wajib aktif (`sslmode=require` atau `sslmode=verify-full`).
  - Enkripsi disk at-rest aktif (AES-256).
  - Buat role aplikasi berhak minimum (tanpa `SUPERUSER`) dan role khusus backup read-only (`pg_read_all_data`).
- [ ] **Object Storage Privat (S3 / MinIO):**
  - Buat 4 bucket dengan akses **Block All Public Access = ON**:
    1. `hris-documents` (KTP, NPWP, kontrak, surat sakit)
    2. `hris-selfies` (foto selfie check-in/out)
    3. `hris-payslips` (PDF slip gaji terbit)
    4. `hris-backups` (arsip backup DB terenkripsi)
  - Aktifkan Server-Side Encryption (`AES256` / SSE-S3) pada semua bucket.
  - Pasang **Lifecycle Rule** pada `hris-selfies`: hapus otomatis objek berusia **> 365 hari** (kepatuhan retensi foto selfie 1 tahun pada [RBAC-SECURITY §6.3](file:///d:/Project/hris-platform/docs/rbac_security_uu_pdp_compliance_specification.md#L109)).
  - Pasang **Lifecycle Rule** pada `hris-backups`: prefix `daily/` hapus setelah 30 hari; prefix `monthly/` hapus setelah 365 hari.

---

## 2. Generasi Kunci Kriptografi & Environment (`/etc/ranah/prod.env`)

Jangan pernah memakai nilai dari `.env.example`! Hasilkan kunci baru di host aman (`chmod 600 /etc/ranah/prod.env`):

```bash
# Hasilkan kunci acak baru:
JWT_SECRET="$(openssl rand -base64 48 | tr -d '\n')"
ENC_KEY_V1="$(openssl rand -base64 32 | tr -d '\n')"
BLIND_INDEX_KEY="$(openssl rand -base64 32 | tr -d '\n')"
BACKUP_ENCRYPTION_KEY="$(openssl rand -base64 48 | tr -d '\n')"
```

Verifikasi seluruh variabel wajib sebelum menyalakan stack:
- [ ] `APP_ENV=production`
- [ ] `COOKIE_SECURE=true`
- [ ] `DATABASE_URL` menggunakan `sslmode=require` (atau `verify-full`)
- [ ] `FRONTEND_URL` & `ALLOWED_ORIGINS` menggunakan `https://<domain-produksi>`
- [ ] `ENCRYPTION_KEYS="1:<ENC_KEY_V1>"` dan `BLIND_INDEX_KEY="<BLIND_INDEX_KEY>"` terpisah
- [ ] `TRUSTED_PROXIES` diset ke CIDR subnet Docker/Load Balancer produksi (mis. `172.16.0.0/12`)
- [ ] `SMTP_TLS_MODE=required` dengan domain pengirim sudah terkonfigurasi **SPF, DKIM, dan DMARC**
- [ ] `S3_USE_SSL=true`, `S3_PUBLIC_USE_SSL=true`, `S3_SSE=AES256`, `S3_BUCKET_PAYSLIPS=hris-payslips`
- [ ] `NEXT_PUBLIC_DEMO_MODE=false` pada build frontend (mematikan kartu Akun Demo di halaman `/login`)
- [ ] Simpan salinan terenkripsi `ENCRYPTION_KEYS`, `BLIND_INDEX_KEY`, dan `BACKUP_ENCRYPTION_KEY` di brankas rahasia perusahaan (mis. Password Manager perusahaan / KMS terpisah dari server).

---

## 3. Deployment & Smoke Test Awal

1. **Deploy stack produksi:**
   ```bash
   docker compose -f deploy/docker-compose.prod.yml --env-file /etc/ranah/prod.env up -d --build
   ```
2. **Verifikasi probe kesehatan:**
   - [ ] `curl -sf https://<domain>/api/v1/livez` → `200 OK`
   - [ ] `curl -sf https://<domain>/api/v1/readyz` → `200 OK` (`database: "ok"`, `storage: "ok"`)
   - [ ] Verifikasi TLS 1.3 & header keamanan (`Strict-Transport-Security`, `X-Frame-Options: DENY`, `Content-Security-Policy`, `X-Content-Type-Options: nosniff`).
3. **Hardening akun awal:**
   - [ ] Login sebagai `BOOTSTRAP_ADMIN_EMAIL`, wajib aktifkan **2FA TOTP** dan simpan recovery codes di brankas offline.
   - [ ] Setelah bootstrap selesai, kosongkan `BOOTSTRAP_ADMIN_PASSWORD` di `/etc/ranah/prod.env` dan restart container `backend`.
   - [ ] Buka menu **Administrasi → Status Sistem** (`/admin/system`) dan pastikan seluruh indikator (`Database`, `Object Storage`, `Cookie Secure`, `Isolasi Blind Index`, `SMTP TLS`) berstatus hijau.

---

## 4. Otomasi Backup & Pemantauan

- [ ] Pasang cron harian pukul 02:00 WIB menggunakan `deploy/backup/backup_postgres.sh` (lihat [deploy/backup/README.md](file:///d:/Project/hris-platform/deploy/backup/README.md)).
- [ ] Jalankan 1× backup manual perdana dan uji restore ke database staging kosong (`restore_postgres.sh`), pastikan `immutability_triggers = 7` dan RTO tercatat **< 4 jam**.
- [ ] Pasang monitoring uptime eksternal (UptimeRobot / BetterStack / Grafana) terhadap `GET https://<domain>/api/v1/readyz` (interval 1 menit, alert ke WhatsApp/Slack/Email IT Ops).
- [ ] Arahkan log JSON stdout dari `backend` & `caddy` ke pengumpul log terpusat (Loki/CloudWatch/Logtail) dengan alert untuk `http_slow_request` (`duration_ms >= 500`), status `5xx`, dan aksi audit `severity=HIGH` (`REFRESH_TOKEN_REUSE_DETECTED`, `ACCESS_DENIED` beruntun).

---

## 5. Cutover & Syarat Go-Live Penuh

- [ ] Seluruh skenario pada [UAT Test Script](file:///d:/Project/hris-platform/docs/runbooks/uat-test-script.md) telah ditandatangani oleh perwakilan HR, Finance, Manager, Director, dan Employee.
- [ ] **Parallel Run Payroll (1 siklus penuh):** Hasil kalkulasi Ranah vs sistem/Excel lama telah direkonsiliasi dengan **selisih Rp 0** (Gaji Pokok, Lembur PP 35/2021, BPJS 5 komponen, PPh 21 TER/Gross-Up, THP, CSV Transfer Bank).
- [ ] Import data master karyawan produksi (`POST /api/v1/employees/import?dry_run=true` terlebih dahulu, verifikasi 0 error, baru commit) + distribusi email aktivasi.
- [ ] Sosialisasi & sesi pelatihan singkat per peran (HR, Finance, Manager, Karyawan) selesai.

---

## 6. Rencana Rollback Cepat

Jika ditemukan insiden kritis pasca rilis versi baru:
1. Hentikan perubahan data baru (`docker compose ... stop frontend` atau tampilkan halaman pemeliharaan di Caddy).
2. Kembalikan tag/image container ke rilis stabil sebelumnya (`docker compose ... up -d`).
3. Jika migrasi database perlu dikembalikan, lakukan restore penuh dari snapshot backup pra-rilis menggunakan `deploy/backup/restore_postgres.sh` ke database bersih lalu verifikasi `/api/v1/readyz`.
4. Catat kronologi pada post-mortem internal sebelum penjadwalan ulang rilis.
