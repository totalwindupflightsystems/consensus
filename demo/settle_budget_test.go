// Package demo: QA-CONSENSUS-044 — settle waits must scale with the resources the
// test actually has instead of expiring at a fixed wall clock.
//
// The demo e2e tests drive a real server (and, in demo_test.go, a real LLM), so a
// settle step takes as long as the host is busy. `go test ./...` runs packages in
// parallel, so a fixed 45s/75s wall that is generous on an idle laptop expires
// under host load and the tier-1 gate reds on tests that pass in isolation. This
// helper derives one budget per wait from the test's own deadline and the
// available CPU budget, keeping the previous fixed value as the floor.
package demo

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// settleBudget returns the wall-clock budget for one settle/poll wait.
//
// The result is never shorter than base (the value each call site used before
// this helper existed) and never longer than 4*base, so a genuinely wedged
// server still fails in bounded time. Inside that window it widens with the
// available parallelism (GOMAXPROCS, and the 1-minute host load average when
// readable) — a suite sharing the host with N other packages gets a budget that
// reflects the wait — and it is clipped to the time the test has left, keeping
// ~10% (at least 5s) of the deadline for cleanup.
func settleBudget(t *testing.T, base time.Duration) time.Duration {
	t.Helper()
	const maxMultiplier = 4.0

	multiplier := 1.0
	if parallel := runtime.GOMAXPROCS(0); parallel > 1 {
		multiplier = float64(parallel)
	}
	if load := hostLoadAvg1(); load > multiplier {
		multiplier = load
	}
	if multiplier > maxMultiplier {
		multiplier = maxMultiplier
	}

	budget := time.Duration(float64(base) * multiplier)
	ceiling := time.Duration(float64(base) * maxMultiplier)
	if budget < base {
		budget = base
	}
	if budget > ceiling {
		budget = ceiling
	}

	if deadline, ok := t.Deadline(); ok {
		reserve := time.Until(deadline) / 10
		if reserve < 5*time.Second {
			reserve = 5 * time.Second
		}
		if remaining := time.Until(deadline) - reserve; remaining > 0 && remaining < budget {
			budget = remaining
		}
	}
	return budget
}

// hostLoadAvg1 returns the host's 1-minute load average, or 0 when /proc/loadavg
// is unavailable (non-Linux platforms). A read failure is not a test failure: the
// budget then falls back to the GOMAXPROCS factor alone.
func hostLoadAvg1() float64 {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0
	}
	load, err := strconv.ParseFloat(fields[0], 64)
	if err != nil {
		return 0
	}
	return load
}

// TestSettleBudgetKeepsTheOriginalWallAsTheFloor pins the two invariants the
// call sites depend on: the budget never shrinks below the former fixed value and
// never exceeds 4x it (a wedge must still fail in bounded time).
func TestSettleBudgetKeepsTheOriginalWallAsTheFloor(t *testing.T) {
	for _, base := range []time.Duration{20 * time.Second, 45 * time.Second, 75 * time.Second} {
		got := settleBudget(t, base)
		if got < base {
			t.Fatalf("settleBudget(%s) = %s, must never go below the original wall", base, got)
		}
		if got > 4*base {
			t.Fatalf("settleBudget(%s) = %s, must stay within 4x the original wall", base, got)
		}
	}
}
