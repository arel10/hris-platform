# Software Requirements Specification (SRS) — Aplikasi HR Management (HRIS)

**Versi:** 1.0  
**Referensi Operasional:** PT Swasta Indonesia, Jadwal Senin–Jumat 08.00–17.00, Cut-off Tgl 20, Gajian Tgl 25.

---

## 1. Gambaran Umum Sistem

Sistem HRIS berbasis web responsif/PWA ini terdiri dari 6 domain fungsional utama:
1. Authentication, User Lifecycle & System Configuration
2. Employee Management
3. Attendance & Overtime Management
4. Leave Management
5. Payroll Management
6. Reporting, Dashboard & Audit Trail

### Siklus Hidup Karyawan (*Employee Lifecycle*)
1. **Onboarding:** HR memasukkan data karyawan → sistem otomatis membuat akun login (`PENDING_ACTIVATION`) dan mengirim email aktivasi mandiri.
2. **Active Employment:** Karyawan mengaktifkan akun, mengatur profil terbatas/2FA, melakukan absensi, lembur, cuti, dan menerima slip gaji.
3. **Employee Administration:** Mutasi departemen, promosi jabatan, perpanjangan PKWT, atau penyesuaian gaji dicatat sebagai riwayat baru (tidak menimpa histori).
4. **Offboarding:** Karyawan resign, habis kontrak, PHK, atau pensiun diubah statusnya menjadi `INACTIVE` / `TERMINATED`. Akses login langsung dicabut, sementara data historis dipertahankan sesuai kebijakan retensi.

---

## 2. Kebutuhan Fungsional (Functional Requirements)

### 2.0 Modul Autentikasi & Pengaturan Sistem (SYS)

| ID | Requirement | Deskripsi | Prioritas |
|---|---|---|---|
| SYS-001 | Login & Session | Autentikasi email & password dengan `HttpOnly` cookie session dan rotasi refresh token | P1 |
| SYS-002 | Mandatory 2FA | Kewajiban aktivasi 2FA (TOTP) bagi Super Admin, HR, Finance, dan Director; opsional bagi Manager & Employee | P1 |
| SYS-003 | Auto Account Provisioning | Pembuatan akun otomatis saat HR mendaftarkan karyawan baru beserta pengiriman tautan aktivasi akun | P1 |
| SYS-004 | Self-Service Account | Karyawan dapat mengatur password, mengaktifkan 2FA, dan memperbarui data kontak non-kritikal sendiri | P1 |
| SYS-005 | RBAC & Scope Management | Super Admin dapat mengelola role, permission granular, dan *access scope* | P1 |
| SYS-006 | Office & Geofence Config | Konfigurasi daftar lokasi kantor (multi-lokasi), koordinat GPS, dan radius geofence | P1 |
| SYS-007 | Holiday Calendar | Pengelolaan hari libur nasional, cuti bersama (flag potong cuti tahunan), dan libur perusahaan | P1 |
| SYS-008 | Audit Log Viewer | Pencatatan dan penelusuran aktivitas sensitif (*read-only*, tidak dapat diubah/dihapus pengguna) | P1 |

---

### 2.1 Modul Employee Management (EMP)

| ID | Requirement | Deskripsi | Prioritas |
|---|---|---|---|
| EMP-001 | Create Employee | Menambahkan data karyawan baru (profil, pekerjaan, rekening/pajak) sekaligus memicu pembuatan akun | P1 |
| EMP-002 | View Employee | Melihat detail karyawan sesuai izin role dan batasan *data scope* (misal Manager hanya melihat timnya) | P1 |
| EMP-003 | Update Employee | Mengubah informasi karyawan; perubahan sensitif (gaji/jabatan/rekening) tercatat di riwayat & audit log | P1 |
| EMP-004 | Employee Status | Mengelola status kepegawaian (`ACTIVE`, `PROBATION`, `ON_LEAVE`, `RESIGNED`, `TERMINATED`, `RETIRED`) tanpa hard delete | P1 |
| EMP-005 | Employee Search | Pencarian dan filter berdasarkan NIK, nama, departemen, jabatan, lokasi, tipe kontrak (Tetap/PKWT), dan status | P1 |
| EMP-006 | Organization | Mengelola master departemen, jabatan, level, dan relasi atasan langsung (`manager_id`) | P1 |
| EMP-007 | Employment History | Menyimpan riwayat kronologis mutasi, promosi, perubahan status PKWT ke Tetap, dan perpanjangan kontrak | P1 |
| EMP-008 | Employee Documents | Unggah, pratinjau, dan unduh dokumen privat (KTP, NPWP, ijazah, kontrak kerja) dengan tanggal kedaluwarsa opsional | P1 |
| EMP-009 | Employee Import | Import massal dari template Excel dengan validasi baris per baris dan laporan error sebelum commit | P1 |
| EMP-010 | Employee Export | Export daftar karyawan ke Excel/PDF sesuai filter aktif dan hak akses field pengguna | P1 |

**Pemisahan Domain Data Karyawan:**
* **Profil Umum (`employees`):** NIK internal, nama lengkap, email kantor/pribadi, nomor telepon, alamat, tanggal lahir, jenis kelamin, status pernikahan, kontak darurat.
* **Pekerjaan (`employee_employments`):** Departemen, jabatan, lokasi kerja utama, atasan langsung, tanggal bergabung, tipe kepegawaian (Tetap/PKWT), tanggal mulai & berakhir kontrak, status aktif.
* **Penggajian & Pajak (`employee_bank_accounts`, `employee_tax_profiles`):** Nama bank, nomor rekening (terenkripsi), nama pemilik rekening, NPWP (terenkripsi), status PTKP, nomor BPJS Kesehatan & TK, metode PPh 21 (`GROSS`, `GROSS_UP`, `NET`).

---

### 2.2 Modul Attendance & Overtime Management (ATT)

| ID | Requirement | Deskripsi | Prioritas |
|---|---|---|---|
| ATT-001 | Check In | Mencatat waktu masuk (server time WIB/UTC), lokasi GPS, mode kerja (`OFFICE`, `FIELD`, `WFH`), dan foto selfie opsional | P1 |
| ATT-002 | Check Out | Mencatat waktu pulang, lokasi GPS, dan menghitung total durasi jam kerja efektif | P1 |
| ATT-003 | Attendance History | Karyawan melihat riwayat pribadinya; Manager melihat timnya; HR/Admin melihat seluruh karyawan | P1 |
| ATT-004 | Attendance Status | Penentuan status otomatis: `PRESENT`, `LATE`, `HALF_DAY`, `ABSENT`, `LEAVE`, `SICK`, `PERMIT`, `HOLIDAY` | P1 |
| ATT-005 | Attendance Correction | Pengajuan koreksi oleh karyawan untuk kasus lupa check-in/out atau kendala perangkat disertai alasan & bukti | P1 |
| ATT-006 | Attendance Approval | Persetujuan koreksi absensi dan peninjauan flag anomali GPS/geofence | P1 |
| ATT-007 | Attendance Recap | Rekap kehadiran per periode (cut-off tgl 21 bulan lalu s.d. tgl 20 bulan berjalan) sebagai input payroll | P1 |
| ATT-008 | Location Tracking | Validasi jarak koordinat terhadap geofence kantor; pencatatan koordinat, akurasi GPS, IP, dan perangkat | P1 |
| ATT-009 | Work Schedule | Pengelolaan jadwal kerja (default Senin–Jumat 08.00–17.00, istirahat 12.00–13.00, toleransi telat) | P1 |
| ATT-010 | Attendance Export | Export laporan dan rekap absensi ke format Excel/PDF | P1 |
| ATT-011 | Overtime Request (SPL) | Pengajuan dan persetujuan lembur sesuai aturan resmi PP 35/2021 serta validasi terhadap jam check-out | P1 |

#### Business Rules Absensi & Lembur
1. **Jadwal & Toleransi:** Jam kerja standar Senin–Jumat 08.00–17.00 (8 jam kerja + 1 jam istirahat). Toleransi keterlambatan dapat dikonfigurasi (default: 15 menit). Check-in setelah `08.00 + toleransi` berstatus `LATE` dan menghitung `late_minutes`.
2. **Validasi Lokasi & Anti-Anomali:**
   * Mode `OFFICE`: Koordinat harus berada dalam radius geofence lokasi kantor yang ditugaskan. Jika di luar radius, sistem tetap mencatat atau memblokir (sesuai konfigurasi; default: izinkan dengan flag `is_outside_geofence = true` dan `requires_review = true` agar tidak menghambat operasional darurat, lalu muncul di daftar anomali HR).
   * Mode `FIELD` / `WFH`: GPS tetap wajib direkam; tidak diblokir geofence kantor, tetapi wajib melampirkan catatan/selfie (jika diaktifkan).
3. **Lupa Check-In / Check-Out:** Cron job malam (pukul 23.55) menandai record tanpa check-out sebagai `INCOMPLETE` dan mengirim notifikasi ke karyawan agar mengajukan `ATT-005` maksimal sebelum cut-off tanggal 20.
4. **Hari Libur:** Sistem memeriksa tabel `holidays`. Absensi di hari libur nasional/Sabtu-Minggu hanya dihitung sebagai lembur jika memiliki `overtime_request` yang disetujui.
5. **Aturan Resmi Lembur (PP No. 35 Tahun 2021):**
   * Wajib ada persetujuan Manager (SPL). Durasi lembur yang dibayar adalah nilai minimum antara jam yang disetujui pada SPL dan durasi aktual check-in/out.
   * Peringatan batas maksimal: 4 jam/hari dan 18 jam/minggu.
   * **Upah Sejam:**
     $$\text{Upah Sejam} = \frac{1}{173} \times \text{Upah Sebulan}$$
     *(Upah Sebulan = Gaji Pokok + Tunjangan Tetap; konfigurasi sistem menjaga agar dasar hitung minimal 75% dari total upah bila terdapat tunjangan tidak tetap).*
   * **Pengali Hari Kerja Biasa (Senin–Jumat):** Jam ke-1 $= 1.5 \times \text{Upah Sejam}$; Jam ke-2 dan seterusnya $= 2 \times \text{Upah Sejam}$.
   * **Pengali Hari Istirahat Mingguan / Libur Resmi (5 Hari Kerja):** Jam ke-1 s.d. ke-8 $= 2 \times \text{Upah Sejam}$; Jam ke-9 $= 3 \times \text{Upah Sejam}$; Jam ke-10 s.d. ke-12 $= 4 \times \text{Upah Sejam}$.

---

### 2.3 Modul Leave Management (LEV)

| ID | Requirement | Deskripsi | Prioritas |
|---|---|---|---|
| LEV-001 | Leave Request | Pengajuan cuti/izin dengan pilihan tanggal, durasi (hari penuh/setengah hari opsional), alasan, dan lampiran (misal surat dokter) | P1 |
| LEV-002 | Leave Type | Konfigurasi jenis cuti PT swasta, kuota default, apakah memotong saldo tahunan, dan kewajiban lampiran | P1 |
| LEV-003 | Leave Balance | Perhitungan dan pemantauan saldo cuti per karyawan per tahun beserta buku besar mutasi (*balance ledger*) | P1 |
| LEV-004 | Leave Approval | Persetujuan berjenjang (Manager → HR) dengan dukungan delegasi dan eskalasi otomatis | P1 |
| LEV-005 | Leave Rejection & Cancel | Penolakan oleh approver serta pembatalan/revisi oleh pemohon tanpa menghapus histori transaksi | P1 |
| LEV-006 | Leave History | Riwayat seluruh pengajuan beserta status dan catatan tiap tahap approval | P1 |
| LEV-007 | Leave Calendar | Tampilan kalender cuti tim/perusahaan untuk mencegah bentrok jadwal operasional | P1 |
| LEV-008 | Leave Report | Laporan rekap penggunaan cuti dan sisa saldo cuti per departemen/karyawan | P1 |

#### Business Rules Cuti (Standar PT Swasta Indonesia)
1. **Cuti Tahunan:**
   * Kuota: **12 hari kerja per tahun**.
   * Kelayakan: Mengikuti UU Ketenagakerjaan (aktif penuh setelah 12 bulan masa kerja terus-menerus), namun sistem menyediakan konfigurasi perusahaan untuk mengaktifkan *prorata* bulanan (1 hari/bulan setelah lulus masa percobaan 3 bulan) bila kebijakan internal mengizinkan.
   * **Hangus (*No Carry-Over*):** Sisa saldo per 31 Desember otomatis hangus pada 1 Januari tahun berikutnya melalui *scheduled job* dengan catatan mutasi `EXPIRED`.
   * **Cuti Bersama:** Hari libur pada tabel `holidays` yang bertanda `deducts_annual_leave = true` otomatis mengurangi saldo cuti tahunan karyawan yang berhak (dapat dikecualikan per karyawan oleh HR jika tetap masuk bekerja).
2. **Jenis Cuti & Izin Khusus (Sesuai UU Ketenagakerjaan):**
   * **Cuti Sakit:** Tidak memotong cuti tahunan; wajib melampirkan surat keterangan dokter jika lebih dari 1 hari (dapat dikonfigurasi).
   * **Cuti Melahirkan:** 3 bulan kalender (dapat dikonfigurasi di `leave_types` untuk menyesuaikan pembaruan kebijakan).
   * **Cuti Khusus Berbayar (Pasal 93 UU 13/2003):** Menikah (3 hari), menikahkan/khitan/baptis anak (2 hari), istri melahirkan/keguguran (2 hari), pasangan/orang tua/mertua/anak meninggal (2 hari), anggota serumah meninggal (1 hari).
   * **Izin Tidak Dibayar (*Unpaid Leave*):** Tidak memotong cuti tahunan, tetapi menjadi input pemotong prorata gaji di modul Payroll.
3. **Perhitungan Hari Kerja:** Pengajuan cuti otomatis melewati hari Sabtu, Minggu, dan hari libur nasional (`holidays`).
4. **Pembatalan & Revisi:**
   * Pengajuan berstatus `PENDING` dapat dibatalkan langsung oleh karyawan.
   * Pengajuan yang sudah `APPROVED` (sebelum tanggal cuti lewat dan sebelum periode absensi ditutup) memerlukan persetujuan pembatalan agar saldo cuti dikembalikan via transaksi kompensasi (`REFUND`) — record lama tetap tersimpan utuh.
   * Revisi membuat versi/pengajuan baru yang mereferensikan `parent_request_id` atau membatalkan yang lama dan mengajukan ulang.

#### Workflow Approval, Delegasi & Eskalasi
* **Alur Standar:**
  * **Cuti:** Employee → Manager (`LEVEL_1`) → HR (`LEVEL_2`, validasi & finalisasi) → Sistem potong saldo & isi kalender absensi.
  * **Koreksi Absensi:** Employee → Manager (`LEVEL_1`). Jika memiliki flag anomali geofence/telat lapor, otomatis memerlukan validasi HR (`LEVEL_2`).
  * **Lembur (SPL):** Employee/Manager → Manager (`LEVEL_1`) → terverifikasi otomatis oleh HR pada saat rekap cut-off.
* **Mekanisme Delegasi & Eskalasi:**
  1. Saat permintaan masuk ke Manager, sistem mengecek apakah Manager sedang cuti/nonaktif atau memiliki `approval_delegations` aktif.
  2. Jika ada delegasi aktif, tugas approval diarahkan ke `delegatee_id` dengan label "Atas Nama (Delegasi)".
  3. Jika Manager berhalangan tanpa delegasi, atau tidak merespons melewati batas SLA (default: 2 hari kerja / 48 jam kerja), sistem mengirim pengingat lalu mengeskalasi tugas ke HR agar proses operasional tidak macet.

---

### 2.4 Modul Payroll Management (PAY)

| ID | Requirement | Deskripsi | Prioritas |
|---|---|---|---|
| PAY-001 | Salary Structure | Pengaturan master komponen pendapatan & potongan beserta tipe kalkulasinya | P1 |
| PAY-002 | Payroll Period | Manajemen periode bulanan (default cut-off absensi tgl 20, tanggal bayar tgl 25) | P1 |
| PAY-003 | Salary Calculation | Kalkulasi batch gaji seluruh karyawan aktif + karyawan keluar dalam periode tersebut | P1 |
| PAY-004 | Allowance | Pengelolaan tunjangan tetap dan tidak tetap per karyawan | P1 |
| PAY-005 | Deduction | Pengelolaan potongan fleksibel (BPJS, PPh 21, potongan *unpaid leave*, keterlambatan opsional) | P1 |
| PAY-006 | Overtime | Penarikan otomatis total jam & nilai lembur terverifikasi sesuai rumus PP 35/2021 | P1 |
| PAY-007 | Payslip | Generate PDF slip gaji per karyawan yang terlindungi dan dapat diunduh mandiri | P1 |
| PAY-008 | Payroll Approval | Alur verifikasi Finance dan persetujuan berwenang (Director/Authorized) sebelum penguncian | P1 |
| PAY-009 | Payroll History | Penyimpanan *snapshot* permanen seluruh periode payroll (*immutable*) | P1 |
| PAY-010 | Payroll Report | Laporan rekap gaji, export CSV/Excel format transfer bank, dan rekap potongan BPJS/PPh 21 | P1 |

#### Business Rules Payroll (Fase 1 Fleksibel & Siap Dikembangkan)
1. **Tipe Kalkulasi Komponen (Fase 1):**
   * `FIXED`: Nominal tetap per bulan (misal Gaji Pokok, Tunjangan Jabatan).
   * `PERCENTAGE_BASE`: Persentase dari Gaji Pokok (misal potongan BPJS/PPh 21 sederhana).
   * `PERCENTAGE_GROSS`: Persentase dari Total Pendapatan Bruto.
   * `ATTENDANCE_BASED`: Nominal harian dikali jumlah hari hadir (misal Tunjangan Makan/Transportasi harian).
   * `OVERTIME_PP35`: Otomatis ditarik dari kalkulasi lembur terverifikasi.
   * `PRORATA`: Penyesuaian otomatis untuk karyawan baru bergabung atau resign di tengah periode ($\frac{\text{Hari Kerja Aktif}}{\text{Total Hari Kerja Periode}} \times \text{Nominal}$).
2. **Metode PPh 21 per Karyawan:** Setiap karyawan memiliki atribut `tax_method` (`GROSS`, `GROSS_UP`, `NET`).
   * `GROSS`: PPh 21 memotong Take Home Pay karyawan.
   * `GROSS_UP`: Sistem otomatis menambahkan komponen *Tunjangan Pajak* sebesar nilai PPh 21 sehingga Take Home Pay utuh.
   * `NET`: PPh 21 ditanggung perusahaan (dicatat sebagai beban perusahaan pada laporan, tidak memotong Take Home Pay).
3. **Prinsip Immutability & Koreksi:**
   * Status siklus periode: `DRAFT` → `CALCULATED` → `VERIFIED` (Finance) → `APPROVED` (Director/Authorized) → `LOCKED` (Paid & Payslip Published).
   * Begitu berstatus `LOCKED`, seluruh baris di `payroll_records` dan `payroll_record_items` **dilarang diubah atau dihapus** (ditegakkan di aplikasi dan trigger/rule database).
   * Jika ditemukan kesalahan setelah `LOCKED`, Finance membuat entri baru pada `payroll_adjustments` (rapel/koreksi) yang akan dibayarkan dan dicatat sebagai baris terpisah pada periode berikutnya (atau periode koreksi khusus).

---

## 3. Kebutuhan Non-Fungsional (Non-Functional Requirements)

| ID | Kategori | Spesifikasi Target Awal | Cara Pengukuran / Implementasi |
|---|---|---|---|
| NFR-001 | Performance | Waktu respons API P95 di bawah 500 ms untuk endpoint CRUD normal | Load test (k6) mensimulasikan 500 user; indeks DB optimal |
| NFR-002 | Scalability | Mendukung 500 karyawan aktif dan proyeksi pertumbuhan 3x | Stateless backend Go, koneksi pool PostgreSQL, background job |
| NFR-003 | Availability | Ketersediaan awal minimal 99,5% per bulan | Healthcheck container, restart policy, monitoring uptime |
| NFR-004 | Security | Auth kuat (Argon2id + 2FA), RBAC+Scope server-side, enkripsi AES-256-GCM | Audit keamanan OWASP Top 10 & automated authorization test |
| NFR-005 | Privacy | Kepatuhan UU PDP (enkripsi PII, pembatasan akses, retensi & hak subjek data) | Pemisahan tabel PII, audit akses data sensitif, fitur ekspor/anonimisasi |
| NFR-006 | Backup & Recovery | Backup harian otomatis terenkripsi (RPO 24 jam, RTO 4 jam) | Automated `pg_dump` / WAL archive ke object storage + uji restore kuartalan |
| NFR-007 | Usability | Responsif di desktop & mobile browser (PWA), maksimal 3 klik untuk check-in | Uji kegunaan (*UAT*) di perangkat Android/iOS modern |
| NFR-008 | Compatibility | Mendukung 2 versi terakhir Chrome, Safari, Edge, dan Firefox | Cross-browser testing sebelum rilis |
| NFR-009 | Auditability | 100% perubahan data sensitif dan akses slip gaji/payroll tercatat | Append-only `audit_logs` dengan *before/after snapshot* (ter-masking) |
| NFR-010 | Maintainability | Struktur Modular Monolith bersih dengan cakupan unit test bisnis kritikal minimal 80% | Linter (golangci-lint, ESLint), OpenAPI spec, CI test pipeline |

*Catatan: Angka performa dan ketersediaan di atas merupakan target rancangan awal yang wajib divalidasi kembali melalui load testing sebelum Go-Live.*