package probes

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// Snapshot is the calm response used as the reference for differential checks.
type Snapshot struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
}

// Result contains all responses observed during one synchronized stress wave.
type Result struct {
	ProbeName       string
	Responses       []Snapshot
	InvariantBroken bool
	Evidence        string
}

// Probe is the common contract for concurrency-aware defensive checks.
type Probe interface {
	Name() string
	Baseline(context.Context, *http.Client) (Snapshot, error)
	ExecuteUnderLoad(context.Context, *http.Client, *Barrier) (Result, error)
}

// Barrier releases exactly Parties callers together. It is intentionally
// single-use because a probe represents one controlled stress wave.
type Barrier struct {
	parties    int
	arrived    int
	ready      chan struct{}
	release    chan struct{}
	readyOne   sync.Once
	releaseOne sync.Once
	mu         sync.Mutex
}

func NewBarrier(parties int) (*Barrier, error) {
	if parties <= 0 {
		return nil, fmt.Errorf("barrier requires at least one party")
	}
	return &Barrier{parties: parties, ready: make(chan struct{}), release: make(chan struct{})}, nil
}

func (b *Barrier) Wait(ctx context.Context) error {
	b.mu.Lock()
	b.arrived++
	if b.arrived == b.parties {
		b.readyOne.Do(func() { close(b.ready) })
	}
	b.mu.Unlock()
	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *Barrier) Ready() <-chan struct{} { return b.ready }

func (b *Barrier) Release() { b.releaseOne.Do(func() { close(b.release) }) }

// IdempotencyProbe checks whether concurrent replays produce more than one
// successful state mutation when the calm baseline allows one success.
type IdempotencyProbe struct {
	URL         string
	Method      string
	Body        []byte
	Concurrency int
}

func (p IdempotencyProbe) Name() string { return "idempotency-race" }

func (p IdempotencyProbe) Baseline(ctx context.Context, client *http.Client) (Snapshot, error) {
	return doRequest(ctx, client, p.Method, p.URL, p.Body)
}

func (p IdempotencyProbe) ExecuteUnderLoad(ctx context.Context, client *http.Client, barrier *Barrier) (Result, error) {
	if barrier == nil || barrier.parties != p.Concurrency {
		return Result{}, fmt.Errorf("idempotency barrier must have %d parties", p.Concurrency)
	}
	responses := make(chan Snapshot, p.Concurrency)
	var workers sync.WaitGroup
	workers.Add(p.Concurrency)
	for i := 0; i < p.Concurrency; i++ {
		go func() {
			defer workers.Done()
			if err := barrier.Wait(ctx); err != nil {
				return
			}
			response, err := doRequest(ctx, client, p.Method, p.URL, p.Body)
			if err == nil {
				responses <- response
			}
		}()
	}
	select {
	case <-barrier.Ready():
		barrier.Release()
	case <-ctx.Done():
		barrier.Release()
	}
	workers.Wait()
	close(responses)
	result := Result{ProbeName: p.Name()}
	for response := range responses {
		result.Responses = append(result.Responses, response)
		if response.StatusCode >= 200 && response.StatusCode < 300 {
			result.InvariantBroken = true
		}
	}
	if result.InvariantBroken {
		result.Evidence = "more than one concurrent replay returned a success status"
	}
	return result, ctx.Err()
}

// ErrorLeakProbe checks whether a configured sensitive marker appears only
// when requests are made concurrently.
type ErrorLeakProbe struct {
	URL         string
	Concurrency int
	Marker      string
}

func (p ErrorLeakProbe) Name() string { return "error-leak-under-load" }

func (p ErrorLeakProbe) Baseline(ctx context.Context, client *http.Client) (Snapshot, error) {
	return doRequest(ctx, client, http.MethodGet, p.URL, nil)
}

func (p ErrorLeakProbe) ExecuteUnderLoad(ctx context.Context, client *http.Client, barrier *Barrier) (Result, error) {
	if barrier == nil || barrier.parties != p.Concurrency {
		return Result{}, fmt.Errorf("error leak barrier must have %d parties", p.Concurrency)
	}
	responses := make(chan Snapshot, p.Concurrency)
	var workers sync.WaitGroup
	workers.Add(p.Concurrency)
	for i := 0; i < p.Concurrency; i++ {
		go func() {
			defer workers.Done()
			if err := barrier.Wait(ctx); err != nil {
				return
			}
			response, err := doRequest(ctx, client, http.MethodGet, p.URL, nil)
			if err == nil {
				responses <- response
			}
		}()
	}
	select {
	case <-barrier.Ready():
		barrier.Release()
	case <-ctx.Done():
		barrier.Release()
	}
	workers.Wait()
	close(responses)
	result := Result{ProbeName: p.Name()}
	for response := range responses {
		result.Responses = append(result.Responses, response)
		if strings.Contains(string(response.Body), p.Marker) {
			result.InvariantBroken = true
		}
	}
	if result.InvariantBroken {
		result.Evidence = fmt.Sprintf("stress response contained sensitive marker %q", p.Marker)
	}
	return result, ctx.Err()
}

func doRequest(ctx context.Context, client *http.Client, method, target string, body []byte) (Snapshot, error) {
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return Snapshot{}, err
	}
	response, err := client.Do(req)
	if err != nil {
		return Snapshot{}, err
	}
	defer response.Body.Close()
	contents, err := io.ReadAll(response.Body)
	if err != nil {
		return Snapshot{}, err
	}
	return Snapshot{StatusCode: response.StatusCode, Headers: response.Header.Clone(), Body: contents}, nil
}
