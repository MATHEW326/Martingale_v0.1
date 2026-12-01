package swarm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestPoolRunsJobsConcurrentlyAndRespectsAllowlist(t *testing.T) {
	var active, peak atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := active.Add(1)
		for {
			old := peak.Load()
			if current <= old || peak.CompareAndSwap(old, current) {
				break
			}
		}
		defer active.Add(-1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	pool, err := New(Config{Concurrency: 3, Allowlist: []string{"127.0.0.1"}})
	if err != nil {
		t.Fatal(err)
	}
	jobs := make(chan Job, 6)
	for i := 0; i < 6; i++ {
		req, requestErr := http.NewRequest(http.MethodGet, server.URL, nil)
		if requestErr != nil {
			t.Fatal(requestErr)
		}
		jobs <- Job{ID: i, Request: req}
	}
	close(jobs)
	results, err := pool.Run(context.Background(), jobs)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for result := range results {
		count++
		if result.Err != nil || result.StatusCode != http.StatusNoContent {
			t.Fatalf("unexpected result: %#v", result)
		}
	}
	if count != 6 || peak.Load() > 3 {
		t.Fatalf("expected six jobs and max concurrency of three, got jobs=%d peak=%d", count, peak.Load())
	}
}

func TestPoolRejectsNonAllowlistedTarget(t *testing.T) {
	pool, err := New(Config{Concurrency: 1, Allowlist: []string{"example.test"}})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodGet, "http://not-allowed.test/", nil)
	if err != nil {
		t.Fatal(err)
	}
	jobs := make(chan Job, 1)
	jobs <- Job{ID: 1, Request: req}
	close(jobs)
	results, err := pool.Run(context.Background(), jobs)
	if err != nil {
		t.Fatal(err)
	}
	result := <-results
	if result.Err == nil {
		t.Fatal("expected allowlist error")
	}
}

func TestPoolStopsWhenContextIsCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	pool, err := New(Config{Concurrency: 2, Allowlist: []string{"127.0.0.1"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	jobs := make(chan Job, 1)
	req, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	jobs <- Job{ID: 1, Request: req}
	close(jobs)
	results, err := pool.Run(ctx, jobs)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	for range results {
	}
}
