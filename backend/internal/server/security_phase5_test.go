package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/xuri/excelize/v2"

	"hris/internal/audit"
	"hris/internal/config"
	"hris/internal/rbac"
	"hris/internal/security"
	"hris/internal/security/rotate"
	"hris/internal/server"
	"hris/internal/store"
	"hris/migrations"
)

type phase5Env struct {
	pool     *pgxpool.Pool
	cfg      *config.Config
	app      *server.App
	ts       *httptest.Server
	objStore *memObjectStore
	keyV1    []byte
	blindKey []byte
}

func setupPhase5Env(t *testing.T) *phase5Env {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL untuk menjalankan suite keamanan & UU PDP Fase 5")
	}
	if !strings.Contains(strings.ToLower(dsn), "test") {
		t.Fatalf("TEST_DATABASE_URL harus mengarah ke database test: %s", dsn)
	}
	ctx := context.Background()
	pool, err := store.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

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
	keyV1 := bytes.Repeat([]byte{0x11}, 32)
	blindKey := bytes.Repeat([]byte{0x77}, 32)
	t.Setenv("JWT_SECRET", strings.Repeat("s", 48))
	t.Setenv("ENCRYPTION_KEYS", "1:"+base64.StdEncoding.EncodeToString(keyV1))
	t.Setenv("BLIND_INDEX_KEY", base64.StdEncoding.EncodeToString(blindKey))
	t.Setenv("SMTP_ADDR", sink.addr)
	t.Setenv("BOOTSTRAP_ADMIN_EMAIL", "root5@example.com")
	t.Setenv("BOOTSTRAP_ADMIN_PASSWORD", "RootPassw0rd!5")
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
	t.Cleanup(app.Close)
	if err := app.Auth.BootstrapSuperAdmin(ctx); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(app.Handler)
	t.Cleanup(ts.Close)

	return &phase5Env{
		pool:     pool,
		cfg:      cfg,
		app:      app,
		ts:       ts,
		objStore: objStore,
		keyV1:    keyV1,
		blindKey: blindKey,
	}
}

func loginFullAdmin(t *testing.T, baseURL string) *client {
	t.Helper()
	c := newClient(t, baseURL)
	c.do("POST", "/auth/login", mustJSON(t, map[string]any{
		"email": "root5@example.com", "password": "RootPassw0rd!5",
	})).expect(t, 200)
	s := c.do("POST", "/auth/2fa/setup", "")
	s.expect(t, 200)
	c.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{
		"code": totpCodeNow(t, s.str("data.secret")),
	})).expect(t, 200)
	return c
}

// TestPhase5SecurityOWASP menguji kontrol keamanan OWASP Top 10, isolasi RBAC lintas-peran,
// kriptografi AES-256-GCM + AAD, injeksi SQL/CSV, CSRF, sesi/bruteforce, dan integritas unggahan.
func TestPhase5SecurityOWASP(t *testing.T) {
	env := setupPhase5Env(t)
	ctx := context.Background()
	admin := loginFullAdmin(t, env.ts.URL)

	// 1. Probes operasional (/livez, /readyz, /healthz, /system/health RBAC)
	anon := newClient(t, env.ts.URL)
	anon.do("GET", "/livez", "").expect(t, 200)
	anon.do("GET", "/readyz", "").expect(t, 200)
	anon.do("GET", "/healthz", "").expect(t, 200)
	anon.do("GET", "/system/health", "").expect(t, 401)
	sysHealth := admin.do("GET", "/system/health", "")
	sysHealth.expect(t, 200)
	if sysHealth.str("data.status") != "ok" {
		t.Fatalf("system health status = %q, ingin ok", sysHealth.str("data.status"))
	}

	// Setup master organisasi & role map
	deptRes := admin.do("POST", "/org/departments", mustJSON(t, map[string]any{"code": "SEC", "name": "Security Ops"}))
	deptRes.expect(t, 201)
	deptID := deptRes.str("data.id")
	posRes := admin.do("POST", "/org/positions", mustJSON(t, map[string]any{"code": "ENG", "title": "Engineer", "grade_level": "IC2"}))
	posRes.expect(t, 201)
	posID := posRes.str("data.id")
	offRes := admin.do("POST", "/org/office-locations", mustJSON(t, map[string]any{
		"code": "JKT5", "name": "Jakarta HQ", "address": "Sudirman",
		"latitude": -6.2088, "longitude": 106.8456, "geofence_radius_meters": 150, "timezone": "Asia/Jakarta",
	}))
	offRes.expect(t, 201)
	offID := offRes.str("data.id")

	rolesRes := admin.do("GET", "/system/roles", "")
	rolesRes.expect(t, 200)
	roleID := func(code string) string {
		for _, item := range rolesRes.list("data") {
			m := item.(map[string]any)
			if m["code"] == code {
				return m["id"].(string)
			}
		}
		t.Fatalf("role %s tidak ditemukan", code)
		return ""
	}

	createAccount := func(email, name, roleCode, nik string, managerID *string, with2FA bool) (*client, string) {
		payload := map[string]any{
			"full_name": name, "email": email, "role_id": roleID(roleCode),
			"department_id": deptID, "position_id": posID, "office_location_id": offID,
			"employment_type": "PERMANENT", "employment_status": "ACTIVE", "join_date": "2024-01-10",
		}
		if nik != "" {
			payload["national_id"] = nik
		}
		if managerID != nil {
			payload["manager_id"] = *managerID
		}
		res := admin.do("POST", "/employees", mustJSON(t, payload))
		res.expect(t, 201)
		empID := res.str("data.employee.id")
		if _, err := env.pool.Exec(ctx,
			`UPDATE users SET status = 'ACTIVE', password_hash = (SELECT password_hash FROM users WHERE email = 'root5@example.com'), totp_enabled = false WHERE email = $1`,
			email); err != nil {
			t.Fatal(err)
		}
		c := newClient(t, env.ts.URL)
		c.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": email, "password": "RootPassw0rd!5"})).expect(t, 200)
		if with2FA {
			s := c.do("POST", "/auth/2fa/setup", "")
			s.expect(t, 200)
			c.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, s.str("data.secret"))})).expect(t, 200)
		}
		return c, empID
	}

	hrC, _ := createAccount("hr5@example.com", "Rina HR", "HR", "3171010101010001", nil, true)
	finC, _ := createAccount("fin5@example.com", "Bima Finance", "FINANCE", "3171010101010002", nil, true)
	dirC, _ := createAccount("dir5@example.com", "Darma Director", "DIRECTOR", "3171010101010003", nil, true)
	mgrAC, mgrAID := createAccount("mgra5@example.com", "Manager Alpha", "MANAGER", "3171010101010004", nil, false)
	mgrBC, mgrBID := createAccount("mgrb5@example.com", "Manager Beta", "MANAGER", "3171010101010005", nil, false)
	empAC, empAID := createAccount("empa5@example.com", "=CMD|' /C calc'!A0", "EMPLOYEE", "3171010101010006", &mgrAID, false)
	empBC, empBID := createAccount("empb5@example.com", "Dewi Beta", "EMPLOYEE", "3171010101010007", &mgrBID, false)

	// Isi rekening bank identik untuk empA & empB guna uji nonce acak AES-256-GCM + AAD transplant.
	for _, eid := range []string{empAID, empBID} {
		admin.do("PUT", "/employees/"+eid+"/bank-tax", mustJSON(t, map[string]any{
			"bank_name": "BCA", "bank_code": "014", "account_number": "9988776655",
			"account_holder_name": "Pemilik Rekening", "npwp": "123456789012345",
			"ptkp_status": "TK/0", "tax_method": "GROSS",
			"bpjs_kesehatan_no": "0001234567890", "bpjs_ketenagakerjaan_no": "110022334455",
		})).expect(t, 200)
	}

	// 2. A01 Broken Access Control & Cross-Role Isolation
	hrC.do("GET", "/system/health", "").expect(t, 403)
	finC.do("GET", "/system/health", "").expect(t, 403)
	empAC.do("GET", "/system/health", "").expect(t, 403)

	// Cross-Manager isolation: Manager A tidak boleh melihat bawahan Manager B.
	mgrAC.do("GET", "/employees/"+empAID, "").expect(t, 200)
	mgrAC.do("GET", "/employees/"+empBID, "").expect(t, 404)
	mgrBC.do("GET", "/employees/"+empAID, "").expect(t, 404)

	// Cross-Employee IDOR
	empAC.do("GET", "/employees/"+empBID, "").expect(t, 404)
	empAC.do("GET", "/employees/"+empBID+"/bank-tax", "").expect(t, 404)
	empAC.do("GET", "/employees/"+empBID+"/pdp-export", "").expect(t, 403)

	// PDP Export SoD: Finance, Manager, dan Director tidak boleh mengekspor data pribadi karyawan lain;
	// HR boleh mengekspor tetapi financial_amounts_included wajib false.
	finC.do("GET", "/employees/"+empAID+"/pdp-export", "").expect(t, 403)
	mgrAC.do("GET", "/employees/"+empAID+"/pdp-export", "").expect(t, 403)
	dirC.do("GET", "/employees/"+empAID+"/pdp-export", "").expect(t, 403)
	hrPDP := hrC.do("GET", "/employees/"+empAID+"/pdp-export", "")
	hrPDP.expect(t, 200)
	if finInc, _ := hrPDP.body["data"].(map[string]any)["financial_amounts_included"].(bool); finInc {
		t.Fatal("HR tidak boleh menerima nominal finansial payroll melalui jalur PDP export karyawan lain")
	}

	// 3. A02 Cryptographic Failures: cek langsung ciphertext DB (tidak ada plaintext, nonce unik, AAD transplant ditolak)
	var accA, accB, nikA, npwpA []byte
	if err := env.pool.QueryRow(ctx, `SELECT account_number_enc FROM employee_bank_accounts WHERE employee_id = $1`, empAID).Scan(&accA); err != nil {
		t.Fatal(err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT account_number_enc FROM employee_bank_accounts WHERE employee_id = $1`, empBID).Scan(&accB); err != nil {
		t.Fatal(err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT national_id_enc FROM employees WHERE id = $1`, empAID).Scan(&nikA); err != nil {
		t.Fatal(err)
	}
	if err := env.pool.QueryRow(ctx, `SELECT npwp_enc FROM employee_tax_profiles WHERE employee_id = $1`, empAID).Scan(&npwpA); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(accA, []byte("9988776655")) || bytes.Contains(nikA, []byte("3171010101010006")) || bytes.Contains(npwpA, []byte("123456789012345")) {
		t.Fatal("PII tidak boleh tersimpan dalam bentuk plaintext di database")
	}
	if bytes.Equal(accA, accB) {
		t.Fatal("dua ciphertext AES-256-GCM dengan plaintext sama wajib memiliki nonce acak yang berbeda")
	}
	// AAD transplant attack: coba dekripsi ciphertext empA menggunakan AAD milik empB.
	ciph, err := security.NewCipherWithBlindKey(map[byte][]byte{1: env.keyV1}, 1, env.blindKey)
	if err != nil {
		t.Fatal(err)
	}
	empBUUID := uuid.MustParse(empBID)
	if _, err := ciph.Decrypt(accA, security.AAD(empBUUID, "bank_account")); err == nil {
		t.Fatal("serangan transplantasi ciphertext antar-karyawan wajib ditolak oleh validasi AAD")
	}

	// 4. A03 Injection: SQLi & CSV Formula Injection
	sqliRes := admin.do("GET", "/employees?q=%27%20OR%20%271%27=%271", "")
	sqliRes.expect(t, 200)
	if items := sqliRes.list("data"); len(items) != 0 {
		t.Fatalf("payload SQLi tidak boleh mengembalikan baris acak, dapat %d baris", len(items))
	}
	admin.do("POST", "/employees/search", mustJSON(t, map[string]any{"q": "'; DROP TABLE employees; --"})).expect(t, 200)
	// Pastikan tabel employees tetap utuh pasca percobaan SQLi
	admin.do("GET", "/employees/"+empAID, "").expect(t, 200)

	xlsxExport := admin.do("GET", "/employees/export?format=xlsx", "")
	xlsxExport.expect(t, 200)
	xf, err := excelize.OpenReader(strings.NewReader(xlsxExport.raw))
	if err != nil {
		t.Fatalf("gagal membuka XLSX export karyawan: %v", err)
	}
	defer xf.Close()
	rows, err := xf.GetRows(xf.GetSheetName(0))
	if err != nil {
		t.Fatalf("gagal membaca baris XLSX: %v", err)
	}
	foundNeutralized := false
	for _, row := range rows {
		for _, cell := range row {
			if strings.HasPrefix(cell, "=CMD|") {
				t.Fatalf("CSV/Excel formula injection belum dinetralkan pada export karyawan: %q", cell)
			}
			if strings.HasPrefix(cell, "'=CMD|") {
				foundNeutralized = true
			}
		}
	}
	if !foundNeutralized {
		t.Fatalf("nama karyawan dengan awalan '=' wajib dinetralkan dengan tanda petik tunggal pada XLSX")
	}

	// 5. A05 Security Headers, CSRF OriginCheck, DisallowUnknownFields & Payload Size Cap
	rawReq, _ := http.NewRequest("GET", env.ts.URL+"/api/v1/livez", nil)
	rawResp, err := http.DefaultClient.Do(rawReq)
	if err != nil {
		t.Fatal(err)
	}
	rawResp.Body.Close()
	if rawResp.Header.Get("X-Content-Type-Options") != "nosniff" || rawResp.Header.Get("X-Frame-Options") != "DENY" {
		t.Fatalf("header keamanan hilang: %+v", rawResp.Header)
	}

	// CSRF cross-origin rejection
	csrfReq, _ := http.NewRequest("POST", env.ts.URL+"/api/v1/org/departments", strings.NewReader(`{"code":"EVIL","name":"Evil"}`))
	csrfReq.Header.Set("Content-Type", "application/json")
	csrfReq.Header.Set("Origin", "https://evil.attacker")
	csrfResp, err := admin.hc.Do(csrfReq)
	if err != nil {
		t.Fatal(err)
	}
	csrfResp.Body.Close()
	if csrfResp.StatusCode != http.StatusForbidden {
		t.Fatalf("request lintas-origin wajib ditolak 403, dapat %d", csrfResp.StatusCode)
	}

	// Unknown JSON field rejection
	admin.do("POST", "/org/departments", `{"code":"UNK","name":"Test","is_super_admin":true}`).expect(t, 400)

	// Payload > 1 MB ditolak
	huge := `{"code":"BIG","name":"` + strings.Repeat("A", (1<<20)+512) + `"}`
	hugeRes := admin.do("POST", "/org/departments", huge)
	if hugeRes.status != http.StatusRequestEntityTooLarge && hugeRes.status != http.StatusBadRequest {
		t.Fatalf("payload > 1MB wajib ditolak 413/400, dapat %d", hugeRes.status)
	}

	// 6. A07 Auth & Session: StagePending2FA, Refresh Token Reuse, dan Brute-Force Lockout
	pendingC := newClient(t, env.ts.URL)
	pendingC.do("POST", "/auth/login", mustJSON(t, map[string]any{
		"email": "hr5@example.com", "password": "RootPassw0rd!5",
	})).expect(t, 200) // hr5 punya 2FA aktif -> cookie masih StagePending2FA
	pendingC.do("GET", "/employees", "").expect(t, 401)
	pendingC.do("GET", "/employees/me/pdp-export", "").expect(t, 401)

	// Refresh token reuse detection
	rtOld := empBC.cookie("hris_refresh")
	if rtOld == "" {
		t.Fatal("cookie hris_refresh harus ada setelah login")
	}
	empBC.do("POST", "/auth/refresh", "").expect(t, 200)
	rtNew := empBC.cookie("hris_refresh")
	if rtNew == "" || rtNew == rtOld {
		t.Fatal("refresh token wajib dirotasi")
	}
	// Replay token lama -> harus mencabut seluruh family & mencatat audit HIGH
	empBC.setCookie("hris_refresh", rtOld)
	empBC.do("POST", "/auth/refresh", "").expect(t, 401)
	empBC.setCookie("hris_refresh", rtNew)
	empBC.do("POST", "/auth/refresh", "").expect(t, 401)

	var reuseCount int
	if err := env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs WHERE action = 'REFRESH_TOKEN_REUSE_DETECTED' AND severity = 'HIGH'`).Scan(&reuseCount); err != nil {
		t.Fatal(err)
	}
	if reuseCount == 0 {
		t.Fatal("event REFRESH_TOKEN_REUSE_DETECTED wajib tercatat di audit_logs")
	}

	// 5x failed login -> account locked
	bfC := newClient(t, env.ts.URL)
	for range 5 {
		res := bfC.do("POST", "/auth/login", mustJSON(t, map[string]any{
			"email": "empa5@example.com", "password": "WrongPassword!123",
		}))
		if res.status != http.StatusUnauthorized && res.status != http.StatusLocked && res.status != http.StatusTooManyRequests {
			t.Fatalf("status gagal login tak terduga: %d", res.status)
		}
	}
	lockedRes := bfC.do("POST", "/auth/login", mustJSON(t, map[string]any{
		"email": "empa5@example.com", "password": "RootPassw0rd!5",
	}))
	if lockedRes.status != http.StatusLocked && lockedRes.status != http.StatusTooManyRequests {
		t.Fatalf("percobaan ke-6 setelah 5x gagal login wajib ditolak (423/429), dapat %d", lockedRes.status)
	}

	// 7. A08 File Upload Integrity: fake PDF berisi HTML/script dengan nama path traversal ditolak
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("document_type", "KTP")
	fw, _ := mw.CreateFormFile("file", "../../evil.pdf")
	_, _ = io.WriteString(fw, "<html><body><script>alert('xss')</script></body></html>")
	_ = mw.Close()

	upReq, _ := http.NewRequest("POST", env.ts.URL+"/api/v1/employees/"+empAID+"/documents", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Origin", "http://app.test")
	upResp, err := admin.hc.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusBadRequest && upResp.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("unggah file HTML berkedok PDF wajib ditolak 400/422, dapat %d", upResp.StatusCode)
	}
}

// TestPhase5PDPAndKeyRotation menguji end-to-end:
// 1. Ekspor Data Pribadi UU PDP (/employees/me/pdp-export) + audit log HIGH
// 2. Rotasi kunci enkripsi zero-downtime v1 -> v2 (dry-run + execute + verifikasi dekripsi v2-only + idempotensi)
// 3. Anonimisasi PII pasca-retensi (/employees/{id}/anonymize) sambil menjaga immutability payroll_records.
func TestPhase5PDPAndKeyRotation(t *testing.T) {
	env := setupPhase5Env(t)
	ctx := context.Background()
	admin := loginFullAdmin(t, env.ts.URL)

	deptRes := admin.do("POST", "/org/departments", mustJSON(t, map[string]any{"code": "PDP", "name": "Compliance"}))
	deptRes.expect(t, 201)
	deptID := deptRes.str("data.id")
	posRes := admin.do("POST", "/org/positions", mustJSON(t, map[string]any{"code": "ANA", "title": "Analyst", "grade_level": "IC2"}))
	posRes.expect(t, 201)
	posID := posRes.str("data.id")
	offRes := admin.do("POST", "/org/office-locations", mustJSON(t, map[string]any{
		"code": "JKT6", "name": "HQ PDP", "address": "Jakarta",
		"latitude": -6.2088, "longitude": 106.8456, "geofence_radius_meters": 200, "timezone": "Asia/Jakarta",
	}))
	offRes.expect(t, 201)
	offID := offRes.str("data.id")

	rolesRes := admin.do("GET", "/system/roles", "")
	rolesRes.expect(t, 200)
	var empRoleID, hrRoleID string
	for _, item := range rolesRes.list("data") {
		m := item.(map[string]any)
		switch m["code"] {
		case "EMPLOYEE":
			empRoleID = m["id"].(string)
		case "HR":
			hrRoleID = m["id"].(string)
		}
	}

	// Buat karyawan & HR
	empRes := admin.do("POST", "/employees", mustJSON(t, map[string]any{
		"full_name": "Sari Subjek Data", "email": "sari.pdp@example.com", "role_id": empRoleID,
		"national_id": "3174012345678901", "phone_number": "081234567890",
		"department_id": deptID, "position_id": posID, "office_location_id": offID,
		"employment_type": "PERMANENT", "employment_status": "ACTIVE", "join_date": "2023-05-01",
	}))
	empRes.expect(t, 201)
	empID := empRes.str("data.employee.id")
	empCode := empRes.str("data.employee.employee_code")

	admin.do("PUT", "/employees/"+empID+"/bank-tax", mustJSON(t, map[string]any{
		"bank_name": "Mandiri", "bank_code": "008", "account_number": "1230009876543",
		"account_holder_name": "Sari Subjek Data", "npwp": "098765432109876",
		"ptkp_status": "TK/0", "tax_method": "GROSS",
		"bpjs_kesehatan_no": "0009876543210", "bpjs_ketenagakerjaan_no": "998877665544",
	})).expect(t, 200)

	// Unggah 1 dokumen PDF valid untuk diuji pembersihan saat anonimisasi
	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("document_type", "KTP")
	fw, _ := mw.CreateFormFile("file", "ktp-sari.pdf")
	_, _ = io.WriteString(fw, "%PDF-1.4\n1 0 obj\n<<>>\nendobj\ntrailer\n<<>>\n%%EOF\n")
	_ = mw.Close()
	upReq, _ := http.NewRequest("POST", env.ts.URL+"/api/v1/employees/"+empID+"/documents", &mpBuf)
	upReq.Header.Set("Content-Type", mw.FormDataContentType())
	upReq.Header.Set("Origin", "http://app.test")
	upResp, err := admin.hc.Do(upReq)
	if err != nil {
		t.Fatal(err)
	}
	upResp.Body.Close()
	if upResp.StatusCode != http.StatusCreated {
		t.Fatalf("upload dokumen PDF valid gagal: %d", upResp.StatusCode)
	}

	// Aktifkan login Sari & HR
	if _, err := env.pool.Exec(ctx, `UPDATE users SET status='ACTIVE', password_hash=(SELECT password_hash FROM users WHERE email='root5@example.com'), totp_enabled=false WHERE email='sari.pdp@example.com'`); err != nil {
		t.Fatal(err)
	}
	sariC := newClient(t, env.ts.URL)
	sariC.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": "sari.pdp@example.com", "password": "RootPassw0rd!5"})).expect(t, 200)

	admin.do("POST", "/employees", mustJSON(t, map[string]any{
		"full_name": "HR Staff", "email": "hr.pdp@example.com", "role_id": hrRoleID,
		"department_id": deptID, "position_id": posID, "office_location_id": offID,
		"employment_type": "PERMANENT", "employment_status": "ACTIVE", "join_date": "2023-01-01",
	})).expect(t, 201)
	if _, err := env.pool.Exec(ctx, `UPDATE users SET status='ACTIVE', password_hash=(SELECT password_hash FROM users WHERE email='root5@example.com'), totp_enabled=false WHERE email='hr.pdp@example.com'`); err != nil {
		t.Fatal(err)
	}
	hrC := newClient(t, env.ts.URL)
	hrC.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": "hr.pdp@example.com", "password": "RootPassw0rd!5"})).expect(t, 200)
	sHR := hrC.do("POST", "/auth/2fa/setup", "")
	sHR.expect(t, 200)
	hrC.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sHR.str("data.secret"))})).expect(t, 200)

	// 1. Uji UU PDP Self-Export (termasuk ?download=true & Cache-Control: no-store)
	pdpReq, _ := http.NewRequest("GET", env.ts.URL+"/api/v1/employees/me/pdp-export?download=true", nil)
	pdpResp, err := sariC.hc.Do(pdpReq)
	if err != nil {
		t.Fatal(err)
	}
	pdpBytes, _ := io.ReadAll(pdpResp.Body)
	pdpResp.Body.Close()
	if pdpResp.StatusCode != http.StatusOK {
		t.Fatalf("me/pdp-export gagal: %d %s", pdpResp.StatusCode, string(pdpBytes))
	}
	if pdpResp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("pdp-export wajib Cache-Control: no-store, dapat %q", pdpResp.Header.Get("Cache-Control"))
	}
	var exported map[string]any
	if err := json.Unmarshal(pdpBytes, &exported); err != nil {
		t.Fatalf("JSON pdp-export tidak valid: %v", err)
	}
	profileMap := exported["profile"].(map[string]any)
	if profileMap["national_id"] != "3174012345678901" {
		t.Fatalf("NIK pada PDP export tidak sesuai: %v", profileMap["national_id"])
	}
	if finInc, _ := exported["financial_amounts_included"].(bool); !finInc {
		t.Fatal("self PDP export wajib menyertakan nominal finansial milik sendiri")
	}

	// 2. Uji Zero-Downtime Key Rotation (v1 -> v2) pada seluruh 6 kolom terenkripsi
	keyV2 := bytes.Repeat([]byte{0x22}, 32)
	cipherBoth, err := security.NewCipherWithBlindKey(map[byte][]byte{1: env.keyV1, 2: keyV2}, 2, env.blindKey)
	if err != nil {
		t.Fatal(err)
	}
	dryStats, err := rotate.Run(ctx, env.pool, cipherBoth, audit.NewLogger(), rotate.Options{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if dryStats.EmployeesRotated < 1 || dryStats.BankAccountsRotate < 1 || dryStats.TaxProfilesRotate < 1 || dryStats.UsersRotated < 2 {
		t.Fatalf("dry-run rotasi kunci tidak menemukan seluruh baris v1: %+v", dryStats)
	}
	// Pastikan dry-run tidak mengubah ciphertext di DB
	var nikBefore []byte
	_ = env.pool.QueryRow(ctx, `SELECT national_id_enc FROM employees WHERE id = $1`, empID).Scan(&nikBefore)
	if nikBefore[0] != 1 {
		t.Fatalf("dry-run tidak boleh mengubah versi kunci, dapat %d", nikBefore[0])
	}

	execStats, err := rotate.Run(ctx, env.pool, cipherBoth, audit.NewLogger(), rotate.Options{DryRun: false})
	if err != nil {
		t.Fatal(err)
	}
	if execStats.TotalRotated() != dryStats.TotalRotated() {
		t.Fatalf("jumlah baris terotasi (%d) tidak cocok dry-run (%d)", execStats.TotalRotated(), dryStats.TotalRotated())
	}
	// Idempotensi: eksekusi kedua tidak boleh merotasi baris lagi
	secondStats, err := rotate.Run(ctx, env.pool, cipherBoth, audit.NewLogger(), rotate.Options{DryRun: false})
	if err != nil || secondStats.TotalRotated() != 0 {
		t.Fatalf("rotasi kedua harus no-op, dapat stats=%+v err=%v", secondStats, err)
	}

	// Verifikasi kunci v1 bisa dicabut penuh: cipher v2-only mampu mendekripsi semua kolom & blind index tetap cocok!
	cipherV2Only, err := security.NewCipherWithBlindKey(map[byte][]byte{2: keyV2}, 2, env.blindKey)
	if err != nil {
		t.Fatal(err)
	}
	empUUID := uuid.MustParse(empID)
	var nikEnc, accEnc, npwpEnc, kesEnc, ketEnc, totpEnc []byte
	var hrUserID uuid.UUID
	var nikHash string
	_ = env.pool.QueryRow(ctx, `SELECT national_id_enc, national_id_hash FROM employees WHERE id = $1`, empID).Scan(&nikEnc, &nikHash)
	_ = env.pool.QueryRow(ctx, `SELECT account_number_enc FROM employee_bank_accounts WHERE employee_id = $1`, empID).Scan(&accEnc)
	_ = env.pool.QueryRow(ctx, `SELECT npwp_enc, bpjs_kesehatan_no_enc, bpjs_ketenagakerjaan_no_enc FROM employee_tax_profiles WHERE employee_id = $1`, empID).Scan(&npwpEnc, &kesEnc, &ketEnc)
	_ = env.pool.QueryRow(ctx, `SELECT id, totp_secret_enc FROM users WHERE email = 'hr.pdp@example.com'`).Scan(&hrUserID, &totpEnc)

	for _, chk := range []struct {
		name string
		enc  []byte
		aad  []byte
		want string
	}{
		{"nik", nikEnc, security.AAD(empUUID, "national_id"), "3174012345678901"},
		{"bank", accEnc, security.AAD(empUUID, "bank_account"), "1230009876543"},
		{"npwp", npwpEnc, security.AAD(empUUID, "npwp"), "098765432109876"},
		{"bpjs_kes", kesEnc, security.AAD(empUUID, "bpjs_kes"), "0009876543210"},
		{"bpjs_ket", ketEnc, security.AAD(empUUID, "bpjs_ket"), "998877665544"},
	} {
		if len(chk.enc) == 0 || chk.enc[0] != 2 {
			t.Fatalf("kolom %s tidak memakai versi kunci 2 pasca rotasi", chk.name)
		}
		pt, err := cipherV2Only.Decrypt(chk.enc, chk.aad)
		if err != nil || string(pt) != chk.want {
			t.Fatalf("dekripsi v2-only %s gagal: got %q err %v", chk.name, string(pt), err)
		}
	}
	if _, err := cipherV2Only.Decrypt(totpEnc, hrUserID[:]); err != nil {
		t.Fatalf("dekripsi v2-only totp_secret_enc gagal: %v", err)
	}
	if cipherV2Only.BlindIndex("3174012345678901") != nikHash {
		t.Fatal("blind index NIK berubah pasca rotasi kunci (padahal BLIND_INDEX_KEY terpisah)")
	}

	// 3. Uji UU PDP PII Anonymization
	// HR bukan Super Admin -> 403
	hrC.do("POST", "/employees/"+empID+"/anonymize", mustJSON(t, map[string]any{
		"reason": "Permintaan penghapusan subjek data yang sah", "override_tax_retention": true,
	})).expect(t, 403)

	// Karyawan masih ACTIVE -> 400 VALIDATION_ERROR
	admin.do("POST", "/employees/"+empID+"/anonymize", mustJSON(t, map[string]any{
		"reason": "Permintaan penghapusan subjek data yang sah", "override_tax_retention": true,
	})).expect(t, 400)

	// Offboard Sari -> RESIGNED
	admin.do("PATCH", "/employees/"+empID+"/status", mustJSON(t, map[string]any{
		"status": "RESIGNED", "resign_date": time.Now().UTC().Format("2006-01-02"), "reason": "Mengundurkan diri",
	})).expect(t, 200)

	// Kurang dari 10 tahun tanpa override_tax_retention -> 400 VALIDATION_ERROR
	admin.do("POST", "/employees/"+empID+"/anonymize", mustJSON(t, map[string]any{
		"reason": "Permintaan penghapusan subjek data yang sah", "override_tax_retention": false,
	})).expect(t, 400)

	// Sukses dengan override_tax_retention: true + dasar hukum
	anonRes := admin.do("POST", "/employees/"+empID+"/anonymize", mustJSON(t, map[string]any{
		"reason": "Keputusan DPO No. PDP-2026-01 atas permohonan penghapusan subjek data", "override_tax_retention": true,
	}))
	anonRes.expect(t, 200)
	if anonRes.str("data.anonymized_full_name") != "Anonim ("+empCode+")" {
		t.Fatalf("nama anonim tidak sesuai: %q", anonRes.str("data.anonymized_full_name"))
	}

	// Pastikan seluruh PII benar-benar terhapus di DB & S3
	var fullName, phone, userStatus, disabledReason string
	var nikAfter []byte
	var bankRows, taxRows, activeDocs int
	_ = env.pool.QueryRow(ctx, `SELECT e.full_name, e.phone_number, e.national_id_enc, u.status, u.disabled_reason
		FROM employees e JOIN users u ON u.id = e.user_id WHERE e.id = $1`, empID).
		Scan(&fullName, &phone, &nikAfter, &userStatus, &disabledReason)
	_ = env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM employee_bank_accounts WHERE employee_id = $1`, empID).Scan(&bankRows)
	_ = env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM employee_tax_profiles WHERE employee_id = $1`, empID).Scan(&taxRows)
	_ = env.pool.QueryRow(ctx, `SELECT COUNT(*) FROM employee_documents WHERE employee_id = $1 AND deleted_at IS NULL`, empID).Scan(&activeDocs)

	if fullName != "Anonim ("+empCode+")" || phone != "" || len(nikAfter) != 0 || userStatus != "DISABLED" || disabledReason != "PDP_ANONYMIZED" {
		t.Fatalf("PII belum bersih total: name=%q phone=%q nikLen=%d status=%q reason=%q", fullName, phone, len(nikAfter), userStatus, disabledReason)
	}
	if bankRows != 0 || taxRows != 0 || activeDocs != 0 {
		t.Fatalf("data bank/tax/doc belum bersih: bank=%d tax=%d docs=%d", bankRows, taxRows, activeDocs)
	}
	if len(env.objStore.objects) != 0 {
		t.Fatalf("objek S3 dokumen privat seharusnya ikut terhapus, tersisa %d objek", len(env.objStore.objects))
	}

	// Repeat anonymize -> 409 ALREADY_ANONYMIZED
	admin.do("POST", "/employees/"+empID+"/anonymize", mustJSON(t, map[string]any{
		"reason": "Percobaan anonimisasi ulang untuk uji idempotensi", "override_tax_retention": true,
	})).expect(t, 409)
}
