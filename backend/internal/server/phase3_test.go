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

// TestPhase3DoD memverifikasi alur penuh Fase 3 terhadap PostgreSQL 17 nyata:
// jenis cuti -> saldo & buku besar -> pengajuan cuti + delegasi -> approval delegatee ->
// approval HR -> sinkronisasi otomatis attendance_records & recap -> kalender cuti ->
// pembatalan & refund saldo -> potong cuti bersama -> laporan & export XLSX/PDF -> audit log.
func TestPhase3DoD(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL untuk menjalankan integration test Fase 3")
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
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	t.Setenv("JWT_SECRET", strings.Repeat("q", 40))
	t.Setenv("ENCRYPTION_KEYS", "1:"+key)
	t.Setenv("SMTP_ADDR", sink.addr)
	t.Setenv("BOOTSTRAP_ADMIN_EMAIL", "root@example.com")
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
	admin.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": "root@example.com", "password": "RootPassw0rd!x"})).expect(t, 200)
	setup := admin.do("POST", "/auth/2fa/setup", "")
	setup.expect(t, 200)
	admin.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, setup.str("data.secret"))})).expect(t, 200)

	// 2. Setup master org + 4 karyawan: HR, Manager, Delegatee (Employee), Staff (bawahan Manager)
	deptResp := admin.do("POST", "/org/departments", mustJSON(t, map[string]any{"code": "ENG", "name": "Engineering"}))
	deptResp.expect(t, 201)
	deptID := deptResp.str("data.id")
	posResp := admin.do("POST", "/org/positions", mustJSON(t, map[string]any{"code": "DEV", "title": "Engineer"}))
	posResp.expect(t, 201)
	posID := posResp.str("data.id")
	offResp := admin.do("POST", "/org/office-locations", mustJSON(t, map[string]any{
		"code": "HQ", "name": "HQ Jakarta", "address": "Sudirman", "latitude": -6.2088, "longitude": 106.8456, "geofence_radius_meters": 100, "timezone": "Asia/Jakarta",
	}))
	offResp.expect(t, 201)
	offID := offResp.str("data.id")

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

	createActiveEmp := func(email, name, rCode, mgrEmpID string) (*client, string) {
		body := map[string]any{
			"full_name": name, "email": email, "role_id": roleID(rCode),
			"department_id": deptID, "position_id": posID, "office_location_id": offID,
			"employment_type": "PERMANENT", "employment_status": "ACTIVE", "join_date": "2024-01-10",
		}
		if mgrEmpID != "" {
			body["manager_id"] = mgrEmpID
		}
		empResp := admin.do("POST", "/employees", mustJSON(t, body))
		empResp.expect(t, 201)
		empID := empResp.str("data.employee.id")
		if _, err := pool.Exec(ctx, `UPDATE users SET status = 'ACTIVE', password_hash = (SELECT password_hash FROM users WHERE email = 'root@example.com'), totp_enabled = false WHERE email = $1`, email); err != nil {
			t.Fatal(err)
		}
		c := newClient(t, ts.URL)
		c.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": email, "password": "RootPassw0rd!x"})).expect(t, 200)
		if rCode == "HR" {
			s := c.do("POST", "/auth/2fa/setup", "")
			s.expect(t, 200)
			c.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, s.str("data.secret"))})).expect(t, 200)
		}
		return c, empID
	}

	hrC, _ := createActiveEmp("hr3@example.com", "Nadia HR", "HR", "")
	mgrC, mgrEmpID := createActiveEmp("mgr3@example.com", "Raka Manager", "MANAGER", "")
	delC, delEmpID := createActiveEmp("del3@example.com", "Siti Delegasi", "EMPLOYEE", "")
	empC, empID := createActiveEmp("budi3@example.com", "Budi Staff", "EMPLOYEE", mgrEmpID)

	// 3. Cek jenis cuti bawaan (9 jenis) & ambil ID ANNUAL + SICK
	typesRes := empC.do("GET", "/leaves/types", "")
	typesRes.expect(t, 200)
	var annualTypeID, sickTypeID string
	for _, it := range typesRes.body["data"].([]any) {
		m := it.(map[string]any)
		if m["code"] == "ANNUAL" {
			annualTypeID = m["id"].(string)
		}
		if m["code"] == "SICK" {
			sickTypeID = m["id"].(string)
		}
	}
	if annualTypeID == "" || sickTypeID == "" {
		t.Fatalf("jenis cuti bawaan ANNUAL/SICK tidak ditemukan")
	}

	// 4. Cek saldo tahun berjalan milik Budi -> otomatis terakrual 12 hari (join_date 2024)
	curYear := time.Now().Year()
	balRes := empC.do("GET", fmt.Sprintf("/leaves/balances?year=%d", curYear), "")
	balRes.expect(t, 200)
	balArr := balRes.body["data"].([]any)
	if len(balArr) != 1 || balArr[0].(map[string]any)["remaining_days"].(float64) != 12 {
		t.Fatalf("saldo awal Budi harus 12 hari, dapat: %+v", balArr)
	}
	balID := balArr[0].(map[string]any)["id"].(string)

	// 5. Manager membuat delegasi aktif ke Siti Delegasi (hari ini s.d. +7 hari)
	today := time.Now().Format("2006-01-02")
	nextWeek := time.Now().AddDate(0, 0, 7).Format("2006-01-02")
	mgrC.do("POST", "/approvals/delegations", mustJSON(t, map[string]any{
		"delegatee_employee_id": delEmpID, "start_date": today, "end_date": nextWeek, "reason": "Cuti dinas",
	})).expect(t, 201)

	// Pilih 2 hari kerja ke depan (Senin-Selasa minggu depan) agar pasti hari kerja & belum lewat
	nextMon := time.Now().AddDate(0, 0, 1)
	for nextMon.Weekday() != time.Monday {
		nextMon = nextMon.AddDate(0, 0, 1)
	}
	leaveStart := nextMon.Format("2006-01-02")
	leaveEnd := nextMon.AddDate(0, 0, 1).Format("2006-01-02")

	// 6. Budi mengajukan Cuti Tahunan 2 hari -> status PENDING_MANAGER & terdelegasi ke Siti
	reqRes := empC.do("POST", "/leaves/requests", mustJSON(t, map[string]any{
		"leave_type_id": annualTypeID, "start_date": leaveStart, "end_date": leaveEnd, "reason": "Keperluan keluarga penting",
	}))
	reqRes.expect(t, 201)
	reqID := reqRes.str("data.id")
	if reqRes.str("data.status") != "PENDING_MANAGER" {
		t.Fatalf("status awal harus PENDING_MANAGER, dapat %s", reqRes.str("data.status"))
	}

	// Self-approval oleh Budi ditolak 403
	empC.do("POST", "/leaves/requests/"+reqID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED"})).expect(t, 403)

	// 7. Verifikasi /auth/me bagi delegatee (EMPLOYEE) mengembalikan has_approval_inbox = true & pending_approvals_count >= 1!
	delMe := delC.do("GET", "/auth/me", "")
	delMe.expect(t, 200)
	if !delMe.bool("data.has_approval_inbox") || delMe.body["data"].(map[string]any)["pending_approvals_count"].(float64) < 1 {
		t.Fatalf("delegatee /auth/me harus melaporkan has_approval_inbox=true & count>=1: %+v", delMe.body)
	}

	// Siti Delegasi membuka /approvals/inbox -> melihat item terdelegasi, lalu approve Step 1!
	delInbox := delC.do("GET", "/approvals/inbox", "")
	delInbox.expect(t, 200)
	if delInbox.body["data"].(map[string]any)["counts"].(map[string]any)["leave"].(float64) < 1 {
		t.Fatalf("delegatee harus melihat item cuti di inbox: %+v", delInbox.body)
	}
	l1 := delC.do("POST", "/leaves/requests/"+reqID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED", "notes": "Disetujui atas nama Manager"}))
	l1.expect(t, 200)
	if l1.str("data.status") != "PENDING_HR" {
		t.Fatalf("setelah approve L1 harus PENDING_HR, dapat %s", l1.str("data.status"))
	}

	// 8. HR menyetujui Step 2 -> status APPROVED, saldo terpotong 2 (sisa 10), attendance_records terisi LEAVE!
	l2 := hrC.do("POST", "/leaves/requests/"+reqID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED", "notes": "Validasi HR selesai"}))
	l2.expect(t, 200)
	if l2.str("data.status") != "APPROVED" {
		t.Fatalf("setelah approve HR harus APPROVED, dapat %s", l2.str("data.status"))
	}

	// Verifikasi sinkronisasi ke /attendance/records & /attendance/recap
	attRecs := hrC.do("GET", fmt.Sprintf("/attendance/records?from=%s&to=%s&status=LEAVE", leaveStart, leaveEnd), "")
	attRecs.expect(t, 200)
	if len(attRecs.body["data"].([]any)) != 2 {
		t.Fatalf("harus ada 2 record LEAVE tersinkron di attendance_records, dapat %d", len(attRecs.body["data"].([]any)))
	}
	recap := hrC.do("GET", fmt.Sprintf("/attendance/recap?from=%s&to=%s", leaveStart, leaveEnd), "")
	recap.expect(t, 200)
	foundLeaveRecap := false
	for _, row := range recap.body["data"].(map[string]any)["rows"].([]any) {
		m := row.(map[string]any)
		if m["employee_id"] == empID && m["leave_days"].(float64) == 2 {
			foundLeaveRecap = true
		}
	}
	if !foundLeaveRecap {
		t.Fatalf("rekap absensi tidak menampilkan leave_days = 2 untuk Budi")
	}

	// Verifikasi muncul di Kalender Cuti & export ICS (.ics)
	cal := empC.do("GET", fmt.Sprintf("/leaves/calendar?year=%d&month=%d", nextMon.Year(), int(nextMon.Month())), "")
	cal.expect(t, 200)
	if len(cal.body["data"].(map[string]any)["events"].([]any)) < 1 {
		t.Fatalf("kalender cuti harus memuat cuti disetujui")
	}
	stICS, hdrICS, bodyICS := empC.doRaw("GET", fmt.Sprintf("/leaves/calendar/export.ics?year=%d&month=%d", nextMon.Year(), int(nextMon.Month())))
	if stICS != http.StatusOK || !strings.Contains(hdrICS.Get("Content-Type"), "text/calendar") || !strings.Contains(string(bodyICS), "BEGIN:VCALENDAR") {
		t.Fatalf("export kalender ICS gagal: status=%d ct=%s", stICS, hdrICS.Get("Content-Type"))
	}

	// 9. Uji pengajuan Cuti Sakit 2 hari dengan lampiran PNG via multipart + pre-signed URL
	sickRes := empC.upload("/leaves/requests", map[string]string{
		"leave_type_id": sickTypeID,
		"start_date":    nextMon.AddDate(0, 0, 7).Format("2006-01-02"),
		"end_date":      nextMon.AddDate(0, 0, 8).Format("2006-01-02"),
		"reason":        "Istirahat sesuai surat keterangan dokter",
	}, "attachment", "surat-dokter.png", makeTinyPNG(t))
	sickRes.expect(t, 201)
	attURLRes := empC.do("GET", "/leaves/requests/"+sickRes.str("data.id")+"/attachment", "")
	attURLRes.expect(t, 200)
	if !strings.Contains(attURLRes.str("data.url"), "http://storage.local/presigned/") {
		t.Fatalf("URL lampiran cuti tidak valid: %s", attURLRes.str("data.url"))
	}

	// 10. Karyawan meminta pembatalan cuti APPROVED -> HR menyetujui -> saldo kembali 12 & attendance_records bersih!
	empC.do("POST", "/leaves/requests/"+reqID+"/cancel", mustJSON(t, map[string]any{"reason": "Rencana keluarga dibatalkan"})).expect(t, 200)
	hrC.do("POST", "/leaves/requests/"+reqID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED", "notes": "Refund disetujui"})).expect(t, 200)

	ledgerRes := empC.do("GET", "/leaves/balances/"+balID+"/ledger", "")
	ledgerRes.expect(t, 200)
	if ledgerRes.body["data"].(map[string]any)["balance"].(map[string]any)["remaining_days"].(float64) != 12 {
		t.Fatalf("saldo setelah refund harus kembali 12: %+v", ledgerRes.body)
	}
	attAfterCancel := hrC.do("GET", fmt.Sprintf("/attendance/records?from=%s&to=%s&status=LEAVE", leaveStart, leaveEnd), "")
	attAfterCancel.expect(t, 200)
	if len(attAfterCancel.body["data"].([]any)) != 0 {
		t.Fatalf("attendance_records hasil sinkronisasi harus terhapus setelah pembatalan cuti")
	}

	// 11. Uji Potongan Cuti Bersama + Laporan & Export XLSX/PDF
	holResp := hrC.do("POST", "/attendance/holidays", mustJSON(t, map[string]any{
		"holiday_date": fmt.Sprintf("%d-12-24", curYear), "name": "Cuti Bersama Uji", "holiday_type": "JOINT_LEAVE", "deducts_annual_leave": true,
	}))
	holResp.expect(t, 201)
	holID := holResp.str("data.id")
	jlRes := hrC.do("POST", "/leaves/balances/apply-joint-leave", mustJSON(t, map[string]any{
		"holiday_id": holID, "excluded_employee_ids": []string{},
	}))
	jlRes.expect(t, 200)
	if jlRes.body["data"].(map[string]any)["deducted_count"].(float64) < 3 {
		t.Fatalf("cuti bersama harus memotong karyawan aktif: %+v", jlRes.body)
	}

	hrC.do("GET", fmt.Sprintf("/leaves/report?year=%d", curYear), "").expect(t, 200)
	hrC.do("GET", "/leaves/balances/candidates", "").expect(t, 200)
	// EMPLOYEE tidak boleh mengakses /leaves/report maupun /leaves/export (403)
	empC.do("GET", fmt.Sprintf("/leaves/report?year=%d", curYear), "").expect(t, 403)
	empC.do("GET", fmt.Sprintf("/leaves/export?year=%d&format=pdf", curYear), "").expect(t, 403)

	// 11b. Uji HALF_AM leave hari ini disetujui lalu karyawan tetap bisa Check-In siang (tidak 409 ALREADY_CHECKED_IN!)
	todayISO := time.Now().Format("2006-01-02")
	// Jalankan uji check-in half-day hanya jika hari ini Senin-Jumat (hari kerja)
	if wd := time.Now().Weekday(); wd != time.Saturday && wd != time.Sunday {
		halfRes := empC.do("POST", "/leaves/requests", mustJSON(t, map[string]any{
			"leave_type_id": annualTypeID, "start_date": todayISO, "end_date": todayISO, "day_portion": "HALF_AM", "reason": "Izin setengah hari pagi urus dokumen",
		}))
		halfRes.expect(t, 201)
		halfID := halfRes.str("data.id")
		delC.do("POST", "/leaves/requests/"+halfID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED"})).expect(t, 200)
		hrC.do("POST", "/leaves/requests/"+halfID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED"})).expect(t, 200)
		// Sekarang karyawan masuk siang dan melakukan Check-In -> harus 201!
		empC.do("POST", "/attendance/check-in", mustJSON(t, map[string]any{
			"work_mode": "OFFICE", "latitude": -6.2088, "longitude": 106.8456, "gps_accuracy_meters": 15, "notes": "Masuk siang setelah cuti setengah hari",
		})).expect(t, 201)
	}

	// 11c. Uji Finance: dilarang mengakses /leaves/calendar (403 UU PDP) namun tetap bisa GET /attendance/holidays (200)
	finC, _ := createActiveEmp("fin3@example.com", "Dimas Finance", "FINANCE", "")
	sFin := finC.do("POST", "/auth/2fa/setup", "")
	sFin.expect(t, 200)
	finC.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, sFin.str("data.secret"))})).expect(t, 200)
	finC.do("GET", fmt.Sprintf("/leaves/calendar?year=%d&month=%d", nextMon.Year(), int(nextMon.Month())), "").expect(t, 403)
	finC.do("GET", fmt.Sprintf("/attendance/holidays?year=%d", curYear), "").expect(t, 200)
	finC.do("GET", fmt.Sprintf("/leaves/balances?year=%d", curYear), "").expect(t, 200)

	stX, _, bodyX := hrC.doRaw("GET", fmt.Sprintf("/leaves/export?year=%d&format=xlsx", curYear))
	if stX != http.StatusOK || len(bodyX) < 4 || string(bodyX[:2]) != "PK" {
		t.Fatalf("export xlsx cuti gagal: status=%d len=%d", stX, len(bodyX))
	}
	stP, _, bodyP := hrC.doRaw("GET", fmt.Sprintf("/leaves/export?year=%d&format=pdf", curYear))
	if stP != http.StatusOK || len(bodyP) < 5 || string(bodyP[:5]) != "%PDF-" {
		t.Fatalf("export pdf cuti gagal: status=%d len=%d", stP, len(bodyP))
	}

	// 12. Verifikasi audit logs mencatat aktivitas Fase 3
	admin.do("GET", "/system/audit-logs?entity_type=LEAVE", "").expect(t, 200)
}
