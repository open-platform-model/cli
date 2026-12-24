package cmdutil

import (
	"errors"

	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
)

// NoRegistryError returns the exit error for a registry operation that
// failed (err) while no registry is configured, and nil when one is: no
// --registry, no OPM_REGISTRY, no registry in the config file and no
// CUE_REGISTRY. The missing configuration is then the cause to name, not the
// registry's answer or its silence, so it exits 2 like the refusal
// `opm registry login` gives for the same condition, with the way to
// configure one.
//
// It is asked only after the operation failed, never before it: a run with
// nothing configured can still succeed from a warm CUE module cache.
func NoRegistryError(cfg *config.GlobalConfig, op string, err error) error {
	if err == nil || cfg == nil || config.RegistryConfigured(cfg.Registry) {
		return nil
	}
	noRegistry := config.NewNoRegistryError(op, cfg.ConfigPath, err)
	noRegistry.ConfigFlag = cfg.Flags.Config
	return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: noRegistry}
}

// UnservedError returns NoRegistryError for a refusal that says a registry
// holds no version of a module at all, and nil for every other error and
// whenever a registry is configured. With none configured the answer came
// from CUE's central registry, so it says nothing about what the module's
// own registry has published.
func UnservedError(cfg *config.GlobalConfig, err error) error {
	var refusal interface{ Unserved() string }
	if !errors.As(err, &refusal) || refusal.Unserved() == "" {
		return nil
	}
	return NotServedError(cfg, refusal.Unserved())
}

// NotServedError is NoRegistryError for a lookup of target that the registry
// answered it does not serve.
func NotServedError(cfg *config.GlobalConfig, target string) error {
	return NoRegistryError(cfg, "looking up "+target,
		errors.New("CUE's central registry, used when none is set, does not serve it"))
}
