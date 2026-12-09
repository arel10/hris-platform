package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRunHealthcheck(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/readyz" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(status)
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	t.Setenv("HTTP_ADDR", addr)

	if err := runHealthcheck(); err != nil {
		t.Fatalf("expected healthy readyz (200), got %v", err)
	}

	status = http.StatusServiceUnavailable
	if err := runHealthcheck(); err == nil {
		t.Fatal("expected error when readyz returns 503")
	}
}
