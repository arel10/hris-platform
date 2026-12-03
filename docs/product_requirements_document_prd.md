# Product Requirements Document (PRD) — Aplikasi HR Management (HRIS)

**Versi:** 1.0  
**Target Skala:** 1 Badan Usaha (PT), Multi-Lokasi Kantor, hingga 500 Karyawan (Tetap & PKWT)  
**Platform:** Web Responsif / Progressive Web App (PWA)  
**Tim Pengembang:** Single (Rilis Bertahap)

---

## 1. Ringkasan Eksekutif & Tujuan Bisnis

Aplikasi HR Management (HRIS) ini dibangun untuk menggantikan proses administrasi SDM manual berbasis spreadsheet menjadi satu sistem terpusat yang aman, akurat, dan transparan.

### Tujuan Utama
1. **Sentralisasi Data Karyawan:** Satu sumber kebenaran (*single source of truth*) untuk profil, kontrak, riwayat jabatan, dan dokumen karyawan.
2. **Otomatisasi Absensi & Lembur:** Pencatatan kehadiran berbasis web/PWA (kantor, lapangan, WFH) lengkap dengan validasi geofence dan pengajuan lembur sesuai regulasi.
3. **Alur Cuti yang Efisien:** Pengajuan, perhitungan saldo otomatis, delegasi atasan, dan persetujuan berjenjang dengan jejak audit lengkap.
4. **Penggajian Akurat & Terkunci:** Perhitungan payroll bulanan berbasis komponen fleksibel, verifikasi berjenjang, dan slip gaji *immutable*.
5. **Transparansi & Pelaporan:** Akses mandiri (*Employee Self-Service*) untuk karyawan serta laporan strategis untuk HR, Finance, dan Director.
6. **Keamanan & Kepatuhan:** Perlindungan data pribadi dan finansial sesuai UU Pelindungan Data Pribadi (UU PDP).

---

## 2. Profil Pengguna (User Personas & Roles)

| Role | Tujuan Utama di Sistem | Kebutuhan Kunci |
|---|---|---|
| **Super Admin** | Menjaga konfigurasi, keamanan, dan stabilitas sistem | Manajemen role/permission, lokasi kantor, audit log, 2FA |
| **HR** | Mengelola siklus hidup karyawan, absensi, cuti, dan kepatuhan | Onboarding cepat, validasi anomali absensi, finalisasi cuti, rekap cut-off |
| **Manager** | Memantau kehadiran dan menyetujui permintaan timnya | Dashboard tim, approval cepat cuti/lembur/koreksi, delegasi saat cuti |
| **Employee** | Melakukan absensi harian dan mengakses data pribadinya | Check-in/out ringan via HP (PWA), ajukan cuti/lembur, unduh slip gaji |
| **Finance** | Memverifikasi dan memproses penggajian tepat waktu | Kalkulasi batch payroll, verifikasi komponen gaji, export file bank & pajak |
| **Director / Owner** | Memantau kondisi SDM dan biaya gaji secara strategis | Ringkasan headcount, turnover, tren lembur, total biaya payroll, approval akhir |

---

## 3. Ruang Lingkup Produk (Scope)

### Dalam Ruang Lingkup (Fase 0 – Fase 5 / Rilis Utama)
* **Autentikasi & Keamanan:** Login email/password, aktivasi akun otomatis saat onboarding, 2FA (TOTP) wajib untuk role sensitif, RBAC granular + pembatasan *data scope*, audit log.
* **Employee Management:** Manajemen organisasi (departemen, jabatan, multi-lokasi), CRUD profil terpisah (pribadi, pekerjaan, payroll/pajak), riwayat kontrak & jabatan, dokumen privat, import/export Excel.
* **Attendance & Overtime:** Jadwal kerja Senin–Jumat (08.00–17.00), hari libur nasional/perusahaan, check-in/out GPS + geofence + selfie opsional, koreksi absensi, pengajuan & perhitungan lembur (PP 35/2021).
* **Leave Management:** Konfigurasi jenis cuti PT swasta, jatah cuti tahunan 12 hari (tanpa *carry-over*), pengajuan/revisi/pembatalan, approval berjenjang + delegasi & eskalasi, kalender tim.
* **Payroll Management:** Cut-off tanggal 20, gajian tanggal 25, komponen pendapatan & potongan fleksibel (nominal/persentase), pilihan metode PPh 21 (Gross/Gross-Up/Net) per karyawan, verifikasi Finance, approval & lock *immutable*, koreksi via *payroll adjustment*, slip gaji PDF, export file bank/BPJS/pajak.

### Di Luar Ruang Lingkup Awal (Fase 6 / Pengembangan Lanjutan)
* Pinjaman karyawan, kasbon, dan *reimbursement*.
* Mesin kalkulasi otomatis PPh 21 skema TER (PMK 168/2023) & batas upah (*cap*) BPJS otomatis.
* Integrasi langsung (*API-to-API*) ke perbankan, Coretax, BPJS, atau mesin absensi fisik.
* Aplikasi mobile native (iOS/Android) dan absensi mode offline.
* Modul rekrutmen (ATS) dan manajemen kinerja (KPI/OKR).

---

## 4. Metrik Keberhasilan (Success Metrics)

| Aspek | Target |
|---|---|
| Efisiensi proses payroll | Waktu persiapan payroll turun dari berhari-hari menjadi kurang dari 2 hari kerja setelah cut-off tgl 20 |
| Adopsi absensi harian | Minimal 95% karyawan aktif melakukan check-in/out mandiri via web/PWA dalam bulan pertama |
| Akurasi data & audit | 0 perubahan data payroll *locked* tanpa catatan `payroll_adjustments` dan `audit_logs` |
| Waktu respon sistem | Rata-rata respons API di bawah 500 ms pada beban hingga 500 pengguna aktif |
| Ketersediaan layanan | Uptime awal minimal 99,5% per bulan di jam operasional |

---

## 5. Alur Pengembangan Bertahap & Roadmap (Single Developer)

Agar pengembangan tetap ringan, risiko terukur, dan perusahaan bisa merasakan manfaat sistem lebih cepat tanpa menunggu semua modul selesai, pengembangan dibagi menjadi **6 fase operasional** (estimasi total 16–17 minggu untuk rilis penuh).

### Fase 0 — Fondasi, Infrastruktur & Keamanan Dasar (Minggu 1–2)
* **Tujuan:** Menyiapkan fondasi kode, database, keamanan, dan alur deployment agar pengembangan fitur berikutnya cepat dan konsisten.
* **Deliverables:**
  * Setup monorepo (`backend/`, `frontend/`, `docs/`, `deploy/`) dan Docker Compose lokal (PostgreSQL, MinIO, Mailpit).
  * Skema migrasi awal: `users`, `roles`, `permissions`, `role_permissions`, `audit_logs`, `refresh_tokens`.
  * Sistem autentikasi (Argon2id, JWT via `HttpOnly` Cookie, aktivasi akun via email, 2FA TOTP untuk role sensitif).
  * Middleware RBAC + *Scope Resolver* + *Audit Logger*.
  * Kerangka UI layout dasar (login, setup 2FA, navigasi sesuai permission).
* **Kriteria Selesai (DoD):** Super Admin dapat login dengan 2FA, mengelola role, dan setiap aksi sensitif tercatat di audit log.

### Fase 1 — Master Organisasi & Employee Management (Minggu 3–5)
* **Tujuan:** Memusatkan database karyawan dan menggantikan file Excel master karyawan.
* **Deliverables:**
  * Master data: Departemen, Jabatan, Lokasi Kantor (koordinat + radius geofence).
  * CRUD Karyawan (terpisah: profil, pekerjaan/kontrak, rekening & pajak).
  * Auto-provisioning akun karyawan + email aktivasi mandiri saat HR menambah karyawan baru.
  * Riwayat perubahan jabatan/kontrak (`employee_employments`) dan upload dokumen privat (S3 Pre-signed URL).
  * Import Excel massal (dengan validasi & pratinjau error) serta Export Excel/PDF.
* **Kriteria Selesai (DoD):** Seluruh data karyawan existing (<500 orang) berhasil diimpor dan karyawan dapat mengaktifkan akunnya sendiri.

### Fase 2 — Attendance Management & Lembur (Minggu 6–8)
* **Tujuan:** Mengotomatisasi pencatatan kehadiran harian dan lembur.
* **Deliverables:**
  * Konfigurasi jadwal kerja (Senin–Jumat 08.00–17.00, toleransi keterlambatan) dan kalender hari libur (`holidays`).
  * Fitur Check-In & Check-Out responsif/PWA (capture GPS, cek geofence kantor, deteksi WFH/lapangan, upload selfie opsional).
  * Deteksi anomali otomatis (di luar geofence, akurasi GPS rendah, lupa check-out).
  * Pengajuan & approval koreksi absensi serta Surat Perintah Lembur (SPL) dengan kalkulasi jam lembur PP 35/2021.
  * Rekap absensi bulanan dan export Excel.
* **Kriteria Selesai (DoD):** Karyawan dapat absen harian via browser HP; HR dapat memantau dan menutup rekap absensi per tanggal 20.

### Fase 3 — Leave Management & Approval Engine (Minggu 9–11)
* **Tujuan:** Mendigitalisasi seluruh pengajuan cuti dan izin dengan mekanisme delegasi yang andal.
* **Deliverables:**
  * Konfigurasi jenis cuti PT swasta dan mesin saldo cuti tahunan (12 hari, hangus akhir tahun, opsi potong cuti bersama).
  * Pengajuan, pembatalan, dan revisi cuti tanpa menghapus riwayat transaksi.
  * Approval berjenjang (Manager → HR), dukungan delegasi saat Manager cuti, serta eskalasi otomatis ke HR jika SLA terlewati.
  * Sinkronisasi otomatis cuti yang disetujui ke status absensi dan kalender cuti tim.
  * Laporan penggunaan & sisa saldo cuti.
* **Kriteria Selesai (DoD):** Pengajuan cuti berjalan end-to-end dan otomatis memotong saldo serta muncul di rekap absensi.
* **Milestone Internal (Soft Launch 1):** Perusahaan sudah dapat mulai menggunakan sistem untuk Data Karyawan, Absensi, Lembur, dan Cuti secara produksi.

### Fase 4 — Payroll Engine & Reporting Strategis (Minggu 12–15)
* **Tujuan:** Mengotomatisasi perhitungan gaji bulanan, penerbitan slip gaji, dan pelaporan manajemen.
* **Deliverables:**
  * Pengaturan komponen gaji fleksibel (tetap, persentase, prorata, lembur PP 35/2021, potongan BPJS/PPh 21 fleksibel + flag Gross/Gross-Up/Net).
  * Manajemen periode payroll (cut-off tgl 20, bayar tgl 25) dan integrasi penarikan rekap absensi/lembur/cuti.
  * Proses kalkulasi batch di *background job* (River Queue) dan layar verifikasi Finance.
  * Approval berjenjang & *locking* payroll (*immutable*), modul `payroll_adjustments` untuk koreksi/rapel.
  * Generate PDF slip gaji otomatis (privat, bisa diunduh karyawan) dan export file transfer bank / laporan payroll.
  * Dashboard strategis Director/Owner dan laporan HR menyeluruh.
* **Kriteria Selesai (DoD):** Uji coba paralel (*parallel run*) payroll 1 periode penuh menghasilkan angka 100% sesuai perhitungan manual Finance.

### Fase 5 — Hardening, UAT & Go-Live Penuh (Minggu 16–17)
* **Tujuan:** Memastikan keandalan, keamanan, dan kesiapan operasional di produksi.
* **Deliverables:**
  * *Load testing* (simulasi 500 karyawan check-in serentak jam 08.00 & batch payroll).
  * Uji penetrasi dasar (OWASP Top 10, isolasi scope antar Manager/Employee, akses Pre-signed URL).
  * Setup backup otomatis PostgreSQL terenkripsi + simulasi *restore* di server staging.
  * Pelatihan pengguna (HR, Finance, Manager) & Go-Live di Cloud region Jakarta.

### Fase 6 — Pengembangan Lanjutan (Pasca Go-Live)
* Mesin PPh 21 TER (PMK 168/2023) & hitung ulang Desember Pasal 17 + kalkulasi *cap* BPJS otomatis.
* Modul Reimbursement, Kasbon, dan Pinjaman Karyawan.
* Modul Evaluasi Kinerja (Performance Review) dan *Offboarding Checklist* lanjutan.

---

## 6. Pola Kerja Tim Ringan (Single Developer)

* **Alur Kerja Git:** Gunakan *trunk-based* ringan (`main` untuk produksi, `staging` untuk UAT, branch fitur singkat `feat/<modul>`).
* **Kontrak API Lebih Dulu (*Contract-First*):** Setiap awal sprint (2 minggu), sepakati endpoint di `API-SPEC.md` agar developer backend dan frontend (jika terpisah) bisa bekerja paralel tanpa saling tunggu.
* **Prioritas Automated Test:** Fokuskan *unit test* pada logika kritikal yang mahal jika salah: perhitungan lembur PP 35/2021, pemotongan saldo cuti, kalkulasi payroll (`decimal`), dan pengecekan izin akses (*RBAC scope*).