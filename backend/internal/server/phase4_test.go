package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"hris/internal/config"
	"hris/internal/rbac"
	"hris/internal/server"
	"hris/internal/store"
	"hris/migrations"
)

// TestPhase4DoD memverifikasi seluruh DoD Fase 4 pada PostgreSQL 17 nyata:
// komponen & struktur gaji efektif -> kalkulasi batch (202) termasuk BPJS/PPh 21 TER ->
// verifikasi Finance -> Segregation of Duties -> approval Director -> locking permanen ->
// verifikasi trigger DB immutability (55000) -> slip gaji PDF + Pre-signed URL + IDOR guard ->
// export CSV transfer bank (dekripsi AES-256-GCM) -> adjustment rapel -> laporan HR & Payroll + dashboard.
func TestPhase4DoD(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL untuk menjalankan integration test Fase 4")
	}
	if !strings.Contains(strings.ToLower(dsn), "test") {
		t.Fatalf("TEST_DATABASE_URL harus mengarah ke database test: %s", dsn)
	}
	ctx := context.Background()
	pool, err := store.Connect(ctx, dsn)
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
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32))
	t.Setenv("JWT_SECRET", strings.Repeat("p", 40))
	t.Setenv("ENCRYPTION_KEYS", "1:"+key)
	t.Setenv("SMTP_ADDR", sink.addr)
	t.Setenv("BOOTSTRAP_ADMIN_EMAIL", "root4@example.com")
	t.Setenv("BOOTSTRAP_ADMIN_PASSWORD", "RootPassw0rd!x")
	t.Setenv("FRONTEND_URL", "http://app.test")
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

	// 1. Login Super Admin & setup 2FA
	admin := newClient(t, ts.URL)
	admin.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": "root4@example.com", "password": "RootPassw0rd!x"})).expect(t, 200)
	sAdm := admin.do("POST", "/auth/2fa/setup", "")
	sAdm.expect(t, 200)
	admin.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sAdm.str("data.secret"))})).expect(t, 200)

	// 2. Master Organisasi
	deptRes := admin.do("POST", "/org/departments", mustJSON(t, map[string]any{"code": "ENG4", "name": "Engineering"}))
	deptRes.expect(t, 201)
	deptID := deptRes.str("data.id")

	posRes := admin.do("POST", "/org/positions", mustJSON(t, map[string]any{"code": "SWE4", "title": "Engineer", "grade_level": "IC3"}))
	posRes.expect(t, 201)
	posID := posRes.str("data.id")

	offRes := admin.do("POST", "/org/office-locations", mustJSON(t, map[string]any{
		"code": "HQ4", "name": "Kantor Pusat", "address": "Sudirman", "latitude": -6.2088, "longitude": 106.8456, "geofence_radius_meters": 150, "timezone": "Asia/Jakarta",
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

	createEmp := func(email, name, rCode, ptkp, taxMethod, accNo string) (*client, string) {
		empResp := admin.do("POST", "/employees", mustJSON(t, map[string]any{
			"full_name": name, "email": email, "role_id": roleID(rCode),
			"department_id": deptID, "position_id": posID, "office_location_id": offID,
			"employment_type": "PERMANENT", "employment_status": "ACTIVE", "join_date": "2024-01-10",
		}))
		empResp.expect(t, 201)
		empID := empResp.str("data.employee.id")
		admin.do("PUT", "/employees/"+empID+"/bank-tax", mustJSON(t, map[string]any{
			"bank_name": "BCA", "bank_code": "014", "account_number": accNo,
			"account_holder_name": name, "ptkp_status": ptkp, "tax_method": taxMethod,
		})).expect(t, 200)

		if _, err := pool.Exec(ctx, `UPDATE users SET status = 'ACTIVE', password_hash = (SELECT password_hash FROM users WHERE email = 'root4@example.com'), totp_enabled = false WHERE email = $1`, email); err != nil {
			t.Fatal(err)
		}
		c := newClient(t, ts.URL)
		c.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": email, "password": "RootPassw0rd!x"})).expect(t, 200)
		return c, empID
	}

	hrC, _ := createEmp("hr4@example.com", "Nadia HR", "HR", "TK/0", "GROSS", "1234567890")
	sHR := hrC.do("POST", "/auth/2fa/setup", "")
	sHR.expect(t, 200)
	hrC.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sHR.str("data.secret"))})).expect(t, 200)

	finC, finEmpID := createEmp("fin4@example.com", "Dimas Finance", "FINANCE", "K/1", "GROSS", "2234567890")
	sFin := finC.do("POST", "/auth/2fa/setup", "")
	sFin.expect(t, 200)
	finC.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sFin.str("data.secret"))})).expect(t, 200)

	dirC, _ := createEmp("dir4@example.com", "Hendra Director", "DIRECTOR", "K/2", "GROSS_UP", "3234567890")
	sDir := dirC.do("POST", "/auth/2fa/setup", "")
	sDir.expect(t, 200)
	dirC.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sDir.str("data.secret"))})).expect(t, 200)

	empAC, empAID := createEmp("budi4@example.com", "Budi Santoso", "EMPLOYEE", "TK/0", "GROSS", "8899001122")
	empBC, empBID := createEmp("siti4@example.com", "Siti Rahma", "EMPLOYEE", "K/1", "GROSS_UP", "7766554433")

	// 3. Cek RBAC: HR (LIMITED) dapat baca komponen & struktur gaji, tapi dilarang akses daftar periode payroll (403)
	hrC.do("GET", "/payroll/components", "").expect(t, 200)
	hrC.do("GET", "/payroll/employees/structures", "").expect(t, 200)
	hrC.do("GET", "/payroll/periods", "").expect(t, 403)
	empAC.do("GET", "/payroll/periods", "").expect(t, 403)

	// 4. Finance melihat master komponen & menetapkan struktur gaji Budi (10jt) & Siti (12jt)
	compRes := finC.do("GET", "/payroll/components", "")
	compRes.expect(t, 200)
	var basicID, posCompID string
	for _, raw := range compRes.body["data"].([]any) {
		m := raw.(map[string]any)
		switch m["code"] {
		case "BASIC_SALARY":
			basicID = m["id"].(string)
		case "ALLOW_POSITION":
			posCompID = m["id"].(string)
		}
	}
	if basicID == "" {
		t.Fatalf("komponen seed BASIC_SALARY tidak ditemukan")
	}

	finC.do("PUT", "/payroll/employees/"+empAID+"/structure", mustJSON(t, map[string]any{
		"effective_start_date": "2026-01-01",
		"notes":                "Gaji awal Budi",
		"items": []map[string]any{
			{"component_id": basicID, "amount_or_rate": 9_000_000},
			{"component_id": posCompID, "amount_or_rate": 1_000_000},
		},
	})).expect(t, 200)

	finC.do("PUT", "/payroll/employees/"+empBID+"/structure", mustJSON(t, map[string]any{
		"effective_start_date": "2026-01-01",
		"notes":                "Gaji awal Siti",
		"items": []map[string]any{
			{"component_id": basicID, "amount_or_rate": 12_000_000},
		},
	})).expect(t, 200)

	// 4b. Anti-Self-Enrichment SoD: Finance tidak boleh mengubah struktur gajinya sendiri atau membuat rapel untuk dirinya sendiri (403)
	finC.do("PUT", "/payroll/employees/"+finEmpID+"/structure", mustJSON(t, map[string]any{
		"effective_start_date": "2026-01-01",
		"notes":                "Uji self enrichment",
		"items":                []map[string]any{{"component_id": basicID, "amount_or_rate": 50_000_000}},
	})).expect(t, 403)
	finC.do("POST", "/payroll/adjustments", mustJSON(t, map[string]any{
		"employee_id":     finEmpID,
		"adjustment_type": "ADDITION",
		"amount":          1_000_000,
		"reason":          "Self enrichment adjustment test",
	})).expect(t, 403)

	// 5. Buat Periode 2026-11 -> Jalankan Kalkulasi Batch (202 Accepted) -> Tunggu CALCULATED
	perRes := finC.do("POST", "/payroll/periods", mustJSON(t, map[string]any{
		"period_code": "2026-11",
		"notes":       "Uji paralel Fase 4",
	}))
	perRes.expect(t, 201)
	periodID := perRes.str("data.id")

	finC.do("POST", "/payroll/periods/"+periodID+"/calculate", "").expect(t, 202)

	var status string
	for range 40 {
		d := finC.do("GET", "/payroll/periods/"+periodID, "")
		d.expect(t, 200)
		status = d.str("data.period.status")
		if status == "CALCULATED" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if status != "CALCULATED" {
		t.Fatalf("kalkulasi batch tidak mencapai CALCULATED, status terakhir: %s", status)
	}

	recsRes := finC.do("GET", "/payroll/periods/"+periodID+"/records", "")
	recsRes.expect(t, 200)
	if len(recsRes.body["data"].([]any)) < 2 {
		t.Fatalf("harus ada minimal 2 payroll_records, dapat %+v", recsRes.body)
	}

	// 6. Alur Verifikasi Finance -> Tolak Finance Approve -> Director Approve -> Lock Permanen
	finC.do("POST", "/payroll/periods/"+periodID+"/verify", mustJSON(t, map[string]any{"notes": "Sudah dicek Finance"})).expect(t, 200)
	finC.do("POST", "/payroll/periods/"+periodID+"/approve", mustJSON(t, map[string]any{"decision": "APPROVED"})).expect(t, 403)
	dirC.do("POST", "/payroll/periods/"+periodID+"/approve", mustJSON(t, map[string]any{"decision": "APPROVED", "notes": "Disetujui Direktur"})).expect(t, 200)

	// Export Transfer Bank (CSV) harus berhasil pada status APPROVED & memuat nomor rekening terdekripsi!
	stBank, _, bodyBank := finC.doRaw("GET", "/payroll/periods/"+periodID+"/export?type=bank&bank_format=bca")
	if stBank != http.StatusOK || !strings.Contains(string(bodyBank), "8899001122") {
		t.Fatalf("export CSV bank gagal atau tidak memuat nomor rekening terdekripsi: status=%d body=%s", stBank, string(bodyBank))
	}
	stSumX, _, bodySumX := finC.doRaw("GET", "/payroll/periods/"+periodID+"/export?type=summary&format=xlsx")
	if stSumX != http.StatusOK || len(bodySumX) < 4 || string(bodySumX[:2]) != "PK" {
		t.Fatalf("export summary xlsx gagal: status=%d", stSumX)
	}
	stSumP, _, bodySumP := finC.doRaw("GET", "/payroll/periods/"+periodID+"/export?type=summary&format=pdf")
	if stSumP != http.StatusOK || len(bodySumP) < 5 || string(bodySumP[:5]) != "%PDF-" {
		t.Fatalf("export summary pdf gagal: status=%d", stSumP)
	}
	stTax, _, bodyTax := finC.doRaw("GET", "/payroll/periods/"+periodID+"/export?type=tax")
	if stTax != http.StatusOK || len(bodyTax) < 4 || string(bodyTax[:2]) != "PK" {
		t.Fatalf("export tax xlsx gagal: status=%d", stTax)
	}

	// Lock permanen!
	finC.do("POST", "/payroll/periods/"+periodID+"/lock", "").expect(t, 200)

	// 7. Verifikasi Trigger DB Immutability lengkap (0009 + 0010) langsung pada PostgreSQL!
	if _, err := pool.Exec(ctx, `UPDATE payroll_records SET net_take_home_pay = 1 WHERE payroll_period_id = $1`, periodID); err == nil {
		t.Fatalf("TRIGGER IMMUTABILITY GAGAL: UPDATE payroll_records terkunci seharusnya ditolak PostgreSQL")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM payroll_record_items WHERE payroll_record_id IN (SELECT id FROM payroll_records WHERE payroll_period_id = $1)`, periodID); err == nil {
		t.Fatalf("TRIGGER IMMUTABILITY GAGAL: DELETE payroll_record_items terkunci seharusnya ditolak PostgreSQL")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO payroll_records (payroll_period_id, employee_id) VALUES ($1, $2)`, periodID, finEmpID); err == nil {
		t.Fatalf("TRIGGER IMMUTABILITY GAGAL: INSERT payroll_records ke periode LOCKED seharusnya ditolak PostgreSQL")
	}
	if _, err := pool.Exec(ctx, `UPDATE payslips SET payslip_number = 'TAMPERED' WHERE payroll_period_id = $1`, periodID); err == nil {
		t.Fatalf("TRIGGER IMMUTABILITY GAGAL: UPDATE payslips seharusnya ditolak PostgreSQL")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM payslips WHERE payroll_period_id = $1`, periodID); err == nil {
		t.Fatalf("TRIGGER IMMUTABILITY GAGAL: DELETE payslips seharusnya ditolak PostgreSQL")
	}

	// 8. Slip Gaji PDF (Pre-signed URL + Stream) & Isolasi Scope SELF (Anti-IDOR)
	slipsA := empAC.do("GET", "/payroll/payslips?year=2026", "")
	slipsA.expect(t, 200)
	listA := slipsA.body["data"].([]any)
	if len(listA) != 1 {
		t.Fatalf("Budi harus melihat tepat 1 slip miliknya sendiri, dapat %d", len(listA))
	}
	slipAID := listA[0].(map[string]any)["id"].(string)

	// Pre-signed URL mode (karena objStore aktif)
	dlURL := empAC.do("GET", "/payroll/payslips/"+slipAID+"/download", "")
	dlURL.expect(t, 200)
	if !strings.Contains(dlURL.str("data.url"), "http://storage.local/presigned/") {
		t.Fatalf("Pre-signed URL slip gaji tidak valid: %s", dlURL.str("data.url"))
	}
	// Stream PDF langsung (?stream=1)
	stPDF, _, bodyPDF := empAC.doRaw("GET", "/payroll/payslips/"+slipAID+"/download?stream=1")
	if stPDF != http.StatusOK || len(bodyPDF) < 500 || string(bodyPDF[:5]) != "%PDF-" {
		t.Fatalf("unduh PDF slip gaji gagal: status=%d len=%d", stPDF, len(bodyPDF))
	}
	// Siti mencoba mengunduh slip gaji Budi -> wajib ditolak 403!
	empBC.do("GET", "/payroll/payslips/"+slipAID, "").expect(t, 403)
	empBC.do("GET", "/payroll/payslips/"+slipAID+"/download?stream=1", "").expect(t, 403)

	// 9. Adjustment / Rapel pasca-LOCKED masuk ke periode berikutnya (2026-12)
	adjRes := finC.do("POST", "/payroll/adjustments", mustJSON(t, map[string]any{
		"employee_id":         empAID,
		"reference_period_id": periodID,
		"adjustment_type":     "ADDITION",
		"is_taxable":          true,
		"amount":              500_000,
		"reason":              "Rapel tunjangan periode 2026-11",
	}))
	adjRes.expect(t, 201)
	adjID := adjRes.str("data.id")

	per2Res := finC.do("POST", "/payroll/periods", mustJSON(t, map[string]any{"period_code": "2026-12"}))
	per2Res.expect(t, 201)
	per2ID := per2Res.str("data.id")
	finC.do("POST", "/payroll/periods/"+per2ID+"/calculate", "").expect(t, 202)
	for range 40 {
		if finC.do("GET", "/payroll/periods/"+per2ID, "").str("data.period.status") == "CALCULATED" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	p2Detail := finC.do("GET", "/payroll/periods/"+per2ID, "")
	p2Detail.expect(t, 200)
	if p2Detail.body["data"].(map[string]any)["variance"] == nil {
		t.Fatalf("periode kedua harus menghitung variance terhadap periode sebelumnya")
	}

	// 9b. Verifikasi & Approve periode 2026-12 -> blokir pembatalan adjustment yang sedang dipakai -> uji anti-fraud ganti rekening pasca-approval (409)!
	finC.do("POST", "/payroll/periods/"+per2ID+"/verify", mustJSON(t, map[string]any{"notes": "Verifikasi Des"})).expect(t, 200)
	finC.do("PATCH", "/payroll/adjustments/"+adjID+"/cancel", "").expect(t, 409)
	dirC.do("POST", "/payroll/periods/"+per2ID+"/approve", mustJSON(t, map[string]any{"decision": "APPROVED"})).expect(t, 200)

	// Ganti rekening Budi setelah approval -> export CSV bank wajib ditolak 409 BANK_ACCOUNT_MISMATCH!
	admin.do("PUT", "/employees/"+empAID+"/bank-tax", mustJSON(t, map[string]any{
		"bank_name": "BCA", "bank_code": "014", "account_number": "9999888877",
		"account_holder_name": "Budi Santoso", "ptkp_status": "TK/0", "tax_method": "GROSS",
	})).expect(t, 200)
	finC.do("GET", "/payroll/periods/"+per2ID+"/export?type=bank&bank_format=bca", "").expect(t, 409)

	// Kembalikan rekening asli -> lock 2026-12 -> verifikasi trigger immutability APPLIED adjustment!
	admin.do("PUT", "/employees/"+empAID+"/bank-tax", mustJSON(t, map[string]any{
		"bank_name": "BCA", "bank_code": "014", "account_number": "8899001122",
		"account_holder_name": "Budi Santoso", "ptkp_status": "TK/0", "tax_method": "GROSS",
	})).expect(t, 200)
	finC.do("POST", "/payroll/periods/"+per2ID+"/lock", "").expect(t, 200)
	if _, err := pool.Exec(ctx, `UPDATE payroll_adjustments SET amount = 1 WHERE id = $1`, adjID); err == nil {
		t.Fatalf("TRIGGER IMMUTABILITY GAGAL: UPDATE payroll_adjustments APPLIED seharusnya ditolak PostgreSQL")
	}

	// Uji filter pencarian & pagination pada endpoint slip gaji (scope ALL)
	psAll := finC.do("GET", "/payroll/payslips?year=2026&q=Budi&per_page=1", "")
	psAll.expect(t, 200)
	if len(psAll.body["data"].([]any)) != 1 {
		t.Fatalf("pagination slip gaji per_page=1 harus mengembalikan 1 baris")
	}
	if meta := psAll.body["meta"].(map[string]any); meta["total_items"].(float64) < 2 {
		t.Fatalf("Budi harus punya 2 slip gaji (Nov & Des), meta=%+v", meta)
	}

	// 10. Laporan Strategis & Dashboard Berbasis Role + Isolasi Manager HRReport & UU PDP Audit Log
	mgrC, mgrEmpID := createEmp("mgr4@example.com", "Raka Manager", "MANAGER", "K/0", "GROSS", "5544332211")
	if _, err := pool.Exec(ctx, `UPDATE employee_employments SET manager_id = $1 WHERE employee_id = $2 AND is_current`, mgrEmpID, empAID); err != nil {
		t.Fatal(err)
	}
	mgrHR := mgrC.do("GET", "/reports/hr?year=2026", "")
	mgrHR.expect(t, 200)
	if got := mgrHR.body["data"].(map[string]any)["total_active"].(float64); got != 1 {
		t.Fatalf("Manager HRReport hanya boleh melihat 1 bawahan langsung (Budi), dapat %v", got)
	}

	// Verifikasi dashboard berbasis role (isolasi RBAC + kelengkapan metrik 6 peran)
	empDash := empAC.do("GET", "/reports/dashboard", "")
	empDash.expect(t, 200)
	empData := empDash.body["data"].(map[string]any)
	if empData["employee"] == nil || empData["admin"] != nil || empData["hr"] != nil || empData["payroll"] != nil || empData["director"] != nil || empData["manager"] != nil {
		t.Fatalf("EMPLOYEE dashboard harus hanya memuat bagian employee, dapat keys=%+v", empData)
	}
	if empData["employee"].(map[string]any)["latest_payslip"] == nil {
		t.Fatalf("EMPLOYEE dashboard harus memuat latest_payslip Budi")
	}

	mgrDash := mgrC.do("GET", "/reports/dashboard", "")
	mgrDash.expect(t, 200)
	mgrData := mgrDash.body["data"].(map[string]any)
	if mgrData["manager"] == nil || mgrData["employee"] == nil || mgrData["admin"] != nil || mgrData["hr"] != nil || mgrData["payroll"] != nil || mgrData["director"] != nil {
		t.Fatalf("MANAGER dashboard hanya boleh memuat manager+employee, dapat keys=%+v", mgrData)
	}
	if members := mgrData["manager"].(map[string]any)["team_members"].([]any); len(members) != 1 {
		t.Fatalf("MANAGER dashboard harus menampilkan 1 anggota tim (Budi), dapat %d", len(members))
	}

	hrDash := hrC.do("GET", "/reports/dashboard", "")
	hrDash.expect(t, 200)
	hrData := hrDash.body["data"].(map[string]any)
	if hrData["hr"] == nil || hrData["admin"] != nil || hrData["payroll"] != nil || hrData["director"] != nil {
		t.Fatalf("HR dashboard harus memuat hr tanpa admin/payroll/director, dapat keys=%+v", hrData)
	}
	if depts := hrData["hr"].(map[string]any)["department_headcount"].([]any); len(depts) == 0 {
		t.Fatalf("HR dashboard harus memuat komposisi departemen aktif")
	}

	finDash := finC.do("GET", "/reports/dashboard", "")
	finDash.expect(t, 200)
	finData := finDash.body["data"].(map[string]any)
	if finData["payroll"] == nil || finData["admin"] != nil || finData["hr"] != nil || finData["director"] != nil {
		t.Fatalf("FINANCE dashboard harus memuat payroll tanpa admin/hr/director, dapat keys=%+v", finData)
	}
	if trend := finData["payroll"].(map[string]any)["trend"].([]any); len(trend) < 2 {
		t.Fatalf("FINANCE dashboard harus memuat tren >=2 periode payroll, dapat %d", len(trend))
	}

	dirDash := dirC.do("GET", "/reports/dashboard", "")
	dirDash.expect(t, 200)
	dirData := dirDash.body["data"].(map[string]any)
	if dirData["director"] == nil || dirData["hr"] == nil || dirData["payroll"] == nil || dirData["admin"] != nil {
		t.Fatalf("DIRECTOR dashboard harus memuat director+hr+payroll tanpa admin, dapat keys=%+v", dirData)
	}

	admDash := admin.do("GET", "/reports/dashboard", "")
	admDash.expect(t, 200)
	admData := admDash.body["data"].(map[string]any)
	if admData["admin"] == nil {
		t.Fatalf("SUPER_ADMIN dashboard harus memuat bagian admin")
	}
	admCard := admData["admin"].(map[string]any)
	if admCard["total_users"].(float64) < 5 || admCard["total_roles"].(float64) < 6 {
		t.Fatalf("SUPER_ADMIN dashboard statistik user/role tidak lengkap: %+v", admCard)
	}
	if _, ok := admCard["recent_high_audits"].([]any); !ok {
		t.Fatalf("SUPER_ADMIN dashboard harus memuat recent_high_audits array")
	}

	hrC.do("GET", "/reports/hr?year=2026", "").expect(t, 200)
	hrC.do("GET", "/reports/payroll?year=2026", "").expect(t, 403)
	empAC.do("GET", "/reports/hr?year=2026", "").expect(t, 403)
	finC.do("GET", "/reports/payroll?year=2026", "").expect(t, 200)
	dirC.do("GET", "/reports/payroll?year=2026", "").expect(t, 200)

	stHRP, _, bodyHRP := dirC.doRaw("GET", "/reports/hr/export?year=2026&format=pdf")
	if stHRP != http.StatusOK || string(bodyHRP[:5]) != "%PDF-" {
		t.Fatalf("export HR PDF gagal: status=%d", stHRP)
	}
	stPayP, _, bodyPayP := finC.doRaw("GET", "/reports/payroll/export?year=2026&format=pdf")
	if stPayP != http.StatusOK || string(bodyPayP[:5]) != "%PDF-" {
		t.Fatalf("export Payroll PDF gagal: status=%d", stPayP)
	}

	// 11. Audit log mencatat PAYROLL_BANK_EXPORTED & HR (audit.read=LIMITED) dilarang melihat log payroll (UU PDP)!
	audBank := admin.do("GET", fmt.Sprintf("/system/audit-logs?action=PAYROLL_BANK_EXPORTED&entity_id=%s", periodID), "")
	audBank.expect(t, 200)
	if len(audBank.body["data"].([]any)) < 1 {
		t.Fatalf("audit PAYROLL_BANK_EXPORTED harus tercatat")
	}
	hrAudBank := hrC.do("GET", "/system/audit-logs?action=PAYROLL_BANK_EXPORTED", "")
	hrAudBank.expect(t, 200)
	if len(hrAudBank.body["data"].([]any)) != 0 {
		t.Fatalf("UU PDP VIOLATION: HR (audit.read=LIMITED) tidak boleh melihat log PAYROLL_BANK_EXPORTED, dapat %d", len(hrAudBank.body["data"].([]any)))
	}
}
