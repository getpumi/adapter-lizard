<!--
SPDX-License-Identifier: Apache-2.0
SPDX-FileCopyrightText: The Pumi Authors
-->

# Pumi metrics adapter for lizard

The first metrics adapter of [Pumi](https://github.com/getpumi/pumi): the check program of the component `metrics`, which the budgets states of Pumi's first workflow run. It wraps [lizard](https://github.com/terryyin/lizard), which reads many languages, among them C and C++, C#, Go, Java, JavaScript and TypeScript, Kotlin, PHP, Python, Ruby, Rust, Scala and Swift.

Pumi's runner starts it in the invocation's workspace. It reads a `pumi.harness.v1alpha1.Invocation` as one line of protojson from standard input and writes a `pumi.harness.v1alpha1.Line` with a completed result to standard output; its log goes to standard error. The result's output is a `pumi.metrics.v1alpha1.Report`:

- **The files:** every file of the workspace's commit that lizard has a reader for, by its path relative to the workspace, sorted, also a file with no function. Files that git does not track, links and the directories of other repositories are not read.
- **The units:** every function lizard finds, with its file, its first line, its name and two values: `function.cyclomatic_complexity`, lizard's cyclomatic complexity number, and `function.parameters`, its number of parameters.
- **The tree, the adapter and its version:** the invocation's input tree, `adapter-lizard`, and `adapter-lizard <version>, lizard <version>`.

The adapter gets no threshold and changes no file. Pumi compares the report with the thresholds of the project's level of strictness.

It runs lizard through the `python3` on the PATH, which must import lizard and the packages it needs at the versions in [.devcontainer/lizard/requirements.txt](.devcontainer/lizard/requirements.txt); lizard needs Python 3.8 or newer. It runs `python3 -I`, which leaves out the user's site packages and `PYTHON` variables, and keeps the workspace's own modules, such as a `lizard.py`, from replacing lizard's.

It exits with status 1 and writes no result when it cannot read the invocation, list the workspace's files or run lizard, so the runner fails the invocation.

## Configuring Pumi

Name the adapter under `checks` for the component `metrics` in the project's configuration, with the SHA-256 of the build:

```
checks {
  key: "metrics"
  value { executable: "/path/to/adapter-lizard" sha256: "<64 hexadecimal digits>" }
}
```

A level of strictness that checks no metric needs no metrics adapter.

## Development

The supported environment is the repository's devcontainer, which has Go, Python and the pinned lizard. `make build`, `make test`, `make lint`, `make dco` and `make spdx` work as in the core repository. `make test` runs the metrics suite of `getpumi.dev/pumi/conformance` against the adapter.
