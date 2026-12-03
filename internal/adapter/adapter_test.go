// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: The Pumi Authors

package adapter

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	metricsv1alpha1 "getpumi.dev/pumi/api/gen/pumi/metrics/v1alpha1"
)

// sample are files of two languages, a file with no function and a file that
// lizard does not read.
var sample = map[string]string{
	"src/a.py":     "def f(a, b):\n    if a:\n        return b\n    return a\n\n\nclass C:\n    def m(self, x):\n        return x\n",
	"bin/run.py":   "def r(x):\n    return x\n",
	"src/b.go":     "package b\n\nfunc g(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
	"src/empty.py": "x = 1\n",
	"README.md":    "# Sample\n",
}

// unit is a unit of a report, for comparison.
type unit struct {
	file   string
	line   int64
	name   string
	values map[string]int64
}

func unitsOf(r *metricsv1alpha1.Report) []unit {
	var out []unit
	for _, u := range r.GetUnits() {
		v := u.GetValues()
		out = append(out, unit{u.GetFile(), u.GetLine(), u.GetName(), v})
	}
	return out
}

func TestTheReportListsEveryFunctionWithItsComplexityAndParameters(t *testing.T) {
	report, tree, _ := measure(t, sample, nil)
	if report.GetTree() != tree || report.GetAdapter() != "adapter-lizard" {
		t.Errorf("the report names the tree %q and the adapter %q, want %q and adapter-lizard", report.GetTree(), report.GetAdapter(), tree)
	}
	if want := "lizard " + pinnedLizard(t); !strings.Contains(report.GetAdapterVersion(), want) {
		t.Errorf("the adapter's version is %q, want one that names %q", report.GetAdapterVersion(), want)
	}
	if want := []string{"bin/run.py", "src/a.py", "src/b.go", "src/empty.py"}; !slices.Equal(report.GetFiles(), want) {
		t.Errorf("the report lists the files %q, want %q: every file lizard reads, also one with no function, and no other", report.GetFiles(), want)
	}
	values := func(ccn, params int64) map[string]int64 {
		return map[string]int64{MetricComplexity: ccn, MetricParameters: params}
	}
	want := []unit{
		{"bin/run.py", 1, "r", values(1, 1)},
		{"src/a.py", 1, "f", values(2, 2)},
		{"src/a.py", 8, "m", values(1, 2)},
		{"src/b.go", 3, "g", values(2, 1)},
	}
	if got := unitsOf(report); !reflect.DeepEqual(got, want) {
		t.Errorf("the units are %+v, want %+v", got, want)
	}
}

func TestOnlyTheFilesOfTheCommitAreMeasured(t *testing.T) {
	report, _, _ := measure(t, sample, func(dir string) {
		if err := os.WriteFile(filepath.Join(dir, "untracked.py"), []byte("def u(x):\n    return x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, ".git", "hook.py"), []byte("def h(x):\n    return x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	})
	for _, f := range report.GetFiles() {
		if f == "untracked.py" || strings.HasPrefix(f, ".git/") {
			t.Errorf("the report lists %q, which the commit does not hold", f)
		}
	}
}

func TestALinkInTheTreeIsNotFollowed(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.py")
	if err := os.WriteFile(outside, []byte("def o(x):\n    return x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir, _ := workspace(t, sample)
	if err := os.Symlink(outside, filepath.Join(dir, "link.py")); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "link.py")
	git(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", "the link")
	tree := strings.TrimSpace(git(t, dir, "rev-parse", "HEAD^{tree}"))
	var stdout, stderr bytes.Buffer
	if err := Run(t.Context(), Config{}, strings.NewReader(invocationLine(t, dir, tree)), &stdout, &stderr); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stdout.String(), "link.py") {
		t.Errorf("the result %s measures the link, which points outside the workspace", stdout.String())
	}
}

func TestAModuleOfTheWorkspaceDoesNotReplaceLizard(t *testing.T) {
	files := map[string]string{"lizard.py": "raise SystemExit('the workspace ran')\n", "pygments.py": "raise SystemExit('the workspace ran')\n"}
	for k, v := range sample {
		files[k] = v
	}
	report, _, log := measure(t, files, nil)
	if !slices.Contains(report.GetFiles(), "lizard.py") || strings.Contains(log, "the workspace ran") {
		t.Errorf("the report lists %q and the log is %q, want lizard.py measured and not run", report.GetFiles(), log)
	}
}

func TestAnInvocationThatDoesNotParseIsAnError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := Run(t.Context(), Config{}, strings.NewReader("not json\n"), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "the invocation does not parse") || stdout.Len() != 0 {
		t.Errorf("Run = %v with output %q, want an error that says the invocation does not parse and no output", err, stdout.String())
	}
}

func TestAPythonThatCannotRunLizardIsAnError(t *testing.T) {
	dir, tree := workspace(t, sample)
	var stdout, stderr bytes.Buffer
	err := Run(t.Context(), Config{Python: "false"}, strings.NewReader(invocationLine(t, dir, tree)), &stdout, &stderr)
	if err == nil || stdout.Len() != 0 {
		t.Errorf("Run with a Python that fails = %v with output %q, want an error and no result", err, stdout.String())
	}
}

func TestAnExecutableFileOfTheCommitIsMeasured(t *testing.T) {
	report, _, _ := measure(t, sample, func(dir string) {
		git(t, dir, "update-index", "--chmod=+x", "bin/run.py")
		git(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--message", "executable")
	})
	if !slices.Contains(report.GetFiles(), "bin/run.py") {
		t.Errorf("the report lists %q, want it to list bin/run.py, a file of mode 100755", report.GetFiles())
	}
}

func TestACommitWithNoFileIsAnEmptyReport(t *testing.T) {
	report, _, _ := measure(t, nil, nil)
	if len(report.GetFiles()) != 0 || len(report.GetUnits()) != 0 {
		t.Errorf("the report lists %q and %d units, want none", report.GetFiles(), len(report.GetUnits()))
	}
}

func TestAWorkspaceThatIsNotARepositoryIsAnErrorThatSaysWhy(t *testing.T) {
	var stdout, stderr bytes.Buffer
	dir := t.TempDir()
	err := Run(t.Context(), Config{}, strings.NewReader(invocationLine(t, dir, "t")), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), dir) || !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("Run = %v, want an error that names the workspace %q and git's reason", err, dir)
	}
}

func TestAReportListsItsFilesSortedAndEachOnceAndNamesEveryUnit(t *testing.T) {
	m := &measurement{Version: "1"}
	for _, p := range []string{"b.py", "a.py", "b.py"} {
		m.Files = append(m.Files, fileMeasured{Path: p, Functions: []function{{Name: " ", Line: 1}}})
	}
	r := m.report("t")
	if want := []string{"a.py", "b.py"}; !slices.Equal(r.GetFiles(), want) {
		t.Errorf("the files are %q, want %q", r.GetFiles(), want)
	}
	for _, u := range r.GetUnits() {
		if u.GetName() != "(anonymous)" {
			t.Errorf("the unit of %q is named %q, want (anonymous) for a blank name", u.GetFile(), u.GetName())
		}
	}
}

func TestACancelledContextStopsLizard(t *testing.T) {
	script := filepath.Join(t.TempDir(), "python")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 60\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir, tree := workspace(t, sample)
	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	var stdout, stderr bytes.Buffer
	start := time.Now()
	err := Run(ctx, Config{Python: script}, strings.NewReader(invocationLine(t, dir, tree)), &stdout, &stderr)
	if err == nil || time.Since(start) > 10*time.Second || stdout.Len() != 0 {
		t.Errorf("Run = %v after %v with output %q, want an error soon after the context ends and no result", err, time.Since(start), stdout.String())
	}
}

func TestAMeasurementThatDoesNotParseIsAnError(t *testing.T) {
	script := filepath.Join(t.TempDir(), "python")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho not json\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	dir, tree := workspace(t, sample)
	var stdout, stderr bytes.Buffer
	err := Run(t.Context(), Config{Python: script}, strings.NewReader(invocationLine(t, dir, tree)), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "does not parse") || stdout.Len() != 0 {
		t.Errorf("Run = %v with output %q, want an error that says the measurement does not parse and no result", err, stdout.String())
	}
}

func TestAnInvocationWithNoWorkspaceIsAnError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	err := Run(t.Context(), Config{}, strings.NewReader(`{"invocation":"i1","input":{"tree":"t"}}`+"\n"), &stdout, &stderr)
	if err == nil || !strings.Contains(err.Error(), "names no workspace") || stdout.Len() != 0 {
		t.Errorf("Run with no workspace = %v with output %q, want an error that says the invocation names no workspace and no output", err, stdout.String())
	}
}
