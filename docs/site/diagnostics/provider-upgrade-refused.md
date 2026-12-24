---
title: "A provider upgrade is refused"
description: "opm instance apply and opm module apply check the TransformerRegistration of a provider before they write anything: what the refusal and the warnings mean, their exit codes, and what to do."
type: how-to
weight: 70
---

A provider module installs software and a `TransformerRegistration`, which says which catalog writes the objects for that software. The controller checks the registration after it is installed. `opm instance apply` and `opm module apply` install by themselves, so they run the same check before their first write. A provider whose new registration would be refused stays as it is when instances depend on it.

The check runs only when a controller has recorded a platform on the `Platform` resource. It judges against that platform, also when you render with `--platform`. It runs only for a registration that the apply changes: one with the same `catalog`, `version`, `provides` and `providerRef` as the stored one takes nothing away and is not checked. It is a help and not a guard: the controller checks every registration again, and an apply by another tool is not checked. An instance that the controller manages is checked by the controller.

## The message

```text
apply refused: the controller would refuse TransformerRegistration "backup.k8up" (ContractSubscribed): Contract opmodel.dev/catalogs/opm/traits/backup@v4 is already provided by subscribed catalog opmodel.dev/catalogs/velero@v2; a contract has exactly one provider, so disable that subscription or withdraw this claim
1 instance(s) would lose their provider of opmodel.dev/catalogs/opm/traits/backup@v4: team-a/db
nothing was applied. Use a provider version that passes the check, or remove those instances first
```

A render that no longer holds a registration that the instance applied before is refused too, also with `--no-prune`:

```text
apply refused: the render no longer holds TransformerRegistration "backup.k8up", which provides opmodel.dev/catalogs/opm/traits/backup@v4
1 instance(s) still require it: team-a/db
nothing was applied. Keep the registration in the provider's module, or remove those instances first
```

The last form is for a registration that no longer lists a contract that instances require:

```text
apply refused: TransformerRegistration "backup.k8up" would stop providing opmodel.dev/catalogs/opm/traits/restore@v4
1 instance(s) still require it: team-a/db
nothing was applied. Keep the contract in the provider's catalog, or remove those instances first
```

## What it means

| Message | Meaning | Exit code |
| --- | --- | --- |
| `apply refused:` | Instances would lose a contract that they require. Nothing was written. | 2 |
| `the controller will refuse ... No instance loses a provider` | A warning. The apply goes on, and the registration shows the refusal. | 0 |
| `cannot check TransformerRegistration ... before the apply` | Instances could lose a contract and no answer can be given now. Nothing was written. | 3 when the registry or the cluster did not answer, otherwise by the error |
| `could not check TransformerRegistration ... No instance loses a provider` | A warning. No answer can be given now, and no answer could stop this apply. The controller checks the registration after the apply. | 0 |
| `cannot check ... registry refused the credentials` | Instances could lose a contract, and your registry login cannot read the catalog, which says nothing about the login of the controller. Nothing was written. | 4 |
| `skipping the provider upgrade check ... denied by RBAC` | A warning. You may not read what the check needs. The apply goes on. | 0 |
| `Could not check whether instances require ...` | A warning. You may not list the instances of all namespaces. The apply goes on. | 0 |

`--dry-run` runs the same check and exits 2 on a refusal.

## What to do

- Use a version of the provider that passes the check. The refusal says which rule failed and on which value.
- Or remove the instances that the message names, then apply again. No flag lifts the refusal.
- When the check cannot be made, fix the cause that the message gives and run the command again. The command reads the catalog with your registry settings. When the registry refuses your credentials, run `opm registry login <host>` with the host that the message names.

## Which instances count

An instance counts by its `status.requiredContracts`. The provider's own instance counts only for a contract that it required before and that its new render still requires. The controller writes it, and `opm instance apply` and `opm module apply` write it too. An instance that an earlier `opm` release installed has no such list until it is applied again.
