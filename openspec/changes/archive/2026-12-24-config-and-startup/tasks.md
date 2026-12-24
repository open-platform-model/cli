## 1. Config path, subcommands, namespace, startup

Seam: `cmd.Run`, `dockercfg.Upsert`, the `internal/output` logger.
Evidence: none.

- [x] 1.1 Add tests for the new scenarios
- [x] 1.2 Resolve the config path in `init` and `vet`
- [x] 1.3 Refuse unknown subcommands
- [x] 1.4 Use the configured namespace in `module build` and `vet`
- [x] 1.5 Stop the terminal query and fill a null map
- [x] 1.6 Run `task check:commit` and `task test:unit`
