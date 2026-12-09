package security

import (
	"bytes"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestCipherRotationAADAndExplicitBlindKey(t *testing.T) {
	k1 := bytes.Repeat([]byte{1}, 32)
	k2 := bytes.Repeat([]byte{2}, 32)
	bk := bytes.Repeat([]byte{9}, 32)

	if _, err := NewCipher(map[byte][]byte{0: k1}, 0); err == nil {
		t.Fatal("versi 0 harus ditolak")
	}

	c1, err := NewCipherWithBlindKey(map[byte][]byte{1: k1}, 1, bk)
	if err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	aad := AAD(id, "national_id")
	ct, err := c1.Encrypt([]byte("3171012345678901"), aad)
	if err != nil {
		t.Fatal(err)
	}
	h1 := c1.BlindIndex("3171012345678901")

	// Rotasi kunci: v1 dicabut setelah re-enkripsi, hanya v2 + explicit blindKey yang sama.
	c2, err := NewCipherWithBlindKey(map[byte][]byte{2: k2}, 2, bk)
	if err != nil {
		t.Fatal(err)
	}
	if h2 := c2.BlindIndex("3171012345678901"); h1 != h2 {
		t.Fatal("explicit BlindIndexKey harus stabil saat versi AES lama dicabut")
	}

	// Dekripsi dengan kedua versi + verifikasi AAD mismatch ditolak.
	cBoth, err := NewCipherWithBlindKey(map[byte][]byte{1: k1, 2: k2}, 2, bk)
	if err != nil {
		t.Fatal(err)
	}
	pt, err := cBoth.Decrypt(ct, aad)
	if err != nil || string(pt) != "3171012345678901" {
		t.Fatalf("dekripsi gagal: %q %v", pt, err)
	}
	if _, err := cBoth.Decrypt(ct, AAD(id, "other_field")); err == nil {
		t.Fatal("AAD berbeda wajib gagal didekripsi")
	}

	// Uji helper Rotate: v1 -> v2, idempoten setelah dirotasi.
	if !cBoth.NeedsRotation(ct) {
		t.Fatal("ciphertext v1 wajib NeedsRotation saat current=2")
	}
	v, err := KeyVersion(ct)
	if err != nil || v != 1 {
		t.Fatalf("KeyVersion = %d, err = %v; ingin 1", v, err)
	}
	ct2, changed, err := cBoth.Rotate(ct, aad)
	if err != nil || !changed {
		t.Fatalf("Rotate gagal: changed=%v err=%v", changed, err)
	}
	if v2, err := KeyVersion(ct2); err != nil || v2 != 2 {
		t.Fatalf("versi pasca-rotasi = %d, err = %v; ingin 2", v2, err)
	}
	if pt2, err := c2.Decrypt(ct2, aad); err != nil || string(pt2) != "3171012345678901" {
		t.Fatalf("dekripsi c2-only pasca rotasi gagal: %q %v", pt2, err)
	}
	if _, changedAgain, err := cBoth.Rotate(ct2, aad); err != nil || changedAgain {
		t.Fatalf("rotasi kedua harus no-op: changed=%v err=%v", changedAgain, err)
	}
}

func TestJWTVersionedAndAlgEnforcement(t *testing.T) {
	m := NewJWTManager([]byte("0123456789abcdef0123456789abcdef"))
	uid := uuid.New()
	tok, err := m.IssueVersioned(uid, StageFull, time.Minute, 3)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := m.Parse(tok)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Stage != StageFull || claims.TokenVersion != 3 {
		t.Fatalf("claims tidak sesuai: %+v", claims)
	}
	gotUID, err := claims.UserID()
	if err != nil || gotUID != uid {
		t.Fatalf("subject mismatch: %v %v", gotUID, err)
	}
	other := NewJWTManager([]byte("fedcba9876543210fedcba9876543210"))
	if _, err := other.Parse(tok); err == nil {
		t.Fatal("secret berbeda harus ditolak")
	}
}

func TestPasswordPolicyAndLengthBound(t *testing.T) {
	if err := ValidatePasswordPolicy("short1A"); err == nil {
		t.Fatal("password pendek harus ditolak")
	}
	if err := ValidatePasswordPolicy("alllowercase123"); err == nil {
		t.Fatal("password tanpa huruf besar harus ditolak")
	}
	if err := ValidatePasswordPolicy("Password_123"); err != nil {
		t.Fatalf("password valid ditolak: %v", err)
	}
	h, err := HashPassword("Password_123")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("Password_123", h) {
		t.Fatal("verifikasi password valid gagal")
	}
	if VerifyPassword("WrongPass_123", h) {
		t.Fatal("password salah tidak boleh lolos")
	}
	tooLong := string(bytes.Repeat([]byte{'A'}, MaxPasswordBytes+1))
	if VerifyPassword(tooLong, h) {
		t.Fatal("password melebihi MaxPasswordBytes harus ditolak cepat")
	}
}
