// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: The Pumi Authors

package main

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"getpumi.dev/adapter-lizard/internal/adapter"
	"getpumi.dev/pumi/conformance"
)

// adapterEnv makes the test binary act as the adapter, which the conformance
// suite starts as the runner starts a check program.
const adapterEnv = "PUMI_ADAPTER_LIZARD_UNDER_TEST"

func TestMain(m *testing.M) {
	if os.Getenv(adapterEnv) != "" {
		os.Exit(run(context.Background(), os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func TestAnInvocationThatDoesNotParseExitsWithStatus1(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if got := run(t.Context(), strings.NewReader("not json\n"), &stdout, &stderr); got != 1 {
		t.Errorf("run = %d, want 1", got)
	}
	if stdout.Len() != 0 {
		t.Errorf("standard output = %q, want nothing", stdout.String())
	}
	if !strings.Contains(stderr.String(), "adapter-lizard: the invocation does not parse") {
		t.Errorf("standard error = %q, want the reason", stderr.String())
	}
}

// TestConformance runs the metrics suite of getpumi.dev/pumi/conformance
// against the adapter and the python3 on the PATH, which imports the pinned
// lizard (decision 0397).
func TestConformance(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	conformance.RunMetrics(t, conformance.MetricsAdapter{
		Path: self,
		Env:  []string{adapterEnv + "=1"},
		Files: map[string]string{
			"lib/util.py":   "def add(a, b):\n    if a is None:\n        return b\n    return a + b\n",
			"main.go":       "package main\n\nfunc main() {\n\tfor i := 0; i < 3; i++ {\n\t\tprintln(i)\n\t}\n}\n",
			"web/app.js":    "function greet(name, greeting) {\n  return greeting ? greeting + name : name;\n}\n",
			"docs/notes.md": "# Notes\n",
		},
		Measured: []string{"lib/util.py", "main.go", "web/app.js"},
		Metrics:  []string{adapter.MetricComplexity, adapter.MetricParameters},
	})
}
