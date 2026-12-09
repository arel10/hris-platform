#!/usr/bin/env bash
# Restore & verifikasi integritas backup terenkripsi PostgreSQL Ranah HRIS (SRS NFR-006: RTO <= 4 jam).
# Penggunaan:
#   DATABASE_URL="postgres://..." BACKUP_ENCRYPTION_KEY="..." ./restore_postgres.sh /path/to/ranah_daily_20261208T020000Z.dump.enc
set -euo pipefail
umask 077

: "${DATABASE_URL:?DATABASE_URL target wajib diisi}"
: "${BACKUP_ENCRYPTION_KEY:?BACKUP_ENCRYPTION_KEY wajib diisi}"

ENC_FILE="${1:-}"
if [[ -z "${ENC_FILE}" || ! -f "${ENC_FILE}" ]]; then
  echo "Penggunaan: $0 <path-file-.dump.enc>" >&2
  exit 1
fi

SHA_FILE="${ENC_FILE}.sha256"
if [[ -f "${SHA_FILE}" ]]; then
  echo "[$(date -u +%FT%TZ)] Memverifikasi checksum SHA-256..."
  (cd "$(dirname "${ENC_FILE}")" && sha256sum -c "$(basename "${SHA_FILE}")")
else
  echo "[PERINGATAN] File checksum ${SHA_FILE} tidak ditemukan; melanjutkan tanpa cek SHA-256." >&2
fi

START_EPOCH="$(date +%s)"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "${WORK_DIR}"' EXIT

RAW_DUMP="${WORK_DIR}/restore.dump"
echo "[$(date -u +%FT%TZ)] Mendekripsi arsip backup..."
openssl enc -d -aes-256-cbc -pbkdf2 -iter 200000 \
  -in "${ENC_FILE}" \
  -out "${RAW_DUMP}" \
  -pass env:BACKUP_ENCRYPTION_KEY

echo "[$(date -u +%FT%TZ)] Menjalankan pg_restore ke target database..."
pg_restore \
  --dbname="${DATABASE_URL}" \
  --clean \
  --if-exists \
  --no-owner \
  --no-privileges \
  --exit-on-error \
  "${RAW_DUMP}"

echo "[$(date -u +%FT%TZ)] Memverifikasi integritas skema, data, dan trigger immutability..."
psql "${DATABASE_URL}" -v ON_ERROR_STOP=1 -At <<'SQL'
SELECT 'schema_migrations=' || COUNT(*) FROM schema_migrations;
SELECT 'roles=' || COUNT(*) FROM roles;
SELECT 'users=' || COUNT(*) FROM users;
SELECT 'employees=' || COUNT(*) FROM employees;
SELECT 'audit_logs=' || COUNT(*) FROM audit_logs;
SELECT 'immutability_triggers=' || COUNT(*)
  FROM pg_trigger
  WHERE NOT tgisinternal
    AND tgname IN (
      'trg_audit_logs_immutable',
      'trg_audit_logs_no_truncate',
      'trg_payroll_periods_immutable',
      'trg_payroll_records_immutable',
      'trg_payroll_record_items_immutable',
      'trg_payslips_immutable',
      'trg_payroll_adjustments_immutable'
    );
SQL

END_EPOCH="$(date +%s)"
echo "[$(date -u +%FT%TZ)] Restore & verifikasi selesai dalam $((END_EPOCH - START_EPOCH)) detik."
