package render

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"cuelang.org/go/cue"
	"cuelang.org/go/mod/modfile"

	liberrors "github.com/open-platform-model/library/opm/errors"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/platform"
)

// catalogMajorHint is the remediation for a refused render whose module, or
// instance package, depends on a catalog at a major that the platform does not
// have: modFile is its cue.mod/module.cue and registry the paths the platform
// subscribes to. A dependency is a catalog when the platform has its path at
// another major, or when it is under a catalogs/ path. It is "" when the
// platform has every such major.
func catalogMajorHint(modFile []byte, registry []string, res platform.Resolution) string {
	mf, err := modfile.Parse(modFile, "module.cue")
	if err != nil {
		return ""
	}
	bases := map[string]bool{}
	for _, path := range registry {
		base, _, _ := strings.Cut(path, "@")
		bases[base] = true
	}
	missing := map[string]string{}
	for path, dep := range mf.Deps {
		base, _, _ := strings.Cut(path, "@")
		if slices.Contains(registry, path) || (!bases[base] && !strings.Contains(base, "/catalogs/")) {
			continue
		}
		missing[path] = strings.TrimPrefix(dep.Version, "v")
	}
	if len(missing) == 0 {
		return ""
	}
	paths := slices.Sorted(maps.Keys(missing))
	hint := fmt.Sprintf("the platform has no %s, which this %s depends on; ", strings.Join(paths, " and no "), dependent(res))
	switch res.Source {
	case platform.SourceClusterCR:
		entries := map[string]map[string]string{}
		for path, version := range missing {
			entries[path] = map[string]string{"version": version}
		}
		patch, err := json.Marshal(map[string]any{"spec": map[string]any{"registry": entries}})
		if err != nil {
			return ""
		}
		hint += fmt.Sprintf("add it: kubectl patch platform %s --type=merge -p '%s'", res.Location, patch)
	case platform.SourceArgumentDir, platform.SourceFlagDir:
		hint += "add it to the platform module at " + res.Dir
	case platform.SourceModuleDeps:
		return ""
	}
	if slices.Contains(paths, config.Catalog5Path) {
		hint += " (catalog 5 needs controller 1.5.0 or newer)"
	}
	return hint
}

// dependent names whose dependencies the hint read.
func dependent(res platform.Resolution) string {
	if res.DepsKind == platform.DepsInstance {
		return "instance package"
	}
	return "module"
}

// registryPaths are the catalog paths a built platform subscribes to.
func registryPaths(pkg cue.Value) []string {
	fields, err := pkg.LookupPath(cue.MakePath(cue.Def("registry"))).Fields()
	if err != nil {
		return nil
	}
	var paths []string
	for fields.Next() {
		paths = append(paths, fields.Selector().Unquoted())
	}
	return paths
}

// renderHint is the one hint line of a refused render: a missing catalog major
// first, because it is why the demands did not resolve, else refusalHint.
func renderHint(err error, env *renderEnv) string {
	var unresolved *liberrors.UnresolvedDemandsError
	var unmatched *liberrors.UnmatchedComponentsError
	if env.deps != nil && env.platform != nil && (errors.As(err, &unresolved) || errors.As(err, &unmatched)) {
		res := env.resolution
		res.DepsKind = env.depsKind
		if hint := catalogMajorHint(env.deps.ModFile, registryPaths(env.platform.Package), res); hint != "" {
			return hint
		}
	}
	return refusalHint(err, env.resolution)
}
