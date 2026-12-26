---
title: "Embed a data file"
description: "Keep a config file or a dashboard as its own file in a module, and use it in a component."
type: how-to
weight: 22
---

CUE can read a file into a module when it evaluates the module. Use this for text that you do not want to write as CUE: a long config file, or a dashboard that another tool exports. The file ships inside the published module, so the person who installs the module gets it too.

This is CUE's own `embed` attribute, and OPM takes along each file that an attribute names. Two things differ from a ConfigMap that `kubectl create configmap --from-file` makes. The file is fixed when you publish the module, not when somebody installs it. And you can use the content anywhere in the module, not only in a ConfigMap.

## Before you begin

- The `opm` CLI 1.0.5 or newer. The controller must be 1.0.5 or newer too when it installs the module. Older versions stop the render with an `@embed` error.
- A module that passes `opm module vet`, as in [Your first module](/docs/authoring/your-first-module/).

## Steps

1. Put the file in the module, in the same directory as the CUE file that uses it, or in a directory below it. For example, `files/nginx.conf`:

   ```text
   server {
     listen 80;
   }
   ```

2. In the CUE file, add `@extern(embed)` above the `package` line, with an empty line after it. Without it, CUE ignores the attribute of the next step.

3. Name the file in an `@embed` attribute. This component puts it in a ConfigMap:

   ```cue
   @extern(embed)

   package my_module

   import res "opmodel.dev/catalogs/opm/resources/v1beta2"

   #components: config: {
   	res.#ConfigMaps

   	metadata: name: "config"

   	spec: configMaps: nginx: data: "nginx.conf": _ @embed(file="files/nginx.conf", type=text)
   }
   ```

   On catalog 4, write `v1beta1` in the import line.

   `type=text` gives the file as one string. Leave it out for a `.json`, `.yaml` or `.toml` file whose fields you want to use in CUE.

4. To embed several files at once, use `glob`. The result has one field for each file, and the field name is the path as the pattern matches it:

   ```cue
   _dashboards: _ @embed(glob="files/dashboards/*.json", type=text)

   #components: config: spec: configMaps: dashboards: data: {
   	for path, text in _dashboards {
   		(strings.TrimPrefix(path, "files/dashboards/")): text
   	}
   }
   ```

   This needs `import "strings"`. The key of a ConfigMap cannot hold a `/`, so the example removes the directory from the name.

> [!WARNING]
> **No secrets**
>
> Everybody who can pull the module can read the file. Never embed a password or a key.

## Check that it worked

Run `opm module build` in the module directory. The ConfigMap holds the text of the file:

```yaml
apiVersion: v1
data:
    nginx.conf: |
        server {
          listen 80;
        }
kind: ConfigMap
```

When the build stops, the message names the reason:

| Message | What to do |
| --- | --- |
| `@embed: open files/nginx.conf: no such file or directory` | Correct the path. It is relative to the CUE file, not to the module root. |
| `@embed: no matches for glob pattern "..."` | A pattern must match at least one file. |
| `@embed: cannot refer to parent directory` | Move the file next to the CUE file, or below it. |
| `@embed: unknown file extension .conf` | Add `type=text`. |

## Related

- [Publish a module](/docs/authoring/publish-a-module/)
- [CUE: embed files](https://cuelang.org/docs/howto/embed-files-in-cue-evaluation/)
