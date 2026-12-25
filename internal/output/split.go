package output

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/yaml"

	opmlabels "github.com/open-platform-model/library/opm/k8s/labels"

	"github.com/open-platform-model/cli/internal/fsatomic"
)

// SplitOptions controls split file output.
type SplitOptions struct {
	// OutDir is the directory for split output
	OutDir string
	// Format specifies output format: "yaml" or "json"
	Format Format
}

// ForeignFilesError is the refusal of a split write: each path holds
// something that opm cannot prove it wrote for the object it would put there.
type ForeignFilesError struct {
	Paths []string
}

func (e *ForeignFilesError) Error() string {
	return fmt.Sprintf("these files do not hold what opm wrote for the same object, so nothing was written: %s\n"+
		"Move them away, or choose another --out-dir", strings.Join(e.Paths, ", "))
}

// WriteSplitManifests writes each resource to a separate file.
// Files are named <lowercase-kind>-<resource-name>.<ext>
//
// Every target is judged before the first write. A file that is there is
// replaced only when replaceable says so; otherwise nothing is written and the
// error is a *ForeignFilesError naming every such file.
func WriteSplitManifests(resources []*unstructured.Unstructured, opts SplitOptions) error {
	if len(resources) == 0 {
		return nil
	}

	type target struct {
		res  *unstructured.Unstructured
		path string
		data []byte
	}
	var targets []target
	var foreign []string
	// Track filenames to handle collisions
	usedNames := make(map[string]int)
	for _, res := range resources {
		path := filepath.Join(opts.OutDir, buildFilename(res, opts.Format, usedNames))
		var buf bytes.Buffer
		if err := writeResource(res, opts.Format, &buf); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}
		ok, err := replaceable(path, res, buf.Bytes())
		if err != nil {
			return fmt.Errorf("checking %s: %w", path, err)
		}
		if !ok {
			foreign = append(foreign, path)
		}
		targets = append(targets, target{res: res, path: path, data: buf.Bytes()})
	}
	if len(foreign) > 0 {
		return &ForeignFilesError{Paths: foreign}
	}

	// Ensure output directory exists
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}

	for _, t := range targets {
		if err := fsatomic.WriteFile(t.path, t.data, 0o666); err != nil {
			return err
		}

		Debug("wrote resource file",
			"kind", t.res.GetKind(),
			"name", t.res.GetName(),
			"file", t.path,
		)
	}

	return nil
}

// replaceable reports whether res, rendered as data, may be written to path.
// It may when nothing is there, or when path is a regular file (a link is
// never followed) that is data already, or holds exactly one object with the
// kind, API group and name of res that OPM manages. The namespace may differ.
//
// Not every rendered object says that OPM manages it: a module may state its
// own managed-by on a raw object. Such a file is replaced when it carries the
// same managed-by value as res and the same module instance label, so that a
// second build of a module works.
func replaceable(path string, res *unstructured.Unstructured, data []byte) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	if bytes.Equal(current, data) {
		return true, nil
	}
	existing := oneObject(current)
	if existing == nil ||
		existing.GetKind() != res.GetKind() ||
		existing.GroupVersionKind().Group != res.GroupVersionKind().Group ||
		existing.GetName() != res.GetName() {
		return false, nil
	}
	managedBy := existing.GetLabels()[opmlabels.ManagedBy]
	if opmlabels.IsOPMManagedBy(managedBy) {
		return true, nil
	}
	own := res.GetLabels()
	instance := own[opmlabels.ModuleInstanceName]
	return !opmlabels.IsOPMManagedBy(own[opmlabels.ManagedBy]) &&
		managedBy == own[opmlabels.ManagedBy] &&
		instance != "" && existing.GetLabels()[opmlabels.ModuleInstanceName] == instance, nil
}

// oneObject decodes a manifest that holds exactly one object, else nil.
func oneObject(data []byte) *unstructured.Unstructured {
	decoder := yaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	var object, rest map[string]any
	if err := decoder.Decode(&object); err != nil || object == nil {
		return nil
	}
	if err := decoder.Decode(&rest); !errors.Is(err, io.EOF) {
		return nil
	}
	return &unstructured.Unstructured{Object: object}
}

// OtherManifests lists the manifest files (.yaml, .yml, .json) in the output
// directory that writing resources does not write: files of an earlier build,
// or of something else. A missing directory has none.
func OtherManifests(resources []*unstructured.Unstructured, opts SplitOptions) []string {
	entries, err := os.ReadDir(opts.OutDir)
	if err != nil {
		return nil
	}
	written := make(map[string]bool, len(resources))
	usedNames := make(map[string]int)
	for _, res := range resources {
		written[buildFilename(res, opts.Format, usedNames)] = true
	}
	var other []string
	for _, e := range entries {
		switch filepath.Ext(e.Name()) {
		case ".yaml", ".yml", ".json":
			if !e.IsDir() && !written[e.Name()] {
				other = append(other, e.Name())
			}
		}
	}
	return other
}

// buildFilename creates a filename for a resource.
func buildFilename(res *unstructured.Unstructured, format Format, usedNames map[string]int) string {
	ext := ".yaml"
	if format == FormatJSON {
		ext = ".json"
	}

	kind := strings.ToLower(res.GetKind())
	name := sanitizeName(res.GetName())
	baseName := kind + "-" + name

	count, exists := usedNames[baseName]
	if exists {
		usedNames[baseName] = count + 1
		return fmt.Sprintf("%s-%d%s", baseName, count+1, ext)
	}

	usedNames[baseName] = 1
	return baseName + ext
}

// sanitizeName makes a name safe for use in filenames.
func sanitizeName(name string) string {
	replacer := strings.NewReplacer(
		"/", "-",
		"\\", "-",
		":", "-",
		"*", "-",
		"?", "-",
		"\"", "",
		"<", "",
		">", "",
		"|", "-",
	)
	return replacer.Replace(name)
}
