<!--
SPDX-License-Identifier: Apache-2.0
SPDX-FileCopyrightText: The Pumi Authors
-->

# Instructions for agents

Read this file before you change anything in this repository. It is harness-neutral: CLAUDE.md only imports it, so every agent reads the same rules ([0091](https://github.com/getpumi/design/blob/main/decisions/0091-agents-md.md)). People who work here follow the same rules.

This repository is Pumi's first metrics adapter, the check program of the component `metrics`, which wraps lizard ([0394](https://github.com/getpumi/design/blob/main/decisions/0394-first-metrics-adapter-in-its-own-repository.md), [0395](https://github.com/getpumi/design/blob/main/decisions/0395-first-metrics-adapter-wraps-lizard.md)). The design lives in [getpumi/design](https://github.com/getpumi/design). Read its [decisions index](https://github.com/getpumi/design/blob/main/decisions/README.md) and its [metrics component](https://github.com/getpumi/design/blob/main/components/metrics.md) before you change the adapter; the report and the contract are decided in [0396](https://github.com/getpumi/design/blob/main/decisions/0396-budgets-states-measure-and-pumi-compares.md), [0397](https://github.com/getpumi/design/blob/main/decisions/0397-conformance-suite-for-metrics-adapters.md) and [0401](https://github.com/getpumi/design/blob/main/decisions/0401-metrics-report-format-and-adapter-contract.md). A change to the code that changes the design needs a decision there first. Do not rely on anything you seem to remember.

The rules of the core repository's [AGENTS.md](https://github.com/getpumi/pumi/blob/main/AGENTS.md) hold here too: starting only Ready work, test first, follow-up work, dependency updates alone, the merge rule, the SPDX lines, no TODO or FIXME comments, no `//nolint` comments and the commit trailers. This file lists only what differs.

## Layout

- One Go module, `getpumi.dev/adapter-lizard`. It requires the core's `api` module, `getpumi.dev/pumi/api`, and its conformance module, `getpumi.dev/pumi/conformance`, at a pseudo-version of the same commit on getpumi/pumi's main until those modules have a release.
- `cmd/adapter-lizard` is the `main` package of the adapter. Its `main_test.go` runs the metrics suite of `getpumi.dev/pumi/conformance` against the adapter, which is the test binary started again, and the `python3` on the PATH.
- `internal/adapter` reads the invocation, lists the files of the workspace's commit with git, runs `measure.py`, which it embeds, with `python3 -I -c`, and writes the report. `measure.py` measures the files with lizard's Python API.
- `.devcontainer/lizard/requirements.txt` pins lizard and the packages it needs by version and hash; the devcontainer installs them into a virtual environment at `/usr/local/lib/lizard` and puts its `bin` first on the PATH.
- `internal/checks` holds copies of the core's DCO, SPDX and nolint checks and the tests of the lint configuration, from getpumi/adapter-openspec, with the import paths changed. The SPDX check also lists `.py` and `.txt` files, with `#` comments.

## Commands

- `make build` compiles the module and writes the adapter to `bin/`.
- `make test` runs `go test -race -shuffle=on -count=1 ./...` and writes a coverage profile to `coverage/`. The tests of `internal/adapter` and the conformance tests run the real lizard through the `python3` on the PATH, on workspaces that they make, and check that it is the version pinned in `.devcontainer/lizard/requirements.txt`.
- `make lint`, `make dco RANGE=<base>..<head>`, `make spdx` and `make image` work as in the core repository. `make image` pushes to `ghcr.io/getpumi/adapter-lizard-devcontainer`.

The supported development environment is the repository's devcontainer, on Linux ([0087](https://github.com/getpumi/design/blob/main/decisions/0087-devcontainer-is-the-environment.md)).

## Facts

- Cloud threads only: getpumi.dev is blocked, and proxy.golang.org answers for `getpumi.dev/pumi/api` and `getpumi.dev/pumi/conformance` with a pseudo-version, such as `https://proxy.golang.org/getpumi.dev/pumi/conformance/@v/5dbed71.info`.
- Cloud threads only: the golangci-lint on the PATH is an older release; download the version pinned in `.devcontainer/install-tools.sh` and check its SHA-256 before running `make lint` or `make test`.
- Cloud threads only: lizard is not installed. `python3 -m venv <dir>` and `<dir>/bin/pip install --require-hashes --only-binary :all: --no-deps -r .devcontainer/lizard/requirements.txt` install it from PyPI; put `<dir>/bin` first on the PATH before running `make test` (checked on 2026-12-03 with the container's Python 3.13).
- lizard 1.26.1 (checked on 2026-12-03): importing the `lizard` module puts the directory of `sys.argv[0]` first on `sys.path`, and under `python3 -c` that is `-c`, whose directory is the current one, so a `pygments.py` in the workspace ran in place of Pygments. `measure.py` sets `sys.argv` to `[""]` before it imports lizard for that reason. `lizard` on the command line also reads files inside `.git` and does not list a file with no function in its CSV output.
