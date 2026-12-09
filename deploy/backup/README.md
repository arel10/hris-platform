# Otomasi Backup Terenkripsi & Pemulihan Database (SRS NFR-006)

Target keandalan sesuai SRS NFR-006:
- **RPO (Recovery Point Objective):** ≤ 24 jam (backup otomatis harian pukul 02:00 WIB)
- **RTO (Recovery Time Objective):** ≤ 4 jam
- **Retensi:** 30 backup harian + 12 backup bulanan (tanggal 1 setiap bulan)
- **Keamanan:** Arsip dienkripsi di sisi klien (`AES-256-CBC` + `PBKDF2` 200.000 iterasi + manifest `SHA-256`) sebelum diunggah ke bucket privat `hris-backups`.

## 1. Penjadwalan Cron Produksi (Linux / Cloud Jakarta)

Simpan kunci enkripsi backup **terpisah** dari database dan dari `ENCRYPTION_KEYS` (mis. pada secrets manager atau `/etc/ranah/backup.env` dengan izin `chmod 600`):

```bash
# /etc/ranah/backup.env (chmod 600, milik root/backup-user)
DATABASE_URL="postgres://ranah_backup:<password>@<db-host>:5432/hris?sslmode=require"
BACKUP_ENCRYPTION_KEY="<hasil: openssl rand -base64 48>"
BACKUP_DIR="/var/backups/ranah"
BACKUP_S3_BUCKET="hris-backups"
BACKUP_UPLOAD_TOOL="aws"
```

Pasang jadwal cron harian pukul 02:00 WIB (`19:00 UTC`):

```cron
0 19 * * * root set -a; . /etc/ranah/backup.env; set +a; /opt/ranah/deploy/backup/backup_postgres.sh >> /var/log/ranah-backup.log 2>&1
```

## 2. Prosedur Restore & Drill Berkala (Minimal 1x / Kuartal)

```bash
set -a; . /etc/ranah/backup.env; set +a
DATABASE_URL="postgres://hris:<pass>@<staging-host>:5432/hris_drill?sslmode=require" \
  ./deploy/backup/restore_postgres.sh /var/backups/ranah/daily/ranah_daily_20261208T190000Z.dump.enc
```

## 3. Simulasi Drill pada Windows (PG17 Lokal)

```powershell
.\deploy\backup\backup_postgres.ps1 `
  -DatabaseUrl "postgres://hris:hris_dev_password@localhost:5432/hris?sslmode=disable" `
  -EncryptionKey "<min-32-char-secret>" `
  -OutputDir ".\tmp-backups"

.\deploy\backup\restore_postgres.ps1 `
  -DatabaseUrl "postgres://hris:hris_dev_password@localhost:5432/hris_drill?sslmode=disable" `
  -EncryptionKey "<min-32-char-secret>" `
  -BackupFile ".\tmp-backups\daily\ranah_daily_....dump.enc"
```
