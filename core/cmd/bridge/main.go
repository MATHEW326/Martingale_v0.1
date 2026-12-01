package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"

	"scopeguard/core/internal/bridge"
)

type request struct {
	ID          string   `json:"id"`
	Op          string   `json:"op"`
	Handle      uint64   `json:"handle"`
	Target      string   `json:"target_url"`
	Allowlist   []string `json:"allowlist"`
	Marker      string   `json:"marker"`
	Concurrency int      `json:"concurrency"`
}

type response struct {
	ID     string      `json:"id"`
	OK     bool        `json:"ok"`
	Handle uint64      `json:"handle,omitempty"`
	Result interface{} `json:"result,omitempty"`
	Error  string      `json:"error,omitempty"`
}

func main() {
	registry := bridge.NewRegistry()
	decoder := json.NewDecoder(bufio.NewReader(os.Stdin))
	encoder := json.NewEncoder(os.Stdout)
	for {
		var input request
		if err := decoder.Decode(&input); err != nil {
			if err == io.EOF {
				return
			}
			writeError(encoder, input.ID, err)
			continue
		}
		writeResponse(encoder, dispatch(registry, input))
	}
}

func dispatch(registry *bridge.Registry, input request) (out response) {
	out.ID = input.ID
	defer func() {
		if recovered := recover(); recovered != nil {
			out.OK = false
			out.Error = fmt.Sprintf("bridge panic recovered: %v", recovered)
		}
	}()
	switch input.Op {
	case "create":
		handle, err := registry.Create(input.Target, input.Allowlist)
		if err != nil {
			return response{ID: input.ID, Error: err.Error()}
		}
		return response{ID: input.ID, OK: true, Handle: handle}
	case "baseline":
		result, err := registry.Baseline(context.Background(), input.Handle)
		if err != nil {
			return response{ID: input.ID, Error: err.Error()}
		}
		return response{ID: input.ID, OK: true, Result: result}
	case "error_leak":
		result, err := registry.ErrorLeak(context.Background(), input.Handle, input.Marker, input.Concurrency)
		if err != nil {
			return response{ID: input.ID, Error: err.Error()}
		}
		return response{ID: input.ID, OK: true, Result: result}
	case "close":
		if err := registry.Close(input.Handle); err != nil {
			return response{ID: input.ID, Error: err.Error()}
		}
		return response{ID: input.ID, OK: true}
	default:
		return response{ID: input.ID, Error: fmt.Sprintf("unknown operation %q", input.Op)}
	}
}

func writeResponse(encoder *json.Encoder, result response) {
	if !result.OK && result.Error == "" {
		result.Error = "bridge operation failed"
	}
	_ = encoder.Encode(result)
}

func writeError(encoder *json.Encoder, id string, err error) {
	writeResponse(encoder, response{ID: id, Error: err.Error()})
}
