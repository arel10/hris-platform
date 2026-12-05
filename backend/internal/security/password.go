package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/crypto/argon2"
)

// Parameter Argon2id sesuai spesifikasi: memory=64MB, iterations=3, parallelism=2, salt 16 byte.
const (
	argonMemoryKiB   = 64 * 1024
	argonIterations  = 3
	argonParallelism = 2
	argonSaltLen     = 16
	argonKeyLen      = 32

	minArgonMemoryKiB = 1024
	maxArgonMemoryKiB = 256 * 1024
	maxArgonIter      = 10
	maxArgonParallel  = 8
	MaxPasswordBytes  = 128
)

// argonSem membatasi jumlah eksekusi Argon2id paralel agar lonjakan login tidak menyebabkan OOM (64 MiB/call).
var argonSem = make(chan struct{}, max(2, min(8, runtime.GOMAXPROCS(0))))

func runArgon2(password, salt []byte, iterations, memory uint32, threads uint8, keyLen uint32) []byte {
	argonSem <- struct{}{}
	defer func() { <-argonSem }()
	return argon2.IDKey(password, salt, iterations, memory, threads, keyLen)
}

func HashPassword(password string) (string, error) {
	if len(password) > MaxPasswordBytes {
		return "", ErrWeakPassword
	}
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := runArgon2([]byte(password), salt, argonIterations, argonMemoryKiB, argonParallelism, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		argonMemoryKiB, argonIterations, argonParallelism,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func VerifyPassword(password, encoded string) bool {
	if len(password) > MaxPasswordBytes {
		return false
	}
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var version, m, t int
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	if m < minArgonMemoryKiB || m > maxArgonMemoryKiB || t < 1 || t > maxArgonIter || p < 1 || p > maxArgonParallel {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) < 8 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 {
		return false
	}
	got := runArgon2([]byte(password), salt, uint32(t), uint32(m), p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1
}

// dummyHash dihitung lazy agar tidak membebani waktu startup / test yang tidak memakai login.
var getDummyHash = sync.OnceValue(func() string {
	h, err := HashPassword("dummy-password-for-timing")
	if err != nil {
		panic("gagal menyiapkan dummy hash: " + err.Error())
	}
	return h
})

func BurnPasswordCheck(password string) {
	if len(password) > MaxPasswordBytes {
		password = password[:MaxPasswordBytes]
	}
	VerifyPassword(password, getDummyHash())
}

var ErrWeakPassword = errors.New("password minimal 10 karakter dan harus mengandung huruf besar, huruf kecil, serta angka atau simbol")

// ValidatePasswordPolicy: min 10 karakter, kombinasi huruf besar, kecil, dan angka/simbol.
func ValidatePasswordPolicy(pw string) error {
	if len([]rune(pw)) < 10 || len(pw) > 128 {
		return ErrWeakPassword
	}
	var upper, lower, other bool
	for _, r := range pw {
		switch {
		case unicode.IsUpper(r):
			upper = true
		case unicode.IsLower(r):
			lower = true
		default:
			other = true
		}
	}
	if !(upper && lower && other) {
		return ErrWeakPassword
	}
	return nil
}
