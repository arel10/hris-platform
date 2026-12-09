#!/usr/bin/env bash
# Backup terenkripsi harian PostgreSQL Ranah HRIS (SRS NFR-006: RPO <= 24 jam, retensi 30 harian + 12 bulanan).
# Ketergantungan: pg_dump, openssl, sha256sum, dan opsional aws-cli atau mc (MinIO client).
set -euo pipefail
umask 077

: "${DATABASE_URL:?DATABASE_URL wajib diisi}"
: "${BACKUP_ENCRYPTION_KEY:?BACKUP_ENCRYPTION_KEY wajib diisi (min 32 karakter acak)}"

BACKUP_DIR="${BACKUP_DIR:-/var/backups/ranah}"
BACKUP_S3_BUCKET="${BACKUP_S3_BUCKET:-}"
BACKUP_S3_ENDPOINT="${BACKUP_S3_ENDPOINT:-}"
BACKUP_UPLOAD_TOOL="${BACKUP_UPLOAD_TOOL:-aws}" # aws | mc | none
DAILY_RETENTION_DAYS="${DAILY_RETENTION_DAYS:-30}"
MONTHLY_RETENTION_DAYS="${MONTHLY_RETENTION_DAYS:-365}"

TIMESTAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DAY_OF_MONTH="$(date -u +%d)"
TIER="daily"
if [[ "${DAY_OF_MONTH}" == "01" ]]; then
  TIER="monthly"
fi

mkdir -p "${BACKUP_DIR}/${TIER}"
WORK_DIR="$(mktemp -d)"
trap 'rm -rf "${WORK_DIR}"' EXIT

RAW_DUMP="${WORK_DIR}/ranah_${TIMESTAMP}.dump"
ENC_NAME="ranah_${TIER}_${TIMESTAMP}.dump.enc"
ENC_FILE="${BACKUP_DIR}/${TIER}/${ENC_NAME}"
SHA_FILE="${ENC_FILE}.sha256"

echo "[$(date -u +%FT%TZ)] Memulai pg_dump (${TIER})..."
pg_dump "${DATABASE_URL}" \
  --format=custom \
  --compress=6 \
  --no-owner \
  --no-privileges \
  --file="${RAW_DUMP}"

echo "[$(date -u +%FT%TZ)] Mengenkripsi backup dengan AES-256-CBC + PBKDF2 (200.000 iterasi)..."
openssl enc -aes-256-cbc -pbkdf2 -iter 200000 -salt \
  -in "${RAW_DUMP}" \
  -out "${ENC_FILE}" \
  -pass env:BACKUP_ENCRYPTION_KEY

(cd "${BACKUP_DIR}/${TIER}" && sha256sum "${ENC_NAME}" > "${ENC_NAME}.sha256")
chmod 600 "${ENC_FILE}" "${SHA_FILE}"

SIZE_BYTES="$(wc -c < "${ENC_FILE}")"
echo "[$(date -u +%FT%TZ)] Backup lokal selesai: ${ENC_FILE} (${SIZE_BYTES} byte)"

# Unggah ke bucket privat off-site bila BACKUP_S3_BUCKET dikonfigurasi.
if [[ -n "${BACKUP_S3_BUCKET}" && "${BACKUP_UPLOAD_TOOL}" != "none" ]]; then
  REMOTE_PREFIX="${TIER}"
  if [[ "${BACKUP_UPLOAD_TOOL}" == "aws" ]]; then
    AWS_ARGS=()
    if [[ -n "${BACKUP_S3_ENDPOINT}" ]]; then
      AWS_ARGS+=(--endpoint-url "${BACKUP_S3_ENDPOINT}")
    fi
    aws "${AWS_ARGS[@]}" s3 cp "${ENC_FILE}" "s3://${BACKUP_S3_BUCKET}/${REMOTE_PREFIX}/${ENC_NAME}" --sse AES256
    aws "${AWS_ARGS[@]}" s3 cp "${SHA_FILE}" "s3://${BACKUP_S3_BUCKET}/${REMOTE_PREFIX}/${ENC_NAME}.sha256" --sse AES256
    echo "[$(date -u +%FT%TZ)] Terunggah ke s3://${BACKUP_S3_BUCKET}/${REMOTE_PREFIX}/${ENC_NAME}"
  elif [[ "${BACKUP_UPLOAD_TOOL}" == "mc" ]]; then
    : "${MC_ALIAS:?MC_ALIAS wajib diisi jika BACKUP_UPLOAD_TOOL=mc}"
    mc cp "${ENC_FILE}" "${MC_ALIAS}/${BACKUP_S3_BUCKET}/${REMOTE_PREFIX}/${ENC_NAME}"
    mc cp "${SHA_FILE}" "${MC_ALIAS}/${BACKUP_S3_BUCKET}/${REMOTE_PREFIX}/${ENC_NAME}.sha256"
    echo "[$(date -u +%FT%TZ)] Terunggah ke ${MC_ALIAS}/${BACKUP_S3_BUCKET}/${REMOTE_PREFIX}/${ENC_NAME}"
  else
    echo "BACKUP_UPLOAD_TOOL tidak dikenal: ${BACKUP_UPLOAD_TOOL}" >&2
    exit 1
  fi
fi

# Pruning retensi lokal: 30 harian + 12 bulanan (~365 hari).
find "${BACKUP_DIR}/daily" -type f -name 'ranah_daily_*.dump.enc*' -mtime +"${DAILY_RETENTION_DAYS}" -delete 2>/dev/null || true
find "${BACKUP_DIR}/monthly" -type f -name 'ranah_monthly_*.dump.enc*' -mtime +"${MONTHLY_RETENTION_DAYS}" -delete 2>/dev/null || true

echo "[$(date -u +%FT%TZ)] Backup & pruning selesai."
