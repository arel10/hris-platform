# UI/UX Design System & Interface Specification (`DESIGN.md`)

**Versi:** 1.0  
**Target Platform:** Web Responsif (Desktop-First untuk HR/Finance/Admin, Mobile-First PWA untuk Employee/Manager)  
**Rekomendasi UI Stack:** Next.js (App Router) + Tailwind CSS + shadcn/ui (Radix UI) + Lucide Icons + TanStack Table  
**Bahasa & Lokal:** Bahasa Indonesia (dengan istilah universal HR/IT yang lazim) | Format: `Rp 5.000.000`, `25 Des 2026`, `08:00 WIB`

---

## 1. Filosofi & Prinsip Desain

1. **Clarity Over Decoration:** Aplikasi HRIS adalah alat kerja harian sekaligus sistem pencatatan finansial. Prioritaskan keterbacaan angka, hirarki status, dan kecepatan penyelesaian tugas dibandingkan animasi atau dekorasi visual berlebih.
2. **Adaptive Dual-Context UX:**
   * **Operasional Desktop (HR, Finance, Admin, Director):** Fokus pada tabel data padat (*compact*), filter cepat, aksi batch, dan layar verifikasi berdampingan.
   * **Aksi Cepat Mobile PWA (Employee, Manager):** Fokus pada alur maksimal 3 ketukan (*3-tap rule*) untuk Check-In/Out, pengajuan cuti, dan persetujuan tim dengan area sentuh minimal `44x44px`.
3. **Privacy-by-Design di Antarmuka:** Data PII dan finansial (NIK KTP, NPWP, nomor rekening, nominal gaji) ditampilkan tersamar (*masked*) secara default di layar daftar/umum dan hanya dibuka secara eksplisit (*click-to-reveal*) sesuai permission.
4. **Zero-Ambiguity Financial States:** Status kritikal seperti payroll terkunci (`LOCKED`), anomali absensi (`requires_review`), atau delegasi approval harus memiliki penanda visual yang tegas dan tidak mudah tertukar.
5. **Light Mode First (Token-Ready):** Fase 1 difokuskan 100% pada **Light Mode** agar kecepatan pengembangan tim 1–3 orang optimal, namun seluruh warna didefinisikan menggunakan CSS Variables sehingga Dark Mode dapat diaktifkan di fase lanjutan tanpa membongkar komponen.

---

## 2. Design Tokens

### 2.1 Palet Warna (Clean Corporate Modern)

Menggunakan **Corporate Blue** sebagai warna utama yang memberi kesan tepercaya dan profesional, dipadukan dengan **Slate Neutral** untuk permukaan bersih dan kontras tinggi.

| Token CSS | Hex | Penggunaan |
|---|---|---|
| `--bg-canvas` | `#F8FAFC` | Latar belakang utama halaman (*Slate 50*) |
| `--bg-surface` | `#FFFFFF` | Kartu (*card*), modal, sidebar, tabel |
| `--bg-subtle` | `#F1F5F9` | Header tabel, latar badge netral, hover baris (*Slate 100*) |
| `--border-default` | `#E2E8F0` | Garis pemisah tipis kartu, input, tabel (*Slate 200*) |
| `--border-strong` | `#CBD5E1` | Border input saat fokus/hover (*Slate 300*) |
| `--text-primary` | `#0F172A` | Judul, nilai utama, isi tabel (*Slate 900*) |
| `--text-secondary` | `#475569` | Label form, subjudul, metadata (*Slate 600*) |
| `--text-muted` | `#94A3B8` | Placeholder, teks nonaktif (*Slate 400*) |
| `--brand-primary` | `#1D4ED8` | Tombol aksi utama (*Primary CTA*), tab aktif (*Blue 700*) |
| `--brand-primary-hover` | `#1E40AF` | Hover tombol utama (*Blue 800*) |
| `--brand-soft` | `#EFF6FF` | Highlight menu aktif, banner informasi (*Blue 50*) |

#### Warna Semantik (Status Operasional)

| Kategori | Teks (`fg`) | Latar (`bg`) | Border | Pemakaian |
|---|---|---|---|---|
| **Success** | `#15803D` | `#F0FDF4` | `#BBF7D0` | `ACTIVE`, `PRESENT`, `APPROVED`, `LOCKED` (Payroll Sukses) |
| **Warning** | `#B45309` | `#FFFBEB` | `#FDE68A` | `LATE`, `PENDING_MANAGER`, `PENDING_HR`, `INCOMPLETE`, `PROBATION` |
| **Danger** | `#B91C1C` | `#FEF2F2` | `#FECACA` | `REJECTED`, `ABSENT`, `TERMINATED`, anomali geofence, aksi hapus |
| **Info** | `#1D4ED8` | `#EFF6FF` | `#BFDBFE` | `WFH`, `FIELD`, `VERIFIED`, `CALCULATED`, delegasi aktif |
| **Neutral** | `#475569` | `#F1F5F9` | `#E2E8F0` | `DRAFT`, `CANCELLED`, `RESIGNED`, `HOLIDAY`, `INACTIVE` |

### 2.2 Tipografi

* **Primary Sans:** `Inter` (via `next/font/google`), fallback `system-ui, sans-serif`.
* **Monospace / Kode:** `JetBrains Mono` untuk NIK internal, kode periode payroll (`2026-12`), kode OTP/2FA, dan *checksum*.
* **Aturan Wajib Angka (`tabular-nums`):** Seluruh kolom nominal uang (`Rp`), jam absensi (`08:04`), durasi kerja, persentase, dan sisa cuti **wajib** memakai class Tailwind `tabular-nums` agar digit sejajar lurus vertikal saat dibandingkan di tabel.

| Level | Ukuran / Line Height | Weight | Class Tailwind | Penggunaan |
|---|---|---|---|---|
| **Page Title** | `24px / 32px` | `600` | `text-2xl font-semibold tracking-tight` | Judul halaman utama |
| **Section Title** | `18px / 28px` | `600` | `text-lg font-semibold` | Judul blok kartu / submodul |
| **Card Title** | `15px / 22px` | `600` | `text-[15px] font-semibold` | Header widget KPI & modal |
| **Body Default** | `14px / 20px` | `400` | `text-sm` | Konten umum, sel tabel, form |
| **Body Compact** | `13px / 18px` | `400` | `text-[13px]` | Tabel HR/Payroll mode *compact* |
| **Label / Caption** | `12px / 16px` | `500` | `text-xs font-medium` | Label form, header kolom tabel, badge |
| **KPI Metric** | `28px / 34px` | `700` | `text-[28px] font-bold tabular-nums` | Angka ringkasan dashboard |

### 2.3 Spacing, Radius, Elevasi & Breakpoints

* **Grid Dasar:** Kelipatan `4px` (`4, 8, 12, 16, 20, 24, 32`).
* **Border Radius:**
  * Input, Button, Dropdown, Badge kecil: `6px` (`rounded-md`).
  * Card, Tabel Container, Modal/Dialog: `10px` (`rounded-xl` atau `rounded-lg`).
  * Status Pill & Avatar: `9999px` (`rounded-full`).
* **Elevasi (Shadow Minimalis):**
  * Kartu normal: `border border-slate-200 shadow-xs` (hindari shadow tebal).
  * Dropdown & Popover: `shadow-md border border-slate-200`.
  * Modal & Drawer: `shadow-xl` dengan backdrop `bg-slate-900/40 backdrop-blur-[1px]`.
* **Breakpoints Responsif:**
  * `Mobile (PWA)`: `< 768px` (Bottom Nav, 1 kolom, tabel berubah menjadi *Card List*).
  * `Tablet`: `768px – 1023px` (Drawer Sidebar, 2 kolom).
  * `Desktop`: `>= 1024px` (Fixed/Collapsible Left Sidebar `240px` / `68px` collapsed, lebar konten maks `1440px`).

### 2.4 Starter CSS Variables (`globals.css`)

```css
:root {
  --bg-canvas: #F8FAFC;
  --bg-surface: #FFFFFF;
  --bg-subtle: #F1F5F9;
  --border-default: #E2E8F0;
  --text-primary: #0F172A;
  --text-secondary: #475569;
  --brand-primary: #1D4ED8;
  --brand-primary-hover: #1E40AF;
  --brand-soft: #EFF6FF;
  --radius-control: 0.375rem;
  --radius-card: 0.625rem;
}
```

---

## 3. Tata Letak Navigasi & Arsitektur Informasi

### 3.1 Desktop Application Shell (`>= 1024px`)

```text
+--------------------+--------------------------------------------------------------------+
| [Logo] HRIS        |  Breadcrumb: Payroll > Periode Des 2026   [Bell (3)] [Avatar Role] |
|--------------------|--------------------------------------------------------------------|
|  Beranda           |                                                                    |
|  Karyawan          |  +--------------------------------------------------------------+  |
|  Absensi & Lembur  |  |  Page Header: Title + Subtitle             [Secondary] [CTA]  |  |
|  Cuti & Izin       |  +--------------------------------------------------------------+  |
|  Approval (3)      |                                                                    |
|  Payroll           |  +--------------------------------------------------------------+  |
|  Laporan           |  |  Filter Bar: [Search...] [Dept v] [Status v]   [Density]     |  |
|--------------------|  |--------------------------------------------------------------|  |
|  Pengaturan        |  |  Main Content Area (KPI Cards / Data Table / Detail Tabs)    |  |
|  Audit Log         |  |                                                              |  |
|                    |  +--------------------------------------------------------------+  |
| [< Ciutkan Menu]   |                                                                    |
+--------------------+--------------------------------------------------------------------+
```

### 3.2 Mobile PWA Application Shell (`< 768px`)

```text
+----------------------------------+
|  Halo, Budi          [Bell] [PP] |  <- Sticky Top Bar (56px)
|----------------------------------|
|                                  |
|  +----------------------------+  |
|  |  Sabtu, 5 Des 2026         |  |
|  |  08:00 - 17:00 WIB         |  |
|  |  [  CHECK-IN SEKARANG  ]   |  |  <- Area sentuh besar (min height 48px)
|  +----------------------------+  |
|                                  |
|  +------------+  +------------+  |
|  | Sisa Cuti  |  | Slip Gaji  |  |
|  |  7 Hari    |  | Nov 2026   |  |
|  +------------+  +------------+  |
|                                  |
|==================================|  <- Sticky Bottom Nav (64px + safe-area)
| [Home] [Absen] [Cuti] [Inbox][Me]|
+----------------------------------+
```

### 3.3 Visibilitas Menu Berdasarkan Role (Mengikuti `RBAC-SECURITY.md`)

Menu dirender dinamis berdasarkan daftar `permissions` dari `/auth/me`, bukan *hardcode* nama role.

| Menu | Super Admin | HR | Manager | Employee | Finance | Director |
|---|---|---|---|---|---|---|
| **Beranda (Dashboard)** | ✓ | ✓ | ✓ (Tim) | ✓ (Pribadi) | ✓ (Payroll) | ✓ (Strategis) |
| **Karyawan** | ✓ | ✓ | ✓ (Tim Saya) | Profil Saya | Terbatas | ✓ (Lihat) |
| **Absensi & Lembur** | ✓ | ✓ | ✓ (Tim + Pribadi) | ✓ (Pribadi) | Rekap Saja | ✓ (Lihat) |
| **Cuti & Izin** | ✓ | ✓ | ✓ (Tim + Pribadi) | ✓ (Pribadi) | ✓ (Pribadi) | ✓ (Lihat) |
| **Approval Inbox** | ✓ | ✓ | ✓ (Tim) | — | — | Opsional |
| **Payroll** | ✓ | Terbatas | — | Slip Saya | ✓ (Penuh) | ✓ (Approve/Lihat) |
| **Laporan** | ✓ | ✓ (HR) | ✓ (Tim) | — | ✓ (Payroll) | ✓ (Semua) |
| **Pengaturan & Audit** | ✓ | Master Org/Cuti | — | Akun & 2FA | Komponen Gaji | Audit (Lihat) |

---

## 4. Standar Komponen Inti

### 4.1 Tabel Data (TanStack Table) & Kepadatan (*Dual-Density*)
* **Mode Default:**
  * Halaman operasional padat (**Daftar Karyawan, Rekap Absensi, Daftar Payroll, Audit Log**): default **Compact** (`py-2 px-3`, `text-[13px]`, tinggi baris `40px`).
  * Halaman ringan (**Riwayat Cuti Pribadi, Daftar Dokumen**): default **Comfortable** (`py-3 px-4`, `text-sm`, tinggi baris `52px`).
  * Sediakan tombol *toggle* ikon `[Compact | Comfortable]` di pojok kanan bar filter tabel operasional.
* **Fitur Wajib Tabel:** Sticky header, sticky kolom pertama (Nama/NIK) saat scroll horizontal pada tabel payroll, kolom nominal rata kanan (`text-right tabular-nums`), pagination server-side (`20 / 50 / 100` baris), serta indikator jumlah filter aktif + tombol `Reset Filter`.
* **Perilaku Mobile (`< 768px`):** Jangan memaksa scroll horizontal tabel 10 kolom di HP. Ubah tiap baris menjadi **Stacked Card** yang menampilkan 3–4 informasi kunci (Nama/Tanggal, Status Badge, Nominal/Jam, dan tombol aksi detail).

### 4.2 Pemetaan Status Badge (Sinkron dengan `ERD.md`)

| Domain | Nilai Enum Backend | Label UI (Indonesia) | Variant Warna |
|---|---|---|---|
| **Karyawan** | `ACTIVE` / `PROBATION` | Aktif / Masa Percobaan | Success / Warning |
| **Karyawan** | `RESIGNED` / `TERMINATED` | Resign / Berhenti | Neutral / Danger |
| **Absensi** | `PRESENT` / `LATE` | Hadir / Terlambat | Success / Warning |
| **Absensi** | `INCOMPLETE` / `ABSENT` | Belum Check-Out / Alpa | Warning / Danger |
| **Absensi** | `LEAVE` / `SICK` / `PERMIT` | Cuti / Sakit / Izin | Info / Neutral |
| **Approval** | `PENDING_MANAGER` | Menunggu Atasan | Warning |
| **Approval** | `PENDING_HR` | Menunggu HR | Info |
| **Approval** | `APPROVED` / `REJECTED` | Disetujui / Ditolak | Success / Danger |
| **Payroll** | `DRAFT` / `CALCULATED` | Draf / Terhitung | Neutral / Info |
| **Payroll** | `VERIFIED` / `APPROVED` | Terverifikasi / Disetujui | Info / Success |
| **Payroll** | `LOCKED` | Terkunci (Final) | Success + Ikon Gembok |

### 4.3 Form, Validasi & Pattern Modal vs Drawer
* **Aturan Penggunaan Container:**
  * **Slide-Over Drawer (Kanan, lebar `480px–600px`):** Untuk form input cepat dan peninjauan detail tanpa kehilangan konteks daftar (Tambah Departemen, Review Pengajuan Cuti/Koreksi, Edit Komponen Gaji, Lihat Detail Anomali Absensi).
  * **Centered Modal Dialog (`420px–520px`):** Hanya untuk konfirmasi berisiko tinggi (Offboarding karyawan, Lock Payroll permanen, Tolak pengajuan dengan alasan wajib, Setup/Reset 2FA).
  * **Full Page Form:** Untuk alur multi-bagian panjang (Tambah Karyawan Baru dengan stepper/tab, Import Excel massal dengan pratinjau validasi).
* **Validasi Inline:** Pesan error ditampilkan tepat di bawah field menggunakan `text-xs text-red-700` dengan ikon peringatan. Field wajib ditandai `*` merah halus. Tombol submit menampilkan spinner dan status `disabled` selama request berjalan untuk mencegah *double submit*.

### 4.4 Pola UI Privasi & Keamanan (UU PDP)
* **PII Masking Component (`MaskedValue`):**
  * Nomor Rekening tampil default sebagai `•••• •••• 4821` (menggunakan `account_number_last4`).
  * NIK KTP dan NPWP tampil default tersamar (`3174 •••• •••• 0012`).
  * Hanya pengguna dengan permission `employee.payroll_info.read` atau `SELF` yang melihat tombol ikon mata (*Tampilkan*). Klik tombol memanggil endpoint terotorisasi dan otomatis menyamarkan kembali setelah 30 detik.
* **Banner Privasi & Dokumen Privat:**
  * Pratinjau dokumen KTP/Kontrak/Slip Gaji dibuka via *Pre-signed URL* (tab baru/viewer internal) tanpa menampilkan URL permanen.
  * Pada layar aktivasi akun pertama kali, wajib ada *checkbox* persetujuan **Pemberitahuan Privasi Data Karyawan (UU PDP)** sebelum tombol aktivasi aktif.

### 4.5 Loading, Empty & Error States
* **Loading:** Gunakan *Skeleton Loader* yang meniru bentuk tabel/kartu (hindari *full-screen spinner* memblokir seluruh halaman).
* **Background Job Feedback:** Untuk proses `202 Accepted` (Kalkulasi Batch Payroll, Generate 500 PDF Slip Gaji, Import Excel), tampilkan **Progress Banner** di bagian atas halaman dengan *polling* status otomatis hingga selesai, diikuti notifikasi toast sukses.
* **Empty State:** Selalu sertakan ikon netral, judul singkat penyebab kosong (*"Belum ada pengajuan cuti yang menunggu persetujuan"*), dan tombol CTA jika pengguna berhak membuat data baru.

---

## 5. Blueprint Layar Utama per Modul

### 5.1 Autentikasi, Aktivasi Mandiri & 2FA
1. **Halaman Login:** Kartu tunggal terpusat (`max-w-[400px]`), logo perusahaan, input Email & Password (dengan toggle lihat password), tombol Masuk.
2. **Alur Aktivasi Karyawan Baru (`/activate?token=...`):**
   * Menampilkan nama karyawan & email kantor (*read-only*).
   * Form buat password baru + **Password Strength Meter** real-time (minimal 10 karakter, huruf besar, kecil, angka/simbol).
   * Checkbox persetujuan Pemberitahuan Privasi UU PDP.
3. **Alur Wajib 2FA (Role Super Admin, HR, Finance, Director):**
   * Step 1: Tampilkan QR Code TOTP + kode manual (tombol *Salin*) untuk dipindai di Google Authenticator/Authy.
   * Step 2: Input 6 digit kode OTP (`inputmode="numeric"`, auto-advance antar kotak).
   * Step 3: Tampilkan **8 Recovery Codes** dengan tombol *Unduh .txt* dan *Salin*, plus checkbox konfirmasi *"Saya sudah menyimpan recovery codes di tempat aman"* sebelum masuk dashboard.

### 5.2 Dashboard Berbasis Role
* **Employee:** Hero Card Absensi Hari Ini (Jam masuk/pulang + tombol Check-In/Out) → 3 Ringkasan Ringan (Sisa Cuti Tahunan, Status Pengajuan Aktif, Slip Gaji Terakhir) → Riwayat Absensi 5 Hari Terakhir.
* **Manager:** Alert Banner *"X Pengajuan Menunggu Persetujuan"* (link langsung ke Approval Inbox) → Status Kehadiran Tim Hari Ini (Hadir / Telat / Cuti / Belum Absen) → Pengaturan Delegasi Cepat (jika akan cuti) → Kalender Cuti Tim Minggu Ini.
* **HR:** 4 KPI Cards (Total Karyawan Aktif & PKWT akan berakhir <30 hari, Tingkat Kehadiran Hari Ini, Jumlah Anomali Absensi Perlu Tinjau, Menunggu Finalisasi Cuti) → Tabel Cepat Anomali & Kontrak Berakhir.
* **Finance:** Banner Status Periode Payroll Aktif (Progress Stepper: Cut-off Tgl 20 → Bayar Tgl 25) → Total Estimasi Payroll Bulan Ini vs Bulan Lalu → Daftar Perubahan Gaji/Adjustment Terbaru.
* **Director / Owner:** 4 KPI Strategis (Headcount & Komposisi Tetap/PKWT, Turnover Rate, Total Biaya Payroll Bulanan, Tren Jam Lembur) → Grafik Tren Biaya Payroll 6 Bulan (Bar/Line Chart sederhana) → Kotak Persetujuan Payroll Menunggu Approval.

### 5.3 Employee Management
* **Daftar Karyawan:** Search bar (Nama/NIK/Email), Filter (Departemen, Lokasi Kantor, Tipe Tetap/PKWT, Status), tombol `+ Tambah Karyawan`, `Import Excel`, `Export`.
* **Detail Karyawan (Header Profil + Tabulasi Terisolasi Permission):**
  * Header: Avatar inisial, Nama Lengkap, NIK internal, Jabatan & Departemen saat ini, Lokasi Kantor, Badge Status, tombol aksi (`Mutasi/Promosi`, `Ubah Status / Offboarding`).
  * **Tab 1 — Profil Umum:** Informasi pribadi & kontak darurat.
  * **Tab 2 — Pekerjaan & Riwayat:** Data kontrak aktif + *Vertical Timeline* kronologis riwayat jabatan/departemen/PKWT (`employee_employments`).
  * **Tab 3 — Gaji, Bank & Pajak:** *Hanya tampil untuk HR/Finance/Admin/Self*. Menampilkan komponen gaji aktif, rekening bank (*masked*), NPWP (*masked*), PTKP, BPJS, dan metode PPh 21 (`Gross`/`Gross-Up`/`Net`).
  * **Tab 4 — Dokumen Privat:** Daftar file (KTP, Kontrak, Ijazah) dengan status kedaluwarsa dan tombol pratinjau/unduh (*Pre-signed URL*).

### 5.4 Absensi Check-In/Out (Mobile PWA Priority)
Dirancang agar selesai dalam **maksimal 3 ketukan** di browser HP:

```text
+----------------------------------+
|  Absensi Harian                  |
|  Senin, 7 Des 2026 • 07:54 WIB   |
|----------------------------------|
|  Mode Kerja:                     |
|  [ Kantor ] [ Lapangan ] [ WFH ] |  <- Segmented Control
|----------------------------------|
|  +----------------------------+  |
|  | [Pin] Kantor Pusat Jakarta |  |
|  | Jarak: 32m (Dalam Radius)  |  |  <- Hijau jika valid, Kuning jika di luar geofence
|  | Akurasi GPS: ±15m          |  |
|  +----------------------------+  |
|                                  |
|  Selfie (Opsional):              |
|  [ Ambil Foto Kamera ]           |  <- Preview thumbnail kecil jika diambil
|                                  |
|  Catatan (Opsional):             |
|  [ __________________________ ]  |
|                                  |
|  [    CHECK-IN SEKARANG ->    ]  |  <- Full-width primary button
+----------------------------------+
```

* **Umpan Balik Geofence:**
  * Dalam radius kantor: Banner hijau *"Lokasi terverifikasi di area Kantor Pusat"*.
  * Di luar radius (mode Kantor): Banner kuning *"Anda berada 450m di luar radius kantor. Absensi tetap dapat dicatat namun akan ditandai untuk peninjauan HR."*
  * Izin GPS ditolak browser: Tampilkan panduan singkat langkah mengaktifkan lokasi di Chrome/Safari mobile.

### 5.5 Leave Management & Approval Inbox
* **Form Pengajuan Cuti:** Pilih Jenis Cuti (langsung menampilkan sisa saldo & aturan wajib lampiran) → Pilih Rentang Tanggal (Date Range Picker yang otomatis menandai hari libur dari `holidays` dan menghitung jumlah **Hari Kerja Efektif** secara real-time) → Alasan & Upload Lampiran → Ringkasan Saldo (`Saldo Saat Ini: 8 hari → Setelah Disetujui: 6 hari`).
* **Approval Inbox (Unified Queue):** Satu halaman terpadu bagi Manager/HR berisi tab `Semua`, `Cuti`, `Koreksi Absensi`, dan `Lembur (SPL)`. Menampilkan badge **"Delegasi dari [Nama Manager]"** atau **"Eskalasi SLA"** jika berlaku. Tombol aksi `Setujui` (hijau) dan `Tolak` (merah, wajib isi alasan).

### 5.6 Payroll Processing Stepper (Desktop-First)
Alur bulanan dipandu oleh **Horizontal Stepper** yang jelas dan mengunci tahapan sesuai status database:

```text
(1) Draf & Cut-off     (2) Kalkulasi       (3) Verifikasi      (4) Approval       (5) Terkunci
    Tgl 20 Selesai  -->    Batch Gaji   -->    Finance      -->    Director    -->    Slip Terbit
```

* **Layar Verifikasi Finance:** Menampilkan kartu ringkasan perbandingan bulan ini vs bulan lalu (*variance highlight* jika total gaji naik/turun >5%), tabel rincian per karyawan (Gaji Pokok, Tunjangan, Lembur PP 35/2021, Potongan, PPh 21 + Tag Metode `Gross/Gross-Up/Net`, Take Home Pay). Klik baris membuka **Side Drawer Rincian Perhitungan**.
* **Mekanisme Penguncian (`LOCKED`):**
  * Tombol `Kunci & Terbitkan Slip Gaji` memunculkan modal konfirmasi tegas: *"Setelah dikunci, data payroll periode 2026-12 tidak dapat diubah atau dihapus. Koreksi di kemudian hari harus dilakukan melalui Payroll Adjustment."*
  * Setelah `LOCKED`, seluruh tombol edit hilang dan diganti banner hijau *"Periode Terkunci Permanen pada 24 Des 2026 14:20 WIB"* beserta tombol `Export Transfer Bank`, `Export Laporan`, dan `Buat Adjustment/Rapel`.

---

## 6. Spesifikasi Layout Cetak PDF Slip Gaji

Dokumen PDF slip gaji di-generate di backend Go (format **A4 Portrait**, margin `16mm`, font bersih `Inter`/`Liberation Sans`, ramah cetak hitam-putih maupun warna).

```text
+--------------------------------------------------------------------------+
|  [LOGO PT]  PT NAMA PERUSAHAAN ANDA                 SLIP GAJI KARYAWAN   |
|             Alamat Perusahaan                       Periode: Des 2026    |
|                                                     No: PAY/202612/0042  |
|--------------------------------------------------------------------------|
|  Nama       : Budi Santoso               Departemen : Engineering        |
|  NIK        : EMP-0042                   Jabatan    : Backend Engineer   |
|  Status/PTKP: Tetap / K/1                Metode PPh : Gross              |
|  Tgl Bayar  : 25 Des 2026                Rekening   : BCA •••• 4821      |
|--------------------------------------------------------------------------|
|  RINGKASAN KEHADIRAN (Cut-off: 21 Nov 2026 – 20 Des 2026)                |
|  Hari Kerja: 21 | Hadir: 20 | Cuti: 1 | Alpa: 0 | Lembur: 4,5 jam pengali|
|--------------------------------------------------------------------------|
|  PENDAPATAN (EARNINGS)                 |  POTONGAN (DEDUCTIONS)          |
|  ------------------------------------  |  -----------------------------  |
|  Gaji Pokok           Rp 8.000.000     |  BPJS Kesehatan    Rp  100.000  |
|  Tunjangan Jabatan    Rp 1.000.000     |  BPJS TK (JHT/JP)  Rp  240.000  |
|  Tunjangan Makan      Rp   600.000     |  PPh 21 (Gross)    Rp  250.000  |
|  Lembur (PP 35/2021)  Rp   234.104     |                                 |
|  ------------------------------------  |  -----------------------------  |
|  TOTAL PENDAPATAN     Rp 9.834.104     |  TOTAL POTONGAN    Rp  590.000  |
|==========================================================================|
|  GAJI BERSIH DITERIMA (TAKE HOME PAY)                     Rp 9.244.104   |
|  Terbilang: Sembilan Juta Dua Ratus Empat Puluh Empat Ribu Seratus Empat |
|--------------------------------------------------------------------------|
|  Catatan: Dokumen ini diterbitkan secara elektronik oleh sistem HRIS     |
|  dan bersifat RAHASIA (CONFIDENTIAL). Tidak memerlukan tanda tangan      |
|  basah. Verification Hash: 8f3a...9c12 | Dicetak: 25 Des 2026 09:00 WIB  |
+--------------------------------------------------------------------------+
```

---

## 7. Checklist Aksesibilitas & PWA UX

* **Kontras Warna (WCAG 2.1 AA):** Seluruh teks normal memiliki rasio kontras minimal `4.5:1`; teks besar dan ikon status minimal `3:1`. Status tidak pernah hanya mengandalkan warna (selalu disertai label teks dan/atau ikon).
* **Navigasi Keyboard:** Seluruh form, dropdown, modal, dan tabel mendukung navigasi `Tab`, `Shift+Tab`, `Enter`, dan `Esc` (didukung otomatis oleh Radix UI / shadcn/ui).
* **PWA Manifest & Pengalaman Mobile:**
  * `manifest.json` dikonfigurasi dengan `display: "standalone"`, ikon 192px & 512px, serta `theme_color: "#1D4ED8"`.
  * Area bawah Mobile Bottom Nav wajib menghormati `env(safe-area-inset-bottom)` untuk perangkat iOS/Android modern.
  * **Keamanan Cache PWA:** Service Worker **dilarang** menyimpan *cache* untuk response `/api/v1/*`, PDF slip gaji, atau dokumen karyawan agar data sensitif tidak tertinggal di penyimpanan browser.