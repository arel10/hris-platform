package server_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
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

// Integration test end-to-end untuk DoD Fase 0. Jalankan dengan:
//
//	TEST_DATABASE_URL=postgres://... go test ./internal/server -run TestPhase0 -v
//
// PERINGATAN: schema public pada database tersebut akan DIHAPUS & dibuat ulang.
func TestPhase0DoD(t *testing.T) {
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
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))
	t.Setenv("JWT_SECRET", strings.Repeat("s", 40))
	t.Setenv("ENCRYPTION_KEYS", "1:"+key)
	t.Setenv("SMTP_ADDR", sink.addr)
	t.Setenv("BOOTSTRAP_ADMIN_EMAIL", "root@example.com")
	t.Setenv("BOOTSTRAP_ADMIN_PASSWORD", "RootPassw0rd!x")
	t.Setenv("FRONTEND_URL", "http://app.test")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	app, err := server.New(cfg, pool)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	if err := app.Auth.BootstrapSuperAdmin(ctx); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(app.Handler)
	defer ts.Close()

	admin := newClient(t, ts.URL)

	// 1. login pertama: wajib setup 2FA, belum boleh akses fitur
	res := admin.do("POST", "/auth/login", `{"email":"root@example.com","password":"RootPassw0rd!x"}`)
	res.expect(t, 200)
	if !res.bool("data.requires_2fa_setup") {
		t.Fatal("harus meminta setup 2FA")
	}
	admin.do("GET", "/system/roles", "").expect(t, 401)

	// 2. setup + konfirmasi 2FA
	res = admin.do("POST", "/auth/2fa/setup", "")
	res.expect(t, 200)
	secret := res.str("data.secret")
	res = admin.do("POST", "/auth/2fa/confirm", fmt.Sprintf(`{"code":"%s"}`, codeAt(t, secret, 0)))
	res.expect(t, 200)
	if n := len(res.list("data.recovery_codes")); n != 8 {
		t.Fatalf("recovery codes = %d", n)
	}
	recovery := res.list("data.recovery_codes")[0].(string)
	admin.do("GET", "/system/roles", "").expect(t, 200)

	// 3. logout -> login -> 2FA
	admin.do("POST", "/auth/logout", "").expect(t, 200)
	admin.do("GET", "/auth/me", "").expect(t, 401)
	res = admin.do("POST", "/auth/login", `{"email":"root@example.com","password":"RootPassw0rd!x"}`)
	res.expect(t, 200)
	if !res.bool("data.requires_2fa") {
		t.Fatal("harus meminta 2FA")
	}
	admin.do("GET", "/system/roles", "").expect(t, 401)
	admin.do("POST", "/auth/2fa/verify", `{"code":"000000"}`).expect(t, 401)
	// kode step yang sama dengan konfirmasi ditolak (replay); step berikutnya diterima
	admin.do("POST", "/auth/2fa/verify", fmt.Sprintf(`{"code":"%s"}`, codeAt(t, secret, 0))).expect(t, 401)
	admin.do("POST", "/auth/2fa/verify", fmt.Sprintf(`{"code":"%s"}`, codeAt(t, secret, 30))).expect(t, 200)
	res = admin.do("GET", "/auth/me", "")
	res.expect(t, 200)
	if res.str("data.role.code") != "SUPER_ADMIN" || len(res.list("data.permissions")) < 40 {
		t.Fatal("me tidak sesuai")
	}

	// 4. kelola role
	res = admin.do("GET", "/system/permissions", "")
	res.expect(t, 200)
	res = admin.do("POST", "/system/roles", `{"code":"AUDITOR","name":"Auditor","requires_2fa":true,"permissions":[{"code":"audit.read","scope":"ALL"}]}`)
	res.expect(t, 201)
	roleID := res.str("data.id")
	admin.do("POST", "/system/roles", `{"code":"AUDITOR","name":"Dup","permissions":[]}`).expect(t, 409)
	admin.do("PUT", "/system/roles/"+roleID, `{"name":"Auditor Internal","requires_2fa":true,"permissions":[{"code":"audit.read","scope":"ALL"},{"code":"org.read","scope":"ALL"}]}`).expect(t, 200)
	admin.do("PUT", "/system/roles/"+roleID, `{"name":"X","permissions":[{"code":"nope.nope","scope":"ALL"}]}`).expect(t, 400)
	res = admin.do("GET", "/system/roles", "")
	var superID string
	for _, r := range res.list("data") {
		m := r.(map[string]any)
		if m["code"] == "SUPER_ADMIN" {
			superID = m["id"].(string)
		}
	}
	admin.do("PUT", "/system/roles/"+superID, `{"name":"Super Admin X","permissions":[]}`).expect(t, 403)
	admin.do("DELETE", "/system/roles/"+superID, "").expect(t, 403)

	// 5. buat user HR -> email aktivasi -> aktivasi
	res = admin.do("GET", "/system/roles", "")
	hrID := ""
	for _, r := range res.list("data") {
		if m := r.(map[string]any); m["code"] == "HR" {
			hrID = m["id"].(string)
		}
	}
	res = admin.do("POST", "/system/users", fmt.Sprintf(`{"email":"Hr@Example.com","full_name":"Hana HR","role_id":"%s"}`, hrID))
	res.expect(t, 201)
	if !res.bool("data.activation_email_sent") {
		t.Fatal("email aktivasi tidak terkirim")
	}
	hrUserID := res.str("data.id")
	token := sink.token(t)
	hr := newClient(t, ts.URL)
	hr.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"weak","accept_privacy":true}`, token)).expect(t, 400)
	hr.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"HrPassw0rd!x","accept_privacy":false}`, token)).expect(t, 400)
	res = hr.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"HrPassw0rd!x","accept_privacy":true}`, token))
	res.expect(t, 200)
	if !res.bool("data.requires_2fa_setup") {
		t.Fatal("HR wajib setup 2FA")
	}
	hr.do("POST", "/auth/activate", fmt.Sprintf(`{"token":"%s","new_password":"HrPassw0rd!x2","accept_privacy":true}`, token)).expect(t, 400) // one-time
	hr.do("GET", "/org-nothing", "").expect(t, 404)
	res = hr.do("POST", "/auth/2fa/setup", "")
	res.expect(t, 200)
	hrSecret := res.str("data.secret")
	hr.do("POST", "/auth/2fa/confirm", fmt.Sprintf(`{"code":"%s"}`, codeAt(t, hrSecret, 0))).expect(t, 200)
	hr.do("GET", "/system/roles", "").expect(t, 403) // tidak punya system.manage -> ACCESS_DENIED
	hr.do("GET", "/system/audit-logs", "").expect(t, 200)

	// 6. audit log
	res = admin.do("GET", "/system/audit-logs?per_page=100", "")
	res.expect(t, 200)
	actions := map[string]bool{}
	for _, r := range res.list("data") {
		actions[r.(map[string]any)["action"].(string)] = true
	}
	for _, want := range []string{"LOGIN_SUCCESS", "2FA_ENABLED", "ROLE_CREATED", "ROLE_UPDATED", "USER_CREATED",
		"ACCOUNT_ACTIVATED", "PRIVACY_NOTICE_ACCEPTED", "ACCESS_DENIED", "LOGOUT", "LOGIN_FAILED"} {
		if !actions[want] {
			t.Errorf("audit log tidak memuat %s", want)
		}
	}

	// 7. reset 2FA (prioritas tinggi) -> token StageFull lama milik HR harus langsung ditolak!
	admin.do("POST", "/system/users/"+hrUserID+"/reset-2fa", `{"reason":"x"}`).expect(t, 400)
	admin.do("POST", "/system/users/"+hrUserID+"/reset-2fa", `{"reason":"Verifikasi KTP tatap muka"}`).expect(t, 200)
	hr.do("GET", "/system/audit-logs", "").expect(t, 401)
	res = admin.do("GET", "/system/audit-logs?action=2FA_RESET&severity=HIGH", "")
	if len(res.list("data")) != 1 {
		t.Fatal("audit 2FA_RESET tidak tercatat sebagai HIGH")
	}
	admin.do("POST", "/auth/logout", "").expect(t, 200)
	admin.do("POST", "/auth/login", `{"email":"root@example.com","password":"RootPassw0rd!x"}`).expect(t, 200)
	admin.do("POST", "/auth/2fa/verify", fmt.Sprintf(`{"code":"%s"}`, recovery)).expect(t, 200)
	admin.do("POST", "/auth/logout", "").expect(t, 200)
	admin.do("POST", "/auth/login", `{"email":"root@example.com","password":"RootPassw0rd!x"}`).expect(t, 200)
	admin.do("POST", "/auth/2fa/verify", fmt.Sprintf(`{"code":"%s"}`, recovery)).expect(t, 401) // recovery code sekali pakai

	// 8. refresh token rotation + reuse detection
	c := newClient(t, ts.URL)
	c.do("POST", "/auth/login", `{"email":"hr@example.com","password":"HrPassw0rd!x"}`).expect(t, 200)
	old := c.cookie("hris_refresh")
	c.do("POST", "/auth/refresh", "").expect(t, 200)
	if c.cookie("hris_refresh") == old {
		t.Fatal("refresh token harus dirotasi")
	}
	reuse := newClient(t, ts.URL)
	reuse.setCookie("hris_refresh", old)
	reuse.do("POST", "/auth/refresh", "").expect(t, 401)
	c.do("POST", "/auth/refresh", "").expect(t, 401) // seluruh family dicabut

	// 9. lockout setelah 5 kali gagal
	l := newClient(t, ts.URL)
	for i := 0; i < 5; i++ {
		l.do("POST", "/auth/login", `{"email":"hr@example.com","password":"Wrong-password1"}`).expect(t, 401)
	}
	l.do("POST", "/auth/login", `{"email":"hr@example.com","password":"HrPassw0rd!x"}`).expect(t, 423)

	// 10. CSRF origin & audit log append-only
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/auth/logout", nil)
	req.Header.Set("Origin", "http://evil.test")
	resp, err := http.DefaultClient.Do(req)
	if err != nil || resp.StatusCode != 403 {
		t.Fatalf("origin asing harus ditolak: %v %v", err, resp)
	}
	if _, err := pool.Exec(ctx, `UPDATE audit_logs SET action='X'`); err == nil {
		t.Fatal("UPDATE audit_logs seharusnya ditolak")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM audit_logs`); err == nil {
		t.Fatal("DELETE audit_logs seharusnya ditolak")
	}
}

func codeAt(t *testing.T, secret string, offsetSec int) string {
	t.Helper()
	c, err := totp.GenerateCodeCustom(secret, time.Now().Add(time.Duration(offsetSec)*time.Second),
		totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// ---------- helper klien ----------

type client struct {
	t    *testing.T
	base string
	hc   *http.Client
}

func newClient(t *testing.T, base string) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: base, hc: &http.Client{Jar: jar}}
}

func (c *client) cookie(name string) string {
	u, _ := url.Parse(c.base + "/api/v1/auth/")
	for _, ck := range c.hc.Jar.Cookies(u) {
		if ck.Name == name {
			return ck.Value
		}
	}
	return ""
}

func (c *client) setCookie(name, val string) {
	u, _ := url.Parse(c.base + "/api/v1/auth/")
	c.hc.Jar.SetCookies(u, []*http.Cookie{{Name: name, Value: val, Path: "/api/v1/auth"}})
}

type result struct {
	status int
	body   map[string]any
	raw    string
}

func (c *client) do(method, path, body string) *result {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, _ := http.NewRequest(method, c.base+"/api/v1"+path, rd)
	req.Header.Set("Content-Type", "application/json")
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

func (r *result) expect(t *testing.T, status int) {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d (diharapkan %d): %s", r.status, status, r.raw)
	}
}

func (r *result) get(path string) any {
	var cur any = r.body
	for _, p := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[p]
	}
	return cur
}
func (r *result) str(p string) string { s, _ := r.get(p).(string); return s }
func (r *result) bool(p string) bool  { b, _ := r.get(p).(bool); return b }
func (r *result) list(p string) []any { l, _ := r.get(p).([]any); return l }

// ---------- SMTP sink ----------

type smtpSink struct {
	addr string
	mu   sync.Mutex
	msgs []string
}

func newSMTPSink(t *testing.T) *smtpSink {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &smtpSink{addr: ln.Addr().String()}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()
	return s
}

func (s *smtpSink) serve(conn net.Conn) {
	defer conn.Close()
	rd := bufio.NewReader(conn)
	fmt.Fprint(conn, "220 sink ESMTP\r\n")
	var data strings.Builder
	inData := false
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			return
		}
		if inData {
			if line == ".\r\n" {
				inData = false
				s.mu.Lock()
				s.msgs = append(s.msgs, data.String())
				s.mu.Unlock()
				fmt.Fprint(conn, "250 OK\r\n")
				continue
			}
			data.WriteString(line)
			continue
		}
		cmd := strings.ToUpper(strings.TrimSpace(line))
		switch {
		case strings.HasPrefix(cmd, "EHLO"), strings.HasPrefix(cmd, "HELO"):
			fmt.Fprint(conn, "250 sink\r\n")
		case strings.HasPrefix(cmd, "DATA"):
			inData = true
			data.Reset()
			fmt.Fprint(conn, "354 go\r\n")
		case strings.HasPrefix(cmd, "QUIT"):
			fmt.Fprint(conn, "221 bye\r\n")
			return
		default:
			fmt.Fprint(conn, "250 OK\r\n")
		}
	}
}

var tokenRe = regexp.MustCompile(`activate\?token=([A-Za-z0-9_-]+)`)

func (s *smtpSink) token(t *testing.T) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.msgs) == 0 {
		t.Fatal("tidak ada email diterima")
	}
	m := tokenRe.FindStringSubmatch(s.msgs[len(s.msgs)-1])
	if m == nil {
		t.Fatal("token aktivasi tidak ditemukan di email")
	}
	return m[1]
}
