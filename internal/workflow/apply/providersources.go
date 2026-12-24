package apply

import (
	"context"
	"fmt"

	"github.com/open-platform-model/library/opm/catalog"
	"github.com/open-platform-model/library/opm/kernel"
	libplatform "github.com/open-platform-model/library/opm/platform"
	"github.com/open-platform-model/library/opm/registration"

	"github.com/open-platform-model/cli/internal/config"
	"github.com/open-platform-model/cli/internal/platform"
	"github.com/open-platform-model/cli/internal/publish"
)

// ProviderSources acquires what the provider upgrade check judges a claim
// against.
type ProviderSources interface {
	// Catalog acquires the published catalog a claim names.
	Catalog(ctx context.Context, path, version string) (*catalog.Catalog, error)
	// Platform builds the platform of the given registry and returns it with
	// the versions its module resolved to.
	Platform(ctx context.Context, spec platform.Spec) (*libplatform.Platform, map[string]string, error)
	// RegistryHost names the host that serves the module path, in the form
	// `opm registry login` takes, or "" when it is not known.
	RegistryHost(modulePath string) string
}

// NewProviderSources is the ProviderSources of a command: the configured
// registry, and the platform cache beside the config file, where a render from
// the cluster Platform generates the same module.
func NewProviderSources(cfg *config.GlobalConfig) ProviderSources {
	return &registrySources{cfg: cfg}
}

type registrySources struct {
	cfg    *config.GlobalConfig
	kernel *kernel.Kernel
}

func (s *registrySources) k() *kernel.Kernel {
	if s.kernel == nil {
		s.kernel = config.NewKernel(s.cfg.Registry)
	}
	return s.kernel
}

func (s *registrySources) RegistryHost(modulePath string) string {
	return publish.RegistryHost(s.cfg.Registry, modulePath)
}

func (s *registrySources) Catalog(ctx context.Context, path, version string) (*catalog.Catalog, error) {
	return s.k().AcquireCatalogFromRegistry(ctx, path, version)
}

func (s *registrySources) Platform(ctx context.Context, spec platform.Spec) (*libplatform.Platform, map[string]string, error) {
	dir, err := platform.GenerateClusterModule(ctx, spec, platform.GenerateOptions{
		CacheDir: config.PlatformCacheDir(s.cfg.ConfigPath),
		Registry: s.cfg.Registry,
	})
	if err != nil {
		return nil, nil, err
	}
	built, err := s.k().AcquirePlatformFromDir(ctx, dir)
	if err != nil {
		return nil, nil, fmt.Errorf("building platform module %s: %w", dir, err)
	}
	requirements, err := registration.PlatformRequirements(dir)
	if err != nil {
		return nil, nil, err
	}
	return built, requirements, nil
}
