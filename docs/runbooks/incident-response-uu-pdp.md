# SOP Respons Insiden Keamanan & Pelindungan Data Pribadi (UU PDP)

Prosedur standar ini mengatur penanganan insiden kebocoran data atau pelanggaran keamanan pada platform HRIS **Ranah** sesuai **UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi (Pasal 46)** yang mewajibkan pemberitahuan tertulis paling lambat **3 × 24 jam (72 jam)** sejak insiden terdeteksi.

---

## 1. Klasifikasi Keparahan Insiden

| Tingkat | Contoh Insiden | Target Respons Awal | Wajib Notifikasi 3×24 Jam UU PDP? |
|---|---|---|---|
| **P0 — Kritis** | Eksfiltrasi database, kebocoran kunci `ENCRYPTION_KEYS`/`JWT_SECRET`, akses tidak sah ke NIK/NPWP/rekening bank/slip gaji massal | **≤ 15 menit** | **Ya — Wajib** |
| **P1 — Tinggi** | Pengambilalihan akun `SUPER_ADMIN`/`HR`/`FINANCE`, eksploitasi IDOR/bypass RBAC, anomali `REFRESH_TOKEN_REUSE_DETECTED` massal | **≤ 1 jam** | **Ya** (jika PII terekspos) |
| **P2 — Sedang** | Percobaan brute-force terblokir, salah kirim lampiran internal ke 1 penerima, kerentanan dependensi tinggi tanpa bukti eksploitasi | **≤ 4 jam** | Evaluasi DPO |
| **P3 — Rendah** | Misconfiguration non-PII, scan port otomatis yang diblokir firewall | **≤ 1 hari kerja** | Tidak |

---

## 2. Alur Penanganan 6 Tahap (Timeline 72 Jam)

### Jam 0–1: Deteksi, Triase & Isolasi (Containment)
1. **Aktifkan Tim Respons Insiden:** IT/Security Lead (Incident Commander), DPO (Data Protection Officer), HR Lead, dan Legal.
2. **Isolasi segera tanpa menghapus barang bukti forensik:**
   - Jika akun tertentu terkompromi: nonaktifkan user di `/admin/users` atau langsung cabut seluruh sesi (`UPDATE users SET status='LOCKED', token_version = token_version + 1` + `UPDATE refresh_tokens SET revoked_at = NOW()`).
   - Jika `JWT_SECRET` diduga bocor: ganti `JWT_SECRET` di `/etc/ranah/prod.env` dan restart `backend` (otomatis memutus 100% sesi aktif).
   - Jika `ENCRYPTION_KEYS` diduga bocor: tambahkan versi kunci baru (mis. `2:<key-baru>`) ke `ENCRYPTION_KEYS`, restart `backend`, jalankan `rotate-keys --dry-run=false`, verifikasi sukses, lalu hapus kunci versi lama dari environment.
   - Jika endpoint tertentu dieksploitasi: blokir sementara jalur terkait pada `deploy/Caddyfile` atau hentikan layanan publik (`docker compose -f deploy/docker-compose.prod.yml stop frontend`).

### Jam 1–12: Investigasi & Asesmen Dampak PII
1. **Ekspor & kunci jejak audit (`audit_logs` bersifat append-only):**
   - Kumpulkan seluruh log `backend` (JSON stdout), log akses `caddy`, dan query `audit_logs` pada rentang waktu insiden (termasuk `EMPLOYEE_PAYROLL_INFO_READ`, `EMPLOYEE_DOCUMENT_DOWNLOADED`, `EMPLOYEE_PDP_EXPORTED`, `PAYSLIP_DOWNLOADED`, `PAYROLL_BANK_EXPORTED`, `ACCESS_DENIED`).
2. **Identifikasi ruang lingkup data terdampak:**
   - Jumlah subjek data (karyawan) terdampak.
   - Kategori data: data umum (nama, email, jabatan) vs data spesifik/sensitif (NIK, NPWP, nomor rekening, BPJS, data kesehatan/surat sakit, slip gaji).
   - Apakah data yang terekspos dalam kondisi **terenkripsi AES-256-GCM** (tanpa kebocoran kunci) atau dalam bentuk plaintext.

### Jam 12–48: Eradikasi, Pemulihan & Verifikasi
1. Perbaiki akar masalah (patch kode, pembaruan dependensi, pengetatan firewall/RBAC).
2. Verifikasi seluruh suite keamanan (`security_phase5_test.go`, `govulncheck`, `npm audit`) lulus sebelum membuka kembali layanan.
3. Jika integritas database terganggu, pulihkan dari backup terenkripsi bersih terakhir menggunakan `deploy/backup/restore_postgres.sh`.
4. Wajibkan reset password & re-enrollment 2FA bagi akun yang terdampak.

### Jam 24–72 (Batas Hukum Maksimal 3 × 24 Jam): Pemberitahuan Resmi UU PDP Pasal 46
Jika terjadi kegagalan pelindungan data pribadi, DPO & Manajemen wajib menyampaikan **pemberitahuan tertulis** kepada:
1. **Subjek Data Pribadi** (karyawan terdampak melalui email resmi perusahaan & pengumuman internal), dan
2. **Lembaga Penyelenggara Pelindungan Data Pribadi** (sesuai ketentuan pemerintah RI yang berlaku).

---

## 3. Templat Pemberitahuan Tertulis Insiden (UU PDP Pasal 46 Ayat 2)

```text
Subjek: Pemberitahuan Resmi Insiden Pelindungan Data Pribadi — [Nama Perusahaan]

Kepada Yth. [Nama Karyawan / Lembaga Pelindungan Data Pribadi],

Sesuai kewajiban Pasal 46 UU No. 27 Tahun 2022 tentang Pelindungan Data Pribadi,
kami menyampaikan pemberitahuan tertulis terkait insiden keamanan data sebagai berikut:

1. Data Pribadi yang Terungkap:
   [Sebutkan secara spesifik jenis data yang terdampak, mis. nama, email kantor, dsb.,
    serta tegaskan data yang tetap aman/terenkripsi.]

2. Kapan dan Bagaimana Data Pribadi Terungkap:
   - Waktu kejadian / deteksi: [Tanggal & jam WIB]
   - Kronologi ringkas & penyebab: [Ringkasan hasil investigasi awal]

3. Upaya Penanganan dan Pemulihan oleh Pengendali Data Pribadi:
   - [Isolasi sistem, pencabutan sesi massal, rotasi kunci enkripsi, patch keamanan]
   - Langkah pencegahan yang disarankan bagi subjek data: [Mis. ganti password, waspada phishing]

4. Kontak Petugas Pelindungan Data Pribadi (DPO):
   Nama   : [Nama DPO]
   Email  : dpo@[domain-perusahaan]
   Telepon: [Nomor Kontak Darurat]

Hormat kami,
[Direksi / Data Protection Officer — Nama Perusahaan]
```

---

## 4. Tindak Lanjut Pasca-Insiden (Post-Mortem)
- [ ] Lakukan rapat post-mortem maksimal **5 hari kerja** setelah pemulihan.
- [ ] Tambahkan regresi test otomatis pada `backend/internal/server/security_phase5_test.go` untuk memastikan celah serupa tidak pernah muncul kembali.
- [ ] Arsipkan laporan insiden, bukti pemberitahuan 3×24 jam, dan bukti pemulihan minimal selama **5 tahun**.
