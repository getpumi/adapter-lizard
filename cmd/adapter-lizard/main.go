// SPDX-License-Identifier: Apache-2.0
// SPDX-FileCopyrightText: The Pumi Authors

// Command adapter-lizard is Pumi's first metrics adapter, the check program of
// the component metrics (decisions 0394 to 0396). The runner starts it in the
// invocation's workspace and writes one pumi.harness.v1alpha1.Invocation as a
// line of protojson to its standard input. It measures the files of the
// workspace's commit with lizard, through the python3 on the PATH, and writes
// a pumi.harness.v1alpha1.Line whose result's output is a
// pumi.metrics.v1alpha1.Report to standard output, and its log to standard
// error. An interrupt or SIGTERM stops it.
//
// It exits with status 0 when it wrote a result, and with status 1 when it
// cannot read the invocation, list the workspace's files or run lizard.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"getpumi.dev/adapter-lizard/internal/adapter"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	status := run(ctx, os.Stdin, os.Stdout, os.Stderr)
	cancel()
	os.Exit(status)
}

func run(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) int {
	if err := adapter.Run(ctx, adapter.Config{}, stdin, stdout, stderr); err != nil {
		_, _ = fmt.Fprintf(stderr, "adapter-lizard: %v\n", err)
		return 1
	}
	return 0
}
