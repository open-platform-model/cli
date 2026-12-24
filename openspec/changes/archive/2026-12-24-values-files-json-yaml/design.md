## Decisions

- The library reads every file: the CLI has no reader of its own. `opm controller install` asks it for the values as JSON, because install merges them over the recorded values.
- A values file with no known extension stays CUE for `opm controller install`, where a pipe (`-f <(...)`) works today. The other commands never applied such a file, so the library refuses it there.
- JSON and YAML values unify like CUE values. They do not override the `values.cue` of the instance package. Only `opm controller install` layers, as before.
