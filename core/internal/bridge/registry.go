package bridge

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"scopeguard/core/internal/diff"
	"scopeguard/core/internal/orchestrator"
	"scopeguard/core/internal/probes"
)

type engine struct {
	runner *orchestrator.Runner
	target string
	client *http.Client
}

// Registry owns all Go-side state. Callers only receive numeric handles.
type Registry struct {
	mu      sync.RWMutex
	nextID  uint64
	engines map[uint64]*engine
}

func NewRegistry() *Registry { return &Registry{engines: make(map[uint64]*engine)} }

func (r *Registry) Create(target string, allowlist []string) (uint64, error) {
	parsed, err := url.Parse(target)
	if err != nil || parsed.Hostname() == "" || parsed.Scheme == "" {
		return 0, fmt.Errorf("invalid target URL %q", target)
	}
	allowed := false
	for _, host := range allowlist {
		if strings.EqualFold(strings.TrimSpace(host), parsed.Hostname()) {
			allowed = true
			break
		}
	}
	if !allowed {
		return 0, fmt.Errorf("target host %q is not allowlisted", parsed.Hostname())
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.nextID++
	if r.nextID == 0 {
		return 0, fmt.Errorf("session handle space exhausted")
	}
	r.engines[r.nextID] = &engine{runner: orchestrator.NewRunner(nil), target: target, client: http.DefaultClient}
	return r.nextID, nil
}

func (r *Registry) Baseline(ctx context.Context, handle uint64) (orchestrator.Response, error) {
	e, err := r.get(handle)
	if err != nil {
		return orchestrator.Response{}, err
	}
	return e.runner.Run(ctx, orchestrator.Request{URL: e.target})
}

func (r *Registry) ErrorLeak(ctx context.Context, handle uint64, marker string, concurrency int) ([]diff.Finding, error) {
	e, err := r.get(handle)
	if err != nil {
		return nil, err
	}
	probe := probes.ErrorLeakProbe{URL: e.target, Marker: marker, Concurrency: concurrency}
	baseline, err := probe.Baseline(ctx, e.client)
	if err != nil {
		return nil, err
	}
	barrier, err := probes.NewBarrier(concurrency)
	if err != nil {
		return nil, err
	}
	result, err := probe.ExecuteUnderLoad(ctx, e.client, barrier)
	if err != nil {
		return nil, err
	}
	return diff.Compare(baseline, result), nil
}

func (r *Registry) Close(handle uint64) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.engines[handle]; !ok {
		return fmt.Errorf("unknown session handle %d", handle)
	}
	delete(r.engines, handle)
	return nil
}

func (r *Registry) get(handle uint64) (*engine, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.engines[handle]
	if !ok {
		return nil, fmt.Errorf("unknown session handle %d", handle)
	}
	return e, nil
}
