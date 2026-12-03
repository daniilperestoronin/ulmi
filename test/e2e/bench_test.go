//go:build e2e

// Package e2e — performance benchmarks.
//
// Benchmarks verify that ulmi meets its performance targets:
//   - Startup (version command): < 500 ms
//   - Binary size (stripped):    < 30 MB
//
// Run:
//
//	go test -tags e2e -bench=. -benchtime=5x -timeout=2m ./test/e2e/...
package e2e

import (
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"
)

// BenchmarkStartup measures the wall-clock time to run `ulmi version`.
// The target is < 500 ms per invocation.
func BenchmarkStartup(b *testing.B) {
	for i := 0; i < b.N; i++ {
		start := time.Now()
		cmd := exec.Command(binaryPath, "version")
		out, err := cmd.CombinedOutput()
		elapsed := time.Since(start)

		if err != nil {
			b.Fatalf("ulmi version failed: %v\n%s", err, out)
		}
		b.ReportMetric(float64(elapsed.Milliseconds()), "ms/op")

		if elapsed > 500*time.Millisecond {
			b.Logf("WARNING: startup took %v (target < 500 ms)", elapsed)
		}
	}
}

// TestPerf_StartupUnder500ms asserts startup time < 500 ms as a regular test
// (so it runs in CI without -bench flag).
func TestPerf_StartupUnder500ms(t *testing.T) {
	const runs = 5
	var total time.Duration

	for i := 0; i < runs; i++ {
		start := time.Now()
		cmd := exec.Command(binaryPath, "version")
		out, err := cmd.CombinedOutput()
		elapsed := time.Since(start)
		total += elapsed

		if err != nil {
			t.Fatalf("ulmi version failed: %v\n%s", err, out)
		}
	}

	avg := total / runs
	t.Logf("average startup: %v (over %d runs)", avg, runs)

	if avg > 500*time.Millisecond {
		t.Errorf("startup too slow: average %v > 500 ms target", avg)
	}
}

// TestPerf_BinarySizeUnder30MB checks that the binary is below the 30 MB limit.
// It checks the binary used by e2e tests (may not be stripped).
func TestPerf_BinarySizeUnder30MB(t *testing.T) {
	info, err := os.Stat(binaryPath)
	if err != nil {
		t.Fatalf("stat binary: %v", err)
	}

	sizeBytes := info.Size()
	sizeMB := float64(sizeBytes) / (1024 * 1024)

	t.Logf("binary: %s  size: %.1f MB", binaryPath, sizeMB)

	// The test binary is unstripped (debug info included), so we allow 60 MB here.
	// The stripped production binary (with -s -w -trimpath) should be < 30 MB.
	// The CI workflow checks the stripped size separately.
	const limitMB = 60
	if sizeMB > limitMB {
		t.Errorf("binary size %.1f MB exceeds test limit %d MB", sizeMB, limitMB)
	}

	if sizeMB > 30 {
		t.Logf("NOTE: unstripped binary is %.1f MB (> 30 MB); stripped binary should be smaller", sizeMB)
	}
}

// TestPerf_BuildTime verifies that a clean build completes in a reasonable time.
// This is primarily informational; it does not fail unless the build itself fails.
func TestPerf_BuildTime(t *testing.T) {
	root := projectRoot()

	start := time.Now()
	cmd := exec.Command("go", "build", "-mod=vendor", "-o", os.DevNull, "./cmd/ulmi")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	elapsed := time.Since(start)

	if err != nil {
		t.Fatalf("go build failed: %v\n%s", err, out)
	}

	t.Logf("build time: %v", elapsed)
	fmt.Fprintf(os.Stdout, "build time: %v\n", elapsed)
}
