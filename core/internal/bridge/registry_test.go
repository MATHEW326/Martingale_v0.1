package bridge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRegistryUsesOpaqueHandlesAndCleansUp(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("ok"))
	}))
	defer server.Close()
	registry := NewRegistry()
	handle, err := registry.Create(server.URL, []string{"127.0.0.1"})
	if err != nil || handle == 0 {
		t.Fatalf("create failed: %d %v", handle, err)
	}
	response, err := registry.Baseline(context.Background(), handle)
	if err != nil || response.StatusCode != http.StatusAccepted {
		t.Fatalf("baseline failed: %#v %v", response, err)
	}
	if err := registry.Close(handle); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.Baseline(context.Background(), handle); err == nil {
		t.Fatal("expected closed handle to be unusable")
	}
}

func TestRegistryErrorLeakReturnsFinding(t *testing.T) {
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			_, _ = w.Write([]byte("normal"))
			return
		}
		_, _ = w.Write([]byte("panic /srv/internal/secret.go"))
	}))
	defer server.Close()
	registry := NewRegistry()
	handle, err := registry.Create(server.URL, []string{"127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	findings, err := registry.ErrorLeak(context.Background(), handle, "/srv/internal/secret.go", 3)
	if err != nil || len(findings) != 1 {
		t.Fatalf("expected one finding, got %#v %v", findings, err)
	}
}
