---
title: "Install the CLI"
description: "Download the opm CLI for Linux, macOS or Windows, verify it and put it on your PATH."
type: how-to
weight: 15
---

The `opm` CLI ships as a prebuilt binary on each [GitHub release](https://github.com/open-platform-model/cli/releases) of `open-platform-model/cli`. This page installs [v{{opm:cli.version}}](https://github.com/open-platform-model/cli/releases/tag/v{{opm:cli.version}}) on Linux or macOS, then covers Windows, building from source and shell completion.

> [!NOTE]
> **Use a tagged URL**
>
> Every command on this page names one release by its tag. A `releases/latest/download/...` URL follows GitHub's Latest label instead. That label never names a pre-release, and it can name an older or a newer release than this page installs. Every release is on the [releases page](https://github.com/open-platform-model/cli/releases).

## Before you begin

- A shell with `curl`, `tar` and `sha256sum` (Linux) or `shasum` (macOS).
- Your operating system and CPU architecture. Each release carries one archive per pair:

  | OS      | Architecture                | Archive                    |
  | ------- | --------------------------- | -------------------------- |
  | Linux   | x86-64 (`amd64`)            | `opm-linux-amd64.tar.gz`   |
  | Linux   | ARM64 (`arm64`)             | `opm-linux-arm64.tar.gz`   |
  | macOS   | Intel (`amd64`)             | `opm-darwin-amd64.tar.gz`  |
  | macOS   | Apple silicon (`arm64`)     | `opm-darwin-arm64.tar.gz`  |
  | Windows | x86-64 (`amd64`)            | `opm-windows-amd64.tar.gz` |

  There is no Windows ARM64 archive.
- On Linux x86-64, a glibc-based distribution. The `linux-amd64` binary links against glibc and does not start on musl-based systems such as Alpine; [build from source](/docs/start/install-the-cli/#build-from-source) there instead.

The CLI is not published to Homebrew or any other package manager.

The CLI is tested with Kubernetes 1.37 and 1.38.

## 1. Download the release

Set the version and your system, then download the archive and the release's checksum file:

```sh
OPM_VERSION=v{{opm:cli.version}}
OS=linux      # linux or darwin
ARCH=amd64    # amd64 or arm64
curl -fsSLO "https://github.com/open-platform-model/cli/releases/download/${OPM_VERSION}/opm-${OS}-${ARCH}.tar.gz"
curl -fsSLO "https://github.com/open-platform-model/cli/releases/download/${OPM_VERSION}/checksums.txt"
```

## 2. Verify the download

Check the archive against its SHA-256 sum in `checksums.txt`. On Linux:

```sh
grep " opm-${OS}-${ARCH}.tar.gz$" checksums.txt | sha256sum --check
```

On macOS:

```sh
grep " opm-${OS}-${ARCH}.tar.gz$" checksums.txt | shasum -a 256 --check
```

The output should look similar to this:

```text
opm-linux-amd64.tar.gz: OK
```

Any other result means the download is damaged or is not the released file. Delete it and download again.

> [!TIP]
> **Check the release attestation**
>
> CLI releases are immutable, and GitHub attests the assets of each one. With the [GitHub CLI](https://cli.github.com/) you can check that the archive is the asset the release published:
>
> ```sh
> gh release verify-asset "${OPM_VERSION}" "opm-${OS}-${ARCH}.tar.gz" -R open-platform-model/cli
> ```
>
> ```text
> Calculated digest for opm-linux-amd64.tar.gz: sha256:<digest>
> Resolved tag v{{opm:cli.version}} to sha1:<commit>
> Loaded attestation from GitHub API
>
> ✓ Verification succeeded! opm-linux-amd64.tar.gz is present in release v{{opm:cli.version}}
> ```
>
> The releases carry no other signature or build provenance.

## 3. Put opm on your PATH

Extract the binary and install it into a directory on your `PATH`:

```sh
tar -xzf "opm-${OS}-${ARCH}.tar.gz" opm
sudo install -m 0755 opm /usr/local/bin/opm
```

To install without `sudo`, use a directory you own that is on your `PATH`, such as `~/.local/bin`:

```sh
install -m 0755 opm ~/.local/bin/opm
```

> [!NOTE]
> **macOS and browser downloads**
>
> The macOS binaries are not signed or notarized by Apple. A file downloaded with a browser is quarantined, and macOS refuses to run it. Download with `curl` as in step 1, or clear the quarantine flag on the extracted binary with `xattr -d com.apple.quarantine opm`.

## 4. Check that it worked

```sh
opm version
```

The output should look similar to this:

```text
opm version {{opm:cli.version}} (<commit>) built <build time> with <Go version>
CUE SDK: <CUE version>
```

The first line names the release, the commit it was built from, the build time and the Go version. The second names the CUE SDK built into the CLI. If your shell reports `opm: command not found`, the install directory from step 3 is not on your `PATH`.

## Install on Windows

The Windows archive holds `opm.exe`. In PowerShell, download it and the checksum file, and compare the sums:

```powershell
$Version = "v{{opm:cli.version}}"
$Base = "https://github.com/open-platform-model/cli/releases/download/$Version"
Invoke-WebRequest "$Base/opm-windows-amd64.tar.gz" -OutFile opm-windows-amd64.tar.gz
Invoke-WebRequest "$Base/checksums.txt" -OutFile checksums.txt
$Expected = (Select-String -Path checksums.txt -Pattern " opm-windows-amd64.tar.gz$").Line.Split(" ")[0]
$Actual = (Get-FileHash opm-windows-amd64.tar.gz -Algorithm SHA256).Hash.ToLower()
if ($Actual -eq $Expected) { "OK" } else { "MISMATCH" }
```

On `OK`, extract the archive with the `tar` that ships with Windows, move `opm.exe` into a folder on your `Path`, and run `opm version` in a new terminal:

```powershell
tar -xzf opm-windows-amd64.tar.gz
```

## Build from source

With Go 1.27.5 or newer, `go install` builds the same release from its tag:

```sh
go install github.com/open-platform-model/cli/cmd/opm@v{{opm:cli.version}}
```

The binary lands in `$(go env GOPATH)/bin`, or in `$GOBIN` when it is set. Put that directory on your `PATH`. A binary built this way reports `opm version dev (unknown) built unknown`, because only the release build stamps the version in.

## Turn on shell completion

`opm completion` prints a completion script for `bash`, `zsh`, `fish` or `powershell`. To load it in the current shell, run the line for your shell.

Bash, with the `bash-completion` package installed:

```bash
source <(opm completion bash)
```

Zsh, with `compinit` loaded:

```zsh
source <(opm completion zsh)
```

Fish:

```fish
opm completion fish | source
```

To load completion in every new shell, `opm completion <shell> --help` prints where to write the script for that shell.

## Upgrade notes

To upgrade, install the new version over the old one. These versions need a look first. Every version that is not listed needs nothing.

### 1.9.0

**`--wait` now tells the truth for an app that the controller manages.** Until now, `opm instance apply --wait` of such an app ended well as soon as the controller had applied the objects, also when the app never started. Now it succeeds only when the controller reports the app healthy, and it exits 1 when that does not happen within `--timeout`, 5 minutes unless you set it. **Check every script that passes `--wait`:** one that went on beside a broken app stops there now, and one whose app starts slowly needs a longer `--timeout`. The page [Wait until an app runs](/docs/diagnostics/wait-until-an-app-runs/) says what the wait looks at.

Three details for such a script:

- When the apply changes nothing, `--wait` asks the controller to look at the app again. The controller renders it once more.
- A `--wait` that you interrupt with Ctrl-C exits 1. A script that looks for 130 has to look for 1.
- The controller must be 1.1.0 or newer. With an older one, a `--wait` after an apply that changed nothing ends with an error.

**`--wait` ends at once at a failure.** It no longer waits for the whole `--timeout` when a task has failed, or when Kubernetes reports the rollout of a `Deployment` as stuck. A rollout that was stuck already before the apply does not end it, because you may have repaired the cause. This holds for both owners. For an app of the controller, a failed task ends the wait early from controller 1.9.0 on. A failed task does not run again by itself: the error says what you need before the next apply, mostly a `kubectl delete job`.

**An apply no longer fails while the controller is still at work.** For an app of the controller, `opm instance apply` could exit 1 with `Reconciliation in progress` although the change went through, also without `--wait`. Now it waits for the end of that work.

**An apply to a suspended app says how it goes on.** The error has the command that takes `opmodel.dev/suspend` off the namespace, or sets `spec.suspend` to `false`. And an apply right after you took the annotation off waits for the controller, where it could end at once with the old report.

**`--wait` of an app that `opm` manages looks at all objects at once.** Until now, an object that was healthy once was not looked at again, so an app that crashed while a task still ran counted as healthy. Now it has to be healthy at the end. The command also exits 1 when somebody applies another version while it waits, because the health of yours is then not known.

**`--wait` sees a failed task that a policy rewrote.** When a policy of your cluster changes a task while it is made, such as its image, a second apply leaves the task as it is. `--wait` did not look at it then, and said that the app was healthy beside the failed task. Now it exits 1.

**An object can name fields that `opm` leaves alone.** Set the annotation `opmodel.dev/unmanaged-fields` in the module, or by hand, with one field on each line:

```bash
kubectl annotate deployment shop-web -n shop opmodel.dev/unmanaged-fields=.spec.replicas
```

`apply`, its dry run and `opm instance diff` then keep the value of the cluster, and print `leaves .spec.replicas alone`. Write a field as Kubernetes does in a conflict, such as `.spec.template.spec.containers[name="web"].image`. A key with a dot stands as it is, such as `.data.db.password`. To keep a changed port, name the whole list, `.spec.ports`: a port that you name by its number stays beside the one of the module, and Kubernetes refuses two ports of one name. Such a refusal names the annotation. A line that names no field gives a warning and stops nothing. Of a list whose entries have no name, such as `.metadata.finalizers`, the output says only `.metadata.finalizers[an entry]`, because the value can be a password. To keep such an entry, name the whole list. A module sets the annotation on a component, so each object of the component gets it: there is no warning for the `Service` when the `Deployment` beside it has the field. **Upgrade every `opm` that applies the app, and for an app of the controller the controller to 1.9.0, before you rely on it:** an older one does not know the annotation and sets the field to the value of the module.

**An object that cannot be read is no longer applied.** When the cluster gives no answer to the read right before an object is applied, `opm` tries again for some seconds. Then it leaves the object out, applies the others, and exits with an error that names it. Before, it went on as if the object were not there. Run the apply again when the cluster answers.

**`opm instance status` and `--wait` judge some objects in another way.** A custom resource whose status is about an earlier version of its spec is `NotReady` now, until its program has seen the change. And an object of another project that shares its kind with one of Kubernetes, such as the `Service` of Knative, is judged by its own `Ready` condition. Both can show `NotReady` where the status looked fine before.

### 1.8.0

**`opm` knows the two annotations of a namespace.** With controller 1.8.0, `opmodel.dev/suspend` holds all apps of a namespace, and `opmodel.dev/prune` decides whether their objects are deleted. See [Suspend or protect a namespace](/docs/operating/suspend-or-protect-a-namespace/). Use `opm` 1.8.0 for every person and every script before somebody sets `opmodel.dev/prune: "true"` or gives the controller `--default-prune`: before a delete, `opm` 1.7.0 and older say that the objects stay, and the controller deletes them.

**A command warns and goes on.** For an app that `opm` applies itself, `apply` and `delete` name an annotation that speaks against them, and do what they did before. The warnings go to standard error, and the exit codes and the JSON and YAML output are the same. A user who may not read the namespace gets no warning.

**For an app of the controller, `opm` says what the controller says.** `opm instance delete`, `opm instance diff` and `apply` read `status.prune` and name what decided. With an older controller they read `spec.prune`, as before. Check your scripts for four things:

- `apply --no-prune` exits 2 when the annotation or the default of the controller says to delete, and not only when `spec.prune` is true. It is accepted when the annotation keeps the objects. Right after you upgrade the controller, it also exits 2 until the controller has looked at the app, unless `spec.prune` is `false`, or `spec.prune` is not set and the annotation says `false`.
- An `apply` that renders nothing needs `--force` in the same cases.
- `opm instance delete` exits 2 and deletes nothing when the objects were to stay and that changed while the command ran, for example because somebody changed the annotation. Run it again.
- The messages of a delete changed. They name the annotation or the default, and `spec.prune: false` is now called "false" and not "not set".

An `apply` to an app of the controller in a suspended namespace writes the change, waits, and exits 1, as it does for `spec.suspend: true`. It now says why before it waits.

### 1.7.0

**You can mark an object to stay.** With the annotation `opmodel.dev/keep=true`, OPM does not delete an object when you delete its instance or when a new version no longer has it. Read [Mark an object to stay](/docs/diagnostics/kept-volume-claims/#mark-an-object-to-stay). Upgrade the controller too: an older controller, and an older `opm`, deletes a marked object without a word. If you go back to an older `opm`, the mark protects nothing there.

**The question before a delete names disks that go along.** Kubernetes deletes a disk claim when the object it belongs to is deleted, such as the database of an operator. `opm instance delete` now names such a claim and the command that keeps it. With `--yes` and `--dry-run` it prints the same lines as warnings, so a script that fails on a `WARN` line can stop now. The delete needs one more right to know this: `list` on `persistentvolumeclaims`. Without it, it says so and goes on.

Check scripts that read the output of `opm`:

- The question of `opm instance delete` says "the PersistentVolumeClaims it tracks are kept". Before, it said "PersistentVolumeClaims are kept".
- A claim that the instance tracks, and that goes because its owner is deleted, is listed as `- deleted`. Before, it was listed as `= kept`, although Kubernetes deleted it.
- The last line of `opm controller uninstall` counts marked objects apart when there are any, for example `1 kept`.

### 1.6.1

**`apply` takes back a port that somebody changed with `kubectl`.** After `kubectl edit` or `kubectl rollout undo` changed a port, `opm instance apply` stopped with `Duplicate value` at each new port. Now it goes through, and the pods start again when it changes them. The same holds for a variable, the source of a volume, a mount and the kind of a probe. `opm` takes only from `kubectl` and from the OPM controller, and only what Kubernetes refuses the apply for, and it prints a line for each field, such as `took .spec.ports[port=8080,protocol="TCP"] back from kubectl-edit`. Other changes by hand stay as they were.

**Check what you changed with `kubectl` on purpose:** a port, a variable, the source of a volume, a mount or the kind of a probe. Put it into the values of the instance or into the module before the next apply. A volume matters most. If you moved it to a PersistentVolumeClaim by hand, the next apply starts the app on the volume of the module again. The claim is not deleted, but the app does not see its data. One case is safe: a `StatefulSet` whose module brings its own claim. While the claim that you set by hand exists, `apply` and `diff` refuse such a change with exit code 2, and nothing changes. To see what the next apply takes back, run `opm instance diff` or `opm instance apply --dry-run`. Such a dry run now exits 0, where it exited 1 before.

**What another program holds is not taken.** This is also so when that program set only a detail of the port, such as its host port. Then `apply` stops as before, and the message names the program and the field. To give a port back to OPM, change it once with `kubectl edit`; the next `apply` takes it from there.

### 1.6.0

**`opm module init` now makes a module on catalog 5.** If your cluster has a `Platform`, it must have `opmodel.dev/catalogs/opm@v5` before you apply such a module. To add it, use `opm` and the controller 1.5.0 or newer and read [Move to catalog 5](/docs/authoring/move-to-catalog-5/). When a `Platform` does not have the catalog major that a module uses, `opm` refuses the module and prints a hint with the command that adds it. A cluster without a `Platform` needs nothing: each module brings its own catalog. An existing `Platform` does not change at an upgrade. To stay on catalog 4, name the older template: `opm module init <module-path> standard@v1`. Your existing modules do not change.

**Copy catalog 5 to your mirrors first.** If your machine reads a mirror, copy the templates 2.0.0 and catalog 5.0.0 to it, or use `standard@v1`. Without them, `opm module init` finds no template. If the controller reads another registry than `opm`, that registry needs catalog 5.0.0 before the `Platform` names it: a `Platform` with a catalog that cannot be fetched does not build, and then modules on catalog 4 do not render either.

**An older `opm` can get the new template.** `opm` 1.5 and older with the full path of a template and no version, `--from opmodel.dev/templates/standard`, takes the template on catalog 5. Add `@v1` to the path for catalog 4.

**`opm controller install` gives a new cluster both catalogs.** A cluster that already has a `Platform` keeps it as it is. With `--catalog-prerelease`, the command takes the newest prerelease of each catalog, and the newest release of a catalog that has none. Check a script that expects one entry in the `Platform`.

### 1.5.0

**`opm controller install` now installs controller 1.5.0.** Upgrade `opm` and the controller together: from `1.5` on, both have the same middle number. After a cluster has controller 1.5.0, an `opm` older than 1.5 stops before each apply to it with "upgrade the CLI before applying against this cluster". So upgrade `opm` for every person and every script that applies to that cluster. Read the controller's [upgrade notes](/docs/start/install-the-controller/#upgrade-notes) first.

**`apply` refuses a version that would start an app on an empty disk.** When a `StatefulSet` of the new version would mount another volume claim than the one that holds its data, `opm instance apply`, `opm module apply` and their dry runs stop with exit code 2 and write nothing, and `opm instance diff` exits 2 after the differences. No flag lifts this. It also stops when the app is not running and both claims exist, with one exception: when you apply exactly what was last applied with success, and the claim that it mounts exists, the app comes back on that claim. So you can restore a `StatefulSet` that somebody deleted. Check before you move to a catalog that changes how a claim is made.

When you get this refusal, nothing was changed and your data is where it was. You can leave the app on the version that runs. The message names both claims and gives commands; it gives no delete command for a claim without the instance label. Run a delete command only when you do not need the data, and against the same cluster as `opm`. The message names the page "Move to catalog 5", which describes how to move a disk. That page is published with catalog 5.0.0.

**A claim that you take the instance label off is no longer removed.** After you copy data to a new claim, you can remove the label `module-instance.opmodel.dev/name` from the old claim. `apply --delete-data` and `opm instance delete --delete-data` then leave it in the cluster, and the next apply that would prune it stops tracking it. Do this for a claim that your module no longer renders: a claim that it still renders gets the label back with the next apply. Controller 1.5.0 does the same for an instance that it manages.

**`opm instance delete` can wait after a change of owner.** For an instance that you set to `spec.owner: cli`, and while the controller's `Deployment` runs, it waits until the controller has seen the change, then deletes. `--timeout` shortens each of these waits:

- The controller took the instance over and does not answer: after `--timeout` nothing is deleted. The message gives two ways out: scale the `Deployment` that it names to zero, or, when the controller is broken for good, remove the finalizer of the instance. After a scale to zero the delete goes ahead, but the `ModuleInstance` stays in `Terminating` until a controller runs again or the finalizer is removed.
- The controller never took the instance over and does not answer: the delete goes on after 10 seconds, with a warning.
- You may not read the controller's `Deployment`: the delete goes on after 15 seconds at most, with a warning. This also applies on a cluster without a controller.

Without the `Deployment`, or with no replica, the delete does not wait. It also does not wait when only the `Deployment` of an earlier install (`opm-operator-system`) may not be read; it warns then. An interrupt during a wait deletes nothing.

Check scripts that read the output of `opm`:

- The `AGE` column of `opm instance list` is now `APPLIED`. It was always the time since the last apply. The fields of `-o json` and `-o yaml` did not change.
- With `-o json` or `-o yaml`, `instance list` with no instance prints `[]`. Before, it printed a sentence.
- With `-o json`, `instance build` or `module build` that renders nothing prints `[]`. Before, it printed nothing. YAML, the default, still prints nothing.
- An apply that you interrupt near its end now exits 1 and says `interrupted`. Before, it could exit 0.
- `opm instance diff` can now exit 2, for the disk refusal above.

**Other changes:**

- `opm instance events --watch` also shows the events of pods that start after the command.
- An app that a `ModulePackage` installs is named as such, and `instance list` says which apps it does not list. `instance status` names the objects that drifted.
- A provider can be deleted when the only instance that asks for its contract was applied without it.

### 1.4.0

**`opm controller install` now installs controller 1.3.0.** Read its [upgrade notes](/docs/start/install-the-controller/#upgrade-notes) first: a finished task that changed is replaced, keys and fields that a module no longer renders are removed, and a second owner of an instance is refused.

**The order of an upgrade:** first `opm`, then the controller, and the catalog 4.10.1 last.

**Commands on a controller-managed instance are stricter.** Check scripts that apply or delete such an instance.

- `opm instance delete` of an instance with `spec.prune` now waits for the controller to take the instance over. Before, a delete right after a hand-over removed only the `ModuleInstance`, said that the controller pruned the resources, and left them running. If the controller does not take over within `--timeout`, the command exits 2 and deletes nothing. To look for leftovers of an earlier delete, use the label `module-instance.opmodel.dev/uuid`, as in the 1.3.1 note below.
- The closing line of that delete counts only resources that are gone, and lists each other one.
- `apply` with values that render nothing needs `--force` when `spec.prune` is set. Before, it removed the whole app. A script that does this on purpose must add `--force`.
- `apply --no-prune` exits 2 when `spec.prune` is set. Before, the flag was ignored and the objects were removed. To keep them, set `spec.prune` to `false`.
- `apply --platform` now prints a warning: the controller renders with the Platform of the cluster.

**`apply` refuses an instance that a `ModulePackage` installs.** Before, both owners were accepted, and deleting one removed the objects of the other. Before you upgrade, look for such pairs: compare `status.instanceUUID` of `kubectl get moduleinstances,modulepackages -A -o yaml`. To keep one of a pair, do not delete the other while `spec.prune` is set on it: set `spec.prune` to `false` first. `opm instance delete` of such an instance now exits 2 and names the package. To remove only the record that `opm` keeps, and leave the resources to the package, run `kubectl delete moduleinstance <name> -n <namespace>`.

`opm` now deletes or replaces a local file only when it can show that it wrote the file. In all other cases it stops before it writes, and names the file. Check your scripts for these changes.

**`opm platform pull <dir> --force` deletes nothing now.** Earlier versions deleted everything in `<dir>` before they wrote the two files. If you used `--force` on a folder that holds other files, make sure that those files are still there. Now the pull writes only `cue.mod/module.cue` and `platform.cue`. `--force` refreshes an earlier pull, or adds the two files to a folder that has neither of them. It stops with exit code 2 if one of the two files is not from a pull, or is a link. A script that used `--force` to empty the folder must do that itself.

**Large whole numbers are recorded exactly.** Earlier versions rounded a whole number above 9007199254740992 in `spec.values`, and an instance that was handed to the controller ran with the rounded number. The next apply writes the number you wrote, so the objects of a controller-managed instance can change. Before you upgrade, check long identifiers: `kubectl get moduleinstances -A -o json | grep -E '[0-9]{16,}'`. A whole number outside the 64-bit range is now refused.

**A kept volume claim follows its instance.** After a change of the module path, `apply` sets the identity label of a kept claim to the new identity. This needs the right to patch it. Without the right, `apply` warns and keeps the earlier identity on record.

**`apply` removes what it used to leave behind.** Upgrade `opm` and the controller before you move to a catalog that renders `Secret` objects with `data`: an older tool loses the list of old keys, and removed keys then stay for good.

- A key that your module no longer has is removed from the `Secret`, and `apply` prints `removes key`. Before, it stayed. Check that nothing still reads an old key.
- A workload that stops rendering its replica count, for example when autoscaling is turned on, keeps the count it has. Before, it fell to 1.
- After you take an instance back from the controller (`spec.owner: cli`), a field that your module drops is removed. Before, it stayed.
- A finished task that the cluster cleaned up does not run again while the task itself did not change, and `status` shows it as `Complete`. `status` knows this only after one apply with this version, and only for an instance that `opm` applies. A failed task that was cleaned up counts the same way: change the module to run it again.

**`--split` refuses files that are not its own.** `opm module build --split` and `opm instance build --split` replace a file only when it holds the same object (kind, API group and name) and OPM manages that object. A file that you changed to hold other content, a second object or a link stops the build with exit code 2. Then nothing is written. Move the file away, or choose another `--out-dir`.

**`opm config init` keeps your files.**

- `--force` first saves the old config as `<file>.bak`, `<file>.bak.1` and so on. Delete the copies that you do not need. A copy can hold the same private data as the config.
- With `--config` or `OPM_CONFIG`, `--force` replaces only an opm config: a file with `package config` or the `// OPM CLI Configuration` header.
- `init` no longer deletes a `platform.cue` beside the default config. No command reads that file, and you can delete it. `opm config vet` now prints a notice and passes. Before, it failed.

**`registry login` uses your credential helper.** When the Docker config has `credsStore` or `credHelpers` for the host, as Docker Desktop sets it, the helper now stores the credential. Before, it went into the file in plain text and no command used it. The command removes that plain copy. A helper that fails or does not answer now fails the login: repair the config or the helper. A `credsStore` helper that is not installed, as after Docker Desktop was removed or in WSL, does not: `opm` writes the plain entry, which works, and warns that the password stands in the file. The command also reads the credential back, so an entry in `DOCKER_AUTH_CONFIG` that shadows it fails the login.

**A config file that you name must exist.** `--config` and `OPM_CONFIG` with a file that is not there now exit 5. Before, the command ran with the defaults, against your current cluster. Check scripts and environments that set `OPM_CONFIG`.

**`platform check` judges what the cluster's Platform asks for.** Without a directory it now checks `spec.registry` and the active registrations, and exits 2 with the controller's reason when the controller refused the Platform. Before, it checked the last package that was built, and passed. A pipeline that runs it can now fail: fix the Platform that it names.

**Other changes:**

- `opm module init` refuses a target that exists, also a link to nothing, and does not remove it.
- `opm module version set`, `opm catalog version set` and `opm registry login` keep a linked file as a link. They change the file that the link points to. Before, the link became a normal file and the other file stayed old.

**`apply` asks the cluster about every object before it writes.** It sends each object as a server-side dry run first. When the cluster refuses one, the apply stops with exit code 1 and nothing is written. Before, the other objects were applied, which could take an app offline, for example when a label of a component changed the selector of a running workload. Some objects cannot be asked alone, such as a custom resource whose definition the same apply creates. The apply goes on for them as before. When the cluster gives no answer, for example because an admission webhook fails or too many requests arrive, the apply stops and writes nothing: try again. An app that brings its own webhook, such as cert-manager, is the exception: a server error then does not stop the apply, so that the apply can repair the webhook. An object that the webhook judges fails as before.

**A finished one-time task that changed is replaced.** Kubernetes cannot change the pod template of a `Job`. When a `Job` of the instance has finished and its spec changed, `apply` now deletes it and its pods, and creates the new one, so **the task runs again**. It prints the line `replaced`. Before it deletes, it asks the cluster whether it would create the new task, under a name that ends in `-opm-check`, and keeps the old one when the answer is no. `--dry-run` and `diff` say `would replace`. A task that still runs is never touched: the apply stops and names it. `apply` records what it applied of each task, so a task that did not change is never run again, with these exceptions:

- A task that somebody deleted and that sets no time to live is created again. That is the way to run it again.
- A record that an older version wrote has no entry for the task yet. Then `apply` treats the task as unchanged only when nothing in the whole instance changed. Otherwise a finished task that the cluster cleaned up is created again, and a task that an admission policy rewrote can be replaced.
- The record needs a controller of version 1.3.0 or later, which defines the field. With an older one, the same holds as for an old record.

Before you upgrade, check which tasks of your modules must not run a second time, for example a database migration: a change to such a task now runs it.

**`opm instance diff` compares with what the apply would store.** It now shows added and removed fields, and no longer shows differences that only the server writes, such as `1Gi` for `1024Mi`. It names the keys of a `Secret` that change and never prints a value. This needs the right to patch the objects. Without it, `diff` warns and compares as before. A script that reads `No differences found` can now see differences that were there before.

### 1.3.1

**Two applies of one instance at the same moment can now fail.** Before, both could exit 0 and leave a resource that no record listed, so that no later apply or delete removed it. Now the apply that ends last records the resources of both, exits 1 and asks you to run it again. Two complete applies of the same content both succeed. `opm instance delete` keeps the record in the same way when an apply finishes while it runs: run the delete again.

**An apply now stops when the instance is being deleted** and a finalizer still holds its `ModuleInstance`. Before, the applied resources lost their record when the `ModuleInstance` went. Run it again when the `ModuleInstance` is gone.

An older version can have left a resource that no record lists. To look for one:

1. Read the identity of the instance: `kubectl get moduleinstance <name> -n <namespace> -o jsonpath='{.status.instanceUUID}'`.
2. List the resources with the label `module-instance.opmodel.dev/uuid=<identity>`, for example `kubectl get all,configmaps,secrets,persistentvolumeclaims -n <namespace> -l module-instance.opmodel.dev/uuid=<identity>`.
3. Compare them with `opm instance tree <name> -n <namespace>`. Pods, ReplicaSets and volume claims that a workload makes itself are not leftovers.
4. Delete with `kubectl` what the tree does not list and you no longer need. Deleting a volume claim can delete its data.

### 1.3.0

No command and no flag is removed. Exit codes changed, so that the same failure gives the same code in every command. Check any script that tests an exit code.

**`opm controller install` now installs controller 1.2.0.** Read its [upgrade notes](/docs/start/install-the-controller/#upgrade-notes) first: condition and event messages are reworded, and two inputs that never worked are now refused.

| Failure | Code now | Before |
| --- | --- | --- |
| A module or values file that does not parse or load (`module vet`, `module eval`) | 2 | 1 |
| An instance path whose package does not load (`instance status`, `tree`, `events`, `delete`) | 2 | 1 |
| A file where a directory is expected (`module vet`, `build`, `apply`) | 2 | 1 |
| A `--platform` directory that is not a platform module (`module vet`, `build`, `apply`, `platform check`) | 2 | 1, or 5 in `platform check` |
| A file or directory that does not exist, `-f` files and `--platform` included | 5 | 1 or 2 |
| A module or version that is not published (`module build`, `module apply`, `module init`, `instance init`, `controller install --version`) | 5 | 2 |
| A dependency version that is not published (`instance vet`, `build`, `apply`, `diff`, `platform check`, `platform pull`, `publish`) | 5 | 2 |
| The same in `module vet`, `module eval`, `tidy`, and `instance status`, `tree`, `events` and `delete` with a file or directory | 5 | 1 |
| A registry that refuses access (401 or 403) | 4 | 1, 2 or 3 |
| `catalog registry check` with a 403 | 4 | 5 |
| A registry that cannot be reached or fails: `module build` of a directory, `instance vet`, `build`, `apply`, `diff`, `platform check`, `platform pull` | 3 | 2 |
| The same in `module eval`, `tidy`, `instance init`, and `instance status`, `tree`, `events` and `delete` with a file or directory | 3 | 1 |
| The cluster cannot be reached (`apply`, `diff`, `module apply`, `status`) | 3 | 1 or 2 |
| The cluster gives no answer during the rights check of `controller install` | 3 | 4 |
| The cluster denies the read (`platform check`, `platform pull`) | 4 | 5 |

A registry that answers 403 to a rate limit is not a login problem: the code is 3 and the message says to try again later.

Also new:

- A registry that refuses a module is no longer reported as "has no published versions". The message names the login command and shows the registry's answer. Some registries refuse a path that does not exist, so check the path too.
- Before a publish, a registry that refuses to list the path gives a warning, not an error. The push gives the answer.
- `module vet`, `module eval` and `publish` name the file and line of a syntax error.
- Refusals name an instance by namespace and name, not by its UUID. JSON output now carries the name also when you address an instance by its UUID.
- `apply` of a controller-managed instance exits 2 at once when the cluster certainly runs no controller: no controller Deployment, the one of the earlier install included, and no controller has ever reported on the Platform. The spec is still written. `status` says it too, and its JSON output can carry `notRunning`. When there is no controller Deployment but a controller has reported on the Platform, for example after `opm controller uninstall`, both print one warning that names `opm controller install` and go on as before. In every other case both behave as before.
- `apply` and `status` of a controller-managed instance warn at once when the controller Deployment is scaled to zero, and name the `kubectl scale` command. `apply` then waits as before.
- An unreachable cluster reads `cannot reach the cluster at <server>: <cause>` without the request that failed, and one hint line follows the failure.

Error texts changed. Check any script that reads the text of an error.

- **A refused value, a module or a platform that does not load, and a failed render print findings.** After a header with the count, each problem is one sentence that starts with the field, such as `values.replicas: got string "three", want int`, then your file and line, then at most one place in a module. The CUE message, its internal paths and its long list of positions are gone.
- **A value of a field that the module marks as secret is not printed,** with `--verbose` too. A word without quotes in a value is not quoted back: the finding says to put text in quotes, or to check the name.
- **The line about `values.cue` moved into the finding:** a `-f` file that conflicts says "one values file adds to another and cannot override it".
- **A refused demand of a component** reads `components.db: needs the trait ...`, not `unresolved trait demand`.
- **`opm controller install` names the file and line of a refused value,** or says that it is a recorded value.
- The Go functions `GroupedErrorsFromError` and `GroupedError` of `pkg/errors` are deprecated. The CLI no longer uses them.

The output changed too. Check these if a script of yours reads it.

- **A publish dry run says `GO (dry run)`** and that nothing was pushed. It no longer says that it is pushing.
- **`opm instance delete` without `--wait`** says that the cluster accepted the delete, not that all resources have been deleted.
- **`opm platform check` prints the verdict first** and lists the defined contracts only with `--verbose`. Contracts that nothing implements are counted in one line; those that need a provider are still listed.
- **The header of `opm instance tree`** reads `name (module path, version v1.2.3)`.
- **Warnings are new** for `--out-dir` without `--split`, and for older files in the folder of a split.
- **`opm module init` repairs more:** when it creates `cue.mod/module.cue`, it writes the dependencies too.
- **The log line "connecting to cluster" before a connection error is gone.** The error itself is printed once.

### 1.2.0

No command and no flag is removed. Check these if you publish modules or catalogs, keep a config file, scaffold modules from a script, or have a script that reads the output of `apply`, `status`, `list` or `diff`, passes values files or deletes a provider.

**Controller**

- **`opm controller install` now installs controller 1.1.0.** Read its [upgrade notes](/docs/start/install-the-controller/#upgrade-notes) first: a delete of a provider that is in use now waits, and an instance with a missing ServiceAccount is no longer `Ready`. This CLI also works with controller 1.0.6, but there `--force-provider` cannot remove a provider that other instances use.

**Apply and status**

- **A failed apply is now recorded.** When the cluster refuses a resource, or SIGINT or SIGTERM stops an apply, the instance records what was applied, so `opm instance status`, `list` and `delete` see it. Nothing is pruned until an apply succeeds in full.
- **Ctrl-C and SIGTERM during an apply now end with exit code 1,** after the record is written, not with 130 or 143. That is so during `--wait` too. A second Ctrl-C ends the process at once.
- **`--no-prune` keeps the skipped resources on record,** those that are still the instance's. A later apply without the flag prunes them, and `opm instance delete` removes them. Resources that an older version skipped are not on record: find them by the label `module-instance.opmodel.dev/name`.
- **The output of apply changed.** It lists each pruned resource, the success line counts them, a dry run says `would create` and `would configure`, and `opm instance delete --dry-run` says `would delete`.
- **Rights in one namespace are enough to apply.** A user who may not read CustomResourceDefinitions can apply. A denied cluster check before an apply now exits 4, not 2. Run `opm controller install --rbac` again, with your `--user` or `--group`, to update the `opm-cli-user` role.
- **`module build`, `module vet` and `module apply` use `kubernetes.namespace` of the config file** when you pass no `-n` and set no `OPM_NAMESPACE`. Before, they used `default`. If the file names another namespace than `default` and the app runs in `default`, `module apply` exits with code 2 and writes nothing. Pass `-n default` to update the app that runs, or `-n <namespace>` to install a new one. If the app runs in both, a plain apply now updates the one in the namespace of the config file. If that namespace does not exist yet, add `--create-namespace`.
- **A controller-managed instance that the controller reports as failed is now `NotReady`.** `opm instance status` exits 2 with the reason, also while the resources of an earlier apply run well, and while the controller has not yet reconciled the latest change. A suspended instance is `NotReady` too.
- **An instance whose last apply by the CLI did not finish is `NotReady`,** and `status` says so and exits 2. Run the apply again.
- **An instance that runs nothing is shown.** `status`, `tree` and `events` no longer report it as not found, and `list` shows `Ready (0/0)` instead of `Unknown (0/0)`.
- **`opm instance diff` says what apply does with each orphan,** for example that a volume claim is kept. It accepts `--no-prune` and `--delete-data`.

**Delete**

- **Deleting a provider that other instances use is refused** with exit code 2, and the refusal names them, also when the instance is controller-managed without `spec.prune`. Delete those instances first, or pass `--force-provider`. See [A provider is installed but not registered](/docs/diagnostics/provider-not-registered/).
- **Every delete reads one `TransformerRegistration`, the one of the instance's name.** If you may not read it, the delete says that it could not check and goes on. Any other failed read stops the delete before anything is removed.
- **Deleting a provider that the CLI applies removes its `TransformerRegistration` too,** if you may delete it. If you may not, the delete says what stays and how to remove it.

**Values files**

- **A values file can be JSON or YAML.** `-f prod.yaml` and `-f prod.json` work on every command that takes `-f`, also together with CUE files. Older versions accepted such a file on `opm instance` commands and ignored it. If a script of yours passes one, its values count now: run `opm instance diff` before the next apply.
  - JSON and YAML are plain data, with no imports, references or rules of their own. Use CUE when you need those.
  - A values file adds values and does not override. When the `values.cue` of the instance sets another value for the same field, the command stops and names both files. Remove the field from `values.cue` to set it from a file.
  - A field beside `values` in a JSON or YAML file is an error. In a CUE file it is a warning when nothing uses it.

**Publish**

- **A publish refuses more.** It refuses a file that looks like a secret (`.env`, `.env.*`, `.envrc`, an SSH private key) and a module published as a catalog. `.env.example` and the like pass, and so does an environment file that the module embeds. A private key is refused even when the module embeds it. Move any other such file out of the directory. Look at a version you published before: everyone who can read it can read its files.
- **Symbolic links.** A publish never uploaded a link. It now refuses one that the module loads through (an embedded file, or CUE in a package that the module loads; in a catalog, every `.cue` file and directory with CUE files): replace it with a copy. Other links still publish, and the plan lists them as left out.
- **A publish judges what it uploads.** With `--skip-override-check`, a publish is now refused when the module does not load without the local replacement, for example when the replaced dependency is not published yet. Publish the dependency first.
- **The publish plan lists the files.** Every publish and dry run prints each file it uploads and the total size.
- **One version rule.** `opm module version set`, `opm catalog version set`, `opm module vet` and a publish refuse a version with build metadata (`+build`) or leading zeros. `version set` also refuses a version outside the major of the module path. To move to the next major, change the module path first.

**Config and scripts**

- **`opm config init` and `opm config vet` use the file you name.** With `--config` or `OPM_CONFIG` set, `init` writes that file (before, it wrote `~/.opm/config.cue`), and `vet` checks it.
- **A mistyped subcommand fails.** `opm module vett` exits 1 and names the nearest command. Before, it printed help and exited 0.
- **An argument that no command reads is an error.** `opm config vet ci.cue` and `opm version junk` exit 1. To check a file, use `opm config vet --config ci.cue`.
- **`opm module init` does not nest.** In a directory that already holds an OPM module (`identity/identity.cue`), `opm module init <path>` is refused. To repair that module, add `--dir .`. To create another module there all the same, add `--dir <name>`. A plain CUE module at the top of a repository changes nothing. It is refused too in a folder whose `cue.mod/module.cue` already names the path you give; add `--dir .` to repair it.
- **A scaffold starts in the major of its path.** A `@v2` path gives version `2.0.0`. Before, it gave `0.1.0`, which failed vet.
- **Some names are refused at the start:** a CUE keyword such as `if`, `identity`, more than 63 characters, and a major such as `@v01`.
- **A registry that never answers is an error after one minute.** Older versions waited for ever. The error names the registry.
- **To build the CLI from source, you need Go 1.27.5 or newer.**

### 1.1.0

Nothing changes for you if no module in your cluster registers its own catalog as a provider. `kubectl get transformerregistrations` lists the ones that do.

- **A provider module is installed without its registration.** `opm instance apply` and `opm module apply` install the software, leave the `TransformerRegistration` out and warn. Only the controller can register a provider. See [A provider is installed but not registered](/docs/diagnostics/provider-not-registered/).
- **A provider that serves apps must be upgraded through the controller.** The CLI refuses the apply with exit code 2 and writes nothing. Check a script that upgrades a provider.
- **Apply an instance that uses a provider once more.** The CLI now records which contracts an instance needs, so that the instance is counted when somebody upgrades or removes the provider. An instance from an older CLI has no such record until you apply it again.

### 1.0.5

Nothing to do, unless one of your modules embeds a data file.

- **A module can [embed a data file](/docs/authoring/embed-a-data-file/).** Older versions stopped the render of such a module with an `@embed` error. When a controller installs the module, the controller must be 1.0.5 too.
- **An error now shows its whole reason.** The CLI printed only the first part of some CUE errors, for example `@embed` without the name of the missing file. Check a script that compares the exact text of an error.

### 1.0.4

This version fixes known vulnerabilities in the standard library of Go, which every older version contains. Upgrade soon if you reach the internet through a proxy whose own address starts with `https://`: the proxy could read a request that should be private ([GO-2026-7049](https://pkg.go.dev/vuln/GO-2026-7049)). No command changes. To build the CLI from source, you need Go 1.26.12 or newer.

### 1.0.3

**`opm controller uninstall --remove-finalizers` now waits.** It stops the controller first, and removes the finalizers only when the pods of the controller are gone. Before, the running controller could put a finalizer back, and a later delete of that instance hung. The wait takes at most 5 minutes; set another limit with `--timeout`. When the time runs out, the command exits with code 1 and changes no instance, and you can run it again. Check the time limit of a script that runs this command.

**Repair after an uninstall with an older version.** If no controller runs in the cluster and the delete of an instance hangs, the finalizer is still on it. Remove it by hand. The objects of the app stay in the cluster:

```sh
kubectl patch moduleinstance <name> -n <namespace> --type merge -p '{"metadata":{"finalizers":null}}'
```

This removes every finalizer of the instance. Look at `metadata.finalizers` first, and keep an entry that is not `opmodel.dev/cleanup`.

### 1.0.2

**`--instance-name` on `opm module apply` and `opm module build` now works.** Older versions accepted the flag and ignored it, so the app got the default name `<module name>-debug`. If a script passes the flag, the next `opm module apply` deploys a **second** app under the new name, and the old one keeps running. Do one of these before you upgrade the script:

- To keep the running app, remove the flag.
- To move to the new name, apply once with the flag, move the data that you need, then delete the old app with `opm instance delete <module name>-debug -n <namespace>`.

The flag is an old spelling of `--name`. Use `--name` in new scripts. The two together are refused.

### 1.0.1

`opm catalog registry check` with no registry configured exits with code 2. Before, it exited with 5, the code for "not published". Change a script that reads that code.

## Next steps

- [Quickstart](/docs/start/quickstart/), which starts with `opm config init` to configure the CLI
- [Install the controller](/docs/start/install-the-controller/)

<!-- The site fills the version placeholder of this page with the release of the docs bundle, so the samples hold no digest, commit, build time or tool version, and nothing on the page changes at a release. The steps are tested against a release. Last run on 2026-12-17 against v1.0.0-beta.18, Linux amd64 on Fedora: steps 1 to 4 ran as written (install into a scratch directory instead of /usr/local/bin), and the checksum line, `gh release verify-asset` and `opm version` printed the forms that the samples show; `go install ...@v1.0.0-beta.18` built with go1.26.10 and printed `opm version dev (unknown) built unknown with go1.26.10`; the linux-amd64 binary is dynamically linked against glibc; the windows archive holds `opm.exe`; GitHub's Latest named v0.6.0, which has no assets, so releases/latest/download/opm-linux-amd64.tar.gz returned 404. From the earlier runs against v1.0.0-beta.4 and v1.0.0-beta.5 (2026-10-03), not repeated: the checksum line for darwin-arm64 and windows-amd64, verified with sha256sum; the linux-amd64 binary fails to start on alpine:3 (missing dynamic library), and linux-arm64 is statically linked; the PowerShell block ran in the mcr.microsoft.com/powershell container on Linux (prints OK; tar extracts opm.exe), not on Windows; the macOS steps, the shasum line and the Gatekeeper note were not run on a Mac, and .goreleaser.yml has no signing or notarization; the same `go install` in golang:1.26-alpine builds and runs; bash, zsh (with compinit) and fish completion load (bash `complete -p opm` shows `__start_opm`, zsh `_comps[opm]` is `_opm`). Run the steps again when the release process, the archive names or the output of `opm version` change. -->
