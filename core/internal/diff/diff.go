package diff

import (
	"fmt"
	"net/http"
	"strings"

	"scopeguard/core/internal/probes"
)

// Finding is emitted only when a stress invariant breaks and the calm
// baseline did not already demonstrate the same condition.
type Finding struct {
	ProbeName string
	Severity  string
	Summary   string
	Evidence  string
}

func Compare(baseline probes.Snapshot, stressed probes.Result) []Finding {
	if !stressed.InvariantBroken || baselineAlreadyContains(baseline, stressed) {
		return nil
	}
	return []Finding{{
		ProbeName: stressed.ProbeName,
		Severity:  "high",
		Summary:   fmt.Sprintf("%s security invariant changed under concurrency", stressed.ProbeName),
		Evidence:  stressed.Evidence,
	}}
}

func baselineAlreadyContains(baseline probes.Snapshot, stressed probes.Result) bool {
	switch stressed.ProbeName {
	case "error-leak-under-load":
		if stressed.Evidence == "" {
			return false
		}
		marker := strings.TrimPrefix(stressed.Evidence, "stress response contained sensitive marker ")
		marker = strings.Trim(marker, "\"")
		return strings.Contains(string(baseline.Body), marker)
	case "idempotency-race":
		return baseline.StatusCode < http.StatusBadRequest
	default:
		return false
	}
}
