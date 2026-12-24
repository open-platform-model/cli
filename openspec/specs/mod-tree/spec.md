# Capability: mod-tree

## Purpose

`opm instance tree` shows the component and resource hierarchy of a deployed instance without touching module source. It reads the instance's inventory from its ModuleInstance CR, fetches each tracked resource, groups them by component, walks Kubernetes ownership references down through ReplicaSets to Pods, and renders the result as a column-aligned box-drawing tree or as JSON/YAML.

## Requirements

### Requirement: Tree discovers resources via inventory

The `opm instance tree` command SHALL discover deployed resources by looking up the instance's ModuleInstance record (via `query.ResolveInventory` / `inventory.DiscoverResourcesFromInventory`), then fetching each tracked resource by GVK + name. It MUST NOT require module source or re-rendering. The instance is identified by the positional `<file|name|uuid>` argument defined in the `inst-commands` capability.

#### Scenario: Tree shows deployed resources by instance name

- **WHEN** the user runs `opm instance tree jellyfin -n media`
- **THEN** the command SHALL look up the ModuleInstance record for instance name `jellyfin` in namespace `media` and display all tracked resources

#### Scenario: Tree shows deployed resources by instance UUID

- **WHEN** the user runs `opm instance tree abc123-def456 -n media`
- **THEN** the command SHALL resolve the argument as an instance UUID, look up its ModuleInstance record in namespace `media`, and display all tracked resources

#### Scenario: No resources found

- **WHEN** no ModuleInstance record is found for the given instance and namespace, or none of its tracked resources is live
- **THEN** the command SHALL exit with code 5 and report `instance "<name>" not found in namespace "<namespace>"`, or `no resources found` when the record tracks resources and none is live

#### Scenario: The record tracks nothing

- **WHEN** the record tracks no resource
- **THEN** the command SHALL print an empty tree and exit 0

### Requirement: Tree groups resources by component

The command SHALL group resources by the `component.opmodel.dev/name` label recorded in the inventory. Resources SHALL be sorted alphabetically by component name. Resources without a component label SHALL be grouped under a special section labeled `(no component)` displayed last.

#### Scenario: Resources grouped by component label

- **WHEN** resources have labels `component.opmodel.dev/name=server`, `component.opmodel.dev/name=database`, and `component.opmodel.dev/name=ingress`
- **THEN** the tree output SHALL show three component groups: `database`, `ingress`, `server` (alphabetically sorted)

#### Scenario: Resources without component label

- **WHEN** some resources lack the `component.opmodel.dev/name` label
- **THEN** those resources SHALL be grouped under `(no component)` section displayed after all named components

#### Scenario: Empty component label treated as missing

- **WHEN** a resource has `component.opmodel.dev/name=""` (empty string)
- **THEN** the resource SHALL be treated as having no component label and grouped under `(no component)`

---

### Requirement: Tree walks Kubernetes ownership chains

The command SHALL walk Kubernetes `ownerReferences` to discover child resources for workload kinds (Deployment, StatefulSet, DaemonSet, Job). Child resources SHALL be displayed as nested nodes in the tree hierarchy.

#### Scenario: Deployment shows ReplicaSets and Pods

- **WHEN** a Deployment resource is discovered
- **THEN** the command SHALL query for ReplicaSets with `ownerReferences[].uid` matching the Deployment UID
- **AND** for each ReplicaSet, SHALL query for Pods with `ownerReferences[].uid` matching the ReplicaSet UID
- **AND** display the hierarchy as Deployment → ReplicaSet → Pod

#### Scenario: StatefulSet shows Pods directly

- **WHEN** a StatefulSet resource is discovered
- **THEN** the command SHALL query for Pods with `ownerReferences[].uid` matching the StatefulSet UID
- **AND** display Pods as direct children (no ReplicaSet layer)

#### Scenario: DaemonSet shows Pods

- **WHEN** a DaemonSet resource is discovered
- **THEN** the command SHALL query for Pods with `ownerReferences[].uid` matching the DaemonSet UID
- **AND** display Pods as direct children

#### Scenario: Job shows Pods

- **WHEN** a Job resource is discovered
- **THEN** the command SHALL query for Pods with `ownerReferences[].uid` matching the Job UID
- **AND** display Pods as direct children

#### Scenario: Passive resources have no children

- **WHEN** a passive resource (ConfigMap, Secret, Service, PVC, etc.) is discovered
- **THEN** the command SHALL NOT attempt to query for child resources
- **AND** the resource SHALL be displayed as a leaf node in the tree

#### Scenario: Ownership walking fails gracefully

- **WHEN** querying for child resources fails (e.g., RBAC permissions denied)
- **THEN** the command SHALL log a debug message with the error
- **AND** display the parent resource without children
- **AND** continue processing other resources

---

### Requirement: Tree displays health status and replica counts

The command SHALL display health status for each resource using the same evaluation logic as `instance status`. For workload resources (Deployment, StatefulSet, DaemonSet), it SHALL display replica counts in `ready/desired` format. For Pod nodes, the raw Kubernetes phase string SHALL be displayed (matching `instance status` pod display).

#### Scenario: Workload shows replica count

- **WHEN** a Deployment has `status.readyReplicas=3` and `status.replicas=3`
- **THEN** the tree output SHALL display `Deployment/name  Ready  3/3`

#### Scenario: Degraded workload shows current vs desired

- **WHEN** a Deployment has `status.readyReplicas=1` and `status.replicas=3`
- **THEN** the tree output SHALL display `Deployment/name  NotReady  1/3`

#### Scenario: Job shows completion count

- **WHEN** a Job has `status.succeeded=5` and `spec.completions=10`
- **THEN** the tree output SHALL display `Job/name  NotReady  5/10`

#### Scenario: ReplicaSet shows pod count only (no health status)

- **WHEN** a ReplicaSet has `status.replicas=3`
- **THEN** the tree output SHALL display `ReplicaSet/name  3 pods`
- **AND** SHALL NOT display a health status for the ReplicaSet node
  (health is implicit in the parent Deployment's replica ratio)

#### Scenario: Pod shows phase status

- **WHEN** a Pod has `status.phase=Running`
- **THEN** the tree output SHALL display `Pod/name  Running`

#### Scenario: Pod shows detailed container status

- **WHEN** a Pod has `status.containerStatuses[].state.waiting.reason=CrashLoopBackOff`
- **THEN** the tree output SHALL display `Pod/name  CrashLoop`
  (CrashLoopBackOff is shortened to CrashLoop per the project's display convention)

#### Scenario: Passive resource shows Applied

- **WHEN** a ConfigMap, Secret, Service, or RBAC resource is discovered
- **THEN** the tree output SHALL display the resource with status `Applied`

#### Scenario: PVC shows phase and storage capacity

- **WHEN** a PersistentVolumeClaim is discovered
- **THEN** the tree output SHALL display the kind abbreviated as `PVC` (e.g. `PVC/data`)
- **AND** SHALL display the PVC lifecycle phase (`Bound`, `Pending`, or `Lost`) as the status
  - `Bound` → green (healthy — volume is attached)
  - `Pending` → yellow (transitional — waiting for provisioning)
  - `Lost` → yellow (warning — backing PersistentVolume is gone)
- **AND** SHALL display the storage capacity after the status (from `status.capacity.storage`,
  falling back to `spec.resources.requests.storage`), e.g. `PVC/data  Bound  10Gi`
- **AND** PVC nodes with no `status.phase` set SHALL display `Ready` (fallback for unprovisioned PVCs)

---

### Requirement: Tree supports depth control

The command SHALL support a `--depth` flag with values 0, 1, or 2 to control tree depth. The default depth SHALL be 2. Invalid depth values SHALL be rejected with an error.

#### Scenario: Depth 0 shows component summary

- **WHEN** the user runs `opm instance tree app -n ns --depth 0`
- **THEN** the output SHALL display component names with resource counts and aggregate status
- **AND** SHALL NOT display individual resources or Kubernetes-owned children
- **AND** SHALL NOT query the cluster for child resources

#### Scenario: Depth 1 shows components and OPM resources

- **WHEN** the user runs `opm instance tree app -n ns --depth 1`
- **THEN** the output SHALL display component groups and OPM-managed resources
- **AND** SHALL NOT display Kubernetes-owned children (Pods, ReplicaSets)
- **AND** SHALL NOT query the cluster for child resources

#### Scenario: Depth 2 shows full hierarchy

- **WHEN** the user runs `opm instance tree app -n ns --depth 2` OR omits `--depth`
- **THEN** the output SHALL display components, OPM-managed resources, and Kubernetes-owned children
- **AND** SHALL query the cluster for ReplicaSets and Pods as needed

#### Scenario: Invalid depth rejected

- **WHEN** the user runs `opm instance tree app -n ns --depth 5`
- **THEN** the command SHALL exit with code 1 and display error `invalid --depth 5: must be 0, 1, or 2`

---

### Requirement: Tree renders with colored box-drawing characters

The command SHALL render tree structure using Unicode box-drawing characters (├── └── │) with colors applied via lipgloss. Color stripping for non-TTY environments is handled automatically by lipgloss/termenv (which detects `Ascii` color profile on non-TTY stdout).

#### Scenario: Colored tree rendering in TTY

- **WHEN** the command runs in a TTY environment
- **THEN** the output SHALL use Unicode box-drawing characters for tree structure
- **AND** SHALL apply colors: cyan for component names, green for Ready/Bound status, dim for Applied, red for NotReady, yellow for Pending/Lost/Unknown, dim gray for tree chrome

#### Scenario: Status column alignment

- **WHEN** a component contains multiple resources (including children at different nesting depths)
- **THEN** the status tokens for all nodes SHALL align to the same horizontal column (two-pass rendering: measure first, then render)
- **AND** there SHALL be a minimum gap of 2 spaces between the end of the resource name and the status token

#### Scenario: Status appears before replica count

- **WHEN** a resource has both a status and a replica count (e.g. Deployment with `Ready  3/3`)
- **THEN** the status token SHALL appear before the replica count on the same line

#### Scenario: Plain rendering in non-TTY

- **WHEN** the command runs in a non-TTY environment (e.g., CI pipeline)
- **THEN** the output SHALL use Unicode box-drawing characters for tree structure
- **AND** SHALL NOT apply ANSI color codes

#### Scenario: Tree chrome uses box-drawing vocabulary

- **WHEN** rendering tree structure
- **THEN** the output SHALL use `├──` for branches with continuation, `└──` for final branches, and `│` for vertical continuation lines

---

### Requirement: Tree supports structured output formats

The command SHALL support `--output`/`-o` with values `table` (default), `json`, and `yaml` for machine-readable output. JSON and YAML output MUST be stable and contain no ANSI color codes.

#### Scenario: Default table output

- **WHEN** the user runs `opm instance tree app -n ns` without `--output`
- **THEN** the output SHALL be a colored tree with box-drawing characters

#### Scenario: JSON output

- **WHEN** the user runs `opm instance tree app -n ns -o json`
- **THEN** the output SHALL be valid JSON with structure: `{"instance": {...}, "components": [...]}`
- **AND** SHALL contain no ANSI color codes

#### Scenario: YAML output

- **WHEN** the user runs `opm instance tree app -n ns -o yaml`
- **THEN** the output SHALL be valid YAML with the same structure as JSON
- **AND** SHALL contain no ANSI color codes

#### Scenario: JSON schema includes nested children

- **WHEN** outputting JSON at depth 2
- **THEN** resources with children SHALL have a `children` array with nested child resources
- **AND** each child SHALL recursively contain its own `children` array if applicable

---

### Requirement: Tree accepts Kubernetes connection flags

The command SHALL accept `--kubeconfig` and `--context` flags for cluster connection. Kubeconfig resolution SHALL follow: explicit flag > `KUBECONFIG` env var > default path (`~/.kube/config`).

#### Scenario: Custom kubeconfig

- **WHEN** the user runs `opm instance tree app -n ns --kubeconfig /custom/config`
- **THEN** the command SHALL use the specified kubeconfig file

#### Scenario: Custom context

- **WHEN** the user runs `opm instance tree app -n ns --context prod-cluster`
- **THEN** the command SHALL use the specified Kubernetes context

#### Scenario: Default kubeconfig resolution

- **WHEN** the user runs `opm instance tree app -n ns` without `--kubeconfig`
- **THEN** the command SHALL resolve kubeconfig from `KUBECONFIG` env var if set, otherwise `~/.kube/config`

---

### Requirement: Tree fails fast on connectivity errors

The command SHALL fail immediately with a clear error message if the Kubernetes cluster is unreachable or authentication fails, using the exit codes the shared helpers assign: 3 when `cmdutil.NewK8sClient` cannot build a client, the cluster sends no response, or the API server reports itself unavailable, 4 for authentication and RBAC failures, as mapped by `cmdutil.ExitCodeFromK8sError`.

#### Scenario: Cluster unreachable

- **WHEN** the cluster specified by kubeconfig/context is not reachable
- **THEN** the command SHALL exit with code 3 and display a connectivity error message

#### Scenario: Authentication failure

- **WHEN** the kubeconfig credentials are invalid or expired
- **THEN** the command SHALL exit with code 4 and display an authentication error message

### Requirement: Tree displays instance metadata header

The command SHALL display instance metadata in the header: instance name, module path and version (read from the ModuleInstance record), and namespace.

#### Scenario: Header with module path and version

- **WHEN** the ModuleInstance record for `jellyfin-media` carries module path `opmodel.dev/community/jellyfin` and version `1.2.0`
- **THEN** the tree header SHALL display `jellyfin-media (opmodel.dev/community/jellyfin@1.2.0)` or equivalent metadata

#### Scenario: Header without module path

- **WHEN** the ModuleInstance record carries no module path
- **THEN** the tree header SHALL display instance name and version only

---

### Requirement: Tree sorts resources within components by weight

Within each component group, resources SHALL be sorted by OPM weight (ascending) and then alphabetically by name, with kind, API group and then namespace breaking any remaining tie, so the same inventory always prints in the same order. This ensures tree output matches apply order at weight granularity. The tree SHALL sort when it builds the groups; it SHALL NOT rely on the order of the inventory entries, which follow the render order of the last apply.

#### Scenario: Resources sorted by weight

- **WHEN** a component contains a Deployment (weight 100), a Service (weight 50), and a ConfigMap (weight 15)
- **THEN** the tree SHALL display ConfigMap, then Service, then Deployment (ascending weight order)

#### Scenario: Resources with equal weight sorted by name

- **WHEN** a component contains two ConfigMaps named `config-a` and `config-z` (both weight 15)
- **THEN** the tree SHALL display `config-a` before `config-z` (alphabetical)

#### Scenario: Inventory order does not decide the tree order

- **WHEN** the inventory of the last apply lists a component's Deployment `web`, Service `web`, ConfigMap `config-z` and ConfigMap `config-a` in that order
- **THEN** the tree SHALL display ConfigMap `config-a`, ConfigMap `config-z`, Service `web`, Deployment `web`, in the text, JSON and YAML outputs alike

### Requirement: Tree exit codes match CLI conventions

The command SHALL use exit codes consistently with other CLI commands: 0 for success, 1 for general errors (invalid flags), 3 for connectivity failures and 4 for permission errors (mapped by `cmdutil.ExitCodeFromK8sError`), 5 for resource not found.

#### Scenario: Successful tree display

- **WHEN** the tree renders successfully
- **THEN** the command SHALL exit with code 0

#### Scenario: Invalid flags

- **WHEN** the user provides an invalid flag value such as an out-of-range `--depth`
- **THEN** the command SHALL exit with code 1

#### Scenario: No resources found

- **WHEN** no ModuleInstance record or tracked resources exist for the instance
- **THEN** the command SHALL exit with code 5

#### Scenario: Cluster connectivity error

- **WHEN** the cluster is unreachable
- **THEN** the command SHALL exit with code 3

### Requirement: The tree header shows the module path and its version apart

The header of the table output SHALL read `<instance> (<module path>, version <version>)`.

#### Scenario: A path with a major

- **WHEN** the module path ends in `@v0` and the version is `v0.1.2`
- **THEN** the header reads `(<path>@v0, version v0.1.2)`
