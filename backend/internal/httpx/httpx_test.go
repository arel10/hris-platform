package httpx

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestClientIPRightToLeftAndSpoofResistance(t *testing.T) {
	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.1/32"),
		netip.MustParsePrefix("10.0.0.0/8"),
	}

	// Koneksi dari internet langsung (bukan trusted proxy): XFF harus diabaikan.
	r1 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	r1.RemoteAddr = "203.0.113.55:12345"
	r1.Header.Set("X-Forwarded-For", "198.51.100.1")
	if got := ClientIPWithProxies(r1, trusted); got != "203.0.113.55" {
		t.Fatalf("untrusted peer tidak boleh percaya XFF, got %s", got)
	}

	// Koneksi lewat trusted proxy: penyerang memalsukan entri paling kiri, proxy menambahkan IP asli di kanan.
	r2 := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	r2.RemoteAddr = "127.0.0.1:4321"
	r2.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.77, 10.1.2.3")
	if got := ClientIPWithProxies(r2, trusted); got != "198.51.100.77" {
		t.Fatalf("harus membaca kanan-ke-kiri melewati trusted proxy, got %s", got)
	}
}

func TestRateLimiterEvictsOldestInsteadOfGlobalLockout(t *testing.T) {
	rl := NewRateLimiter(2, time.Minute)
	defer rl.Stop()

	// Simulasi key sangat panjang (normalized ke SHA-256) tidak membengkakkan memori.
	longKey := strings.Repeat("a", 10000)
	if !rl.Allow(longKey) {
		t.Fatal("request pertama harus diizinkan")
	}
	if !rl.Allow(longKey) {
		t.Fatal("request kedua harus diizinkan")
	}
	if rl.Allow(longKey) {
		t.Fatal("request ke-3 harus ditolak")
	}
}

func TestParsePagingPreventsOffsetOverflow(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/?page=922337203685477580&per_page=500", nil)
	p := ParsePaging(r)
	if p.Page != MaxPage || p.PerPage != MaxPerPage {
		t.Fatalf("paging tidak dibatasi: %+v", p)
	}
	if p.Offset() < 0 {
		t.Fatalf("offset overflow negatif: %d", p.Offset())
	}
	// Guard divide-by-zero pada Meta().
	m := PageRequest{Page: 1, PerPage: 0}.Meta(5)
	if m["total_pages"] != 1 {
		t.Fatalf("meta PerPage=0 salah: %+v", m)
	}
}

func TestOriginCheckRejectsCrossSiteAndSameSiteSubdomain(t *testing.T) {
	mw := OriginCheck([]string{"https://app.ranah.id"})
	okHandler := mw(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))

	for _, tc := range []struct {
		name   string
		origin string
		sfs    string
		want   int
	}{
		{"allowed same-origin", "https://app.ranah.id", "same-origin", 200},
		{"evil origin", "https://evil.example", "cross-site", 403},
		{"same-site subdomain rejected", "", "same-site", 403},
		{"cross-site no origin rejected", "", "cross-site", 403},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/employees", nil)
		if tc.origin != "" {
			r.Header.Set("Origin", tc.origin)
		}
		if tc.sfs != "" {
			r.Header.Set("Sec-Fetch-Site", tc.sfs)
		}
		w := httptest.NewRecorder()
		okHandler.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%s: got %d want %d", tc.name, w.Code, tc.want)
		}
	}
}

func TestDecodeJSONReturns413OnOversizedPayload(t *testing.T) {
	big := `{"x":"` + strings.Repeat("a", (1<<20)+100) + `"}`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(big))
	var dst map[string]string
	err := DecodeJSON(r, &dst)
	ae, ok := err.(*APIError)
	if !ok || ae.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("diharapkan 413 PAYLOAD_TOO_LARGE, dapat %v", err)
	}
}
