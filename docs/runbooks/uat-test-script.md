# UAT Test Script, Uji Lintas-Browser & Panduan Parallel Run Payroll

Dokumen ini digunakan oleh tim **HR, Finance, Manager, Director, Karyawan**, dan **QA/IT** untuk menandatangani User Acceptance Testing (UAT) sebelum Go-Live penuh platform HRIS **Ranah**.

---

## 1. Matriks Uji Lintas-Browser & Perangkat Mobile

| Perangkat / Browser | Versi Minimum | Skenario Wajib Lulus | Status |
|---|---|---|---|
| Desktop — Google Chrome | Terbaru | Login + 2FA, Direktori, Import/Export Excel, Payroll Wizard, Unduh PDF Slip Gaji | [ ] |
| Desktop — Microsoft Edge | Terbaru | Login, Approval Inbox, Grafik Laporan Strategis, Audit Log | [ ] |
| Desktop — Mozilla Firefox | Terbaru | Login, Peta Leaflet Geofence, Koreksi Absensi, Rekap Cuti | [ ] |
| Desktop — Apple Safari (macOS) | Safari 17+ | Login HttpOnly Cookie, Modal & Drawer, Unduh PDF/CSV/JSON UU PDP | [ ] |
| Mobile — Android Chrome (PWA) | Terbaru | Check-in/out GPS real-time, unggah foto selfie, ajukan cuti, lihat slip gaji | [ ] |
| Mobile — iOS Safari (PWA) | iOS 17+ | Izin Geolocation, unggah foto selfie, navigasi drawer mobile, unduh PDF slip gaji | [ ] |

---

## 2. Skenario UAT per Peran (End-to-End)

### A. Super Admin (`SUPER_ADMIN`)
- [ ] **UAT-SA-01:** Login dengan email & password → wajib melewati 2FA TOTP.
- [ ] **UAT-SA-02:** Buka `/admin/roles` → verifikasi matriks izin 6 peran; uji pembuatan custom role dan pembatasan sistem role bawaan.
- [ ] **UAT-SA-03:** Buka `/admin/users` → ubah status akun, reset 2FA pengguna (verifikasi sesi pengguna target langsung dicabut & dicatat di audit log `severity=HIGH`).
- [ ] **UAT-SA-04:** Buka `/admin/system` → verifikasi status Database, Object Storage, Encryption Key, dan Cookie Secure seluruhnya sehat.
- [ ] **UAT-SA-05:** Pada karyawan berstatus `RESIGNED`, uji **Anonimisasi PII (UU PDP)** → verifikasi NIK/NPWP/rekening/dokumen/selfie terhapus, akun nonaktif, namun total pembukuan `payroll_records` periode terkunci tetap utuh.

### B. HR Admin (`HR`)
- [ ] **UAT-HR-01:** Kelola master Departemen, Jabatan, dan Lokasi Kantor (pasang pin peta Leaflet + radius geofence 100m).
- [ ] **UAT-HR-02:** Tambah karyawan baru manual & via **Import Excel** (uji mode `dry-run` dulu untuk deteksi error, lalu commit) → verifikasi email aktivasi terkirim.
- [ ] **UAT-HR-03:** Unggah dokumen privat karyawan (KTP/Kontrak PDF) → verifikasi Pre-signed URL unduhan berfungsi (berlaku 3 menit) dan file palsu (`.exe` diubah nama `.pdf`) ditolak.
- [ ] **UAT-HR-04:** Kelola Jadwal Kerja & Hari Libur Nasional → terapkan Cuti Bersama dan verifikasi saldo cuti tahunan karyawan terpotong dengan ledger tercatat.
- [ ] **UAT-HR-05:** Lakukan Approval Cuti tahap HR (setelah Manager approve) → verifikasi status absensi otomatis terisi `LEAVE`/`SICK` pada rentang tanggal cuti.
- [ ] **UAT-HR-06 (Segregation of Duties):** Pastikan HR **tidak dapat** membuka rincian gaji/payroll seluruh karyawan atau mengunduh CSV transfer bank (`403 Forbidden`), serta di Audit Log hanya melihat log domain HR/Karyawan/Absensi/Cuti.
- [ ] **UAT-HR-07:** Uji **Ekspor Data Pribadi (UU PDP)** pada detail karyawan → berkas JSON terunduh dan nominal slip gaji karyawan lain tetap terlindungi (tidak bocor ke HR).

### C. Manager (`MANAGER`)
- [ ] **UAT-MG-01:** Buka `/employees` ("Tim Saya") → pastikan **hanya** bawahan langsung/subtree yang muncul; mencoba mengakses UUID karyawan tim lain via URL mengembalikan `403`/`404`.
- [ ] **UAT-MG-02:** Buka `/approvals` → setujui/tolak pengajuan Koreksi Absensi, Lembur (SPL), dan Cuti (tahap Manager) untuk bawahan langsung; pastikan pengajuan sendiri tidak dapat disetujui sendiri.
- [ ] **UAT-MG-03:** Buat **Delegasi Approval** sementara ke rekan Manager lain saat cuti → verifikasi delegasi muncul di inbox penerima dan tercatat `is_delegated=true` di audit log.
- [ ] **UAT-MG-04:** Buka `/reports` ("Laporan Tim") → pastikan metrik demografi, absensi, dan cuti ter-filter khusus tim sendiri dan tab Laporan Payroll tidak tersedia.

### D. Finance (`FINANCE`)
- [ ] **UAT-FN-01:** Buka `/payroll/components` → kelola komponen gaji dan atur struktur gaji (Gaji Pokok, Tunjangan Tetap/Tidak Tetap) untuk karyawan.
- [ ] **UAT-FN-02:** Buat Periode Payroll baru → jalankan **Kalkulasi Batch** → periksa anomali (karyawan tanpa rekening/struktur gaji) → tambah **Adjustment/Rapel** bila ada → hitung ulang.
- [ ] **UAT-FN-03:** Klik **Verifikasi Payroll** → kirim notifikasi ke Director; pastikan Finance tidak dapat melakukan Approve tahap Director sendiri.
- [ ] **UAT-FN-04:** Setelah Director Approve, klik **Lock & Publish** → verifikasi seluruh PDF slip gaji diterbitkan dan periode menjadi immutable (tidak dapat dihitung ulang/diubah).
- [ ] **UAT-FN-05:** Unduh **CSV Transfer Bank** (BCA/Mandiri/BNI/BRI/Generic) & **Laporan Rekap Payroll / BPJS / PPh 21** → cek tidak ada rumus CSV berbahaya dan nominal sesuai 100%.
- [ ] **UAT-FN-06 (UU PDP Isolation):** Pastikan Finance tidak dapat melihat surat sakit/dokumen medis karyawan dan pada Audit Log hanya melihat log modul Payroll.

### E. Director (`DIRECTOR`)
- [ ] **UAT-DR-01:** Buka `/reports` → verifikasi dashboard eksekutif (Headcount, Tren Biaya Gaji, Komposisi Departemen, Rasio Kehadiran & Lembur).
- [ ] **UAT-DR-02:** Buka periode payroll berstatus `VERIFIED` → uji **Tolak/Kembalikan ke Revisi** dengan catatan, lalu setelah Finance revisi & verifikasi ulang, klik **Setujui (Approve)**.
- [ ] **UAT-DR-03:** Verifikasi seluruh log audit penting dapat ditinjau di `/admin/audit-logs`.

### F. Karyawan (`EMPLOYEE`)
- [ ] **UAT-EM-01:** Buka tautan aktivasi dari email → set password kuat (≥ 10 karakter) → setujui **Pemberitahuan Privasi UU PDP** → login berhasil.
- [ ] **UAT-EM-02:** Lakukan **Check-in** (di dalam geofence kantor + selfie) dan **Check-out** → verifikasi jarak meter, status `PRESENT`/`LATE`, dan durasi kerja akurat.
- [ ] **UAT-EM-03:** Ajukan **Koreksi Absensi**, **Lembur (SPL)**, dan **Cuti Tahunan / Cuti Sakit (dengan lampiran)** → pantau status approval hingga disetujui.
- [ ] **UAT-EM-04:** Buka `/payroll/payslips` → verifikasi slip gaji bulan terbit muncul, nominal ter-mask secara default (klik tombol tampilkan untuk melihat), dan unduh **PDF Slip Gaji**.
- [ ] **UAT-EM-05:** Buka `/profile` → klik **"Unduh Salinan Data Pribadi"** → verifikasi file JSON berisi profil lengkap, riwayat pekerjaan, saldo cuti, presensi, dan slip gaji milik sendiri.

---

## 3. Panduan Parallel Run Payroll (1 Siklus Penuh — Wajib Sebelum Cutover)

Jalankan 1 siklus payroll penuh pada **bulan berjalan** secara paralel antara sistem/Excel lama dan **Ranah** menggunakan data aktual seluruh karyawan:

1. **Sinkronisasi Input:** Pastikan data karyawan aktif, PTKP (`TK/0`..`K/3`, `HB/0..3`), metode pajak (`GROSS`, `NET`, `GROSS_UP`), gaji pokok, tunjangan tetap/tidak tetap, absensi, unpaid leave, dan lembur (PP 35/2021) identik di kedua sistem.
2. **Eksekusi & Perbandingan:** Ekspor **Rekap Payroll Excel** dari Ranah dan bandingkan baris-per-baris terhadap hasil Excel/sistem lama pada kolom berikut:

| Pos Rekonsiliasi | Rumus / Regulasi Acuan | Toleransi Selisih | Hasil Uji |
|---|---|---|---|
| Gaji Pokok & Tunjangan Tetap (termasuk Prorata Join/Resign) | Hari kerja aktif / total hari kerja periode | **Rp 0** | [ ] |
| Upah Lembur | PP No. 35/2021 (1/173 × Upah Tetap; batas 75% upah) | **Rp 0** | [ ] |
| BPJS Kesehatan (1% Karyawan / 4% Perusahaan) | Cap Rp 12.000.000 | **Rp 0** | [ ] |
| BPJS TK JHT (2% / 3,7%), JP (1% / 2%), JKK, JKM | Cap JP Rp 10.547.400 (2025/2026) | **Rp 0** | [ ] |
| PPh 21 (Jan–Nov TER / Des Pasal 17) | PP No. 58/2023 & PMK 168/2023 (`GROSS` / `NET` / `GROSS_UP`) | **Rp 0** | [ ] |
| Take Home Pay (THP) & Total CSV Transfer Bank | `Gross - Total Potongan` (termasuk Lebih Bayar Des bila ada) | **Rp 0** | [ ] |

3. **Sign-Off Parallel Run:**
   - [ ] Seluruh perbedaan (jika ada pada pembulatan sistem lama) telah dianalisis dan disetujui tertulis oleh **Finance Manager** dan **HR Manager**.
   - [ ] Berkas CSV Transfer Bank telah diuji unggah (mode validasi/preview) di portal Internet Banking bisnis (KlikBCA Bisnis / Kopra Mandiri / BNI Direct / Qlola BRI) tanpa error format.

---

## 4. Lembar Persetujuan Go-Live (Sign-Off)

| Peran | Nama | Tanggal | Tanda Tangan / Persetujuan |
|---|---|---|---|
| HR Manager | | | [ ] Disetujui |
| Finance Manager | | | [ ] Disetujui |
| IT / Security Lead | | | [ ] Disetujui |
| Director / Sponsor | | | [ ] Disetujui |
