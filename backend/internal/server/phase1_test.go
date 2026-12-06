package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"hris/internal/config"
	empservice "hris/internal/employee/service"
	"hris/internal/rbac"
	"hris/internal/server"
	"hris/internal/store"
	"hris/migrations"
)

type memObjectStore struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func (m *memObjectStore) Put(_ context.Context, key string, data []byte, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.objects == nil {
		m.objects = map[string][]byte{}
	}
	m.objects[key] = append([]byte(nil), data...)
	return nil
}

func (m *memObjectStore) PresignGet(_ context.Context, key, _ string, _ time.Duration) (string, error) {
	return "http://storage.local/presigned/" + key, nil
}

func (m *memObjectStore) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.objects, key)
	return nil
}

func (c *client) doRaw(method, path string) (int, http.Header, []byte) {
	req, _ := http.NewRequest(method, c.base+"/api/v1"+path, nil)
	req.Header.Set("Origin", "http://app.test")
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, b
}

func (c *client) upload(path string, fields map[string]string, fileField, fileName string, fileBytes []byte) *result {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, err := mw.CreateFormFile(fileField, fileName)
	if err != nil {
		c.t.Fatal(err)
	}
	_, _ = fw.Write(fileBytes)
	_ = mw.Close()

	req, _ := http.NewRequest("POST", c.base+"/api/v1"+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", "http://app.test")
	resp, err := c.hc.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	r := &result{status: resp.StatusCode, raw: string(b)}
	_ = json.Unmarshal(b, &r.body)
	return r
}

func (s *smtpSink) waitCount(t *testing.T, want int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		s.mu.Lock()
		n := len(s.msgs)
		s.mu.Unlock()
		if n >= want {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t.Fatalf("menunggu %d email, baru menerima %d", want, len(s.msgs))
}

func (s *smtpSink) tokenFor(t *testing.T, recipient string) string {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, msg := range slices.Backward(s.msgs) {
		if strings.Contains(strings.ToLower(msg), strings.ToLower(recipient)) {
			if m := tokenRe.FindStringSubmatch(msg); m != nil {
				return m[1]
			}
		}
	}
	t.Fatalf("token aktivasi untuk %s tidak ditemukan di %d email", recipient, len(s.msgs))
	return ""
}

// Integration test end-to-end untuk DoD Fase 1 (Master Organisasi & Employee Management).
// Jalankan dengan: TEST_DATABASE_URL=postgres://... go test ./internal/server -run TestPhase1 -v
func TestPhase1DoD(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL tidak di-set")
	}
	if !strings.Contains(strings.ToLower(dbURL), "test") {
		t.Fatalf("TEST_DATABASE_URL harus menunjuk database test (*test*) agar tidak menghapus schema non-test")
	}
	ctx := context.Background()
	pool, err := store.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec(ctx, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`); err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if err := rbac.Seed(ctx, pool); err != nil {
		t.Fatal(err)
	}

	sink := newSMTPSink(t)
	objStore := &memObjectStore{}
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{11}, 32))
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
	app, err := server.NewWithOptions(cfg, pool, server.Options{ObjectStore: objStore})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Close)
	if err := app.Auth.BootstrapSuperAdmin(ctx); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(app.Handler)
	defer ts.Close()

	// Login & aktivasi 2FA Super Admin.
	admin := newClient(t, ts.URL)
	admin.do("POST", "/auth/login", `{"email":"root@example.com","password":"RootPassw0rd!x"}`).expect(t, 200)
	setup := admin.do("POST", "/auth/2fa/setup", "")
	setup.expect(t, 200)
	admin.do("POST", "/auth/2fa/confirm", fmt.Sprintf(`{"code":"%s"}`, codeAt(t, setup.str("data.secret"), 0))).expect(t, 200)

	// Ambil daftar role untuk provisioning test user (HR, MANAGER, FINANCE).
	rolesRes := admin.do("GET", "/system/roles", "")
	rolesRes.expect(t, 200)
	roleIDs := map[string]string{}
	for _, r := range rolesRes.list("data") {
		m := r.(map[string]any)
		roleIDs[m["code"].(string)] = m["id"].(string)
	}

	// 1. Master Organisasi: Departemen (+ hierarki + deteksi siklus), Jabatan, Lokasi Kantor.
	deptRoot := admin.do("POST", "/org/departments", `{"code":"TECH","name":"Teknologi"}`)
	deptRoot.expect(t, 201)
	deptRootID := deptRoot.str("data.id")
	admin.do("POST", "/org/departments", `{"code":"TECH","name":"Duplikat"}`).expect(t, 409)

	deptSub := admin.do("POST", "/org/departments", fmt.Sprintf(`{"code":"ENG","name":"Engineering","parent_department_id":"%s"}`, deptRootID))
	deptSub.expect(t, 201)
	deptSubID := deptSub.str("data.id")
	// Menjadikan sub-departemen sebagai induk root harus ditolak (siklus).
	admin.do("PATCH", "/org/departments/"+deptRootID, fmt.Sprintf(`{"name":"Teknologi","parent_department_id":"%s"}`, deptSubID)).expect(t, 400)

	posMgr := admin.do("POST", "/org/positions", `{"code":"EM","title":"Engineering Manager","grade_level":"M1"}`)
	posMgr.expect(t, 201)
	posMgrID := posMgr.str("data.id")
	posSwe := admin.do("POST", "/org/positions", `{"code":"SWE","title":"Software Engineer","grade_level":"IC3"}`)
	posSwe.expect(t, 201)
	posSweID := posSwe.str("data.id")

	off := admin.do("POST", "/org/office-locations", `{"code":"HQ","name":"Kantor Pusat","address":"Jl. Sudirman","latitude":-6.2088,"longitude":106.8456,"geofence_radius_meters":150,"timezone":"Asia/Jakarta"}`)
	off.expect(t, 201)
	offID := off.str("data.id")
	admin.do("POST", "/org/office-locations", `{"code":"BAD","name":"Bad","latitude":120,"longitude":0,"geofence_radius_meters":5}`).expect(t, 400)

	// 2. Buat karyawan: Manager, Staff (melapor ke Manager), dan Finance.
	createEmp := func(payload string) *result {
		res := admin.do("POST", "/employees", payload)
		res.expect(t, 201)
		return res
	}
	mgrRes := createEmp(fmt.Sprintf(`{
		"email":"mgr@example.com","full_name":"Maya Manager","employee_code":"MGR01",
		"national_id":"3171011111111111","phone_number":"081200000001","join_date":"2024-01-10",
		"employment_type":"PERMANENT","department_id":"%s","position_id":"%s","office_location_id":"%s","role_id":"%s"
	}`, deptSubID, posMgrID, offID, roleIDs["MANAGER"]))
	mgrEmpID := mgrRes.str("data.employee.id")

	// Departemen nonaktif ditolak saat membuat karyawan baru; PKWT tanpa effective_end_date juga ditolak.
	deptOff := admin.do("POST", "/org/departments", `{"code":"OLD","name":"Departemen Lama","is_active":false}`)
	deptOff.expect(t, 201)
	admin.do("POST", "/employees", fmt.Sprintf(`{
		"email":"x@example.com","full_name":"X","join_date":"2025-01-01","employment_type":"PERMANENT",
		"department_id":"%s","position_id":"%s","office_location_id":"%s"
	}`, deptOff.str("data.id"), posSweID, offID)).expect(t, 400)
	admin.do("POST", "/employees", fmt.Sprintf(`{
		"email":"x@example.com","full_name":"X","join_date":"2025-01-01","employment_type":"PKWT",
		"department_id":"%s","position_id":"%s","office_location_id":"%s"
	}`, deptSubID, posSweID, offID)).expect(t, 400)

	staffRes := createEmp(fmt.Sprintf(`{
		"email":"staff@example.com","full_name":"Siti Staff","employee_code":"STF01",
		"national_id":"3171022222222222","phone_number":"081200000002","address":"Jl. Merdeka 10","join_date":"2025-02-01",
		"employment_type":"PKWT","effective_end_date":"2026-02-01","department_id":"%s","position_id":"%s","office_location_id":"%s","manager_id":"%s"
	}`, deptSubID, posSweID, offID, mgrEmpID))
	staffEmpID := staffRes.str("data.employee.id")

	finRes := createEmp(fmt.Sprintf(`{
		"email":"fin@example.com","full_name":"Fajar Finance","employee_code":"FIN01",
		"phone_number":"081200000003","join_date":"2024-06-01",
		"employment_type":"PERMANENT","department_id":"%s","position_id":"%s","office_location_id":"%s","role_id":"%s"
	}`, deptRootID, posSweID, offID, roleIDs["FINANCE"]))
	finEmpID := finRes.str("data.employee.id")

	// Uji kirim ulang aktivasi dari modul karyawan (bisa diakses HR/Admin).
	admin.do("POST", "/employees/"+staffEmpID+"/resend-activation", "").expect(t, 200)

	sink.waitCount(t, 4)

	// Aktivasi akun Manager, Staff, dan Finance (Finance wajib 2FA; Manager/Staff login dengan password baru).
	mgrCli := newClient(t, ts.URL)
	mgrCli.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"ManagerPass!2026","accept_privacy":true}`, sink.tokenFor(t, "mgr@example.com"))).expect(t, 200)
	mgrCli.do("POST", "/auth/login", `{"email":"mgr@example.com","password":"ManagerPass!2026"}`).expect(t, 200)

	staffCli := newClient(t, ts.URL)
	staffCli.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"StaffPass!2026","accept_privacy":true}`, sink.tokenFor(t, "staff@example.com"))).expect(t, 200)
	staffCli.do("POST", "/auth/login", `{"email":"staff@example.com","password":"StaffPass!2026"}`).expect(t, 200)
	// Setelah aktif, resend aktivasi harus mengembalikan 409 Conflict.
	admin.do("POST", "/employees/"+staffEmpID+"/resend-activation", "").expect(t, 409)

	finCli := newClient(t, ts.URL)
	finAct := finCli.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"FinancePass!2026","accept_privacy":true}`, sink.tokenFor(t, "fin@example.com")))
	finAct.expect(t, 200)
	if !finAct.bool("data.requires_2fa_setup") {
		t.Fatal("Finance wajib setup 2FA")
	}
	finSetup := finCli.do("POST", "/auth/2fa/setup", "")
	finSetup.expect(t, 200)
	finCli.do("POST", "/auth/2fa/confirm", fmt.Sprintf(`{"code":"%s"}`, codeAt(t, finSetup.str("data.secret"), 0))).expect(t, 200)

	// 3. Verifikasi Scope RBAC:
	// - Staff (SELF): bisa GET /employees/me, update kontak sendiri, ditolak ubah full_name atau lihat karyawan lain.
	meRes := staffCli.do("GET", "/employees/me", "")
	meRes.expect(t, 200)
	if meRes.str("data.national_id_masked") != "************2222" {
		t.Fatalf("masking NIK /employees/me salah: %s", meRes.str("data.national_id_masked"))
	}
	staffCli.do("PATCH", "/employees/"+staffEmpID, `{"phone_number":"081299999999","address":"Jl. Baru 22"}`).expect(t, 200)
	staffCli.do("PATCH", "/employees/"+staffEmpID, `{"full_name":"Tidak Boleh"}`).expect(t, 403)
	staffCli.do("GET", "/employees/"+mgrEmpID, "").expect(t, 404)

	// - Manager (DIRECT_REPORTS): hanya melihat Staff (bukan Finance).
	mgrList := mgrCli.do("GET", "/employees", "")
	mgrList.expect(t, 200)
	if len(mgrList.list("data")) != 1 || mgrList.list("data")[0].(map[string]any)["id"] != staffEmpID {
		t.Fatalf("Manager seharusnya hanya melihat 1 bawahan langsung: %s", mgrList.raw)
	}
	mgrCli.do("GET", "/employees/"+staffEmpID, "").expect(t, 200)
	mgrCli.do("GET", "/employees/"+finEmpID, "").expect(t, 404)

	// - Finance (LIMITED): list & detail menyembunyikan data pribadi, boleh kelola bank-tax, ditolak import.
	finList := finCli.do("GET", "/employees", "")
	finList.expect(t, 200)
	for _, it := range finList.list("data") {
		if it.(map[string]any)["phone_number"] != "" {
			t.Fatalf("Finance list masih mengekspos phone_number: %v", it)
		}
	}
	finDetail := finCli.do("GET", "/employees/"+staffEmpID, "")
	finDetail.expect(t, 200)
	if !finDetail.bool("data.limited") || finDetail.str("data.address") != "" || finDetail.str("data.phone_number") != "" {
		t.Fatalf("Finance detail tidak diredaksi: %s", finDetail.raw)
	}
	// Pencarian dengan NIK 16 digit (blind index) oleh Admin.
	nikSearch := admin.do("GET", "/employees?q=3171022222222222", "")
	nikSearch.expect(t, 200)
	if len(nikSearch.list("data")) != 1 || nikSearch.list("data")[0].(map[string]any)["id"] != staffEmpID {
		t.Fatalf("pencarian NIK blind index gagal: %s", nikSearch.raw)
	}

	// 4. Riwayat pekerjaan (mutasi/promosi/perpanjangan PKWT) & deteksi siklus atasan.
	admin.do("POST", "/employees/"+staffEmpID+"/employments", fmt.Sprintf(`{
		"department_id":"%s","position_id":"%s","office_location_id":"%s","manager_id":"%s",
		"employment_type":"PERMANENT","effective_start_date":"2025-08-01","change_reason":"PROMOTION"
	}`, deptSubID, posSweID, offID, mgrEmpID)).expect(t, 201)
	empHist := admin.do("GET", "/employees/"+staffEmpID+"/employments", "")
	empHist.expect(t, 200)
	if len(empHist.list("data")) != 2 {
		t.Fatalf("riwayat pekerjaan diharapkan 2 baris, dapat %d", len(empHist.list("data")))
	}
	// Menjadikan Staff sebagai atasan Manager membentuk siklus -> harus ditolak 400.
	admin.do("POST", "/employees/"+mgrEmpID+"/employments", fmt.Sprintf(`{
		"department_id":"%s","position_id":"%s","office_location_id":"%s","manager_id":"%s",
		"employment_type":"PERMANENT","effective_start_date":"2025-09-01","change_reason":"TRANSFER"
	}`, deptSubID, posMgrID, offID, staffEmpID)).expect(t, 400)

	// 5. Rekening bank & pajak terenkripsi (Finance ubah, Staff baca miliknya sendiri, verifikasi ciphertext DB).
	btPut := finCli.do("PUT", "/employees/"+staffEmpID+"/bank-tax", `{
		"bank_name":"Bank Mandiri","bank_code":"008","account_number":"1300099887766",
		"account_holder_name":"Siti Staff","npwp":"09.123.456.7-890.000","ptkp_status":"K/0",
		"tax_method":"GROSS","bpjs_kesehatan_no":"0009876543210","bpjs_ketenagakerjaan_no":"11009988776"
	}`)
	btPut.expect(t, 200)
	if btPut.str("data.account_number_last4") != "7766" {
		t.Fatalf("last4 salah: %s", btPut.raw)
	}
	var rawEnc []byte
	if err := pool.QueryRow(ctx, `SELECT account_number_enc FROM employee_bank_accounts WHERE employee_id=$1`, staffEmpID).Scan(&rawEnc); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawEnc, []byte("1300099887766")) {
		t.Fatal("account_number_enc tersimpan plaintext di DB!")
	}
	// Verifikasi audit log PUT bank-tax mempertahankan account_number_last4 tanpa tersamarkan.
	btAud := admin.do("GET", "/system/audit-logs?action=EMPLOYEE_PAYROLL_INFO_UPDATED", "")
	btAud.expect(t, 200)
	if len(btAud.list("data")) != 1 {
		t.Fatalf("audit EMPLOYEE_PAYROLL_INFO_UPDATED = %d", len(btAud.list("data")))
	}
	newVals := btAud.list("data")[0].(map[string]any)["new_values"].(map[string]any)
	if newVals["account_number_last4"] != "7766" || newVals["npwp_set"] != true {
		t.Fatalf("metadata aman audit bank-tax tersamarkan: %+v", newVals)
	}

	btSelf := staffCli.do("GET", "/employees/"+staffEmpID+"/bank-tax", "")
	btSelf.expect(t, 200)
	if btSelf.str("data.account_number") != "1300099887766" {
		t.Fatalf("dekripsi bank-tax gagal: %s", btSelf.raw)
	}

	// 6. Dokumen privat (validasi magic bytes, upload, pre-signed URL 3 menit, scope SELF, dan soft-delete).
	admin.upload("/employees/"+staffEmpID+"/documents", map[string]string{"document_type": "KTP"}, "file", "fake.pdf", []byte("plain text")).expect(t, 400)
	docRes := admin.upload("/employees/"+staffEmpID+"/documents", map[string]string{"document_type": "KTP", "expires_at": "2030-12-31"}, "file", "ktp-siti.pdf", []byte("%PDF-1.4 ktp-bytes"))
	docRes.expect(t, 201)
	docID := docRes.str("data.id")
	dlSelf := staffCli.do("GET", "/employees/"+staffEmpID+"/documents/"+docID+"/download", "")
	dlSelf.expect(t, 200)
	if !strings.HasPrefix(dlSelf.str("data.url"), "http://storage.local/presigned/employees/") {
		t.Fatalf("URL download tidak valid: %s", dlSelf.raw)
	}
	// Manager tidak punya employee.document.read -> 403.
	mgrCli.do("GET", "/employees/"+staffEmpID+"/documents", "").expect(t, 403)
	// Soft-delete dokumen oleh admin -> hilang dari daftar & download mengembalikan 404.
	admin.do("DELETE", "/employees/"+staffEmpID+"/documents/"+docID, "").expect(t, 200)
	admin.do("GET", "/employees/"+staffEmpID+"/documents/"+docID+"/download", "").expect(t, 404)

	// 7. Import Excel massal (template -> dry-run error -> valid dry-run -> commit + aktivasi akun hasil import).
	st, _, tplBytes := admin.doRaw("GET", "/employees/import/template")
	if st != 200 || len(tplBytes) == 0 {
		t.Fatalf("gagal unduh template import: status=%d len=%d", st, len(tplBytes))
	}
	makeExcel := func(rows [][]string) []byte {
		f := excelize.NewFile()
		defer f.Close()
		for i, h := range empservice.ImportColumns {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue("Sheet1", cell, h)
		}
		for r, row := range rows {
			for c, v := range row {
				cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
				_ = f.SetCellValue("Sheet1", cell, v)
			}
		}
		var buf bytes.Buffer
		_ = f.Write(&buf)
		return buf.Bytes()
	}

	// Finance (scope LIMITED pada employee.import) harus ditolak 403.
	finCli.upload("/employees/import?dry_run=true", nil, "file", "imp.xlsx", makeExcel([][]string{})).expect(t, 403)

	badXlsx := makeExcel([][]string{
		{"bukan-email", "Salah", "IMP01", "", "", "", "", "", "", "", "", "", "2026-01-01", "ACTIVE", "PERMANENT", "", "UNKNOWN", "SWE", "HQ", "", ""},
	})
	dryErr := admin.upload("/employees/import?dry_run=true", nil, "file", "bad.xlsx", badXlsx)
	dryErr.expect(t, 200)
	if len(dryErr.list("data.errors")) == 0 || dryErr.bool("data.committed") {
		t.Fatalf("dry-run harus melaporkan error tanpa commit: %s", dryErr.raw)
	}

	// Valid Excel: karyawan baris 2 menunjuk manager di baris 3 (forward reference) + PKWT dengan effective_end_date.
	goodXlsx := makeExcel([][]string{
		{"imp.staff@example.com", "Andi Impor", "IMP02", "3171033333333333", "", "081200000010", "", "MALE", "SINGLE", "", "", "", "2026-01-15", "ACTIVE", "PKWT", "2027-01-14", "ENG", "SWE", "HQ", "IMP01", ""},
		{"imp.lead@example.com", "Lina Lead", "IMP01", "3171044444444444", "", "081200000011", "", "FEMALE", "MARRIED", "", "", "", "2025-01-15", "ACTIVE", "PERMANENT", "", "ENG", "EM", "HQ", "", ""},
	})
	dryOk := admin.upload("/employees/import?dry_run=true", nil, "file", "good.xlsx", goodXlsx)
	dryOk.expect(t, 200)
	if len(dryOk.list("data.errors")) != 0 || dryOk.bool("data.committed") {
		t.Fatalf("dry-run valid harus 0 error & tidak commit: %s", dryOk.raw)
	}
	commitRes := admin.upload("/employees/import?dry_run=false", nil, "file", "good.xlsx", goodXlsx)
	commitRes.expect(t, 200)
	if !commitRes.bool("data.committed") {
		t.Fatalf("commit import gagal: %s", commitRes.raw)
	}
	// Total email = 3 (awal) + 1 (resend) + 2 (import) = 6.
	sink.waitCount(t, 6)
	impCli := newClient(t, ts.URL)
	impCli.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"ImportPass!2026","accept_privacy":true}`, sink.tokenFor(t, "imp.staff@example.com"))).expect(t, 200)
	impCli.do("POST", "/auth/login", `{"email":"imp.staff@example.com","password":"ImportPass!2026"}`).expect(t, 200)
	impMe := impCli.do("GET", "/employees/me", "")
	impMe.expect(t, 200)
	if impMe.str("data.employee_code") != "IMP02" || impMe.str("data.employment.manager_name") != "Lina Lead" {
		t.Fatalf("karyawan hasil import tidak sesuai: %s", impMe.raw)
	}

	// 8. Export Excel & PDF.
	stXlsx, _, xlsxBytes := admin.doRaw("GET", "/employees/export?format=xlsx")
	if stXlsx != 200 || len(xlsxBytes) < 100 {
		t.Fatalf("export xlsx gagal: %d", stXlsx)
	}
	stPdf, _, pdfBytes := admin.doRaw("GET", "/employees/export?format=pdf")
	if stPdf != 200 || !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) {
		t.Fatalf("export pdf gagal: %d", stPdf)
	}

	// 9. Offboarding menonaktifkan akses login & mencabut token.
	admin.do("PATCH", "/employees/"+staffEmpID+"/status", `{"status":"RESIGNED","resign_date":"2026-03-31","reason":"Mengundurkan diri baik-baik"}`).expect(t, 200)
	staffCli.do("POST", "/auth/refresh", "").expect(t, 401)
	newLogin := newClient(t, ts.URL)
	newLogin.do("POST", "/auth/login", `{"email":"staff@example.com","password":"StaffPass!2026"}`).expect(t, 401)

	// 10. Cek audit trail lengkap Fase 1.
	audRes := admin.do("GET", "/system/audit-logs?per_page=100", "")
	audRes.expect(t, 200)
	seen := map[string]bool{}
	for _, a := range audRes.list("data") {
		seen[a.(map[string]any)["action"].(string)] = true
	}
	for _, want := range []string{
		"DEPARTMENT_CREATED", "POSITION_CREATED", "OFFICE_LOCATION_CREATED",
		"EMPLOYEE_CREATED", "EMPLOYEE_ACTIVATION_RESENT", "EMPLOYEE_UPDATED", "EMPLOYEE_EMPLOYMENT_CHANGED",
		"EMPLOYEE_STATUS_CHANGED", "EMPLOYEE_PAYROLL_INFO_UPDATED", "EMPLOYEE_PAYROLL_INFO_READ",
		"EMPLOYEE_DOCUMENT_UPLOADED", "EMPLOYEE_DOCUMENT_DOWNLOADED", "EMPLOYEE_DOCUMENT_DELETED",
		"EMPLOYEE_IMPORTED", "EMPLOYEE_EXPORTED",
	} {
		if !seen[want] {
			t.Errorf("audit log Fase 1 tidak memuat %s", want)
		}
	}
}
