package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"hris/internal/config"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/server"
	"hris/internal/store"
	"hris/migrations"
)

// TestPhase5Load mengukur performa nyata platform Ranah pada PostgreSQL 17 untuk 500 karyawan (SRS NFR-001 & NFR-002):
//   1. 500 check-in serentak (puncak 08:00 WIB): target P95 < 500 ms, 0% 5xx, 500 record unik.
//   2. Batch payroll 500 karyawan (BPJS + PPh 21 TER/Gross-Up + lembur) + Lock & Publish 500 PDF slip gaji:
//      target kalkulasi < 15 detik, lock+500 PDF < 30 detik, 100% akurasi akuntansi.
//   3. 200 concurrent mixed reads lintas peran: target P95 < 500 ms, 0% 5xx.
//
// Jalankan eksplisit:
//   RUN_LOAD_TEST=1 TEST_DATABASE_URL="postgres://..." go test -v -timeout 5m -run TestPhase5Load ./internal/server
func TestPhase5Load(t *testing.T) {
	if os.Getenv("RUN_LOAD_TEST") != "1" {
		t.Skip("set RUN_LOAD_TEST=1 untuk menjalankan benchmark load test 500 karyawan Fase 5")
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL untuk menjalankan load test Fase 5")
	}
	if !strings.Contains(strings.ToLower(dsn), "test") {
		t.Fatalf("TEST_DATABASE_URL harus mengarah ke database test: %s", dsn)
	}

	ctx := context.Background()
	pool, err := store.ConnectWithPool(ctx, dsn, 25, 45)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public;`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if err := rbac.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}

	sink := newSMTPSink(t)
	jwtSecret := strings.Repeat("L", 48)
	keyV1 := bytes.Repeat([]byte{0x33}, 32)
	blindKey := bytes.Repeat([]byte{0x44}, 32)
	t.Setenv("JWT_SECRET", jwtSecret)
	t.Setenv("ENCRYPTION_KEYS", "1:"+base64.StdEncoding.EncodeToString(keyV1))
	t.Setenv("BLIND_INDEX_KEY", base64.StdEncoding.EncodeToString(blindKey))
	t.Setenv("SMTP_ADDR", sink.addr)
	t.Setenv("BOOTSTRAP_ADMIN_EMAIL", "root.load@example.com")
	t.Setenv("BOOTSTRAP_ADMIN_PASSWORD", "RootPassw0rd!L")
	t.Setenv("FRONTEND_URL", "http://app.test")
	t.Setenv("ALLOWED_ORIGINS", "http://app.test")

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	objStore := &memObjectStore{}
	app, err := server.NewWithOptions(cfg, pool, server.Options{ObjectStore: objStore})
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.Auth.BootstrapSuperAdmin(ctx); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(app.Handler)
	defer ts.Close()

	// Setup Super Admin + Finance + Director + Organisasi
	admin := newClient(t, ts.URL)
	admin.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": "root.load@example.com", "password": "RootPassw0rd!L"})).expect(t, 200)
	sAdm := admin.do("POST", "/auth/2fa/setup", "")
	sAdm.expect(t, 200)
	admin.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sAdm.str("data.secret"))})).expect(t, 200)

	deptRes := admin.do("POST", "/org/departments", mustJSON(t, map[string]any{"code": "OPS", "name": "Operations"}))
	deptRes.expect(t, 201)
	deptID := deptRes.str("data.id")
	posRes := admin.do("POST", "/org/positions", mustJSON(t, map[string]any{"code": "STF", "title": "Staff", "grade_level": "IC1"}))
	posRes.expect(t, 201)
	posID := posRes.str("data.id")
	offRes := admin.do("POST", "/org/office-locations", mustJSON(t, map[string]any{
		"code": "HQ-LOAD", "name": "Jakarta Tower", "address": "Jl. Sudirman",
		"latitude": -6.2088, "longitude": 106.8456, "geofence_radius_meters": 250, "timezone": "Asia/Jakarta",
	}))
	offRes.expect(t, 201)
	offID := offRes.str("data.id")

	rolesRes := admin.do("GET", "/system/roles", "")
	rolesRes.expect(t, 200)
	roleMap := map[string]uuid.UUID{}
	for _, raw := range rolesRes.list("data") {
		m := raw.(map[string]any)
		roleMap[m["code"].(string)] = uuid.MustParse(m["id"].(string))
	}

	// Buat Finance & Director
	makePrivileged := func(email, name, rCode string) *client {
		admin.do("POST", "/employees", mustJSON(t, map[string]any{
			"full_name": name, "email": email, "role_id": roleMap[rCode].String(),
			"department_id": deptID, "position_id": posID, "office_location_id": offID,
			"employment_type": "PERMANENT", "employment_status": "ACTIVE", "join_date": "2024-01-01",
		})).expect(t, 201)
		if _, err := pool.Exec(ctx, `UPDATE users SET status='ACTIVE', password_hash=(SELECT password_hash FROM users WHERE email='root.load@example.com'), totp_enabled=false WHERE email=$1`, email); err != nil {
			t.Fatal(err)
		}
		c := newClient(t, ts.URL)
		c.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": email, "password": "RootPassw0rd!L"})).expect(t, 200)
		s := c.do("POST", "/auth/2fa/setup", "")
		s.expect(t, 200)
		c.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, s.str("data.secret"))})).expect(t, 200)
		return c
	}
	finC := makePrivileged("fin.load@example.com", "Finance Load", "FINANCE")
	dirC := makePrivileged("dir.load@example.com", "Director Load", "DIRECTOR")

	// Ambil ID komponen gaji BASIC_SALARY & ALLOW_POSITION
	var basicCompID, posCompID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM payroll_components WHERE code = 'BASIC_SALARY'`).Scan(&basicCompID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM payroll_components WHERE code = 'ALLOW_POSITION'`).Scan(&posCompID); err != nil {
		t.Fatal(err)
	}

	// Seed 500 karyawan aktif dengan bank, NPWP, PTKP bervariasi, metode pajak GROSS/NET/GROSS_UP, & struktur gaji.
	const totalEmployees = 500
	seedStart := time.Now()
	cipher, err := security.NewCipherWithBlindKey(map[byte][]byte{1: keyV1}, 1, blindKey)
	if err != nil {
		t.Fatal(err)
	}
	jwtMgr := security.NewJWTManager([]byte(jwtSecret))

	deptUUID := uuid.MustParse(deptID)
	posUUID := uuid.MustParse(posID)
	offUUID := uuid.MustParse(offID)
	empRoleUUID := roleMap["EMPLOYEE"]
	ptkpChoices := []string{"TK/0", "TK/1", "K/0", "K/1", "K/2", "K/3", "HB/0"}
	taxMethods := []string{"GROSS", "GROSS", "NET", "GROSS_UP"}

	type seededEmp struct {
		userID uuid.UUID
		empID  uuid.UUID
		token  string
	}
	seeded := make([]seededEmp, totalEmployees)

	batch := &pgx.Batch{}
	for i := range totalEmployees {
		uid := uuid.New()
		eid := uuid.New()
		code := fmt.Sprintf("LOAD%04d", i+1)
		email := fmt.Sprintf("load.emp.%04d@example.com", i+1)
		name := fmt.Sprintf("Karyawan Uji %04d", i+1)
		accNo := fmt.Sprintf("88001000%04d", i+1)
		accEnc, err := cipher.Encrypt([]byte(accNo), security.AAD(eid, "bank_account"))
		if err != nil {
			t.Fatal(err)
		}
		ptkp := ptkpChoices[i%len(ptkpChoices)]
		tMethod := taxMethods[i%len(taxMethods)]
		// Rentang gaji Rp 5.5 jt – Rp 25 jt agar menguji di bawah & di atas cap BPJS Kesehatan (12jt) & JP (10.54jt)
		basicSalary := 5_500_000.0 + float64((i%20)*1_000_000)
		posAllow := float64((i % 5) * 500_000)

		batch.Queue(`INSERT INTO users (id, role_id, email, full_name, status, token_version)
			VALUES ($1, $2, $3, $4, 'ACTIVE', 1)`, uid, empRoleUUID, email, name)
		batch.Queue(`INSERT INTO employees (id, user_id, employee_code, full_name, join_date, employment_status)
			VALUES ($1, $2, $3, $4, '2024-01-15', 'ACTIVE')`, eid, uid, code, name)
		batch.Queue(`INSERT INTO employee_employments (employee_id, department_id, position_id, office_location_id, employment_type, effective_start_date, is_current, change_reason)
			VALUES ($1, $2, $3, $4, 'PERMANENT', '2024-01-15', true, 'ONBOARDING')`, eid, deptUUID, posUUID, offUUID)
		batch.Queue(`INSERT INTO employee_bank_accounts (employee_id, bank_name, bank_code, account_number_enc, account_number_last4, account_holder_name)
			VALUES ($1, 'BCA', '014', $2, $3, $4)`, eid, accEnc, accNo[len(accNo)-4:], name)
		batch.Queue(`INSERT INTO employee_tax_profiles (employee_id, ptkp_status, tax_method)
			VALUES ($1, $2, $3)`, eid, ptkp, tMethod)
		batch.Queue(`INSERT INTO employee_salary_components (employee_id, component_id, amount_or_rate, effective_start_date, notes)
			VALUES ($1, $2, $3, '2026-01-01', 'Seed load test')`, eid, basicCompID, basicSalary)
		if posAllow > 0 {
			batch.Queue(`INSERT INTO employee_salary_components (employee_id, component_id, amount_or_rate, effective_start_date, notes)
				VALUES ($1, $2, $3, '2026-01-01', 'Seed load test')`, eid, posCompID, posAllow)
		}

		tok, err := jwtMgr.IssueVersioned(uid, security.StageFull, time.Hour, 1)
		if err != nil {
			t.Fatal(err)
		}
		seeded[i] = seededEmp{userID: uid, empID: eid, token: tok}
	}
	br := pool.SendBatch(ctx, batch)
	for range batch.Len() {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			t.Fatalf("seed 500 karyawan gagal: %v", err)
		}
	}
	if err := br.Close(); err != nil {
		t.Fatal(err)
	}
	t.Logf("[SETUP] Seed 500 karyawan selesai dalam %v", time.Since(seedStart).Round(time.Millisecond))

	// Warm-up connection pool & RBAC role cache (mensimulasikan server hangat sebelum 08:00 WIB)
	{
		var warmWG sync.WaitGroup
		warmWG.Add(25)
		for range 25 {
			go func() {
				defer warmWG.Done()
				_ = pool.Ping(ctx)
			}()
		}
		warmWG.Wait()
	}

	// =========================================================================
	// SKENARIO 1: 500 Concurrent Check-in (Puncak 08:00 WIB) — SRS NFR-001
	// =========================================================================
	t.Run("500_Concurrent_CheckIn", func(t *testing.T) {
		const workers = 50
		jobs := make(chan seededEmp, totalEmployees)
		for _, se := range seeded {
			jobs <- se
		}
		close(jobs)

		var (
			mu        sync.Mutex
			latencies = make([]time.Duration, 0, totalEmployees)
			err5xx    atomic.Int64
			errOther  atomic.Int64
			okCount   atomic.Int64
		)

		httpCli := &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 100,
				MaxConnsPerHost:     100,
			},
		}
		payload := []byte(`{"work_mode":"OFFICE","latitude":-6.2088,"longitude":106.8456,"gps_accuracy_meters":12,"notes":"Check-in load test"}`)

		startAll := time.Now()
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for se := range jobs {
					reqStart := time.Now()
					req, _ := http.NewRequest("POST", ts.URL+"/api/v1/attendance/check-in", bytes.NewReader(payload))
					req.Header.Set("Content-Type", "application/json")
					req.Header.Set("Origin", "http://app.test")
					req.AddCookie(&http.Cookie{Name: "hris_access", Value: se.token})
					resp, err := httpCli.Do(req)
					dur := time.Since(reqStart)
					if err != nil {
						err5xx.Add(1)
						continue
					}
					_, _ = io.Copy(io.Discard, resp.Body)
					resp.Body.Close()

					mu.Lock()
					latencies = append(latencies, dur)
					mu.Unlock()

					switch {
					case resp.StatusCode == http.StatusCreated:
						okCount.Add(1)
					case resp.StatusCode >= 500:
						err5xx.Add(1)
					default:
						errOther.Add(1)
					}
				}
			}()
		}
		wg.Wait()
		totalDur := time.Since(startAll)

		p50, p95, p99, maxLat := percentiles(latencies)
		rps := float64(totalEmployees) / totalDur.Seconds()
		t.Logf("[LOAD CHECK-IN 500] total=%v rps=%.1f ok=%d 5xx=%d other=%d | P50=%v P95=%v P99=%v Max=%v",
			totalDur.Round(time.Millisecond), rps, okCount.Load(), err5xx.Load(), errOther.Load(),
			p50.Round(time.Millisecond), p95.Round(time.Millisecond), p99.Round(time.Millisecond), maxLat.Round(time.Millisecond))

		if err5xx.Load() > 0 || errOther.Load() > 0 || okCount.Load() != totalEmployees {
			t.Fatalf("check-in tidak 100%% sukses: ok=%d 5xx=%d other=%d", okCount.Load(), err5xx.Load(), errOther.Load())
		}
		var dbRows int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM attendance_records`).Scan(&dbRows); err != nil {
			t.Fatal(err)
		}
		if dbRows != totalEmployees {
			t.Fatalf("jumlah baris attendance_records = %d, ingin tepat %d", dbRows, totalEmployees)
		}
		if p95 > 500*time.Millisecond {
			t.Fatalf("P95 check-in %v melampaui target SRS NFR-001 (< 500 ms)", p95)
		}
	})

	// =========================================================================
	// SKENARIO 2: Batch Payroll 500 Karyawan + Lock & Publish 500 PDF — NFR-002
	// =========================================================================
	t.Run("500_Employee_Payroll_And_500_PDFs", func(t *testing.T) {
		pRes := finC.do("POST", "/payroll/periods", mustJSON(t, map[string]any{
			"period_code":           "2026-06",
			"name":                  "Payroll Juni 2026 (Load 500)",
			"attendance_start_date": "2026-06-01",
			"attendance_end_date":   "2026-06-30",
			"payment_date":          "2026-06-28",
			"notes":                 "Benchmark 500 karyawan",
		}))
		pRes.expect(t, 201)
		periodID := pRes.str("data.id")

		calcStart := time.Now()
		finC.do("POST", "/payroll/periods/"+periodID+"/calculate", "").expect(t, 202)
		var finalStatus string
		for range 120 {
			stRes := finC.do("GET", "/payroll/periods/"+periodID, "")
			stRes.expect(t, 200)
			finalStatus = stRes.str("data.period.status")
			if finalStatus == "CALCULATED" || finalStatus == "DRAFT" {
				if finalStatus == "DRAFT" {
					t.Fatalf("kalkulasi gagal kembali ke DRAFT: %s", stRes.str("data.period.calculation_error"))
				}
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		calcDur := time.Since(calcStart)
		if finalStatus != "CALCULATED" {
			t.Fatalf("timeout menunggu CALCULATED, status terakhir=%s", finalStatus)
		}

		// Verifikasi akurasi akuntansi 500+ karyawan (sum record == header periode)
		var headerEmp int
		var headerGross, headerDed, headerNet float64
		var sumEmp int
		var sumGross, sumDed, sumNet float64
		if err := pool.QueryRow(ctx, `SELECT total_employees, total_gross::double precision, total_deductions::double precision, total_net::double precision
			FROM payroll_periods WHERE id = $1`, periodID).Scan(&headerEmp, &headerGross, &headerDed, &headerNet); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT COUNT(*), COALESCE(SUM(gross_earnings),0)::double precision, COALESCE(SUM(total_deductions),0)::double precision, COALESCE(SUM(net_take_home_pay),0)::double precision
			FROM payroll_records WHERE payroll_period_id = $1`, periodID).Scan(&sumEmp, &sumGross, &sumDed, &sumNet); err != nil {
			t.Fatal(err)
		}
		t.Logf("[LOAD PAYROLL CALC] employees=%d duration=%v total_gross=%.0f total_net=%.0f",
			sumEmp, calcDur.Round(time.Millisecond), sumGross, sumNet)

		if sumEmp < totalEmployees || headerEmp != sumEmp {
			t.Fatalf("jumlah karyawan payroll tidak sesuai: header=%d sum=%d", headerEmp, sumEmp)
		}
		if math.Abs(headerGross-sumGross) > 0.01 || math.Abs(headerDed-sumDed) > 0.01 || math.Abs(headerNet-sumNet) > 0.01 {
			t.Fatalf("ketidakcocokan akuntansi periode vs rincian: header=(%.2f, %.2f, %.2f) sum=(%.2f, %.2f, %.2f)",
				headerGross, headerDed, headerNet, sumGross, sumDed, sumNet)
		}
		if calcDur > 15*time.Second {
			t.Fatalf("waktu kalkulasi payroll 500 karyawan %v melampaui target SRS NFR-002 (< 15s)", calcDur)
		}

		// Verify (Finance) -> Approve (Director) -> Lock & Publish 500 PDF
		finC.do("POST", "/payroll/periods/"+periodID+"/verify", mustJSON(t, map[string]any{"notes": "Verified load test"})).expect(t, 200)
		dirC.do("POST", "/payroll/periods/"+periodID+"/approve", mustJSON(t, map[string]any{"decision": "APPROVED", "notes": "Approved load test"})).expect(t, 200)

		lockStart := time.Now()
		lockRes := finC.do("POST", "/payroll/periods/"+periodID+"/lock", mustJSON(t, map[string]any{"notes": "Lock & publish 500 PDF"}))
		lockRes.expect(t, 200)
		lockDur := time.Since(lockStart)

		var payslipCount int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM payslips WHERE payroll_period_id = $1 AND checksum_sha256 <> ''`, periodID).Scan(&payslipCount); err != nil {
			t.Fatal(err)
		}
		objStore.mu.Lock()
		pdfObjects := len(objStore.objects)
		validPDFHeader := 0
		for _, raw := range objStore.objects {
			if bytes.HasPrefix(raw, []byte("%PDF-")) {
				validPDFHeader++
			}
		}
		objStore.mu.Unlock()

		t.Logf("[LOAD PAYROLL LOCK+PDF] payslips=%d pdf_objects=%d valid_pdf=%d duration=%v resp=%s",
			payslipCount, pdfObjects, validPDFHeader, lockDur.Round(time.Millisecond), lockRes.str("data.status"))

		if payslipCount < totalEmployees || validPDFHeader < totalEmployees {
			t.Fatalf("slip gaji PDF tidak lengkap: db=%d validPDF=%d", payslipCount, validPDFHeader)
		}
		if lockDur > 30*time.Second {
			t.Fatalf("waktu lock & publish 500 PDF %v melampaui batas target (< 30s)", lockDur)
		}
	})

	// =========================================================================
	// SKENARIO 3: 200 Mixed Concurrent Reads Lintas Peran — SRS NFR-001
	// =========================================================================
	t.Run("200_Concurrent_Mixed_Reads", func(t *testing.T) {
		const totalReads = 200
		const workers = 25

		// Gunakan token aktif pasca-2FA dari admin, finance, director, dan token karyawan untuk variasi query
		adminTok := admin.cookie("hris_access")
		finTok := finC.cookie("hris_access")
		dirTok := dirC.cookie("hris_access")
		if adminTok == "" || finTok == "" || dirTok == "" {
			t.Fatal("cookie hris_access admin/finance/director kosong")
		}

		type readJob struct {
			path  string
			token string
		}
		endpoints := []readJob{
			{"/api/v1/employees?page=1&per_page=25", adminTok},
			{"/api/v1/reports/dashboard", dirTok},
			{"/api/v1/reports/hr", adminTok},
			{"/api/v1/reports/payroll", finTok},
			{"/api/v1/system/audit-logs?page=1&per_page=25", adminTok},
			{"/api/v1/payroll/payslips", seeded[0].token},
			{"/api/v1/attendance/today", seeded[1].token},
			{"/api/v1/employees/me", seeded[2].token},
		}
		jobs := make(chan readJob, totalReads)
		for i := range totalReads {
			j := endpoints[i%len(endpoints)]
			if strings.HasPrefix(j.path, "/api/v1/payroll/payslips") || strings.HasPrefix(j.path, "/api/v1/attendance/today") || j.path == "/api/v1/employees/me" {
				j.token = seeded[i%totalEmployees].token
			}
			jobs <- j
		}
		close(jobs)

		httpCli := &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        50,
				MaxIdleConnsPerHost: 50,
			},
		}
		var (
			mu        sync.Mutex
			latencies = make([]time.Duration, 0, totalReads)
			failed    atomic.Int64
		)
		startAll := time.Now()
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				for j := range jobs {
					st := time.Now()
					req, _ := http.NewRequest("GET", ts.URL+j.path, nil)
					req.AddCookie(&http.Cookie{Name: "hris_access", Value: j.token})
					resp, err := httpCli.Do(req)
					dur := time.Since(st)
					if err != nil {
						failed.Add(1)
						continue
					}
					body, _ := io.ReadAll(resp.Body)
					resp.Body.Close()
					if resp.StatusCode != http.StatusOK {
						var tmp map[string]any
						_ = json.Unmarshal(body, &tmp)
						failed.Add(1)
						continue
					}
					mu.Lock()
					latencies = append(latencies, dur)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		totalDur := time.Since(startAll)
		p50, p95, p99, maxLat := percentiles(latencies)
		t.Logf("[LOAD MIXED READS 200] total=%v rps=%.1f failed=%d | P50=%v P95=%v P99=%v Max=%v",
			totalDur.Round(time.Millisecond), float64(totalReads)/totalDur.Seconds(), failed.Load(),
			p50.Round(time.Millisecond), p95.Round(time.Millisecond), p99.Round(time.Millisecond), maxLat.Round(time.Millisecond))

		if failed.Load() > 0 {
			t.Fatalf("terdapat %d request read gagal", failed.Load())
		}
		if p95 > 500*time.Millisecond {
			t.Fatalf("P95 mixed reads %v melampaui target SRS NFR-001 (< 500 ms)", p95)
		}
	})
}

func percentiles(samples []time.Duration) (p50, p95, p99, maxVal time.Duration) {
	if len(samples) == 0 {
		return 0, 0, 0, 0
	}
	cp := slices.Clone(samples)
	slices.Sort(cp)
	pick := func(q float64) time.Duration {
		idx := max(0, min(int(math.Ceil(q*float64(len(cp))))-1, len(cp)-1))
		return cp[idx]
	}
	return pick(0.50), pick(0.95), pick(0.99), cp[len(cp)-1]
}
