// Package dockercfg edits the standard OCI/docker credential file — the
// store CUE's resolver reads for both push and pull (enhancement 0011). The file is
// shared property (docker, podman, credential helpers, future tools), so the
// writer edits exactly one auths entry and passes every other key through a
// raw-message envelope untouched.
package dockercfg

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/open-platform-model/cli/internal/fsatomic"
)

// Path returns the credential file a write must land in, mirroring the read
// side's resolution order so the written entry is the one the push will
// find: $DOCKER_CONFIG/config.json, else ~/.docker/config.json.
func Path() (string, error) {
	if dir := os.Getenv("DOCKER_CONFIG"); dir != "" {
		return filepath.Join(dir, "config.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolving home directory: %w", err)
	}
	return filepath.Join(home, ".docker", "config.json"), nil
}

// Upsert sets auths[host] to a basic credential for user:secret in the file
// at path, creating the file 0600 (and its directory) when absent. Only the
// targeted host's entry changes: the top level and the auths map are decoded
// as raw messages, so credsStore, credHelpers, foreign hosts, and any key
// this package has never heard of survive the rewrite. A file that is not
// valid JSON is refused rather than rewritten. The write is a same-directory
// temp file plus atomic rename, behind a link when path is one; docker itself takes no file lock, and the
// rename bounds concurrent damage the same way.
func Upsert(path, host, user, secret string) error {
	return edit(path, func(auths map[string]json.RawMessage) (bool, error) {
		entry, err := json.Marshal(map[string]string{
			"auth": base64.StdEncoding.EncodeToString([]byte(user + ":" + secret)),
		})
		if err != nil {
			return false, fmt.Errorf("encoding credential for %s: %w", host, err)
		}
		auths[host] = entry
		return true, nil
	})
}

// edit reads the file at path, lets change alter its auths, and writes the
// file back when change says that it did.
func edit(path string, change func(auths map[string]json.RawMessage) (bool, error)) error {
	top := map[string]json.RawMessage{}
	mode := os.FileMode(0o600)
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		if err := json.Unmarshal(data, &top); err != nil {
			return fmt.Errorf("%s is not valid JSON, refusing to rewrite it: %w", path, err)
		}
		if info, statErr := os.Stat(path); statErr == nil {
			mode = info.Mode().Perm()
		}
	case os.IsNotExist(err):
		// Fresh file: start from the empty envelope.
	default:
		return fmt.Errorf("reading %s: %w", path, err)
	}

	// A JSON null unmarshals into a nil map: an empty file or an empty
	// auths, to be filled like any other.
	if top == nil {
		top = map[string]json.RawMessage{}
	}

	auths := map[string]json.RawMessage{}
	if raw, ok := top["auths"]; ok {
		if err := json.Unmarshal(raw, &auths); err != nil {
			return fmt.Errorf("%s: auths is not a JSON object, refusing to rewrite it: %w", path, err)
		}
		if auths == nil {
			auths = map[string]json.RawMessage{}
		}
	}

	changed, err := change(auths)
	if err != nil || !changed {
		return err
	}

	rawAuths, err := json.Marshal(auths)
	if err != nil {
		return fmt.Errorf("encoding auths: %w", err)
	}
	top["auths"] = rawAuths

	out, err := json.MarshalIndent(top, "", "\t")
	if err != nil {
		return fmt.Errorf("encoding %s: %w", path, err)
	}
	return writeAtomic(path, append(out, '\n'), mode)
}

// writeAtomic lands data at path in one step, creating the directory when
// absent. A linked credential file is written where it really is, a dangling
// link included, and the link stays.
func writeAtomic(path string, data []byte, mode os.FileMode) error {
	target, err := fsatomic.Resolve(path)
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	return fsatomic.WriteFile(target, data, mode)
}
