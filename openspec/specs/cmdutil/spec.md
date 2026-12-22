# Capability: cmdutil

## Purpose

The `internal/cmdutil` package provides shared command utilities for the `module` and `instance` subcommands. It centralizes flag group management, render pipeline orchestration, Kubernetes client creation, and output formatting helpers so that each command file contains only its unique logic.

## Requirements

### Requirement: RenderFlags struct registers a consistent set of render-related flags

The `RenderFlags` struct SHALL provide an `AddTo(*cobra.Command)` method that registers the flags `--values`/`-f` (string array, repeatable), `--namespace`/`-n` (string), `--instance-name` (string), and `--platform` (string, a platform module directory) on the given cobra command. Flag names, short aliases, and default values SHALL be identical to the current per-command registrations.

#### Scenario: RenderFlags registers all four flags on a cobra command

- **WHEN** `RenderFlags.AddTo(cmd)` is called on a new cobra command
- **THEN** the command SHALL have a `--values` flag (short: `-f`) of type `StringArray` with default `nil`
- **AND** the command SHALL have a `--namespace` flag (short: `-n`) of type `String` with default `""`
- **AND** the command SHALL have a `--instance-name` flag of type `String` with default `""`
- **AND** the command SHALL have a `--platform` flag of type `String` with default `""`

#### Scenario: RenderFlags values are accessible after flag parsing

- **WHEN** a command using `RenderFlags` is invoked with `--values a.cue -f b.cue -n production --instance-name my-app --platform ./platform`
- **THEN** `RenderFlags.Values` SHALL equal `["a.cue", "b.cue"]`
- **AND** `RenderFlags.Namespace` SHALL equal `"production"`
- **AND** `RenderFlags.InstanceName` SHALL equal `"my-app"`
- **AND** `RenderFlags.Platform` SHALL equal `"./platform"`

### Requirement: K8sFlags struct registers Kubernetes connection flags

The `K8sFlags` struct SHALL provide an `AddTo(*cobra.Command)` method that registers `--kubeconfig` (string) and `--context` (string) on the given cobra command.

#### Scenario: K8sFlags registers both flags on a cobra command

- **WHEN** `K8sFlags.AddTo(cmd)` is called on a new cobra command
- **THEN** the command SHALL have a `--kubeconfig` flag of type `String` with default `""`
- **AND** the command SHALL have a `--context` flag of type `String` with default `""`

#### Scenario: K8sFlags values are accessible after flag parsing

- **WHEN** a command using `K8sFlags` is invoked with `--kubeconfig /path/to/config --context staging`
- **THEN** `K8sFlags.Kubeconfig` SHALL equal `"/path/to/config"`
- **AND** `K8sFlags.Context` SHALL equal `"staging"`

### Requirement: InstanceSelectorFlags carries and validates the resolved instance selector

The `InstanceSelectorFlags` struct SHALL carry the resolved instance selector (`InstanceName` or `InstanceID`, plus `Namespace`). It SHALL provide a `Validate()` method that enforces mutual exclusivity between `InstanceName` and `InstanceID`, and requires exactly one to be present.

#### Scenario: Both selectors set is rejected

- **WHEN** `InstanceSelectorFlags.Validate()` is called with both `InstanceName` and `InstanceID` set to non-empty strings
- **THEN** it SHALL return an error with message containing `"--instance-name and --instance-id are mutually exclusive"`

#### Scenario: Neither selector set is rejected

- **WHEN** `InstanceSelectorFlags.Validate()` is called with both `InstanceName` and `InstanceID` set to empty strings
- **THEN** it SHALL return an error with message containing `"either --instance-name or --instance-id is required"`

#### Scenario: Exactly one selector set is accepted

- **WHEN** `InstanceSelectorFlags.Validate()` is called with `InstanceName` set to `"my-app"` and `InstanceID` set to `""`
- **THEN** it SHALL return no error

### Requirement: InstanceSelectorFlags provides a LogName helper

The `InstanceSelectorFlags` struct SHALL provide a `LogName()` method that returns the instance name if set, or a truncated instance ID prefix (first 8 characters) formatted as `"instance:<prefix>"` otherwise. This is used for scoped logger creation. <!-- Was: ReleaseSelectorFlags.LogName, "release:<prefix>" (enhancement 0002, "Every `release`-named file and directory is renamed on disk (extends D8 to the filesystem)") -->

#### Scenario: LogName prefers instance name

- **WHEN** `LogName()` is called with `InstanceName` set to `"my-app"`
- **THEN** it SHALL return `"my-app"`

#### Scenario: LogName falls back to truncated instance ID

- **WHEN** `LogName()` is called with `InstanceName` set to `""` and `InstanceID` set to `"a1b2c3d4-e5f6-7890-abcd"`
- **THEN** it SHALL return `"instance:a1b2c3d4"`

### Requirement: NewK8sClient creates a Kubernetes client or returns a connectivity ExitError

The `NewK8sClient` function SHALL accept a `*config.ResolvedKubernetesConfig` and an API warnings string. It SHALL create a `kubernetes.Client` using `kubernetes.NewClient`. On failure, it SHALL return an `*ExitError` with `Code` equal to `ExitConnectivityError`.

#### Scenario: NewK8sClient succeeds with valid kubeconfig

- **WHEN** `NewK8sClient` is called with a valid kubeconfig and context
- **THEN** it SHALL return a non-nil `*kubernetes.Client`
- **AND** the error SHALL be `nil`

#### Scenario: NewK8sClient returns connectivity error on failure

- **WHEN** `NewK8sClient` is called and `kubernetes.NewClient` returns an error
- **THEN** it SHALL return an `*ExitError` with `Code` equal to `ExitConnectivityError`

### Requirement: cmdutil package does not import the cmd package

The `internal/cmdutil` package SHALL NOT import `internal/cmd`. All dependencies SHALL flow in one direction: `cmd` imports `cmdutil`. The `cmdutil` functions SHALL accept their dependencies (OPMConfig, registry, verbose flag) as explicit parameters rather than accessing package-level state.

#### Scenario: Dependency direction is enforced

- **WHEN** the Go toolchain compiles the project
- **THEN** `internal/cmdutil` SHALL have no import path that includes `internal/cmd`
- **AND** `internal/cmd` MAY import `internal/cmdutil`

### Requirement: Flag groups compose without conflict on a single cobra command

Multiple flag group structs SHALL be usable on the same cobra command without flag name collisions. When a command uses both `RenderFlags` and `K8sFlags`, all flags from both groups SHALL be registered and independently accessible.

#### Scenario: RenderFlags and K8sFlags compose on one command

- **WHEN** both `RenderFlags.AddTo(cmd)` and `K8sFlags.AddTo(cmd)` are called on the same command
- **THEN** the command SHALL have all 6 flags registered (values, namespace, instance-name, platform, kubeconfig, context)
- **AND** each flag SHALL be independently settable without conflict

### Requirement: PrintValidationError groups CUE positions on any error

When the error chain carries CUE errors with at least one valid source position, `PrintValidationError` SHALL print a summary line counting the distinct issues followed by the grouped CUE details (each distinct message once, with every source position that reports it). Typed kernel refusals (unresolved demands) and `ValidationError` values with details keep their dedicated formats. For other errors, `PrintValidationError` SHALL use the standard key-value log format.

#### Scenario: Kernel validation error with CUE positions

- **WHEN** `PrintValidationError` is called with the error returned by the kernel's values validation for a values file that violates `#config`
- **THEN** the output SHALL include the summary message with the issue count
- **AND** the output SHALL include the grouped CUE details, each with the values file position, as plain text on stderr

#### Scenario: Generic error without CUE details

- **WHEN** `PrintValidationError` is called with a plain `error`
- **THEN** the output SHALL use the standard error log format with the message and error key-value pair

### Requirement: Positional instance arguments preserve the selector semantics

The `instance` subcommands that consume `InstanceSelectorFlags` SHALL resolve their positional `<file|name|uuid>` argument to the same selector the former `--instance-name`/`--instance-id` flags carried: identical resolution, output, and exit codes for equivalent inputs. <!-- Was: --release-name/--release-id (0002 D-X4.2), then --instance-name/--instance-id flags -->

#### Scenario: instance delete resolves a name argument

- **WHEN** `opm instance delete my-app -n production` is run
- **THEN** it SHALL resolve and delete the instance exactly as a name selector for `my-app` in `production`

#### Scenario: instance status resolves a name argument

- **WHEN** `opm instance status my-app -n production` is run
- **THEN** it SHALL produce the same status output a name selector for `my-app` in `production` produces

### Requirement: Commands build the instance selector from their positional argument

Commands SHALL build the resolved instance selector from their positional `<file|name|uuid>` argument through `InstanceArg.ToSelectorFlags`; no command registers `--instance-name`/`--instance-id` flags for cluster queries. <!-- Was: ReleaseSelectorFlags, --release-name/--release-id (enhancement 0002 ("Every `release`-named file and directory is renamed on disk (extends D8 to the filesystem)")) -->

#### Scenario: A command builds its selector from the positional argument
- **WHEN** a command builds the resolved instance selector
- **THEN** it builds it from its positional `<file|name|uuid>` argument through `InstanceArg.ToSelectorFlags`, and registers no `--instance-name`/`--instance-id` flags for cluster queries

### Requirement: ShowRenderOutput returns an ExitError with ExitValidationError when the render has errors

The render output function (`render.ShowOutput`) SHALL accept a render result and output options (verbose flag). It SHALL:

1. Check for render errors: if present, format and print render errors via `printValidationError`, then return an `*ExitError` with `ExitValidationError`.

#### Scenario: ShowRenderOutput returns error when render has errors

- **WHEN** `render.ShowOutput` is called with a result containing errors
- **THEN** it SHALL call `printValidationError` with the errors
- **AND** it SHALL return an `*ExitError` with `Code` equal to `ExitValidationError`

### Requirement: ShowRenderOutput shows compact transformer matches by default and detailed matches in verbose mode

The render output function (`render.ShowOutput`) SHALL accept a render result and output options (verbose flag). It SHALL:

2. Show transformer match output: verbose mode shows module metadata and match reasons; default mode shows compact match lines.

#### Scenario: ShowRenderOutput shows compact matches in default mode

- **WHEN** `render.ShowOutput` is called with verbose set to `false` and a result containing transformer matches
- **THEN** it SHALL print one line per match using `FormatTransformerMatch`
- **AND** it SHALL print a warning for each unmatched component using `FormatTransformerUnmatched`

#### Scenario: ShowRenderOutput shows detailed matches in verbose mode

- **WHEN** `render.ShowOutput` is called with verbose set to `true`
- **THEN** it SHALL print module metadata (name, namespace, version, components)
- **AND** it SHALL print match details including the match reason
- **AND** it SHALL print per-resource validation lines

### Requirement: ShowRenderOutput logs the render warnings via the module-scoped logger

The render output function (`render.ShowOutput`) SHALL accept a render result and output options (verbose flag). It SHALL:

3. Log any warnings from the render result via the module-scoped logger. The warnings are worded by the CLI from the kernel's advisory diagnostic rows (unhandled optional traits, and resolved-versions rows marked newer); the render result carries no kernel-authored message strings to pass through.

#### Scenario: ShowRenderOutput logs warnings

- **WHEN** `render.ShowOutput` is called with a result that has warnings
- **THEN** each warning SHALL be logged via the module-scoped logger at warn level

### Requirement: PrintValidationError accepts a message string and an error

The `PrintValidationError` function SHALL accept a message string and an error.

#### Scenario: PrintValidationError is called with a message and an error
- **WHEN** `PrintValidationError` is called
- **THEN** it accepts a message string and an error

### Requirement: The render refusal printer accepts a render error and prints the component name, transformer FQN and cause of a transform error

The render refusal printer (`printValidationError`, funnelling into `cmdutil.PrintValidationError`) SHALL accept a render error and print it with appropriate diagnostic information. For transform errors, it SHALL print the component name, transformer FQN, and cause.

#### Scenario: Transform error

- **WHEN** `printValidationError` is called with a transform error
- **THEN** the output SHALL include the component name, transformer FQN, and the cause error

### Requirement: The render refusal printer prints the component names of an unmatched-components refusal and the candidate transformers in verbose mode

For an unmatched-components refusal the render refusal printer SHALL print the component names; in verbose mode it SHALL additionally print, for each, the candidate transformers the render build evaluated with the required labels each was found to lack (or the primitive FQNs its bodies conflicted at), while the default output stays one line per component.

#### Scenario: Unmatched components error with diagnostics

- **WHEN** `printValidationError` is called with an unmatched-components refusal
- **THEN** the output SHALL include the unmatched component names
- **AND** in verbose mode, for each, the candidate transformers evaluated for it with the labels the predicate found missing
- **AND** in default mode, one line per component and no candidate rows

### Requirement: The render refusal printer prints every contract key and the competing catalogs of an over-subscription refusal

For an over-subscription refusal the render refusal printer SHALL print every contract key and the catalogs competing for it from the single typed cause that carries them all.

#### Scenario: Over-subscribed contracts print once

- **WHEN** `printValidationError` is called with a refusal carrying two over-subscribed contract keys
- **THEN** both keys and their competing catalogs SHALL be printed, read from one typed cause rather than from two separately joined errors

### Requirement: Unresolved demands are rendered from the demand rows and name the defining catalog

Unresolved demands SHALL be rendered from the demand rows themselves, without reconstructing an aggregate error to reach the formatter, and each row SHALL name the catalog that defines the demanded contract when the row carries one.

#### Scenario: Unresolved demands format from rows

- **WHEN** the CLI formats a render refusal carrying unresolved demands
- **THEN** the formatter SHALL take the demand rows directly, and its output SHALL name each component, kind and contract key with the same-base alternatives the platform implements, or an explicit nothing-implements line

#### Scenario: A defined but unimplemented demand names its catalog

- **WHEN** an unresolved-demand row carries the registry key of the catalog that defines the demanded contract
- **THEN** the line SHALL name that catalog, distinguishing "defined by this catalog and implemented by nothing" from a contract no enabled catalog defines at all

#### Scenario: A demand no catalog defines keeps the plain line

- **WHEN** an unresolved-demand row carries no defining catalog
- **THEN** the output SHALL keep the nothing-implements line unchanged, naming no catalog

### Requirement: ResolveInventory resolves the record by instance ID or by instance name

`query.ResolveInventory` (in `internal/workflow/query`) SHALL resolve a `ModuleInstance` record from an `*InstanceSelectorFlags`. If `InstanceID` is non-empty, it SHALL resolve via `inventory.FindRecordByInstanceUUID` (list the namespace's CRs, match `status.instanceUUID`); otherwise it SHALL resolve via `inventory.GetRecord` (direct GET by `InstanceName`).

#### Scenario: Resolve by instance name

- **WHEN** `InstanceSelectorFlags.InstanceName` is set and the `ModuleInstance` record exists
- **THEN** `ResolveInventory` SHALL return the matching inventory record with its live resources

#### Scenario: Resolve by instance UUID

- **WHEN** `InstanceSelectorFlags.InstanceID` is set and a `ModuleInstance` in the namespace carries that `status.instanceUUID`
- **THEN** `ResolveInventory` SHALL return the matching inventory record with its live resources

### Requirement: ResolveInventory returns an InstanceNotFoundError with exit code 5 when no record is found

When no record is found, `query.ResolveInventory` SHALL return an `InstanceNotFoundError` with exit code 5. <!-- Was: cmdutil.ResolveInventory over *ReleaseSelectorFlags, ReleaseID/ReleaseName, ReleaseNotFoundError (enhancement 0002, "Every `release`-named file and directory is renamed on disk (extends D8 to the filesystem)") -->

#### Scenario: Instance not found

- **WHEN** the underlying lookup finds no `ModuleInstance` record
- **THEN** `ResolveInventory` SHALL return an `InstanceNotFoundError` carrying exit code 5

### Requirement: ResolveInventory returns the live resources and the missing entries on success

On success `query.ResolveInventory` SHALL also return the live resources and the missing entries from `inventory.DiscoverResourcesFromInventory`.

#### Scenario: A successful resolution returns the live resources and the missing entries
- **WHEN** `query.ResolveInventory` resolves a record
- **THEN** it also returns the live resources and the missing entries from `inventory.DiscoverResourcesFromInventory`

### Requirement: ExitCodeFromK8sError maps a Kubernetes error to the exit code of its cause

`cmdutil.ExitCodeFromK8sError` SHALL return the exit code of the cause of a Kubernetes error, read from the typed error chain and never from the error text, also when the error is wrapped with `%w`: 5 (`ExitNotFound`) for NotFound, 4 (`ExitPermissionDenied`) for Forbidden or Unauthorized, 3 (`ExitConnectivityError`) for a connectivity failure, and 1 (`ExitGeneralError`) for any other error.

#### Scenario: Wrapped denial keeps its code

- **WHEN** a Forbidden error is wrapped with `fmt.Errorf("...: %w", err)`
- **THEN** `ExitCodeFromK8sError` SHALL return 4

#### Scenario: API statuses keep their codes

- **WHEN** the error is NotFound, Unauthorized, ServiceUnavailable, ServerTimeout or BadRequest
- **THEN** `ExitCodeFromK8sError` SHALL return 5, 4, 3, 3 and 1 in that order

### Requirement: A request with no response is a connectivity failure and a cancellation is not

A connectivity failure SHALL be a server timeout, service unavailable, or a request to which the cluster sent no response: an error chain that holds a `net.Error` or `context.DeadlineExceeded`, such as a refused connection, a host name that does not resolve, a timeout or a failed TLS handshake. A chain that holds `context.Canceled` SHALL NOT be a connectivity failure, also when it holds a `net.Error`.

#### Scenario: Refused connection is a connectivity failure

- **WHEN** a request fails because the connection to the API server is refused
- **THEN** `ExitCodeFromK8sError` SHALL return 3

#### Scenario: Deadline is a connectivity failure

- **WHEN** a request fails with `context.DeadlineExceeded` in its error chain
- **THEN** `ExitCodeFromK8sError` SHALL return 3

#### Scenario: Cancellation is not a connectivity failure

- **WHEN** a request fails with a `*url.Error` that wraps `context.Canceled`
- **THEN** `ExitCodeFromK8sError` SHALL return 1

### Requirement: A lookup with no registry configured names the missing registry

When no registry is configured (no `--registry`, no `OPM_REGISTRY`, no `registry` in the config file and no `CUE_REGISTRY`) and a lookup of a module, catalog or template is answered with no version of it at all, the command SHALL exit 2 with a message that says no registry is configured, names what was looked up, and points to `opm config init` and `OPM_REGISTRY`. It SHALL NOT say that the artifact has no published version. With a registry configured the refusal of the lookup SHALL be unchanged.

#### Scenario: Install with no registry configured

- **WHEN** `opm controller install` runs with no registry configured, with or without `--catalog-prerelease` or `--skip-platform`
- **THEN** the command exits 2 with the no-registry message before any cluster call
- **AND** the message does not say that the catalog or the module has no published release

#### Scenario: A module or template lookup with no registry configured

- **WHEN** `opm module build` of a published module, `opm instance init` or `opm module init` runs with no registry configured
- **THEN** the command exits 2 with the no-registry message

#### Scenario: A registry is configured

- **WHEN** a configured registry holds no version of the looked-up path
- **THEN** the command refuses as before and does not say that no registry is configured
