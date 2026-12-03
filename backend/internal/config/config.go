package config

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env         string
	HTTPAddr    string
	DatabaseURL string

	JWTSecret []byte

	// EncryptionKeys: versi -> kunci AES-256. EncryptionCurrent dipakai untuk enkripsi baru.
	EncryptionKeys    map[byte][]byte
	EncryptionCurrent byte

	CookieSecure   bool
	CookieDomain   string
	AllowedOrigins []string
	FrontendURL    string

	SMTPAddr string
	MailFrom string

	BootstrapEmail    string
	BootstrapPassword string
	BootstrapName     string

	PrivacyNoticeVersion string
	TOTPIssuer           string
}

// Load membaca konfigurasi dari environment (setelah memuat file .env jika ada).
func Load() (*Config, error) {
	for _, p := range []string{".env", "../.env"} {
		loadDotEnv(p)
	}
	c := &Config{
		Env:                  get("APP_ENV", "development"),
		HTTPAddr:             get("HTTP_ADDR", ":8080"),
		DatabaseURL:          get("DATABASE_URL", "postgres://hris:hris_dev_password@localhost:5432/hris?sslmode=disable"),
		CookieDomain:         get("COOKIE_DOMAIN", ""),
		FrontendURL:          strings.TrimRight(get("FRONTEND_URL", "http://localhost:3000"), "/"),
		SMTPAddr:             get("SMTP_ADDR", "localhost:1025"),
		MailFrom:             get("MAIL_FROM", "HRIS <no-reply@hris.local>"),
		BootstrapEmail:       strings.ToLower(get("BOOTSTRAP_ADMIN_EMAIL", "")),
		BootstrapPassword:    get("BOOTSTRAP_ADMIN_PASSWORD", ""),
		BootstrapName:        get("BOOTSTRAP_ADMIN_NAME", "Super Admin"),
		PrivacyNoticeVersion: get("PRIVACY_NOTICE_VERSION", "2026-01"),
		TOTPIssuer:           get("TOTP_ISSUER", "HRIS"),
	}
	c.CookieSecure, _ = strconv.ParseBool(get("COOKIE_SECURE", "false"))
	for _, o := range strings.Split(get("ALLOWED_ORIGINS", c.FrontendURL), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}

	secret := get("JWT_SECRET", "")
	if len(secret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET wajib diisi minimal 32 karakter")
	}
	c.JWTSecret = []byte(secret)

	// Format: "1:<base64-32-byte>,2:<base64-32-byte>"; kunci versi tertinggi dipakai untuk enkripsi baru.
	keys := get("ENCRYPTION_KEYS", "")
	if keys == "" {
		return nil, fmt.Errorf("ENCRYPTION_KEYS wajib diisi (format: 1:<base64 32 byte>)")
	}
	c.EncryptionKeys = map[byte][]byte{}
	for _, part := range strings.Split(keys, ",") {
		v, b64, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok {
			return nil, fmt.Errorf("ENCRYPTION_KEYS: format salah")
		}
		ver, err := strconv.ParseUint(v, 10, 8)
		if err != nil || ver == 0 {
			return nil, fmt.Errorf("ENCRYPTION_KEYS: versi kunci tidak valid")
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("ENCRYPTION_KEYS: kunci versi %d harus base64 dari 32 byte", ver)
		}
		c.EncryptionKeys[byte(ver)] = raw
		if byte(ver) > c.EncryptionCurrent {
			c.EncryptionCurrent = byte(ver)
		}
	}
	if c.Env == "production" && !c.CookieSecure {
		return nil, fmt.Errorf("COOKIE_SECURE wajib true pada production")
	}
	return c, nil
}

func get(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, exists := os.LookupEnv(k); !exists {
			os.Setenv(k, v)
		}
	}
}
