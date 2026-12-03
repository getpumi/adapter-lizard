// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: The Pumi Authors

package adapter

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	metricsv1alpha1 "getpumi.dev/pumi/api/gen/pumi/metrics/v1alpha1"
)

// sample are files of two languages, a file with no function and a file that
// lizard does not read.
var sample = map[string]string{
	"src/a.py":     "def f(a, b):\n    if a:\n        return b\n    return a\n\n\nclass C:\n    def m(self, x):\n        return x\n",
	"src/b.go":     "package b\n\nfunc g(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
	"src/empty.py": "x = 1\n",
	"README.md":    "# Sample\n",
}

// unit is a unit of a report, for comparison.
type unit struct {
	file         string
	line         int64
	name         string
	ccn, params  int64
	otherMetrics int
}

func unitsOf(r *metricsv1alpha1.Report) []unit {
	var out []unit
	for _, u := range r.GetUnits() {
		v := u.GetValues()
		out = append(out, unit{u.GetFile(), u.GetLine(), u.GetName(), v[MetricComplexity], v[MetricParameters], len(v) - 2})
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
	if want := []string{"src/a.py", "src/b.go", "src/empty.py"}; !slices.Equal(report.GetFiles(), want) {
		t.Errorf("the report lists the files %q, want %q: every file lizard reads, also one with no function, and no other", report.GetFiles(), want)
	}
	want := []unit{
		{"src/a.py", 1, "f", 2, 2, 0},
		{"src/a.py", 8, "m", 1, 2, 0},
		{"src/b.go", 3, "g", 2, 1, 0},
	}
	if got := unitsOf(report); !slices.Equal(got, want) {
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
