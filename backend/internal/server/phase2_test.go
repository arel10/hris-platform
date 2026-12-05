package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"

	"hris/internal/config"
	"hris/internal/rbac"
	"hris/internal/server"
	"hris/internal/store"
	"hris/migrations"
)

func makeTinyPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{16, 185, 129, 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	if v == nil {
		return ""
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func totpCodeNow(t *testing.T, secret string) string {
	t.Helper()
	code, err := totp.GenerateCodeCustom(secret, time.Now(), totp.ValidateOpts{
		Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return code
}

// TestPhase2DoD memverifikasi alur penuh Fase 2 terhadap PostgreSQL 17 nyata:
// jadwal & hari libur -> check-in/out GPS+geofence+selfie -> tinjau anomali HR ->
// koreksi absensi & anti self-approval -> lembur PP 35/2021 -> rekap cut-off & export XLSX/PDF.
func TestPhase2DoD(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL untuk menjalankan integration test Fase 2")
	}
	if !strings.Contains(strings.ToLower(dsn), "test") {
		t.Fatalf("TEST_DATABASE_URL harus mengarah ke database test (mengandung 'test'): %s", dsn)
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

	// 1. Login Super Admin & aktifkan 2FA
	admin := newClient(t, ts.URL)
	admin.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": "root@example.com", "password": "RootPassw0rd!x"})).expect(t, 200)
	setup := admin.do("POST", "/auth/2fa/setup", "")
	setup.expect(t, 200)
	admin.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, setup.str("data.secret"))})).expect(t, 200)

	// 2. Buat master organisasi (Dept, Pos, Office Jakarta)
	deptRes := admin.do("POST", "/org/departments", mustJSON(t, map[string]any{"code": "ENG", "name": "Engineering"}))
	deptRes.expect(t, 201)
	deptID := deptRes.str("data.id")

	posRes := admin.do("POST", "/org/positions", mustJSON(t, map[string]any{"code": "SWE", "title": "Software Engineer"}))
	posRes.expect(t, 201)
	posID := posRes.str("data.id")

	offRes := admin.do("POST", "/org/office-locations", mustJSON(t, map[string]any{
		"code": "HQ-JKT", "name": "Kantor Pusat", "latitude": -6.2088, "longitude": 106.8456,
		"geofence_radius_meters": 100, "timezone": "Asia/Jakarta",
	}))
	offRes.expect(t, 201)
	offID := offRes.str("data.id")

	// Ambil role IDs
	rolesRes := admin.do("GET", "/system/roles", "")
	rolesRes.expect(t, 200)
	roleID := map[string]string{}
	for _, raw := range rolesRes.list("data") {
		rm := raw.(map[string]any)
		roleID[rm["code"].(string)] = rm["id"].(string)
	}

	// Buat HR, Manager, dan Employee (bawahan Manager)
	createEmp := func(email, name, roleCode, mgrID string) (string, *client) {
		body := map[string]any{
			"email": email, "full_name": name, "join_date": "2025-01-02",
			"department_id": deptID, "position_id": posID, "office_location_id": offID,
			"employment_type": "PERMANENT", "employment_status": "ACTIVE",
		}
		if roleCode != "" {
			body["role_id"] = roleID[roleCode]
		}
		if mgrID != "" {
			body["manager_id"] = mgrID
		}
		res := admin.do("POST", "/employees", mustJSON(t, body))
		res.expect(t, 201)
		empID := res.str("data.employee.id")

		_, err := pool.Exec(ctx, `UPDATE users SET status = 'ACTIVE', password_hash = (SELECT password_hash FROM users WHERE email = 'root@example.com'), totp_enabled = false WHERE email = $1`, email)
		if err != nil {
			t.Fatal(err)
		}
		c := newClient(t, ts.URL)
		login := c.do("POST", "/auth/login", mustJSON(t, map[string]any{"email": email, "password": "RootPassw0rd!x"}))
		login.expect(t, 200)
		if login.bool("data.requires_2fa_setup") {
			st := c.do("POST", "/auth/2fa/setup", "")
			st.expect(t, 200)
			c.do("POST", "/auth/2fa/confirm", mustJSON(t, map[string]any{"code": totpCodeNow(t, st.str("data.secret"))})).expect(t, 200)
		}
		return empID, c
	}

	_, hr := createEmp("hr@example.com", "Nadia HR", "HR", "")
	mgrEmpID, mgr := createEmp("mgr@example.com", "Raka Manager", "MANAGER", "")
	_, emp := createEmp("budi@example.com", "Budi Employee", "EMPLOYEE", mgrEmpID)

	// 3. HR kelola jadwal & hari libur
	hr.do("GET", "/attendance/schedules", "").expect(t, 200)
	hol := hr.do("POST", "/attendance/holidays", mustJSON(t, map[string]any{
		"holiday_date": "2026-08-17", "name": "Hari Kemerdekaan RI", "holiday_type": "NATIONAL", "deducts_annual_leave": false,
	}))
	hol.expect(t, 201)
	holID := hol.str("data.id")
	hr.do("GET", "/attendance/holidays?year=2026", "").expect(t, 200)

	// 4. Employee cek /attendance/today & check-in OFFICE di luar geofence dengan selfie PNG
	emp.do("GET", "/attendance/today", "").expect(t, 200)
	ciRes := emp.upload("/attendance/check-in", map[string]string{
		"work_mode": "OFFICE", "latitude": "-6.2200", "longitude": "106.8456", "gps_accuracy_meters": "15", "notes": "Kunjungan klien pagi",
	}, "selfie", "selfie.png", makeTinyPNG(t))
	ciRes.expect(t, 201)
	recID := ciRes.str("data.id")
	if !ciRes.bool("data.is_outside_geofence") || !ciRes.bool("data.requires_review") || !ciRes.bool("data.has_check_in_selfie") {
		t.Fatalf("flag geofence/review/selfie tidak sesuai: %s", ciRes.raw)
	}

	// Pre-signed selfie URL bisa diakses oleh karyawan sendiri
	selfieRes := emp.do("GET", "/attendance/records/"+recID+"/selfie?type=in", "")
	selfieRes.expect(t, 200)
	if !strings.Contains(selfieRes.str("data.url"), "http://storage.local/presigned/") {
		t.Fatalf("URL selfie tidak valid: %s", selfieRes.str("data.url"))
	}

	// Check-out
	emp.do("POST", "/attendance/check-out", mustJSON(t, map[string]any{
		"latitude": -6.2088, "longitude": 106.8456, "gps_accuracy_meters": 10, "notes": "Pulang kantor",
	})).expect(t, 200)

	// 5. HR tinjau anomali
	hr.do("GET", "/attendance/records?requires_review=true", "").expect(t, 200)
	revRes := hr.do("POST", "/attendance/records/"+recID+"/review", mustJSON(t, map[string]any{"notes": "Sudah dikonfirmasi visit klien"}))
	revRes.expect(t, 200)
	if revRes.bool("data.requires_review") {
		t.Fatalf("requires_review harus false setelah ditinjau")
	}

	// 6. Koreksi absensi + anti self-approval + approval Manager
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	corrRes := emp.do("POST", "/attendance/corrections", mustJSON(t, map[string]any{
		"attendance_date":     yesterday,
		"requested_check_in":  yesterday + "T08:05:00+07:00",
		"requested_check_out": yesterday + "T17:10:00+07:00",
		"reason":              "Baterai ponsel habis saat pagi",
	}))
	corrRes.expect(t, 201)
	corrID := corrRes.str("data.id")

	// Employee tidak boleh approve (403)
	emp.do("POST", "/attendance/corrections/"+corrID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED"})).expect(t, 403)
	// Manager approve bawahan -> 200
	mgr.do("POST", "/attendance/corrections/"+corrID+"/decision", mustJSON(t, map[string]any{"decision": "APPROVED", "notes": "Terverifikasi"})).expect(t, 200)

	// 7. Lembur SPL PP 35/2021
	otDate := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	otRes := emp.do("POST", "/overtime/requests", mustJSON(t, map[string]any{
		"overtime_date":    otDate,
		"planned_start_at": otDate + "T17:30:00+07:00",
		"planned_end_at":   otDate + "T19:30:00+07:00",
		"reason":           "Migrasi server produksi malam",
	}))
	otRes.expect(t, 201)
	otID := otRes.str("data.id")
	otApp := mgr.do("POST", "/overtime/requests/"+otID+"/decision", mustJSON(t, map[string]any{
		"decision": "APPROVED", "notes": "Disetujui 2 jam",
	}))
	otApp.expect(t, 200)
	if mult, _ := otApp.get("data.calculated_multiplier_hours").(float64); mult <= 0 {
		t.Fatalf("pengali lembur harus > 0, dapat %v", mult)
	}

	// 8. Rekap cut-off & export XLSX / PDF
	recap := hr.do("GET", "/attendance/recap", "")
	recap.expect(t, 200)
	if recap.str("data.from") == "" || recap.str("data.to") == "" {
		t.Fatalf("periode rekap default kosong: %s", recap.raw)
	}

	stX, _, bodyX := hr.doRaw("GET", "/attendance/export?format=xlsx")
	if stX != http.StatusOK || len(bodyX) < 4 || string(bodyX[:2]) != "PK" {
		t.Fatalf("export xlsx gagal: status=%d len=%d", stX, len(bodyX))
	}
	stP, _, bodyP := hr.doRaw("GET", "/attendance/export?format=pdf")
	if stP != http.StatusOK || len(bodyP) < 5 || string(bodyP[:5]) != "%PDF-" {
		t.Fatalf("export pdf gagal: status=%d len=%d", stP, len(bodyP))
	}

	// Hapus hari libur test
	hr.do("DELETE", "/attendance/holidays/"+holID, "").expect(t, 200)

	// Verifikasi audit log mencatat aktivitas Fase 2
	admin.do("GET", "/system/audit-logs?action=ATTENDANCE_EXPORTED", "").expect(t, 200)
}
