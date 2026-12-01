package diff

import (
	"net/http"
	"testing"

	"scopeguard/core/internal/probes"
)

func TestCompareReportsStressOnlyInvariantBreak(t *testing.T) {
	found := Compare(probes.Snapshot{StatusCode: http.StatusCreated, Body: []byte("normal")}, probes.Result{
		ProbeName:       "error-leak-under-load",
		InvariantBroken: true,
		Evidence:        `stress response contained sensitive marker "/srv/internal/secret.go"`,
	})
	if len(found) != 1 || found[0].Severity != "high" {
		t.Fatalf("expected one high severity finding, got %#v", found)
	}
}

func TestCompareSuppressesBaselineLeak(t *testing.T) {
	found := Compare(probes.Snapshot{Body: []byte("/srv/internal/secret.go")}, probes.Result{
		ProbeName:       "error-leak-under-load",
		InvariantBroken: true,
		Evidence:        `stress response contained sensitive marker "/srv/internal/secret.go"`,
	})
	if len(found) != 0 {
		t.Fatalf("expected baseline behavior to suppress finding, got %#v", found)
	}
}

func TestCompareSuppressesNormalSingleBaselineSuccessForIdempotency(t *testing.T) {
	found := Compare(probes.Snapshot{StatusCode: http.StatusOK}, probes.Result{
		ProbeName:       "idempotency-race",
		InvariantBroken: true,
		Evidence:        "more than one concurrent replay returned a success status",
	})
	if len(found) != 0 {
		t.Fatalf("expected normal baseline to be treated as reference, got %#v", found)
	}
}
