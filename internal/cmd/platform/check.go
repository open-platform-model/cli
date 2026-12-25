package platformcmd

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/open-platform-model/cli/internal/findings"

	"github.com/spf13/cobra"
	"k8s.io/client-go/dynamic"

	liberrors "github.com/open-platform-model/library/opm/errors"

	"github.com/open-platform-model/cli/internal/cmdutil"
	"github.com/open-platform-model/cli/internal/config"
	opmexit "github.com/open-platform-model/cli/internal/exit"
	"github.com/open-platform-model/cli/internal/output"
	"github.com/open-platform-model/cli/internal/platform"
	oerrors "github.com/open-platform-model/cli/pkg/errors"
)

// NewPlatformCheckCmd creates the platform check command.
func NewPlatformCheckCmd(cfg *config.GlobalConfig) *cobra.Command {
	var platformFlag string
	var kf cmdutil.K8sFlags

	c := &cobra.Command{
		Use:   "check [dir]",
		Short: "Report a platform's contract inventory",
		Long: `Report what a platform's enabled catalogs contract for.

Builds the resolved platform module and reports the contract inventory core
derives from it: every contract the enabled catalogs define and the catalog
that defines each, the transformers that implement it, the provider-fulfilled
contracts nothing implements, the contract keys more than one enabled registry
entry defines, with the entries defining each, the provider-fulfilled
contracts required by transformers of more than one enabled registry entry,
with the registry keys providing each (two majors of one catalog are two
entries), and every pair of transformers whose match predicates are
comparable over a shared catalog-fulfilled contract.

The command applies and renders nothing. It contacts a cluster only to read
its Platform, when neither [dir] nor --platform is given. It then judges what
the Platform asks for (spec.registry and the active registrations), and exits 2
with the controller's reason when the controller refused it. A cold module cache
still fetches the platform's pinned core and catalogs.

The exit code carries what platform-package generation refuses on, not the
severity of the word:

  colliding         exits with the validation error code, because a platform
                    package cannot be generated until all but one of the
                    registry entries defining a contract key is disabled
  over-subscribed   exits with the validation error code, because a platform
                    package cannot be generated from an over-subscribed
                    platform
  comparable        exits with the validation error code — every component
                    the narrower transformer matches is also matched by the
                    broader one, so both would render and nothing tells them
                    apart
  unfulfilled       exits 0 — a platform may define a contract ahead of the
                    provider that implements it, and an unmet demand is
                    refused by the render that demands it

A platform module that does not build exits with the validation error code.
A registry that cannot be reached exits 3, and a directory or a pinned
version that does not exist exits 5. When the registry refuses access,
the command exits 4 and names the login command (opm registry login).

The platform is resolved as [dir] > --platform > the cluster's Platform,
read through --kubeconfig/--context. With none of the three the command
refuses; it never checks a platform from the OPM home directory.

Examples:
  # Check the platform of the current kubeconfig context's cluster
  opm platform check

  # Check a platform module in a repository
  opm platform check ./platforms/staging`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return runPlatformCheck(c.Context(), args, cfg, platformFlag, kf)
		},
	}

	c.Flags().StringVar(&platformFlag, "platform", "",
		"Platform module directory")
	kf.AddTo(c)

	return c
}

// runPlatformCheck resolves the platform, builds it, and prints the contract
// inventory report. Routability and discrimination decide the exit status —
// the two conditions platform-package generation refuses on (enhancements 0015 and 0010);
// an unfulfilled contract never does (enhancement 0015). A colliding
// contract key makes the platform not routable, so it fails the command
// through the same verdict.
func runPlatformCheck(ctx context.Context, args []string, cfg *config.GlobalConfig, platformFlag string, kf cmdutil.K8sFlags) error {
	argDir := ""
	if len(args) > 0 {
		argDir = args[0]
	}
	if err := requirePlatformDirs(argDir, platformFlag); err != nil {
		return err
	}
	// The cluster is read only when neither a directory argument nor
	// --platform names the platform.
	var cluster platform.ClusterPlatformGetter
	var refused *platform.Refusal
	if argDir == "" && platformFlag == "" {
		getter, dyn, err := checkClusterGetter(cfg, kf)
		if err != nil {
			return err
		}
		if getter != nil {
			cluster = askedGetter(getter, dyn, &refused)
		}
	}

	dir, res, err := platform.Resolve(ctx, platform.ResolveOptions{
		Argument:     argDir,
		PlatformFlag: platformFlag,
		ConfigPath:   cfg.ConfigPath,
		Cluster:      cluster,
		NoFallback:   true,
		Registry:     cfg.Registry,
	})
	if err != nil {
		if paths := platform.ModulesOf(err); len(paths) > 0 {
			if failed := cmdutil.FetchFailure(ctx, cfg, err, paths...); failed != nil {
				return failed
			}
		}
		return checkResolveError(err)
	}

	// Said first: the build below can fail for the same reason.
	printRefusal(refused)

	p, err := config.BuildPlatformModule(ctx, dir, cfg.Registry)
	if err != nil {
		return buildFailure(ctx, cfg, dir, err)
	}

	inv, err := p.Contracts()
	if err != nil {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: contractsError(dir, res, err)}
	}

	report := platform.NewReport(res, inv)
	report.Detailed = cfg.Flags.Verbose
	output.Println(report.Render())
	// Every count is named, whichever refusal fired: they have different
	// fixes (disable all but one entry defining a key; disable a competing
	// provider; discriminate the predicates), so a single combined verdict
	// would hide which one is being reported.
	if !report.Routable() || !report.Discriminated() {
		return &opmexit.ExitError{
			Code: opmexit.ExitValidationError,
			Err: fmt.Errorf("platform %s cannot generate a platform package: %d colliding contract(s), %d over-subscribed contract(s), %d comparable transformer pair(s)",
				dir, len(report.Collisions), len(report.OverSubscribed), len(report.Comparable)),
			Printed: true,
		}
	}
	if refused != nil {
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: fmt.Errorf("the controller refused the Platform: %s", refused.Reason), Printed: true}
	}
	return nil
}

// printRefusal says that the controller refused the cluster's Platform, why,
// and which build renders still use.
func printRefusal(refused *platform.Refusal) {
	if refused == nil {
		return
	}
	using := "it has built no package yet"
	if refused.Building != "" {
		using = "renders still use the package it built last, " + refused.Building
	}
	output.Error(fmt.Sprintf("the controller refused the Platform (%s): %s; %s", refused.Reason, refused.Message, using))
}

// askedGetter is get that returns what the Platform asks for, and keeps the
// controller's refusal of it in refused.
func askedGetter(get platform.ClusterPlatformGetter, dyn dynamic.Interface, refused **platform.Refusal) platform.ClusterPlatformGetter {
	return func(ctx context.Context) (*platform.ClusterPlatform, string, error) {
		doc, unavailable, err := get(ctx)
		if err != nil || doc == nil {
			return doc, unavailable, err
		}
		*refused = platform.RefusalOf(doc)
		asked, err := platform.AskedPlatform(ctx, dyn, doc)
		return asked, "", err
	}
}

// requirePlatformDirs refuses a named platform directory that does not exist.
func requirePlatformDirs(dirs ...string) error {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		if err := cmdutil.RequirePath("platform directory", dir); err != nil {
			return err
		}
	}
	return nil
}

// buildFailure prints the block of a platform module that does not build and
// returns the exit error. A registry failure behind it gives the code that
// every command gives for it, and a registry that refuses says so.
func buildFailure(ctx context.Context, cfg *config.GlobalConfig, dir string, err error) error {
	code := buildExitCode(err)
	if code != opmexit.ExitPermissionDenied {
		var exitErr *opmexit.ExitError
		if errors.As(cmdutil.FetchFailure(ctx, cfg, err, cmdutil.Dependencies(dir)...), &exitErr) {
			if exitErr.Code == opmexit.ExitPermissionDenied {
				return exitErr
			}
			code = exitErr.Code
		}
	}
	printBuildError(err)
	return &opmexit.ExitError{Code: code, Err: err, Printed: true}
}

// noPlatformToCheck is the refusal when none of the three sources yields a
// platform.
const noPlatformToCheck = "no platform to check: pass [dir] or --platform <dir>, or point --context at a cluster with a Platform"

// checkClusterGetter builds the cluster Platform getter for the cluster
// step. A kubeconfig with no context yields no getter (the resolver then
// refuses naming all three sources); a kubeconfig that cannot be used is a
// connectivity failure.
func checkClusterGetter(cfg *config.GlobalConfig, kf cmdutil.K8sFlags) (platform.ClusterPlatformGetter, dynamic.Interface, error) {
	k8sConfig, err := config.ResolveKubernetes(config.ResolveKubernetesOptions{
		Config:         cfg,
		KubeconfigFlag: kf.Kubeconfig,
		ContextFlag:    kf.Context,
	})
	if err != nil {
		return nil, nil, &opmexit.ExitError{Code: opmexit.ExitGeneralError, Err: fmt.Errorf("resolving kubernetes config: %w", err)}
	}
	client, err := cmdutil.NewK8sClient(k8sConfig, cfg.Log.Kubernetes.APIWarnings)
	if err != nil {
		if cmdutil.IsNoKubeContext(err) {
			return nil, nil, nil
		}
		return nil, nil, &opmexit.ExitError{Code: opmexit.ExitConnectivityError, Err: fmt.Errorf("connecting to cluster: %w", err)}
	}
	return platform.ClusterPlatformGetterFor(client.Dynamic), client.Dynamic, nil
}

// printBuildError prints a platform build failure. A registry that refused
// the credentials prints whole: the registry's answer and the login hint.
// The grouped CUE diagnostic would reduce it to "import failed" at the
// import's position, which names neither. Every other cause prints through
// the validation funnel.
func printBuildError(err error) {
	const msg = "platform module does not build"
	if errors.Is(err, oerrors.ErrPermission) {
		output.Error(msg, "error", err)
		return
	}
	cmdutil.PrintValidationError(msg, err)
}

// buildExitCode maps a platform build failure onto the command's exit codes:
// a registry that refused the credentials is a permission failure, and
// every other cause is a verdict on the platform module.
func buildExitCode(err error) int {
	if errors.Is(err, oerrors.ErrPermission) {
		return opmexit.ExitPermissionDenied
	}
	return opmexit.ExitValidationError
}

// checkResolveError maps a resolution failure onto the command's exit codes:
// no source at all, or no readable cluster Platform, is not-found naming the
// three sources; an unreachable cluster is a connectivity failure; anything
// else (a directory that is not a platform module) is not-found as before.
func checkResolveError(err error) error {
	switch {
	case errors.Is(err, platform.ErrClusterDenied):
		return &opmexit.ExitError{Code: opmexit.ExitPermissionDenied, Err: err}
	case errors.Is(err, platform.ErrNoPlatformSource):
		// Its message names the same three sources; once is enough.
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: errors.New(noPlatformToCheck)}
	case errors.Is(err, platform.ErrNoClusterPlatform):
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: fmt.Errorf("%s (%w)", noPlatformToCheck, err)}
	case errors.Is(err, platform.ErrClusterRead):
		return &opmexit.ExitError{Code: cmdutil.ExitCodeFromK8sError(err), Err: err}
	case errors.Is(err, os.ErrNotExist):
		return &opmexit.ExitError{Code: opmexit.ExitNotFound, Err: err}
	default:
		return &opmexit.ExitError{Code: opmexit.ExitValidationError, Err: err}
	}
}

// contractsError words a failure to read the contract inventory of the
// platform at dir. A platform module the user named (the argument or
// --platform) pinning a core older than a field the kernel reads gets the
// directory and the re-pin command beside the library's message; every other
// failure is the plain wrap.
func contractsError(dir string, res platform.Resolution, err error) error {
	wrapped := findings.Wrap("reading the contract inventory of the platform at "+dir, err)
	var tooOld *liberrors.PlatformCoreTooOldError
	if errors.As(err, &tooOld) && (res.Source == platform.SourceArgumentDir || res.Source == platform.SourceFlagDir) {
		return &oerrors.DetailError{
			Type:     "platform module error",
			Message:  wrapped.Error(),
			Location: dir,
			Hint:     platform.CoreRepinHint(dir),
			Cause:    wrapped,
		}
	}
	return wrapped
}
