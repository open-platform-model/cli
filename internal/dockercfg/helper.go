package dockercfg

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"cuelabs.dev/go/oci/ociregistry/ociauth"
)

// HelperTimeout bounds one call of a credential helper. A test shortens it.
var HelperTimeout = 30 * time.Second

// helperPrefix is what the docker-credential protocol puts before a helper's
// name in the program to run.
const helperPrefix = "docker-credential-"

// credentialsNotFound is what a helper prints when it holds nothing for a
// host, as the docker-credential protocol has it.
const credentialsNotFound = "credentials not found in native keychain"

// ErrHelperMissing is the error of a helper that is not installed. It wraps
// the error the reader of later commands knows, so that its fallback from a
// missing credsStore to the file holds here too.
var ErrHelperMissing = fmt.Errorf("the credential helper is not on PATH: %w", ociauth.ErrHelperNotFound)

// Helper returns the credential helper the file at path names for host:
// credHelpers[host], else credsStore; empty when it names none or does not
// exist. Named reports the first: a reader falls back to the file only when
// the missing helper is the credsStore.
func Helper(path, host string) (helper string, named bool, err error) {
	data, err := os.ReadFile(path)
	switch {
	case os.IsNotExist(err):
		return "", false, nil
	case err != nil:
		return "", false, fmt.Errorf("reading %s: %w", path, err)
	}
	var config struct {
		CredsStore  string            `json:"credsStore"`
		CredHelpers map[string]string `json:"credHelpers"`
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", false, nil
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return "", false, fmt.Errorf("%s is not valid JSON, refusing to rewrite it: %w", path, err)
	}
	if helper, ok := config.CredHelpers[host]; ok {
		return helper, true, nil
	}
	return config.CredsStore, false, nil
}

// Store hands the credential of host to the helper, by the store call of the
// docker-credential protocol. No error carries the secret: the output of the
// helper is not repeated, since it may echo its input.
func Store(ctx context.Context, helper, host, user, secret string) error {
	input, err := json.Marshal(map[string]string{"ServerURL": host, "Username": user, "Secret": secret})
	if err != nil {
		return fmt.Errorf("encoding the credential for %s: %w", host, err)
	}
	_, err = runHelper(ctx, helper, "store", string(input))
	return err
}

// Verify reads the credential of host the way later commands read it, through
// the file and its helpers, and fails unless it is user and secret.
func Verify(ctx context.Context, host, user, secret string) error {
	config, err := ociauth.Load(func(helper, serverURL string) (ociauth.ConfigEntry, error) {
		out, err := runHelper(ctx, helper, "get", serverURL)
		if string(bytes.TrimSpace(out)) == credentialsNotFound {
			return ociauth.ConfigEntry{}, nil
		}
		if err != nil {
			return ociauth.ConfigEntry{}, err
		}
		var credential struct{ Username, Secret string }
		if err := json.Unmarshal(out, &credential); err != nil {
			return ociauth.ConfigEntry{}, fmt.Errorf("%s%s did not answer with a credential", helperPrefix, helper)
		}
		if credential.Username == "<token>" {
			return ociauth.ConfigEntry{RefreshToken: credential.Secret}, nil
		}
		return ociauth.ConfigEntry{Username: credential.Username, Password: credential.Secret}, nil
	})
	if err != nil {
		return fmt.Errorf("reading the stored credential back: %w", err)
	}
	entry, err := config.EntryForRegistry(host)
	if err != nil {
		return fmt.Errorf("reading the credential of %s back: %w", host, err)
	}
	tokenStored := user == "<token>" && entry.RefreshToken == secret
	if !tokenStored && (entry.Username != user || entry.Password != secret) {
		return fmt.Errorf("the credential of %s reads back as a different one or not at all, so later commands would not use it; "+
			"look for another entry for this host, in DOCKER_AUTH_CONFIG or in containers/auth.json", host)
	}
	return nil
}

// runHelper runs one call of a helper, bounded by HelperTimeout.
func runHelper(ctx context.Context, helper, action, input string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, HelperTimeout)
	defer cancel()

	name := helperPrefix + helper
	cmd := exec.CommandContext(ctx, name, action)
	cmd.Stdin = strings.NewReader(input)
	// A child the helper started must not hold the output open.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	switch {
	case err == nil:
		return out, nil
	case errors.Is(err, exec.ErrNotFound):
		return nil, fmt.Errorf("%s, which the docker config names: %w", name, ErrHelperMissing)
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return nil, fmt.Errorf("the credential helper %s did not answer %q within %s", name, action, HelperTimeout)
	}
	return out, fmt.Errorf("the credential helper %s failed at %q: %w", name, action, err)
}

// RemovePlain removes the entry of host from the auths of the file at path
// when it holds nothing but a plain "auth" value, the entry this package
// writes. Every other entry stays.
func RemovePlain(path, host string) (removed bool, err error) {
	err = edit(path, func(auths map[string]json.RawMessage) (bool, error) {
		if !plainOnly(auths[host]) {
			return false, nil
		}
		delete(auths, host)
		removed = true
		return true, nil
	})
	return removed, err
}

// plainOnly reports an auths entry that holds a plain "auth" value and nothing
// else.
func plainOnly(entry json.RawMessage) bool {
	var fields map[string]json.RawMessage
	err := json.Unmarshal(entry, &fields)
	return err == nil && len(fields) == 1 && fields["auth"] != nil
}
