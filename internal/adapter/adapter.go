// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: The Pumi Authors

// Package adapter is the lizard metrics adapter, the check program of the
// component metrics that the budgets states run (decisions 0394 to 0396). It
// reads a pumi.harness.v1alpha1.Invocation as one line of protojson from
// standard input, measures the files of the workspace's commit that lizard
// can read, and writes a pumi.harness.v1alpha1.Line with a completed result
// whose output is a pumi.metrics.v1alpha1.Report: every function with its
// cyclomatic complexity and its number of parameters (decision 0401). It
// changes no file of the workspace and gets no threshold; Pumi compares the
// report with the level's thresholds.
package adapter

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"

	harnessv1alpha1 "getpumi.dev/pumi/api/gen/pumi/harness/v1alpha1"
	metricsv1alpha1 "getpumi.dev/pumi/api/gen/pumi/metrics/v1alpha1"
)

// The names of the metrics the adapter reports (decision 0398).
const (
	MetricComplexity = "function.cyclomatic_complexity"
	MetricParameters = "function.parameters"
)

// Name is the adapter's name in its reports.
const Name = "adapter-lizard"

// Config configures the adapter. Its zero value runs the python3 on the
// PATH, which must import the pinned lizard.
type Config struct {
	// The Python that runs lizard, "python3" when empty.
	Python string
}

//go:embed measure.py
var measureProgram string

// Run measures the workspace of the invocation on stdin and writes the
// result to stdout and the log to stderr. It returns an error, and writes no
// result, when it cannot read the invocation, list the workspace's files or
// run lizard; the runner then fails the invocation.
func Run(ctx context.Context, cfg Config, stdin io.Reader, stdout, stderr io.Writer) error {
	inv, err := readInvocation(stdin)
	if err != nil {
		return err
	}
	python := cfg.Python
	if python == "" {
		python = "python3"
	}
	workspace := inv.GetWorkspace()
	if workspace == "" {
		// Without a workspace, git and Python would run in the adapter's
		// own directory and measure it.
		return fmt.Errorf("the invocation %q names no workspace", inv.GetInvocation())
	}
	paths, err := regularFiles(ctx, workspace)
	if err != nil {
		return err
	}
	m, err := runLizard(ctx, python, workspace, paths, stderr)
	if err != nil {
		return err
	}
	report := m.report(inv.GetInput().GetTree())
	_, _ = fmt.Fprintf(stderr, "lizard %s measured %d files and %d functions\n", m.Version, len(report.GetFiles()), len(report.GetUnits()))
	out, err := protojson.Marshal(report)
	if err != nil {
		return err
	}
	result := &harnessv1alpha1.Result{Status: harnessv1alpha1.Result_STATUS_COMPLETED, Output: string(out)}
	line, err := protojson.Marshal(&harnessv1alpha1.Line{Kind: &harnessv1alpha1.Line_Result{Result: result}})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(stdout, "%s\n", line)
	return err
}

// readInvocation reads the first line of stdin as an invocation.
func readInvocation(stdin io.Reader) (*harnessv1alpha1.Invocation, error) {
	line, err := bufio.NewReader(stdin).ReadBytes('\n')
	if err != nil && (len(line) == 0 || !errors.Is(err, io.EOF)) {
		return nil, fmt.Errorf("cannot read the invocation from standard input: %w", err)
	}
	inv := &harnessv1alpha1.Invocation{}
	if err := protojson.Unmarshal(line, inv); err != nil {
		return nil, fmt.Errorf("the invocation does not parse: %w", err)
	}
	return inv, nil
}

// regularFiles returns the regular files of the workspace's commit, by their
// paths relative to it: the files that git tracks, without links and the
// directories of other repositories, so that nothing outside the commit is
// read. The runner commits the input tree in the workspace (decision 0247).
func regularFiles(ctx context.Context, workspace string) ([]string, error) {
	cmd := exec.CommandContext(ctx, "git", "ls-files", "--stage", "-z")
	cmd.Dir = workspace
	var gitLog bytes.Buffer
	cmd.Stderr = &gitLog
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("cannot list the files of the workspace %q: %w: %s", workspace, err, strings.TrimSpace(gitLog.String()))
	}
	// Not nil: a commit with no regular file must reach measure.py as the
	// JSON list [], not as null.
	paths := []string{}
	for _, entry := range strings.Split(string(out), "\x00") {
		// An entry is "<mode> <object> <stage>\t<path>".
		meta, path, ok := strings.Cut(entry, "\t")
		if !ok {
			continue
		}
		if mode, _, _ := strings.Cut(meta, " "); mode == "100644" || mode == "100755" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// measurement is what measure.py writes.
type measurement struct {
	Version string         `json:"version"`
	Files   []fileMeasured `json:"files"`
}

// fileMeasured is a file that measure.py measured and its functions.
type fileMeasured struct {
	Path      string     `json:"path"`
	Functions []function `json:"functions"`
}

// function is a function that lizard found, with the values of its metrics.
type function struct {
	Name       string `json:"name"`
	Line       int64  `json:"line"`
	Complexity int64  `json:"complexity"`
	Parameters int64  `json:"parameters"`
}

// runLizard measures the files at paths of the workspace with measure.py.
func runLizard(ctx context.Context, python, workspace string, paths []string, stderr io.Writer) (*measurement, error) {
	in, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	// The program is a constant; the Python is the adapter's configuration.
	cmd := exec.CommandContext(ctx, python, "-I", "-c", measureProgram)
	cmd.Dir = workspace
	cmd.Stdin = bytes.NewReader(in)
	cmd.Stderr = stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("lizard could not measure the workspace with %s: %w", python, err)
	}
	m := &measurement{}
	if err := json.Unmarshal(out, m); err != nil {
		return nil, fmt.Errorf("the measurement of lizard does not parse: %w", err)
	}
	return m, nil
}

// report returns the report of the measurement of tree, with its files
// sorted and each once.
func (m *measurement) report(tree string) *metricsv1alpha1.Report {
	r := &metricsv1alpha1.Report{Tree: tree, Adapter: Name, AdapterVersion: Name + " " + version() + ", lizard " + m.Version}
	for _, f := range m.Files {
		r.Files = append(r.Files, f.Path)
		for _, fn := range f.Functions {
			r.Units = append(r.Units, &metricsv1alpha1.Unit{
				File: f.Path, Line: fn.Line, Name: unitName(fn.Name),
				Values: map[string]int64{MetricComplexity: fn.Complexity, MetricParameters: fn.Parameters},
			})
		}
	}
	slices.Sort(r.Files)
	r.Files = slices.Compact(r.Files)
	return r
}

// unitName returns name, or "(anonymous)" for a function that lizard gives
// no name, because a unit has a name.
func unitName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "(anonymous)"
	}
	return name
}

// version returns the adapter's version from its build: the module's
// version, or the commit it was built from with +dirty when the tree had
// changes, or "unknown".
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	if v := info.Main.Version; v != "" && v != "(devel)" {
		return v
	}
	revision, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			revision = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if revision == "" {
		return "unknown"
	}
	if dirty {
		revision += "+dirty"
	}
	return revision
}
