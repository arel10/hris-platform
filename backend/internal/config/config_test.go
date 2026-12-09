package config

import (
	"encoding/base64"
	"strings"
	"testing"
)

func setProdBaseEnv(t *testing.T) {
	t.Helper()
	key1 := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	blind := base64.StdEncoding.EncodeToString([]byte("fedcba9876543210fedcba9876543210"))
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://hris:prodpass@db.internal:5432/hris?sslmode=require")
	t.Setenv("JWT_SECRET", "prod-ultra-secret-signing-key-with-at-least-48-characters-1234")
	t.Setenv("ENCRYPTION_KEYS", "1:"+key1)
	t.Setenv("BLIND_INDEX_KEY", blind)
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("FRONTEND_URL", "https://hris.example.co.id")
	t.Setenv("ALLOWED_ORIGINS", "https://hris.example.co.id")
	t.Setenv("TRUSTED_PROXIES", "172.18.0.0/16")
	t.Setenv("S3_ENDPOINT", "s3.ap-southeast-3.amazonaws.com")
	t.Setenv("S3_USE_SSL", "true")
	t.Setenv("S3_PUBLIC_USE_SSL", "true")
	t.Setenv("S3_BUCKET_DOCUMENTS", "hris-documents")
	t.Setenv("S3_BUCKET_SELFIES", "hris-selfies")
	t.Setenv("S3_BUCKET_PAYSLIPS", "hris-payslips")
	t.Setenv("S3_SSE", "AES256")
	t.Setenv("BOOTSTRAP_ADMIN_PASSWORD", "")
}

func TestLoadProductionValid(t *testing.T) {
	setProdBaseEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("expected valid prod config, got %v", err)
	}
	if cfg.S3BucketPayslips != "hris-payslips" {
		t.Fatalf("expected S3BucketPayslips=hris-payslips, got %q", cfg.S3BucketPayslips)
	}
	if cfg.S3SSE != "AES256" {
		t.Fatalf("expected S3SSE=AES256, got %q", cfg.S3SSE)
	}
	if cfg.SMTPTLSMode != "required" {
		t.Fatalf("expected default prod SMTP_TLS_MODE=required, got %q", cfg.SMTPTLSMode)
	}
}

func TestLoadProductionGuards(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(t *testing.T)
		wantErr string
	}{
		{
			name:    "cookie_secure_false",
			mutate:  func(t *testing.T) { t.Setenv("COOKIE_SECURE", "false") },
			wantErr: "COOKIE_SECURE",
		},
		{
			name:    "db_ssl_disabled",
			mutate:  func(t *testing.T) { t.Setenv("DATABASE_URL", "postgres://hris:p@db:5432/hris?sslmode=disable") },
			wantErr: "sslmode=disable",
		},
		{
			name:    "http_frontend",
			mutate:  func(t *testing.T) { t.Setenv("FRONTEND_URL", "http://hris.example.co.id") },
			wantErr: "FRONTEND_URL",
		},
		{
			name:    "http_allowed_origin",
			mutate:  func(t *testing.T) { t.Setenv("ALLOWED_ORIGINS", "https://hris.example.co.id,http://evil.local") },
			wantErr: "ALLOWED_ORIGINS",
		},
		{
			name:    "missing_blind_index_key",
			mutate:  func(t *testing.T) { t.Setenv("BLIND_INDEX_KEY", "") },
			wantErr: "BLIND_INDEX_KEY",
		},
		{
			name:    "s3_no_ssl",
			mutate:  func(t *testing.T) { t.Setenv("S3_USE_SSL", "false") },
			wantErr: "S3_USE_SSL",
		},
		{
			name:    "placeholder_jwt_secret",
			mutate:  func(t *testing.T) { t.Setenv("JWT_SECRET", "CHANGE_ME_dev_only_jwt_secret_min_32_chars_long!!") },
			wantErr: "placeholder",
		},
		{
			name:    "invalid_s3_sse",
			mutate:  func(t *testing.T) { t.Setenv("S3_SSE", "KMS_INVALID") },
			wantErr: "S3_SSE",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setProdBaseEnv(t)
			tc.mutate(t)
			_, err := Load()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %q", tc.wantErr, err.Error())
			}
		})
	}
}
