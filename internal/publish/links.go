package publish

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"cuelang.org/go/cue/build"
	"cuelang.org/go/cue/inject/embed"
	"cuelang.org/go/cue/load"
	"cuelang.org/go/cue/parser"
)

// SymLink is one symbolic link of the artifact directory. A publish never
// uploads a link: CUE's module zip leaves it out.
type SymLink struct {
	// Path is relative to the artifact root, slash-separated.
	Path string
	// Target is what the link names, as written.
	Target string
}

// tree is what a publish learns from the artifact directory before it loads
// anything: its symbolic links and what its embed attributes name.
type tree struct {
	// needed are the links with something behind them that the artifact
	// loads; harmless are all the others.
	needed, harmless []SymLink
	// embedded holds every path an embed attribute names.
	embedded map[string]bool
}

// scanTree walks the part of absDir that CUE's module zip looks at.
func scanTree(opts Options, absDir string) (*tree, error) {
	root, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return nil, fmt.Errorf("resolving artifact directory: %w", err)
	}
	fsys := os.DirFS(root)
	links, embeds, err := walkTree(root, fsys)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", absDir, err)
	}

	t := &tree{embedded: map[string]bool{}}
	for _, e := range embeds {
		// An attribute that names nothing is the loader's finding.
		found, err := e.FindAll(fsys)
		if err != nil {
			continue
		}
		for _, name := range found {
			t.embedded[name] = true
		}
	}
	var loaded []string
	if len(links) > 0 && opts.Kind == KindModule {
		loaded = loadedDirs(opts, root)
	}
	for _, l := range links {
		if t.needs(root, l.Path, embeds, loaded) {
			t.needed = append(t.needed, l)
		} else {
			t.harmless = append(t.harmless, l)
		}
	}
	return t, nil
}

// walkTree collects the links and the embed attributes under root.
func walkTree(root string, fsys fs.FS) (links []SymLink, embeds []*embed.Embed, err error) {
	err = filepath.WalkDir(root, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		switch {
		case entry.IsDir():
			if file != root && leftOutDir(file) {
				return filepath.SkipDir
			}
		case entry.Type()&fs.ModeSymlink != 0:
			if rel == "cue.mod/local-module.cue" {
				return nil // never uploaded, link or not
			}
			target, err := os.Readlink(file)
			if err != nil {
				return err
			}
			links = append(links, SymLink{Path: rel, Target: target})
		case entry.Type().IsRegular() && strings.HasSuffix(rel, ".cue"):
			found, err := embedsOf(fsys, rel)
			if err != nil {
				return err
			}
			embeds = append(embeds, found...)
		}
		return nil
	})
	return links, embeds, err
}

// embedsOf lists the embed attributes of one CUE file. A file that does not
// parse has none: the load reports it.
func embedsOf(fsys fs.FS, rel string) ([]*embed.Embed, error) {
	data, err := fs.ReadFile(fsys, rel)
	if err != nil {
		return nil, err
	}
	// Every embed needs the @extern(embed) file attribute.
	if !bytes.Contains(data, []byte("@extern")) {
		return nil, nil
	}
	file, err := parser.ParseFile(rel, data, parser.ParseComments)
	if err != nil {
		return nil, nil //nolint:nilerr // the load reports the syntax error
	}
	// The valid attributes come back beside the errors of the invalid ones.
	embeds, _ := embed.EmbeddedPaths(rel, file) //nolint:errcheck // the load reports an invalid attribute
	return embeds, nil
}

// needs reports whether the artifact loads something through the link at rel:
// the link is, or leads to, a file that an embed names, or it holds CUE that
// is loaded. loaded lists the package directories of a module; nil means every
// package counts, as in a catalog, whose consumers may import any of them.
func (t *tree) needs(root, rel string, embeds []*embed.Embed, loaded []string) bool {
	for _, e := range embeds {
		if e.Matches(rel) {
			return true
		}
	}
	for name := range t.embedded {
		if name == rel || strings.HasPrefix(name, rel+"/") {
			return true
		}
	}
	switch {
	case strings.HasSuffix(rel, ".cue"):
		// A package also takes the files of the directories above it.
		return loaded == nil || anyAtOrBelow(loaded, path.Dir(rel))
	case holdsCue(filepath.Join(root, filepath.FromSlash(rel))):
		return loaded == nil || anyAtOrBelow(loaded, rel)
	default:
		return false
	}
}

// anyAtOrBelow reports whether one of dirs is dir or lies below it.
func anyAtOrBelow(dirs []string, dir string) bool {
	for _, d := range dirs {
		if dir == "." || d == dir || strings.HasPrefix(d, dir+"/") {
			return true
		}
	}
	return false
}

// loadedDirs lists, relative to root, the directories of the packages that a
// load of the module reads: the root package, identity, everything they import
// from the module itself, and cue.mod. A load that fails is reported by the
// gate that loads the tree.
func loadedDirs(opts Options, root string) []string {
	cfg := &load.Config{Dir: root, Env: registryEnv(opts.Registry)}
	dirs := []string{"cue.mod"}
	seen := map[*build.Instance]bool{}
	var walk func(inst *build.Instance)
	walk = func(inst *build.Instance) {
		if seen[inst] {
			return
		}
		seen[inst] = true
		if rel, err := filepath.Rel(root, inst.Dir); err == nil && filepath.IsLocal(rel) {
			dirs = append(dirs, filepath.ToSlash(rel))
		}
		for _, imported := range inst.Imports {
			walk(imported)
		}
	}
	for _, inst := range load.Instances([]string{".", "./identity"}, cfg) {
		walk(inst)
	}
	return dirs
}

// holdsCue reports whether dir leads to a directory with a CUE file in it,
// at any depth. Links below it are not followed.
func holdsCue(dir string) bool {
	target, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false // a dangling link leads nowhere
	}
	if info, err := os.Stat(target); err != nil || !info.IsDir() {
		return false
	}
	found := false
	// An unreadable directory below the target cannot be loaded from either.
	_ = filepath.WalkDir(target, //nolint:errcheck // the callback returns only SkipAll
		func(p string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(p, ".cue") {
				found = true
				return filepath.SkipAll
			}
			return nil
		})
	return found
}

// symlinkRefusal refuses a tree whose links the artifact loads through, or nil
// when there is none. CUE's module zip leaves a link out without a word, while
// every local load follows it, so the published artifact would lack what was
// tested.
func symlinkRefusal(needed []SymLink) *Refusal {
	if len(needed) == 0 {
		return nil
	}
	evidence := make([][]string, 0, len(needed))
	for _, l := range needed {
		evidence = append(evidence, []string{l.Path, "→ " + l.Target})
	}
	return &Refusal{
		Headline:    "the artifact loads through a symbolic link, which a publish leaves out",
		Evidence:    evidence,
		Consequence: "The published artifact would not hold what is behind the link, although\nevery local command follows it.",
		Action:      "Replace each link with a copy of what it points to.",
	}
}
