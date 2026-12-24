package publish

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"cuelang.org/go/mod/module"
	"cuelang.org/go/mod/modzip"

	"github.com/open-platform-model/cli/internal/cueedit"
)

// UploadFile is one file of the artifact that a publish uploads.
type UploadFile struct {
	// Path is relative to the artifact root, slash-separated.
	Path string
	// Size is the file's size in bytes, as uploaded.
	Size int64
}

// upload is the artifact as it goes to the registry: the zip, and the same
// files laid out in a staging directory for the gates that load them.
type upload struct {
	dir   string
	zip   []byte
	files []UploadFile
}

// remove deletes the staging directory. A nil upload has none.
func (u *upload) remove() {
	if u != nil {
		_ = os.RemoveAll(u.dir)
	}
}

// symlinkRefusal refuses a tree with a symbolic link among the files a publish
// would look at, or nil when it has none. CUE's module zip leaves a link out
// without a word, while every local load follows it, so the published artifact
// would lack what was tested.
func symlinkRefusal(absDir string) (*Refusal, error) {
	root, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return nil, fmt.Errorf("resolving artifact directory: %w", err)
	}
	var evidence [][]string
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			if path != root && leftOutDir(path) {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink == 0 || rel == "cue.mod/local-module.cue" {
			return nil
		}
		target, err := os.Readlink(path)
		if err != nil {
			return err
		}
		evidence = append(evidence, []string{rel, "→ " + target})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", absDir, err)
	}
	if len(evidence) == 0 {
		return nil, nil
	}
	return &Refusal{
		Headline:    "the directory holds a symbolic link, which a publish leaves out",
		Evidence:    evidence,
		Consequence: "The published artifact would not hold the file behind the link, although\nevery local command follows it.",
		Action:      "Replace each link with a copy of the file it points to, or remove it.",
	}, nil
}

// leftOutDir reports a directory that CUE's module zip does not enter: a
// version control directory, or a nested module (one with its own cue.mod).
func leftOutDir(path string) bool {
	switch filepath.Base(path) {
	case ".bzr", ".git", ".hg", ".svn":
		return true
	}
	_, err := os.Lstat(filepath.Join(path, "cue.mod"))
	return err == nil
}

// stageUpload copies the files CUE's module zip would carry into a staging
// directory, writes fill into the staged identity when it is non-empty, and
// zips the result. Everything that judges or pushes the upload reads this
// copy, so the two cannot differ. The caller removes the staging directory.
func stageUpload(absDir, fill string) (*upload, *Refusal, error) {
	root, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		return nil, nil, fmt.Errorf("resolving artifact directory: %w", err)
	}
	//nolint:staticcheck // SA1019: nothing else in the module API lists what CUE's zip carries
	checked, err := modzip.CheckDir(root)
	if err != nil {
		if len(checked.Invalid) == 0 && checked.SizeError == nil {
			return nil, &Refusal{Headline: "the directory cannot be zipped as a CUE module", Err: err}, nil
		}
		return nil, &Refusal{
			Headline:    "the directory cannot be zipped as a CUE module",
			Evidence:    [][]string{{"cue", strings.ReplaceAll(err.Error(), root+string(filepath.Separator), "")}},
			Consequence: "Nothing can be published from it.",
			Action:      "Rename or remove the files named above.",
		}, nil
	}

	staging, err := os.MkdirTemp("", "opm-publish-*")
	if err != nil {
		return nil, nil, fmt.Errorf("creating the staging directory: %w", err)
	}
	u := &upload{dir: staging}
	if err := u.fill(root, checked.Valid, fill); err != nil {
		u.remove()
		return nil, nil, err
	}
	return u, nil, nil
}

// fill copies files (absolute paths under root) into the staging directory,
// applies the version fill and builds the zip.
func (u *upload) fill(root string, files []string, version string) error {
	// The loader reports resolved paths, so the staging path is resolved too.
	staging, err := filepath.EvalSymlinks(u.dir)
	if err != nil {
		return fmt.Errorf("resolving the staging directory: %w", err)
	}
	u.dir = staging

	rels := make([]string, 0, len(files))
	for _, path := range files {
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("staging %s: %w", path, err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("staging %s: %w", rel, err)
		}
		dst := filepath.Join(u.dir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return fmt.Errorf("staging %s: %w", rel, err)
		}
		if err := os.WriteFile(dst, data, 0o600); err != nil { //nolint:gosec // G703: rel is a path under root that the zip check accepted
			return fmt.Errorf("staging %s: %w", rel, err)
		}
		rels = append(rels, rel)
	}

	if version != "" {
		if _, err := cueedit.SetIdentityVersion(u.dir, version); err != nil {
			return fmt.Errorf("filling identity Version: %w", err)
		}
	}

	sort.Strings(rels)
	for _, rel := range rels {
		info, err := os.Stat(filepath.Join(u.dir, rel))
		if err != nil {
			return fmt.Errorf("staging %s: %w", rel, err)
		}
		u.files = append(u.files, UploadFile{Path: filepath.ToSlash(rel), Size: info.Size()})
	}

	var buf bytes.Buffer
	// CreateFromDir uses the module version only to name errors.
	if err := modzip.CreateFromDir(&buf, module.Version{}, u.dir); err != nil {
		return fmt.Errorf("zipping the artifact: %w", err)
	}
	u.zip = buf.Bytes()
	return nil
}

// relative rewrites staging paths in an error message to paths the author
// knows.
func (u *upload) relative(err error) error {
	msg := strings.ReplaceAll(err.Error(), u.dir+string(filepath.Separator), "")
	msg = strings.ReplaceAll(msg, u.dir, ".")
	return &rewrittenError{msg: msg, err: err}
}

// rewrittenError carries another message for an error and keeps its chain.
type rewrittenError struct {
	msg string
	err error
}

func (e *rewrittenError) Error() string { return e.msg }
func (e *rewrittenError) Unwrap() error { return e.err }

// stageGated stages the upload, records its files on the plan and gates them.
// It returns a nil upload when the files cannot be zipped, which is refused.
func stageGated(p *Plan, absDir string) (*upload, error) {
	up, refusal, err := stageUpload(absDir, p.FillVersion)
	if err != nil {
		return nil, err
	}
	if refusal != nil {
		p.refuse(*refusal)
		return nil, nil
	}
	p.Files, p.zip = up.files, up.zip
	for _, f := range up.files {
		p.TotalSize += f.Size
	}
	gateSecrets(p)
	return up, nil
}

// privateKeyNames are the file names ssh-keygen gives a private key.
var privateKeyNames = map[string]bool{"id_rsa": true, "id_dsa": true, "id_ecdsa": true, "id_ed25519": true}

// envExamples are the .env names that hold placeholders by convention.
var envExamples = map[string]bool{".env.example": true, ".env.sample": true, ".env.template": true, ".env.dist": true}

// looksSecret reports a file name that usually holds a secret.
func looksSecret(name string) bool {
	switch {
	case envExamples[name]:
		return false
	case name == ".env", name == ".envrc", strings.HasPrefix(name, ".env."):
		return true
	default:
		return privateKeyNames[name]
	}
}

// gateSecrets refuses an upload that carries a file that looks like a secret.
func gateSecrets(p *Plan) {
	var evidence [][]string
	for _, f := range p.Files {
		if looksSecret(f.Path[strings.LastIndex(f.Path, "/")+1:]) {
			evidence = append(evidence, []string{f.Path})
		}
	}
	if len(evidence) == 0 {
		return
	}
	p.refuse(Refusal{
		Headline:    "the upload would carry files that look like secrets",
		Evidence:    evidence,
		Consequence: "A published version is permanent, and everyone who can read the module can\nread these files.",
		Action:      "Move each file out of the module directory, then publish again. A publish\nuploads every file there. The names .env.example, .env.sample, .env.template\nand .env.dist are accepted.",
	})
}

// errNoUpload reports a push of a plan that never staged its files.
var errNoUpload = errors.New("internal error: push invoked on a plan with no upload")

// gateUploadLoads loads the staged packages of an upload the kernel loader
// did not judge: a catalog (its root and member packages), or a module whose
// version --version fills. It runs only when nothing else was refused: a tree
// that does not load where it is has been reported already.
func gateUploadLoads(p *Plan, opts Options, u *upload) {
	if u == nil || p.KernelChecked || !p.Go() {
		return
	}
	patterns := []string{"."}
	if p.Kind == KindCatalog {
		for _, pkg := range memberPackagePaths(os.DirFS(u.dir), ".") {
			patterns = append(patterns, "./"+pkg)
		}
	}
	for _, pattern := range patterns {
		if _, _, _, refusal := loadPackage(opts, u.dir, pattern); refusal != nil {
			p.refuse(Refusal{
				Headline:    "the files that would be uploaded do not load on their own",
				Evidence:    [][]string{{"loader", u.relative(refusal.Err).Error()}},
				Consequence: "A publish leaves out nested modules and version control directories, so a\nconsumer would not have what this tree loads with.",
				Action:      "Move what is imported into the artifact itself.",
			})
			return
		}
	}
}

// kindName is the `kind` an artifact of this publish kind declares.
func (k Kind) kindName() string {
	if k == KindCatalog {
		return "Catalog"
	}
	return "Module"
}
