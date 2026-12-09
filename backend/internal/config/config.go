package config

import (
	"bufio"
	"encoding/base64"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env         string
	HTTPAddr    string
	DatabaseURL string
	DBMaxConns  int32
	DBMinConns  int32

	JWTSecret []byte

	// EncryptionKeys: versi -> kunci AES-256. EncryptionCurrent dipakai untuk enkripsi baru.
	EncryptionKeys    map[byte][]byte
	EncryptionCurrent byte
	// BlindIndexKey: kunci HMAC terpisah untuk blind index (opsional; fallback ke versi kunci terendah bila kosong).
	BlindIndexKey []byte

	CookieSecure   bool
	CookieDomain   string
	AllowedOrigins []string
	TrustedProxies []netip.Prefix
	FrontendURL    string

	SMTPAddr    string
	SMTPUser    string
	SMTPPass    string
	SMTPTLSMode string // required | opportunistic | none
	MailFrom    string

	BootstrapEmail    string
	BootstrapPassword string
	BootstrapName     string

	PrivacyNoticeVersion string
	TOTPIssuer           string

	// Object storage (MinIO / S3-compatible). Endpoint kosong = fitur dokumen dinonaktifkan.
	S3Endpoint       string
	S3PublicEndpoint string
	S3AccessKey      string
	S3SecretKey      string
	S3UseSSL         bool
	S3PublicUseSSL   bool
	S3Bucket         string
	S3BucketSelfies  string
	S3BucketPayslips string
	S3SSE            string // "" atau "AES256" (SSE-S3 untuk object storage yang mendukung)
	S3Region         string
}

var devPlaceholderSecrets = []string{
	"CHANGE_ME_dev_only",
	"ChangeMe!2026Admin",
	"AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=",
}

// Load membaca konfigurasi dari environment (memuat .env hanya di luar production).
func Load() (*Config, error) {
	if os.Getenv("APP_ENV") != "production" {
		for _, p := range []string{".env", "../.env"} {
			if err := loadDotEnv(p); err != nil {
				return nil, fmt.Errorf("membaca %s: %w", p, err)
			}
		}
	}
	env := get("APP_ENV", "development")
	defaultTLSMode := "opportunistic"
	if env == "production" {
		defaultTLSMode = "required"
	}
	defaultHTTPAddr := ":8080"
	if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
		defaultHTTPAddr = ":" + strings.TrimPrefix(port, ":")
	}
	defaultS3Endpoint := "localhost:9000"
	if env == "production" {
		defaultS3Endpoint = ""
	}
	s3Endpoint := defaultS3Endpoint
	if v, ok := os.LookupEnv("S3_ENDPOINT"); ok {
		s3Endpoint = strings.TrimSpace(v)
	}
	c := &Config{
		Env:                  env,
		HTTPAddr:             get("HTTP_ADDR", defaultHTTPAddr),
		DatabaseURL:          get("DATABASE_URL", "postgres://hris:hris_dev_password@localhost:5432/hris?sslmode=disable"),
		CookieDomain:         get("COOKIE_DOMAIN", ""),
		FrontendURL:          strings.TrimRight(get("FRONTEND_URL", "http://localhost:3000"), "/"),
		SMTPAddr:             get("SMTP_ADDR", "localhost:1025"),
		SMTPUser:             get("SMTP_USER", ""),
		SMTPPass:             get("SMTP_PASS", ""),
		SMTPTLSMode:          strings.ToLower(get("SMTP_TLS_MODE", defaultTLSMode)),
		MailFrom:             get("MAIL_FROM", "HRIS <no-reply@hris.local>"),
		BootstrapEmail:       strings.ToLower(get("BOOTSTRAP_ADMIN_EMAIL", "")),
		BootstrapPassword:    get("BOOTSTRAP_ADMIN_PASSWORD", ""),
		BootstrapName:        get("BOOTSTRAP_ADMIN_NAME", "Super Admin"),
		PrivacyNoticeVersion: get("PRIVACY_NOTICE_VERSION", "2026-01"),
		TOTPIssuer:           get("TOTP_ISSUER", "HRIS"),
		S3Endpoint:           s3Endpoint,
		S3PublicEndpoint:     get("S3_PUBLIC_ENDPOINT", ""),
		S3AccessKey:          get("S3_ACCESS_KEY", get("MINIO_ROOT_USER", "")),
		S3SecretKey:          get("S3_SECRET_KEY", get("MINIO_ROOT_PASSWORD", "")),
		S3Bucket:             get("S3_BUCKET_DOCUMENTS", "hris-documents"),
		S3BucketSelfies:      get("S3_BUCKET_SELFIES", "hris-selfies"),
		S3BucketPayslips:     get("S3_BUCKET_PAYSLIPS", ""),
		S3SSE:                strings.ToUpper(strings.TrimSpace(get("S3_SSE", ""))),
		S3Region:             get("S3_REGION", "us-east-1"),
	}
	if c.S3BucketPayslips == "" {
		c.S3BucketPayslips = c.S3Bucket
	}
	switch c.S3SSE {
	case "", "AES256":
	default:
		return nil, fmt.Errorf("S3_SSE tidak valid: %s (gunakan kosong atau AES256)", c.S3SSE)
	}
	var err error
	if c.S3UseSSL, err = parseBoolEnv("S3_USE_SSL", false); err != nil {
		return nil, err
	}
	if c.S3PublicUseSSL, err = parseBoolEnv("S3_PUBLIC_USE_SSL", c.S3UseSSL); err != nil {
		return nil, err
	}
	if c.CookieSecure, err = parseBoolEnv("COOKIE_SECURE", false); err != nil {
		return nil, err
	}
	if c.DBMaxConns, err = parseInt32Env("DB_MAX_CONNS", 0); err != nil {
		return nil, err
	}
	if c.DBMinConns, err = parseInt32Env("DB_MIN_CONNS", 0); err != nil {
		return nil, err
	}
	for o := range strings.SplitSeq(get("ALLOWED_ORIGINS", c.FrontendURL), ",") {
		if o = strings.TrimRight(strings.TrimSpace(o), "/"); o != "" {
			c.AllowedOrigins = append(c.AllowedOrigins, o)
		}
	}
	// Default trusted proxies: loopback saja (aman untuk BFF lokal; produksi wajib set CIDR eksplisit).
	for raw := range strings.SplitSeq(get("TRUSTED_PROXIES", "127.0.0.1/32,::1/128"), ",") {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		pfx, perr := parseProxyPrefix(raw)
		if perr != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES tidak valid (%s): %w", raw, perr)
		}
		c.TrustedProxies = append(c.TrustedProxies, pfx)
	}
	switch c.SMTPTLSMode {
	case "required", "opportunistic", "none":
	default:
		return nil, fmt.Errorf("SMTP_TLS_MODE tidak valid: %s (gunakan required, opportunistic, atau none)", c.SMTPTLSMode)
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
	for part := range strings.SplitSeq(keys, ",") {
		v, b64, ok := strings.Cut(strings.TrimSpace(part), ":")
		if !ok {
			return nil, fmt.Errorf("ENCRYPTION_KEYS: format salah")
		}
		ver, err := strconv.ParseUint(v, 10, 8)
		if err != nil || ver == 0 {
			return nil, fmt.Errorf("ENCRYPTION_KEYS: versi kunci tidak valid")
		}
		if _, dup := c.EncryptionKeys[byte(ver)]; dup {
			return nil, fmt.Errorf("ENCRYPTION_KEYS: versi kunci %d duplikat", ver)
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
	if bKey := get("BLIND_INDEX_KEY", ""); bKey != "" {
		raw, err := base64.StdEncoding.DecodeString(bKey)
		if err != nil || len(raw) != 32 {
			return nil, fmt.Errorf("BLIND_INDEX_KEY harus base64 dari 32 byte")
		}
		c.BlindIndexKey = raw
	}
	if c.Env == "production" {
		if err := validateProduction(c, secret, keys, get("BLIND_INDEX_KEY", "")); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func validateProduction(c *Config, jwtSecret, encKeys, blindKeyRaw string) error {
	if !c.CookieSecure {
		return fmt.Errorf("COOKIE_SECURE wajib true pada production")
	}
	if os.Getenv("DATABASE_URL") == "" {
		return fmt.Errorf("DATABASE_URL wajib diisi secara eksplisit pada production")
	}
	if strings.Contains(strings.ToLower(c.DatabaseURL), "sslmode=disable") {
		return fmt.Errorf("DATABASE_URL tidak boleh memakai sslmode=disable pada production")
	}
	if !strings.HasPrefix(c.FrontendURL, "https://") {
		return fmt.Errorf("FRONTEND_URL wajib menggunakan https:// pada production")
	}
	for _, o := range c.AllowedOrigins {
		if !strings.HasPrefix(o, "https://") {
			return fmt.Errorf("ALLOWED_ORIGINS wajib menggunakan https:// pada production (%s)", o)
		}
	}
	if len(c.BlindIndexKey) != 32 {
		return fmt.Errorf("BLIND_INDEX_KEY wajib diisi (base64 32 byte terpisah dari ENCRYPTION_KEYS) pada production")
	}
	if len(c.TrustedProxies) == 0 {
		return fmt.Errorf("TRUSTED_PROXIES wajib diisi pada production")
	}
	if c.S3Endpoint != "" && (!c.S3UseSSL || !c.S3PublicUseSSL) {
		return fmt.Errorf("S3_USE_SSL dan S3_PUBLIC_USE_SSL wajib true pada production")
	}
	for _, bad := range devPlaceholderSecrets {
		if strings.Contains(jwtSecret, bad) || strings.Contains(encKeys, bad) || strings.Contains(blindKeyRaw, bad) || strings.Contains(c.BootstrapPassword, bad) {
			return fmt.Errorf("secret placeholder dari .env.example tidak boleh digunakan pada production")
		}
	}
	return nil
}

func parseBoolEnv(key string, def bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, fmt.Errorf("%s harus boolean valid (true/false): %w", key, err)
	}
	return b, nil
}

func parseInt32Env(key string, def int32) (int32, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 32)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s harus bilangan bulat non-negatif", key)
	}
	return int32(n), nil
}

func parseProxyPrefix(raw string) (netip.Prefix, error) {
	if strings.Contains(raw, "/") {
		return netip.ParsePrefix(raw)
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Prefix{}, err
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func get(k, def string) string {
	if v, ok := os.LookupEnv(k); ok && v != "" {
		return v
	}
	return def
}

func loadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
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
			_ = os.Setenv(k, v)
		}
	}
	return sc.Err()
}
