package inventory

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// SourceDigest returns a deterministic digest identifying the module source of
// this apply, derived from the canonical module reference (path@version). For
// any non-empty reference this is byte-identical to the controller's
// ModuleSourceDigest (opm-controller internal/status): on the CUE-native
// resolution path BOTH actors use the reference-identity digest — there is no
// Flux artifact content digest here. Do not change one side without the
// other. The empty-reference guard below is CLI-only (omits the status field
// instead of hashing "@"); enhancement 0006 guarantees a non-empty canonical reference on
// every real apply, so the divergence is unreachable in practice.
func SourceDigest(modulePath, moduleVersion string) string {
	if modulePath == "" && moduleVersion == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(modulePath + "@" + moduleVersion))
	return fmt.Sprintf("sha256:%x", sum)
}

// ValuesDigest returns a deterministic digest of the unified values blob.
// Canonical-JSON semantics match the controller's ConfigDigest, including the
// empty case (SHA-256 of no bytes), so the field is cross-actor comparable.
func ValuesDigest(values map[string]any) string {
	if len(values) == 0 {
		sum := sha256.Sum256(nil)
		return fmt.Sprintf("sha256:%x", sum)
	}
	b, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(b)
	return fmt.Sprintf("sha256:%x", sum)
}
