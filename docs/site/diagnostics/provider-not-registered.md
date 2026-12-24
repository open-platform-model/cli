---
title: "A provider is installed but not registered"
description: "opm instance apply and opm module apply install the software of a provider module and leave its registration out: what the warning and the refusal mean, and how to install a provider through the controller."
type: how-to
weight: 33
---

A provider module installs software and a `TransformerRegistration`, which says which catalog writes the objects for that software. Only the OPM controller accepts a registration, and only for an instance that the controller manages. `opm instance apply` and `opm module apply` therefore install the software and leave the registration out: they do not send it and do not record it in the instance. `opm module build`, `opm instance build` and `vet` still show it and check it.

## The warning

```text
this module is a provider: apply installs its software but does not register it as a provider, so instances cannot use it as one. To register it, install it through the controller (spec.owner: controller)
```

The apply goes on and exits with code 0. `--dry-run` shows the same warning. If you only want the software, there is nothing to do.

A registration that an older `opm` release applied for the instance never served. The next apply removes it, and `--no-prune` keeps it.

## The refusal

```text
apply refused: TransformerRegistration "default.backup-provider" serves the platform, and the CLI does not register providers, so its upgrade would put new software beside the old catalog
Upgrade this instance through the controller (spec.owner: controller)
nothing was applied
```

The platform uses the catalog of this registration now. The command writes nothing and exits with code 2, also with `--dry-run`. No flag lifts the refusal. Upgrade the provider through the controller.

The command reads the registration `<namespace>.<name>` of the instance. When RBAC forbids that read, it warns and goes on. The warning names the right that is missing: `get` on `transformerregistrations.opmodel.dev`.

## Install a provider through the controller

You need the [controller](/docs/start/install-the-controller/) in the cluster, and the module must be in a registry, because the controller cannot read a local folder.

The controller applies the objects of an instance as the ServiceAccount that `spec.serviceAccountName` names. That ServiceAccount needs the right to create `TransformerRegistration` objects. This right is for platform administrators: a registration changes how the objects of other instances are written. The controller ships an unbound ClusterRole, `opm-controller-transformerregistration-admin-role`, with `create`, `update`, `patch` and `delete`. The controller also reads an object before it applies it, so grant `get` too. This example does both with a role of its own. Change the names, the module path and the version:

```yaml
apiVersion: v1
kind: ServiceAccount
metadata:
  name: backup-provider-applier
  namespace: default
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: backup-provider-applier
rules:
  - apiGroups: ["opmodel.dev"]
    resources: ["transformerregistrations"]
    verbs: ["get", "list", "watch", "create", "update", "patch", "delete"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: backup-provider-applier
subjects:
  - kind: ServiceAccount
    name: backup-provider-applier
    namespace: default
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: backup-provider-applier
---
apiVersion: opmodel.dev/v1alpha1
kind: ModuleInstance
metadata:
  name: backup-provider
  namespace: default
spec:
  module:
    path: example.com/modules/backup_provider@v0
    version: v0.1.0
  serviceAccountName: backup-provider-applier
  prune: true
```

The ServiceAccount also needs the rights for every other object that the module renders. Grant them with a Role or a ClusterRole of your own. Add `spec.values` when the module needs values. Save the manifests to a file and apply it with `kubectl apply -f <file>`.

## Hand over an instance that the CLI installed

The CLI never changes `spec.owner`. To give an instance to the controller, create the ServiceAccount and its rights, then change the instance yourself:

```sh
kubectl patch moduleinstance backup-provider -n default --type merge \
  -p '{"spec":{"owner":"controller","serviceAccountName":"backup-provider-applier","prune":true}}'
```

The controller then renders the module at the recorded version and values, applies all of it, and registers the provider. After this, `opm instance apply` only edits the instance, and the controller applies it.

You cannot hand over a module that you applied from a local folder, because the controller reads modules only from a registry. Publish the module first, and apply the instance again from the registry before you hand it over.

## Delete a provider

`opm instance delete` of a provider that other instances use is refused before anything is deleted, with exit code 2, and names those instances. A dry run shows the same refusal. It holds for a controller-managed instance without `spec.prune` too. An instance that is being deleted does not count, unless other instances use it as a provider too. Delete the instances first, then the provider.

To delete it anyway, pass `--force-provider`. The instances then have no provider. For an instance that the controller manages, the flag sets the annotation `opmodel.dev/force-provider-delete: "true"` on the `ModuleInstance`. A controller 1.0.x does not know the annotation and holds the registration while instances use it: the command says what blocks.

For an instance that the CLI applies, the command also removes the `TransformerRegistration` that an earlier time under the controller left. That needs `delete` and `patch` on `transformerregistrations.opmodel.dev`. Without them the command says what stays and how to remove it.

If you may not list instances in all namespaces, the command says that it checked only one namespace. If you may not read the registration, it says that it could not check whether the instance is a provider. A registration that fails to delete for another reason stops the command: nothing of the instance is deleted.
