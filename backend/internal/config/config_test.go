package config

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestProductionValidationRejectsInsecureDefaults(t *testing.T) {
	goodKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32))
	setValidProd := func() {
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://app:strong@db.internal:5432/hris?sslmode=require")
		t.Setenv("JWT_SECRET", "prod_random_secret_not_placeholder_min_32_chars!")
		t.Setenv("ENCRYPTION_KEYS", "1:"+goodKey)
		t.Setenv("COOKIE_SECURE", "true")
		t.Setenv("FRONTEND_URL", "https://hris.company.id")
		t.Setenv("ALLOWED_ORIGINS", "https://hris.company.id")
		t.Setenv("S3_ENDPOINT", "s3.company.id")
		t.Setenv("S3_USE_SSL", "true")
		t.Setenv("S3_PUBLIC_USE_SSL", "true")
	}

	setValidProd()
	cfg, err := Load()
	if err != nil {
		t.Fatalf("konfigurasi prod valid ditolak: %v", err)
	}
	if cfg.SMTPTLSMode != "required" {
		t.Fatalf("default SMTP_TLS_MODE di prod harus required, got %s", cfg.SMTPTLSMode)
	}

	// Typo boolean harus gagal, bukan diam-diam jadi false.
	setValidProd()
	t.Setenv("COOKIE_SECURE", "yes")
	if _, err := Load(); err == nil {
		t.Fatal("boolean typo harus ditolak")
	}

	// sslmode=disable harus ditolak di production.
	setValidProd()
	t.Setenv("DATABASE_URL", "postgres://app:strong@db:5432/hris?sslmode=disable")
	if _, err := Load(); err == nil {
		t.Fatal("sslmode=disable harus ditolak di production")
	}

	// Duplicate encryption key version harus ditolak.
	setValidProd()
	t.Setenv("ENCRYPTION_KEYS", "1:"+goodKey+",1:"+goodKey)
	if _, err := Load(); err == nil {
		t.Fatal("versi kunci enkripsi duplikat harus ditolak")
	}

	// Placeholder JWT secret harus ditolak di production.
	setValidProd()
	t.Setenv("JWT_SECRET", "CHANGE_ME_dev_only_jwt_secret_min_32_chars_long!!")
	if _, err := Load(); err == nil {
		t.Fatal("placeholder JWT_SECRET harus ditolak di production")
	}
}
