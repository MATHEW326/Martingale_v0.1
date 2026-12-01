package swarm

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const defaultMaxConcurrency = 100

// Job is a single HTTP request dispatched by the pool.
type Job struct {
	ID      int
	Request *http.Request
}

// Result records either a response or an execution error for one job.
type Result struct {
	ID         int
	StatusCode int
	Duration   time.Duration
	Err        error
}

// Pool owns a bounded set of workers and a tuned reusable HTTP client.
type Pool struct {
	client      *http.Client
	concurrency int
	allowlist   map[string]struct{}
}

type Config struct {
	Concurrency int
	MaxLimit    int
	Allowlist   []string
	Client      *http.Client
}

func New(config Config) (*Pool, error) {
	maxLimit := config.MaxLimit
	if maxLimit <= 0 {
		maxLimit = defaultMaxConcurrency
	}
	if config.Concurrency <= 0 || config.Concurrency > maxLimit {
		return nil, fmt.Errorf("concurrency must be between 1 and %d", maxLimit)
	}
	allowlist := make(map[string]struct{}, len(config.Allowlist))
	for _, host := range config.Allowlist {
		host = strings.ToLower(strings.TrimSpace(host))
		if host != "" {
			allowlist[host] = struct{}{}
		}
	}
	if len(allowlist) == 0 {
		return nil, fmt.Errorf("at least one allowed target host is required")
	}
	client := config.Client
	if client == nil {
		transport := &http.Transport{
			MaxIdleConns:        maxLimit,
			MaxIdleConnsPerHost: maxLimit,
			IdleConnTimeout:     30 * time.Second,
		}
		client = &http.Client{Transport: transport, Timeout: 10 * time.Second}
	}
	return &Pool{client: client, concurrency: config.Concurrency, allowlist: allowlist}, nil
}

// Run executes jobs until they finish or ctx is cancelled. Results are emitted
// as they complete, and the returned channel is always closed by the pool.
func (p *Pool) Run(ctx context.Context, jobs <-chan Job) (<-chan Result, error) {
	results := make(chan Result)
	validated := make(chan Job)
	go func() {
		defer close(validated)
		for {
			select {
			case <-ctx.Done():
				return
			case job, ok := <-jobs:
				if !ok {
					return
				}
				if err := p.validate(job.Request.URL.String()); err != nil {
					select {
					case results <- Result{ID: job.ID, Err: err}:
					case <-ctx.Done():
						return
					}
					continue
				}
				select {
				case validated <- job:
				case <-ctx.Done():
					return
				}
			}
		}
	}()

	var workers sync.WaitGroup
	workers.Add(p.concurrency)
	for i := 0; i < p.concurrency; i++ {
		go func() {
			defer workers.Done()
			for {
				select {
				case <-ctx.Done():
					return
				case job, ok := <-validated:
					if !ok {
						return
					}
					started := time.Now()
					resp, err := p.client.Do(job.Request.WithContext(ctx))
					result := Result{ID: job.ID, Duration: time.Since(started), Err: err}
					if resp != nil {
						result.StatusCode = resp.StatusCode
						resp.Body.Close()
					}
					select {
					case results <- result:
					case <-ctx.Done():
						return
					}
				}
			}
		}()
	}
	go func() {
		workers.Wait()
		close(results)
	}()
	return results, nil
}

func (p *Pool) validate(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Hostname() == "" {
		return fmt.Errorf("invalid target URL %q", rawURL)
	}
	if _, ok := p.allowlist[strings.ToLower(parsed.Hostname())]; !ok {
		return fmt.Errorf("target host %q is not allowlisted", parsed.Hostname())
	}
	return nil
}
