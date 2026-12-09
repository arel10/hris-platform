package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
)

// Cipher mengenkripsi field sensitif dengan AES-256-GCM.
// Format ciphertext: [key_version (1 byte)] [nonce (12 byte)] [ciphertext+tag].
type Cipher struct {
	keys    map[byte]cipher.AEAD
	current byte
	// blindKey: kunci HMAC stabil (dari versi kunci terendah) agar blind index tetap konsisten saat rotasi.
	blindKey []byte
}

func NewCipher(keys map[byte][]byte, current byte) (*Cipher, error) {
	return NewCipherWithBlindKey(keys, current, nil)
}

// NewCipherWithBlindKey memisahkan kunci HMAC blind index dari ENCRYPTION_KEYS agar kunci AES
// yang dikompromikan dapat dicabut tanpa merusak pencarian blind index.
func NewCipherWithBlindKey(keys map[byte][]byte, current byte, explicitBlindKey []byte) (*Cipher, error) {
	if current == 0 {
		return nil, errors.New("versi kunci enkripsi aktif tidak valid (0)")
	}
	c := &Cipher{keys: map[byte]cipher.AEAD{}, current: current}
	var lowest byte
	for v, k := range keys {
		if v == 0 {
			return nil, errors.New("versi kunci enkripsi 0 tidak diizinkan")
		}
		if lowest == 0 || v < lowest {
			lowest = v
		}
		block, err := aes.NewCipher(k)
		if err != nil {
			return nil, err
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return nil, err
		}
		c.keys[v] = gcm
	}
	if _, ok := c.keys[current]; !ok {
		return nil, errors.New("kunci enkripsi aktif tidak ditemukan")
	}
	if len(explicitBlindKey) > 0 {
		if len(explicitBlindKey) != 32 {
			return nil, errors.New("blind index key harus 32 byte")
		}
		c.blindKey = append([]byte(nil), explicitBlindKey...)
	} else {
		mac := hmac.New(sha256.New, keys[lowest])
		mac.Write([]byte("hris:blind-index:v1"))
		c.blindKey = mac.Sum(nil)
	}
	return c, nil
}

// AAD membentuk Additional Authenticated Data terstandar dari ID entitas dan nama field.
func AAD(entityID [16]byte, field string) []byte {
	out := make([]byte, 0, len(entityID)+len(field))
	out = append(out, entityID[:]...)
	return append(out, field...)
}

// BlindIndex menghasilkan HMAC-SHA256 (hex) deterministik untuk pencarian/cek duplikasi tanpa dekripsi.
func (c *Cipher) BlindIndex(value string) string {
	mac := hmac.New(sha256.New, c.blindKey)
	mac.Write([]byte(value))
	return hex.EncodeToString(mac.Sum(nil))
}

// CurrentVersion mengembalikan versi kunci enkripsi yang sedang aktif untuk penulisan baru.
func (c *Cipher) CurrentVersion() byte { return c.current }

// KeyVersion mengekstrak byte versi kunci dari ciphertext yang sudah terenkripsi.
func KeyVersion(data []byte) (byte, error) {
	if len(data) < 1 || data[0] == 0 {
		return 0, errors.New("ciphertext tidak valid")
	}
	return data[0], nil
}

// NeedsRotation bernilai true bila ciphertext non-kosong masih memakai versi kunci selain versi aktif.
func (c *Cipher) NeedsRotation(data []byte) bool {
	return len(data) > 0 && data[0] != c.current
}

// Rotate mendekripsi ciphertext versi lama dan mengenkripsi ulang dengan versi kunci aktif serta AAD yang sama.
// Mengembalikan (data, false, nil) tanpa perubahan jika data kosong atau sudah memakai versi terbaru.
func (c *Cipher) Rotate(data, aad []byte) ([]byte, bool, error) {
	if !c.NeedsRotation(data) {
		return data, false, nil
	}
	plain, err := c.Decrypt(data, aad)
	if err != nil {
		return nil, false, err
	}
	reenc, err := c.Encrypt(plain, aad)
	if err != nil {
		return nil, false, err
	}
	verify, err := c.Decrypt(reenc, aad)
	if err != nil || string(verify) != string(plain) {
		return nil, false, errors.New("verifikasi dekripsi pasca-rotasi gagal")
	}
	return reenc, true, nil
}

// Encrypt menerima additional data (misal ID entitas) agar ciphertext terikat ke konteksnya.
func (c *Cipher) Encrypt(plaintext, aad []byte) ([]byte, error) {
	gcm := c.keys[c.current]
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := append([]byte{c.current}, nonce...)
	return gcm.Seal(out, nonce, plaintext, aad), nil
}

func (c *Cipher) Decrypt(data, aad []byte) ([]byte, error) {
	if len(data) < 1 {
		return nil, errors.New("ciphertext tidak valid")
	}
	gcm, ok := c.keys[data[0]]
	if !ok {
		return nil, fmt.Errorf("versi kunci %d tidak dikenal", data[0])
	}
	ns := gcm.NonceSize()
	if len(data) < 1+ns+gcm.Overhead() {
		return nil, errors.New("ciphertext tidak valid")
	}
	return gcm.Open(nil, data[1:1+ns], data[1+ns:], aad)
}

// RandomToken menghasilkan token acak 256-bit (base64url) memakai crypto/rand.
func RandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken: SHA-256 hex; hanya hash yang disimpan di database.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NewRecoveryCode menghasilkan kode format XXXXX-XXXXX (alfabet tanpa karakter ambigu).
func NewRecoveryCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 10)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 0, 11)
	for i, x := range b {
		if i == 5 {
			out = append(out, '-')
		}
		out = append(out, alphabet[int(x)%len(alphabet)])
	}
	return string(out), nil
}
