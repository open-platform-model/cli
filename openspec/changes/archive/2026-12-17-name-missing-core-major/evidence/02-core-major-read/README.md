# The read of the core major of a published release

## Hypothesis

The function that reads the core major of a published release returns the first core entry
that a range over a Go map gives. For a release that lists two core majors its answer differs
between runs.

## Setup

`main.go` holds the loop of that function, copied from the published-module resolution of the
cli at commit `634a65a6`, over a dependency list with one catalog and core at major 1 and at
major 2. It runs the loop 1000 times and counts the answers. It imports nothing but the
standard library, and it has a module file of its own, so no command of the repo loads it.

## Run

```sh
go run .
```

## Outcome

Two runs on 2026-12-17:

```text
v1: 879
v2: 121
```

```text
v1: 864
v2: 136
```

Hypothesis held. One call can answer major 1 and the next call major 2 for the same release.

What follows in the cli: with no `--version`, a module whose newest release lists both core
majors is selected in one run and skipped ("requires core v2") in another. A release that
lists one core major is not affected. The kernel renders a module that lists both majors, so
"selected" is the right answer for it.
