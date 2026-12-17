# The print of a missing core major, before and after

## Hypothesis

When the render workflow prints the library's missing-core error by its type, ahead of the
shared funnel, a module command prints one error line that holds the kernel's whole message,
the exit code stays 2, and the print of the catalog pairing error does not change.

## Setup

- The cli tree at commit `634a65a6` (release 1.0.0-beta.17, library 1.0.0-beta.14), copied to a
  scratch folder outside the repo. `trial.patch.txt` is the only change to the copy: five lines
  in the function that prints a render failure.
- `web_app` 1.0.6 of the public module fleet, fetched from the registry: it lists core at
  major 2 only.
- `no-core-module/`: a module written by hand that lists no dependency at all. It needs no
  registry.
- The released cli 1.0.0-beta.17 for the "before" runs.
- A scratch home, no cluster, registry `opmodel.dev=ghcr.io/open-platform-model,registry.cue.works`.

## Run

In a copy of the cli tree at the commit above:

```sh
git apply trial.patch.txt
go build -o opm-trial ./cmd/opm
./opm-trial module build no-core-module
```

The runs on `web_app` are the same two commands, `module vet .` and `module build .`, in a
copy of the module, and `module build opmodel.dev/modules/web_app --version v1` from the
registry.

## Outcome

- `before.txt`: the released cli prints "render failed: 1 issue", "import failed" and the
  position `instance.cue:4:2`. Exit 2.
- `after.txt`: the trial build prints one error line, "render failed:" and the kernel's whole
  message. For `web_app` it names the module, says that it lists no core at major 1 and that it
  lists core at major 2, names the two ways to mend it, and ends with the load failure. Exit 2
  in all four runs. The same line prints for the local module, the published module and the
  module with no dependency (which has no "it lists" part).
- `no-registry.txt`: the run on the module with no dependency gives the same line with a
  registry address that refuses every connection, an empty cache and an empty home. The path
  from the module to the error reads no registry.
- `pairing-unchanged.txt`: for a module on core 1 with a catalog on core 2, the released cli
  and the trial build print the same text (compared with `diff` after the clock was cut from
  each line).
- A trial test in the copy called the workflow function that renders a module on a module
  with no dependency, written into a temporary folder, with a registry address that refuses
  every connection and an empty cache. It failed on the unpatched copy (the log held "render
  failed: 1 issue") and passed on the patched copy, in under a second. The returned error was
  an exit error with the validation code 2, marked as printed, and its chain held the
  library's missing-core error.
- The tests of the render workflow, of the shared error package and of the command helpers
  pass on the patched copy.

Hypothesis held. The type alone is enough to print the message: no text of the error is read.

Not checked: `module apply` and `controller install` (both need a cluster; they call the same
workflow function).
