# RBAC, Security & UU PDP Compliance Specification

**Versi:** 1.0  
**Prinsip Utama:** *Least Privilege*, *Defense in Depth*, *Granular Permission + Data Scope*, dan kepatuhan terhadap **UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (UU PDP)**.

---

## 1. Model Otorisasi: Granular RBAC + Access Scope

Sistem **tidak** mengecek nama role secara *hardcoded* (misal `if role == "HR"`). Seluruh endpoint dan query database mengevaluasi pasangan **`(permission_code, access_scope)`**.

### Definisi Access Scope
* `ALL` — Akses ke seluruh data perusahaan.
* `DIRECT_REPORTS` — Hanya data karyawan di bawah struktur tim atasan (`manager_id = current_employee_id`, mendukung penelusuran bawahan langsung maupun sub-tim via CTE rekursif jika dikonfigurasi).
* `SELF` — Hanya data milik pengguna yang sedang login (`employee_id = current_employee_id`).
* `LIMITED` — Hanya kolom tertentu yang dibutuhkan fungsinya (contoh: Finance dapat melihat nama, NIK, departemen, status PTKP, dan rekening, tetapi **tidak** dapat melihat dokumen KTP pribadi, alamat rumah, atau riwayat medis/cuti sakit).
* `NONE` — Tidak memiliki akses.

---

## 2. Matriks Permission Granular Awal

| Domain & Permission Code | Super Admin | HR | Manager | Employee | Finance | Director |
|---|:---:|:---:|:---:|:---:|:---:|:---:|
| **Employee** | | | | | | |
| `employee.read` | ALL | ALL | DIRECT_REPORTS | SELF | LIMITED | ALL (Read-Only) |
| `employee.create` | ALL | ALL | NONE | NONE | NONE | NONE |
| `employee.update` | ALL | ALL | NONE | SELF (Kontak) | NONE | NONE |
| `employee.status` | ALL | ALL | NONE | NONE | NONE | NONE |
| `employee.payroll_info.read` | ALL | ALL | NONE | SELF | ALL | ALL |
| `employee.payroll_info.update` | ALL | ALL | NONE | NONE | ALL | NONE |
| `employee.document.read` | ALL | ALL | NONE | SELF | NONE | NONE |
| `employee.document.manage` | ALL | ALL | NONE | NONE | NONE | NONE |
| `employee.import` / `export` | ALL | ALL | NONE | NONE | LIMITED | ALL |
| **Attendance & Overtime** | | | | | | |
| `attendance.checkin` | SELF | SELF | SELF | SELF | SELF | SELF |
| `attendance.read` | ALL | ALL | DIRECT_REPORTS | SELF | NONE | ALL |
| `attendance.recap` / `export` | ALL | ALL | DIRECT_REPORTS | NONE | ALL (Rekap) | ALL |
| `attendance.correction.create` | SELF | SELF | SELF | SELF | SELF | SELF |
| `attendance.correction.approve` | ALL | ALL (L2) | DIRECT_REPORTS (L1) | NONE | NONE | NONE |
| `overtime.create` | ALL | ALL | DIRECT_REPORTS/SELF | SELF | SELF | NONE |
| `overtime.approve` | ALL | ALL | DIRECT_REPORTS | NONE | NONE | NONE |
| **Leave** | | | | | | |
| `leave.config` | ALL | ALL | NONE | NONE | NONE | NONE |
| `leave.read` | ALL | ALL | DIRECT_REPORTS | SELF | NONE | ALL |
| `leave.create` | SELF | SELF | SELF | SELF | SELF | SELF |
| `leave.approve.manager` | ALL | NONE | DIRECT_REPORTS | NONE | NONE | Opsional |
| `leave.approve.hr` | ALL | ALL | NONE | NONE | NONE | NONE |
| `leave.calendar` | ALL | ALL | DIRECT_REPORTS | DEPARTMENT | NONE | ALL |
| **Payroll** | | | | | | |
| `payroll.config` | ALL | NONE | NONE | NONE | ALL | NONE |
| `payroll.read` | ALL | LIMITED (Struktur) | NONE | NONE | ALL | ALL |
| `payroll.manage` / `calculate` | ALL | NONE | NONE | NONE | ALL | NONE |
| `payroll.verify` | ALL | NONE | NONE | NONE | ALL | NONE |
| `payroll.approve` | ALL | NONE | NONE | NONE | NONE | ALL |
| `payroll.lock` | ALL | NONE | NONE | NONE | ALL | ALL |
| `payroll.export` | ALL | NONE | NONE | NONE | ALL | ALL |
| `payslip.read` | ALL | SELF | SELF | SELF | ALL | SELF |
| **Reports & System** | | | | | | |
| `report.hr` | ALL | ALL | DIRECT_REPORTS | NONE | NONE | ALL |
| `report.payroll` | ALL | NONE | NONE | NONE | ALL | ALL |
| `system.manage` | ALL | NONE | NONE | NONE | NONE | NONE |
| `audit.read` | ALL | LIMITED (HR) | NONE | NONE | LIMITED (Pay) | ALL |

*Catatan: Pemisahan tugas (*Segregation of Duties*) pada payroll — pengguna yang menjalankan `payroll.verify` (Finance) disarankan berbeda dengan pengguna yang menjalankan `payroll.approve` (Director/Authorized).*

---

## 3. Keamanan Autentikasi, Onboarding & 2FA

1. **Hashing Password:** Gunakan **Argon2id** (`memory=64MB`, `iterations=3`, `parallelism=2`, salt 16 byte acak per user). Kebijakan password minimal 10 karakter kombinasi huruf besar, kecil, dan angka/simbol.
2. **Alur Onboarding Akun Mandiri:**
   * Saat HR membuat karyawan baru, backend menghasilkan token acak 256-bit (`crypto/rand`), menyimpan hanya hash SHA-256-nya di `users.activation_token_hash` dengan masa berlaku 48 jam, dan mengirim tautan aktivasi ke email karyawan.
   * Tautan bersifat *one-time use* (langsung dihapus setelah password berhasil diset). Jika kedaluwarsa, HR dapat memicu kirim ulang aktivasi.
3. **2FA Wajib (TOTP — RFC 6238):**
   * Role dengan `requires_2fa = true` (**Super Admin, HR, Finance, Director**) wajib mendaftarkan aplikasi authenticator (Google Authenticator/Authy/1Password) saat login pertama sebelum mendapat akses endpoint dashboard.
   * Sistem menyediakan 8 **recovery codes** sekali pakai yang ditampilkan sekali saat setup dan disimpan dalam bentuk hash.
   * Reset 2FA jika perangkat hilang hanya dapat dilakukan oleh Super Admin setelah verifikasi identitas manual, dan tindakan ini wajib menghasilkan audit log berprioritas tinggi.
4. **Manajemen Token & Sesi:**
   * Access Token (JWT HS256/EdDSA): masa hidup singkat **15 menit**.
   * Refresh Token (opaque random string, disimpan hash-nya di DB): masa hidup **7 hari**, rotasi otomatis setiap refresh. Jika token lama terdeteksi dipakai ulang (*token reuse*), seluruh keluarga sesi (`family_id`) langsung dicabut.
   * Disimpan dalam `HttpOnly; Secure; SameSite=Lax` cookie melalui Next.js BFF.
5. **Proteksi Brute Force:** Kunci akun sementara 15 menit setelah 5 kali gagal login berturut-turut, disertai rate limiting berbasis IP dan email.

---

## 4. Klasifikasi & Enkripsi Data

| Klasifikasi | Contoh Data | Perlindungan saat Transit | Perlindungan saat Diam (*At Rest*) |
|---|---|---|---|
| **Sangat Rahasia (PII & Finansial)** | NIK KTP, NPWP, No. Rekening Bank, No. BPJS, TOTP Secret | TLS 1.3 | Enkripsi level aplikasi **AES-256-GCM** (per-field dengan nonce unik) + enkripsi disk DB |
| **Rahasia (Dokumen & Payroll)** | PDF Slip Gaji, Scan KTP/Kontrak, Foto Selfie, Nominal Gaji | TLS 1.3 | Private S3 Bucket (SSE-S3/KMS), akses hanya via Pre-signed URL 3–5 menit |
| **Internal** | Profil umum, departemen, absensi, jadwal kerja | TLS 1.3 | Enkripsi disk PostgreSQL & backup terenkripsi |

* **Manajemen Kunci Enkripsi:** Master encryption key disimpan di *Secret Manager* cloud (atau environment variable terisolasi), **tidak pernah** masuk ke Git repository. Sertakan `key_version` pada ciphertext agar rotasi kunci dapat dilakukan bertahap tanpa *downtime*.

---

## 5. Mitigasi Ancaman Aplikasi (OWASP Top 10)

* **SQL Injection:** 100% query memakai *parameterized queries* (`pgx`/`sqlc`), larangan keras concatenating string SQL.
* **Broken Access Control (IDOR):** Setiap handler yang menerima `:id` wajib memverifikasi `access_scope` terhadap relasi karyawan di *service/repository layer*.
* **XSS & CSRF:** Validasi & sanitasi input; header `Content-Security-Policy`, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`; proteksi CSRF token / `SameSite=Lax` + pengecekan header `Origin` untuk request mutasi.
* **Keamanan Upload File:** Validasi *magic bytes* (bukan hanya ekstensi file), batasi ukuran maksimal (misal 5 MB untuk dokumen, 2 MB untuk selfie), ubah nama file menjadi UUID acak sebelum disimpan ke S3.

---

## 6. Kepatuhan UU Pelindungan Data Pribadi (UU PDP)

1. **Dasar Pemrosesan & Transparansi:** Saat aktivasi akun pertama kali, karyawan menyetujui Pemberitahuan Privasi Data Karyawan (tercatat timestamp & versi persetujuan di `audit_logs`).
2. **Pembatasan Tujuan (*Purpose Limitation*):** Data lokasi GPS dan foto selfie hanya digunakan untuk validasi absensi dan tidak diekspos ke role yang tidak berwenang.
3. **Audit Akses Data Sensitif:** Tidak hanya perubahan data, tetapi aktivitas **membaca/mengunduh** data sensitif (unduh slip gaji, unduh dokumen KTP, export data karyawan, export data bank payroll) juga dicatat di `audit_logs`.
4. **Kebijakan Retensi Data:**
   * Data payroll & pajak mantan karyawan dipertahankan minimal **10 tahun** (menyelaraskan kewajiban daluwarsa pajak & pembukuan perusahaan di Indonesia).
   * Foto selfie absensi rutin dibersihkan (*lifecycle rule* S3) setelah **12 bulan** (atau sesuai kebijakan internal) karena tidak lagi dibutuhkan pasca-audit tahunan.
5. **Hak Subjek Data (Akses, Perbaikan, Penghapusan/Anonimisasi):**
   * Karyawan dapat meminta salinan data pribadinya (ekspor terstruktur oleh HR/Admin).
   * Jika masa retensi hukum untuk mantan karyawan telah habis, sistem menyediakan utilitas **anonimisasi PII** (menghapus nama lengkap, alamat, telepon, KTP terenkripsi, dan dokumen dari S3) sambil mempertahankan agregasi angka historis payroll/headcount agar laporan keuangan tidak rusak.
6. **Penanganan Insiden Kebocoran Data:** Prosedur *incident response* internal menyiapkan notifikasi tertulis dalam batas waktu **3x24 jam** sesuai ketentuan UU PDP jika terjadi kegagalan pelindungan data pribadi.