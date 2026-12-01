package probes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestIdempotencyProbeDetectsMultipleConcurrentSuccesses(t *testing.T) {
	var accepted atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if accepted.Add(1) == 1 {
			w.WriteHeader(http.StatusCreated)
			return
		}
		// The intentionally vulnerable implementation accepts every replay
		// after the calm baseline request.
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	probe := IdempotencyProbe{URL: server.URL, Method: http.MethodPost, Concurrency: 4}
	baseline, err := probe.Baseline(context.Background(), http.DefaultClient)
	if err != nil || baseline.StatusCode != http.StatusCreated {
		t.Fatalf("baseline failed: %#v %v", baseline, err)
	}
	barrier, _ := NewBarrier(probe.Concurrency)
	result, err := probe.ExecuteUnderLoad(context.Background(), http.DefaultClient, barrier)
	if err != nil {
		t.Fatal(err)
	}
	if !result.InvariantBroken || len(result.Responses) != probe.Concurrency {
		t.Fatalf("expected race violation, got %#v", result)
	}
}

func TestErrorLeakProbeDetectsStressOnlyMarker(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			_, _ = w.Write([]byte("normal error"))
			return
		}
		_, _ = w.Write([]byte("panic at /srv/internal/secret.go"))
	}))
	defer server.Close()
	probe := ErrorLeakProbe{URL: server.URL, Concurrency: 3, Marker: "/srv/internal/secret.go"}
	baseline, err := probe.Baseline(context.Background(), http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	barrier, _ := NewBarrier(probe.Concurrency)
	result, err := probe.ExecuteUnderLoad(context.Background(), http.DefaultClient, barrier)
	if err != nil {
		t.Fatal(err)
	}
	if !result.InvariantBroken || len(result.Responses) != probe.Concurrency {
		t.Fatalf("expected stress-only leak, got %#v", result)
	}
	if len(result.Responses) == 0 || string(baseline.Body) == "" {
		t.Fatal("expected baseline and stress responses")
	}
}
