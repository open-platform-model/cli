package output

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

// SplitOptions controls split file output.
type SplitOptions struct {
	// OutDir is the directory for split output
	OutDir string
	// Format specifies output format: "yaml" or "json"
	Format Format
}

// WriteSplitManifests writes each resource to a separate file.
// Files are named <lowercase-kind>-<resource-name>.<ext>
func WriteSplitManifests(resources []*unstructured.Unstructured, opts SplitOptions) error {
	if len(resources) == 0 {
		return nil
	}

	// Ensure output directory exists
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return fmt.Errorf("creating output directory: %w", err)
	}

	// Track filenames to handle collisions
	usedNames := make(map[string]int)

	for _, res := range resources {
		filename := buildFilename(res, opts.Format, usedNames)
		path := filepath.Join(opts.OutDir, filename)

		if err := writeResourceFile(res, path, opts.Format); err != nil {
			return fmt.Errorf("writing %s: %w", path, err)
		}

		Debug("wrote resource file",
			"kind", res.GetKind(),
			"name", res.GetName(),
			"file", path,
		)
	}

	return nil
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

// writeResourceFile writes a single resource to a file.
func writeResourceFile(res *unstructured.Unstructured, destPath string, format Format) error {
	f, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer f.Close()

	return writeResource(res, format, f)
}
