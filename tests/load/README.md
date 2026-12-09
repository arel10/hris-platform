# Load Testing Suite — Ranah HRIS (SRS NFR-001 & NFR-002)

Direktori ini menyimpan skrip pengujian beban untuk memverifikasi target performa 500 karyawan:
- **NFR-001:** 500 check-in serentak (puncak 08:00 WIB) dengan **P95 < 500 ms** dan **0% error 5xx**.
- **NFR-002:** Kalkulasi batch payroll 500 karyawan **< 15 detik**, Lock & Publish 500 PDF slip gaji **< 30 detik**.

## 1. Benchmark Terintegrasi Lokal / CI (Native Go + PostgreSQL 17)

Tidak memerlukan instalasi k6 — langsung men-seed 500 karyawan, mengeksekusi 500 check-in konkuren, batch payroll 500 karyawan + 500 PDF slip gaji, dan 200 mixed reads:

```powershell
$env:RUN_LOAD_TEST="1"
$env:TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/hris_test?sslmode=disable"
cd backend
go test -v -timeout 5m -run TestPhase5Load ./internal/server
```

## 2. Pengujian terhadap Server Staging / Cloud Jakarta (k6)

Siapkan file JSON berisi 500 token akses karyawan (`[{"access_token":"..."}, ...]`), lalu jalankan:

```bash
# Skenario 1: 500 Concurrent Check-in
BASE_URL=https://staging.hris.example.co.id \
ORIGIN=https://staging.hris.example.co.id \
TOKENS_FILE=./tokens_500.json \
k6 run tests/load/k6_checkin_500.js

# Skenario 2: Batch Payroll 500 Karyawan
BASE_URL=https://staging.hris.example.co.id \
ORIGIN=https://staging.hris.example.co.id \
FINANCE_ACCESS_TOKEN=<jwt-finance> \
PERIOD_ID=<uuid-periode-draft> \
k6 run tests/load/k6_payroll_500.js
```
