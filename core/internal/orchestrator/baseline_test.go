package orchestrator

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRunnerCapturesBaselineResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Test", "baseline")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte("safe response"))
	}))
	defer server.Close()

	response, err := NewRunner(nil).Run(context.Background(), Request{URL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusAccepted || string(response.Body) != "safe response" {
		t.Fatalf("unexpected baseline response: %#v", response)
	}
	if response.Headers.Get("X-Test") != "baseline" {
		t.Fatalf("response headers were not captured: %#v", response.Headers)
	}
}

func TestRunnerHonorsCancellation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewRunner(nil).Run(ctx, Request{URL: server.URL}); err == nil {
		t.Fatal("expected cancellation error")
	}
}
