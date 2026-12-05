// Package storage menyediakan abstraksi object storage privat (S3-compatible / MinIO).
package storage

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// ErrNotConfigured dikembalikan saat object storage belum dikonfigurasi/terjangkau.
var ErrNotConfigured = errors.New("object storage tidak tersedia")

// ObjectStore adalah port yang dipakai modul domain; implementasi nyata: MinIO.
type ObjectStore interface {
	Put(ctx context.Context, key string, data []byte, contentType string) error
	PresignGet(ctx context.Context, key, downloadName string, ttl time.Duration) (string, error)
	Delete(ctx context.Context, key string) error
}

type Config struct {
	Endpoint       string
	PublicEndpoint string // opsional: host publik untuk tanda tangan Pre-signed URL bila berbeda dari Endpoint internal Docker
	AccessKey      string
	SecretKey      string
	UseSSL         bool
	PublicUseSSL   bool
	Bucket         string
	Region         string
}

type MinIO struct {
	client  *minio.Client
	presign *minio.Client
	bucket  string
}

func NewMinIO(cfg Config) (*MinIO, error) {
	if strings.TrimSpace(cfg.Endpoint) == "" {
		return nil, ErrNotConfigured
	}
	region := cfg.Region
	if region == "" {
		region = "us-east-1"
	}
	cli, err := minio.New(cfg.Endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: cfg.UseSSL,
		Region: region,
	})
	if err != nil {
		return nil, err
	}
	presign := cli
	if pub := strings.TrimSpace(cfg.PublicEndpoint); pub != "" && pub != cfg.Endpoint {
		p, err := minio.New(pub, &minio.Options{
			Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
			Secure: cfg.PublicUseSSL,
			Region: region, // region diset eksplisit agar signing tidak butuh network lookup ke endpoint publik
		})
		if err != nil {
			return nil, err
		}
		presign = p
	}
	return &MinIO{client: cli, presign: presign, bucket: cfg.Bucket}, nil
}

func (m *MinIO) Put(ctx context.Context, key string, data []byte, contentType string) error {
	_, err := m.client.PutObject(ctx, m.bucket, key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: contentType})
	return err
}

// PresignGet membuat URL unduh sementara (3-5 menit); nama file dipaksa lewat Content-Disposition.
func (m *MinIO) PresignGet(ctx context.Context, key, downloadName string, ttl time.Duration) (string, error) {
	params := url.Values{}
	params.Set("response-content-disposition", `attachment; filename="`+sanitizeFilename(downloadName)+`"`)
	u, err := m.presign.PresignedGetObject(ctx, m.bucket, key, ttl, params)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

func (m *MinIO) Delete(ctx context.Context, key string) error {
	return m.client.RemoveObject(ctx, m.bucket, key, minio.RemoveObjectOptions{})
}

func sanitizeFilename(n string) string {
	out := make([]rune, 0, len(n))
	for _, r := range n {
		switch r {
		case '"', '\\', '\r', '\n', '/':
			out = append(out, '_')
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

// Unavailable adalah ObjectStore pengganti saat MinIO tidak dikonfigurasi; semua operasi gagal dengan ErrNotConfigured.
type Unavailable struct{}

func (Unavailable) Put(context.Context, string, []byte, string) error { return ErrNotConfigured }
func (Unavailable) PresignGet(context.Context, string, string, time.Duration) (string, error) {
	return "", ErrNotConfigured
}
func (Unavailable) Delete(context.Context, string) error { return ErrNotConfigured }
