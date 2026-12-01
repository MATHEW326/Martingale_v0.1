package orchestrator

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Request describes one safe, baseline HTTP request.
type Request struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    io.Reader
}

// Response is the normalized result used by later differential stages.
type Response struct {
	StatusCode int
	Headers    http.Header
	Body       []byte
	Duration   time.Duration
}

// Runner executes calm requests with a reusable transport.
type Runner struct {
	client *http.Client
}

func NewRunner(client *http.Client) *Runner {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Runner{client: client}
}

func (r *Runner) Run(ctx context.Context, request Request) (Response, error) {
	method := request.Method
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, request.URL, request.Body)
	if err != nil {
		return Response{}, fmt.Errorf("build baseline request: %w", err)
	}
	for key, value := range request.Headers {
		req.Header.Set(key, value)
	}

	started := time.Now()
	resp, err := r.client.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("execute baseline request: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return Response{}, fmt.Errorf("read baseline response: %w", err)
	}
	return Response{
		StatusCode: resp.StatusCode,
		Headers:    resp.Header.Clone(),
		Body:       body,
		Duration:   time.Since(started),
	}, nil
}
