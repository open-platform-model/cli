package controller

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/open-platform-model/library/opm/kernel"

	"github.com/open-platform-model/cli/internal/config"
	workflowrender "github.com/open-platform-model/cli/internal/workflow/render"
)

// ValuesInput is what the controller instance's values are made from.
type ValuesInput struct {
	// Recorded is the spec.values of the controller's instance record; nil
	// when there is no record or it records no values.
	Recorded map[string]any
	// Files are the -f/--values files, layered over Recorded in order.
	Files []string
	// Reset is --reset-values: Recorded is dropped for this run.
	Reset bool
	// Registry is the resolved registry mapping, for a CUE values file that
	// imports a module.
	Registry string
}

// Values is the merged values of one install, ready for the render.
type Values struct {
	// Merged is the merged values map (empty, never nil, when nothing was
	// given).
	Merged map[string]any
	// FromRecord reports whether recorded values took part, so a rejection
	// can name --reset-values.
	FromRecord bool
	// Source is the merged map as one kernel values source, attributed to
	// where it came from.
	Source kernel.Source
}

// MergeValues layers the -f files, in order, over the recorded values
// (unless Reset): maps merge key by key, and a scalar or list in a later
// source replaces the earlier one. The module's debugValues are never used.
// Each file is CUE, JSON or YAML, and its payload is either its top-level
// `values` field or, without one, the whole file; it must be concrete.
func MergeValues(in ValuesInput) (*Values, error) {
	k := config.NewKernel(in.Registry)
	merged := map[string]any{}
	var origins []string
	fromRecord := false
	if !in.Reset && len(in.Recorded) > 0 {
		merged = deepMerge(merged, normalize(in.Recorded))
		fromRecord = true
		origins = append(origins, fmt.Sprintf("values recorded on %s/%s", ControllerNamespace, ControllerInstanceName))
	}
	for _, f := range in.Files {
		m, err := loadValuesFile(k, f)
		if err != nil {
			return nil, err
		}
		merged = deepMerge(merged, m)
		origins = append(origins, f)
	}

	data, err := json.Marshal(map[string]any{"values": merged})
	if err != nil {
		return nil, fmt.Errorf("encoding the controller's values: %w", err)
	}
	origin := "controller values"
	if len(origins) > 0 {
		origin = strings.Join(origins, " + ")
	}
	return &Values{
		Merged:     merged,
		FromRecord: fromRecord,
		Source:     kernel.Source{Origin: origin, Data: data},
	}, nil
}

// loadValuesFile decodes one values file to a JSON-shaped map, read the way
// every other command reads it: through the kernel, by its extension.
func loadValuesFile(k *kernel.Kernel, path string) (map[string]any, error) {
	src, err := valuesFileSource(k, path)
	if err != nil {
		return nil, err
	}
	raw, err := k.SourceJSON(src)
	if err != nil {
		return nil, fmt.Errorf("values file %q is not concrete: %w", path, err)
	}
	if raw == nil {
		return map[string]any{}, nil
	}
	m, err := decodeJSONMap(raw)
	if err != nil {
		return nil, fmt.Errorf("values file %q does not hold an object: %w", path, err)
	}
	workflowrender.WarnIgnoredFields(k, src)
	return m, nil
}

// valuesFileSource loads one values file as a kernel source. A file whose
// extension names no format the kernel reads, such as the pipe of a process
// substitution, is CUE, as it always was for install.
func valuesFileSource(k *kernel.Kernel, path string) (kernel.Source, error) {
	ext := filepath.Ext(path)
	if ext == ".cue" || slices.Contains([]string{".json", ".yaml", ".yml"}, strings.ToLower(ext)) {
		return k.LoadSourceFromFile(path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return kernel.Source{}, fmt.Errorf("reading values file %q: %w", path, err)
	}
	// The origin must not name the file, or the kernel refuses its extension.
	return k.LoadSourceFromBytes("values file "+path, data)
}

// normalize round-trips a map through JSON, so recorded values (decoded from
// the cluster) and file values share one representation.
func normalize(m map[string]any) map[string]any {
	raw, err := json.Marshal(m)
	if err != nil {
		return m
	}
	out, err := decodeJSONMap(raw)
	if err != nil {
		return m
	}
	return out
}

func decodeJSONMap(raw []byte) (map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	if m == nil {
		m = map[string]any{}
	}
	return m, nil
}

// deepMerge returns base with over laid on top: a key holding a map on both
// sides merges recursively, any other value from over replaces base's.
func deepMerge(base, over map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(over))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		if bm, ok := out[k].(map[string]any); ok {
			if om, ok := v.(map[string]any); ok {
				out[k] = deepMerge(bm, om)
				continue
			}
		}
		out[k] = v
	}
	return out
}
