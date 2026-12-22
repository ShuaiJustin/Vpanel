package handlers

import (
	"testing"
	"time"
	"v/internal/database/repository"
	"v/internal/node"
)

func TestHealthCheckUTC(t *testing.T) {
	when := time.Date(2026, 12, 22, 10, 20, 30, 0, time.FixedZone("local", 8*3600))
	for _, r := range []*HealthCheckResponse{toHealthCheckResponse(&node.HealthCheckResult{CheckedAt: when}), toHealthCheckResponseFromRepo(&repository.HealthCheck{CheckedAt: when})} {
		if r.CheckedAt != "2026-12-22T02:20:30Z" {
			t.Fatalf("unexpected UTC time %s", r.CheckedAt)
		}
	}
}
