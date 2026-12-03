// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: The Pumi Authors

package adapter

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protojson"

	harnessv1alpha1 "getpumi.dev/pumi/api/gen/pumi/harness/v1alpha1"
	metricsv1alpha1 "getpumi.dev/pumi/api/gen/pumi/metrics/v1alpha1"
)

// workspace makes a workspace that holds files, by their paths, with one
// commit of them, as the runner makes one, and returns its directory and the
// commit's tree.
func workspace(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "init", "--quiet")
	git(t, dir, "add", "--all")
	git(t, dir, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "--quiet", "--allow-empty", "--message", "the files")
	return dir, strings.TrimSpace(git(t, dir, "rev-parse", "HEAD^{tree}"))
}

// git runs git with args in dir and returns its output.
func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// invocationLine returns the protojson line of an invocation of the
// measurement in dir on tree.
func invocationLine(t *testing.T, dir, tree string) string {
	t.Helper()
	b, err := protojson.Marshal(&harnessv1alpha1.Invocation{
		Invocation: "i1",
		Component:  &harnessv1alpha1.Component{Kind: harnessv1alpha1.Component_KIND_CHECK, Name: "metrics", Version: "1"},
		Input:      &harnessv1alpha1.Input{Repo: "r", Tree: tree, Task: "measure"},
		Role:       harnessv1alpha1.Role_ROLE_GATE,
		Workspace:  dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b) + "\n"
}

// measure runs the adapter on the workspace that holds files and returns its
// result's report and its log.
func measure(t *testing.T, files map[string]string, more func(dir string)) (*metricsv1alpha1.Report, string, string) {
	t.Helper()
	dir, tree := workspace(t, files)
	if more != nil {
		more(dir)
	}
	var stdout, stderr bytes.Buffer
	if err := Run(t.Context(), Config{}, strings.NewReader(invocationLine(t, dir, tree)), &stdout, &stderr); err != nil {
		t.Fatalf("Run = %v, want a result; log:\n%s", err, stderr.String())
	}
	line := &harnessv1alpha1.Line{}
	if err := protojson.Unmarshal(bytes.TrimSpace(stdout.Bytes()), line); err != nil {
		t.Fatalf("standard output %q is not one line: %v", stdout.String(), err)
	}
	result := line.GetResult()
	if result.GetStatus() != harnessv1alpha1.Result_STATUS_COMPLETED {
		t.Fatalf("the result is %v, want a completed one; log:\n%s", result, stderr.String())
	}
	report := &metricsv1alpha1.Report{}
	if err := protojson.Unmarshal([]byte(result.GetOutput()), report); err != nil {
		t.Fatalf("the output %q is not a report: %v", result.GetOutput(), err)
	}
	return report, tree, stderr.String()
}

// pinnedLizard returns the version of lizard that
// .devcontainer/lizard/requirements.txt pins.
func pinnedLizard(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".devcontainer", "lizard", "requirements.txt"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^lizard==(\S+)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("requirements.txt pins no lizard")
	}
	return string(m[1])
}
